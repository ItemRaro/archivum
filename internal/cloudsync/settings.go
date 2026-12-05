package cloudsync

import (
	"context"
	"errors"
	"fmt"
	"time"
	"unicode/utf8"

	"shiva.ddns.net/aerona-bot/archivum/internal/config"
	"shiva.ddns.net/aerona-bot/archivum/internal/remote"
)

// Settings in the account (inside the encrypted manifest, like the device
// registry): prefs shared by every PC, plus one section per device keyed by
// its install id for the GAME PATHS, which only make sense on that PC
// (Marcus' rule: everything is shared except where each PC's games are).
// Session, password and recovery key are never part of it.

// SharedSettings are the account-wide preferences.
type SharedSettings struct {
	Language     string `json:"language,omitempty"` // "", "en", "pt-BR"
	KeepManual   int    `json:"keep_manual"`
	KeepAuto     int    `json:"keep_auto"`
	SyncInterval int    `json:"sync_interval_min,omitempty"` // 0 = default
	// SideCompact: the window's side menu collapsed (nil = not saved by
	// an older client).
	SideCompact *bool `json:"side_compact,omitempty"`
	// Theme: the window's color theme (config.Themes, "" = default).
	Theme string `json:"theme,omitempty"`
	// RetentionDays / TrashDays: backup and addon-trash retention in days
	// (0 = off; nil = not saved by an older client -> each PC keeps its own).
	RetentionDays *int `json:"retention_days,omitempty"`
	TrashDays     *int `json:"trash_days,omitempty"`
	// CopyDirs is the optional copy folder per operating system
	// (runtime.GOOS -> path, "" = none): a Windows path means nothing on
	// Linux. A missing key = never saved for that system. PutSettings
	// merges the keys, so one PC only replaces its own system's folder.
	CopyDirs map[string]string `json:"copy_dirs,omitempty"`
	Updated  time.Time         `json:"updated"`
	By       string            `json:"by"` // device id that wrote them
}

// DeviceSettings are one PC's own settings.
type DeviceSettings struct {
	// BackupDir is an older client's user-chosen backup folder and
	// CopyDir an earlier per-PC copy folder; both are only read now (the
	// copy folder is shared, SharedSettings.CopyDirs).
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
	maxCopyDirs         = 8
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
	case !config.ValidTheme(s.Theme):
		return errors.New("cloudsync: settings: unknown theme")
	case s.KeepManual < 0 || s.KeepManual > maxKeep || s.KeepAuto < 0 || s.KeepAuto > maxKeep:
		return errors.New("cloudsync: settings: keep count out of range")
	case s.SyncInterval != 0 && (s.SyncInterval < 5 || s.SyncInterval > 1440):
		return errors.New("cloudsync: settings: sync interval out of range")
	case badDays(s.RetentionDays) || badDays(s.TrashDays):
		return errors.New("cloudsync: settings: retention days out of range")
	case s.By != "" && !remote.ValidDevice(s.By):
		return errors.New("cloudsync: settings: bad device id")
	case len(s.CopyDirs) > maxCopyDirs:
		return errors.New("cloudsync: settings: too many copy folders")
	}
	for goos, dir := range s.CopyDirs {
		if !validGOOS(goos) || !okText(dir, maxSettingsPath) {
			return errors.New("cloudsync: settings: bad copy folder")
		}
	}
	return nil
}

// badDays: a retention in days outside 0..config.MaxDays.
func badDays(d *int) bool { return d != nil && (*d < 0 || *d > config.MaxDays) }

// validGOOS: a short lowercase name like "linux" or "windows".
func validGOOS(s string) bool {
	if s == "" || len(s) > 16 {
		return false
	}
	for _, r := range s {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') {
			return false
		}
	}
	return true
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
			// Copy folders of the other systems stay as they are.
			s := *shared
			if m.Shared != nil && len(m.Shared.CopyDirs) > 0 {
				merged := map[string]string{}
				for k, v := range m.Shared.CopyDirs {
					merged[k] = v
				}
				for k, v := range shared.CopyDirs {
					merged[k] = v
				}
				s.CopyDirs = merged
				if err := s.Check(); err != nil {
					return err
				}
			}
			m.Shared = &s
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
