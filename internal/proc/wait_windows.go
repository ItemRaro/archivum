//go:build windows

package proc

import (
	"context"
	"errors"
	"syscall"
)

// errInvalidParameter is ERROR_INVALID_PARAMETER: OpenProcess's answer
// for a pid that doesn't exist.
const errInvalidParameter = syscall.Errno(87)

// waitExit waits on the process handle (SYNCHRONIZE right only), in short
// kernel waits so ctx can stop it.
func waitExit(ctx context.Context, pid int) (err error) {
	h, err := syscall.OpenProcess(syscall.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		if errors.Is(err, errInvalidParameter) {
			return nil // no such process: already gone
		}
		return ErrCantWait
	}
	defer func() { err = errors.Join(err, syscall.CloseHandle(h)) }()
	for {
		ev, err := syscall.WaitForSingleObject(h, 500)
		switch {
		case err != nil || ev == syscall.WAIT_FAILED:
			return ErrCantWait
		case ev == syscall.WAIT_OBJECT_0:
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
}
