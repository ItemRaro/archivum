//go:build wails && linux

package wui

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNoSessionBus(t *testing.T) {
	dir := t.TempDir()
	sock := filepath.Join(dir, "bus")
	if err := os.WriteFile(sock, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		addr, runtime string
		missing       bool
	}{
		{"unix:path=" + sock, "", false},
		{"unix:path=" + sock + ",guid=abc", "", false},
		{"unix:path=" + filepath.Join(dir, "gone"), "", true},
		{"unix:abstract=/tmp/dbus-x,guid=1", "", false},
		{"", dir, false},
		{"", t.TempDir(), true},
	} {
		t.Setenv("DBUS_SESSION_BUS_ADDRESS", c.addr)
		t.Setenv("XDG_RUNTIME_DIR", c.runtime)
		if got := noSessionBus(); got != c.missing {
			t.Errorf("addr=%q runtime=%q: noSessionBus=%v, want %v", c.addr, c.runtime, got, c.missing)
		}
	}
}
