package proc

import (
	"context"
	"errors"
)

// ErrCantWait: this OS (or this process) can't wait for another process
// to end; callers fall back to polling Running.
var ErrCantWait = errors.New("can't wait for the process to end")

// WaitExit blocks until process pid has ended, or ctx is done (then it
// returns ctx.Err()). It costs nothing while it waits: Linux gets told by
// the kernel (pidfd), Windows waits on the process handle. Where neither
// works it returns ErrCantWait at once.
func WaitExit(ctx context.Context, pid int) error {
	if pid <= 0 {
		return ErrCantWait
	}
	return waitExit(ctx, pid)
}
