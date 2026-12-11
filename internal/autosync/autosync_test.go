package autosync

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

// TestDailyPolicy: the daily job (app-update check) runs at most once per
// period, never while the game runs or a game exit is being handled, and
// not before the time the caller restored from its saved state.
func TestDailyPolicy(t *testing.T) {
	t0 := time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)
	at := func(d time.Duration) time.Time { return t0.Add(d) }
	none := &Scheduler{}
	if none.DailyDue(at(0), false) {
		t.Fatal("no Daily func: due")
	}
	s := &Scheduler{Daily: func(context.Context) {}, Settle: 10 * time.Second}
	s.SetDailyNext(at(2 * time.Minute)) // e.g. a short delay after start
	check := func(now time.Duration, running, want bool, what string) {
		t.Helper()
		s.Step(at(now), running)
		if got := s.DailyDue(at(now), running); got != want {
			t.Fatalf("%s: due = %v, want %v", what, got, want)
		}
	}
	check(0, false, false, "before the restored time")
	check(3*time.Minute, true, false, "game running")
	check(4*time.Minute, false, false, "game exit seen: settle wait")
	check(4*time.Minute+5*time.Second, false, false, "still settling")
	check(4*time.Minute+10*time.Second, false, true, "exit handled, then due")
	check(5*time.Minute, false, false, "just ran")
	check(24*time.Hour, false, false, "not a full day yet")
	check(24*time.Hour+4*time.Minute+10*time.Second, true, false, "a day later but the game runs")
	check(24*time.Hour+5*time.Minute, false, false, "exit seen")
	check(24*time.Hour+6*time.Minute, false, true, "after the exit: due")
	s.SetPaused(true)
	check(48*time.Hour+6*time.Minute, false, true, "paused sync doesn't stop it")
}

// TestRunDaily: Run calls Daily on its first idle poll and not again
// within the period; never while the game runs.
func TestRunDaily(t *testing.T) {
	var daily, syncs atomic.Int32
	var running atomic.Bool
	running.Store(true)
	s := &Scheduler{Poll: 5 * time.Millisecond, Interval: time.Hour, Settle: 10 * time.Millisecond,
		Running: running.Load,
		Exit:    func(context.Context) {},
		Sync:    func(context.Context) { syncs.Add(1) },
		Daily:   func(context.Context) { daily.Add(1) }}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { s.Run(ctx); close(done) }()
	time.Sleep(60 * time.Millisecond)
	if daily.Load() != 0 {
		t.Fatal("daily ran while the game runs")
	}
	running.Store(false)
	deadline := time.Now().Add(10 * time.Second)
	for daily.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(60 * time.Millisecond)
	cancel()
	<-done
	if n := daily.Load(); n != 1 {
		t.Fatalf("daily ran %d times, want 1", n)
	}
}

func TestStepPolicy(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	s := &Scheduler{Interval: 30 * time.Minute, Settle: 10 * time.Second}
	at := func(d time.Duration) time.Time { return t0.Add(d) }
	want := func(got, w Action, what string) {
		t.Helper()
		if got != w {
			t.Fatalf("%s: got %v, want %v", what, got, w)
		}
	}
	want(s.Step(at(0), false), DoSync, "first poll")
	s.synced(at(0))
	want(s.Step(at(time.Minute), false), None, "before interval")
	want(s.Step(at(31*time.Minute), true), None, "interval due but game running")
	want(s.Step(at(40*time.Minute), true), None, "still running")
	if !s.Status().GameRunning {
		t.Fatal("status: game not running")
	}
	want(s.Step(at(41*time.Minute), false), None, "exit seen: settle wait")
	want(s.Step(at(41*time.Minute+5*time.Second), false), None, "settling")
	want(s.Step(at(41*time.Minute+10*time.Second), false), DoExit, "settled")
	s.synced(at(41 * time.Minute))
	want(s.Step(at(42*time.Minute), false), None, "just synced")

	// Reopened during the settle wait: no exit sequence yet.
	want(s.Step(at(50*time.Minute), true), None, "start")
	want(s.Step(at(51*time.Minute), false), None, "exit")
	want(s.Step(at(51*time.Minute+2*time.Second), true), None, "reopened")
	want(s.Step(at(52*time.Minute), true), None, "running")
	want(s.Step(at(53*time.Minute), false), None, "exit again")
	want(s.Step(at(53*time.Minute+10*time.Second), false), DoExit, "settled")

	// Paused: no interval sync, but the game-exit sequence still runs
	// (Run skips its sync part).
	s.SetPaused(true)
	want(s.Step(at(5*time.Hour), false), None, "paused")
	want(s.Step(at(5*time.Hour+time.Minute), true), None, "start")
	want(s.Step(at(5*time.Hour+2*time.Minute), false), None, "exit")
	want(s.Step(at(5*time.Hour+3*time.Minute), false), DoExit, "paused exit")
	s.SetPaused(false)
	want(s.Step(at(5*time.Hour+4*time.Minute), false), DoSync, "resumed")

	s.SetInterval(time.Second, at(6*time.Hour))
	if s.Interval != MinInterval {
		t.Fatalf("interval not clamped: %v", s.Interval)
	}
	want(s.Step(at(6*time.Hour+time.Minute), false), None, "rescheduled")
	want(s.Step(at(6*time.Hour+MinInterval), false), DoSync, "new interval")
}

func TestRun(t *testing.T) {
	var running atomic.Bool
	var syncs, exits atomic.Int32
	order := make(chan string, 16)
	s := &Scheduler{Poll: 5 * time.Millisecond, Interval: time.Hour, Settle: time.Millisecond,
		Running: running.Load,
		Exit:    func(context.Context) { exits.Add(1); order <- "exit" },
		Sync:    func(context.Context) { syncs.Add(1); order <- "sync" },
		Manual:  func(context.Context) { order <- "manual" },
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { s.Run(ctx); close(done) }()
	next := func() string {
		t.Helper()
		select {
		case v := <-order:
			return v
		case <-time.After(5 * time.Second):
			t.Fatal("timeout")
			return ""
		}
	}
	if v := next(); v != "sync" {
		t.Fatalf("first: %s", v)
	}
	running.Store(true)
	s.CheckNow() // manual check while the game runs: allowed
	if v := next(); v != "manual" {
		t.Fatalf("manual: %s", v)
	}
	time.Sleep(30 * time.Millisecond)
	running.Store(false)
	if a, b := next(), next(); a != "exit" || b != "sync" {
		t.Fatalf("exit order: %s, %s", a, b)
	}
	cancel()
	<-done
	if syncs.Load() != 2 || exits.Load() != 1 {
		t.Fatalf("syncs %d exits %d", syncs.Load(), exits.Load())
	}
}

// TestRunInstantExit: with WaitExit the game's exit is handled the moment
// the process ends, not on the next poll and without the settle wait.
func TestRunInstantExit(t *testing.T) {
	var running atomic.Bool
	running.Store(true)
	gone := make(chan struct{})
	exitAt := make(chan time.Time, 1)
	waits := atomic.Int32{}
	s := &Scheduler{Poll: time.Hour, Interval: time.Hour, Settle: time.Hour,
		Running: running.Load,
		WaitExit: func(ctx context.Context) error {
			waits.Add(1)
			select {
			case <-gone:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		},
		Exit: func(context.Context) { exitAt <- time.Now() },
		Sync: func(context.Context) {}}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { s.Run(ctx); close(done) }()
	time.Sleep(30 * time.Millisecond) // first poll: game running, waiter started
	closed := time.Now()
	running.Store(false)
	close(gone)
	select {
	case at := <-exitAt:
		if d := at.Sub(closed); d > time.Second {
			t.Fatalf("exit handled after %v", d)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("exit not handled without a poll")
	}
	cancel()
	<-done
	if n := waits.Load(); n != 1 {
		t.Fatalf("WaitExit called %d times, want 1", n)
	}
}

// A WaitExit that can't wait leaves the exit to the poll + settle wait.
func TestRunWaitExitUnsupported(t *testing.T) {
	var running atomic.Bool
	running.Store(true)
	var exits atomic.Int32
	s := &Scheduler{Poll: 5 * time.Millisecond, Interval: time.Hour, Settle: 20 * time.Millisecond,
		Running:  running.Load,
		WaitExit: func(context.Context) error { return context.Canceled },
		Exit:     func(context.Context) { exits.Add(1) },
		Sync:     func(context.Context) {}}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { s.Run(ctx); close(done) }()
	time.Sleep(30 * time.Millisecond)
	running.Store(false)
	deadline := time.Now().Add(5 * time.Second)
	for exits.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	<-done
	if exits.Load() != 1 {
		t.Fatalf("exits = %d", exits.Load())
	}
}
