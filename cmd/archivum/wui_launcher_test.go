package main

import (
	"path/filepath"
	"strings"
	"testing"

	"shiva.ddns.net/aerona-bot/archivum/internal/launch"
	"shiva.ddns.net/aerona-bot/archivum/internal/testutil"
	"shiva.ddns.net/aerona-bot/archivum/internal/wui"
)

// TestWailsLauncher drives the card's "Open Battle.net" + launcher command.
func TestWailsLauncher(t *testing.T) {
	t.Setenv("ARCHIVUM_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	exe := testutil.Game(t)
	cli(t, "add", exe)
	cli(t, "config", "language", "pt-BR")
	home := t.TempDir()
	env := launch.Env{GOOS: "linux", Home: home, DataHome: filepath.Join(home, "d"), Config: filepath.Join(home, "c")}
	var started [][]string
	oldEnv, oldStart := launchEnv, launchStart
	launchEnv = func() launch.Env { return env }
	launchStart = func(cmd []string) error { started = append(started, cmd); return nil }
	t.Cleanup(func() { launchEnv, launchStart = oldEnv, oldStart })
	running := false
	a := wui.New(wui.Backend{Run: cliRun, LoadConfig: loadConfig, Launcher: launcherCmd, Version: "test",
		Running: func(string) (bool, int, bool) { return running, 4242, true }})
	games, err := a.Games()
	if err != nil || len(games) != 1 {
		t.Fatal(games, err)
	}
	name := games[0].Name

	if l := a.Launcher(name); l.Cmd != "" || !strings.Contains(l.Err, "Nada detectado") {
		t.Fatalf("nothing detected: %+v", l)
	}
	if r := a.SetLauncher(name, `lutris lutris:rungame/battlenet`); r.Err != "" {
		t.Fatal(r)
	}
	if l := a.Launcher(name); l.Cmd != "lutris lutris:rungame/battlenet" || l.Source != "comando seu" {
		t.Fatalf("own: %+v", l)
	}
	running = true
	if r := a.Launch(name); !strings.Contains(r.Err, "4242") || len(started) != 0 {
		t.Fatalf("launch while running: %+v %q", r, started)
	}
	running = false
	if r := a.Launch(name); r.Err != "" || !strings.Contains(r.Out, "Jogar") || len(started) != 1 {
		t.Fatalf("launch: %+v %q", r, started)
	}
	if r := a.SetLauncher(name, "  "); r.Err == "" { // back to detection: nothing found
		t.Fatalf("auto with nothing to detect: %+v", r)
	}
	if l := a.Launcher(name); l.Err == "" {
		t.Fatalf("own command not dropped: %+v", l)
	}
}
