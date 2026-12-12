package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/ItemRaro/archivum/internal/proc"
)

// restartArg starts the window only after process <pid> has ended:
// `archivum --restart-after <pid> [--tray]`. The window's in-app update
// relaunches archivum this way, so the new copy doesn't hand itself over
// to the old one (single instance) while that one is still closing.
const restartArg = "--restart-after"

// restartWait caps the wait for the old process; after it the new one
// starts anyway (worst case it shows the old window, as a second launch).
const restartWait = time.Minute

// parseRestart reads `--restart-after <pid> [--tray]`.
func parseRestart(args []string) (pid int, hidden, ok bool) {
	if len(args) < 2 || len(args) > 3 || args[0] != restartArg {
		return 0, false, false
	}
	pid, err := strconv.Atoi(args[1])
	if err != nil || pid <= 0 {
		return 0, false, false
	}
	if len(args) == 3 {
		if args[2] != "--tray" {
			return 0, false, false
		}
		hidden = true
	}
	return pid, hidden, true
}

// waitGone blocks until process pid has ended (or restartWait passed).
// Where the OS can't wait for another process, a short pause instead.
func waitGone(pid int) {
	ctx, cancel := context.WithTimeout(context.Background(), restartWait)
	defer cancel()
	if err := proc.WaitExit(ctx, pid); errors.Is(err, proc.ErrCantWait) {
		time.Sleep(3 * time.Second)
	}
}

// relaunchCmd is the command that starts a new archivum after this one
// (pid) ends. exe is the binary path; on Windows an update renamed the
// running .exe to <exe>.old, so the new binary is the name without it.
func relaunchCmd(exe string, pid int, hidden bool, goos string) []string {
	if goos == "windows" {
		exe = strings.TrimSuffix(exe, ".old")
	}
	cmd := []string{exe, restartArg, strconv.Itoa(pid)}
	if hidden {
		cmd = append(cmd, "--tray")
	}
	return cmd
}

// relaunch starts the new archivum (it waits for this process to end,
// then opens its window; hidden = in the tray). The caller quits next.
func relaunch(hidden bool) error {
	exe, err := updateExe()
	if err != nil {
		return err
	}
	argv := relaunchCmd(exe, os.Getpid(), hidden, runtime.GOOS)
	c := exec.Command(argv[0], argv[1:]...) // #nosec G204 -- our own binary
	c.SysProcAttr = detachAttr()
	if err := c.Start(); err != nil {
		return err
	}
	return c.Process.Release()
}
