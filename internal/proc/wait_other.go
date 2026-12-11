//go:build !linux && !windows

package proc

import "context"

// waitExit: not available here; the caller polls.
func waitExit(context.Context, int) error { return ErrCantWait }
