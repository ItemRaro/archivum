package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"shiva.ddns.net/aerona-bot/archivum/internal/backup"
	"shiva.ddns.net/aerona-bot/archivum/internal/config"
)

// The main backup folder is fixed (config.MainBackupDir); Cloudsync works
// on it. The optional copy folder (config copy-dir) is for third-party
// sync apps or a safety copy: archivum copies new backups into it, one way,
// and reads from it only on `archivum copies import`.

// copyBackup copies src to dir/name through a temporary name that List()
// ignores, so a half-written copy never shows up as a backup. check, when
// set, runs on the temporary file before it is moved into place.
func copyBackup(src, dir, name string, check func(string) error) (err error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp := filepath.Join(dir, ".incoming-"+name)
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, in.Close()) }()
	out, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if err = errors.Join(err, out.Close()); err == nil && check != nil {
		err = check(tmp)
	}
	if err == nil {
		err = os.Rename(tmp, filepath.Join(dir, name))
	}
	if err != nil {
		if rmErr := os.Remove(tmp); rmErr != nil && !os.IsNotExist(rmErr) {
			err = errors.Join(err, rmErr)
		}
	}
	return err
}

// backupFiles lists the backup archives (by name) directly in dir.
func backupFiles(dir string) (map[string]os.FileInfo, error) {
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return map[string]os.FileInfo{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := map[string]os.FileInfo{}
	for _, e := range entries {
		if !e.Type().IsRegular() {
			continue
		}
		if _, ok := backup.ParseName(e.Name()); !ok {
			continue
		}
		if fi, err := e.Info(); err == nil {
			out[e.Name()] = fi
		}
	}
	return out, nil
}

// migrateBackupDir moves an older config's own backup folder into the
// fixed main folder: its backups are COPIED (and checked) into the main
// folder, then it becomes the copy folder, so nothing is lost and the
// third-party sync app pointed at it keeps working.
func (a *app) migrateBackupDir() error {
	old := a.cfg.LegacyBackupDir()
	if old == "" {
		return nil
	}
	copied, kept := 0, 0
	flavors, err := os.ReadDir(old)
	if os.IsNotExist(err) {
		// Gone (e.g. an unmounted or wiped disk): nothing to copy, and it
		// must not become the copy folder, or copies would recreate it.
		a.cfg.FinishMigration(false)
		fmt.Fprintf(os.Stderr, "archivum: backups now live in %s (fixed folder); the old backup folder %s doesn't exist any more.\n", a.cfg.BackupDir, old)
		return a.cfg.Save()
	}
	if err != nil {
		// Unreadable right now: keep working, try again next time.
		fmt.Fprintf(os.Stderr, "archivum: old backup folder %s: %v (backups not moved yet)\n", old, err)
		return nil
	}
	for _, f := range flavors {
		if !f.IsDir() || strings.HasPrefix(f.Name(), ".") {
			continue
		}
		flavor := f.Name()
		src, err := backupFiles(filepath.Join(old, flavor))
		if err != nil {
			fmt.Fprintf(os.Stderr, "archivum: old backup folder %s: %v (backups not moved yet)\n", old, err)
			return nil
		}
		have, err := backupFiles(filepath.Join(a.cfg.BackupDir, flavor))
		if err != nil {
			return err
		}
		for name := range src {
			if _, ok := have[name]; ok {
				kept++ // the main folder's file wins; the other stays in the copy folder
				continue
			}
			err := copyBackup(filepath.Join(old, flavor, name), filepath.Join(a.cfg.BackupDir, flavor), name,
				func(p string) error { return checkPulled(p, flavor) })
			if err != nil {
				fmt.Fprintf(os.Stderr, "archivum: %s: %v (left in %s)\n", name, err, old)
				continue
			}
			copied++
		}
	}
	a.cfg.FinishMigration(true)
	if err := a.cfg.Save(); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "archivum: backups now live in %s (fixed folder). Copied %d backup(s) from %s, "+
		"which is now the copy folder (archivum copies new backups into it).\n", a.cfg.BackupDir, copied, old)
	if kept > 0 {
		fmt.Fprintf(os.Stderr, "archivum: %d backup(s) were already in the main folder and were kept as they are.\n", kept)
	}
	return nil
}

// copyOut copies the backups of s that the copy folder doesn't have yet.
// Nothing is ever deleted or replaced there. It returns how many were
// copied; with no copy folder it does nothing.
func (a *app) copyOut(s *backup.Service) (int, error) {
	if a.cfg.CopyDir == "" {
		return 0, nil
	}
	dst := filepath.Join(a.cfg.CopyDir, s.Inst.Flavor)
	have, err := backupFiles(dst)
	if err != nil {
		return 0, err
	}
	list, err := s.List()
	if err != nil {
		return 0, err
	}
	n := 0
	for _, e := range list {
		name := filepath.Base(e.Path)
		if _, ok := have[name]; ok {
			continue
		}
		if err := copyBackup(e.Path, dst, name, nil); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// copyOutNotice runs copyOut after a backup/download; a failure is a
// warning, the backup itself is fine.
func (a *app) copyOutNotice(s *backup.Service) {
	n, err := a.copyOut(s)
	switch {
	case err != nil:
		a.printf("  warning: copy folder %s: %v\n", a.cfg.CopyDir, err)
	case n > 0:
		a.printf("  copied %d backup(s) to the copy folder %s\n", n, a.cfg.CopyDir)
	}
}

// copies: archivum copies [-g game] [push | import]
func (a *app) copies(args []string) error {
	fs := flag.NewFlagSet("copies", flag.ContinueOnError)
	game := fs.String("g", "", "game name (default: all games)")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	action := ""
	if len(pos) > 1 {
		return errors.New("usage: archivum copies [-g game] [push | import]")
	}
	if len(pos) == 1 {
		action = pos[0]
		if action != "push" && action != "import" {
			return fmt.Errorf("unknown action %q (push or import)", action)
		}
	}
	if a.cfg.CopyDir == "" {
		return errors.New("no copy folder set. Choose one with: archivum config copy-dir <path>")
	}
	if len(a.cfg.Installs) == 0 {
		return errors.New("no games registered. Run: archivum add <path/to/Wow.exe>")
	}
	a.printf("Main folder: %s\nCopy folder: %s\n", a.cfg.BackupDir, a.cfg.CopyDir)
	for _, in := range a.cfg.Installs {
		if *game != "" && in.Name != *game {
			continue
		}
		s, err := a.service(in.Name)
		if err != nil {
			return err
		}
		mine, err := backupFiles(s.Dir())
		if err != nil {
			return err
		}
		theirs, err := backupFiles(filepath.Join(a.cfg.CopyDir, in.Flavor))
		if err != nil {
			return err
		}
		var onlyMain, onlyCopy []string
		for n := range mine {
			if _, ok := theirs[n]; !ok {
				onlyMain = append(onlyMain, n)
			}
		}
		for n := range theirs {
			if _, ok := mine[n]; !ok {
				onlyCopy = append(onlyCopy, n)
			}
		}
		switch action {
		case "":
			a.printf("%s: %d only in the main folder, %d only in the copy folder\n", in.Name, len(onlyMain), len(onlyCopy))
		case "push":
			n, err := a.copyOut(s)
			if err != nil {
				return err
			}
			a.printf("%s: copied %d backup(s) to the copy folder\n", in.Name, n)
		case "import":
			sort.Strings(onlyCopy)
			if err := a.importCopies(s, onlyCopy); err != nil {
				return err
			}
		}
	}
	return nil
}

// importCopies brings backups that exist only in the copy folder into the
// main folder (checked like a download: they may come from another PC via
// a third-party sync app). Nothing is restored.
func (a *app) importCopies(s *backup.Service, names []string) error {
	src := filepath.Join(a.cfg.CopyDir, s.Inst.Flavor)
	n, bad := 0, 0
	for _, name := range names {
		err := copyBackup(filepath.Join(src, name), s.Dir(), name,
			func(p string) error { return checkPulled(p, s.Inst.Flavor) })
		if err != nil {
			a.printf("  skipped %s: %v\n", name, err)
			bad++
			continue
		}
		a.printf("  imported %s\n", name)
		n++
	}
	a.printf("%s: imported %d backup(s), skipped %d.\n", s.Inst.Name, n, bad)
	if n > 0 {
		a.printf("  to apply one: archivum restore -g %s <name> --dry-run\n", s.Inst.Name)
	}
	return nil
}

// copyDirText is the copy folder for `archivum config`.
func copyDirText(c *config.Config) string {
	if c.CopyDir == "" {
		return "- (none)"
	}
	return c.CopyDir
}

// checkCopyDir tells whether dir can be the copy folder on this PC: an
// absolute path of this system, not the main folder or inside it, and
// either an existing folder or a missing one whose parent folder exists
// (the first copy creates it). Used for folders typed here and for the
// one that comes with the account's settings from another PC.
func checkCopyDir(dir, main string) error {
	if !filepath.IsAbs(dir) {
		return errors.New("not an absolute path on this system")
	}
	dir, main = filepath.Clean(dir), filepath.Clean(main)
	if dir == main || strings.HasPrefix(dir, main+string(filepath.Separator)) {
		return fmt.Errorf("the copy folder can't be the main backup folder (%s) or inside it", main)
	}
	fi, err := os.Stat(dir)
	switch {
	case err == nil && !fi.IsDir():
		return errors.New("not a folder")
	case err == nil:
		return nil
	case !errors.Is(err, fs.ErrNotExist):
		return err
	}
	if fi, err := os.Stat(filepath.Dir(dir)); err != nil || !fi.IsDir() {
		return errors.New("neither the folder nor its parent folder exists on this PC")
	}
	return nil
}
