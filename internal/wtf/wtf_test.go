package wtf

import "testing"

func TestIsAddonSV(t *testing.T) {
	yes := []string{
		"Account/1#1/SavedVariables/Auctionator.lua",
		"Account/1#1/SavedVariables/auctionator.lua.bak",
		"Account/1#1/91/Char-Realm/SavedVariables/Auctionator.lua",
	}
	no := []string{
		"Account/1#1/SavedVariables/AuctionatorExtra.lua",
		"Account/1#1/Auctionator.lua",
		"Account/1#1/SavedVariables/Auctionator.lua.old",
	}
	for _, p := range yes {
		if !IsAddonSV(p, "Auctionator") {
			t.Errorf("%s should match", p)
		}
	}
	for _, p := range no {
		if IsAddonSV(p, "Auctionator") {
			t.Errorf("%s should not match", p)
		}
	}
}

func TestCharactersFromPaths(t *testing.T) {
	got := CharactersFromPaths([]string{
		"Config.wtf",
		"Account/SavedVariables/Blizzard_SavedSets.lua",
		"Account/1#1/SavedVariables/X.lua",
		"Account/1#1/91/Lylleen-Cappin/AddOns.txt",
		"Account/1#1/91/Lylleen-Cappin/SavedVariables/X.lua",
		"Account/1#1/91/Eark-Delf/AddOns.txt",
	})
	if len(got) != 2 || got[0].Name != "Eark-Delf" || got[1].ID() != "91/Lylleen-Cappin" {
		t.Fatalf("%+v", got)
	}
	c := got[1]
	for _, sel := range []string{"lylleen-cappin", "91/Lylleen-Cappin", "1#1/91/Lylleen-Cappin", `91\Lylleen-Cappin`} {
		if !c.Matches(sel) {
			t.Errorf("%q should match", sel)
		}
	}
	if c.Matches("Lylleen") {
		t.Error("partial name must not match")
	}
}

func TestIsGameFile(t *testing.T) {
	for _, ok := range []string{"Config.wtf", "Account/A/SavedVariables/X.lua", "Account/A/SavedVariables/X.lua.bak",
		"Account/A/macros-cache.txt", "Account/A/cache.md5", "Config.wtf.old", "archivum/addons.json", "X.LUA"} {
		if !IsGameFile(ok) {
			t.Errorf("%q rejected", ok)
		}
	}
	for _, bad := range []string{"run.sh", "payload.exe", "x.dll", "notes.md", "noext", "Account/A/x.lua.exe"} {
		if IsGameFile(bad) {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestIsMachineConfig(t *testing.T) {
	for _, yes := range []string{"Config.wtf", "config.wtf", "Config.wtf.old", "GamePadConfig_Default.json", "gamecontrollerdb.txt"} {
		if !IsMachineConfig(yes) {
			t.Errorf("%q not machine config", yes)
		}
	}
	for _, no := range []string{"Account/A/config-cache.wtf", "Account/A/Config.wtf", "config-cache.wtf", "SavedVariables/Blizzard_Console.lua", "Config.wtfx"} {
		if IsMachineConfig(no) {
			t.Errorf("%q is machine config", no)
		}
	}
}
