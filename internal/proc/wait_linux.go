//go:build linux

package proc

import (
	"context"
	"errors"
	"os"
	"syscall"
)

// sysPidfdOpen is pidfd_open(2): the same number on every Linux
// architecture Go supports (Linux 5.3+).
const sysPidfdOpen = 434

// waitExit opens a pidfd for pid and waits until it becomes readable (the
// process ended) through Go's poller: no thread blocked, no polling.
func waitExit(ctx context.Context, pid int) error {
	fd, _, errno := syscall.Syscall(sysPidfdOpen, uintptr(pid), 0, 0)
	switch {
	case errno == syscall.ESRCH:
		return nil // already gone
	case errno != 0:
		return ErrCantWait // old kernel, seccomp, ...
	}
	if err := syscall.SetNonblock(int(fd), true); err != nil {
		return errors.Join(ErrCantWait, syscall.Close(int(fd)))
	}
	f := os.NewFile(fd, "pidfd")
	rc, err := f.SyscallConn()
	if err != nil {
		return errors.Join(ErrCantWait, f.Close())
	}
	done := make(chan error, 1)
	go func() {
		asked := false
		// The first call says "not yet", so Read waits for the fd to be
		// readable; the second call (after the wake-up) ends it.
		done <- rc.Read(func(uintptr) bool {
			if !asked {
				asked = true
				return false
			}
			return true
		})
	}()
	select {
	case err := <-done:
		cerr := f.Close()
		if err != nil {
			return ErrCantWait // e.g. the fd can't be polled here
		}
		return cerr
	case <-ctx.Done():
		cerr := f.Close() // wakes the Read up
		// The Read ends with an error because WE closed the fd ("use of
		// closed file", which is poll.ErrFileClosing, not os.ErrClosed):
		// expected after our own Close, so its value says nothing new.
		if rerr := <-done; rerr == nil {
			return cerr // the exit won the race with the cancel: report it
		}
		if cerr != nil {
			return errors.Join(ctx.Err(), cerr)
		}
		return ctx.Err()
	}
}
