package backup

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ItemRaro/archivum/internal/addons"
	"github.com/ItemRaro/archivum/internal/config"
)

// Addon updates made "without comparing with the previous backup"
// (Marcus: an update often renames, adds or drops folders, so the
// comparison with the backup taken before it always shows differences).
// Such an update is recorded here; every comparison of the AddOns folder
// with a backup older than the update then takes the updated addon's
// folders as what that backup expects. Backups made after the update
// list the new folders anyway. The backups themselves are never changed,
// and restores still show the backup's real list.

// RefChange is one update kept out of the comparison.
type RefChange struct {
	Time    time.Time      `json:"time"`    // when the update was installed
	Folders []string       `json:"folders"` // the addon's folders before the update
	Addons  []addons.Addon `json:"addons"`  // its folders after it, as installed then
}

// refFile is <data dir>/addon-reference/<flavor>.json.
type refFile struct {
	Changes []RefChange `json:"changes"`
}

// maxRefChanges bounds the file; the oldest changes go first.
const maxRefChanges = 200

// maxRefBytes bounds what is read back (our own file, but still).
const maxRefBytes = 4 << 20

func (s *Service) refPath() string {
	return filepath.Join(config.DataDir(), "addon-reference", s.Inst.Flavor+".json")
}

func (s *Service) loadRef() (refFile, error) {
	var f refFile
	raw, err := os.ReadFile(s.refPath())
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return f, nil
	case err != nil:
		return f, err
	case len(raw) > maxRefBytes:
		return f, errors.New("addon reference file too large")
	}
	return f, json.Unmarshal(raw, &f)
}

// RecordNoCompare remembers that the addon with folders before was
// updated to after at time t without comparing with older backups.
func (s *Service) RecordNoCompare(before []string, after []addons.Addon, t time.Time) error {
	if len(before) == 0 && len(after) == 0 {
		return nil
	}
	f, err := s.loadRef()
	if err != nil {
		f = refFile{} // a broken file only loses older exceptions
	}
	c := RefChange{Time: t.UTC(), Folders: append([]string(nil), before...), Addons: append([]addons.Addon(nil), after...)}
	for i := range c.Addons {
		c.Addons[i].Source = nil // the comparison needs folders and versions only
	}
	f.Changes = append(f.Changes, c)
	if n := len(f.Changes) - maxRefChanges; n > 0 {
		f.Changes = f.Changes[n:]
	}
	raw, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	p := s.refPath()
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// ReferenceAddons is the addon list the AddOns folder is compared with
// for backup m: its own list, with every update recorded by
// RecordNoCompare after the backup was made taken as expected. n is how
// many such updates changed the list.
func (s *Service) ReferenceAddons(m *Manifest) (list []addons.Addon, n int) {
	if m == nil {
		return nil, 0
	}
	list = m.Addons
	f, err := s.loadRef()
	if err != nil {
		return list, 0
	}
	for _, c := range f.Changes {
		if !c.Time.After(m.Created) {
			continue
		}
		drop := map[string]bool{}
		for _, x := range c.Folders {
			drop[strings.ToLower(x)] = true
		}
		for _, x := range c.Addons {
			drop[strings.ToLower(x.Folder)] = true
		}
		next := make([]addons.Addon, 0, len(list)+len(c.Addons))
		for _, x := range list {
			if !drop[strings.ToLower(x.Folder)] {
				next = append(next, x)
			}
		}
		list = append(next, c.Addons...)
		n++
	}
	return list, n
}
