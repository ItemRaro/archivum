package cloudsync

import (
	"context"
	"errors"
	"fmt"
	"time"
	"unicode/utf8"

	"shiva.ddns.net/aerona-bot/archivum/internal/remote"
)

// Settings in the account (inside the encrypted manifest, like the device
// registry): prefs shared by every PC, plus one section per device keyed by
// its install id for what only makes sense on that PC (game paths, backup
// folder). Session, password and recovery key are never part of it.

// SharedSettings are the account-wide preferences.
type SharedSettings struct {
	Language     string    `json:"language,omitempty"` // "", "en", "pt-BR"
	KeepManual   int       `json:"keep_manual"`
	KeepAuto     int       `json:"keep_auto"`
	SyncInterval int       `json:"sync_interval_min,omitempty"` // 0 = default
	Updated      time.Time `json:"updated"`
	By           string    `json:"by"` // device id that wrote them
}

// DeviceSettings are one PC's own settings.
type DeviceSettings struct {
	// BackupDir is an older client's user-chosen backup folder; newer
	// clients have a fixed main folder and save CopyDir instead.
	BackupDir string         `json:"backup_dir,omitempty"`
	CopyDir   string         `json:"copy_dir,omitempty"`
	Installs  []InstallPaths `json:"installs,omitempty"`
	Updated   time.Time      `json:"updated"`
}

// InstallPaths is a registered game on that PC.
type InstallPaths struct {
	Name     string   `json:"name"`
	Exe      string   `json:"exe"`
	Flavor   string   `json:"flavor"`
	Launcher []string `json:"launcher,omitempty"`
}

// Limits for settings read from the account.
const (
	maxSettingsInstalls = 32
	maxSettingsPath     = 4096
	maxLauncherArgs     = 64
	maxKeep             = 10000
)

func okText(s string, max int) bool {
	return len(s) <= max && utf8.ValidString(s)
}

// Check validates shared settings (written by another PC: never trusted
// blindly even though they are authenticated).
func (s SharedSettings) Check() error {
	switch {
	case s.Language != "" && s.Language != "en" && s.Language != "pt-BR":
		return errors.New("cloudsync: settings: unknown language")
	case s.KeepManual < 0 || s.KeepManual > maxKeep || s.KeepAuto < 0 || s.KeepAuto > maxKeep:
		return errors.New("cloudsync: settings: keep count out of range")
	case s.SyncInterval != 0 && (s.SyncInterval < 5 || s.SyncInterval > 1440):
		return errors.New("cloudsync: settings: sync interval out of range")
	case s.By != "" && !remote.ValidDevice(s.By):
		return errors.New("cloudsync: settings: bad device id")
	}
	return nil
}

// Check validates one device's settings.
func (d DeviceSettings) Check() error {
	if !okText(d.BackupDir, maxSettingsPath) || !okText(d.CopyDir, maxSettingsPath) || len(d.Installs) > maxSettingsInstalls {
		return errors.New("cloudsync: device settings: too large")
	}
	for _, in := range d.Installs {
		if in.Name == "" || in.Exe == "" || in.Flavor == "" || !okText(in.Name, 256) ||
			!okText(in.Exe, maxSettingsPath) || !okText(in.Flavor, 256) || len(in.Launcher) > maxLauncherArgs {
			return errors.New("cloudsync: device settings: bad game entry")
		}
		for _, a := range in.Launcher {
			if !okText(a, maxSettingsPath) {
				return errors.New("cloudsync: device settings: bad launcher")
			}
		}
	}
	return nil
}

// checkSettings validates the settings parts of a loaded manifest.
func (m *manifest) checkSettings() error {
	if m.Shared != nil {
		if err := m.Shared.Check(); err != nil {
			return err
		}
	}
	for _, d := range m.Devices {
		if d.Settings != nil {
			if err := d.Settings.Check(); err != nil {
				return fmt.Errorf("%w (device %s)", err, d.ID)
			}
		}
	}
	return nil
}

// Settings returns the account's shared settings (nil = never saved) and
// the device registry with each PC's own section.
func (b *Backend) Settings(ctx context.Context) (*SharedSettings, []DeviceInfo, error) {
	m, _, err := b.load(ctx)
	if err != nil {
		return nil, nil, err
	}
	return m.Shared, m.Devices, nil
}

// PutSettings saves the shared settings and this PC's own section (and
// registers the device). Either part may be nil to leave it as it is.
func (b *Backend) PutSettings(ctx context.Context, from remote.Origin, shared *SharedSettings, own *DeviceSettings) error {
	if from.Device == "" {
		return errors.New("cloudsync: no device id")
	}
	now := b.now()
	if shared != nil {
		s := *shared
		s.Updated, s.By = now, from.Device
		if err := s.Check(); err != nil {
			return err
		}
		shared = &s
	}
	if own != nil {
		d := *own
		d.Updated = now
		if err := d.Check(); err != nil {
			return err
		}
		own = &d
	}
	return b.update(ctx, func(m *manifest) error {
		if err := m.touch(from, now); err != nil {
			return err
		}
		if shared != nil {
			m.Shared = shared
		}
		if own != nil {
			for i := range m.Devices {
				if m.Devices[i].ID == from.Device {
					m.Devices[i].Settings = own
				}
			}
		}
		return nil
	})
}
