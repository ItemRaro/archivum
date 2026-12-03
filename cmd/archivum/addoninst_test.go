package main

import (
	"archive/zip"
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"shiva.ddns.net/aerona-bot/archivum/internal/testutil"
)

func writeZip(t *testing.T, files map[string]string) string {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for n, d := range files {
		w, err := zw.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(d)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "x.zip")
	if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestAddonsInstallUninstall(t *testing.T) {
	t.Setenv("ARCHIVUM_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	exe := testutil.Game(t)
	cli(t, "add", exe)
	addonsDir := filepath.Join(filepath.Dir(exe), "Interface", "AddOns")
	wtfBefore := snapshot(t, filepath.Join(filepath.Dir(exe), "WTF"))

	z := writeZip(t, map[string]string{
		"Details/Details.toc": "## Title: Details!\n## Version: 2\n",
		"Details/a.lua":       "A=1",
	})
	if out := cli(t, "addons", "install", z, "--dry-run"); !strings.Contains(out, "Details") || !strings.Contains(out, "(new)") ||
		!strings.HasPrefix(out, "Addon: Details!\n") {
		t.Fatal(out)
	}
	if _, err := os.Stat(filepath.Join(addonsDir, "Details")); err == nil {
		t.Fatal("dry run installed")
	}
	cli(t, "addons", "install", z)
	if out := cli(t, "addons"); !strings.Contains(out, "Details!") {
		t.Fatal(out)
	}
	// Replacing asks; "n" keeps the old folder, --yes replaces.
	var out bytes.Buffer
	if err := run([]string{"addons", "install", z}, &out, strings.NewReader("n\n")); err == nil {
		t.Fatal("answering no must abort")
	}
	if got := cli(t, "addons", "install", z, "--yes"); !strings.Contains(got, "Old folders moved to:") {
		t.Fatal(got)
	}
	if got := cli(t, "addons", "uninstall", "Details", "--yes"); !strings.Contains(got, "archivum-trash") {
		t.Fatal(got)
	}
	if _, err := os.Stat(filepath.Join(addonsDir, "Details")); err == nil {
		t.Fatal("still installed")
	}
	trash, _ := filepath.Glob(filepath.Join(filepath.Dir(addonsDir), "archivum-trash", "*", "Details", "a.lua"))
	if len(trash) != 2 {
		t.Fatalf("trash: %q", trash)
	}
	bad := writeZip(t, map[string]string{"Evil/Evil.toc": "x", "Evil/../../../x.lua": "x"})
	if err := run([]string{"addons", "install", bad, "--yes"}, &out, strings.NewReader("")); err == nil {
		t.Fatal("hostile zip accepted")
	}
	if err := run([]string{"addons", "uninstall", "../WTF", "--yes"}, &out, strings.NewReader("")); err == nil {
		t.Fatal("path accepted as folder")
	}
	if after := snapshot(t, filepath.Join(filepath.Dir(exe), "WTF")); !reflect.DeepEqual(after, wtfBefore) {
		t.Fatal("WTF changed")
	}
}

// snapshot maps every file under root to its content.
func snapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	m := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		m[p] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return m
}
