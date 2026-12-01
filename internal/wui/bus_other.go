//go:build wails && !linux

package wui

// noSessionBus: only Linux needs D-Bus for the tray and single instance.
func noSessionBus() bool { return false }
