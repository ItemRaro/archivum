package addoninst

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

type entry struct {
	name string
	data string
	mode fs.FileMode // 0 = regular 0644 / dir
}

func mkzip(t *testing.T, entries ...entry) string {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		h := &zip.FileHeader{Name: e.name, Method: zip.Deflate}
		if e.mode != 0 {
			h.SetMode(e.mode)
		}
		w, err := zw.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(e.data)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "addon.zip")
	if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func game(t *testing.T) (addonsDir string) {
	t.Helper()
	d := filepath.Join(t.TempDir(), "_forever_", "Interface", "AddOns")
	if err := os.MkdirAll(filepath.Join(d, "Details"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d, "Details", "Details.toc"), []byte("## Title: Details\n## Version: 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return d
}

func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestInstallAndReplace(t *testing.T) {
	dir := game(t)
	z := mkzip(t,
		entry{name: "Details/", mode: fs.ModeDir | 0o755},
		entry{name: "Details/Details.toc", data: "\ufeff## Title: |cffffaa00Details!|r\r\n## Version: 2\r\n## X-Curse-Project-ID: 61284\r\n"},
		entry{name: "Details/core/a.lua", data: "A=2"},
		entry{name: "Details_Streamer/Details_Streamer_Mainline.toc", data: "## Title: Streamer\n"},
		entry{name: "__MACOSX/Details/._a.lua", data: "junk"},
	)
	p, err := Inspect(z, dir, DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(p.Folders, []string{"Details", "Details_Streamer"}) || !reflect.DeepEqual(p.Replace, []string{"Details"}) ||
		p.Files != 3 || p.Addons[0].Title != "Details!" || p.Addons[0].CurseID != 61284 {
		t.Fatalf("plan %+v", p)
	}
	if _, _, err := Install(z, dir, false, DefaultLimits); !errors.Is(err, ErrExists) {
		t.Fatalf("replace without permission: %v", err)
	}
	if read(t, filepath.Join(dir, "Details", "Details.toc")) != "## Title: Details\n## Version: 1\n" {
		t.Fatal("refused install changed files")
	}
	_, res, err := Install(z, dir, true, DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	if read(t, filepath.Join(dir, "Details", "core", "a.lua")) != "A=2" {
		t.Fatal("new files missing")
	}
	if !reflect.DeepEqual(res.Moved, []string{"Details"}) || filepath.Dir(res.Trash) != filepath.Join(filepath.Dir(dir), TrashName) {
		t.Fatalf("res %+v", res)
	}
	if !strings.Contains(read(t, filepath.Join(res.Trash, "Details", "Details.toc")), "Version: 1") {
		t.Fatal("old version not in the trash")
	}
	if _, err := os.Stat(filepath.Join(dir, "__MACOSX")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("__MACOSX installed")
	}
	// No temp dirs left next to AddOns.
	des, _ := os.ReadDir(filepath.Dir(dir))
	for _, de := range des {
		if strings.HasPrefix(de.Name(), ".archivum-install-") {
			t.Fatal("temp dir left:", de.Name())
		}
	}

	res2, err := Uninstall(dir, []string{"Details_Streamer", "Details"})
	if err != nil {
		t.Fatal(err)
	}
	if res2.Trash == res.Trash || len(res2.Moved) != 2 {
		t.Fatalf("uninstall %+v", res2)
	}
	if _, err := os.Stat(filepath.Join(dir, "Details")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("still installed")
	}
	if read(t, filepath.Join(res2.Trash, "Details", "core", "a.lua")) != "A=2" {
		t.Fatal("uninstalled files lost")
	}
	for _, bad := range [][]string{nil, {"../x"}, {"Nope"}, {".."}, {`a\b`}} {
		if _, err := Uninstall(dir, bad); err == nil {
			t.Errorf("Uninstall(%q) accepted", bad)
		}
	}
}

func TestHostileZips(t *testing.T) {
	toc := entry{name: "Good/Good.toc", data: "## Title: Good\n"}
	cases := map[string][]entry{
		"traversal":      {toc, {name: "Good/../../evil.lua", data: "x"}},
		"traversal top":  {toc, {name: "../evil/evil.toc", data: "x"}},
		"absolute":       {toc, {name: "/etc/evil/evil.toc", data: "x"}},
		"drive":          {toc, {name: "C:/evil/evil.toc", data: "x"}},
		"backslash":      {toc, {name: `Good\..\..\evil.lua`, data: "x"}},
		"symlink":        {toc, {name: "Good/link", data: "/etc/passwd", mode: fs.ModeSymlink | 0o777}},
		"fifo":           {toc, {name: "Good/fifo", mode: fs.ModeNamedPipe | 0o644}},
		"top file":       {toc, {name: "evil.lua", data: "x"}},
		"no toc":         {toc, {name: "Other/Other.lua", data: "x"}},
		"blizzard":       {toc, {name: "Blizzard_UI/Blizzard_UI.toc", data: "x"}},
		"dot folder":     {toc, {name: ".hidden/.hidden.toc", data: "x"}},
		"duplicate":      {toc, {name: "Good/Good.toc", data: "y"}},
		"case dup":       {toc, {name: "good/x.lua", data: "y"}},
		"file as folder": {toc, {name: "Good/a", data: "x"}, {name: "Good/a/b.lua", data: "y"}},
		"windows name":   {toc, {name: "Good/con:x.lua", data: "x"}},
		"trailing dot":   {toc, {name: "Good/x.lua.", data: "x"}},
		"empty":          {},
	}
	for name, es := range cases {
		t.Run(name, func(t *testing.T) {
			dir := game(t)
			z := mkzip(t, es...)
			_, _, err := Install(z, dir, true, DefaultLimits)
			if err == nil {
				t.Fatal("accepted")
			}
			t.Log(err)
			des, _ := os.ReadDir(dir)
			if len(des) != 1 {
				t.Fatalf("AddOns changed: %d entries", len(des))
			}
			if _, err := os.Stat(filepath.Join(filepath.Dir(dir), TrashName)); !errors.Is(err, fs.ErrNotExist) {
				t.Fatal("trash created for a refused zip")
			}
		})
	}
}

func TestLimits(t *testing.T) {
	dir := game(t)
	z := mkzip(t, entry{name: "Big/Big.toc", data: "## Title: Big\n"}, entry{name: "Big/a.lua", data: strings.Repeat("x", 5000)})
	for _, lim := range []Limits{
		{MaxFiles: 1, MaxTotal: 1 << 20, MaxFile: 1 << 20},
		{MaxFiles: 10, MaxTotal: 4000, MaxFile: 1 << 20},
		{MaxFiles: 10, MaxTotal: 1 << 20, MaxFile: 4000},
	} {
		if _, _, err := Install(z, dir, false, lim); err == nil {
			t.Errorf("limits %+v: accepted", lim)
		}
	}
	if _, _, err := Install(z, dir, false, Limits{MaxFiles: 10, MaxTotal: 6000, MaxFile: 5000}); err != nil {
		t.Fatalf("exact limits: %v", err)
	}
}

// A zip that declares a small size but inflates to much more (zip bomb
// with a lying header) must fail during extraction and leave nothing.
func TestLyingSize(t *testing.T) {
	dir := game(t)
	var comp bytes.Buffer
	fw, _ := flate.NewWriter(&comp, flate.BestCompression)
	big := strings.Repeat("A", 1<<20)
	if _, err := fw.Write([]byte(big)); err != nil {
		t.Fatal(err)
	}
	if err := fw.Close(); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("Bomb/Bomb.toc")
	if _, err := w.Write([]byte("## Title: Bomb\n")); err != nil {
		t.Fatal(err)
	}
	h := &zip.FileHeader{Name: "Bomb/a.lua", Method: zip.Deflate, CompressedSize64: uint64(comp.Len()), UncompressedSize64: 10}
	rw, err := zw.CreateRaw(h)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rw.Write(comp.Bytes()); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	z := filepath.Join(t.TempDir(), "bomb.zip")
	if err := os.WriteFile(z, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Install(z, dir, false, DefaultLimits); err == nil {
		t.Fatal("accepted")
	}
	des, _ := os.ReadDir(filepath.Dir(dir))
	for _, de := range des {
		if de.Name() != "AddOns" {
			t.Fatal("left behind:", de.Name())
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "Bomb")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("bomb installed")
	}
}

// The confirm dialog names the zip by its main addon (Marcus: show the
// title of the addon being installed).
func TestPlanTitle(t *testing.T) {
	ellesmere := mkzip(t,
		entry{name: "EllesmereUI_Options/EllesmereUI_Options.toc", data: "## Title: |cff00ccffEllesmere|r Options\n"},
		entry{name: "EllesmereUI/EllesmereUI.toc", data: "## Title: |cff00ccffEllesmere|rUI\n## Version: 6.1\n"},
		entry{name: "EllesmereUI_Nameplates/EllesmereUI_Nameplates.toc", data: "## Title: Ellesmere Nameplates\n"},
	)
	noTitle := mkzip(t, entry{name: "Plain/Plain.toc", data: "## Version: 1\n"})
	twoUnrelated := mkzip(t,
		entry{name: "Zeta/Zeta.toc", data: "## Title: Zeta\n"},
		entry{name: "Alpha/Alpha.toc", data: "## Title: Alpha Addon\n"},
	)
	dbm := mkzip(t,
		entry{name: "DBM-GUI/DBM-GUI.toc", data: "## Title: DBM GUI\n## Dependencies: DBM-Core\n"},
		entry{name: "DBM-Core/DBM-Core.toc", data: "## Title: |cffffe00aDBM|r Core\n"},
		entry{name: "DBM-StatusBarTimers/DBM-StatusBarTimers.toc", data: "## Title: DBM Bars\n## RequiredDeps: DBM-Core\n"},
	)
	for zipPath, want := range map[string]string{ellesmere: "EllesmereUI", noTitle: "Plain",
		twoUnrelated: "Alpha Addon + Zeta", dbm: "DBM Core"} {
		p, err := Inspect(zipPath, game(t), DefaultLimits)
		if err != nil {
			t.Fatal(err)
		}
		if got := p.Title(); got != want {
			t.Errorf("Title() = %q, want %q (folders %v)", got, want, p.Folders)
		}
	}
	if (Plan{}).Title() != "" {
		t.Error("an empty plan has no title")
	}
}
