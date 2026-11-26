package addons

import (
	"path/filepath"
	"testing"

	"shiva.ddns.net/aerona-bot/archivum/internal/gameinstall"
	"shiva.ddns.net/aerona-bot/archivum/internal/testutil"
)

func TestScan(t *testing.T) {
	in, err := gameinstall.Detect(testutil.Game(t), "")
	if err != nil {
		t.Fatal(err)
	}
	list, err := Scan(in.AddOnsDir())
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("want 2 addons (Blizzard_ skipped), got %+v", list)
	}
	a := list[0]
	if a.Folder != "Auctionator" || a.Title != "Auctionator" || a.Version != "354" || a.CurseID != 21500 || a.Interface != "16001" {
		t.Fatalf("auctionator: %+v", a)
	}
	b := list[1]
	if b.Folder != "Baganator" || b.Title != "Baganator" || b.Version != "1.2" {
		t.Fatalf("baganator (flavor toc + BOM): %+v", b)
	}
}

func TestScanMissingDir(t *testing.T) {
	list, err := Scan(filepath.Join(t.TempDir(), "nope"))
	if err != nil || list != nil {
		t.Fatalf("%v %v", list, err)
	}
}

func TestCleanTitle(t *testing.T) {
	got := CleanTitle("|TInterface\\Icons\\x:16|t |cffff0000Ellesmere|r|cFF00ff00UI|r  Core")
	if got != "EllesmereUI Core" {
		t.Fatalf("got %q", got)
	}
}
