// Package config loads and saves archivum's per-machine configuration.
package config

import (
	"cmp"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ItemRaro/archivum/internal/gameinstall"
)

const (
	DefaultKeepManual = 20
	DefaultKeepAuto   = 10
)

// Config is stored as JSON in the user's config directory.
type Config struct {
	// BackupDir is the fixed main backup folder (MainBackupDir), set by
	// Load. In the file it only holds an old user-chosen folder that still
	// has to be migrated (see LegacyBackupDir).
	BackupDir  string                `json:"backup_dir,omitempty"`
	KeepManual int                   `json:"keep_manual"`
	KeepAuto   int                   `json:"keep_auto"`
	Installs   []gameinstall.Install `json:"installs"`
	Remote     *Remote               `json:"remote,omitempty"`
	// Language of the desktop window: "en" or "pt-BR"; empty = system locale.
	Language string `json:"language,omitempty"`
	// SyncInterval is the tray app's automatic sync interval in minutes
	// (0 = default, see autosync); SyncPaused stops the automatic syncs.
	SyncInterval int  `json:"sync_interval_min,omitempty"`
	SyncPaused   bool `json:"sync_paused,omitempty"`
	// Device identifies this install across sign-ins (see EnsureDevice).
	Device *Device `json:"device,omitempty"`
	// SideCompact keeps the window's side menu collapsed to icons.
	SideCompact bool `json:"side_compact,omitempty"`
	// Theme is the window's color theme (one of Themes; "" = dark).
	Theme string `json:"theme,omitempty"`
	// CopyDir is the optional second backup folder: archivum only copies
	// new backups into it (for Drive, Syncthing, ... or a safety copy).
	CopyDir string `json:"copy_dir,omitempty"`
	// CurseForgePrev is the curseforge:// handler that was set before
	// archivum took the links over (`archivum curseforge-links on`); it is
	// given back on "off". Machine-local, never synced.
	CurseForgePrev string `json:"curseforge_prev_handler,omitempty"`
	// RetentionDays (0 = off): backups older than this many days are
	// deleted, but never the newest KeepManual / KeepAuto -- with it set
	// the keep counts are a floor instead of a cap (backup.Retention).
	RetentionDays int `json:"retention_days,omitempty"`
	// TrashDays (0 = off): addon folders in Interface/archivum-trash older
	// than this many days are deleted after the next addon install/
	// uninstall (never while the game runs).
	TrashDays int `json:"trash_days,omitempty"`
	// UpdateNoCompare is the last choice of the window's "don't compare
	// with the previous backup" box on addon updates (its default next time).
	UpdateNoCompare bool `json:"update_no_compare,omitempty"`
	// NotifyAppOff / NotifyAddonsOff turn off the tray app's daily notice
	// of a new archivum version / of addon updates (on by default).
	NotifyAppOff    bool `json:"notify_app_updates_off,omitempty"`
	NotifyAddonsOff bool `json:"notify_addon_updates_off,omitempty"`
	// NotifySystem shows notices as the system's notifications instead of
	// archivum's own notice window.
	NotifySystem bool `json:"notify_system,omitempty"`

	path      string
	legacyDir string // user-chosen backup folder of an older config
}

// Device is this install's identity for sync: a random ID made once
// (backups uploaded from here carry it, so they can be grouped by PC even
// after a re-login), a name (default: host name) and a free comment.
type Device struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Comment string `json:"comment,omitempty"`
}

// Limits of the user-editable device fields (runes).
const (
	MaxDeviceName    = 64
	MaxDeviceComment = 200
)

// EnsureDevice returns this install's device, making a new random ID (and
// the host name as name) the first time. changed says the caller must Save.
func (c *Config) EnsureDevice() (d Device, changed bool, err error) {
	if c.Device != nil && len(c.Device.ID) == 32 && isLowerHex(c.Device.ID) {
		d = *c.Device
		if d.Name == "" {
			d.Name, changed = hostName(), true
			c.Device.Name = d.Name
		}
		return d, changed, nil
	}
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return d, false, err
	}
	d = Device{ID: hex.EncodeToString(b[:]), Name: hostName()}
	if c.Device != nil {
		d.Name, d.Comment = cmp.Or(c.Device.Name, d.Name), c.Device.Comment
	}
	c.Device = &d
	return d, true, nil
}

// PCName is this PC's name (Settings > This PC; default = the host name)
// without creating the device. The Cloudsync sign-in always uses it as
// the session name (Marcus: no second, diverging name at sign-in).
func (c *Config) PCName() string {
	if c.Device != nil && c.Device.Name != "" {
		return c.Device.Name
	}
	return hostName()
}

// SetDevice changes the name and/or comment (nil = keep).
func (c *Config) SetDevice(name, comment *string) error {
	if _, _, err := c.EnsureDevice(); err != nil {
		return err
	}
	if name != nil {
		n := strings.TrimSpace(*name)
		if n == "" || utf8.RuneCountInString(n) > MaxDeviceName || strings.ContainsFunc(n, unicode.IsControl) {
			return fmt.Errorf("device name must be 1-%d characters, no control characters", MaxDeviceName)
		}
		c.Device.Name = n
	}
	if comment != nil {
		m := strings.TrimSpace(*comment)
		if utf8.RuneCountInString(m) > MaxDeviceComment || strings.ContainsFunc(m, unicode.IsControl) {
			return fmt.Errorf("device comment must be at most %d characters, no control characters", MaxDeviceComment)
		}
		c.Device.Comment = m
	}
	return nil
}

func isLowerHex(s string) bool {
	for _, r := range s {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return false
		}
	}
	return true
}

func hostName() string {
	h, err := os.Hostname()
	if err != nil || h == "" {
		return "unknown"
	}
	if utf8.RuneCountInString(h) > MaxDeviceName {
		h = string([]rune(h)[:MaxDeviceName])
	}
	return h
}

// Remote is where backups are synced (see docs/sync.md). Type is "folder"
// for now; Path is the synced folder.
type Remote struct {
	Type string `json:"type"`
	Path string `json:"path,omitempty"`
}

// DefaultPath returns the config file location, honoring ARCHIVUM_CONFIG.
func DefaultPath() (string, error) {
	if p := os.Getenv("ARCHIVUM_CONFIG"); p != "" {
		return p, nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "archivum", "config.json"), nil
}

// DefaultBackupDir is ~/.local/share/archivum/backups (XDG_DATA_HOME aware),
// or %LOCALAPPDATA%\archivum\backups on Windows.
func DefaultBackupDir() string {
	if d := os.Getenv("XDG_DATA_HOME"); d != "" {
		return filepath.Join(d, "archivum", "backups")
	}
	if d := os.Getenv("LOCALAPPDATA"); d != "" {
		return filepath.Join(d, "archivum", "backups")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(".", "archivum-backups")
	}
	return filepath.Join(home, ".local", "share", "archivum", "backups")
}

// DataDir is archivum's own data folder (addon install queue, ...):
// ~/.local/share/archivum (XDG_DATA_HOME aware) or %LOCALAPPDATA%\archivum.
// With ARCHIVUM_CONFIG set it is the config file's folder, so a test or
// scratch setup stays self-contained.
func DataDir() string {
	if p := os.Getenv("ARCHIVUM_CONFIG"); p != "" {
		return filepath.Dir(p)
	}
	return filepath.Dir(DefaultBackupDir())
}

// MainBackupDir is the fixed main backup folder, <DataDir>/backups (=
// DefaultBackupDir unless ARCHIVUM_CONFIG is set). It is not user-chosen:
// Cloudsync works on it. A second folder for third-party sync apps is
// Config.CopyDir.
func MainBackupDir() string { return filepath.Join(DataDir(), "backups") }

// LegacyBackupDir is the user-chosen backup folder of an older config
// (before the main folder became fixed), or "" when there is none. The
// caller copies its backups into MainBackupDir and then calls
// FinishMigration.
func (c *Config) LegacyBackupDir() string { return c.legacyDir }

// FinishMigration forgets the old backup folder as the main folder; with
// asCopy it becomes the copy folder (unless one is set already).
func (c *Config) FinishMigration(asCopy bool) {
	if asCopy && c.legacyDir != "" && c.CopyDir == "" {
		c.CopyDir = c.legacyDir
	}
	c.legacyDir = ""
}

// Load reads the config at path; a missing file yields defaults.
func Load(path string) (*Config, error) {
	c := &Config{path: path}
	data, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		return nil, err
	default:
		if err := json.Unmarshal(data, c); err != nil {
			return nil, fmt.Errorf("parse %s: %w", path, err)
		}
	}
	main := MainBackupDir()
	if c.BackupDir != "" && filepath.Clean(c.BackupDir) != filepath.Clean(main) {
		c.legacyDir = filepath.Clean(c.BackupDir)
	}
	c.BackupDir = main
	if c.CopyDir != "" && filepath.Clean(c.CopyDir) == filepath.Clean(main) {
		c.CopyDir = "" // a copy into itself is no copy
	}
	if c.KeepManual <= 0 {
		c.KeepManual = DefaultKeepManual
	}
	if c.KeepAuto <= 0 {
		c.KeepAuto = DefaultKeepAuto
	}
	if c.RetentionDays < 0 || c.RetentionDays > MaxDays {
		c.RetentionDays = 0
	}
	if c.TrashDays < 0 || c.TrashDays > MaxDays {
		c.TrashDays = 0
	}
	return c, nil
}

// MaxDays caps RetentionDays and TrashDays (about ten years).
const MaxDays = 3650

// Path returns where this config is stored.
func (c *Config) Path() string { return c.path }

// Save writes the config atomically.
func (c *Config) Save() error {
	sort.Slice(c.Installs, func(i, j int) bool { return c.Installs[i].Name < c.Installs[j].Name })
	// The main folder is fixed, so it isn't stored; an old folder that
	// hasn't been migrated yet stays until FinishMigration.
	out := *c
	out.BackupDir = c.legacyDir
	data, err := json.MarshalIndent(&out, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(c.path), 0o755); err != nil {
		return err
	}
	tmp := c.path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, c.path)
}

// Upsert adds or replaces an install by name.
func (c *Config) Upsert(in gameinstall.Install) {
	for i := range c.Installs {
		if c.Installs[i].Name == in.Name {
			c.Installs[i] = in
			return
		}
	}
	c.Installs = append(c.Installs, in)
}

// Remove deletes an install by name.
func (c *Config) Remove(name string) bool {
	for i := range c.Installs {
		if c.Installs[i].Name == name {
			c.Installs = append(c.Installs[:i], c.Installs[i+1:]...)
			return true
		}
	}
	return false
}

// Find returns the install called name; with an empty name it returns the
// only registered install, or an error if there are zero or several.
func (c *Config) Find(name string) (gameinstall.Install, error) {
	if name == "" {
		switch len(c.Installs) {
		case 0:
			return gameinstall.Install{}, errors.New("no game registered yet; run: archivum add <path/to/Wow.exe>")
		case 1:
			return c.Installs[0], nil
		default:
			return gameinstall.Install{}, fmt.Errorf("several games registered (%s); pick one with -g <name>", c.names())
		}
	}
	for _, in := range c.Installs {
		if strings.EqualFold(in.Name, name) {
			return in, nil
		}
	}
	return gameinstall.Install{}, fmt.Errorf("no game named %q (registered: %s)", name, c.names())
}

func (c *Config) names() string {
	var n []string
	for _, in := range c.Installs {
		n = append(n, in.Name)
	}
	if len(n) == 0 {
		return "none"
	}
	return strings.Join(n, ", ")
}

// Themes are the window's color themes; the first one is the default.
var Themes = []string{"dark", "light", "classic", "retail", "forever"}

// ValidTheme reports whether t is a known theme ("" = default).
func ValidTheme(t string) bool {
	if t == "" {
		return true
	}
	for _, x := range Themes {
		if x == t {
			return true
		}
	}
	return false
}
