//go:build linux

package proc

import (
	"context"
	"os/exec"
	"testing"
	"time"
)

// WaitExit returns as soon as the process ends (no polling), and stops
// when its context is canceled.
func TestWaitExitLinux(t *testing.T) {
	cmd := exec.Command("sleep", "30")
	if err := cmd.Start(); err != nil {
		t.Skip("no sleep binary:", err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if err := WaitExit(ctx, cmd.Process.Pid); err != context.DeadlineExceeded {
		t.Fatalf("canceled wait: %v", err)
	}

	done := make(chan error, 1)
	go func() { done <- WaitExit(context.Background(), cmd.Process.Pid) }()
	time.Sleep(50 * time.Millisecond)
	start := time.Now()
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("wait: %v", err)
		}
		if d := time.Since(start); d > 500*time.Millisecond {
			t.Fatalf("exit seen after %v", d)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("WaitExit didn't see the exit")
	}
	_ = cmd.Wait()
	// a pid that doesn't exist (any more) is "ended"
	if err := WaitExit(context.Background(), cmd.Process.Pid); err != nil {
		t.Fatalf("gone pid: %v", err)
	}
	if err := WaitExit(context.Background(), 0); err != ErrCantWait {
		t.Fatalf("pid 0: %v", err)
	}
}
