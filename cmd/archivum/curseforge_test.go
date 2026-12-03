//go:build !windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestCurseForgeLinks: on saves the previous handler, off gives it back
// (mimeapps.list identical), and a second "on" doesn't lose it.
func TestCurseForgeLinks(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("ARCHIVUM_CONFIG", filepath.Join(dir, "config.json"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(dir, "data"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "cfg"))
	old := selfExe
	selfExe = func() (string, error) { return "/opt/archivum/archivum", nil }
	t.Cleanup(func() { selfExe = old })

	mimeapps := filepath.Join(dir, "cfg", "mimeapps.list")
	if err := os.MkdirAll(filepath.Dir(mimeapps), 0o755); err != nil {
		t.Fatal(err)
	}
	orig := "[Default Applications]\nx-scheme-handler/curseforge=curseforge-app.desktop\n"
	if err := os.WriteFile(mimeapps, []byte(orig), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := cli(t, "curseforge-links"); !strings.Contains(got, "off (handler: curseforge-app.desktop)") {
		t.Fatal(got)
	}
	if got := cli(t, "curseforge-links", "on"); !strings.Contains(got, "on (archivum") ||
		!strings.Contains(got, `given back on "off": curseforge-app.desktop`) {
		t.Fatal(got)
	}
	entry, err := os.ReadFile(filepath.Join(dir, "data", "applications", "archivum-curseforge.desktop"))
	if err != nil || !strings.Contains(string(entry), `Exec="/opt/archivum/archivum" --open-uri %u`) {
		t.Fatalf("desktop entry: %v\n%s", err, entry)
	}
	// Turning it on again keeps the saved previous handler.
	if got := cli(t, "curseforge-links", "on"); !strings.Contains(got, `given back on "off": curseforge-app.desktop`) {
		t.Fatal(got)
	}
	if got := cli(t, "curseforge-links", "off"); !strings.Contains(got, "off (handler: curseforge-app.desktop)") {
		t.Fatal(got)
	}
	if data, _ := os.ReadFile(mimeapps); string(data) != orig {
		t.Fatalf("not given back:\n%s", data)
	}
	if got := cli(t, "config"); strings.Contains(got, "curseforge") {
		t.Fatal(got)
	}
	data, _ := os.ReadFile(filepath.Join(dir, "config.json"))
	if strings.Contains(string(data), "curseforge_prev_handler") {
		t.Fatalf("prev handler kept after off:\n%s", data)
	}
}
