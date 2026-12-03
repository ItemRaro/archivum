package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// exportBackup: archivum export [-g game] <ref> <destination> [--force]
//
// Saves a copy of one backup somewhere else (e.g. to send it to a friend,
// who applies it with restore-friend). The destination is a file name or
// an existing folder (the backup keeps its name there). An existing file
// is only replaced with --force. The copy is written to a temp file next
// to the destination and renamed into place, so a failed copy leaves
// nothing half-written behind.
func (a *app) exportBackup(args []string) error {
	fs := flag.NewFlagSet("export", flag.ContinueOnError)
	game := fs.String("g", "", "game name")
	force := fs.Bool("force", false, "replace an existing file")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 2 {
		return errors.New("usage: archivum export [-g game] <ref> <destination file or folder> [--force]")
	}
	s, err := a.service(*game)
	if err != nil {
		return err
	}
	e, err := s.Resolve(pos[0])
	if err != nil {
		return err
	}
	dst, err := filepath.Abs(pos[1])
	if err != nil {
		return err
	}
	if st, err := os.Stat(dst); err == nil && st.IsDir() {
		dst = filepath.Join(dst, filepath.Base(e.Path))
	}
	src, err := filepath.Abs(e.Path)
	if err != nil {
		return err
	}
	if same(src, dst) {
		return errors.New("export: the destination is the backup itself")
	}
	if st, err := os.Lstat(dst); err == nil {
		if !st.Mode().IsRegular() {
			return fmt.Errorf("export: %s exists and is not a file", dst)
		}
		if !*force {
			return fmt.Errorf("export: %s already exists (--force to replace it)", dst)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	n, err := copyAtomic(src, dst)
	if err != nil {
		return fmt.Errorf("export: %w", err)
	}
	a.printf("Exported %s (%s)\n", filepath.Base(e.Path), humanBytes(n))
	a.printf("Saved to: %s\n", dst)
	a.printf("A friend applies it with: archivum restore-friend <file> (or Restore a friend's settings in the window)\n")
	return nil
}

// same reports whether a and b name the same existing file.
func same(a, b string) bool {
	if a == b {
		return true
	}
	sa, err1 := os.Stat(a)
	sb, err2 := os.Stat(b)
	return err1 == nil && err2 == nil && os.SameFile(sa, sb)
}

// copyAtomic copies src to dst via a temp file in dst's folder + rename.
func copyAtomic(src, dst string) (n int64, err error) {
	in, err := os.Open(src)
	if err != nil {
		return 0, err
	}
	defer func() { err = errors.Join(err, in.Close()) }()
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".archivum-export-*")
	if err != nil {
		return 0, err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, os.Remove(tmp.Name()))
		}
	}()
	n, err = io.Copy(tmp, in)
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return n, err
	}
	if err = os.Chmod(tmp.Name(), 0o600); err != nil {
		return n, err
	}
	return n, os.Rename(tmp.Name(), dst)
}
