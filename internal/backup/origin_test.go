package backup

import (
	"strings"
	"testing"

	"shiva.ddns.net/aerona-bot/archivum/internal/config"
)

func TestOrigin(t *testing.T) {
	self := &config.Device{ID: strings.Repeat("a", 32), Name: "raid-pc"}
	for _, c := range []struct {
		m        Manifest
		self     *config.Device
		name     string
		here     bool
		describe string
	}{
		{Manifest{Device: self.ID, DeviceName: "raid-pc", Machine: "h1"}, self, "raid-pc", true, "own device"},
		{Manifest{Device: strings.Repeat("b", 32), DeviceName: "work", Machine: "h1"}, self, "work", false, "other device, same host name"},
		{Manifest{Device: self.ID, DeviceName: "x"}, nil, "x", false, "no device here yet"},
		{Manifest{Machine: "h1"}, self, "h1", true, "old backup, same host"},
		{Manifest{Machine: "h2"}, self, "h2", false, "old backup, other host"},
		{Manifest{}, self, "", true, "old backup without anything"},
		{Manifest{Device: "z", DeviceName: "evil\x1b[31m\n" + strings.Repeat("é", 100)}, self, "evil[31m" + strings.Repeat("é", 56) + "…", false, "hostile name cleaned + capped"},
	} {
		name, here := c.m.Origin(c.self, "h1")
		if name != c.name || here != c.here {
			t.Errorf("%s: got %q %v, want %q %v", c.describe, name, here, c.name, c.here)
		}
	}
}
