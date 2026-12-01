package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"shiva.ddns.net/aerona-bot/archivum/internal/proc"
	"shiva.ddns.net/aerona-bot/archivum/internal/testutil"
)

// Game running = no backup at all (Marcus' rule), manual or game-exit.
// The "game" is a sleep whose argv[0] is the Wow.exe path, which is how
// a Wine process looks to the running check.
func TestBackupRefusedWhileGameRuns(t *testing.T) {
	sleep, err := exec.LookPath("sleep")
	if err != nil {
		t.Skip("no sleep binary")
	}
	t.Setenv("ARCHIVUM_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	exe := testutil.Game(t)
	backups := t.TempDir()
	cli(t, "config", "backup-dir", backups)
	cli(t, "add", exe)

	game := &exec.Cmd{Path: sleep, Args: []string{exe, "30"}}
	if err := game.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = game.Process.Kill()
		_ = game.Wait()
	})
	for i := 0; ; i++ {
		if running, _, _ := proc.Running(exe); running {
			break
		}
		if i == 100 {
			t.Fatal("fake game not seen as running")
		}
		time.Sleep(20 * time.Millisecond)
	}
	for _, args := range [][]string{{"backup"}, {"backup", "--force"}, {"backup", "--exit"}} {
		var out bytes.Buffer
		err := run(args, &out, strings.NewReader(""))
		if err == nil || !strings.Contains(err.Error(), "running") {
			t.Fatalf("%v while the game runs: err %v\n%s", args, err, out.String())
		}
	}
	if n, _ := filepath.Glob(filepath.Join(backups, "*", "*.tar.gz")); len(n) != 0 {
		t.Fatalf("backups written while the game runs: %v", n)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(exe), "WTF", "archivum")); err == nil {
		t.Fatal("WTF/archivum written while the game runs")
	}
}
