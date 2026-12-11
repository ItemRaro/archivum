package addonqueue

import (
	"archive/zip"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ItemRaro/archivum/internal/addoninst"
)

func mkzip(t *testing.T, name string, files map[string]string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for n, d := range files {
		w, err := zw.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(d)); err != nil {
			t.Fatal(err)
		}
	}
	if err := errors.Join(zw.Close(), f.Close()); err != nil {
		t.Fatal(err)
	}
	return p
}

func addonsDir(t *testing.T) string {
	t.Helper()
	d := filepath.Join(t.TempDir(), "Interface", "AddOns")
	if err := os.MkdirAll(filepath.Join(d, "Details"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d, "Details", "Details.toc"), []byte("## Version: 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return d
}

func TestQueueRun(t *testing.T) {
	q := Queue{Dir: filepath.Join(t.TempDir(), "queue")}
	ad := addonsDir(t)
	newZip := mkzip(t, "new.zip", map[string]string{"Bag/Bag.toc": "## Version: 2\n", "Bag/a.lua": "x"})
	repZip := mkzip(t, "details.zip", map[string]string{"Details/Details.toc": "## Version: 9\n"})

	if _, _, err := q.Add("wowf", repZip, ad, false, addoninst.DefaultLimits); !errors.Is(err, ErrNeedsReplace) {
		t.Fatalf("replace without confirm: %v", err)
	}
	a, _, err := q.Add("wowf", newZip, ad, false, addoninst.DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	b, _, err := q.Add("wowf", repZip, ad, true, addoninst.DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	other, _, err := q.Add("other", newZip, ad, false, addoninst.DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	// The source zips may vanish: the queue holds its own copies.
	if err := errors.Join(os.Remove(newZip), os.Remove(repZip)); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(q.zipPath(a.ID)); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("copy: %v %v", fi, err)
	}
	// Nothing was written into AddOns by queueing.
	if _, err := os.Stat(filepath.Join(ad, "Bag")); !os.IsNotExist(err) {
		t.Fatalf("Add wrote into AddOns: %v", err)
	}
	if got, _ := q.For("wowf"); len(got) != 2 || got[0].ID != a.ID || got[1].ID != b.ID {
		t.Fatalf("For: %+v", got)
	}

	// Game reopened before the first item: nothing installed, all kept.
	outs, err := q.Run("wowf", ad, addoninst.DefaultLimits, Hooks{Stop: func() bool { return true }})
	if err != nil || len(outs) != 0 {
		t.Fatalf("stopped run: %v %v", outs, err)
	}
	outs, err = q.Run("wowf", ad, addoninst.DefaultLimits, Hooks{})
	if err != nil || len(outs) != 2 || outs[0].Err != nil || outs[1].Err != nil {
		t.Fatalf("run: %+v %v", outs, err)
	}
	if outs[1].Trash == "" {
		t.Fatal("replaced folder not moved to trash")
	}
	toc, _ := os.ReadFile(filepath.Join(ad, "Details", "Details.toc"))
	if !strings.Contains(string(toc), "9") {
		t.Fatalf("Details not replaced: %q", toc)
	}
	if _, err := os.Stat(filepath.Join(ad, "Bag", "a.lua")); err != nil {
		t.Fatal(err)
	}
	left, _ := q.List()
	if len(left) != 1 || left[0].ID != other.ID {
		t.Fatalf("left: %+v", left)
	}
	for _, id := range []string{a.ID, b.ID} {
		if _, err := os.Stat(q.zipPath(id)); !os.IsNotExist(err) {
			t.Fatalf("copy %s not removed: %v", id, err)
		}
	}
	if err := q.Remove(other.ID); err != nil {
		t.Fatal(err)
	}
	if left, _ := q.List(); len(left) != 0 {
		t.Fatalf("after remove: %+v", left)
	}
	if err := q.Remove("0123456789abcdef"); err == nil {
		t.Fatal("removing an unknown id must fail")
	}
}

func TestQueueRecheck(t *testing.T) {
	q := Queue{Dir: filepath.Join(t.TempDir(), "queue")}
	ad := addonsDir(t)
	z := mkzip(t, "bag.zip", map[string]string{"Bag/Bag.toc": "## Version: 1\n"})
	tampered, _, err := q.Add("wowf", z, ad, false, addoninst.DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	// Folder appeared after queueing without a replace confirmation.
	later := mkzip(t, "det.zip", map[string]string{"Late/Late.toc": "## Version: 1\n"})
	unconfirmed, _, err := q.Add("wowf", later, ad, false, addoninst.DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(ad, "Late"), 0o755); err != nil {
		t.Fatal(err)
	}
	// Swap the queued copy for a hostile zip.
	evil := mkzip(t, "evil.zip", map[string]string{"../evil.toc": "x"})
	data, _ := os.ReadFile(evil)
	if err := os.WriteFile(q.zipPath(tampered.ID), data, 0o600); err != nil {
		t.Fatal(err)
	}
	outs, err := q.Run("wowf", ad, addoninst.DefaultLimits, Hooks{})
	if err != nil || len(outs) != 2 {
		t.Fatalf("run: %+v %v", outs, err)
	}
	if outs[0].Err == nil || !strings.Contains(outs[0].Err.Error(), "checksum") {
		t.Fatalf("tampered: %v", outs[0].Err)
	}
	if !errors.Is(outs[1].Err, ErrNeedsReplace) {
		t.Fatalf("unconfirmed replace: %v", outs[1].Err)
	}
	left, _ := q.List()
	if len(left) != 2 || left[0].Error == "" || left[1].Error == "" || left[1].ID != unconfirmed.ID {
		t.Fatalf("failed items must stay with the reason: %+v", left)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(ad), "evil.toc")); !os.IsNotExist(err) {
		t.Fatal("hostile entry written")
	}
}

func TestQueueRefusesHostile(t *testing.T) {
	q := Queue{Dir: filepath.Join(t.TempDir(), "queue")}
	evil := mkzip(t, "evil.zip", map[string]string{"../../x/x.toc": "x"})
	if _, _, err := q.Add("wowf", evil, addonsDir(t), true, addoninst.DefaultLimits); err == nil {
		t.Fatal("hostile zip queued")
	}
	if items, _ := q.List(); len(items) != 0 {
		t.Fatalf("items: %+v", items)
	}
	// A bad index is an error, not an empty queue.
	if err := os.MkdirAll(q.Dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(q.index(), []byte(`[{"id":"../../etc"}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := q.List(); err == nil {
		t.Fatal("bad id accepted")
	}
}
