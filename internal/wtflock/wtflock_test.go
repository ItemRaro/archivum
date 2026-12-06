package wtflock

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ItemRaro/archivum/internal/proc"
	"github.com/ItemRaro/archivum/internal/wtf"
)

func setup(t *testing.T) string {
	t.Helper()
	wtfDir := filepath.Join(t.TempDir(), "WTF")
	if err := os.Mkdir(wtfDir, 0o755); err != nil {
		t.Fatal(err)
	}
	return wtfDir
}

// fake process identity for the next Acquire
func as(t *testing.T, p int, host string) {
	t.Helper()
	oldPid, oldHost := pid, hostname
	pid = func() int { return p }
	hostname = func() (string, error) { return host, nil }
	t.Cleanup(func() { pid, hostname = oldPid, oldHost })
}

func TestAcquireBusyRelease(t *testing.T) {
	w := setup(t)
	living := map[int]bool{100: true}
	alive = func(p int) bool { return living[p] }
	t.Cleanup(func() { alive = proc.Alive })

	as(t, 100, "pc")
	a, err := Acquire(w, "backup")
	if err != nil || a == nil || a.Stale != "" {
		t.Fatal(a, err)
	}
	// Another live process on the same PC: busy, with who holds it.
	as(t, 200, "pc")
	_, err = Acquire(w, "restore")
	var busy BusyError
	if !errors.As(err, &busy) || busy.Info.PID != 100 || busy.Info.Op != "backup" || !strings.Contains(err.Error(), "backup") {
		t.Fatalf("want busy, got %v", err)
	}
	// A release by the wrong holder leaves it alone.
	other := &Lock{path: Path(w), info: Info{PID: 200, Host: "pc", Op: "restore"}}
	if err := other.Release(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(Path(w)); err != nil {
		t.Fatal("foreign release removed the lock")
	}
	as(t, 100, "pc")
	if err := a.Release(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(Path(w)); !os.IsNotExist(err) {
		t.Fatal("lock still there after release")
	}
	as(t, 200, "pc")
	b, err := Acquire(w, "restore")
	if err != nil || b.Stale != "" {
		t.Fatal(b, err)
	}
	if err := b.Release(); err != nil {
		t.Fatal(err)
	}
}

func TestStaleLocks(t *testing.T) {
	w := setup(t)
	living := map[int]bool{}
	alive = func(p int) bool { return living[p] }
	t.Cleanup(func() { alive = proc.Alive })

	// Dead pid on this PC: taken over with a note.
	as(t, 300, "pc")
	if _, err := Acquire(w, "addons install"); err != nil {
		t.Fatal(err)
	}
	as(t, 400, "pc")
	l, err := Acquire(w, "backup")
	if err != nil || !strings.Contains(l.Stale, "pid 300") {
		t.Fatal(l, err)
	}
	// Another PC's live-looking lock (shared disk): busy until MaxAge.
	living[400] = true
	as(t, 500, "other-pc")
	if _, err := Acquire(w, "backup"); !errors.As(err, new(BusyError)) {
		t.Fatalf("other host: %v", err)
	}
	oldNow := now
	now = func() time.Time { return time.Now().Add(MaxAge + time.Minute) }
	t.Cleanup(func() { now = oldNow })
	l2, err := Acquire(w, "backup")
	if err != nil || !strings.Contains(l2.Stale, "old lock") {
		t.Fatal(l2, err)
	}
	now = oldNow
	// Same pid as ours (a leftover of this process): taken silently.
	l3, err := Acquire(w, "restore")
	if err != nil || l3.Stale != "" {
		t.Fatal(l3, err)
	}
	// Garbage: busy while fresh (being written?), stale once old.
	if err := os.WriteFile(Path(w), []byte("{garbage"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Acquire(w, "backup"); !errors.As(err, new(BusyError)) {
		t.Fatalf("fresh garbage: %v", err)
	}
	past := time.Now().Add(-2 * time.Minute)
	if err := os.Chtimes(Path(w), past, past); err != nil {
		t.Fatal(err)
	}
	l4, err := Acquire(w, "backup")
	if err != nil || !strings.Contains(l4.Stale, "unreadable") {
		t.Fatal(l4, err)
	}
}

func TestNoWTF(t *testing.T) {
	// Backups never carry the lock and restores keep it (unmanaged file).
	if wtf.IsGameFile(wtf.LockFile) || filepath.Base(wtf.LockFile) != Name {
		t.Fatal("the lock file counts as a game file")
	}
	w := filepath.Join(t.TempDir(), "WTF")
	l, err := Acquire(w, "addons install")
	if err != nil || l != nil {
		t.Fatal(l, err)
	}
	if _, err := os.Stat(w); !os.IsNotExist(err) {
		t.Fatal("Acquire created WTF")
	}
	if err := l.Release(); err != nil {
		t.Fatal(err)
	}
}
