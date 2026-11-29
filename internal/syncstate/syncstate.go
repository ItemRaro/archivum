// Package syncstate stores this machine's sync base: per game flavor, the
// remote backup the WTF folder was last synced with. It lives next to the
// config (state.json) and never travels between machines. See
// docs/sync.md.
package syncstate

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Format is the version of state.json.
const Format = 1

// Base is the last sync point of one flavor.
type Base struct {
	Key      string    `json:"key"`       // remote key of the backup
	SyncHash string    `json:"sync_hash"` // wtf.SyncHash of WTF right after the sync
	At       time.Time `json:"at"`
}

// State is the whole file.
type State struct {
	Format int             `json:"format"`
	Bases  map[string]Base `json:"bases"` // by flavor

	path string
}

// PathFor returns state.json next to the config file at configPath.
func PathFor(configPath string) string {
	return filepath.Join(filepath.Dir(configPath), "state.json")
}

// Load reads the state at path; a missing file is an empty state.
func Load(path string) (*State, error) {
	s := &State{Format: Format, Bases: map[string]Base{}, path: path}
	data, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return s, nil
	case err != nil:
		return nil, err
	}
	if err := json.Unmarshal(data, s); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	if s.Format != Format {
		return nil, fmt.Errorf("%s: unsupported format %d (newer archivum?)", path, s.Format)
	}
	if s.Bases == nil {
		s.Bases = map[string]Base{}
	}
	return s, nil
}

// Get returns the base of flavor, if any.
func (s *State) Get(flavor string) (Base, bool) {
	b, ok := s.Bases[flavor]
	return b, ok
}

// Set records the base of flavor and saves the file.
func (s *State) Set(flavor string, b Base) error {
	s.Bases[flavor] = b
	return s.save()
}

// save writes the file atomically (temp file + rename).
func (s *State) save() (err error) {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(s.path), ".state-*.json")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, os.Remove(f.Name()))
		}
	}()
	_, err = f.Write(append(data, '\n'))
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), s.path)
}
