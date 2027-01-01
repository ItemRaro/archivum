package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ItemRaro/archivum/internal/addondl"
	"github.com/ItemRaro/archivum/internal/addonupd"
	"github.com/ItemRaro/archivum/internal/cffile"
	"github.com/ItemRaro/archivum/internal/testutil"
	"github.com/ItemRaro/archivum/internal/wui"
)

// TestAddonUpdates: an addon archivum installed from CurseForge gets an
// update when a newer file for this game version appears (a newer file for
// another version doesn't count); `addons update` installs it from the
// download link and records the new file; an addon without a project id is
// "unlinked" until `addons link`, which refuses page links and wrong ids.
func TestAddonUpdates(t *testing.T) {
	t.Setenv("ARCHIVUM_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	exe := testutil.Game(t) // WoW Forever, build 1.60.1.71139
	cli(t, "add", exe)
	addonsDir := filepath.Join(filepath.Dir(exe), "Interface", "AddOns")
	zipV := func(v string) []byte {
		b, _ := os.ReadFile(writeZip(t, map[string]string{"Details/Details.toc": "## Title: Details!\n## Version: " + v + "\n", "Details/a.lua": "A=" + v}))
		return b
	}
	z1, z2 := zipV("1.0"), zipV("2.0")
	// Polestar: installed by hand, no project id in its .toc
	if err := os.MkdirAll(filepath.Join(addonsDir, "Polestar"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(addonsDir, "Polestar", "Polestar.toc"), []byte("## Title: Polestar\n## Version: 0.4.4\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	newFile := false // CurseForge gets file 72 later
	listCalls := 0
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/mods/7/files/70":
			_, _ = w.Write([]byte(`{"data":{"id":70,"projectId":7,"fileName":"Details-1.0.zip","gameVersions":["1.60.1"]}}`))
		case "/api/v1/mods/7/files/72":
			_, _ = w.Write([]byte(`{"data":{"id":72,"projectId":7,"fileName":"Details-2.0.zip","gameVersions":["1.60.1"]}}`))
		case "/api/v1/mods/7/files":
			listCalls++
			files := `{"id":71,"projectId":7,"displayName":"Details 1.5 retail","dateCreated":"2026-12-02T00:00:00Z","gameVersions":["12.1.7"],"releaseType":1},
				{"id":70,"projectId":7,"displayName":"Details 1.0","fileName":"Details-1.0.zip","dateCreated":"2026-12-01T00:00:00Z","gameVersions":["1.60.1"],"releaseType":1}`
			if newFile {
				files = `{"id":72,"projectId":7,"displayName":"Details 2.0","fileName":"Details-2.0.zip","dateCreated":"2026-12-03T00:00:00Z","gameVersions":["1.60.1"],"releaseType":1},` + files
			}
			_, _ = w.Write([]byte(`{"data":[` + files + `]}`))
		case "/api/v1/mods/8/files":
			_, _ = w.Write([]byte(`{"data":[{"id":81,"projectId":8,"displayName":"Polestar 0.4.5","dateCreated":"2026-12-02T00:00:00Z","gameVersions":["1.60.1"],"releaseType":1}]}`))
		case "/api/v1/mods/9/files":
			_, _ = w.Write([]byte(`{"data":[]}`))
		case "/api/v1/mods/7/files/70/download":
			_, _ = w.Write(z1)
		case "/api/v1/mods/7/files/72/download":
			_, _ = w.Write(z2)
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
	report := func(args ...string) map[string]addonupd.Result {
		t.Helper()
		var rep OutdatedReport
		if err := json.Unmarshal([]byte(cli(t, append([]string{"addons", "outdated", "--json"}, args...)...)), &rep); err != nil {
			t.Fatal(err)
		}
		out := map[string]addonupd.Result{}
		for _, r := range rep.Addons {
			out[r.Name] = r
		}
		return out
	}
	rep := report()
	if d := rep["Details!"]; d.Status != addonupd.Current || d.FileID != 70 || d.Via != "archivum" {
		t.Fatalf("Details after install = %+v (a newer RETAIL file must not count)", d)
	}
	if p := rep["Polestar"]; p.Status != addonupd.Unlinked {
		t.Fatalf("Polestar = %+v", p)
	}
	// a new file appears: cached answer until --refresh
	newFile = true
	if d := report()["Details!"]; d.Status != addonupd.Current || listCalls != 1 {
		t.Fatalf("cached: %+v (%d list calls)", d, listCalls)
	}
	if d := report("--refresh")["Details!"]; d.Status != addonupd.Update || d.Latest == nil || d.Latest.ID != 72 {
		t.Fatalf("after refresh = %+v", d)
	}
	// the window: card data from the cached check, the Addons badge count
	app := wui.New(wui.Backend{Run: cliRun, LoadConfig: loadConfig, Version: "test",
		Running: func(string) (bool, int, bool) { return false, 0, true }})
	v, err := app.Addons("forever", "")
	if err != nil {
		t.Fatal(err)
	}
	cards := map[string]*wui.AddonUpdate{}
	for _, g := range v.Installed {
		cards[g.Name] = g.Update
	}
	if u := cards["Details!"]; u == nil || u.Status != addonupd.Update || u.Latest != "Details 2.0" || u.Main != "Details" || u.Created == "" {
		t.Fatalf("Details card update = %+v", u)
	}
	if u := cards["Polestar"]; u == nil || u.Status != addonupd.Unlinked {
		t.Fatalf("Polestar card update = %+v", u)
	}
	if al, err := app.AddonAlerts(); err != nil || al.Games["forever"].Updates != 1 || !al.Alert {
		t.Fatalf("alerts = %+v, %v", al, err)
	}
	if r := app.CheckAddonUpdates("forever"); r.Err != "" || r.Updates != 1 {
		t.Fatalf("CheckAddonUpdates = %+v", r)
	}
	if r := app.LinkAddon("forever", "Polestar", "https://www.curseforge.com/wow/addons/polestar"); !strings.Contains(r.Err, "Project ID") {
		t.Fatalf("window link with a page link = %+v", r)
	}
	out := cli(t, "addons", "outdated")
	if !strings.Contains(out, "update available") || !strings.Contains(out, "1 update(s)") || !strings.Contains(out, "addons link") {
		t.Errorf("table:\n%s", out)
	}
	// update: no terminal and no --yes -> refused; --yes installs file 72
	var buf bytes.Buffer
	if err := run([]string{"addons", "update", "Details"}, &buf, strings.NewReader("")); err == nil {
		t.Fatal("update without --yes and without a terminal went on")
	}
	out = cli(t, "addons", "update", "--all", "--yes")
	if !strings.Contains(out, "1 updated") || !strings.Contains(out, "Details: 1.0 -> 2.0") || !strings.Contains(out, "downloaded addon.zip") {
		t.Fatalf("update --all:\n%s", out)
	}
	if r := app.UpdateAddon("forever", "Details", false); r.Err != "" || !strings.Contains(r.Out, "up to date") || r.Queue != "" {
		t.Fatalf("window update after the update = %+v", r)
	}
	if b, _ := os.ReadFile(filepath.Join(addonsDir, "Details", "a.lua")); string(b) != "A=2.0" {
		t.Fatalf("Details not updated: %q", b)
	}
	if d := report("--offline")["Details!"]; d.Status != addonupd.Current || d.FileID != 72 {
		t.Fatalf("after update = %+v (want file 72 recorded)", d)
	}
	if out := cli(t, "addons", "update", "Details", "--yes"); !strings.Contains(out, "up to date") {
		t.Errorf("second update:\n%s", out)
	}
	// linking
	buf.Reset()
	if err := run([]string{"addons", "link", "Polestar", "https://www.curseforge.com/wow/addons/polestar"}, &buf, strings.NewReader("")); !errors.Is(err, ErrSlugLink) {
		t.Errorf("page link: %v", err)
	}
	if err := run([]string{"addons", "link", "Polestar", "9"}, &buf, strings.NewReader("")); err == nil || !strings.Contains(err.Error(), "no files") {
		t.Errorf("project without files: %v", err)
	}
	if err := run([]string{"addons", "link", "Details", "8"}, &buf, strings.NewReader("")); err == nil {
		t.Error("relinked an addon archivum installed from CurseForge")
	}
	if r := app.LinkAddon("forever", "polestar", "https://www.curseforge.com/projects/8"); r.Err != "" {
		t.Fatal(r.Err)
	}
	if p := report()["Polestar"]; p.Status != addonupd.Update || p.Via != "link" || p.ModID != 8 {
		t.Fatalf("linked Polestar = %+v", p)
	}
	if r := app.LinkAddon("forever", "Polestar", ""); r.Err != "" || !strings.Contains(r.Out, "Removed") {
		t.Fatalf("window unlink = %+v", r)
	}
	if p := report("--offline")["Polestar"]; p.Status != addonupd.Unlinked {
		t.Fatalf("after --remove = %+v", p)
	}
}

func TestParseProject(t *testing.T) {
	for raw, want := range map[string]int{
		"61284": 61284, " 61284 ": 61284,
		"https://www.curseforge.com/projects/61284":                     61284,
		"https://www.curseforge.com/projects/61284?x=1":                 61284,
		"www.curseforge.com/projects/61284/":                            61284,
		"https://www.curseforge.com/api/v1/mods/61284/files/9/download": 61284,
		"curseforge://install?addonId=61284&fileId=9801507":             61284,
	} {
		if got, err := parseProject(raw); err != nil || got != want {
			t.Errorf("%q -> %d, %v", raw, got, err)
		}
	}
	for _, raw := range []string{"0", "-3", "abc", "https://evil.example/projects/1", "https://www.curseforge.com/wow/addons/details", "https://www.curseforge.com/wow/addons/details/install/9"} {
		if got, err := parseProject(raw); err == nil {
			t.Errorf("%q accepted (%d)", raw, got)
		}
	}
}
