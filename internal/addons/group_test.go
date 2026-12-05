package addons

import "testing"

func TestGroupKeys(t *testing.T) {
	list := []Addon{
		// Real EllesmereUI layout (WoW Forever, no CurseForge IDs).
		{Folder: "EllesmereUIActionBars", Author: "Ellesmere"},
		{Folder: "EllesmereUI", Author: "Ellesmere"},
		{Folder: "EllesmereUIUnitFrames", Author: "Ellesmere"},
		// Module without an ID joins a root that has one.
		{Folder: "Details", Author: "Terciob", CurseID: 61284},
		{Folder: "Details_Streamer", Author: "Terciob"},
		// Same prefix, other author: a third-party plugin stays apart.
		{Folder: "ElvUI", Author: "Elv", CurseID: 0},
		{Folder: "ElvUI_WindTools", Author: "fang2hou"},
		// Shared CurseForge ID without a common prefix.
		{Folder: "DBM-Core", Author: "MysticalOS", CurseID: 3358},
		{Folder: "DBM-StatusBarTimers", Author: "MysticalOS", CurseID: 3358},
		// No author: never merged by name.
		{Folder: "WowUp"},
		{Folder: "wowup_data_addon"},
		// Own ID differing from the root's: the explicit ID wins.
		{Folder: "Bagnon", Author: "Jaliborc", CurseID: 1592},
		{Folder: "Bagnon_Config", Author: "Jaliborc", CurseID: 9999},
		// Too short to be a root.
		{Folder: "Ab", Author: "X"},
		{Folder: "Abacus", Author: "X"},
	}
	got := GroupKeys(list)
	want := map[string]string{
		"ellesmereui":           "f:ellesmereui",
		"ellesmereuiactionbars": "f:ellesmereui",
		"ellesmereuiunitframes": "f:ellesmereui",
		"details":               "c:61284",
		"details_streamer":      "c:61284",
		"elvui":                 "f:elvui",
		"elvui_windtools":       "f:elvui_windtools",
		"dbm-core":              "c:3358",
		"dbm-statusbartimers":   "c:3358",
		"wowup":                 "f:wowup",
		"wowup_data_addon":      "f:wowup_data_addon",
		"bagnon":                "c:1592",
		"bagnon_config":         "c:9999",
		"ab":                    "f:ab",
		"abacus":                "f:abacus",
	}
	if len(got) != len(want) {
		t.Fatalf("got %d keys, want %d: %v", len(got), len(want), got)
	}
	for f, k := range want {
		if got[f] != k {
			t.Errorf("%s: key %q, want %q", f, got[f], k)
		}
	}
}

func TestGroupKeysAuthorCaseAndSpaces(t *testing.T) {
	got := GroupKeys([]Addon{{Folder: "Foo", Author: "Some One"}, {Folder: "FooBar", Author: " some one "}})
	if got["foobar"] != "f:foo" {
		t.Fatalf("FooBar not grouped with Foo: %v", got)
	}
}
