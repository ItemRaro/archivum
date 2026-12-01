package main

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"shiva.ddns.net/aerona-bot/archivum/internal/launch"
	"shiva.ddns.net/aerona-bot/archivum/internal/testutil"
)

func TestLauncherCommand(t *testing.T) {
	t.Setenv("ARCHIVUM_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	exe := testutil.Game(t)
	home := t.TempDir()
	env := launch.Env{GOOS: "linux", Home: home, DataHome: filepath.Join(home, "data"), Config: filepath.Join(home, "cfg")}
	var started [][]string
	oldEnv, oldStart := launchEnv, launchStart
	launchEnv = func() launch.Env { return env }
	launchStart = func(cmd []string) error { started = append(started, cmd); return nil }
	t.Cleanup(func() { launchEnv, launchStart = oldEnv, oldStart })

	cli(t, "add", exe)
	var out bytes.Buffer
	if err := run([]string{"launcher"}, &out, strings.NewReader("")); err == nil || !strings.Contains(err.Error(), "--set") {
		t.Fatalf("nothing detected: err = %v", err)
	}

	// A Lutris entry whose prefix holds the game -> detected.
	prefix := filepath.Dir(filepath.Dir(filepath.Dir(exe)))
	yml := filepath.Join(env.DataHome, "lutris", "games", "battlenet-1.yml")
	if err := os.MkdirAll(filepath.Dir(yml), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(yml, []byte("game:\n  prefix: "+prefix+"\ngame_slug: battlenet\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := cli(t, "launcher", "--start"); !strings.Contains(got, "lutris lutris:rungame/battlenet") || !strings.Contains(got, "detected: "+yml) {
		t.Fatal(got)
	}
	if want := [][]string{{"lutris", "lutris:rungame/battlenet"}}; !reflect.DeepEqual(started, want) {
		t.Fatalf("started %q", started)
	}

	// Own command wins, survives a re-add, and --auto drops it.
	cli(t, "launcher", "--set", `env WINEPREFIX="/my prefix" wine "C:\\BN\\Battle.net.exe"`)
	cli(t, "add", exe)
	if got := cli(t, "launcher"); !strings.Contains(got, `env "WINEPREFIX=/my prefix" wine "C:\\BN\\Battle.net.exe"`) || !strings.Contains(got, "set by you") {
		t.Fatal(got)
	}
	if got := cli(t, "launcher", "--auto"); !strings.Contains(got, "detected:") {
		t.Fatal(got)
	}
	if err := run([]string{"launcher", "--set", `"open`}, &out, strings.NewReader("")); err == nil {
		t.Fatal("unbalanced quote accepted")
	}
	if err := run([]string{"launcher", "--set", "x", "--auto"}, &out, strings.NewReader("")); err == nil {
		t.Fatal("--set with --auto accepted")
	}
}
