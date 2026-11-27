// Package archive writes and reads archivum's .tar.gz snapshots.
//
// Layout of an archive:
//
//	archivum.json      metadata (always the first entry)
//	WTF/...            the game's WTF directory
package archive

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// ManifestName is the metadata entry at the root of every archive.
const ManifestName = "archivum.json"

// Limits applied to every archive that is read. A real WTF is around 10 MB
// in a few hundred files; heavy Retail setups reach a few hundred MB. The
// limits are far above that, but they stop a damaged or hostile archive
// (a "zip bomb") from filling the disk or exhausting memory. Variables only
// so tests can lower them.
var (
	maxFileSize     int64 = 512 << 20 // one file, unpacked
	maxTotalSize    int64 = 4 << 30   // all files together, unpacked
	maxEntries            = 200_000   // files + folders
	maxManifestSize int64 = 1 << 20
)

// Files are always written as 0644 and folders as 0755, whatever the
// archive says: permissions from an archive (setuid, executable bits,
// world-writable) are never trusted.
const (
	fileMode = 0o644
	dirMode  = 0o755
)

// limiter enforces the limits above while an archive is read.
type limiter struct {
	entries int
	total   int64
}

func (l *limiter) check(hdr *tar.Header) error {
	l.entries++
	if l.entries > maxEntries {
		return fmt.Errorf("archive has more than %d entries; refusing to read it", maxEntries)
	}
	if hdr.Typeflag != tar.TypeReg {
		return nil
	}
	if hdr.Size < 0 || hdr.Size > maxFileSize {
		return fmt.Errorf("%q is %d bytes, above the %d MB per-file limit; refusing to read the archive", hdr.Name, hdr.Size, maxFileSize>>20)
	}
	l.total += hdr.Size
	if l.total > maxTotalSize {
		return fmt.Errorf("archive unpacks to more than %d GB; refusing to read it", maxTotalSize>>30)
	}
	return nil
}

// Create writes dst atomically. srcDir is stored under prefix (e.g. "WTF").
// skip, when non-nil, receives slash paths relative to srcDir and excludes
// matching files/dirs.
func Create(dst string, manifest []byte, srcDir, prefix string, skip func(rel string, isDir bool) bool) (err error) {
	// Walk the real folder when srcDir is a symlink; WalkDir does not
	// descend into a symlinked root.
	if real, rerr := filepath.EvalSymlinks(srcDir); rerr == nil {
		srcDir = real
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".archivum-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	closed := false
	defer func() {
		if err == nil {
			return
		}
		// Failed: drop the partial file so no broken archive is left behind.
		if !closed {
			err = errors.Join(err, tmp.Close())
		}
		if rerr := os.Remove(tmpName); rerr != nil && !errors.Is(rerr, os.ErrNotExist) {
			err = errors.Join(err, rerr)
		}
	}()

	gz, err := gzip.NewWriterLevel(tmp, gzip.BestCompression)
	if err != nil {
		return err
	}
	tw := tar.NewWriter(gz)
	now := time.Now()
	if err := tw.WriteHeader(&tar.Header{
		Name: ManifestName, Mode: 0o644, Size: int64(len(manifest)), ModTime: now, Typeflag: tar.TypeReg,
		Format: tar.FormatPAX,
	}); err != nil {
		return err
	}
	if _, err := tw.Write(manifest); err != nil {
		return err
	}

	err = filepath.WalkDir(srcDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(srcDir, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if rel != "." && skip != nil && skip(rel, d.IsDir()) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		name := prefix
		if rel != "." {
			name = path.Join(prefix, rel)
		}
		switch {
		case d.IsDir():
			return tw.WriteHeader(&tar.Header{Name: name + "/", Mode: 0o755, ModTime: info.ModTime(),
				Typeflag: tar.TypeDir, Format: tar.FormatPAX})
		case info.Mode().IsRegular():
			hdr := &tar.Header{Name: name, Mode: int64(info.Mode().Perm()), Size: info.Size(),
				ModTime: info.ModTime(), Typeflag: tar.TypeReg, Format: tar.FormatPAX}
			if err := tw.WriteHeader(hdr); err != nil {
				return err
			}
			f, err := os.Open(p)
			if err != nil {
				return err
			}
			n, err := io.Copy(tw, f)
			if cerr := f.Close(); err == nil {
				err = cerr
			}
			if err != nil {
				return err
			}
			if n != info.Size() {
				return fmt.Errorf("%s changed size while archiving (is the game running?)", p)
			}
			return nil
		default:
			return nil // symlinks, sockets, etc. are not part of WTF
		}
	})
	if err != nil {
		return err
	}
	if err := tw.Close(); err != nil {
		return err
	}
	if err := gz.Close(); err != nil {
		return err
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	closed = true
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, dst)
}

// open returns a tar reader and a close function; callers must join the
// close error into their own result.
func open(src string) (*tar.Reader, func() error, error) {
	f, err := os.Open(src)
	if err != nil {
		return nil, nil, err
	}
	gz, err := gzip.NewReader(f)
	if err != nil {
		return nil, nil, errors.Join(fmt.Errorf("%s: not a gzip archive: %w", src, err), f.Close())
	}
	return tar.NewReader(gz), func() error { return errors.Join(gz.Close(), f.Close()) }, nil
}

// ReadManifest returns the archivum.json entry.
func ReadManifest(src string) (data []byte, err error) {
	tr, closeFn, err := open(src)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, closeFn()) }()
	var lim limiter
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return nil, fmt.Errorf("%s: no %s inside (not an archivum backup?)", src, ManifestName)
		}
		if err != nil {
			return nil, err
		}
		if err := lim.check(hdr); err != nil {
			return nil, err
		}
		if hdr.Name == ManifestName {
			if hdr.Size > maxManifestSize {
				return nil, fmt.Errorf("%s: %s is larger than %d KB", src, ManifestName, maxManifestSize>>10)
			}
			return io.ReadAll(io.LimitReader(tr, maxManifestSize))
		}
	}
}

// Entry is a regular file in an archive.
type Entry struct {
	Name string // slash path, e.g. "WTF/Config.wtf"
	Size int64
}

// List returns the regular files in src (excluding the manifest).
func List(src string) (entries []Entry, err error) {
	tr, closeFn, err := open(src)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, closeFn()) }()
	var out []Entry
	var lim limiter
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
		if err := lim.check(hdr); err != nil {
			return nil, err
		}
		if hdr.Name == ManifestName {
			continue
		}
		name, err := SafeRel(hdr.Name)
		if err != nil {
			return nil, err
		}
		if hdr.Typeflag == tar.TypeReg {
			out = append(out, Entry{Name: name, Size: hdr.Size})
		}
	}
}

// SafeRel validates an archive path and returns it cleaned. It rejects
// absolute paths, drive letters, backslashes, ".." components, colons
// (Windows drive letters and alternate data streams) and control
// characters.
func SafeRel(name string) (string, error) {
	bad := name == "" || strings.ContainsAny(name, `\:`) || strings.HasPrefix(name, "/")
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			bad = true
		}
	}
	if bad {
		return "", fmt.Errorf("unsafe path in archive: %q", name)
	}
	for _, part := range strings.Split(strings.TrimSuffix(name, "/"), "/") {
		if part == ".." {
			return "", fmt.Errorf("unsafe path in archive: %q", name)
		}
	}
	return path.Clean(name), nil
}

// Extract writes selected files to dstRoot. mapFn receives each cleaned
// archive path and returns the destination slash path relative to dstRoot,
// or ok=false to skip it. Existing files are replaced atomically.
//
// The whole archive is validated (paths and limits) before anything is
// written, so a bad entry near the end can't leave a partial extraction
// behind. Links and device files are never created, and permissions from
// the archive are ignored (files 0644, folders 0755).
func Extract(src, dstRoot string, mapFn func(name string) (string, bool)) (n int, err error) {
	if _, err := List(src); err != nil {
		return 0, err
	}
	tr, closeFn, err := open(src)
	if err != nil {
		return 0, err
	}
	defer func() { err = errors.Join(err, closeFn()) }()
	var lim limiter
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return n, nil
		}
		if err != nil {
			return n, err
		}
		if err := lim.check(hdr); err != nil {
			return n, err
		}
		if hdr.Name == ManifestName {
			continue
		}
		name, err := SafeRel(hdr.Name)
		if err != nil {
			return n, err
		}
		rel, ok := mapFn(name)
		if !ok {
			continue
		}
		rel, err = SafeRel(rel)
		if err != nil {
			return n, err
		}
		dst := filepath.Join(dstRoot, filepath.FromSlash(rel))
		if !within(dstRoot, dst) {
			return n, fmt.Errorf("unsafe path in archive: %q", hdr.Name)
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(dst, dirMode); err != nil {
				return n, err
			}
			// Timestamps are cosmetic; some filesystems (vfat, network
			// mounts) refuse them, and that must not fail a restore.
			_ = os.Chtimes(dst, hdr.ModTime, hdr.ModTime)
		case tar.TypeReg:
			if err := writeFile(dst, tr, fileMode, hdr.ModTime); err != nil {
				return n, err
			}
			n++
		default:
			// ignore links and specials: never create them from an archive
		}
	}
}

func within(root, p string) bool {
	rel, err := filepath.Rel(root, p)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

func writeFile(dst string, r io.Reader, mode fs.FileMode, mtime time.Time) (err error) {
	if err := os.MkdirAll(filepath.Dir(dst), dirMode); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(dst), ".archivum-*.part")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer func() {
		if err != nil {
			if rerr := os.Remove(tmp); rerr != nil && !errors.Is(rerr, os.ErrNotExist) {
				err = errors.Join(err, rerr)
			}
		}
	}()
	_, err = io.Copy(f, r)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	// Mode and timestamps are best effort, like tar/unzip do: filesystems
	// such as vfat or some network mounts reject them, and the content is
	// what matters for the game.
	_ = os.Chmod(tmp, mode)
	_ = os.Chtimes(tmp, mtime, mtime)
	return os.Rename(tmp, dst)
}
