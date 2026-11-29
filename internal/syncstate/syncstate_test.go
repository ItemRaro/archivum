package syncstate

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLoadSetReload(t *testing.T) {
	p := PathFor(filepath.Join(t.TempDir(), "cfg", "config.json"))
	s, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Get("forever"); ok {
		t.Fatal("empty state has a base")
	}
	b := Base{Key: "forever/forever_2026-11-29_051200Z.tar.gz", SyncHash: "abc", At: time.Date(2026, 11, 29, 5, 12, 0, 0, time.UTC)}
	if err := s.Set("forever", b); err != nil {
		t.Fatal(err)
	}
	s2, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := s2.Get("forever"); !ok || got != b {
		t.Fatalf("reloaded %+v, %v", got, ok)
	}
	ents, _ := os.ReadDir(filepath.Dir(p))
	if len(ents) != 1 {
		t.Fatalf("%d files next to state.json (temp file left?)", len(ents))
	}
}

func TestLoadRejectsBadFiles(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{
		"json":   "{",
		"format": `{"format": 2, "bases": {}}`,
	} {
		p := filepath.Join(dir, name+".json")
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(p); err == nil {
			t.Errorf("%s: Load succeeded", name)
		}
	}
	p := filepath.Join(dir, "nobases.json")
	if err := os.WriteFile(p, []byte(`{"format": 1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := Load(p)
	if err != nil || s.Bases == nil {
		t.Fatalf("Load = %+v, %v", s, err)
	}
}
