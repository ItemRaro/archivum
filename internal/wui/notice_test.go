package wui

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ItemRaro/archivum/internal/config"
)

// TestNoticeEnv: own notices need X11 on Linux (an X11 desktop or the
// XWayland of a Wayland one, forced with GDK_BACKEND=x11); other systems
// always can.
func TestNoticeEnv(t *testing.T) {
	has := func(env []string, kv string) bool {
		for _, x := range env {
			if x == kv {
				return true
			}
		}
		return false
	}
	if env, ok := noticeEnv("windows", []string{"A=1"}); !ok || len(env) != 1 {
		t.Fatalf("windows: %v %v", env, ok)
	}
	if _, ok := noticeEnv("linux", []string{"WAYLAND_DISPLAY=wayland-0"}); ok {
		t.Fatal("native Wayland without XWayland accepted")
	}
	env, ok := noticeEnv("linux", []string{"WAYLAND_DISPLAY=wayland-0", "DISPLAY=:0", "GDK_BACKEND=wayland"})
	if !ok || !has(env, "GDK_BACKEND=x11") || has(env, "GDK_BACKEND=wayland") || !has(env, "DISPLAY=:0") {
		t.Fatalf("Wayland + XWayland: %v %v", env, ok)
	}
	if env, ok := noticeEnv("linux", []string{"DISPLAY=:1"}); !ok || !has(env, "GDK_BACKEND=x11") {
		t.Fatalf("X11: %v %v", env, ok)
	}
}

// TestNoticer: notices run one at a time; "open" opens the notice's page
// (and shows the window), "close" does nothing more, a process that
// fails without an answer falls back to the system notification.
func TestNoticer(t *testing.T) {
	h := &fakeHost{}
	a := New(Backend{LoadConfig: func() (*config.Config, error) { return &config.Config{Theme: "forever"}, nil }, Locale: "pt_BR.UTF-8"})
	a.host = h
	var mu sync.Mutex
	var fell []string
	var payloads []NoticeShow
	answers := map[string]string{"A": "open", "B": "close", "C": "", "D": "close"}
	q := &noticer{
		payload: func(n Notice) NoticeShow {
			p := a.noticePayload(n)
			mu.Lock()
			payloads = append(payloads, p)
			mu.Unlock()
			return p
		},
		opened: a.openPage,
		fallback: func(n Notice) {
			mu.Lock()
			fell = append(fell, n.Title)
			mu.Unlock()
		},
	}
	next := make(chan string, 8)
	q.command = func(ctx context.Context) *exec.Cmd {
		ans := answers[<-next]
		if ans == "" {
			return exec.CommandContext(ctx, "false") // dies without an answer
		}
		return exec.CommandContext(ctx, "echo", ans)
	}
	for _, n := range []string{"A", "B", "C", "D"} {
		next <- n
		if err := q.show(Notice{Title: n, Body: "body " + n, Page: "addons/manage"}); err != nil {
			t.Fatal(err)
		}
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		mu.Lock()
		done := len(payloads) == 4 && len(fell) == 1
		mu.Unlock()
		if done || time.Now().After(deadline) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(50 * time.Millisecond) // the last process' answer
	mu.Lock()
	defer mu.Unlock()
	if len(payloads) != 4 || payloads[0].Theme != "forever" || payloads[0].Open != "Abrir" || payloads[0].Close != "Fechar" || payloads[0].Seconds != noticeSeconds {
		t.Fatalf("payloads = %+v", payloads)
	}
	if strings.Join(fell, ",") != "C" {
		t.Fatalf("fallbacks = %v", fell)
	}
	if h.shows != 1 {
		t.Fatalf("window shown %d times, want 1 (only A's Open)", h.shows)
	}
	if p := a.TakePage(); p != "addons/manage" {
		t.Fatalf("page = %q", p)
	}
	if p := a.TakePage(); p != "" {
		t.Fatalf("page taken twice: %q", p)
	}
}

// TestNoticePrefs: the Settings choices go to the config, the daily check
// skips what is off, and notify uses the chosen style.
func TestNoticePrefs(t *testing.T) {
	t.Setenv("ARCHIVUM_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	cfg := &config.Config{}
	var ran []string
	h := &fakeHost{}
	a := New(Backend{
		Run: func(args ...string) (string, error) {
			ran = append(ran, strings.Join(args, " "))
			if len(args) == 3 && args[0] == "config" {
				switch args[1] {
				case "notify-app":
					cfg.NotifyAppOff = args[2] == "off"
				case "notify-addons":
					cfg.NotifyAddonsOff = args[2] == "off"
				case "notify-style":
					cfg.NotifySystem = args[2] == "system"
				}
			}
			if args[0] == "update" {
				return `{"current":"0.6.0","latest":"0.6.1","newer":true}`, nil
			}
			return "", nil
		},
		LoadConfig: func() (*config.Config, error) { return cfg, nil },
		Locale:     "en_US.UTF-8",
	})
	a.host = h
	if p := a.Notices(); !p.App || !p.Addons || p.Style != "archivum" {
		t.Fatalf("defaults = %+v", p)
	}
	if r := a.SetNotice("bogus", "on"); r.Err == "" {
		t.Fatal("unknown key accepted")
	}
	if r := a.SetNotice("app", "off"); r.Err != "" {
		t.Fatal(r.Err)
	}
	a.dailyUpdateCheck()
	if len(h.notes) != 0 || strings.Contains(strings.Join(ran, ";"), "update --json") {
		t.Fatalf("app notices off, but: notes %q, ran %q", h.notes, ran)
	}
	if st := loadUpdateState(a.updateStatePath()); time.Since(st.Checked) > time.Minute {
		t.Fatalf("the day's check not remembered: %+v", st)
	}
	a.SetNotice("app", "on")
	a.SetNotice("style", "system")
	a.dailyUpdateCheck()
	if len(h.notices) != 1 || !h.notices[0].System || h.notices[0].Page != "settings/general" || !strings.Contains(h.notices[0].Body, "0.6.1") {
		t.Fatalf("notices = %+v", h.notices)
	}
	if p := a.Notices(); !p.App || p.Style != "system" {
		t.Fatalf("prefs = %+v", p)
	}
	if r := a.SampleNotice(); r.Err != "" || len(h.notices) != 2 || !h.notices[1].System {
		t.Fatalf("sample = %+v, %+v", r, h.notices)
	}
	_ = os.Remove(a.updateStatePath())
}

// TestReadNotice: the notice process' input is bounded and the time it
// stays is kept sane.
func TestReadNotice(t *testing.T) {
	p, err := readNotice(strings.NewReader(`{"title":"T","body":"B","theme":"light","seconds":500}`))
	if err != nil || p.Title != "T" || p.Theme != "light" || p.Seconds != noticeSeconds {
		t.Fatalf("%+v %v", p, err)
	}
	if _, err := readNotice(strings.NewReader(`{"title":"` + strings.Repeat("x", 70<<10) + `"}`)); err == nil {
		t.Fatal("oversized notice accepted")
	}
	// newNoticer: this binary + the environment's verdict (X11 or not)
	a := New(Backend{LoadConfig: func() (*config.Config, error) { return &config.Config{}, nil }})
	t.Setenv("DISPLAY", ":7")
	q := a.newNoticer(func(Notice) {})
	if q == nil || q.exe == "" || q.payload == nil || q.opened == nil {
		t.Fatalf("noticer = %+v", q)
	}
}
