package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"shiva.ddns.net/aerona-bot/archivum/internal/cloudsynctest"
	"shiva.ddns.net/aerona-bot/archivum/internal/config"
	"shiva.ddns.net/aerona-bot/archivum/internal/testutil"
)

// archivum settings: PC A saves its settings in the account; a fresh
// install (B) signs in and says "this PC is A": same device id, A's game
// (path checked again), backup folder and the shared prefs.
func TestSettingsCommand(t *testing.T) {
	f := cloudsynctest.New()
	defer f.Close()
	game, backups := testutil.Game(t), t.TempDir()

	cfgA := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("ARCHIVUM_CONFIG", cfgA)
	if err := run([]string{"settings"}, io.Discard, strings.NewReader("")); err == nil {
		t.Fatal("settings without a cloud remote worked")
	}
	cli(t, "config", "copy-dir", backups)
	cli(t, "config", "language", "pt-BR")
	cli(t, "config", "keep", "7")
	cli(t, "add", game)
	cli(t, "device", "set", "--name", "SHAR", "--comment", "gaming PC")
	var signup strings.Builder
	if err := run([]string{"cloud", "signup", "alice", "--server", f.URL, "--invite", "good-invite"}, &signup, strings.NewReader("pw-one-two\n")); err != nil {
		t.Fatal(err)
	}
	// Signing in = the account is the sync target + settings synced once
	// (the account had none: this PC's become the account's).
	if out := signup.String(); !strings.Contains(out, "Sync target: archivum-cloudsync") || !strings.Contains(out, "the account had none") {
		t.Fatalf("signup:\n%s", out)
	}
	if c, _ := config.Load(cfgA); c.Remote == nil || c.Remote.Type != "cloud" {
		t.Fatalf("remote after signup: %+v", c.Remote)
	}
	if out := cli(t, "settings"); !strings.Contains(out, "language: pt-BR") {
		t.Fatalf("settings after signup:\n%s", out)
	}
	if out := cli(t, "settings", "push"); !strings.Contains(out, "this PC (SHAR, 1 game(s))") {
		t.Fatalf("push:\n%s", out)
	}
	a, err := config.Load(cfgA)
	if err != nil {
		t.Fatal(err)
	}
	idA := a.Device.ID
	if out := cli(t, "settings"); !strings.Contains(out, "language: pt-BR") || !strings.Contains(out, "SHAR (this PC)  "+idA) ||
		!strings.Contains(out, "copy folder: "+backups) {
		t.Fatalf("show:\n%s", out)
	}

	// B: a reinstall with an empty config.
	cfgB := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("ARCHIVUM_CONFIG", cfgB)
	var login strings.Builder
	if err := run([]string{"cloud", "login", "alice", "--server", f.URL}, &login, strings.NewReader("pw-one-two\n")); err != nil {
		t.Fatal(err)
	}
	// Fresh install: shared prefs applied at sign-in, but B is NOT
	// registered as a new PC (it may be A after a reinstall).
	if b, _ := config.Load(cfgB); b.Language != "pt-BR" || b.KeepManual != 7 || b.Remote == nil || b.Remote.Type != "cloud" {
		t.Fatalf("after login:\n%s\n%+v", login.String(), b)
	}
	if out := cli(t, "device"); !strings.Contains(out, "PCs in the Cloudsync account: 1\n") {
		t.Fatalf("fresh install registered itself at sign-in:\n%s", out)
	}
	if err := run([]string{"settings", "pull", "--as", "../x"}, io.Discard, strings.NewReader("")); err == nil {
		t.Fatal("bad --as accepted")
	}
	if err := run([]string{"settings", "pull", "--as", strings.Repeat("c", 32)}, io.Discard, strings.NewReader("")); err == nil {
		t.Fatal("unknown device adopted")
	}
	out := cli(t, "settings", "pull", "--as", idA)
	b, err := config.Load(cfgB)
	if err != nil {
		t.Fatal(err)
	}
	if b.Device == nil || b.Device.ID != idA || b.Device.Name != "SHAR" || b.Device.Comment != "gaming PC" ||
		b.Language != "pt-BR" || b.KeepManual != 7 || b.CopyDir != backups || len(b.Installs) != 1 {
		t.Fatalf("after pull --as:\n%s\n%+v", out, b)
	}
	if len(b.Installs) == 1 && b.Installs[0].Exe != a.Installs[0].Exe {
		t.Fatalf("game path: %s", b.Installs[0].Exe)
	}
	// A game whose path is gone on this PC is reported, not registered.
	t.Setenv("ARCHIVUM_CONFIG", cfgA)
	cli(t, "forget", a.Installs[0].Name)
	g2 := testutil.Game(t)
	cli(t, "add", g2)
	cli(t, "settings", "push")
	if err := os.Remove(g2); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ARCHIVUM_CONFIG", cfgB)
	cli(t, "forget", b.Installs[0].Name)
	if out := cli(t, "settings", "pull", "--as", idA); !strings.Contains(out, "not found at") {
		t.Fatalf("missing game not reported:\n%s", out)
	}
	if b, _ := config.Load(cfgB); len(b.Installs) != 0 {
		t.Fatalf("missing game registered: %+v", b.Installs)
	}
}
