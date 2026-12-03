package wui

import (
	"strings"
	"testing"

	"shiva.ddns.net/aerona-bot/archivum/internal/config"
	"shiva.ddns.net/aerona-bot/archivum/internal/gameinstall"
)

// The friend's backup path only ever comes from the system file dialog;
// FriendRestore passes the options on and refuses while the game runs.
func TestFriendRestore(t *testing.T) {
	var calls []string
	running := false
	inst := gameinstall.Install{Name: "forever", Exe: "/g/_forever_/Wow.exe", Flavor: "forever"}
	a := New(Backend{
		Run: func(args ...string) (string, error) {
			calls = append(calls, strings.Join(args, " "))
			return "plan", nil
		},
		LoadConfig: func() (*config.Config, error) {
			return &config.Config{Installs: []gameinstall.Install{inst}}, nil
		},
		Running: func(string) (bool, int, bool) { return running, 42, true },
		Locale:  "en_US.UTF-8",
	})
	if _, err := a.PickFriendBackup(); err == nil {
		t.Fatal("no window: the dialog can't open")
	}
	h := &fakeHost{}
	a.host = h
	if r := a.FriendRestore("forever", false, false, true); r.Err == "" || len(calls) != 0 {
		t.Fatalf("nothing chosen yet: %+v %v", r, calls)
	}
	if p, err := a.PickFriendBackup(); err != nil || p.Name != "" {
		t.Fatalf("cancelled dialog: %+v %v", p, err)
	}
	h.file = "/home/u/Downloads/forever_2026-12-01_200000Z.tar.gz"
	if p, err := a.PickFriendBackup(); err != nil || p.Name != "forever_2026-12-01_200000Z.tar.gz" {
		t.Fatalf("pick: %+v %v", p, err)
	}
	a.FriendRestore("forever", false, false, true)
	a.FriendRestore("forever", true, true, false)
	want := []string{
		"restore-friend -g forever " + h.file + " --dry-run",
		"restore-friend -g forever " + h.file + " --config --characters --yes",
	}
	if strings.Join(calls, "\n") != strings.Join(want, "\n") {
		t.Fatalf("calls:\n%s", strings.Join(calls, "\n"))
	}
	running = true
	if r := a.FriendRestore("forever", false, false, false); r.Err == "" || len(calls) != 2 {
		t.Fatalf("restored while the game runs: %+v", r)
	}
}
