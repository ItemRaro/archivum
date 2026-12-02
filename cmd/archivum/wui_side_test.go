package main

import (
	"path/filepath"
	"strings"
	"testing"

	"shiva.ddns.net/aerona-bot/archivum/internal/wui"
)

// TestWailsSideCompact checks that the collapsed side menu is remembered:
// the toggle saves it in the config and the next window starts collapsed.
func TestWailsSideCompact(t *testing.T) {
	t.Setenv("ARCHIVUM_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	newApp := func() *wui.App {
		return wui.New(wui.Backend{Run: cliRun, LoadConfig: loadConfig, Version: "test"})
	}
	if b := newApp().Init(); b.SideCompact {
		t.Fatal("collapsed by default")
	}
	if out := cli(t, "config"); !strings.Contains(out, "side-menu:   full") {
		t.Fatal(out)
	}
	if r := newApp().SetSideCompact(true); r.Err != "" {
		t.Fatal(r.Err)
	}
	if b := newApp().Init(); !b.SideCompact {
		t.Fatal("collapsed state not remembered")
	}
	if out := cli(t, "config"); !strings.Contains(out, "side-menu:   compact") {
		t.Fatal(out)
	}
	if r := newApp().SetSideCompact(false); r.Err != "" {
		t.Fatal(r.Err)
	}
	if b := newApp().Init(); b.SideCompact {
		t.Fatal("expanded state not saved")
	}
	if _, err := runErr("config", "side-menu", "tiny"); err == nil {
		t.Fatal("accepted a bad side-menu value")
	}
}
