package remote

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"shiva.ddns.net/aerona-bot/archivum/internal/backup"
)

// RecordSuffix is appended to a backup file name to get its checksum record.
const RecordSuffix = ".json"

// maxRecordSize bounds a checksum record read from the folder.
const maxRecordSize = 64 << 10

// Folder is a backend on a folder that something else keeps in sync
// (Syncthing, a cloud drive desktop app, a NAS share, an rclone mount).
//
// Layout: <Root>/<flavor>/<backup>.tar.gz plus <backup>.tar.gz.json, the
// checksum record. Each backup has its own record (no shared index file),
// so two machines uploading at the same time never edit the same file and
// the sync tool never has to resolve a conflict. Sync tools copy files in
// any order, so a backup is listed only once its record is valid and the
// data file has the recorded size; Get also checks the checksum.
type Folder struct {
	Root string
	Now  func() time.Time
}

func (f *Folder) now() time.Time {
	if f.Now != nil {
		return f.Now().UTC()
	}
	return time.Now().UTC()
}

func (f *Folder) paths(key string) (data, record string, err error) {
	flavor, name, err := SplitKey(key)
	if err != nil {
		return "", "", err
	}
	data = filepath.Join(f.Root, flavor, name)
	return data, data + RecordSuffix, nil
}

// readRecord reads and checks the record of key. It never follows a
// symlink and refuses anything but a small regular file.
func readRecord(path, key string) (Record, error) {
	var r Record
	fi, err := os.Lstat(path)
	if err != nil {
		return r, err
	}
	if !fi.Mode().IsRegular() || fi.Size() > maxRecordSize {
		return r, fmt.Errorf("remote: %s: record is not a small regular file", key)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return r, err
	}
	if err := json.Unmarshal(data, &r); err != nil {
		return r, fmt.Errorf("remote: %s: record: %w", key, err)
	}
	return r, r.Check(key)
}

// List implements Backend. Incomplete or invalid entries are skipped, not
// reported as errors: on a synced folder they are usually still arriving.
func (f *Folder) List(ctx context.Context, flavor string) ([]Object, error) {
	if !ValidFlavor(flavor) {
		return nil, fmt.Errorf("remote: invalid flavor %q", flavor)
	}
	ents, err := os.ReadDir(filepath.Join(f.Root, flavor))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Object
	for _, e := range ents {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		name, ok := strings.CutSuffix(e.Name(), RecordSuffix)
		if !ok {
			continue
		}
		key := Key(flavor, name)
		if !ValidKey(key) {
			continue
		}
		data, rec, _ := f.paths(key)
		r, err := readRecord(rec, key)
		if err != nil {
			continue
		}
		fi, err := os.Lstat(data)
		if err != nil || !fi.Mode().IsRegular() || fi.Size() != r.Size {
			continue
		}
		out = append(out, r.Object)
	}
	// Oldest first by backup time (key order would put 0.1.x names last).
	at := func(o Object) time.Time {
		_, name, _ := SplitKey(o.Key)
		n, _ := backup.ParseName(name)
		return n.Time
	}
	sort.Slice(out, func(i, j int) bool {
		ti, tj := at(out[i]), at(out[j])
		if !ti.Equal(tj) {
			return ti.Before(tj)
		}
		return out[i].Key < out[j].Key
	})
	return out, nil
}

// Put implements Backend: the data is written to a temporary name, synced
// and renamed, then the record is written the same way. An existing key is
// refused (backup names carry the time to the second, so a clash means
// the same backup was already uploaded).
func (f *Folder) Put(ctx context.Context, key, srcPath string, from Origin) (Object, error) {
	data, rec, err := f.paths(key)
	if err != nil {
		return Object{}, err
	}
	if _, err := os.Lstat(rec); err == nil {
		return Object{}, fmt.Errorf("remote: %s already exists", key)
	}
	src, err := os.Open(srcPath)
	if err != nil {
		return Object{}, err
	}
	defer func() { _ = src.Close() }() // read-only
	if err := os.MkdirAll(filepath.Dir(data), 0o755); err != nil {
		return Object{}, err
	}
	n, sum, err := writeAtomic(data, func(w io.Writer) (int64, string, error) {
		n, sum, err := hashingCopy(ctx, w, src, MaxObjectSize)
		if err == nil && n > MaxObjectSize {
			err = fmt.Errorf("remote: %s is larger than %d bytes", srcPath, MaxObjectSize)
		}
		if err == nil && n == 0 {
			err = fmt.Errorf("remote: %s is empty", srcPath)
		}
		return n, sum, err
	})
	if err != nil {
		return Object{}, err
	}
	obj := Object{Key: key, Size: n, SHA256: sum, Machine: from.Machine, Device: from.Device, Uploaded: f.now()}
	body, err := json.MarshalIndent(Record{Format: RecordFormat, Object: obj}, "", "  ")
	if err != nil {
		return Object{}, err
	}
	if _, _, err := writeAtomic(rec, func(w io.Writer) (int64, string, error) {
		k, err := w.Write(append(body, '\n'))
		return int64(k), "", err
	}); err != nil {
		return Object{}, errors.Join(err, os.Remove(data))
	}
	return obj, nil
}

// Get implements Backend.
func (f *Folder) Get(ctx context.Context, key, dstPath string) (Object, error) {
	data, rec, err := f.paths(key)
	if err != nil {
		return Object{}, err
	}
	r, err := readRecord(rec, key)
	if errors.Is(err, os.ErrNotExist) {
		return Object{}, ErrNotFound
	}
	if err != nil {
		return Object{}, err
	}
	fi, err := os.Lstat(data)
	if errors.Is(err, os.ErrNotExist) {
		return Object{}, fmt.Errorf("remote: %s: data not synced yet", key)
	}
	if err != nil {
		return Object{}, err
	}
	if !fi.Mode().IsRegular() {
		return Object{}, fmt.Errorf("remote: %s: data is not a regular file", key)
	}
	src, err := os.Open(data)
	if err != nil {
		return Object{}, err
	}
	defer func() { _ = src.Close() }() // read-only
	if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
		return Object{}, err
	}
	_, _, err = writeAtomic(dstPath, func(w io.Writer) (int64, string, error) {
		n, sum, err := hashingCopy(ctx, w, src, r.Size)
		switch {
		case err != nil:
		case n != r.Size:
			err = fmt.Errorf("remote: %s: size %d, record says %d (still syncing?)", key, n, r.Size)
		case sum != r.SHA256:
			err = fmt.Errorf("remote: %s: checksum mismatch", key)
		}
		return n, sum, err
	})
	if err != nil {
		return Object{}, err
	}
	return r.Object, nil
}

// Delete implements Backend.
func (f *Folder) Delete(_ context.Context, key string) error {
	data, rec, err := f.paths(key)
	if err != nil {
		return err
	}
	if err := os.Remove(rec); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ErrNotFound
		}
		return err
	}
	if err := os.Remove(data); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// writeAtomic writes path through fill into a hidden temporary file in the
// same folder, syncs it and renames it into place. On any error (including
// one returned by fill) the temporary file is removed and path is untouched.
func writeAtomic(path string, fill func(io.Writer) (int64, string, error)) (n int64, sum string, err error) {
	var rnd [6]byte
	if _, err := rand.Read(rnd[:]); err != nil {
		return 0, "", err
	}
	tmp := filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+".partial-"+hex.EncodeToString(rnd[:]))
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return 0, "", err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, os.Remove(tmp))
		}
	}()
	n, sum, err = fill(f)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return n, sum, err
	}
	return n, sum, os.Rename(tmp, path)
}
