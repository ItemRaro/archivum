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
	"time"

	"github.com/ItemRaro/archivum/internal/addondl"
	"github.com/ItemRaro/archivum/internal/addons"
	"github.com/ItemRaro/archivum/internal/cffile"
	"github.com/ItemRaro/archivum/internal/testutil"
	"github.com/ItemRaro/archivum/internal/wui"
)

// No test talks to the real CurseForge: unless a test points cfFiles at
// its own server, file details are "unavailable" right away.
func init() { cfFiles = cffile.Client{BaseURL: "http://127.0.0.1:1"} }

// TestAddonInstallGameVersion: a CurseForge file made for another game
// version is refused before download (unless --any-version); a matching
// one is installed and addons.json keeps what CurseForge said about it,
// the game it went into and the .toc description.
func TestAddonInstallGameVersion(t *testing.T) {
	t.Setenv("ARCHIVUM_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	exe := testutil.Game(t) // WoW Forever, build 1.60.1.71139
	cli(t, "add", exe)
	addonsDir := filepath.Join(filepath.Dir(exe), "Interface", "AddOns")
	zip, _ := os.ReadFile(writeZip(t, map[string]string{
		"Details/Details.toc": "## Title: Details!\n## Version: 3\n## Notes: Damage |cffff0000meter|r\n## IconTexture: Interface\\AddOns\\Details\\logo\n",
		"Details/a.lua":       "A=1",
		// 1x1 red TGA (uncompressed, 24 bpp)
		"Details/logo.tga": string([]byte{0, 0, 2, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 0, 1, 0, 24, 0, 0, 0, 255}),
	}))
	downloads := 0
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/mods/7/files/70": // Forever + Retail
			_, _ = w.Write([]byte(`{"data":{"id":70,"projectId":7,"fileName":"Details-70.zip","dateModified":"2026-11-24T23:01:05Z","gameVersions":["1.60.1","12.1.5"]}}`))
		case "/api/v1/mods/7/files/71": // Classic Era only
			_, _ = w.Write([]byte(`{"data":{"id":71,"projectId":7,"fileName":"Details-71.zip","dateModified":"2026-11-20T10:00:00Z","gameVersions":["1.15.9"]}}`))
		case "/api/v1/mods/7/files/70/download", "/api/v1/mods/7/files/71/download":
			downloads++
			_, _ = w.Write(zip)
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

	var buf bytes.Buffer
	err := run([]string{"addons", "install", srv.URL + "/api/v1/mods/7/files/71/download", "--yes"}, &buf, strings.NewReader(""))
	if err == nil || !strings.Contains(err.Error(), "made for WoW 1.15.9, not for this game (forever 1.60.1.71139)") {
		t.Fatalf("Classic Era file: err %v\n%s", err, buf.String())
	}
	if ve := (*addons.GameVersionError)(nil); !errors.As(err, &ve) {
		t.Fatalf("Classic Era file: %T is not a GameVersionError", err)
	}
	if downloads != 0 {
		t.Fatal("refused file was downloaded")
	}
	if _, err := os.Stat(filepath.Join(addonsDir, "Details")); err == nil {
		t.Fatal("refused file installed")
	}
	out := cli(t, "addons", "install", srv.URL+"/api/v1/mods/7/files/71/download", "--yes", "--any-version")
	if !strings.Contains(out, "installing anyway (--any-version)") || !strings.Contains(out, "Installed: Details") {
		t.Fatalf("--any-version:\n%s", out)
	}
	out = cli(t, "addons", "install", srv.URL+"/api/v1/mods/7/files/70/download", "--yes")
	if !strings.Contains(out, "CurseForge file: Details-70.zip, updated 2026-11-2") || !strings.Contains(out, "for WoW 1.60.1, 12.1.5") {
		t.Fatalf("matching file:\n%s", out)
	}

	raw, err := os.ReadFile(filepath.Join(filepath.Dir(exe), "WTF", "archivum", "addons.json"))
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Addons []struct {
			Folder string `json:"folder"`
			Notes  string `json:"notes"`
			Icon   string `json:"icon"`
			Source *struct {
				Kind         string   `json:"kind"`
				ModID        int      `json:"mod_id"`
				FileID       int      `json:"file_id"`
				FileName     string   `json:"file_name"`
				Updated      string   `json:"updated"`
				GameVersions []string `json:"game_versions"`
				InstalledFor string   `json:"installed_for"`
				Page         string   `json:"page"`
			} `json:"source"`
		} `json:"addons"`
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatalf("addons.json: %v\n%s", err, raw)
	}
	i := 0
	for i < len(f.Addons) && f.Addons[i].Folder != "Details" {
		i++
	}
	if i == len(f.Addons) {
		t.Fatalf("no Details in addons.json:\n%s", raw)
	}
	a := f.Addons[i]
	s := a.Source
	if a.Notes != "Damage meter" || a.Icon != `Interface\AddOns\Details\logo` || s == nil {
		t.Fatalf("addon: %+v\n%s", a, raw)
	}
	if s.Kind != "curseforge" || s.ModID != 7 || s.FileID != 70 || s.FileName != "Details-70.zip" ||
		s.Updated != "2026-11-24T23:01:05Z" || strings.Join(s.GameVersions, ",") != "1.60.1,12.1.5" ||
		s.InstalledFor != "forever 1.60.1.71139" || s.Page != "https://www.curseforge.com/projects/7" {
		t.Fatalf("source: %+v", *s)
	}

	// the window's card data: description, icon, what CurseForge said
	app := wui.New(wui.Backend{Run: cliRun, LoadConfig: loadConfig, Version: "test",
		Running: func(string) (bool, int, bool) { return false, 0, true }})
	v, err := app.Addons("forever", "")
	if err != nil {
		t.Fatal(err)
	}
	var g *wui.AddonGroup
	for i := range v.Installed {
		if v.Installed[i].Name == "Details!" {
			g = &v.Installed[i]
		}
	}
	if g == nil || g.Notes != "Damage meter" || !strings.HasPrefix(g.Icon, "data:image/png;base64,") || g.Source == nil ||
		g.Source.InstalledFor != "forever 1.60.1.71139" || g.Source.Updated == "" || g.Source.Page != "https://www.curseforge.com/projects/7" ||
		strings.Join(g.Source.GameVersions, ",") != "1.60.1,12.1.5" {
		t.Fatalf("card: %+v", g)
	}
}

// TestAddonInstallTOCVersion: without CurseForge details the addon's own
// .toc (## Interface, every .toc of the folder) decides: made for another
// game version = refused (the window gets OtherVersion and may insist),
// no interface at all = installed with a note.
func TestAddonInstallTOCVersion(t *testing.T) {
	t.Setenv("ARCHIVUM_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	exe := testutil.Game(t) // WoW Forever, build 1.60.1.71139 = interface 160xx
	cli(t, "add", exe)
	addonsDir := filepath.Join(filepath.Dir(exe), "Interface", "AddOns")
	old := writeZip(t, map[string]string{
		"Old/Old.toc":               "## Title: Old\n## Interface: 11508\r\n",
		"Old/Old_Vanilla.toc":       "## Interface: 11508, 20506\n",
		"OldOptions/OldOptions.toc": "## Interface: 16001\n",
	})
	var buf bytes.Buffer
	err := run([]string{"addons", "install", old, "--yes"}, &buf, strings.NewReader(""))
	var ve *addons.GameVersionError
	// nothing to answer with (scripts, the window): refused, no question
	if !errors.As(err, &ve) || !strings.Contains(err.Error(), "the .toc of Old (interface 11508, 20506) is made for another game version, not for this game (forever 1.60.1.71139)") ||
		strings.Contains(buf.String(), "[y/N]") {
		t.Fatalf("old zip: err %v\n%s", err, buf.String())
	}
	if _, err := os.Stat(filepath.Join(addonsDir, "Old")); err == nil {
		t.Fatal("refused zip installed")
	}
	if _, err := os.Stat(filepath.Join(addonsDir, "OldOptions")); err == nil {
		t.Fatal("part of a refused zip installed")
	}

	// a terminal: warned and asked; "n" (or Enter) = not installed, "y" =
	// installed anyway
	asked := writeZip(t, map[string]string{"Asked/Asked.toc": "## Interface: 11508\n"})
	for _, tc := range []struct {
		answer    string
		installed bool
	}{{"n\n", false}, {"\n", false}, {"y\n", true}} {
		buf.Reset()
		err := run([]string{"addons", "install", asked}, &buf, strings.NewReader(tc.answer))
		out := buf.String()
		if !strings.Contains(out, "warning: the .toc of Asked (interface 11508) is made for another game version") ||
			!strings.Contains(out, "Install it anyway? [y/N]") {
			t.Fatalf("answer %q: not asked:\n%s", tc.answer, out)
		}
		_, serr := os.Stat(filepath.Join(addonsDir, "Asked"))
		if tc.installed {
			if err != nil || serr != nil || !strings.Contains(out, "Installing anyway.") || !strings.Contains(out, "Installed: Asked") {
				t.Fatalf("answer %q: err %v, stat %v\n%s", tc.answer, err, serr, out)
			}
		} else if !errors.As(err, &ve) || !strings.HasSuffix(err.Error(), "; not installed") || serr == nil {
			t.Fatalf("answer %q: err %v, stat %v\n%s", tc.answer, err, serr, out)
		}
	}
	// --dry-run never asks, it only reports
	buf.Reset()
	if err := run([]string{"addons", "install", old, "--dry-run"}, &buf, strings.NewReader("y\n")); !errors.As(err, &ve) || strings.Contains(buf.String(), "[y/N]") {
		t.Fatalf("dry run: err %v\n%s", err, buf.String())
	}

	// the window: preview refused with OtherVersion, "install anyway" works
	app := wui.New(wui.Backend{Run: cliRun, LoadConfig: loadConfig, Version: "test",
		Running: func(string) (bool, int, bool) { return false, 0, true }})
	if r := app.InstallZip("forever", old, true, "", false); !r.OtherVersion || r.Err == "" {
		t.Fatalf("window preview: %+v", r)
	}
	if r := app.InstallZip("forever", old, true, "", true); r.Err != "" || r.OtherVersion || !strings.Contains(r.Out, "installing anyway (--any-version)") {
		t.Fatalf("window preview, anyway: %+v", r)
	}
	if r := app.InstallZip("forever", old, false, "", true); r.Err != "" || r.Queue != "started" || !strings.Contains(app.QueueWait("forever", time.Minute).Out, "Installed: Old, OldOptions") {
		t.Fatalf("window install anyway: %+v", r)
	}
	// other errors are not version refusals
	if r := app.InstallZip("forever", filepath.Join(t.TempDir(), "none.zip"), true, "", false); r.Err == "" || r.OtherVersion {
		t.Fatalf("missing zip: %+v", r)
	}

	// one .toc for this game is enough (multi-flavor addons)
	multi := writeZip(t, map[string]string{
		"Multi/Multi.toc":          "## Interface: 120001\n",
		"Multi/Multi_Vanilla.toc":  "## Interface: 11508\n",
		"Multi/Multi_Mainline.toc": "## Interface: 120000, 16001\n",
	})
	out := cli(t, "addons", "install", multi, "--yes")
	if !strings.Contains(out, "Installed: Multi") || strings.Contains(out, "note:") || strings.Contains(out, "warning:") {
		t.Fatalf("multi-flavor zip:\n%s", out)
	}
	// no interface at all: can't be checked, installed with a note
	bare := writeZip(t, map[string]string{"Bare/Bare.toc": "## Title: Bare\n"})
	out = cli(t, "addons", "install", bare, "--yes")
	if !strings.Contains(out, "note: couldn't check which game version this addon is made for.") || !strings.Contains(out, "Installed: Bare") {
		t.Fatalf("zip without interface:\n%s", out)
	}
}

// TestAddonInstallCurseForgeDown: CurseForge's file details unavailable =
// the install still works, without the version check, and says so.
func TestAddonInstallCurseForgeDown(t *testing.T) {
	t.Setenv("ARCHIVUM_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	exe := testutil.Game(t)
	cli(t, "add", exe)
	zip, _ := os.ReadFile(writeZip(t, map[string]string{"Foo/Foo.toc": "## Title: Foo\n## Version: 1\n"}))
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/download") {
			_, _ = w.Write(zip)
			return
		}
		http.Error(w, "Forbidden", http.StatusForbidden)
	}))
	defer srv.Close()
	host := strings.TrimPrefix(srv.URL, "https://")
	oldDL, oldCF := addonDownloader, cfFiles
	addonDownloader = addondl.Downloader{Client: srv.Client(), Allowed: func(h string) bool { return h == host || h == "127.0.0.1" }}
	cfFiles = cffile.Client{BaseURL: srv.URL, HTTP: srv.Client()}
	defer func() { addonDownloader, cfFiles = oldDL, oldCF }()
	out := cli(t, "addons", "install", srv.URL+"/api/v1/mods/3/files/4/download", "--yes")
	for _, want := range []string{"CurseForge file details unavailable (curseforge: HTTP 403)", "couldn't check which game version", "Installed: Foo"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q:\n%s", want, out)
		}
	}
}
