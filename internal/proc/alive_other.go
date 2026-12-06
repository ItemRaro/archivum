//go:build !windows

package proc

import (
	"os"
	"strconv"
)

// Alive reports whether a process with this pid exists (/proc/<pid>).
// Without /proc it reports false, so a lock left by that pid counts as
// stale rather than blocking forever.
func Alive(pid int) bool {
	if pid <= 0 {
		return false
	}
	_, err := os.Stat("/proc/" + strconv.Itoa(pid))
	return err == nil
}
