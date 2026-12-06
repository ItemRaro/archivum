// Package wtflock is archivum's operation lock: WTF/archivum/archivum.lock.
//
// Every archivum command that writes into WTF or Interface/AddOns (backup,
// restore, addon install/uninstall, the install queue) holds it, so two
// archivum processes -- the tray app's game-exit routine and a command in
// a terminal, say -- never write the same game at the same time. The file
// says who holds it (pid, host, operation, start time). A lock whose
// process is gone (crash, power loss) is stale: it is taken over with a
// note instead of blocking forever.
//
// The game itself is not tracked here: the running check (internal/proc)
// already blocks those writes while WoW is open, on Linux and Windows.
package wtflock

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/ItemRaro/archivum/internal/proc"
	"github.com/ItemRaro/archivum/internal/wtf"
)

// Name is the lock file inside WTF/archivum (wtf.LockFile). Its extension
// is not a game file type (wtf.IsGameFile), so backups never carry it and
// restores keep it.
const Name = "archivum.lock"

// MaxAge: a lock older than this is stale even if its pid is alive (the
// pid was reused after a crash). No archivum operation takes that long.
const MaxAge = 6 * time.Hour

// Info is the content of the lock file.
type Info struct {
	PID     int       `json:"pid"`
	Host    string    `json:"host"`
	Op      string    `json:"op"`
	Started time.Time `json:"started"`
}

// BusyError: another archivum process holds the lock.
type BusyError struct{ Info Info }

func (e BusyError) Error() string {
	return fmt.Sprintf("another archivum is working on this game (%s, pid %d on %s, since %s); try again when it is done",
		e.Info.Op, e.Info.PID, e.Info.Host, e.Info.Started.Local().Format("15:04:05"))
}

// Path is the lock file of a WTF folder.
func Path(wtfDir string) string {
	return filepath.Join(wtf.Resolve(wtfDir), filepath.FromSlash(wtf.LockFile))
}

// Lock is a held lock.
type Lock struct {
	path string
	info Info
	// Stale describes a stale lock that was taken over ("" = none).
	Stale string
}

// hooks for tests
var (
	alive    = proc.Alive
	now      = time.Now
	hostname = os.Hostname
	pid      = os.Getpid
)

// Acquire takes the lock of wtfDir for op. It returns BusyError while a
// live archivum process holds it.
func Acquire(wtfDir, op string) (*Lock, error) {
	if st, err := os.Stat(wtf.Resolve(wtfDir)); err != nil || !st.IsDir() {
		// No WTF yet (game never started): nothing to lock, and creating
		// WTF/archivum here would fake a WTF folder.
		return nil, nil
	}
	p := Path(wtfDir)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return nil, err
	}
	host, _ := hostname()
	me := Info{PID: pid(), Host: host, Op: op, Started: now().UTC().Truncate(time.Second)}
	l := &Lock{path: p, info: me}
	for attempt := 0; attempt < 3; attempt++ {
		err := create(p, me)
		if err == nil {
			return l, nil
		}
		if !errors.Is(err, os.ErrExist) {
			return nil, err
		}
		old, stale, why := check(p, me)
		if !stale {
			return nil, BusyError{old}
		}
		// Take over: remove only if it is still the same stale file.
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		l.Stale = why
	}
	return nil, errors.New("could not take the archivum lock (it keeps changing)")
}

// check reads the existing lock and decides whether it is stale.
func check(p string, me Info) (Info, bool, string) {
	st, err := os.Stat(p)
	if err != nil {
		return Info{}, true, "" // gone meanwhile: just retry
	}
	data, err := readSmall(p)
	var old Info
	if err != nil || json.Unmarshal(data, &old) != nil || old.PID <= 0 {
		// Unreadable (half-written?): stale once it is a minute old.
		if now().Sub(st.ModTime()) > time.Minute {
			return Info{Op: "unknown"}, true, "removed an unreadable lock file left behind"
		}
		return Info{Op: "unknown", Started: st.ModTime()}, false, ""
	}
	age := now().Sub(old.Started)
	switch {
	case old.Host == me.Host && old.PID == me.PID:
		// This process: a leftover of an earlier operation that failed
		// to release (operations in one process run one at a time).
		return old, true, ""
	case age > MaxAge:
		return old, true, fmt.Sprintf("removed an old lock (%s, pid %d, from %s)", old.Op, old.PID, old.Started.Local().Format("2006-01-02 15:04"))
	case old.Host == me.Host && !alive(old.PID):
		return old, true, fmt.Sprintf("removed a lock left by archivum pid %d (%s), which is no longer running", old.PID, old.Op)
	}
	return old, false, ""
}

func readSmall(p string) ([]byte, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	data, err := io.ReadAll(io.LimitReader(f, 4096))
	return data, errors.Join(err, f.Close())
}

// create writes the lock file only if none exists (O_EXCL).
func create(p string, in Info) error {
	data, err := json.Marshal(in)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(append(data, '\n'))
	if err = errors.Join(err, f.Close()); err != nil {
		return errors.Join(err, os.Remove(p))
	}
	return nil
}

// Release removes the lock if it is still this one (a stale take-over by
// another process is left alone).
func (l *Lock) Release() error {
	if l == nil {
		return nil
	}
	data, err := readSmall(l.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var cur Info
	if json.Unmarshal(data, &cur) != nil || cur.PID != l.info.PID || cur.Host != l.info.Host ||
		cur.Op != l.info.Op || !cur.Started.Equal(l.info.Started) {
		return nil
	}
	if err := os.Remove(l.path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
