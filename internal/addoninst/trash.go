package addoninst

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"time"
)

// trashEntry matches the dirs trashDir makes: <UTC time>[-n].
var trashEntry = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2}_\d{6}Z)(?:-\d{1,3})?$`)

// PruneTrash deletes the trash dirs (Interface/archivum-trash/<time>/)
// older than maxAge -- the time in the dir name is when the folders were
// moved there. Only dirs archivum made are touched: other names, files
// and symlinks in the trash are left alone. Returns the deleted dir names,
// oldest first. Refusing to run while the game is open is the caller's job.
func PruneTrash(addonsDir string, maxAge time.Duration, now time.Time) ([]string, error) {
	if maxAge <= 0 {
		return nil, errors.New("addoninst: trash age must be positive")
	}
	root := filepath.Join(filepath.Dir(addonsDir), TrashName)
	entries, err := os.ReadDir(root)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	cut := now.Add(-maxAge)
	var old []string
	for _, e := range entries {
		m := trashEntry.FindStringSubmatch(e.Name())
		if m == nil || e.Type()&os.ModeSymlink != 0 || !e.IsDir() {
			continue
		}
		t, err := time.Parse("2006-01-02_150405Z", m[1])
		if err != nil || !t.Before(cut) {
			continue
		}
		old = append(old, e.Name())
	}
	sort.Strings(old)
	var done []string
	var errs []error
	for _, name := range old {
		p := filepath.Join(root, name)
		// Lstat again right before deleting: never follow a link swapped in.
		if st, err := os.Lstat(p); err != nil || !st.IsDir() {
			continue
		}
		if err := os.RemoveAll(p); err != nil {
			errs = append(errs, err)
			continue
		}
		done = append(done, name)
	}
	return done, errors.Join(errs...)
}
