package remote

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const testKey = "forever/forever_2026-11-29_051200Z.tar.gz"

func newFolder(t *testing.T) (*Folder, string) {
	t.Helper()
	root := t.TempDir()
	return &Folder{Root: root, Now: func() time.Time { return time.Date(2026, 11, 29, 5, 12, 0, 0, time.UTC) }}, root
}

func writeSrc(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "src.tar.gz")
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestSplitKey(t *testing.T) {
	good := []string{
		testKey,
		"forever/forever_2026-11-29_051200Z_auto-prerestore.tar.gz",
		"retail/retail_wtf_2026-11-20_101010Z_ACCOUNT1.tar.gz", // 0.1.x name
	}
	for _, k := range good {
		if !ValidKey(k) {
			t.Errorf("ValidKey(%q) = false", k)
		}
	}
	bad := []string{
		"", "forever", "forever/", "/forever_2026-11-29_051200Z.tar.gz",
		"retail/forever_2026-11-29_051200Z.tar.gz", // flavor mismatch
		"forever/../forever_2026-11-29_051200Z.tar.gz",
		"forever/x/forever_2026-11-29_051200Z.tar.gz",
		"../forever/forever_2026-11-29_051200Z.tar.gz",
		"Forever/forever_2026-11-29_051200Z.tar.gz",
		"forever/forever_2026-11-29_051200Z.tar.gz.json",
		"forever/forever_2026-11-29_051200Z.tar.gz/../../etc",
	}
	for _, k := range bad {
		if ValidKey(k) {
			t.Errorf("ValidKey(%q) = true", k)
		}
	}
}

func TestFolderRoundTrip(t *testing.T) {
	ctx := context.Background()
	f, root := newFolder(t)
	src := writeSrc(t, "archive bytes")

	obj, err := f.Put(ctx, testKey, src, Origin{Machine: "desktop"})
	if err != nil {
		t.Fatal(err)
	}
	if obj.Size != 13 || len(obj.SHA256) != 64 || obj.Machine != "desktop" {
		t.Fatalf("Put = %+v", obj)
	}
	if _, err := f.Put(ctx, testKey, src, Origin{Machine: "desktop"}); err == nil {
		t.Fatal("second Put of the same key succeeded")
	}
	list, err := f.List(ctx, "forever")
	if err != nil || len(list) != 1 || list[0] != obj {
		t.Fatalf("List = %+v, %v", list, err)
	}
	// No temporary files left behind.
	ents, _ := os.ReadDir(filepath.Join(root, "forever"))
	if len(ents) != 2 {
		t.Fatalf("folder has %d entries, want 2", len(ents))
	}

	dst := filepath.Join(t.TempDir(), "sub", "got.tar.gz")
	got, err := f.Get(ctx, testKey, dst)
	if err != nil || got != obj {
		t.Fatalf("Get = %+v, %v", got, err)
	}
	if b, _ := os.ReadFile(dst); string(b) != "archive bytes" {
		t.Fatalf("downloaded %q", b)
	}

	if err := f.Delete(ctx, testKey); err != nil {
		t.Fatal(err)
	}
	if err := f.Delete(ctx, testKey); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second Delete = %v", err)
	}
	if _, err := f.Get(ctx, testKey, dst+"2"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get after Delete = %v", err)
	}
	if list, _ := f.List(ctx, "forever"); len(list) != 0 {
		t.Fatalf("List after Delete = %+v", list)
	}
}

func TestFolderListMissingFlavor(t *testing.T) {
	f, _ := newFolder(t)
	list, err := f.List(context.Background(), "classic")
	if err != nil || list != nil {
		t.Fatalf("List = %v, %v", list, err)
	}
	if _, err := f.List(context.Background(), "../x"); err == nil {
		t.Fatal("List accepted a bad flavor")
	}
}

// A sync tool may deliver the record before the data, or the data only in
// part: such backups are not listed and Get refuses them without leaving a
// file behind.
func TestFolderHalfSynced(t *testing.T) {
	ctx := context.Background()
	f, root := newFolder(t)
	if _, err := f.Put(ctx, testKey, writeSrc(t, "complete archive"), Origin{Machine: "desktop"}); err != nil {
		t.Fatal(err)
	}
	data := filepath.Join(root, filepath.FromSlash(testKey))
	dst := filepath.Join(t.TempDir(), "got.tar.gz")

	// Truncated data.
	if err := os.WriteFile(data, []byte("complete"), 0o644); err != nil {
		t.Fatal(err)
	}
	if list, _ := f.List(ctx, "forever"); len(list) != 0 {
		t.Fatalf("truncated backup listed: %+v", list)
	}
	if _, err := f.Get(ctx, testKey, dst); err == nil {
		t.Fatal("Get of truncated data succeeded")
	}
	// Same size, different bytes.
	if err := os.WriteFile(data, []byte("complete ARCHIVE"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Get(ctx, testKey, dst); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("Get of corrupted data = %v", err)
	}
	// Longer than recorded.
	if err := os.WriteFile(data, []byte("complete archive and more"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Get(ctx, testKey, dst); err == nil {
		t.Fatal("Get of longer data succeeded")
	}
	// Data missing.
	if err := os.Remove(data); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Get(ctx, testKey, dst); err == nil {
		t.Fatal("Get without data succeeded")
	}
	if _, err := os.Lstat(dst); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("failed Get left %s behind", dst)
	}
	ents, _ := os.ReadDir(filepath.Dir(dst))
	if len(ents) != 0 {
		t.Fatalf("failed Get left %d temporary files", len(ents))
	}
}

// Hostile or broken records are skipped by List and refused by Get.
func TestFolderBadRecords(t *testing.T) {
	ctx := context.Background()
	f, root := newFolder(t)
	dir := filepath.Join(root, "forever")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	name := "forever_2026-11-29_051200Z.tar.gz"
	if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	sum := strings.Repeat("a", 64)
	cases := map[string]Record{
		"format":    {Format: 99, Object: Object{Key: testKey, Size: 1, SHA256: sum}},
		"other key": {Format: 1, Object: Object{Key: "forever/forever_2026-11-29_051201Z.tar.gz", Size: 1, SHA256: sum}},
		"size":      {Format: 1, Object: Object{Key: testKey, Size: MaxObjectSize + 1, SHA256: sum}},
		"zero":      {Format: 1, Object: Object{Key: testKey, Size: 0, SHA256: sum}},
		"sum":       {Format: 1, Object: Object{Key: testKey, Size: 1, SHA256: "../../etc"}},
	}
	for what, rec := range cases {
		b, _ := json.Marshal(rec)
		if err := os.WriteFile(filepath.Join(dir, name+RecordSuffix), b, 0o644); err != nil {
			t.Fatal(err)
		}
		if list, _ := f.List(ctx, "forever"); len(list) != 0 {
			t.Errorf("%s: listed %+v", what, list)
		}
		if _, err := f.Get(ctx, testKey, filepath.Join(t.TempDir(), "g")); err == nil {
			t.Errorf("%s: Get succeeded", what)
		}
	}
	// Not JSON, and a record that is a symlink.
	if err := os.WriteFile(filepath.Join(dir, name+RecordSuffix), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if list, _ := f.List(ctx, "forever"); len(list) != 0 {
		t.Errorf("bad JSON: listed %+v", list)
	}
	good, _ := json.Marshal(Record{Format: 1, Object: Object{Key: testKey, Size: 1, SHA256: sum}})
	target := filepath.Join(t.TempDir(), "rec.json")
	if err := os.WriteFile(target, good, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, name+RecordSuffix)); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(dir, name+RecordSuffix)); err != nil {
		t.Fatal(err)
	}
	if list, _ := f.List(ctx, "forever"); len(list) != 0 {
		t.Errorf("symlinked record: listed %+v", list)
	}
	// Junk names in the folder are ignored.
	for _, junk := range []string{"notes.txt.json", ".forever_x.partial-1", "../evil.json"} {
		_ = os.WriteFile(filepath.Join(dir, filepath.Base(junk)), []byte("{}"), 0o644)
	}
	if list, err := f.List(ctx, "forever"); err != nil || len(list) != 0 {
		t.Errorf("junk: %+v, %v", list, err)
	}
}

func TestFolderPutRefusesBadInput(t *testing.T) {
	ctx := context.Background()
	f, root := newFolder(t)
	if _, err := f.Put(ctx, "forever/../../x.tar.gz", writeSrc(t, "x"), Origin{Machine: "m"}); err == nil {
		t.Fatal("Put accepted a traversal key")
	}
	if _, err := f.Put(ctx, testKey, writeSrc(t, ""), Origin{Machine: "m"}); err == nil {
		t.Fatal("Put accepted an empty file")
	}
	ents, _ := os.ReadDir(filepath.Join(root, "forever"))
	if len(ents) != 0 {
		t.Fatalf("failed Put left %d files", len(ents))
	}
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := f.Put(cctx, testKey, writeSrc(t, "x"), Origin{Machine: "m"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("Put with canceled context = %v", err)
	}
}
