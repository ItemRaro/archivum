//go:build !windows

package main

import "syscall"

// detachAttr puts the relaunched archivum in its own session, so it
// doesn't go down with the old one's terminal or process group.
func detachAttr() *syscall.SysProcAttr { return &syscall.SysProcAttr{Setsid: true} }
