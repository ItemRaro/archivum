//go:build !windows

package urihandler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEnableDisable(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "cfg"))
	mimeapps := filepath.Join(home, "cfg", "mimeapps.list")
	if err := os.MkdirAll(filepath.Dir(mimeapps), 0o755); err != nil {
		t.Fatal(err)
	}
	orig := "[Added Associations]\nx-scheme-handler/curseforge=other.desktop;\n\n[Default Applications]\n" +
		"text/html=firefox.desktop\nx-scheme-handler/curseforge=curseforge-app.desktop\nimage/png=eog.desktop\n"
	if err := os.WriteFile(mimeapps, []byte(orig), 0o644); err != nil {
		t.Fatal(err)
	}
	exe := `/opt/my "apps"/archivum $x`
	prev, err := Enable(exe)
	if err != nil || prev != "curseforge-app.desktop" {
		t.Fatalf("enable: %q %v", prev, err)
	}
	st, err := Status()
	if err != nil || !st.On || st.Current != DesktopID {
		t.Fatalf("status on: %+v %v", st, err)
	}
	data, _ := os.ReadFile(mimeapps)
	for _, keep := range []string{"text/html=firefox.desktop", "image/png=eog.desktop", "x-scheme-handler/curseforge=other.desktop;"} {
		if !strings.Contains(string(data), keep) {
			t.Fatalf("lost %q:\n%s", keep, data)
		}
	}
	entry, err := os.ReadFile(filepath.Join(home, "data", "applications", DesktopID))
	if err != nil || !strings.Contains(string(entry), `Exec="/opt/my \"apps\"/archivum \$x" --open-uri %u`) ||
		!strings.Contains(string(entry), "MimeType=x-scheme-handler/curseforge;") {
		t.Fatalf("desktop entry: %v\n%s", err, entry)
	}
	// Enabling again keeps reporting no new "previous" (it's ours).
	if p, err := Enable(exe); err != nil || p != "" {
		t.Fatalf("enable again: %q %v", p, err)
	}
	if err := Disable(prev); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(mimeapps)
	if string(data) != orig {
		t.Fatalf("not restored:\n%s\nwant:\n%s", data, orig)
	}
	if _, err := os.Stat(filepath.Join(home, "data", "applications", DesktopID)); !os.IsNotExist(err) {
		t.Fatalf("desktop entry left: %v", err)
	}
	if st, _ := Status(); st.On {
		t.Fatal("still on")
	}
}

func TestEnableFreshAndUserChanged(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "cfg"))
	prev, err := Enable("/usr/bin/archivum")
	if err != nil || prev != "" {
		t.Fatalf("enable: %q %v", prev, err)
	}
	mimeapps := filepath.Join(home, "cfg", "mimeapps.list")
	data, _ := os.ReadFile(mimeapps)
	if string(data) != "[Default Applications]\nx-scheme-handler/curseforge="+DesktopID+"\n" {
		t.Fatalf("fresh:\n%s", data)
	}
	if err := Disable(""); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(mimeapps); strings.Contains(string(data), "curseforge") {
		t.Fatalf("left behind:\n%s", data)
	}
	// The user picked another app meanwhile: Disable doesn't touch it.
	if _, err := Enable("/usr/bin/archivum"); err != nil {
		t.Fatal(err)
	}
	if _, err := setDefault(mimeapps, "mine.desktop"); err != nil {
		t.Fatal(err)
	}
	if err := Disable("old.desktop"); err != nil {
		t.Fatal(err)
	}
	if cur, _ := getDefault(mimeapps); cur != "mine.desktop" {
		t.Fatalf("user's choice overwritten: %q", cur)
	}
}
