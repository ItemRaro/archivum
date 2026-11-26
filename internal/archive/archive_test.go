package archive

import (
	"archive/tar"
	"compress/gzip"
	"os"
	"path/filepath"
	"testing"

	"shiva.ddns.net/aerona-bot/archivum/internal/testutil"
)

func TestRoundTrip(t *testing.T) {
	src := t.TempDir()
	testutil.Write(t, src, map[string]string{"a.txt": "A", "sub/b.lua": "B", "skip/c": "C"})
	dst := filepath.Join(t.TempDir(), "x.tar.gz")
	err := Create(dst, []byte(`{"k":1}`), src, "WTF", func(rel string, isDir bool) bool { return rel == "skip" })
	if err != nil {
		t.Fatal(err)
	}
	m, err := ReadManifest(dst)
	if err != nil || string(m) != `{"k":1}` {
		t.Fatalf("manifest %q %v", m, err)
	}
	files, err := List(dst)
	if err != nil || len(files) != 2 {
		t.Fatalf("files %+v %v", files, err)
	}
	out := t.TempDir()
	n, err := Extract(dst, out, func(name string) (string, bool) { return name, true })
	if err != nil || n != 2 {
		t.Fatalf("extract n=%d err=%v", n, err)
	}
	b, _ := os.ReadFile(filepath.Join(out, "WTF", "sub", "b.lua"))
	if string(b) != "B" {
		t.Fatalf("content %q", b)
	}
}

func TestSafeRel(t *testing.T) {
	for _, bad := range []string{"../x", "WTF/../../x", "/etc/passwd", "C:/x", `WTF\..\x`, ""} {
		if _, err := SafeRel(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if r, err := SafeRel("WTF/./a/b"); err != nil || r != "WTF/a/b" {
		t.Errorf("got %q %v", r, err)
	}
}

func TestExtractRejectsTraversal(t *testing.T) {
	dst := filepath.Join(t.TempDir(), "evil.tar.gz")
	f, err := os.Create(dst)
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: "WTF/../../escape.txt", Mode: 0o644, Size: 1, Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte("x")); err != nil {
		t.Fatal(err)
	}
	for _, c := range []interface{ Close() error }{tw, gz, f} {
		if err := c.Close(); err != nil {
			t.Fatal(err)
		}
	}
	out := t.TempDir()
	if _, err := Extract(dst, out, func(n string) (string, bool) { return n, true }); err == nil {
		t.Fatal("traversal accepted")
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(out), "escape.txt")); err == nil {
		t.Fatal("file escaped the destination")
	}
}
