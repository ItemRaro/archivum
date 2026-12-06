package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ItemRaro/archivum/internal/testutil"
	"github.com/ItemRaro/archivum/internal/wtflock"
)

// writeLock fakes another archivum holding the game's lock.
func writeLock(t *testing.T, wtfDir string, pid int) string {
	t.Helper()
	host, _ := os.Hostname()
	data, err := json.Marshal(wtflock.Info{PID: pid, Host: host, Op: "backup", Started: time.Now().UTC()})
	if err != nil {
		t.Fatal(err)
	}
	p := wtflock.Path(wtfDir)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestWTFLock(t *testing.T) {
	t.Setenv("ARCHIVUM_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	exe := testutil.Game(t)
	cli(t, "add", exe)
	wtfDir := filepath.Join(filepath.Dir(exe), "WTF")
	lockFile := wtflock.Path(wtfDir)
	cli(t, "backup")
	if _, err := os.Stat(lockFile); !os.IsNotExist(err) {
		t.Fatal("backup left its lock behind")
	}
	z := writeZip(t, map[string]string{"Grid/Grid.toc": "## Version: 5\n"})
	cli(t, "addons", "install", z)
	cli(t, "addons", "install", z, "--queue", "--yes")

	// A live archivum (our parent process) holds the lock: every write
	// is refused with who holds it, and the lock is left alone.
	writeLock(t, wtfDir, os.Getppid())
	for _, args := range [][]string{
		{"backup", "--force"},
		{"restore", "1", "--yes"},
		{"addons", "install", z, "--yes"},
		{"addons", "uninstall", "Grid", "--yes"},
		{"addons", "queue", "--run"},
	} {
		var out bytes.Buffer
		err := run(args, &out, strings.NewReader(""))
		if err == nil || !strings.Contains(err.Error(), "another archivum is working on this game") {
			t.Fatalf("%v: want busy, got %v\n%s", args, err, out.String())
		}
		if _, err := os.Stat(lockFile); err != nil {
			t.Fatalf("%v removed the other process' lock", args)
		}
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(exe), "Interface", "AddOns", "Grid")); err != nil {
		t.Fatal("uninstall ran despite the lock")
	}

	// A lock left by a process that is gone: taken over with a note.
	writeLock(t, wtfDir, 99999999)
	out := cli(t, "backup", "--force")
	if !strings.Contains(out, "no longer running") {
		t.Fatalf("no stale note:\n%s", out)
	}
	// The backup's own lock is not reported as a left-out file.
	if strings.Contains(out, "archivum.lock") || strings.Contains(cli(t, "show"), "archivum.lock") {
		t.Fatalf("backup lists its own lock:\n%s", out)
	}
	if _, err := os.Stat(lockFile); !os.IsNotExist(err) {
		t.Fatal("stale lock not cleaned")
	}
	// Restore swaps the WTF tree (the lock is carried over) and still
	// leaves no lock behind; the queue run too.
	cli(t, "restore", "1", "--yes")
	cli(t, "addons", "queue", "--run")
	if _, err := os.Stat(lockFile); !os.IsNotExist(err) {
		t.Fatal("restore/queue left a lock behind")
	}
}
