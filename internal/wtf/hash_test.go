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
