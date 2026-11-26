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

// Create writes dst atomically. srcDir is stored under prefix (e.g. "WTF").
// skip, when non-nil, receives slash paths relative to srcDir and excludes
// matching files/dirs.
func Create(dst string, manifest []byte, srcDir, prefix string, skip func(rel string, isDir bool) bool) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".archivum-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			tmp.Close()
			os.Remove(tmpName)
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
			defer f.Close()
			n, err := io.Copy(tw, f)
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
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, dst); err != nil {
		return err
	}
	ok = true
	return nil
}

func open(src string) (*tar.Reader, func(), error) {
	f, err := os.Open(src)
	if err != nil {
		return nil, nil, err
	}
	gz, err := gzip.NewReader(f)
	if err != nil {
		f.Close()
		return nil, nil, fmt.Errorf("%s: not a gzip archive: %w", src, err)
	}
	return tar.NewReader(gz), func() { gz.Close(); f.Close() }, nil
}

// ReadManifest returns the archivum.json entry.
func ReadManifest(src string) ([]byte, error) {
	tr, closeFn, err := open(src)
	if err != nil {
		return nil, err
	}
	defer closeFn()
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return nil, fmt.Errorf("%s: no %s inside (not an archivum backup?)", src, ManifestName)
		}
		if err != nil {
			return nil, err
		}
		if hdr.Name == ManifestName {
			return io.ReadAll(io.LimitReader(tr, 64<<20))
		}
	}
}

// Entry is a regular file in an archive.
type Entry struct {
	Name string // slash path, e.g. "WTF/Config.wtf"
	Size int64
}

// List returns the regular files in src (excluding the manifest).
func List(src string) ([]Entry, error) {
	tr, closeFn, err := open(src)
	if err != nil {
		return nil, err
	}
	defer closeFn()
	var out []Entry
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
		if hdr.Typeflag == tar.TypeReg && hdr.Name != ManifestName {
			out = append(out, Entry{Name: hdr.Name, Size: hdr.Size})
		}
	}
}

// SafeRel validates an archive path and returns it cleaned. It rejects
// absolute paths, drive letters and any ".." component.
func SafeRel(name string) (string, error) {
	if name == "" || strings.Contains(name, "\\") || strings.HasPrefix(name, "/") ||
		(len(name) > 1 && name[1] == ':') {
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
func Extract(src, dstRoot string, mapFn func(name string) (string, bool)) (int, error) {
	tr, closeFn, err := open(src)
	if err != nil {
		return 0, err
	}
	defer closeFn()
	n := 0
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return n, nil
		}
		if err != nil {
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
			if err := os.MkdirAll(dst, 0o755); err != nil {
				return n, err
			}
			_ = os.Chtimes(dst, hdr.ModTime, hdr.ModTime)
		case tar.TypeReg:
			if err := writeFile(dst, tr, fs.FileMode(hdr.Mode).Perm()|0o600, hdr.ModTime); err != nil {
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

func writeFile(dst string, r io.Reader, mode fs.FileMode, mtime time.Time) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(dst), ".archivum-*.part")
	if err != nil {
		return err
	}
	tmp := f.Name()
	if _, err := io.Copy(f, r); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	_ = os.Chmod(tmp, mode)
	_ = os.Chtimes(tmp, mtime, mtime)
	if err := os.Rename(tmp, dst); err != nil {
		os.Remove(tmp)
		return errors.Join(err)
	}
	return nil
}
