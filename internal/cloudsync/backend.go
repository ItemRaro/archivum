package cloudsync

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"shiva.ddns.net/aerona-bot/archivum/internal/backup"
	"shiva.ddns.net/aerona-bot/archivum/internal/remote"
)

// Backend is a remote.Backend on an archivum-cloudsync account.
//
// The server only holds ciphertext: every backup is sealed with the data
// key (Seal), and the list of backups lives in an encrypted manifest
// (docs/protocol.md "Sync manifest") that maps backup names to server ids
// with the plaintext size and SHA-256. Upload metadata headers are never
// trusted; the manifest is, because it authenticates with the data key and
// its counter only goes up (an older manifest is refused).
type Backend struct {
	C *Client
	S *Session
	// SessionPath is where S is saved when the manifest counter grows.
	SessionPath string
	// Now is for tests.
	Now func() time.Time
}

// ManifestFormat is the version of the manifest plaintext.
const ManifestFormat = 1

// maxManifest mirrors the server's 1 MB limit.
const maxManifest = 1 << 20

type manifest struct {
	Format  int     `json:"format"`
	Counter uint64  `json:"counter"`
	Backups []entry `json:"backups"`
	// Devices is the account's device registry (archivum installs that
	// uploaded or registered), inside the encryption like everything else.
	Devices []DeviceInfo `json:"devices,omitempty"`
	// Shared is the account-wide settings (settings.go); nil = never saved.
	Shared *SharedSettings `json:"settings,omitempty"`
}

// DeviceInfo is one entry of the encrypted device registry.
type DeviceInfo struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Comment string    `json:"comment,omitempty"`
	Seen    time.Time `json:"seen"` // last upload or registration
	// Settings is that PC's own section (game paths, backup folder).
	Settings *DeviceSettings `json:"settings,omitempty"`
}

// maxDevices bounds the registry.
const maxDevices = 100

func validDeviceInfo(d DeviceInfo) bool {
	return remote.ValidDevice(d.ID) && d.Name != "" && len(d.Name) <= 256 && len(d.Comment) <= 1024
}

// touch upserts the device of from (no-op without an ID).
func (m *manifest) touch(from remote.Origin, at time.Time) error {
	if from.Device == "" {
		return nil
	}
	d := DeviceInfo{ID: from.Device, Name: from.Machine, Comment: from.Comment, Seen: at}
	if !validDeviceInfo(d) {
		return errors.New("cloudsync: invalid device id/name/comment")
	}
	for i := range m.Devices {
		if m.Devices[i].ID == d.ID {
			d.Settings = m.Devices[i].Settings // kept: only PutSettings changes it
			m.Devices[i] = d
			return nil
		}
	}
	if len(m.Devices) >= maxDevices {
		return fmt.Errorf("cloudsync: more than %d devices in the account; forget old ones first", maxDevices)
	}
	m.Devices = append(m.Devices, d)
	return nil
}

// Devices returns the account's device registry, most recently seen first.
func (b *Backend) Devices(ctx context.Context) ([]DeviceInfo, error) {
	m, _, err := b.load(ctx)
	if err != nil {
		return nil, err
	}
	out := append([]DeviceInfo(nil), m.Devices...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Seen.After(out[j].Seen) })
	return out, nil
}

// RegisterDevice adds or updates this install in the registry (name,
// comment), without uploading anything.
func (b *Backend) RegisterDevice(ctx context.Context, from remote.Origin) error {
	if from.Device == "" {
		return errors.New("cloudsync: no device id")
	}
	return b.update(ctx, func(m *manifest) error { return m.touch(from, b.now()) })
}

// ForgetDevice removes a device from the registry. Its backups stay.
func (b *Backend) ForgetDevice(ctx context.Context, id string) error {
	return b.update(ctx, func(m *manifest) error {
		for i := range m.Devices {
			if m.Devices[i].ID == id {
				m.Devices = append(m.Devices[:i], m.Devices[i+1:]...)
				return nil
			}
		}
		return fmt.Errorf("cloudsync: no device %q in the account", id)
	})
}

type entry struct {
	ID string `json:"id"` // server backup id
	remote.Object
}

var reID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// ErrRollback means the server sent an older manifest than this PC has seen.
var ErrRollback = errors.New("cloudsync: the server sent an older backup list than this PC has already seen; refusing it (server rolled back or tampered)")

func (b *Backend) now() time.Time {
	if b.Now != nil {
		return b.Now()
	}
	return time.Now().UTC()
}

// load fetches and opens the manifest. version 0 = none yet.
func (b *Backend) load(ctx context.Context) (manifest, int64, error) {
	m := manifest{Format: ManifestFormat}
	resp, err := b.C.raw(ctx, http.MethodGet, "/manifest", nil, 0, nil)
	if err != nil {
		return m, 0, err
	}
	defer func() { _ = resp.Body.Close() }() // read-only
	var ver int64
	if _, err := fmt.Sscanf(resp.Header.Get("ETag"), `"v%d"`, &ver); err != nil || ver < 0 {
		return m, 0, errors.New("cloudsync: server sent no manifest version")
	}
	if ver == 0 || resp.StatusCode == http.StatusNoContent {
		if b.S.Manifest > 0 {
			return m, 0, ErrRollback
		}
		return m, 0, nil
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxManifest+1))
	if err != nil {
		return m, 0, err
	}
	if len(raw) > maxManifest {
		return m, 0, errors.New("cloudsync: manifest too large")
	}
	var plain bytes.Buffer
	if err := Open(&plain, bytes.NewReader(raw), b.S.DataKey); err != nil {
		return m, 0, fmt.Errorf("cloudsync: backup list: %w", err)
	}
	if err := json.Unmarshal(plain.Bytes(), &m); err != nil || m.Format != ManifestFormat {
		return m, 0, errors.New("cloudsync: backup list has an unknown format")
	}
	if m.Counter < b.S.Manifest {
		return m, 0, ErrRollback
	}
	ids := map[string]bool{}
	keys := map[string]bool{}
	for _, e := range m.Backups {
		if !reID.MatchString(e.ID) || ids[e.ID] || keys[e.Key] {
			return m, 0, errors.New("cloudsync: backup list is damaged (bad or duplicate entry)")
		}
		if err := (remote.Record{Format: remote.RecordFormat, Object: e.Object}).Check(e.Key); err != nil || !remote.ValidKey(e.Key) {
			return m, 0, fmt.Errorf("cloudsync: backup list is damaged: %v", err)
		}
		ids[e.ID], keys[e.Key] = true, true
	}
	devs := map[string]bool{}
	if len(m.Devices) > maxDevices {
		return m, 0, errors.New("cloudsync: device list is damaged (too many)")
	}
	for _, d := range m.Devices {
		if !validDeviceInfo(d) || devs[d.ID] {
			return m, 0, errors.New("cloudsync: device list is damaged (bad or duplicate entry)")
		}
		devs[d.ID] = true
	}
	if err := m.checkSettings(); err != nil {
		return m, 0, err
	}
	return m, ver, b.seen(m.Counter)
}

// seen remembers the highest counter (saved with the session).
func (b *Backend) seen(counter uint64) error {
	if counter <= b.S.Manifest {
		return nil
	}
	b.S.Manifest = counter
	if b.SessionPath == "" {
		return nil
	}
	return SaveSession(b.SessionPath, b.S)
}

// update applies change to the newest manifest and writes it back,
// retrying when another PC wrote in between.
func (b *Backend) update(ctx context.Context, change func(*manifest) error) error {
	for try := 0; try < 5; try++ {
		m, ver, err := b.load(ctx)
		if err != nil {
			return err
		}
		if err := change(&m); err != nil {
			return err
		}
		m.Counter++
		plain, err := json.Marshal(m)
		if err != nil {
			return err
		}
		var sealed bytes.Buffer
		if err := Seal(&sealed, bytes.NewReader(plain), b.S.DataKey); err != nil {
			return err
		}
		if sealed.Len() > maxManifest {
			return errors.New("cloudsync: too many backups for one account list; delete old ones")
		}
		resp, err := b.C.raw(ctx, http.MethodPut, "/manifest", bytes.NewReader(sealed.Bytes()), int64(sealed.Len()),
			map[string]string{"If-Match": fmt.Sprintf(`"v%d"`, ver)})
		if IsCode(err, "conflict") {
			continue
		}
		if err != nil {
			return err
		}
		if err := resp.Body.Close(); err != nil {
			return err
		}
		return b.seen(m.Counter)
	}
	return errors.New("cloudsync: the backup list kept changing on the server; try again")
}

func byTime(objs []remote.Object) {
	at := func(o remote.Object) time.Time {
		_, name, _ := remote.SplitKey(o.Key)
		n, _ := backup.ParseName(name)
		return n.Time
	}
	sort.Slice(objs, func(i, j int) bool {
		ti, tj := at(objs[i]), at(objs[j])
		if !ti.Equal(tj) {
			return ti.Before(tj)
		}
		return objs[i].Key < objs[j].Key
	})
}

// List implements remote.Backend.
func (b *Backend) List(ctx context.Context, flavor string) ([]remote.Object, error) {
	if !remote.ValidFlavor(flavor) {
		return nil, fmt.Errorf("remote: invalid flavor %q", flavor)
	}
	m, _, err := b.load(ctx)
	if err != nil {
		return nil, err
	}
	var out []remote.Object
	for _, e := range m.Backups {
		if strings.HasPrefix(e.Key, flavor+"/") {
			out = append(out, e.Object)
		}
	}
	byTime(out)
	return out, nil
}

// Put implements remote.Backend: seal to a temp file, upload, then add
// the entry to the manifest. If the manifest can't be written the upload
// is deleted again.
func (b *Backend) Put(ctx context.Context, key, srcPath string, from remote.Origin) (o remote.Object, err error) {
	flavor, name, err := remote.SplitKey(key)
	if err != nil {
		return o, err
	}
	n, _ := backup.ParseName(name)
	m, _, err := b.load(ctx)
	if err != nil {
		return o, err
	}
	for _, e := range m.Backups {
		if e.Key == key {
			return o, fmt.Errorf("remote: %s already exists", key)
		}
	}
	src, err := os.Open(srcPath)
	if err != nil {
		return o, err
	}
	defer func() { _ = src.Close() }() // read-only
	tmp, err := os.CreateTemp("", "archivum-upload-*")
	if err != nil {
		return o, err
	}
	defer func() { err = errors.Join(err, tmp.Close(), os.Remove(tmp.Name())) }()
	ph, eh := sha256.New(), sha256.New()
	cnt := &counter{r: io.LimitReader(src, remote.MaxObjectSize+1)}
	if err := Seal(io.MultiWriter(tmp, eh), io.TeeReader(cnt, ph), b.S.DataKey); err != nil {
		return o, err
	}
	switch {
	case cnt.n > remote.MaxObjectSize:
		return o, fmt.Errorf("remote: %s is larger than %d bytes", srcPath, remote.MaxObjectSize)
	case cnt.n == 0:
		return o, fmt.Errorf("remote: %s is empty", srcPath)
	}
	size, err := tmp.Seek(0, io.SeekCurrent)
	if err != nil {
		return o, err
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		return o, err
	}
	kind := n.Kind
	if kind == "" {
		kind = backup.KindManual
	}
	// NopCloser: the HTTP client would close tmp itself; the defer does.
	resp, err := b.C.raw(ctx, http.MethodPost, "/backups", io.NopCloser(tmp), size, map[string]string{
		"X-Archivum-Flavor":  flavor,
		"X-Archivum-Kind":    kind,
		"X-Archivum-Created": n.Time.UTC().Format(time.RFC3339),
		"X-Archivum-SHA256":  hex.EncodeToString(eh.Sum(nil)),
	})
	if err != nil {
		return o, err
	}
	var up struct {
		ID string `json:"id"`
	}
	derr := json.NewDecoder(io.LimitReader(resp.Body, maxJSON)).Decode(&up)
	if err := errors.Join(derr, resp.Body.Close()); err != nil || !reID.MatchString(up.ID) {
		return o, fmt.Errorf("cloudsync: bad upload answer: %v", err)
	}
	o = remote.Object{Key: key, Size: cnt.n, SHA256: hex.EncodeToString(ph.Sum(nil)), Machine: from.Machine, Device: from.Device, Uploaded: b.now()}
	err = b.update(ctx, func(m *manifest) error {
		for _, e := range m.Backups {
			if e.Key == key {
				return fmt.Errorf("remote: %s already exists", key)
			}
		}
		m.Backups = append(m.Backups, entry{ID: up.ID, Object: o})
		return m.touch(from, o.Uploaded)
	})
	if err != nil {
		return remote.Object{}, errors.Join(err, b.deleteBlob(ctx, up.ID))
	}
	return o, nil
}

type counter struct {
	r io.Reader
	n int64
}

func (c *counter) Read(p []byte) (int, error) {
	k, err := c.r.Read(p)
	c.n += int64(k)
	return k, err
}

func (b *Backend) deleteBlob(ctx context.Context, id string) error {
	resp, err := b.C.raw(ctx, http.MethodDelete, "/backups/"+url.PathEscape(id), nil, 0, nil)
	if IsCode(err, "not_found") {
		return nil
	}
	if err != nil {
		return err
	}
	return resp.Body.Close()
}

func (b *Backend) find(ctx context.Context, key string) (entry, error) {
	if !remote.ValidKey(key) {
		return entry{}, fmt.Errorf("remote: invalid key %q", key)
	}
	m, _, err := b.load(ctx)
	if err != nil {
		return entry{}, err
	}
	for _, e := range m.Backups {
		if e.Key == key {
			return e, nil
		}
	}
	return entry{}, remote.ErrNotFound
}

// Get implements remote.Backend: download, decrypt (every chunk
// authenticates) into a temp file next to dstPath, check the plaintext
// size and SHA-256 against the manifest, then rename.
func (b *Backend) Get(ctx context.Context, key, dstPath string) (o remote.Object, err error) {
	e, err := b.find(ctx, key)
	if err != nil {
		return o, err
	}
	resp, err := b.C.raw(ctx, http.MethodGet, "/backups/"+url.PathEscape(e.ID), nil, 0, nil)
	if IsCode(err, "not_found") {
		return o, fmt.Errorf("%w (listed, but gone from the server)", remote.ErrNotFound)
	}
	if err != nil {
		return o, err
	}
	defer func() { _ = resp.Body.Close() }() // read-only
	if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
		return o, err
	}
	tmp, err := os.CreateTemp(filepath.Dir(dstPath), ".archivum-download-*")
	if err != nil {
		return o, err
	}
	keep := false
	defer func() {
		if !keep {
			err = errors.Join(err, tmp.Close(), os.Remove(tmp.Name()))
		}
	}()
	// Envelope overhead: header + 16 bytes per 64 KiB chunk.
	limit := int64(headerLen) + e.Size + (e.Size/chunkSize+1)*16
	ph := sha256.New()
	cnt := &counter{r: io.LimitReader(resp.Body, limit+1)}
	if err := Open(io.MultiWriter(tmp, ph), cnt, b.S.DataKey); err != nil {
		return o, fmt.Errorf("cloudsync: %s: %w", key, err)
	}
	if cnt.n > limit {
		return o, fmt.Errorf("cloudsync: %s: download larger than expected", key)
	}
	st, err := tmp.Stat()
	if err != nil {
		return o, err
	}
	if st.Size() != e.Size || hex.EncodeToString(ph.Sum(nil)) != e.SHA256 {
		return o, fmt.Errorf("cloudsync: %s: size or checksum differs from the backup list", key)
	}
	if err := tmp.Sync(); err != nil {
		return o, err
	}
	if err := tmp.Close(); err != nil {
		keep = true // closed (or failed to) once; just remove it
		return o, errors.Join(err, os.Remove(tmp.Name()))
	}
	if err := os.Rename(tmp.Name(), dstPath); err != nil {
		keep = true
		return o, errors.Join(err, os.Remove(tmp.Name()))
	}
	keep = true
	return e.Object, nil
}

// Delete implements remote.Backend: the entry leaves the manifest first,
// then the server copy is deleted.
func (b *Backend) Delete(ctx context.Context, key string) error {
	var id string
	err := b.update(ctx, func(m *manifest) error {
		for i, e := range m.Backups {
			if e.Key == key {
				id = e.ID
				m.Backups = append(m.Backups[:i], m.Backups[i+1:]...)
				return nil
			}
		}
		return remote.ErrNotFound
	})
	if err != nil {
		return err
	}
	return b.deleteBlob(ctx, id)
}

// Describe is a one-line description for `remote show`.
func (b *Backend) Describe() string {
	return b.S.Username + " @ " + b.S.Server + " (end-to-end encrypted, list v" + strconv.FormatUint(b.S.Manifest, 10) + ")"
}
