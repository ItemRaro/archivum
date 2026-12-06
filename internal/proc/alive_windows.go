//go:build windows

package proc

import (
	"errors"
	"syscall"
)

// stillActive is the exit code GetExitCodeProcess reports for a process
// that hasn't ended (STILL_ACTIVE).
const stillActive = 259

// Alive reports whether a process with this pid is still running. A
// process we may not open (another user's) exists, so it counts as alive.
func Alive(pid int) (alive bool) {
	if pid <= 0 {
		return false
	}
	h, err := syscall.OpenProcess(processQueryLimitedInformation, false, uint32(pid))
	if err != nil {
		return errors.Is(err, syscall.ERROR_ACCESS_DENIED)
	}
	defer func() {
		if syscall.CloseHandle(h) != nil {
			alive = true // unsure: keep the lock rather than break it
		}
	}()
	var code uint32
	if err := syscall.GetExitCodeProcess(h, &code); err != nil {
		return true
	}
	return code == stillActive
}
