package wui

import (
	"context"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/ItemRaro/archivum/internal/addonqueue"
	"github.com/ItemRaro/archivum/internal/autosync"
	"github.com/ItemRaro/archivum/internal/config"
)

// addonQueue is the same queue folder the CLI uses.
func addonQueue() addonqueue.Queue {
	return addonqueue.Queue{Dir: filepath.Join(config.DataDir(), "queue")}
}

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
	Skipped    bool     `json:"skipped"`  // no remote set (or NotCloud)
	NotCloud   bool     `json:"notCloud"` // automatic run, remote isn't cloudsync
}

// newScheduler builds the timer from the config (interval, paused).
func (a *App) newScheduler() *autosync.Scheduler {
	s := &autosync.Scheduler{
		Running: a.anyGameRunning,
		Exit:    func(context.Context) { a.gameExited() },
		Sync:    func(context.Context) { a.autoSyncRun() },
		Manual: func(context.Context) {
			a.notifyCheck(a.backgroundSync(false))
			a.notifyAppUpdate()
			a.notifyAddonUpdates(false)
		},
		Daily: func(context.Context) { a.dailyUpdateCheck() },
	}
	if a.b.WaitExit != nil {
		s.WaitExit = a.waitGameExit
	}
	s.SetDailyNext(a.dailyUpdateNext(time.Now()))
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

// waitGameExit blocks until the running game ends (no polling while it
// runs): the exit backup and the addon queue then start at once.
func (a *App) waitGameExit(ctx context.Context) error {
	cfg, err := a.b.LoadConfig()
	if err != nil {
		return err
	}
	for _, in := range cfg.Installs {
		if running, pid, _ := a.b.Running(in.Exe); running {
			return a.b.WaitExit(ctx, pid)
		}
	}
	return nil // already gone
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
			continue // no rollback point -> the install queue waits
		}
		a.runQueue(in.Name)
	}
}

// runQueue runs the game's addon queue (after its game-exit backup) and
// tells the user how it went. Nothing queued = nothing said.
func (a *App) runQueue(game string) {
	items, err := addonQueue().For(game)
	if err != nil {
		a.notify(a.t("notify_queue_title"), err.Error())
		return
	}
	if len(items) == 0 {
		return
	}
	if !a.claimQueue(game) {
		return // a run started from the window is going on
	}
	ok, bad, err := a.queueLoop(game)
	switch {
	case ok+bad > 0:
		a.notify(a.t("notify_queue_title"), a.t("notify_queue_done", game, ok, bad))
	case err != nil:
		a.notify(a.t("notify_queue_title"), game+": "+err.Error())
	}
}

// autoSyncRun is the timer's (and the game exit's) sync: it records when
// it ran and how it went for Settings, and notifies only news/errors.
func (a *App) autoSyncRun() {
	s := a.backgroundSync(true)
	if !s.Skipped {
		a.mu.Lock()
		a.lastAuto, a.lastAutoErr = time.Now(), strings.Join(s.Errors, "; ")
		a.mu.Unlock()
	}
	a.notifySync(s)
}

// backgroundSync runs `sync --background` for every game and adds up the
// summary lines. auto = the timer or a game exit: those only sync with a
// cloudsync remote (Marcus' rule: the timer is for cloudsync; a synced
// folder is synced by its own tool and by the user's clicks).
func (a *App) backgroundSync(auto bool) SyncSummary {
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
	if auto && cfg.Remote.Type != "cloud" {
		sum.Skipped, sum.NotCloud = true, true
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

// notifyCheck answers the user's "Check for updates" click: always one
// notification, "nothing new" included, so the click visibly did something.
func (a *App) notifyCheck(s SyncSummary) {
	switch {
	case s.Skipped:
		a.notify(a.t("notify_sync_title"), a.t("notify_no_remote"))
	case s.Downloaded == 0 && s.Conflicts == 0 && len(s.Errors) == 0:
		a.notify(a.t("notify_sync_title"), a.t("notify_up_to_date", s.Pushed))
	default:
		a.notifySync(s)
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
	LastError   string `json:"lastError"`
	Remote      bool   `json:"remote"` // a remote is set
	Cloud       bool   `json:"cloud"`  // ... and it is cloudsync (the timer needs it)
}

// AutoSync returns the timer state (zero value when there's no timer).
func (a *App) AutoSync() SyncState {
	st := SyncState{Interval: int(autosync.DefaultInterval / time.Minute)}
	if cfg, err := a.b.LoadConfig(); err == nil {
		st.Remote = cfg.Remote != nil
		st.Cloud = st.Remote && cfg.Remote.Type == "cloud"
		st.Paused = cfg.SyncPaused
		if cfg.SyncInterval > 0 {
			st.Interval = cfg.SyncInterval
		}
	}
	if a.sched != nil {
		s := a.sched.Status()
		st.Paused, st.GameRunning = s.Paused, s.GameRunning
	}
	a.mu.Lock()
	if !a.lastAuto.IsZero() {
		st.LastSync = a.lastAuto.Local().Format("2006-01-02 15:04")
		st.LastError = a.lastAutoErr
	}
	a.mu.Unlock()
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
// Without the timer (tests, no tray) it syncs inline and returns the
// summary; with it the result arrives as a notification.
func (a *App) CheckNow() SyncSummary {
	if a.sched != nil {
		a.sched.CheckNow()
		return SyncSummary{}
	}
	return a.backgroundSync(false)
}

// SyncNow is the window's "Sync now" button: the same manual sync as
// CheckNow, but inline, so the page shows the result. In-process commands
// are serialized, so it can't overlap a timer run.
func (a *App) SyncNow() SyncSummary {
	return a.backgroundSync(false)
}
