package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"shiva.ddns.net/aerona-bot/archivum/internal/testutil"
	"shiva.ddns.net/aerona-bot/archivum/internal/wui"
)

// TestBackupOrigin: backups carry the device that made them; a copy on
// another PC is shown as "from <name>" there and as this PC's here.
func TestBackupOrigin(t *testing.T) {
	exe := testutil.Game(t)
	dirA, dirB := t.TempDir(), t.TempDir()
	backend := func() wui.Backend {
		return wui.Backend{Run: cliRun, LoadConfig: loadConfig, Version: "test",
			Running: func(string) (bool, int, bool) { return false, 0, true }}
	}

	t.Setenv("ARCHIVUM_CONFIG", filepath.Join(dirA, "config.json"))
	cli(t, "add", exe, "--name", "wow")
	cli(t, "device", "set", "--name", "raid-pc")
	cli(t, "backup", "--note", "from A")
	if out := cli(t, "show", "latest"); !strings.Contains(out, "PC:         raid-pc (this PC)") {
		t.Fatal(out)
	}
	items, err := wui.New(backend()).Backups("wow")
	if err != nil || len(items) != 1 || !items[0].Here || items[0].From != "raid-pc" {
		t.Fatalf("A: %+v %v", items, err)
	}

	// PC B: own install id; A's backup arrives in its backup folder.
	t.Setenv("ARCHIVUM_CONFIG", filepath.Join(dirB, "config.json"))
	cli(t, "add", exe, "--name", "wow")
	cli(t, "device", "set", "--name", "work-pc")
	copyTree(t, filepath.Join(dirA, "backups"), filepath.Join(dirB, "backups"))
	cli(t, "backup", "--force", "--note", "from B")
	items, err = wui.New(backend()).Backups("wow")
	if err != nil || len(items) != 2 {
		t.Fatalf("B: %+v %v", items, err)
	}
	for _, it := range items {
		wantHere := it.Note == "from B"
		if it.Here != wantHere || (wantHere && it.From != "work-pc") || (!wantHere && it.From != "raid-pc") {
			t.Fatalf("B item %+v", it)
		}
	}
	if out := cli(t, "show", "2"); !strings.Contains(out, "PC:         raid-pc (another PC)") {
		t.Fatal(out)
	}
	if out := cli(t, "list"); !strings.Contains(out, " PC ") || !strings.Contains(out, "raid-pc  from A") ||
		!strings.Contains(out, "this     from B") {
		t.Fatal(out)
	}
}

func copyTree(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}
