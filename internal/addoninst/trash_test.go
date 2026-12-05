package addoninst

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestPruneTrash: only archivum's own <time> dirs older than the limit go;
// newer ones, foreign names, files and symlinks (even to old-looking
// targets) stay, and nothing outside the trash is followed.
func TestPruneTrash(t *testing.T) {
	iface := t.TempDir()
	addonsDir := filepath.Join(iface, "AddOns")
	root := filepath.Join(iface, TrashName)
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	mkdir := func(name string) {
		if err := os.MkdirAll(filepath.Join(root, name, "Addon"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name, "Addon", "a.lua"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := PruneTrash(addonsDir, time.Hour, now); err != nil || got != nil {
		t.Fatalf("no trash: %v %v", got, err)
	}
	mkdir("2026-10-01_120000Z")   // 65 days: goes
	mkdir("2026-10-01_120000Z-2") // same second, second op: goes
	mkdir("2026-11-30_120000Z")   // 5 days: stays
	mkdir("keep-me")              // not ours
	mkdir("2026-10-01_120000Z-x") // not ours
	// A symlink named like a trash dir, pointing at a precious old dir.
	precious := filepath.Join(t.TempDir(), "precious")
	if err := os.MkdirAll(precious, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(precious, filepath.Join(root, "2026-01-01_000000Z")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "2026-01-02_000000Z"), []byte("file"), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := PruneTrash(addonsDir, 30*24*time.Hour, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != "2026-10-01_120000Z" || got[1] != "2026-10-01_120000Z-2" {
		t.Fatalf("deleted %v", got)
	}
	for _, keep := range []string{"2026-11-30_120000Z", "keep-me", "2026-10-01_120000Z-x", "2026-01-01_000000Z", "2026-01-02_000000Z"} {
		if _, err := os.Lstat(filepath.Join(root, keep)); err != nil {
			t.Fatalf("%s removed: %v", keep, err)
		}
	}
	if _, err := os.Stat(precious); err != nil {
		t.Fatal("symlink target removed")
	}
	if _, err := PruneTrash(addonsDir, 0, now); err == nil {
		t.Fatal("zero age accepted")
	}
}
