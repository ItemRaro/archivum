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
	for _, bad := range []string{"../x", "WTF/../../x", "/etc/passwd", "C:/x", `WTF\..\x`, "",
		"WTF/a.lua:stream", "WTF/a\x00.lua", "WTF/\nx.lua", "WTF/a\x7f"} {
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
	writeTar(t, dst, []tarEntry{{hdr: tar.Header{Name: "WTF/../../escape.txt", Mode: 0o644, Size: 1, Typeflag: tar.TypeReg}, body: "x"}})
	out := t.TempDir()
	if _, err := Extract(dst, out, func(n string) (string, bool) { return n, true }); err == nil {
		t.Fatal("traversal accepted")
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(out), "escape.txt")); err == nil {
		t.Fatal("file escaped the destination")
	}
}

type tarEntry struct {
	hdr  tar.Header
	body string
}

// writeTar builds an archive by hand, the way an attacker could.
func writeTar(t *testing.T, dst string, entries []tarEntry) {
	t.Helper()
	f, err := os.Create(dst)
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	for _, e := range entries {
		hdr := e.hdr
		if err := tw.WriteHeader(&hdr); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(e.body)); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []interface{ Close() error }{tw, gz, f} {
		if err := c.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func reg(name, body string, mode int64) tarEntry {
	return tarEntry{hdr: tar.Header{Name: name, Mode: mode, Size: int64(len(body)), Typeflag: tar.TypeReg}, body: body}
}

func all(n string) (string, bool) { return n, true }

// A bad entry anywhere in the archive must stop the restore before the
// first file is written.
func TestExtractValidatesBeforeWriting(t *testing.T) {
	dst := filepath.Join(t.TempDir(), "evil.tar.gz")
	writeTar(t, dst, []tarEntry{reg("WTF/good.lua", "ok", 0o644), reg("WTF/../bad.lua", "x", 0o644)})
	out := t.TempDir()
	if _, err := Extract(dst, out, all); err == nil {
		t.Fatal("accepted")
	}
	if _, err := os.Stat(filepath.Join(out, "WTF", "good.lua")); err == nil {
		t.Fatal("wrote files before finding the bad entry")
	}
}

func TestExtractIgnoresArchiveModesAndLinks(t *testing.T) {
	dst := filepath.Join(t.TempDir(), "x.tar.gz")
	writeTar(t, dst, []tarEntry{
		reg("WTF/run.lua", "x", 0o4777),
		{hdr: tar.Header{Name: "WTF/d/", Mode: 0o777, Typeflag: tar.TypeDir}},
		{hdr: tar.Header{Name: "WTF/link.lua", Linkname: "/etc/passwd", Typeflag: tar.TypeSymlink}},
		{hdr: tar.Header{Name: "WTF/hard.lua", Linkname: "WTF/run.lua", Typeflag: tar.TypeLink}},
	})
	out := t.TempDir()
	n, err := Extract(dst, out, all)
	if err != nil || n != 1 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	st, err := os.Stat(filepath.Join(out, "WTF", "run.lua"))
	if err != nil || st.Mode() != 0o644 {
		t.Fatalf("mode %v err %v", st.Mode(), err)
	}
	if st, err := os.Stat(filepath.Join(out, "WTF", "d")); err != nil || st.Mode().Perm() != 0o755 {
		t.Fatalf("dir mode %v err %v", st.Mode(), err)
	}
	for _, l := range []string{"link.lua", "hard.lua"} {
		if _, err := os.Lstat(filepath.Join(out, "WTF", l)); err == nil {
			t.Errorf("%s was created", l)
		}
	}
}

func setLimits(t *testing.T, file, total int64, entries int) {
	t.Helper()
	of, ot, oe := maxFileSize, maxTotalSize, maxEntries
	maxFileSize, maxTotalSize, maxEntries = file, total, entries
	t.Cleanup(func() { maxFileSize, maxTotalSize, maxEntries = of, ot, oe })
}

func TestLimits(t *testing.T) {
	cases := map[string]struct {
		file, total int64
		entries     int
	}{
		"file too big":     {file: 4, total: 100, entries: 100},
		"total too big":    {file: 100, total: 9, entries: 100},
		"too many entries": {file: 100, total: 100, entries: 1},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			setLimits(t, c.file, c.total, c.entries)
			dst := filepath.Join(t.TempDir(), "bomb.tar.gz")
			writeTar(t, dst, []tarEntry{reg("WTF/a.lua", "12345", 0o644), reg("WTF/b.lua", "12345", 0o644)})
			out := t.TempDir()
			if _, err := Extract(dst, out, all); err == nil {
				t.Fatal("Extract accepted")
			}
			if _, err := List(dst); err == nil {
				t.Fatal("List accepted")
			}
			if ents, _ := os.ReadDir(out); len(ents) != 0 {
				t.Fatalf("wrote %d entries", len(ents))
			}
		})
	}
}

// A symlinked source folder is walked through, not stored as a link.
func TestCreateFollowsSymlinkedRoot(t *testing.T) {
	real := t.TempDir()
	testutil.Write(t, real, map[string]string{"a.lua": "A"})
	link := filepath.Join(t.TempDir(), "WTF")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(t.TempDir(), "x.tar.gz")
	if err := Create(dst, []byte(`{}`), link, "WTF", nil); err != nil {
		t.Fatal(err)
	}
	files, err := List(dst)
	if err != nil || len(files) != 1 || files[0].Name != "WTF/a.lua" {
		t.Fatalf("%+v %v", files, err)
	}
}
