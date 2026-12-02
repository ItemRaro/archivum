//go:build !windows

package main

import (
	"path/filepath"
	"strings"
	"testing"

	"shiva.ddns.net/aerona-bot/archivum/internal/wui"
)

// TestWailsCurseForgeLinks: the Settings > Addons switch drives the CLI
// (status follows), and a link archivum was started with is handed to the
// page once.
func TestWailsCurseForgeLinks(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("ARCHIVUM_CONFIG", filepath.Join(dir, "config.json"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(dir, "data"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "cfg"))
	old := selfExe
	selfExe = func() (string, error) { return "/opt/archivum/archivum", nil }
	t.Cleanup(func() { selfExe = old })

	var warned []string
	link := "curseforge://install?addonId=61284&fileId=9801507"
	a := wui.New(wui.Backend{Run: cliRun, LoadConfig: loadConfig, Version: "test", OpenURI: "  " + link + "\n",
		Warn: func(m string) { warned = append(warned, m) }})
	if st := a.CurseForgeLinks(); st.On || st.Err != "" || st.Current != "" {
		t.Fatalf("fresh: %+v", st)
	}
	if r := a.SetCurseForgeLinks(true); r.Err != "" || !strings.Contains(r.Out, "CurseForge links: on") {
		t.Fatalf("on: %+v", r)
	}
	if st := a.CurseForgeLinks(); !st.On || st.Current != "archivum-curseforge.desktop" || !strings.HasSuffix(st.Where, "mimeapps.list") {
		t.Fatalf("after on: %+v", st)
	}
	if r := a.SetCurseForgeLinks(false); r.Err != "" {
		t.Fatal(r.Err)
	}
	if st := a.CurseForgeLinks(); st.On {
		t.Fatalf("after off: %+v", st)
	}
	if got := a.TakeURI(); got != link {
		t.Fatalf("TakeURI = %q", got)
	}
	if got := a.TakeURI(); got != "" {
		t.Fatalf("link handed out twice: %q", got)
	}
	if len(warned) != 1 || !strings.Contains(warned[0], link) {
		t.Fatalf("raw link not logged: %q", warned)
	}
	// The window's install path accepts the link: it parses to the API link.
	if _, err := runErr("addons", "download", "curseforge://install?fileId=1"); err == nil ||
		!strings.Contains(err.Error(), "numeric addon id") {
		t.Fatalf("link without addon id: %v", err)
	}
}
