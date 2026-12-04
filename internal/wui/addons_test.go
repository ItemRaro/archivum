package wui

import (
	"reflect"
	"testing"

	"shiva.ddns.net/aerona-bot/archivum/internal/addons"
)

// The real WoW Forever install has EllesmereUI as 23 folders without a
// CurseForge ID: they must show as one addon, named after the main folder.
func TestGroupAddonsByAuthorPrefix(t *testing.T) {
	list := []addons.Addon{
		{Folder: "EllesmereUIActionBars", Title: "EllesmereUI Action Bars", Version: "10.0.7", Author: "Ellesmere"},
		{Folder: "EllesmereUI", Title: "EllesmereUI", Version: "10.0.7", Author: "Ellesmere"},
		{Folder: "EllesmereUIBags", Title: "EllesmereUI Bags", Version: "10.0.7", Author: "Ellesmere"},
		{Folder: "ElvUI", Title: "ElvUI", Version: "13.8", Author: "Elv"},
		{Folder: "ElvUI_WindTools", Title: "WindTools", Version: "3.9", Author: "fang2hou"},
		{Folder: "Details", Title: "Details! Damage Meter", Version: "1.60.1", Author: "Terciob", CurseID: 61284},
		{Folder: "Details_Streamer", Title: "Details!: Streamer", Version: "1.60.1", Author: "Terciob"},
	}
	got := groupAddons(list, func(a addons.Addon) string { return "v-" + a.Folder }, nil)
	type row struct {
		Name, Installed string
		Folders         []string
		Curse           int
	}
	var rows []row
	for _, g := range got {
		rows = append(rows, row{g.Name, g.Installed, g.Folders, g.CurseID})
	}
	want := []row{
		{"Details! Damage Meter", "v-Details", []string{"Details", "Details_Streamer"}, 61284},
		{"EllesmereUI", "v-EllesmereUI", []string{"EllesmereUI", "EllesmereUIActionBars", "EllesmereUIBags"}, 0},
		{"ElvUI", "v-ElvUI", []string{"ElvUI"}, 0},
		{"WindTools", "v-ElvUI_WindTools", []string{"ElvUI_WindTools"}, 0},
	}
	if !reflect.DeepEqual(rows, want) {
		t.Fatalf("groups:\n got %+v\nwant %+v", rows, want)
	}
}

// Only some modules missing (the main folder is still installed): with the
// backup's list as context they show as one entry named after the addon;
// a single missing module keeps its own name.
func TestGroupAddonsPartsWithContext(t *testing.T) {
	ell := func(f, title string) addons.Addon {
		return addons.Addon{Folder: f, Title: title, Version: "10.0.7", Author: "Ellesmere"}
	}
	backup := []addons.Addon{ell("EllesmereUI", "EllesmereUI"), ell("EllesmereUIBags", "EllesmereUI Bags"),
		ell("EllesmereUIChat", "EllesmereUI Chat"), ell("EllesmereUIMinimap", "EllesmereUI Minimap"),
		{Folder: "Auctionator", Title: "Auctionator", Author: "plusmouse"}}
	missing := []addons.Addon{backup[1], backup[2], backup[4]}
	got := groupAddons(missing, nil, backup)
	if len(got) != 2 {
		t.Fatalf("got %d groups, want 2: %+v", len(got), got)
	}
	if got[0].Name != "Auctionator" || !reflect.DeepEqual(got[1].Folders, []string{"EllesmereUIBags", "EllesmereUIChat"}) ||
		got[1].Name != "EllesmereUI" {
		t.Fatalf("groups: %+v", got)
	}
	one := groupAddons([]addons.Addon{backup[3]}, nil, backup)
	if len(one) != 1 || one[0].Name != "EllesmereUI Minimap" {
		t.Fatalf("single module: %+v", one)
	}
	// Without context the two modules can't be tied to their addon.
	if alone := groupAddons(missing, nil, nil); len(alone) != 3 {
		t.Fatalf("no context: %+v", alone)
	}
}
