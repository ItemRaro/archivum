package wui

import (
	"errors"
	"strings"
	"testing"

	"shiva.ddns.net/aerona-bot/archivum/internal/config"
	"shiva.ddns.net/aerona-bot/archivum/internal/gameinstall"
)

func syncApp(t *testing.T, remote bool, outs map[string]string, fail string) (*App, *[]string, *fakeHost) {
	t.Helper()
	var calls []string
	cfg := &config.Config{Installs: []gameinstall.Install{{Name: "forever"}, {Name: "classic"}}}
	if remote {
		cfg.Remote = &config.Remote{Type: "folder", Path: "/x"}
	}
	a := New(Backend{
		Run: func(args ...string) (string, error) {
			c := strings.Join(args, " ")
			calls = append(calls, c)
			var err error
			if fail != "" && strings.Contains(c, fail) {
				err = errors.New("remote offline")
			}
			return outs[c], err
		},
		LoadConfig: func() (*config.Config, error) { return cfg, nil },
		Locale:     "pt_BR.UTF-8",
	})
	h := &fakeHost{}
	a.host = h
	return a, &calls, h
}

func TestBackgroundSyncSummary(t *testing.T) {
	outs := map[string]string{
		"sync -g forever --background": "Downloaded x\nBackground sync: pushed 1, downloaded 2, conflicts 1.\n",
		"sync -g classic --background": "Background sync: pushed 0, downloaded 1, conflicts 0.\n",
	}
	a, calls, h := syncApp(t, true, outs, "")
	s := a.CheckNow() // no timer: inline
	if s.Pushed != 1 || s.Downloaded != 3 || s.Conflicts != 1 || len(s.Errors) != 0 {
		t.Fatalf("summary %+v", s)
	}
	if len(*calls) != 2 {
		t.Fatalf("calls %v", *calls)
	}
	a.notifySync(s)
	if len(h.notes) != 1 || !strings.Contains(h.notes[0], "3 backup(s) novo(s)") ||
		!strings.Contains(h.notes[0], "Nada foi restaurado") || !strings.Contains(h.notes[0], "cópia local foi mantida") {
		t.Fatalf("notification %q", h.notes)
	}
	// Nothing new for the user = no notification.
	a.notifySync(SyncSummary{Pushed: 4})
	if len(h.notes) != 1 {
		t.Fatalf("pushes alone notified: %q", h.notes)
	}
}

func TestBackgroundSyncNoRemoteAndErrors(t *testing.T) {
	a, calls, _ := syncApp(t, false, nil, "")
	if s := a.CheckNow(); !s.Skipped || len(*calls) != 0 {
		t.Fatalf("no remote: %+v %v", s, *calls)
	}
	a, _, h := syncApp(t, true, nil, "classic")
	s := a.backgroundSync(false)
	if len(s.Errors) != 1 || !strings.HasPrefix(s.Errors[0], "classic: remote offline") {
		t.Fatalf("errors %+v", s)
	}
	a.notifySync(s)
	if len(h.notes) != 1 || !strings.Contains(h.notes[0], "falhou") {
		t.Fatalf("error not notified: %q", h.notes)
	}
}

// The timer only syncs with Cloudsync; a folder remote syncs on clicks.
func TestAutoSyncCloudOnly(t *testing.T) {
	outs := map[string]string{
		"sync -g forever --background": "Background sync: pushed 1, downloaded 0, conflicts 0.\n",
		"sync -g classic --background": "Background sync: pushed 0, downloaded 0, conflicts 0.\n",
	}
	a, calls, h := syncApp(t, true, outs, "")
	if s := a.backgroundSync(true); !s.Skipped || !s.NotCloud || len(*calls) != 0 {
		t.Fatalf("folder remote synced by the timer: %+v %v", s, *calls)
	}
	if st := a.AutoSync(); !st.Remote || st.Cloud {
		t.Fatalf("state %+v", st)
	}
	if s := a.SyncNow(); s.Pushed != 1 || len(*calls) != 2 {
		t.Fatalf("manual folder sync: %+v %v", s, *calls)
	}
	cfg, _ := a.b.LoadConfig()
	cfg.Remote = &config.Remote{Type: "cloud"}
	if s := a.backgroundSync(true); s.Skipped || s.Pushed != 1 || len(*calls) != 4 {
		t.Fatalf("cloud remote not synced by the timer: %+v %v", s, *calls)
	}
	if st := a.AutoSync(); !st.Cloud || st.LastSync != "" {
		t.Fatalf("state %+v", st)
	}
	a.autoSyncRun()
	if st := a.AutoSync(); st.LastSync == "" || st.LastError != "" {
		t.Fatalf("after a timer run %+v", st)
	}
	// A click always answers, also when there's nothing new.
	a.notifyCheck(SyncSummary{Pushed: 1})
	a.notifyCheck(SyncSummary{Skipped: true})
	if len(h.notes) != 2 || !strings.Contains(h.notes[0], "Tudo em dia") || !strings.Contains(h.notes[1], "Nenhum destino") {
		t.Fatalf("check notifications %q", h.notes)
	}
}

func TestGameExitedBacksUpEveryGame(t *testing.T) {
	a, calls, h := syncApp(t, true, nil, "classic --exit")
	a.gameExited()
	want := []string{"backup -g forever --exit --note game closed", "backup -g classic --exit --note game closed"}
	if strings.Join(*calls, "|") != strings.Join(want, "|") {
		t.Fatalf("calls %v", *calls)
	}
	if len(h.notes) != 1 || !strings.Contains(h.notes[0], "classic") {
		t.Fatalf("failed exit backup not notified: %q", h.notes)
	}
}

func TestSyncSettingsSaved(t *testing.T) {
	a, calls, h := syncApp(t, true, nil, "")
	if r := a.SetSyncPaused(true); r.Err != "" {
		t.Fatal(r.Err)
	}
	if r := a.SetSyncInterval(15); r.Err != "" {
		t.Fatal(r.Err)
	}
	a.SetSyncInterval(0)
	want := "config sync-pause on|config sync-interval 15|config sync-interval default"
	if got := strings.Join(*calls, "|"); got != want {
		t.Fatalf("calls %q", got)
	}
	if h.relabels != 1 {
		t.Fatalf("tray not refreshed after pause: %d", h.relabels)
	}
	if st := a.AutoSync(); !st.Remote || st.Interval != 30 {
		t.Fatalf("state %+v", st)
	}
}

func TestSchedulerFromConfig(t *testing.T) {
	a, _, _ := syncApp(t, true, nil, "")
	running := map[string]bool{}
	a.b.Running = func(exe string) (bool, int, bool) { return running[exe], 1, true }
	cfg, _ := a.b.LoadConfig()
	cfg.Installs[1].Exe = "/g/classic/Wow.exe"
	cfg.SyncInterval = 12
	cfg.SyncPaused = true
	s := a.newScheduler()
	if s.Interval.Minutes() != 12 || !s.Status().Paused {
		t.Fatalf("scheduler %v %+v", s.Interval, s.Status())
	}
	if a.anyGameRunning() {
		t.Fatal("nothing runs yet")
	}
	running["/g/classic/Wow.exe"] = true
	if !a.anyGameRunning() {
		t.Fatal("second game running not seen")
	}
}
