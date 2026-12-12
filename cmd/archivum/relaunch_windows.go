//go:build windows

package main

import "syscall"

// detachAttr: a Windows child keeps running after its parent exits.
func detachAttr() *syscall.SysProcAttr { return nil }
