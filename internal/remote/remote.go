// Package remote defines the storage backends archivum syncs backups with,
// and the checksum records that keep a half-synced backup from ever being
// offered. See docs/sync.md.
//
// Everything that comes back from a backend is untrusted: keys are checked
// against the backup name format, sizes and SHA-256 checksums are checked
// before a downloaded file is moved into place, and the archive itself is
// still validated by the archive package before anything is extracted.
package remote

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"shiva.ddns.net/aerona-bot/archivum/internal/backup"
)

// MaxObjectSize bounds a single backup on any backend. A real WTF folder is
// a few MB compressed; this leaves plenty of room and stops a hostile or
// broken remote from filling the disk.
const MaxObjectSize = 512 << 20

// RecordFormat is the version of the per-backup checksum record.
const RecordFormat = 1

// Object is one backup on a backend, as described by its checksum record.
type Object struct {
	Key     string `json:"key"`     // "<flavor>/<backup file name>"
	Size    int64  `json:"size"`    // bytes of the .tar.gz
	SHA256  string `json:"sha256"`  // hex, lower case
	Machine string `json:"machine"` // who uploaded it (informational)
	// Device is the uploading install's archivum device ID (config
	// Device.ID); empty for backups uploaded before 0.6.
	Device   string    `json:"device,omitempty"`
	Uploaded time.Time `json:"uploaded"`
}

// Origin says which install uploads a backup: its device ID, its name
// (shown as "from") and the user's comment about it. Name and Comment are
// informational; ID groups backups by PC across re-logins.
type Origin struct {
	Device  string
	Machine string
	Comment string
}

var reDevice = regexp.MustCompile(`^[0-9a-f]{32}$`)

// ValidDevice reports whether s is a device ID as made by config.
func ValidDevice(s string) bool { return reDevice.MatchString(s) }

// Record is the JSON checksum record stored next to every backup.
type Record struct {
	Format int `json:"format"`
	Object
}

// Backend is a place backups are synced to. Implementations must make a
// backup visible to List only once it is complete (data first, record last)
// and must never return a key that fails ValidKey.
type Backend interface {
	// List returns the complete backups of one flavor, oldest first.
	List(ctx context.Context, flavor string) ([]Object, error)
	// Put uploads the file at srcPath under key, stamped with from.
	Put(ctx context.Context, key, srcPath string, from Origin) (Object, error)
	// Get downloads key to dstPath. dstPath only appears once the size and
	// checksum match the record; on any error nothing is left behind.
	Get(ctx context.Context, key, dstPath string) (Object, error)
	// Delete removes the record first (so the backup stops being offered),
	// then the data.
	Delete(ctx context.Context, key string) error
}

// ErrNotFound is returned by Get and Delete for an unknown key.
var ErrNotFound = errors.New("remote: backup not found")

var reFlavor = regexp.MustCompile(`^[a-z0-9_]{1,32}$`)

// ValidFlavor reports whether s is safe to use as a flavor folder name.
func ValidFlavor(s string) bool { return reFlavor.MatchString(s) }

// Key builds the key of a backup file name of a flavor.
func Key(flavor, fileName string) string { return flavor + "/" + fileName }

// SplitKey checks a key and returns its flavor and file name. A key is
// valid only if the file name is a backup name (current or 0.1.x format)
// of the same flavor, so no key can contain path separators, "..", or
// anything else that could escape the backend's folder.
func SplitKey(key string) (flavor, fileName string, err error) {
	flavor, fileName, ok := strings.Cut(key, "/")
	if !ok || !ValidFlavor(flavor) {
		return "", "", fmt.Errorf("remote: invalid key %q", key)
	}
	n, ok := backup.ParseName(fileName)
	if !ok || n.Flavor != flavor {
		return "", "", fmt.Errorf("remote: invalid key %q", key)
	}
	return flavor, fileName, nil
}

// ValidKey reports whether SplitKey accepts key.
func ValidKey(key string) bool {
	_, _, err := SplitKey(key)
	return err == nil
}

var reHex = regexp.MustCompile(`^[0-9a-f]{64}$`)

// Check validates a record read from a backend for the given key.
func (r Record) Check(key string) error {
	switch {
	case r.Format != RecordFormat:
		return fmt.Errorf("remote: %s: unsupported record format %d", key, r.Format)
	case r.Key != key:
		return fmt.Errorf("remote: %s: record is for %q", key, r.Key)
	case r.Size <= 0 || r.Size > MaxObjectSize:
		return fmt.Errorf("remote: %s: bad size %d", key, r.Size)
	case !reHex.MatchString(r.SHA256):
		return fmt.Errorf("remote: %s: bad checksum", key)
	case r.Device != "" && !ValidDevice(r.Device):
		return fmt.Errorf("remote: %s: bad device id", key)
	case len(r.Machine) > 256:
		return fmt.Errorf("remote: %s: machine name too long", key)
	}
	return nil
}

// hashingCopy copies at most limit+1 bytes from src to dst and returns the
// byte count and the hex SHA-256 of what was copied.
func hashingCopy(ctx context.Context, dst io.Writer, src io.Reader, limit int64) (int64, string, error) {
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(dst, h), &ctxReader{ctx: ctx, r: io.LimitReader(src, limit+1)})
	if err != nil {
		return n, "", err
	}
	return n, hex.EncodeToString(h.Sum(nil)), nil
}

type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c *ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}
