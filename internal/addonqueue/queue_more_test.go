package addonqueue

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ItemRaro/archivum/internal/addoninst"
)

// Links are queued without a download; the zip is fetched when the item
// runs, checked like any other, and the log tells each step.
func TestQueueLinkUninstallHistory(t *testing.T) {
	q := Queue{Dir: filepath.Join(t.TempDir(), "queue")}
	ad := addonsDir(t)
	if err := os.MkdirAll(filepath.Join(ad, "Grid"), 0o755); err != nil {
		t.Fatal(err)
	}
	upd, _, err := q.Put(Spec{Game: "wowf", Kind: KindUpdate, Title: "Details!", From: "1", To: "Details-9",
		Link: "https://example.invalid/details.zip", Folders: []string{"Details"}, Replace: true}, ad, addoninst.DefaultLimits)
	if err != nil || upd.SHA256 != "" || !upd.Download() {
		t.Fatalf("link item: %+v %v", upd, err)
	}
	if _, err := os.Stat(q.zipPath(upd.ID)); !os.IsNotExist(err) {
		t.Fatal("a link item must not download when queued")
	}
	// the same update again is not queued twice
	if dup, _, err := q.Put(Spec{Game: "wowf", Kind: KindUpdate, Link: upd.Link, Replace: true}, ad, addoninst.DefaultLimits); !errors.Is(err, ErrQueued) || dup.ID != upd.ID {
		t.Fatalf("duplicate: %+v %v", dup, err)
	}
	un, _, err := q.Put(Spec{Game: "wowf", Kind: KindUninstall, Title: "Grid", Folders: []string{"Grid"}}, ad, addoninst.DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := q.Put(Spec{Game: "wowf", Kind: KindUninstall, Folders: []string{"../WTF"}}, ad, addoninst.DefaultLimits); err == nil {
		t.Fatal("bad folder queued for removal")
	}
	if _, _, err := q.Put(Spec{Game: "wowf", Kind: KindUninstall, Folders: []string{"Nope"}}, ad, addoninst.DefaultLimits); err == nil {
		t.Fatal("folder that isn't installed queued for removal")
	}

	zip := mkzip(t, "details.zip", map[string]string{"Details/Details.toc": "## Version: 9\n"})
	var log []string
	var fetched, checked, done int
	outs, err := q.Run("wowf", ad, addoninst.DefaultLimits, Hooks{
		Fetch: func(it Item, dir string) (string, error) {
			fetched++
			data, err := os.ReadFile(zip)
			if err != nil {
				return "", err
			}
			p := filepath.Join(dir, "Details-9.zip")
			return p, os.WriteFile(p, data, 0o600)
		},
		Check: func(it Item, p addoninst.Plan) error { checked++; return nil },
		Log:   func(l string) { log = append(log, l) },
		Done:  func(o Outcome) { done++ },
	})
	if err != nil || len(outs) != 2 || outs[0].Err != nil || outs[1].Err != nil {
		t.Fatalf("run: %+v %v", outs, err)
	}
	if fetched != 1 || checked != 1 || done != 2 || outs[0].SHA256 == "" {
		t.Fatalf("hooks: fetched %d checked %d done %d sum %q", fetched, checked, done, outs[0].SHA256)
	}
	text := strings.Join(log, "\n")
	for _, want := range []string{"[1/2] Update Details! 1 -> Details-9", "zip checked: 1 addon folder(s)",
		"Details: 1 -> 9", "Installed: Details", "Old folders moved to:", "[2/2] Uninstall Grid", "Moved to ", "done in "} {
		if !strings.Contains(text, want) {
			t.Fatalf("log misses %q:\n%s", want, text)
		}
	}
	if _, err := os.Stat(filepath.Join(ad, "Grid")); !os.IsNotExist(err) {
		t.Fatal("Grid not removed")
	}
	if left, _ := q.List(); len(left) != 0 {
		t.Fatalf("left: %+v", left)
	}
	// no download leftovers in the queue folder
	ents, _ := os.ReadDir(q.Dir)
	for _, e := range ents {
		if strings.HasPrefix(e.Name(), ".dl-") || strings.HasSuffix(e.Name(), ".zip") {
			t.Fatalf("leftover %s", e.Name())
		}
	}
	hist, err := q.History("wowf")
	if err != nil || len(hist) != 2 || hist[0].ID != un.ID || hist[1].ID != upd.ID || hist[1].Kind != KindUpdate {
		t.Fatalf("history (newest first): %+v %v", hist, err)
	}
}

// A failed download stays queued with the reason; a check refusal too.
func TestQueueLinkFailures(t *testing.T) {
	q := Queue{Dir: filepath.Join(t.TempDir(), "queue")}
	ad := addonsDir(t)
	a, _, err := q.Put(Spec{Game: "wowf", Kind: KindUpdate, Link: "https://example.invalid/a.zip", Replace: true}, ad, addoninst.DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	b, _, err := q.Put(Spec{Game: "wowf", Kind: KindBackup, Link: "https://example.invalid/b.zip", Replace: true}, ad, addoninst.DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	zip := mkzip(t, "b.zip", map[string]string{"Details/Details.toc": "## Version: 0\n"})
	outs, _ := q.Run("wowf", ad, addoninst.DefaultLimits, Hooks{
		Fetch: func(it Item, dir string) (string, error) {
			if it.ID == a.ID {
				return "", errors.New("HTTP 503")
			}
			return zip, nil
		},
		Check: func(it Item, p addoninst.Plan) error { return errors.New("made for another game version") },
	})
	if len(outs) != 2 || outs[0].Err == nil || outs[1].Err == nil {
		t.Fatalf("outs: %+v", outs)
	}
	left, _ := q.List()
	if len(left) != 2 || left[0].ID != a.ID || !strings.Contains(left[0].Error, "503") || left[1].ID != b.ID || left[1].State != "" {
		t.Fatalf("left: %+v", left)
	}
	toc, _ := os.ReadFile(filepath.Join(ad, "Details", "Details.toc"))
	if !strings.Contains(string(toc), "1") {
		t.Fatal("refused item was installed")
	}
}

// Items queued while a run goes on are kept (the index is re-read).
func TestQueueRunKeepsNewItems(t *testing.T) {
	q := Queue{Dir: filepath.Join(t.TempDir(), "queue")}
	ad := addonsDir(t)
	z := mkzip(t, "bag.zip", map[string]string{"Bag/Bag.toc": "## Version: 1\n"})
	if _, _, err := q.Add("wowf", z, ad, false, addoninst.DefaultLimits); err != nil {
		t.Fatal(err)
	}
	var late Item
	_, err := q.Run("wowf", ad, addoninst.DefaultLimits, Hooks{Done: func(Outcome) {
		if late.ID == "" {
			z2 := mkzip(t, "late.zip", map[string]string{"Late/Late.toc": "## Version: 1\n"})
			var err error
			if late, _, err = q.Add("other", z2, ad, false, addoninst.DefaultLimits); err != nil {
				t.Error(err)
			}
		}
	}})
	if err != nil {
		t.Fatal(err)
	}
	left, _ := q.List()
	if len(left) != 1 || left[0].ID != late.ID {
		t.Fatalf("item queued during the run lost: %+v", left)
	}
}

func TestItemLabel(t *testing.T) {
	for _, c := range []struct {
		it   Item
		want string
	}{
		{Item{Name: "x.zip", To: "2"}, "Install x.zip 2"},
		{Item{Kind: KindUpdate, Title: "DBM", From: "1", To: "2"}, "Update DBM 1 -> 2"},
		{Item{Kind: KindBackup, Title: "DBM", From: "2", To: "1"}, "Match backup: DBM 2 -> 1"},
		{Item{Kind: KindUninstall, Folders: []string{"A", "B"}}, "Uninstall A, B"},
	} {
		if got := c.it.Label(); got != c.want {
			t.Errorf("%+v: %q, want %q", c.it, got, c.want)
		}
	}
}
