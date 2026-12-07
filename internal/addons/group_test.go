package addons

import (
	"strings"
	"testing"
)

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

// TestGroupKeysGroupLine: the real Polestar layout (WoW Forever): every
// part says "## Group: Polestar"; some authors carry credits after ";".
func TestGroupKeysGroupLine(t *testing.T) {
	list := []Addon{
		{Folder: "Polestar", Author: "Polestar"},
		{Folder: "Polestar_Arcade", Author: "Polestar; Freedoom Arcade by petllama; Tetris by beemerwt", Group: "Polestar"},
		{Folder: "Polestar_Nav_EK", Author: "Polestar; walking maps: Leffe's navigation maps", Group: "Polestar"},
		{Folder: "Polestar_ptBR", Author: "Polestar", Group: "Polestar"},
		// Group names a folder whose name doesn't share the prefix
		{Folder: "CoreThing", Author: "Ann"},
		{Folder: "Widgets", Author: "Ann", Group: "corething"},
		// a plugin by someone else joining a group in the game's list stays apart
		{Folder: "ElvUI", Author: "Elv"},
		{Folder: "ElvUI_WindTools", Author: "fang2hou", Group: "ElvUI"},
		// Group of a folder that isn't installed: the name rule decides
		{Folder: "Lonely", Author: "Bo", Group: "MissingRoot"},
		{Folder: "LonelyExtra", Author: "Bo", Group: "MissingRoot"},
		// no author on one side: the Group line is trusted
		{Folder: "Quiet", Group: "CoreThing"},
		// Group loop: no hang, each keeps a key
		{Folder: "LoopA", Author: "C", Group: "LoopB"},
		{Folder: "LoopB", Author: "C", Group: "LoopA"},
		// the root's CurseForge ID is shared through Group
		{Folder: "Rooty", Author: "D", CurseID: 42},
		{Folder: "Leafy", Author: "D", Group: "Rooty"},
	}
	got := GroupKeys(list)
	want := map[string]string{
		"polestar":        "f:polestar",
		"polestar_arcade": "f:polestar",
		"polestar_nav_ek": "f:polestar",
		"polestar_ptbr":   "f:polestar",
		"corething":       "f:corething",
		"widgets":         "f:corething",
		"elvui":           "f:elvui",
		"elvui_windtools": "f:elvui_windtools",
		"lonely":          "f:lonely",
		"lonelyextra":     "f:lonely",
		"quiet":           "f:corething",
		"rooty":           "c:42",
		"leafy":           "c:42",
	}
	for f, k := range want {
		if got[f] != k {
			t.Errorf("%s: key %q, want %q", f, got[f], k)
		}
	}
	if got["loopa"] == "" || got["loopb"] == "" || got["loopa"] != got["loopb"] {
		t.Errorf("group loop: %q %q", got["loopa"], got["loopb"])
	}
	// old backups (no Group saved): credits after ";" still match
	old := GroupKeys([]Addon{{Folder: "Polestar", Author: "Polestar"},
		{Folder: "Polestar_Nav", Author: "Polestar; router started from someone"}})
	if old["polestar_nav"] != "f:polestar" {
		t.Errorf("name rule with credits: %v", old)
	}
}

func TestParseTOCGroup(t *testing.T) {
	a, err := ParseTOC(strings.NewReader("## Title: Polestar Nav\r\n## Group: |cff0cd29fPolestar|r\r\n"))
	if err != nil || a.Group != "Polestar" {
		t.Fatalf("group %q, err %v", a.Group, err)
	}
}

func TestGroupKeysAuthorCaseAndSpaces(t *testing.T) {
	got := GroupKeys([]Addon{{Folder: "Foo", Author: "Some One"}, {Folder: "FooBar", Author: " some one "}})
	if got["foobar"] != "f:foo" {
		t.Fatalf("FooBar not grouped with Foo: %v", got)
	}
}
