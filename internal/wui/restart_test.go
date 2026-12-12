package wui

import (
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ItemRaro/archivum/internal/config"
)

// TestRestartApp: after an update the window restarts archivum: a new
// copy is started (visible window), then this one quits. No host or no
// relaunch = an error that tells what to do; a running addon queue
// refuses; a command in progress finishes before the relaunch.
func TestRestartApp(t *testing.T) {
	var relaunched []bool
	var relaunchErr error
	var mu sync.Mutex
	block := make(chan struct{})
	a := New(Backend{
		Run: func(args ...string) (string, error) {
			if len(args) > 0 && args[0] == "slow" {
				<-block
			}
			return "", nil
		},
		LoadConfig: func() (*config.Config, error) { return &config.Config{}, nil },
		Locale:     "en_US.UTF-8",
		Relaunch: func(hidden bool) error {
			mu.Lock()
			defer mu.Unlock()
			relaunched = append(relaunched, hidden)
			return relaunchErr
		},
	})
	if r := a.RestartApp(); r.Err == "" {
		t.Fatal("no window: restart must fail")
	}
	h := &fakeHost{}
	a.host = h

	// a queue run refuses (and says why, in the window's language)
	a.qruns["wow"] = &queueRun{running: true}
	if r := a.RestartApp(); !strings.Contains(r.Err, "queue") || h.quits != 0 || len(relaunched) != 0 {
		t.Fatalf("queue running: %+v quits=%d relaunched=%v", r, h.quits, relaunched)
	}
	a.qruns["wow"].running = false

	// a command in progress (timer sync) finishes first
	go func() { _, _ = a.b.Run("slow") }()
	time.Sleep(50 * time.Millisecond)
	done := make(chan Result, 1)
	go func() { done <- a.RestartApp() }()
	select {
	case r := <-done:
		t.Fatalf("restarted while a command ran: %+v", r)
	case <-time.After(100 * time.Millisecond):
	}
	close(block)
	if r := <-done; r.Err != "" || h.quits != 1 || len(relaunched) != 1 || relaunched[0] {
		t.Fatalf("restart: %+v quits=%d relaunched=%v", r, h.quits, relaunched)
	}

	// relaunch failed: archivum stays open
	relaunchErr = errors.New("exec format error")
	if r := a.RestartApp(); !strings.Contains(r.Err, "exec format error") || h.quits != 1 {
		t.Fatalf("relaunch error: %+v quits=%d", r, h.quits)
	}
}
