package proc

import (
	"os"
	"os/exec"
	"testing"
)

func TestAlive(t *testing.T) {
	if !Alive(os.Getpid()) {
		t.Fatal("this process must be alive")
	}
	if Alive(0) || Alive(-1) {
		t.Fatal("pid <= 0")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	// A child that ran and was reaped is gone.
	cmd := exec.Command(exe, "-test.run=^$")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	if Alive(cmd.Process.Pid) {
		t.Fatalf("pid %d still alive after exit", cmd.Process.Pid)
	}
}
