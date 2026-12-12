package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestParseRestart: only `--restart-after <pid> [--tray]` is the restart
// form; anything else stays a normal command line.
func TestParseRestart(t *testing.T) {
	for _, c := range []struct {
		args   []string
		pid    int
		hidden bool
		ok     bool
	}{
		{[]string{"--restart-after", "42"}, 42, false, true},
		{[]string{"--restart-after", "42", "--tray"}, 42, true, true},
		{[]string{"--restart-after"}, 0, false, false},
		{[]string{"--restart-after", "x"}, 0, false, false},
		{[]string{"--restart-after", "-1"}, 0, false, false},
		{[]string{"--restart-after", "42", "backup"}, 0, false, false},
		{[]string{"--restart-after", "42", "--tray", "x"}, 0, false, false},
		{[]string{"backup", "42"}, 0, false, false},
	} {
		pid, hidden, ok := parseRestart(c.args)
		if pid != c.pid || hidden != c.hidden || ok != c.ok {
			t.Errorf("%q: got %d %v %v", c.args, pid, hidden, ok)
		}
	}
}

// TestRelaunchCmd: the new copy waits for this pid; on Windows the update
// left the running binary as <exe>.old, the new one has the plain name.
func TestRelaunchCmd(t *testing.T) {
	if got := relaunchCmd("/home/u/.local/bin/archivum", 7, false, "linux"); !reflect.DeepEqual(got,
		[]string{"/home/u/.local/bin/archivum", "--restart-after", "7"}) {
		t.Fatalf("linux: %q", got)
	}
	if got := relaunchCmd(`C:\a\archivum.exe.old`, 7, true, "windows"); !reflect.DeepEqual(got,
		[]string{`C:\a\archivum.exe`, "--restart-after", "7", "--tray"}) {
		t.Fatalf("windows: %q", got)
	}
	if got := relaunchCmd("/x/archivum.old", 7, false, "linux"); got[0] != "/x/archivum.old" {
		t.Fatalf("linux must keep the name: %q", got)
	}
}

// TestRelaunch starts a fake binary the way the window does and checks
// it got the restart arguments with this pid; waitGone returns at once
// for a process that already ended.
func TestRelaunch(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script stands in for the binary")
	}
	dir := t.TempDir()
	out := filepath.Join(dir, "args")
	exe := filepath.Join(dir, "archivum")
	script := "#!/bin/sh\necho \"$@\" > " + out + ".tmp && mv " + out + ".tmp " + out + "\n"
	if err := os.WriteFile(exe, []byte(script), 0o700); err != nil { // #nosec G306 -- test script
		t.Fatal(err)
	}
	old := updateExe
	updateExe = func() (string, error) { return exe, nil }
	defer func() { updateExe = old }()
	if err := relaunch(false); err != nil {
		t.Fatal(err)
	}
	want := "--restart-after " + strconv.Itoa(os.Getpid())
	deadline := time.Now().Add(5 * time.Second)
	for {
		got, err := os.ReadFile(out) // #nosec G304 -- test file
		if err == nil {
			if strings.TrimSpace(string(got)) != want {
				t.Fatalf("args = %q, want %q", got, want)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("relaunched binary did not run")
		}
		time.Sleep(20 * time.Millisecond)
	}

	c := exec.Command("true")
	if err := c.Run(); err != nil {
		t.Skip("no `true`:", err)
	}
	start := time.Now()
	waitGone(c.Process.Pid)
	if d := time.Since(start); d > 5*time.Second {
		t.Fatalf("waitGone for an ended process took %v", d)
	}
}
