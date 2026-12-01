package autosync

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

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
