package main

import (
	"encoding/json"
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
)

// TestAddonMatchBackup: the check always reads the version in the AddOns
// folder, compares it with the newest backup and CurseForge, and
// `addons match-backup` puts the backup's exact file back (through the
// queue); an addon without a CurseForge link is pointed at `addons link`.
func TestAddonMatchBackup(t *testing.T) {
	t.Setenv("ARCHIVUM_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	exe := testutil.Game(t)
	cli(t, "add", exe)
	addonsDir := filepath.Join(filepath.Dir(exe), "Interface", "AddOns")
	zipV := func(v string) []byte {
		b, _ := os.ReadFile(writeZip(t, map[string]string{"Details/Details.toc": "## Title: Details!\n## Version: " + v + "\n", "Details/a.lua": "A=" + v}))
		return b
	}
	z1, z2 := zipV("1.0"), zipV("2.0")
	if err := os.MkdirAll(filepath.Join(addonsDir, "Polestar"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(addonsDir, "Polestar", "Polestar.toc"), []byte("## Title: Polestar\n## Version: 0.4.4\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/mods/7/files/70":
			_, _ = w.Write([]byte(`{"data":{"id":70,"projectId":7,"fileName":"Details-1.0.zip","gameVersions":["1.60.1"]}}`))
		case "/api/v1/mods/7/files/72":
			_, _ = w.Write([]byte(`{"data":{"id":72,"projectId":7,"fileName":"Details-2.0.zip","gameVersions":["1.60.1"]}}`))
		case "/api/v1/mods/7/files":
			_, _ = w.Write([]byte(`{"data":[{"id":72,"projectId":7,"displayName":"Details 2.0","fileName":"Details-2.0.zip","dateCreated":"2026-12-03T00:00:00Z","gameVersions":["1.60.1"],"releaseType":1},
{"id":70,"projectId":7,"displayName":"Details 1.0","fileName":"Details-1.0.zip","dateCreated":"2026-12-01T00:00:00Z","gameVersions":["1.60.1"],"releaseType":1}]}`))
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
	cli(t, "backup", "--note", "with Details 1.0")
	report := func(args ...string) (OutdatedReport, map[string]addonupd.Result) {
		t.Helper()
		var rep OutdatedReport
		if err := json.Unmarshal([]byte(cli(t, append([]string{"addons", "outdated", "--json"}, args...)...)), &rep); err != nil {
			t.Fatal(err)
		}
		m := map[string]addonupd.Result{}
		for _, r := range rep.Addons {
			m[r.Name] = r
		}
		return rep, m
	}
	if _, m := report(); m["Details!"].Backup == nil || !m["Details!"].Backup.Same || m["Polestar"].Backup == nil || !m["Polestar"].Backup.Same {
		t.Fatalf("right after the backup everything matches: %+v / %+v", m["Details!"].Backup, m["Polestar"].Backup)
	}
	cli(t, "addons", "update", "--all", "--yes", "--refresh")

	// someone edits the folder by hand: the check shows the folder's
	// version, not the one archivum recorded
	toc := filepath.Join(addonsDir, "Details", "Details.toc")
	if err := os.WriteFile(toc, []byte("## Title: Details!\n## Version: 2.0-hotfix\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rep, m := report()
	d := m["Details!"]
	if d.Version != "2.0-hotfix" || d.FileID != 0 || d.Backup == nil || d.Backup.Same || d.Backup.Version != "1.0" ||
		d.Backup.File == nil || d.Backup.File.ID != 70 || rep.Differ != 1 || rep.Match != 1 {
		t.Fatalf("after a manual change: %+v backup %+v (report %+v)", d, d.Backup, rep)
	}
	out := cli(t, "addons", "outdated")
	for _, want := range []string{"INSTALLED (AddOns)", "BACKUP", "2.0-hotfix", "1 addon(s) differ, 1 can be matched", "addons match-backup",
		"Not tied to CurseForge (no update check, no backup match): Baganator, Polestar"} {
		if !strings.Contains(out, want) {
			t.Errorf("outdated misses %q:\n%s", want, out)
		}
	}
	out = cli(t, "addons", "match-backup", "Details", "--yes")
	for _, want := range []string{"Match backup: Details! 2.0-hotfix -> Details-1.0.zip", "downloaded addon.zip", "Details: 2.0-hotfix -> 1.0",
		"1 matched to the backup"} {
		if !strings.Contains(out, want) {
			t.Errorf("match-backup misses %q:\n%s", want, out)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(addonsDir, "Details", "a.lua")); string(b) != "A=1.0" {
		t.Fatalf("Details not back to 1.0: %q", b)
	}
	if _, m := report("--offline"); m["Details!"].FileID != 70 || !m["Details!"].Backup.Same {
		t.Fatalf("after matching: %+v", m["Details!"])
	}
	// an unlinked addon the backup lists: nothing to download, link first
	cli(t, "addons", "uninstall", "Polestar", "--yes")
	if _, err := runErr("addons", "match-backup", "Polestar", "--yes"); err == nil || !strings.Contains(err.Error(), "no CurseForge file") {
		t.Fatalf("unlinked missing addon: %v", err)
	}
	if out := cli(t, "addons", "match-backup", "--all", "--yes"); !strings.Contains(out, "Nothing to match") {
		t.Fatalf("--all with nothing to do:\n%s", out)
	}
}
