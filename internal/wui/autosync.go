package wui

import (
	"context"
	"regexp"
	"strconv"
	"strings"
	"time"

	"shiva.ddns.net/aerona-bot/archivum/internal/autosync"
)

// The tray app's automatic work (see package autosync for the policy):
// when the game closes, a game-exit backup of every registered game, then
// a background sync; otherwise a background sync every interval, unless
// paused. Sync = `archivum sync --background` per game, only when a
// remote is set; it never restores, it only reports.

var reSummary = regexp.MustCompile(`Background sync: pushed (\d+), downloaded (\d+), conflicts (\d+)\.`)

// SyncSummary adds up the background sync of every game.
type SyncSummary struct {
	Pushed     int      `json:"pushed"`
	Downloaded int      `json:"downloaded"`
	Conflicts  int      `json:"conflicts"`
	Errors     []string `json:"errors"`
	Skipped    bool     `json:"skipped"` // no remote set
}

// newScheduler builds the timer from the config (interval, paused).
func (a *App) newScheduler() *autosync.Scheduler {
	s := &autosync.Scheduler{
		Running: a.anyGameRunning,
		Exit:    func(context.Context) { a.gameExited() },
		Sync:    func(context.Context) { a.notifySync(a.backgroundSync()) },
	}
	if cfg, err := a.b.LoadConfig(); err == nil {
		if cfg.SyncInterval > 0 {
			s.Interval = time.Duration(cfg.SyncInterval) * time.Minute
		}
		s.SetPaused(cfg.SyncPaused)
	}
	return s
}

// anyGameRunning is the cheap poll: one process check per registered game.
func (a *App) anyGameRunning() bool {
	cfg, err := a.b.LoadConfig()
	if err != nil || a.b.Running == nil {
		return false
	}
	for _, in := range cfg.Installs {
		if running, _, _ := a.b.Running(in.Exe); running {
			return true
		}
	}
	return false
}

// gameExited takes the game-exit backup (the rollback point before the
// addon install queue, which comes later) of every registered game.
func (a *App) gameExited() {
	cfg, err := a.b.LoadConfig()
	if err != nil {
		a.warn(err.Error())
		return
	}
	for _, in := range cfg.Installs {
		if _, err := a.b.Run("backup", "-g", in.Name, "--exit", "--note", "game closed"); err != nil {
			a.notify(a.t("notify_exit_title"), a.t("notify_exit_failed", in.Name, err.Error()))
		}
	}
}

// backgroundSync runs `sync --background` for every game and adds up the
// summary lines.
func (a *App) backgroundSync() SyncSummary {
	var sum SyncSummary
	cfg, err := a.b.LoadConfig()
	if err != nil {
		sum.Errors = append(sum.Errors, err.Error())
		return sum
	}
	if cfg.Remote == nil {
		sum.Skipped = true
		return sum
	}
	for _, in := range cfg.Installs {
		out, err := a.b.Run("sync", "-g", in.Name, "--background")
		if m := reSummary.FindStringSubmatch(out); m != nil {
			p, _ := strconv.Atoi(m[1])
			d, _ := strconv.Atoi(m[2])
			c, _ := strconv.Atoi(m[3])
			sum.Pushed += p
			sum.Downloaded += d
			sum.Conflicts += c
		}
		if err != nil {
			sum.Errors = append(sum.Errors, in.Name+": "+err.Error())
		}
	}
	return sum
}

// notifySync tells the user only what needs them: new backups from other
// PCs (never restored automatically), conflicts and errors.
func (a *App) notifySync(s SyncSummary) {
	var lines []string
	if s.Downloaded > 0 {
		lines = append(lines, a.t("notify_downloaded", s.Downloaded))
	}
	if s.Conflicts > 0 {
		lines = append(lines, a.t("notify_conflicts", s.Conflicts))
	}
	if len(s.Errors) > 0 {
		lines = append(lines, a.t("notify_sync_failed", strings.Join(s.Errors, "; ")))
	}
	if len(lines) > 0 {
		a.notify(a.t("notify_sync_title"), strings.Join(lines, "\n"))
	}
}

func (a *App) notify(title, body string) {
	if a.host != nil {
		if err := a.host.Notify(title, body); err == nil {
			return
		}
	}
	a.warn(title + ": " + body)
}

func (a *App) warn(msg string) {
	if a.b.Warn != nil {
		a.b.Warn(msg)
	}
}

// SyncState is the timer state for Settings and the tray.
type SyncState struct {
	Paused      bool   `json:"paused"`
	GameRunning bool   `json:"gameRunning"`
	Interval    int    `json:"interval"` // minutes
	LastSync    string `json:"lastSync"` // local time, "" = not yet
	Remote      bool   `json:"remote"`   // a remote is set
}

// AutoSync returns the timer state (zero value when there's no timer).
func (a *App) AutoSync() SyncState {
	st := SyncState{Interval: int(autosync.DefaultInterval / time.Minute)}
	if cfg, err := a.b.LoadConfig(); err == nil {
		st.Remote = cfg.Remote != nil
		st.Paused = cfg.SyncPaused
		if cfg.SyncInterval > 0 {
			st.Interval = cfg.SyncInterval
		}
	}
	if a.sched != nil {
		s := a.sched.Status()
		st.Paused, st.GameRunning = s.Paused, s.GameRunning
		if !s.LastSync.IsZero() {
			st.LastSync = s.LastSync.Local().Format("2006-01-02 15:04")
		}
	}
	return st
}

// SetSyncPaused pauses or resumes the automatic syncs and saves it.
func (a *App) SetSyncPaused(p bool) Result {
	v := "off"
	if p {
		v = "on"
	}
	out, err := a.b.Run("config", "sync-pause", v)
	if err == nil && a.sched != nil {
		a.sched.SetPaused(p)
	}
	if err == nil && a.host != nil {
		a.host.LangChanged() // the tray's pause item shows the state
	}
	return result(out, err)
}

// SetSyncInterval saves the interval (minutes; 0 = default) and
// reschedules the next sync.
func (a *App) SetSyncInterval(minutes int) Result {
	v := "default"
	if minutes > 0 {
		v = strconv.Itoa(minutes)
	}
	out, err := a.b.Run("config", "sync-interval", v)
	if err == nil && a.sched != nil {
		d := autosync.DefaultInterval
		if minutes > 0 {
			d = time.Duration(minutes) * time.Minute
		}
		a.sched.SetInterval(d, time.Now())
	}
	return result(out, err)
}

// CheckNow is "Check for updates": a background sync right away, also
// while paused or while the game runs (it never writes WTF or AddOns).
// Without the timer (tests) it syncs inline and returns the summary.
func (a *App) CheckNow() SyncSummary {
	if a.sched != nil {
		a.sched.CheckNow()
		return SyncSummary{}
	}
	return a.backgroundSync()
}
