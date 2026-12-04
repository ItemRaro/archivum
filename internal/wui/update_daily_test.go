package wui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"shiva.ddns.net/aerona-bot/archivum/internal/config"
)

// TestDailyUpdateCheck: the tray app's daily check notifies once per new
// version (also across restarts), stays quiet for errors, dev builds and
// "up to date", and its first run waits for a day after the saved check.
func TestDailyUpdateCheck(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("ARCHIVUM_CONFIG", filepath.Join(dir, "config.json"))
	answer := `{"current":"0.6.0-beta","latest":"0.6.0","newer":true}`
	var runErr error
	calls := 0
	h := &fakeHost{}
	newApp := func() *App {
		a := New(Backend{
			Run: func(args ...string) (string, error) {
				if strings.Join(args, " ") != "update --json" {
					t.Fatalf("unexpected command %q", args)
				}
				calls++
				return answer, runErr
			},
			LoadConfig: func() (*config.Config, error) { return &config.Config{}, nil },
			Locale:     "en_US.UTF-8",
		})
		a.host = h
		return a
	}
	a := newApp()
	now := time.Now()
	if next := a.dailyUpdateNext(now); !next.Equal(now.Add(updateStartDelay)) {
		t.Fatalf("first run without state at %v, want start delay", next.Sub(now))
	}
	a.dailyUpdateCheck()
	if len(h.notes) != 1 || !strings.Contains(h.notes[0], "0.6.0") {
		t.Fatalf("notes after a new version: %q", h.notes)
	}
	st := loadUpdateState(a.updateStatePath())
	if st.Notified != "0.6.0" || time.Since(st.Checked) > time.Minute {
		t.Fatalf("state: %+v", st)
	}
	if fi, err := os.Stat(a.updateStatePath()); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("state file: %v %v", fi, err)
	}
	// Same version the next day, after a restart: no second notification.
	a = newApp()
	if next := a.dailyUpdateNext(time.Now()); time.Until(next) < 23*time.Hour {
		t.Fatalf("restart right after a check: next in %v, want ~24h", time.Until(next))
	}
	a.dailyUpdateCheck()
	if len(h.notes) != 1 {
		t.Fatalf("same version announced again: %q", h.notes)
	}
	// Errors, dev builds and "up to date" stay quiet.
	for _, c := range []struct {
		out string
		err error
	}{
		{`{"current":"0.6.0","latest":"0.6.1","newer":true}`, os.ErrDeadlineExceeded},
		{`{"current":"dev","latest":"0.6.1","newer":true,"dev_build":true}`, nil},
		{`{"current":"0.6.1","latest":"0.6.1","newer":false}`, nil},
		{`not json`, nil},
	} {
		answer, runErr = c.out, c.err
		a.dailyUpdateCheck()
		if len(h.notes) != 1 {
			t.Fatalf("%q: notified: %q", c.out, h.notes)
		}
	}
	// A newer version is announced once.
	answer, runErr = `{"current":"0.6.0","latest":"0.6.1","newer":true}`, nil
	a.dailyUpdateCheck()
	a.dailyUpdateCheck()
	if len(h.notes) != 2 || !strings.Contains(h.notes[1], "0.6.1") {
		t.Fatalf("0.6.1: %q", h.notes)
	}
	// The tray click announces too and the daily check then stays quiet.
	answer = `{"current":"0.6.0","latest":"0.7.0","newer":true}`
	a.notifyAppUpdate()
	a.dailyUpdateCheck()
	if len(h.notes) != 3 {
		t.Fatalf("after the click: %q", h.notes)
	}
	// A broken state file = zero state, not a crash.
	if err := os.WriteFile(a.updateStatePath(), []byte("{bad"), 0o600); err != nil {
		t.Fatal(err)
	}
	if st := loadUpdateState(a.updateStatePath()); st != (UpdateState{}) {
		t.Fatalf("broken state: %+v", st)
	}
	if calls == 0 {
		t.Fatal("never asked the update server")
	}
}
