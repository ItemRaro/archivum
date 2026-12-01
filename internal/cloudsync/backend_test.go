package cloudsync

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"shiva.ddns.net/aerona-bot/archivum/internal/cloudsynctest"
	"shiva.ddns.net/aerona-bot/archivum/internal/remote"
)

func newBackend(t *testing.T, f *cloudsynctest.Server, signup bool) *Backend {
	t.Helper()
	c, err := NewClient(f.URL)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	var s *Session
	if signup {
		s, _, err = c.SignUp(ctx, "alice", "correct horse", "", "good-invite", "pc-a")
	} else {
		s, err = c.SignIn(ctx, "alice", "correct horse", "pc-b")
	}
	if err != nil {
		t.Fatal(err)
	}
	c.Token = s.Token
	return &Backend{C: c, S: s, SessionPath: filepath.Join(t.TempDir(), "cloudsync.json")}
}

func TestBackendRoundTrip(t *testing.T) {
	f := cloudsynctest.New()
	defer f.Close()
	a := newBackend(t, f, true)
	ctx := context.Background()
	dir := t.TempDir()
	src := filepath.Join(dir, "b.tar.gz")
	plain := bytes.Repeat([]byte("SECRET-SAVEDVARIABLES "), 10000)
	if err := os.WriteFile(src, plain, 0o644); err != nil {
		t.Fatal(err)
	}
	key := "forever/forever_2026-11-29_051200Z.tar.gz"
	if objs, err := a.List(ctx, "forever"); err != nil || len(objs) != 0 {
		t.Fatalf("empty List = %v, %v", objs, err)
	}
	pcA := remote.Origin{Device: "0123456789abcdef0123456789abcdef", Machine: "pc-a", Comment: "desk"}
	if _, err := a.Put(ctx, key, src, pcA); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Put(ctx, key, src, pcA); err == nil {
		t.Fatal("second Put of the same key worked")
	}
	if len(f.Blobs) != 1 {
		t.Fatalf("server has %d blobs after a refused duplicate, want 1", len(f.Blobs))
	}
	for _, b := range f.Blobs {
		if bytes.Contains(b, []byte("SECRET-SAVEDVARIABLES")) || !bytes.HasPrefix(b, []byte("ARCVENC1")) {
			t.Fatal("server blob is not sealed")
		}
	}
	if bytes.Contains(f.Manifest, []byte("forever_2026")) {
		t.Fatal("manifest leaks backup names")
	}

	// Second PC sees it and downloads the same bytes.
	b := newBackend(t, f, false)
	objs, err := b.List(ctx, "forever")
	if err != nil || len(objs) != 1 || objs[0].Key != key || objs[0].Machine != "pc-a" || objs[0].Device != pcA.Device {
		t.Fatalf("List on B = %+v, %v", objs, err)
	}
	if bytes.Contains(f.Manifest, []byte("desk")) || bytes.Contains(f.Manifest, []byte(pcA.Device)) {
		t.Fatal("manifest leaks the device registry")
	}
	dst := filepath.Join(dir, "down", "b.tar.gz")
	if _, err := b.Get(ctx, key, dst); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(dst); !bytes.Equal(got, plain) {
		t.Fatal("downloaded bytes differ")
	}
	if b.S.Manifest != 1 {
		t.Fatalf("B saw counter %d, want 1", b.S.Manifest)
	}
	if s, err := LoadSession(b.SessionPath); err != nil || s.Manifest != 1 {
		t.Fatalf("counter not saved with the session: %+v, %v", s, err)
	}

	// Tampered blob: refused, nothing left in the folder.
	for id, blob := range f.Blobs {
		blob[len(blob)-20] ^= 1
		f.Blobs[id] = blob
	}
	dst2 := filepath.Join(dir, "down2", "b.tar.gz")
	if _, err := b.Get(ctx, key, dst2); err == nil {
		t.Fatal("tampered download accepted")
	}
	if left, _ := os.ReadDir(filepath.Dir(dst2)); len(left) != 0 {
		t.Fatalf("files left after a failed download: %v", left)
	}

	// Rollback: the server serves the empty/older manifest again.
	old, oldVer := f.Manifest, f.ManifestVer
	if err := a.Delete(ctx, key); err != nil {
		t.Fatal(err)
	}
	if len(f.Blobs) != 0 {
		t.Fatal("Delete left the blob on the server")
	}
	if _, err := a.List(ctx, "forever"); err != nil {
		t.Fatal(err)
	}
	f.Manifest, f.ManifestVer = old, oldVer
	if _, err := a.List(ctx, "forever"); !errors.Is(err, ErrRollback) {
		t.Fatalf("older manifest: err = %v, want ErrRollback", err)
	}
	f.Manifest, f.ManifestVer = nil, 0
	if _, err := a.List(ctx, "forever"); !errors.Is(err, ErrRollback) {
		t.Fatalf("manifest gone: err = %v, want ErrRollback", err)
	}
	if err := a.Delete(ctx, key); !errors.Is(err, ErrRollback) && !errors.Is(err, remote.ErrNotFound) {
		t.Fatalf("Delete after rollback = %v", err)
	}
}

func TestBackendManifestFromAnotherKey(t *testing.T) {
	f := cloudsynctest.New()
	defer f.Close()
	a := newBackend(t, f, true)
	ctx := context.Background()
	if _, err := a.List(ctx, "forever"); err != nil {
		t.Fatal(err)
	}
	// A manifest sealed with some other key must not open.
	var sealed bytes.Buffer
	if err := Seal(&sealed, bytes.NewReader([]byte(`{"format":1,"counter":9,"backups":[]}`)), bytes.Repeat([]byte{7}, 32)); err != nil {
		t.Fatal(err)
	}
	f.Manifest, f.ManifestVer = sealed.Bytes(), 3
	if _, err := a.List(ctx, "forever"); err == nil {
		t.Fatal("manifest sealed with a foreign key accepted")
	}
	if _, err := a.List(ctx, "../etc"); err == nil {
		t.Fatal("bad flavor accepted")
	}
}

func TestBackendDevices(t *testing.T) {
	f := cloudsynctest.New()
	defer f.Close()
	a := newBackend(t, f, true)
	ctx := context.Background()
	src := filepath.Join(t.TempDir(), "b.tar.gz")
	if err := os.WriteFile(src, []byte("archive"), 0o644); err != nil {
		t.Fatal(err)
	}
	idA, idB := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	if _, err := a.Put(ctx, "forever/forever_2026-11-29_051200Z.tar.gz", src, remote.Origin{Device: idA, Machine: "desk"}); err != nil {
		t.Fatal(err)
	}
	// B signs in (new server session) but keeps its own install id.
	b := newBackend(t, f, false)
	if err := b.RegisterDevice(ctx, remote.Origin{Device: idB, Machine: "laptop", Comment: "travel"}); err != nil {
		t.Fatal(err)
	}
	// A renames itself: same id, no duplicate entry.
	if err := a.RegisterDevice(ctx, remote.Origin{Device: idA, Machine: "desk-2"}); err != nil {
		t.Fatal(err)
	}
	devs, err := b.Devices(ctx)
	if err != nil || len(devs) != 2 {
		t.Fatalf("Devices = %+v, %v", devs, err)
	}
	names := map[string]string{}
	for _, d := range devs {
		names[d.ID] = d.Name + "/" + d.Comment
	}
	if names[idA] != "desk-2/" || names[idB] != "laptop/travel" {
		t.Fatalf("registry = %v", names)
	}
	if err := a.RegisterDevice(ctx, remote.Origin{Device: "../x", Machine: "x"}); err == nil {
		t.Fatal("bad device id accepted")
	}
	if err := a.ForgetDevice(ctx, idB); err != nil {
		t.Fatal(err)
	}
	if err := a.ForgetDevice(ctx, idB); err == nil {
		t.Fatal("forgetting an unknown device worked")
	}
	if devs, _ := a.Devices(ctx); len(devs) != 1 {
		t.Fatalf("after forget: %+v", devs)
	}
	// Backups stay after forgetting their device.
	if objs, err := a.List(ctx, "forever"); err != nil || len(objs) != 1 {
		t.Fatalf("List = %v, %v", objs, err)
	}

	// A damaged registry (properly sealed, e.g. by a buggy client) is refused.
	for _, bad := range []string{
		`[{"id":"` + idA + `","name":"x","seen":"2026-01-01T00:00:00Z"},{"id":"` + idA + `","name":"y","seen":"2026-01-01T00:00:00Z"}]`,
		`[{"id":"ZZ","name":"x","seen":"2026-01-01T00:00:00Z"}]`,
		`[{"id":"` + idA + `","name":"","seen":"2026-01-01T00:00:00Z"}]`,
	} {
		var sealed bytes.Buffer
		plain := `{"format":1,"counter":99,"backups":[],"devices":` + bad + `}`
		if err := Seal(&sealed, bytes.NewReader([]byte(plain)), a.S.DataKey); err != nil {
			t.Fatal(err)
		}
		f.Manifest, f.ManifestVer = sealed.Bytes(), f.ManifestVer+1
		if _, err := a.Devices(ctx); err == nil {
			t.Fatalf("damaged registry accepted: %s", bad)
		}
	}
}
