package main

import (
	"io"
	"os"
	"path/filepath"
	"runtime"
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
	// The session carries this PC's name (Marcus: always the PC name, no
	// separate sign-in name); --device is gone.
	if out := signup.String(); !strings.Contains(out, "(this PC: SHAR, session ") {
		t.Fatalf("signup session name:\n%s", out)
	}
	if out := cli(t, "cloud", "devices"); !strings.Contains(out, "SHAR") {
		t.Fatalf("cloud devices:\n%s", out)
	}
	if err := run([]string{"cloud", "login", "alice", "--server", f.URL, "--device", "other"}, io.Discard, strings.NewReader("pw-one-two\n")); err == nil || !strings.Contains(err.Error(), "device") {
		t.Fatalf("--device accepted: %v", err)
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
		!strings.Contains(out, "copy folder ("+runtime.GOOS+"): "+backups) {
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

// Marcus' rule: settings sync carries everything EXCEPT the game paths.
// Two PCs with their own games: the shared settings (keep counts, sync
// interval, side menu, copy folder) go both ways, each PC keeps its own
// game path and launcher command. A copy folder that doesn't work on
// the receiving PC is not used there.
func TestSettingsKeepGamePaths(t *testing.T) {
	f := cloudsynctest.New()
	defer f.Close()
	gameA, gameB := testutil.Game(t), testutil.Game(t)
	copyA := t.TempDir()
	load := func(p string) *config.Config {
		t.Helper()
		c, err := config.Load(p)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}

	cfgA := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("ARCHIVUM_CONFIG", cfgA)
	cli(t, "add", gameA)
	cli(t, "launcher", "--set", "lutris lutris:rungame/a-slug")
	cli(t, "config", "copy-dir", copyA)
	cli(t, "config", "keep", "11")
	cli(t, "config", "sync-interval", "45")
	cli(t, "config", "side-menu", "compact")
	cli(t, "config", "theme", "retail")
	cli(t, "config", "retention-days", "60")
	cli(t, "config", "trash-days", "14")
	if err := run([]string{"cloud", "signup", "alice", "--server", f.URL, "--invite", "good-invite"}, io.Discard, strings.NewReader("pw-one-two\n")); err != nil {
		t.Fatal(err)
	}

	// B: another PC with its own game, signs in -> the account wins for
	// the shared settings, its game stays.
	cfgB := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("ARCHIVUM_CONFIG", cfgB)
	cli(t, "add", gameB)
	cli(t, "config", "keep", "3")
	var login strings.Builder
	if err := run([]string{"cloud", "login", "alice", "--server", f.URL}, &login, strings.NewReader("pw-one-two\n")); err != nil {
		t.Fatal(err)
	}
	b := load(cfgB)
	if b.KeepManual != 11 || b.SyncInterval != 45 || !b.SideCompact || b.Theme != "retail" || b.CopyDir != copyA ||
		b.RetentionDays != 60 || b.TrashDays != 14 {
		t.Fatalf("B after sign-in:\n%s\n%+v", login.String(), b)
	}
	if len(b.Installs) != 1 || b.Installs[0].Exe != gameB || len(b.Installs[0].Launcher) != 0 {
		t.Fatalf("B's game changed by the sync: %+v", b.Installs)
	}

	// B changes shared settings and pushes; A pulls: A's game and its
	// launcher command stay A's.
	cli(t, "config", "keep", "4")
	cli(t, "config", "copy-dir", "off")
	cli(t, "config", "retention-days", "off")
	cli(t, "settings", "push")
	t.Setenv("ARCHIVUM_CONFIG", cfgA)
	out := cli(t, "settings", "pull")
	a := load(cfgA)
	if a.KeepManual != 4 || a.CopyDir != "" || a.RetentionDays != 0 || a.TrashDays != 14 {
		t.Fatalf("A after pull:\n%s\n%+v", out, a)
	}
	if len(a.Installs) != 1 || a.Installs[0].Exe != gameA || strings.Join(a.Installs[0].Launcher, " ") != "lutris lutris:rungame/a-slug" {
		t.Fatalf("A's game changed by the sync: %+v", a.Installs)
	}

	// A copy folder that can't work on B (parent missing) stays out.
	gone := filepath.Join(t.TempDir(), "gone", "copies")
	cli(t, "config", "copy-dir", gone)
	cli(t, "settings", "push")
	t.Setenv("ARCHIVUM_CONFIG", cfgB)
	mine := t.TempDir()
	cli(t, "config", "copy-dir", mine)
	if out := cli(t, "settings", "pull"); !strings.Contains(out, "not used on this PC") {
		t.Fatalf("unusable copy folder not reported:\n%s", out)
	}
	if b := load(cfgB); b.CopyDir != mine || b.Installs[0].Exe != gameB {
		t.Fatalf("B after pull of an unusable folder: %+v", b)
	}
	// And the account never holds a game path in the shared part.
	if out := cli(t, "settings"); strings.Count(out, gameA) != 1 || strings.Count(out, gameB) != 1 {
		t.Fatalf("game paths in the account:\n%s", out)
	}
}
