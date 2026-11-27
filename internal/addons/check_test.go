package addons

import "testing"

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		cmp  int
		ok   bool
	}{
		{"354", "355", -1, true},
		{"v11.0.5", "11.0.12", -1, true},
		{"1.2", "1.2.1", -1, true},
		{"r125", "r123", 1, true},
		{"v2.0.1", "2.0.1", 0, true},
		{"2.0-beta", "2.0", 0, false},
		{"release", "beta", 0, false},
		{"same", "same", 0, true},
		{"11.2.0-alpha3", "11.2.0-alpha2", 1, true},
	}
	for _, c := range cases {
		cmp, ok := CompareVersions(c.a, c.b)
		if cmp != c.cmp || ok != c.ok {
			t.Errorf("CompareVersions(%q, %q) = %d %v, want %d %v", c.a, c.b, cmp, ok, c.cmp, c.ok)
		}
	}
}

func TestCheck(t *testing.T) {
	expected := []Addon{
		{Folder: "Auctionator", Version: "355"},
		{Folder: "Baganator", Version: "1.2"},
		{Folder: "DBM-Core", Version: "11.0.12"},
		{Folder: "WeakAuras", Version: "5.1.0"},
		{Folder: "Plater", Version: "beta"},
		{Folder: "Details", Version: ""},
	}
	installed := []Addon{
		{Folder: "auctionator", Version: "354"},   // older -> outdated (case-insensitive folder)
		{Folder: "DBM-Core", Version: "v11.0.12"}, // same
		{Folder: "WeakAuras", Version: "5.2.0"},   // newer -> fine
		{Folder: "Plater", Version: "release"},    // can't order -> differs
		{Folder: "Details", Version: "1.0"},       // backup had no version -> fine
		{Folder: "Questie", Version: "9.0"},       // not in backup -> extra
	}
	changes, extra := Check(expected, installed)
	want := []struct {
		folder string
		st     Status
	}{{"Baganator", Missing}, {"Auctionator", Outdated}, {"Plater", Differs}}
	if len(changes) != len(want) {
		t.Fatalf("changes %+v", changes)
	}
	for i, w := range want {
		if changes[i].Expected.Folder != w.folder || changes[i].Status != w.st {
			t.Errorf("change %d = %s %v, want %s %v", i, changes[i].Expected.Folder, changes[i].Status, w.folder, w.st)
		}
	}
	if changes[0].Installed != nil || changes[1].Installed.Version != "354" {
		t.Errorf("installed info wrong: %+v", changes)
	}
	if len(extra) != 1 || extra[0].Folder != "Questie" {
		t.Errorf("extra %+v", extra)
	}
}
