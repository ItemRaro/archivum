// Package autosync is the tray app's timer: it syncs backups at an
// interval and runs the game-exit sequence, following the "game
// performance first" rule:
//
//   - while the game runs, nothing automatic happens (no sync, no disk or
//     network work); only the cheap running check is polled, at a low
//     frequency;
//   - when the game exits, it runs Exit (game-exit backup, then the addon
//     queue) and Sync, in that order. With WaitExit the exit is seen the
//     moment the process ends (no polling while the game runs) and handled
//     at once; when only the poll sees it, it waits Settle first (WoW
//     writes SavedVariables on the way out);
//   - otherwise Sync runs every Interval unless the user paused it;
//   - Daily (the app-update check) runs about once a day on an idle poll,
//     never while the game runs or its exit is being handled.
//
// CheckNow is the user's "check for updates" click: it runs Sync at once,
// even when paused or while the game runs (manual actions are allowed;
// Sync itself never writes into WTF or AddOns).
//
// The package only decides when; what Exit and Sync do is up to the
// caller. Everything runs on one goroutine, so actions never overlap.
package autosync

import (
	"context"
	"sync"
	"time"
)

// Defaults used when a Scheduler field is zero.
const (
	DefaultPoll     = 30 * time.Second
	DefaultInterval = 30 * time.Minute
	DefaultSettle   = 10 * time.Second
	MinInterval     = 5 * time.Minute
)

// Action is what one step decided to do.
type Action int

const (
	None Action = iota
	DoSync
	DoExit // game-exit sequence, then sync unless paused
)

// Scheduler decides and runs the automatic work. Set the fields before
// Run; use SetPaused, CheckNow and Status from any goroutine.
type Scheduler struct {
	Poll     time.Duration // how often Running is called
	Interval time.Duration // between automatic syncs
	Settle   time.Duration // wait after the game exits
	Running  func() bool
	Exit     func(ctx context.Context)
	Sync     func(ctx context.Context)
	// Manual runs for CheckNow; nil = Sync. Lets the caller tell the
	// user's click (always report) from the timer (report news only).
	Manual func(ctx context.Context)
	// Daily runs about once per DailyEvery (default 24 h) on a poll where
	// the game isn't running and no game-exit sequence is pending (the
	// app-update check). Paused sync doesn't stop it. nil = none. The
	// first run is at the time given to SetDailyNext (zero = first poll).
	Daily      func(ctx context.Context)
	DailyEvery time.Duration
	// WaitExit, when set, blocks until the running game has ended (or
	// ctx ends) and returns nil; the exit is then handled at once, without
	// the Settle wait (the process is gone, its files are written). An
	// error means it can't wait: the poll finds the exit as before.
	WaitExit func(ctx context.Context) error

	mu         sync.Mutex
	paused     bool
	wasRunning bool
	exitAt     time.Time
	next       time.Time
	dailyNext  time.Time
	lastSync   time.Time
	manual     chan struct{}
	once       sync.Once
	instant    bool // the exit was seen by WaitExit: no settle wait
}

// DefaultDaily is the Daily period when DailyEvery is zero.
const DefaultDaily = 24 * time.Hour

// SetDailyNext sets when Daily is due next (e.g. from the last check the
// caller saved, so a restart doesn't check again).
func (s *Scheduler) SetDailyNext(t time.Time) {
	s.mu.Lock()
	s.dailyNext = t
	s.mu.Unlock()
}

// DailyDue says whether Daily should run at now, and if so books the
// next one. Never while the game runs or a game exit is being handled
// (game performance first; the exit backup goes before anything else).
func (s *Scheduler) DailyDue(now time.Time, running bool) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Daily == nil || running || s.wasRunning || !s.exitAt.IsZero() || now.Before(s.dailyNext) {
		return false
	}
	s.dailyNext = now.Add(or(s.DailyEvery, DefaultDaily))
	return true
}

// Status is a snapshot for the window and the tray.
type Status struct {
	Paused      bool
	GameRunning bool
	LastSync    time.Time // zero = not yet
	NextSync    time.Time // zero = on the next poll
}

func (s *Scheduler) init() {
	s.once.Do(func() { s.manual = make(chan struct{}, 1) })
}

func or(d, def time.Duration) time.Duration {
	if d <= 0 {
		return def
	}
	return d
}

// SetPaused pauses or resumes the automatic syncs (not the game-exit
// backup, which is a local rollback point, and not CheckNow).
func (s *Scheduler) SetPaused(p bool) {
	s.mu.Lock()
	s.paused = p
	s.mu.Unlock()
}

// SetInterval changes the sync interval (at least MinInterval) and
// reschedules the next sync from now.
func (s *Scheduler) SetInterval(d time.Duration, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if d < MinInterval {
		d = MinInterval
	}
	s.Interval = d
	s.next = now.Add(d)
}

// Status returns the current state.
func (s *Scheduler) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return Status{Paused: s.paused, GameRunning: s.wasRunning, LastSync: s.lastSync, NextSync: s.next}
}

// CheckNow asks Run to sync now. It never blocks; a click while a request
// is pending is merged into it.
func (s *Scheduler) CheckNow() {
	s.init()
	select {
	case s.manual <- struct{}{}:
	default:
	}
}

// Step decides what to do at time now, given whether the game runs.
// It is the whole policy; Run only feeds it.
func (s *Scheduler) Step(now time.Time, running bool) Action {
	s.mu.Lock()
	defer s.mu.Unlock()
	if running {
		s.wasRunning = true
		s.exitAt = time.Time{} // reopened during the settle wait
		return None
	}
	if s.wasRunning {
		s.wasRunning = false
		if s.instant {
			s.exitAt = now
		} else {
			s.exitAt = now.Add(or(s.Settle, DefaultSettle))
		}
		s.instant = false
		return None
	}
	if !s.exitAt.IsZero() {
		if now.Before(s.exitAt) {
			return None
		}
		s.exitAt = time.Time{}
		return DoExit
	}
	if s.paused || now.Before(s.next) {
		return None
	}
	return DoSync
}

// synced records a finished sync and schedules the next one.
func (s *Scheduler) synced(now time.Time) {
	s.mu.Lock()
	s.lastSync = now
	s.next = now.Add(or(s.Interval, DefaultInterval))
	s.mu.Unlock()
}

func (s *Scheduler) isPaused() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.paused
}

// exitDue is when a seen game exit is due (zero = none pending).
func (s *Scheduler) exitDue() time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.exitAt
}

// Run polls until ctx ends. The first poll is right away; an Interval
// sync is due on it unless the game runs or sync is paused.
func (s *Scheduler) Run(ctx context.Context) {
	s.init()
	t := time.NewTicker(or(s.Poll, DefaultPoll))
	defer t.Stop()
	var settled <-chan time.Time  // fires when a seen game exit has settled
	exited := make(chan error, 1) // WaitExit's answer
	waiting := false
	step := func() {
		running := s.Running()
		switch s.Step(time.Now(), running) {
		case DoExit:
			s.Exit(ctx)
			if !s.isPaused() && ctx.Err() == nil {
				s.Sync(ctx)
				s.synced(time.Now())
			}
		case DoSync:
			s.Sync(ctx)
			s.synced(time.Now())
		}
		if ctx.Err() == nil && s.DailyDue(time.Now(), running) {
			s.Daily(ctx)
		}
		// Don't wait a whole poll after the settle time.
		settled = nil
		if at := s.exitDue(); !at.IsZero() {
			settled = time.After(time.Until(at))
		}
		if running && s.WaitExit != nil && !waiting && ctx.Err() == nil {
			waiting = true
			go func() { exited <- s.WaitExit(ctx) }()
		}
	}
	step()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			step()
		case <-settled:
			step()
		case err := <-exited:
			waiting = false
			if err == nil {
				s.mu.Lock()
				s.instant = true
				s.mu.Unlock()
			}
			step()
		case <-s.manual:
			if s.Manual != nil {
				s.Manual(ctx)
			} else {
				s.Sync(ctx)
			}
			s.synced(time.Now())
		}
	}
}
