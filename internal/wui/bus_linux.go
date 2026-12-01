//go:build wails && linux

package wui

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// noSessionBus reports that no D-Bus session bus can be reached. The tray
// (StatusNotifierItem) and single-instance lock both live on that bus; when
// Wails can't claim it, it exits with status 1 and no message. Mirrors
// godbus' lookup without autolaunch: $DBUS_SESSION_BUS_ADDRESS, then
// $XDG_RUNTIME_DIR/bus (or /run/user/<uid>/bus).
func noSessionBus() bool {
	if addr := os.Getenv("DBUS_SESSION_BUS_ADDRESS"); addr != "" {
		// unix:path=/x/bus (other transports: assume reachable)
		for _, part := range strings.Split(strings.TrimPrefix(addr, "unix:"), ",") {
			if p, ok := strings.CutPrefix(part, "path="); ok {
				_, err := os.Stat(p)
				return err != nil
			}
		}
		return false
	}
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		dir = filepath.Join("/run/user", strconv.Itoa(os.Getuid()))
	}
	_, err := os.Stat(filepath.Join(dir, "bus"))
	return err != nil
}
