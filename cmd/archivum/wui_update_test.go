package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ItemRaro/archivum/internal/appupdate"
	"github.com/ItemRaro/archivum/internal/wui"
)

// TestWailsUpdate: Settings > General "Check for a new version" and
// "Update to X" go through `archivum update`; errors come back in the
// answer instead of failing the page.
func TestWailsUpdate(t *testing.T) {
	t.Setenv("ARCHIVUM_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	bin := []byte("new archivum")
	exe := fakeUpdates(t, "0.6.0", bin)
	version = "0.5.2"
	a := wui.New(wui.Backend{Run: cliRun, LoadConfig: loadConfig, Version: version})

	u := a.UpdateCheck()
	if u.Error != "" || !u.Newer || !u.CanApply || u.Latest != "0.6.0" || u.Current != "0.5.2" {
		t.Fatalf("check: %+v", u)
	}
	if r := a.UpdateInstall(); r.Err != "" || !strings.Contains(r.Out, "Updated to 0.6.0") || strings.Contains(r.Out, "Restart archivum") {
		t.Fatalf("install: %+v", r)
	}
	if got, _ := os.ReadFile(exe); string(got) != string(bin) {
		t.Fatalf("binary = %q", got)
	}

	updateClient = func() *appupdate.Client { return &appupdate.Client{URL: ""} }
	if u := a.UpdateCheck(); u.Error == "" || u.Newer {
		t.Fatalf("updates off: %+v", u)
	}
}
