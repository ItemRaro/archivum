package backup

import (
	"strings"
	"unicode"

	"shiva.ddns.net/aerona-bot/archivum/internal/config"
)

// maxOriginName caps the PC name shown for a backup (the manifest comes
// from an archive that may have been made elsewhere).
const maxOriginName = 64

// Origin says which PC made a backup: its name (the device name stamped at
// backup time, else the host name of backups made before device ids) and
// whether that is this install. Backups without a device id count as this
// PC's when the host name matches.
func (m *Manifest) Origin(self *config.Device, host string) (name string, here bool) {
	name = m.DeviceName
	if name == "" {
		name = m.Machine
	}
	name = cleanName(name)
	switch {
	case m.Device != "":
		here = self != nil && m.Device == self.ID
	default:
		here = m.Machine == "" || m.Machine == host
	}
	return name, here
}

func cleanName(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, strings.TrimSpace(s))
	if r := []rune(s); len(r) > maxOriginName {
		s = string(r[:maxOriginName]) + "…"
	}
	return s
}
