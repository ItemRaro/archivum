// Package config loads and saves archivum's per-machine configuration.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"shiva.ddns.net/aerona-bot/archivum/internal/gameinstall"
)

const (
	DefaultKeepManual = 20
	DefaultKeepAuto   = 10
)

// Config is stored as JSON in the user's config directory.
type Config struct {
	BackupDir  string                `json:"backup_dir"`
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

	path string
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
	if c.BackupDir == "" {
		c.BackupDir = DefaultBackupDir()
	}
	if c.KeepManual <= 0 {
		c.KeepManual = DefaultKeepManual
	}
	if c.KeepAuto <= 0 {
		c.KeepAuto = DefaultKeepAuto
	}
	return c, nil
}

// Path returns where this config is stored.
func (c *Config) Path() string { return c.path }

// Save writes the config atomically.
func (c *Config) Save() error {
	sort.Slice(c.Installs, func(i, j int) bool { return c.Installs[i].Name < c.Installs[j].Name })
	data, err := json.MarshalIndent(c, "", "  ")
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
