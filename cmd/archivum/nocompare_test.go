package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/ItemRaro/archivum/internal/addondl"
	"github.com/ItemRaro/archivum/internal/cffile"
	"github.com/ItemRaro/archivum/internal/testutil"
	"github.com/ItemRaro/archivum/internal/wui"
)

// TestUpdateNoCompare: an update that adds folders (Details 1.0 =
// Details + Details_Old, 2.0 = Details + Details_Plugins) differs
// from the backup made before it. Updated with --no-compare, the
// comparison takes the new folders as expected for that older backup:
// no missing/extra/differs in the window, the CLI or the badge, and
// match-backup has nothing to downgrade. A backup made after the update
// is compared as usual, and a plain update (without the flag) still shows
// the differences. (A newer version alone is no difference: only folders
// that come and go are.)
func TestUpdateNoCompare(t *testing.T) {
	t.Setenv("ARCHIVUM_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	exe := testutil.Game(t) // WoW Forever, build 1.60.1.71139
	cli(t, "add", exe)
	addonsDir := filepath.Join(filepath.Dir(exe), "Interface", "AddOns")
	toc := func(title, v string) string { return "## Title: " + title + "\n## Version: " + v + "\n" }
	zip := func(files map[string]string) []byte {
		b, err := os.ReadFile(writeZip(t, files))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	z1 := zip(map[string]string{"Details/Details.toc": toc("Details!", "1.0"), "Details_Old/Details_Old.toc": toc("Details Old", "1.0")})
	z2 := zip(map[string]string{"Details/Details.toc": toc("Details!", "2.0"), "Details_Plugins/Details_Plugins.toc": toc("Details Plugins", "2.0")})
	z3 := zip(map[string]string{"Details/Details.toc": toc("Details!", "3.0"), "Details_Data/Details_Data.toc": toc("Details Data", "3.0")})
	newest := 70
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		file := func(id int, v string) string {
			return `{"id":` + itoa(id) + `,"projectId":7,"displayName":"Details ` + v + `","fileName":"Details-` + v + `.zip","dateCreated":"2026-12-0` + itoa(id-69) + `T00:00:00Z","gameVersions":["1.60.1"],"releaseType":1}`
		}
		switch r.URL.Path {
		case "/api/v1/mods/7/files":
			list := []string{}
			for id, v := range map[int]string{72: "3.0", 71: "2.0", 70: "1.0"} {
				if id <= newest {
					list = append(list, file(id, v))
				}
			}
			_, _ = w.Write([]byte(`{"data":[` + strings.Join(list, ",") + `]}`))
		case "/api/v1/mods/7/files/70", "/api/v1/mods/7/files/71", "/api/v1/mods/7/files/72":
			id := filepath.Base(r.URL.Path)
			_, _ = w.Write([]byte(`{"data":{"id":` + id + `,"projectId":7,"fileName":"Details-` + id + `.zip","gameVersions":["1.60.1"]}}`))
		case "/api/v1/mods/7/files/70/download":
			_, _ = w.Write(z1)
		case "/api/v1/mods/7/files/71/download":
			_, _ = w.Write(z2)
		case "/api/v1/mods/7/files/72/download":
			_, _ = w.Write(z3)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	host := strings.TrimPrefix(srv.URL, "https://")
	oldDL, oldCF := addonDownloader, cfFiles
	addonDownloader = addondl.Downloader{Client: srv.Client(), Allowed: func(h string) bool { return h == host || h == "127.0.0.1" }}
	cfFiles = cffile.Client{BaseURL: srv.URL, HTTP: srv.Client()}
	defer func() { addonDownloader, cfFiles = oldDL, oldCF }()

	cli(t, "addons", "install", srv.URL+"/api/v1/mods/7/files/70/download", "--yes")
	cli(t, "backup", "--force")
	app := wui.New(wui.Backend{Run: cliRun, LoadConfig: loadConfig, Version: "test",
		Running: func(string) (bool, int, bool) { return false, 0, true }})
	view := func(want string) wui.AddonsView {
		t.Helper()
		v, err := app.Addons("forever", "")
		if err != nil {
			t.Fatal(err)
		}
		got := strings.Join([]string{itoa(len(v.Missing)), itoa(len(v.Update)), itoa(len(v.Extra)), itoa(v.Kept)}, "/")
		if got != want {
			t.Fatalf("missing/update/extra/kept = %s, want %s", got, want)
		}
		return v
	}
	view("0/0/0/0")

	// 2.0 without the comparison: renamed folder, new version
	newest = 71
	cli(t, "addons", "outdated", "--refresh")
	out := cli(t, "addons", "update", "Details", "--yes", "--no-compare")
	if !strings.Contains(out, "1 updated") || !strings.Contains(out, "not compared with older backups") {
		t.Fatalf("update --no-compare:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(addonsDir, "Details_Plugins")); err != nil {
		t.Fatal("2.0 not installed:", err)
	}
	view("0/0/0/1")
	if al, err := app.AddonAlerts(); err != nil || al.Games["forever"].Missing+al.Games["forever"].Extra != 0 {
		t.Fatalf("alerts after a no-compare update = %+v, %v", al, err)
	}
	if out := cli(t, "addons", "--compare", "latest"); !strings.Contains(out, "count as expected") || strings.Contains(out, "missing ") {
		t.Errorf("addons --compare:\n%s", out)
	}
	if out := cli(t, "addons", "match-backup", "--all", "--yes"); !strings.Contains(out, "Nothing to match") {
		t.Errorf("match-backup after a no-compare update (must not downgrade):\n%s", out)
	}
	if out := cli(t, "status"); strings.Contains(out, "missing or to update") {
		t.Errorf("status still shows differences:\n%s", out)
	}

	// a backup after the update lists 2.0 itself: nothing is kept any more
	cli(t, "backup", "--force")
	view("0/0/0/0")

	// 3.0 with the comparison (old behavior): folders differ again
	newest = 72
	cli(t, "addons", "outdated", "--refresh")
	if r := app.UpdateAddon("forever", "Details", false); r.Err != "" {
		t.Fatalf("window update: %+v", r)
	}
	cli(t, "addons", "queue", "--run")
	if v := view("0/0/1/0"); v.Extra[0].Folders[0] != "Details_Data" {
		t.Fatalf("extra = %+v", v.Extra)
	}
}

func itoa(n int) string { return strconv.Itoa(n) }

// TestNoticeConfig: the notification and update-compare settings.
func TestNoticeConfig(t *testing.T) {
	t.Setenv("ARCHIVUM_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	out := cli(t, "config")
	for _, want := range []string{"update-compare: on", "notify-app:  on", "notify-addons: on", "notify-style: archivum"} {
		if !strings.Contains(out, want) {
			t.Fatalf("defaults: no %q in\n%s", want, out)
		}
	}
	cli(t, "config", "update-compare", "off")
	cli(t, "config", "notify-app", "off")
	cli(t, "config", "notify-addons", "off")
	cli(t, "config", "notify-style", "system")
	cfg, err := loadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.UpdateNoCompare || !cfg.NotifyAppOff || !cfg.NotifyAddonsOff || !cfg.NotifySystem {
		t.Fatalf("config = %+v", cfg)
	}
	for _, bad := range [][]string{{"notify-app", "maybe"}, {"notify-style", "dbus"}, {"update-compare", "1"}} {
		var buf bytes.Buffer
		if err := run(append([]string{"config"}, bad...), &buf, strings.NewReader("")); err == nil {
			t.Errorf("config %v accepted", bad)
		}
	}
}
