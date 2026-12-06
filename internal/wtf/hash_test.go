package wtf

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSyncHashIgnoresMachineConfig(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, s string) {
		t.Helper()
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("Config.wtf", "SET gxWindow \"1\"")
	write("Account/1#1/SavedVariables/A.lua", "a=1")
	h1, _ := Hash(dir)
	s1, _ := SyncHash(dir)

	write("Config.wtf", "SET gxWindow \"0\"")
	write("GamePadConfig_1.json", "{}")
	h2, _ := Hash(dir)
	s2, err := SyncHash(dir)
	if err != nil {
		t.Fatal(err)
	}
	if h1 == h2 {
		t.Fatal("Hash must see Config.wtf changes")
	}
	if s1 != s2 {
		t.Fatal("SyncHash must ignore machine config")
	}

	write("Account/1#1/SavedVariables/A.lua", "a=2")
	if s3, _ := SyncHash(dir); s3 == s2 {
		t.Fatal("SyncHash must see SavedVariables changes")
	}
}

// TestHashAddonList: archivum's addon list counts (an addon-only change is
// worth a backup), the rest of archivum's folder doesn't, and the legacy
// hash matches what older versions computed (no addon list).
func TestHashAddonList(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, s string) {
		t.Helper()
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("Account/1#1/SavedVariables/A.lua", "a=1")
	before, _ := Hash(dir)
	write("archivum/addons.json", `{"addons":[]}`)
	h1, l1, err := Hashes(dir)
	if err != nil {
		t.Fatal(err)
	}
	if h1 == before || l1 != before {
		t.Fatalf("addons.json: hash %v legacy %v", h1 != before, l1 == before)
	}
	write("archivum/addons.json", `{"addons":[{"folder":"Grid"}]}`)
	if h2, l2, _ := Hashes(dir); h2 == h1 || l2 != before {
		t.Fatal("addon list change not seen, or seen by the legacy hash")
	}
	h3, _ := Hash(dir)
	write("archivum/archivum.json", "{}")
	write("archivum/sub/addons.json", "{}")
	if h4, _ := Hash(dir); h4 != h3 {
		t.Fatal("other files in archivum's folder must not count")
	}
	if !Matches(dir, h3) || !Matches(dir, before) || Matches(dir, h1) || Matches(dir, "") {
		t.Fatal("Matches")
	}
	s, sl, _ := SyncHashes(dir)
	if s == sl {
		t.Fatal("SyncHashes: legacy must leave the addon list out")
	}
}
