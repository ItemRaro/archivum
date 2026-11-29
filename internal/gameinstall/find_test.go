package gameinstall

import (
	"path/filepath"
	"reflect"
	"testing"

	"shiva.ddns.net/aerona-bot/archivum/internal/testutil"
)

func TestFindExes(t *testing.T) {
	prefix := t.TempDir()
	root := filepath.Join(prefix, "drive_c", "Program Files (x86)", "World of Warcraft")
	testutil.Write(t, root, map[string]string{
		".build.info":                      testutil.BuildInfo,
		"_forever_/Wow.exe":                "MZ",
		"_retail_/Wow.exe":                 "MZ",
		"_retail_/WowVoiceProxy.exe":       "MZ",
		"_classic_era_/WowClassic.exe":     "MZ",
		"World of Warcraft Launcher.exe":   "MZ",
		"_forever_/Interface/AddOns/x.lua": "",
	})
	want := []string{
		filepath.Join(root, "_classic_era_", "WowClassic.exe"),
		filepath.Join(root, "_forever_", "Wow.exe"),
		filepath.Join(root, "_retail_", "Wow.exe"),
	}
	for _, p := range []string{prefix, filepath.Join(prefix, "drive_c"), root, filepath.Dir(root)} {
		if got := FindExes(p); !reflect.DeepEqual(got, want) {
			t.Errorf("FindExes(%s) = %v", p, got)
		}
	}
	// .build.info only lists wowf: _retail_ must not borrow that row.
	if in, err := Detect(want[2], ""); err != nil || in.Flavor != "retail" || in.Version != "" {
		t.Errorf("Detect(_retail_) = %+v, %v", in, err)
	}
	if got := FindExes(filepath.Join(root, "_forever_")); !reflect.DeepEqual(got, want[1:2]) {
		t.Errorf("flavor dir: %v", got)
	}
	if got := FindExes(want[0]); !reflect.DeepEqual(got, want[:1]) {
		t.Errorf("exe: %v", got)
	}
	for _, p := range []string{filepath.Join(root, "_retail_", "WowVoiceProxy.exe"), filepath.Join(prefix, "nope"), t.TempDir()} {
		if got := FindExes(p); len(got) != 0 {
			t.Errorf("FindExes(%s) = %v, want none", p, got)
		}
	}
}

func TestCommonLocations(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	game := filepath.Join(home, "Games", "battlenet", "drive_c", "Program Files (x86)", "World of Warcraft")
	testutil.Write(t, game, map[string]string{"_retail_/Wow.exe": "MZ"})
	found := false
	for _, l := range CommonLocations() {
		if l == game {
			found = true
		}
	}
	if !found {
		t.Fatalf("%s not in %v", game, CommonLocations())
	}
}
