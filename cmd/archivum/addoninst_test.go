package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ItemRaro/archivum/internal/addonqueue"
	"github.com/ItemRaro/archivum/internal/addons"
	"github.com/ItemRaro/archivum/internal/testutil"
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
	// Only archivum's addon list changes in WTF (it records the installs);
	// saved settings and everything else stay as they were.
	after := snapshot(t, filepath.Join(filepath.Dir(exe), "WTF"))
	delete(after, filepath.Join(filepath.Dir(exe), "WTF", "archivum", "addons.json"))
	delete(wtfBefore, filepath.Join(filepath.Dir(exe), "WTF", "archivum", "addons.json"))
	if !reflect.DeepEqual(after, wtfBefore) {
		t.Fatal("WTF changed")
	}
}

// TestAddonsInstallRecordsSource: installs from a zip and from the queue
// are recorded in WTF/archivum/addons.json (zip name, checksum, link);
// reinstalling the same zip keeps the record (and the file) unchanged, and
// an addon changed by hand loses its record.
func TestAddonsInstallRecordsSource(t *testing.T) {
	t.Setenv("ARCHIVUM_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	exe := testutil.Game(t)
	cli(t, "add", exe)
	addonsDir := filepath.Join(filepath.Dir(exe), "Interface", "AddOns")
	list := filepath.Join(filepath.Dir(exe), "WTF", "archivum", "addons.json")
	z := writeZip(t, map[string]string{
		"Details/Details.toc":         "## Title: Details!\n## Version: 2\n",
		"Details_Opt/Details_Opt.toc": "## Title: Details Options\n## Version: 2\n",
	})
	sum, err := addonqueue.FileSHA256(z)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := run([]string{"addons", "install", z, "--source", "javascript:alert(1)"}, &out, strings.NewReader("")); err == nil {
		t.Fatal("bad --source accepted: " + out.String())
	}
	cli(t, "addons", "install", z, "--source",
		"https://www.curseforge.com/api/v1/mods/61284/files/9801507/download")
	got := readSources(t, list)
	for _, f := range []string{"Details", "Details_Opt"} {
		s := got[f]
		if s == nil || s.Kind != addons.SourceCurseForge || s.ModID != 61284 || s.FileID != 9801507 ||
			s.SHA256 != sum || s.File != "x.zip" || s.Installed.IsZero() {
			t.Fatalf("%s: %+v", f, s)
		}
	}
	first, _ := os.ReadFile(list)
	time.Sleep(1100 * time.Millisecond) // records keep whole seconds
	// Same zip + same link again: nothing to record, file byte-identical.
	cli(t, "addons", "install", z, "--yes", "--source",
		"https://www.curseforge.com/api/v1/mods/61284/files/9801507/download")
	if again, _ := os.ReadFile(list); !bytes.Equal(first, again) {
		t.Fatal("same install rewrote addons.json")
	}
	// Plain zip (no link) through the queue.
	z2 := writeZip(t, map[string]string{"Grid/Grid.toc": "## Version: 5\n"})
	cli(t, "addons", "install", z2, "--queue")
	cli(t, "addons", "queue", "--run")
	if s := readSources(t, list)["Grid"]; s == nil || s.Kind != addons.SourceZip || s.Link != "" || s.File != "x.zip" {
		t.Fatalf("queued: %+v", s)
	}
	// Updated by hand (version changed): the record goes on the next backup.
	if err := os.WriteFile(filepath.Join(addonsDir, "Details", "Details.toc"), []byte("## Version: 3\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cli(t, "backup")
	got = readSources(t, list)
	if got["Details"] != nil || got["Details_Opt"] == nil || got["Grid"] == nil {
		t.Fatalf("after manual update: %+v", got)
	}
	// An addon-only change is a change: a new backup, not "Nothing changed".
	if err := os.WriteFile(filepath.Join(addonsDir, "Grid", "Grid.toc"), []byte("## Version: 6\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out := cli(t, "backup"); !strings.HasPrefix(out, "Saved ") {
		t.Fatal(out)
	}
	if out := cli(t, "backup"); !strings.HasPrefix(out, "Nothing changed") {
		t.Fatal("second backup: " + out)
	}
}

func readSources(t *testing.T, p string) map[string]*addons.Source {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Addons []addons.Addon `json:"addons"`
	}
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}
	m := map[string]*addons.Source{}
	for _, a := range f.Addons {
		m[a.Folder] = a.Source
	}
	return m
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
