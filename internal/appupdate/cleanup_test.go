package appupdate

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCleanup(t *testing.T) {
	now := time.Now()
	for _, goos := range []string{"windows", "linux"} {
		t.Run(goos, func(t *testing.T) {
			dir := t.TempDir()
			write := func(name string, age time.Duration) string {
				p := filepath.Join(dir, name)
				if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
					t.Fatal(err)
				}
				if err := os.Chtimes(p, now.Add(-age), now.Add(-age)); err != nil {
					t.Fatal(err)
				}
				return p
			}
			exe := write("archivum.exe", 0)
			old := write("archivum.exe.old", 0)
			stale := write(".archivum-update-123", 25*time.Hour)
			fresh := write(".archivum-update-456", time.Hour) // maybe another process mid-update
			other := write("archivum-notes.old", 48*time.Hour)
			if err := os.Mkdir(filepath.Join(dir, ".archivum-update-dir"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := Cleanup(exe, goos, now); err != nil {
				t.Fatal(err)
			}
			gone := func(p string) bool { _, err := os.Stat(p); return errors.Is(err, os.ErrNotExist) }
			if gone(exe) || gone(fresh) || gone(other) || gone(filepath.Join(dir, ".archivum-update-dir")) {
				t.Fatal("cleanup removed something it must keep")
			}
			if !gone(stale) {
				t.Fatal("stale download kept")
			}
			if gone(old) != (goos == "windows") {
				t.Fatalf("%s: .old removed = %v", goos, gone(old))
			}
			// Nothing left to do: a second run is a no-op without errors.
			if err := Cleanup(exe, goos, now); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestCleanupSymlinkedExe(t *testing.T) {
	now := time.Now()
	realDir := t.TempDir()
	links := t.TempDir()
	exe := filepath.Join(realDir, "archivum.exe")
	if err := os.WriteFile(exe, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exe+".old", []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(links, "archivum.exe")
	if err := os.Symlink(exe, link); err != nil {
		t.Skip("no symlinks:", err)
	}
	// Leftover next to the link (not the real binary) must stay.
	decoy := link + ".old"
	if err := os.WriteFile(decoy, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Cleanup(link, "windows", now); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(exe + ".old"); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("old binary next to the real exe kept")
	}
	if _, err := os.Stat(decoy); err != nil {
		t.Fatal("file next to the symlink removed:", err)
	}
}
