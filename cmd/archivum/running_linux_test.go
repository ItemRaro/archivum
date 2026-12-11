package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ItemRaro/archivum/internal/proc"
	"github.com/ItemRaro/archivum/internal/testutil"
)

// Game running = no backup at all (Marcus' rule), manual or game-exit.
// The "game" is a sleep whose argv[0] is the Wow.exe path, which is how
// a Wine process looks to the running check.
func TestBackupRefusedWhileGameRuns(t *testing.T) {
	sleep, err := exec.LookPath("sleep")
	if err != nil {
		t.Skip("no sleep binary")
	}
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("ARCHIVUM_CONFIG", cfgPath)
	exe := testutil.Game(t)
	backups := filepath.Join(filepath.Dir(cfgPath), "backups") // the fixed main folder
	cli(t, "add", exe)

	game := &exec.Cmd{Path: sleep, Args: []string{exe, "30"}}
	if err := game.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = game.Process.Kill()
		_ = game.Wait()
	})
	// Wall-clock deadline, not an iteration count: a loaded CI runner
	// (race detector, packages tested in parallel) can make each /proc
	// scan slow.
	for deadline := time.Now().Add(15 * time.Second); ; {
		running, _, supported := proc.Running(exe)
		if running {
			break
		}
		if time.Now().After(deadline) {
			cmdline, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", game.Process.Pid))
			t.Fatalf("fake game (pid %d) not seen as running (supported %v); its cmdline %q (err %v), exe %q",
				game.Process.Pid, supported, cmdline, err, exe)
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

	// Addon processes always go to the queue; with the game running it
	// only runs after the game is gone (install, uninstall alike).
	addonsDir := filepath.Join(filepath.Dir(exe), "Interface", "AddOns")
	z := writeZip(t, map[string]string{"Bag/Bag.toc": "## Version: 3\n"})
	var out bytes.Buffer
	if got := cli(t, "addons", "install", z, "--yes"); !strings.Contains(got, "Queued x.zip") || !strings.Contains(got, "the queue runs when it closes") {
		t.Fatalf("install while running:\n%s", got)
	}
	if got := cli(t, "addons", "install", z, "--yes"); !strings.Contains(got, "Already queued") {
		t.Fatalf("same zip again:\n%s", got)
	}
	if err := os.MkdirAll(filepath.Join(addonsDir, "Old"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := cli(t, "addons", "uninstall", "Old", "--yes"); !strings.Contains(got, "Uninstall Old") {
		t.Fatalf("uninstall while running:\n%s", got)
	}
	if got := cli(t, "addons", "queue"); !strings.Contains(got, "Install Bag 3") || !strings.Contains(got, "zip: x.zip") {
		t.Fatal(got)
	}
	if _, err := os.Stat(filepath.Join(addonsDir, "Old")); err != nil {
		t.Fatal("uninstalled while the game runs")
	}
	if err := run([]string{"addons", "queue", "--run"}, &out, strings.NewReader("")); err == nil || !strings.Contains(err.Error(), "running") {
		t.Fatalf("queue --run while running: %v", err)
	}
	if _, err := os.Stat(filepath.Join(addonsDir, "Bag")); !os.IsNotExist(err) {
		t.Fatal("AddOns written while the game runs")
	}
	_ = game.Process.Kill()
	_ = game.Wait()
	if got := cli(t, "addons", "queue", "--run"); !strings.Contains(got, "Install queue: installed 2, failed 0.") ||
		!strings.Contains(got, "1 installed, 1 removed") {
		t.Fatal(got)
	}
	if _, err := os.Stat(filepath.Join(addonsDir, "Bag", "Bag.toc")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(addonsDir, "Old")); !os.IsNotExist(err) {
		t.Fatal("queued uninstall didn't run")
	}
	if got := cli(t, "addons", "queue"); !strings.Contains(got, "empty") {
		t.Fatal(got)
	}
}
