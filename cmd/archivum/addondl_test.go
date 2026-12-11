package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ItemRaro/archivum/internal/addondl"
	"github.com/ItemRaro/archivum/internal/testutil"
	"github.com/ItemRaro/archivum/internal/wui"
)

// TestAddonsInstallLink: install from a link = download into the data
// folder's downloads/, the normal zip checks, then the download is gone.
func TestAddonsInstallLink(t *testing.T) {
	cfgDir := t.TempDir()
	t.Setenv("ARCHIVUM_CONFIG", filepath.Join(cfgDir, "config.json"))
	exe := testutil.Game(t)
	cli(t, "add", exe)
	addonsDir := filepath.Join(filepath.Dir(exe), "Interface", "AddOns")

	good, _ := os.ReadFile(writeZip(t, map[string]string{
		"Details/Details.toc": "## Title: Details!\n## Version: 3\n",
		"Details/a.lua":       "A=1",
	}))
	evil, _ := os.ReadFile(writeZip(t, map[string]string{"Evil/Evil.toc": "x", "Evil/../../x.lua": "x"}))
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/mods/1/files/2/download.zip":
			http.Redirect(w, r, "/files/1/2/Details-v3.zip", http.StatusTemporaryRedirect)
		case "/files/1/2/Details-v3.zip":
			_, _ = w.Write(good)
		case "/evil.zip":
			_, _ = w.Write(evil)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	host := strings.TrimPrefix(srv.URL, "https://")
	old := addonDownloader
	addonDownloader = addondl.Downloader{Client: srv.Client(), Allowed: func(h string) bool { return h == host || h == "127.0.0.1" }}
	defer func() { addonDownloader = old }()

	out := cli(t, "addons", "install", srv.URL+"/api/v1/mods/1/files/2/download.zip")
	for _, want := range []string{"Downloaded Details-v3.zip", "Details-v3.zip: 1 addon folder(s)", "Installed: Details"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
	if _, err := os.Stat(filepath.Join(addonsDir, "Details", "a.lua")); err != nil {
		t.Fatal(err)
	}
	// download only: the file stays for the window to preview + install
	out = cli(t, "addons", "download", srv.URL+"/files/1/2/Details-v3.zip")
	i := strings.Index(out, "Saved to: ")
	if i < 0 {
		t.Fatal(out)
	}
	saved := strings.TrimSpace(out[i+len("Saved to: "):])
	if filepath.Base(saved) != "Details-v3.zip" || !strings.HasPrefix(saved, filepath.Join(cfgDir, "downloads")) {
		t.Fatalf("saved %q", saved)
	}
	// the window: FetchAddon downloads once, then the local zip is used
	a := wui.New(wui.Backend{Run: cliRun, LoadConfig: loadConfig, Version: "test",
		Running: func(string) (bool, int, bool) { return false, 0, true }})
	f := a.FetchAddon(" " + srv.URL + "/files/1/2/Details-v3.zip ")
	if f.Err != "" || filepath.Base(f.Path) != "Details-v3.zip" {
		t.Fatalf("fetch: %+v", f)
	}
	games, err := a.Games()
	if err != nil || len(games) != 1 {
		t.Fatal(games, err)
	}
	if r := a.InstallZip(games[0].Name, f.Path, false, "", false); r.Err != "" || !strings.Contains(a.QueueWait(games[0].Name, time.Minute).Out, "Old folders moved to") {
		t.Fatalf("install fetched: %+v", r)
	}
	if f := a.FetchAddon("https://www.curseforge.com/wow/addons/x/install/1"); f.Err == "" || f.Path != "" {
		t.Fatalf("install page: %+v", f)
	}
	// hostile zip from a link: refused and nothing left in downloads/
	if err := os.RemoveAll(filepath.Join(cfgDir, "downloads")); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := run([]string{"addons", "install", srv.URL + "/evil.zip", "--yes"}, &buf, strings.NewReader("")); err == nil {
		t.Fatalf("hostile zip accepted:\n%s", buf.String())
	}
	// the real policy refuses other hosts and Install page links
	addonDownloader = old
	for _, link := range []string{srv.URL + "/evil.zip", "https://www.curseforge.com/wow/addons/details/install/7144399"} {
		buf.Reset()
		if err := run([]string{"addons", "install", link}, &buf, strings.NewReader("")); err == nil {
			t.Fatalf("%s accepted", link)
		}
	}
	if ents, _ := os.ReadDir(filepath.Join(cfgDir, "downloads")); len(ents) != 0 {
		t.Fatalf("downloads left: %v", ents)
	}
	if _, err := os.Stat(filepath.Join(addonsDir, "Evil")); err == nil {
		t.Fatal("Evil installed")
	}
}
