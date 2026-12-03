package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"shiva.ddns.net/aerona-bot/archivum/internal/config"
	"shiva.ddns.net/aerona-bot/archivum/internal/testutil"
)

func archives(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

// The main backup folder is fixed; the copy folder gets every new backup
// (one way) and is read only by `copies import`, which checks each archive.
func TestCopyFolder(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("ARCHIVUM_CONFIG", cfgPath)
	main := filepath.Join(filepath.Dir(cfgPath), "backups", "forever")
	exe := testutil.Game(t)
	cli(t, "add", exe)
	cli(t, "backup")
	if got := archives(t, main); len(got) != 1 {
		t.Fatalf("main folder: %v", got)
	}
	if _, err := runErr("config", "backup-dir", t.TempDir()); err == nil || !strings.Contains(err.Error(), "copy-dir") {
		t.Fatalf("backup-dir still settable: %v", err)
	}
	if _, err := runErr("config", "copy-dir", filepath.Join(filepath.Dir(main), "x")); err == nil {
		t.Fatal("copy folder inside the main folder accepted")
	}
	if _, err := runErr("copies"); err == nil {
		t.Fatal("copies without a copy folder worked")
	}
	copyDir := t.TempDir()
	cli(t, "config", "copy-dir", copyDir)
	if out := cli(t, "config"); !strings.Contains(out, "copy-dir:    "+copyDir) || !strings.Contains(out, "(fixed)") {
		t.Fatal(out)
	}
	out := cli(t, "backup", "--force")
	if !strings.Contains(out, "copied 2 backup(s) to the copy folder") {
		t.Fatalf("no copy after backup:\n%s", out)
	}
	theirs := filepath.Join(copyDir, "forever")
	if got := archives(t, theirs); len(got) != 2 {
		t.Fatalf("copy folder: %v", got)
	}
	if out := cli(t, "copies"); !strings.Contains(out, "0 only in the main folder, 0 only in the copy folder") {
		t.Fatal(out)
	}

	// Another PC's backup arrives through the third-party app, plus junk
	// under a backup-like name.
	src := filepath.Join(main, archives(t, main)[0])
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	other, junk := "forever_2020-01-01_000000Z.tar.gz", "forever_2020-01-02_000000Z.tar.gz"
	if err := os.WriteFile(filepath.Join(theirs, other), data, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(theirs, junk), []byte("not a tar.gz"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out := cli(t, "copies"); !strings.Contains(out, "0 only in the main folder, 2 only in the copy folder") {
		t.Fatal(out)
	}
	out = cli(t, "copies", "import")
	if !strings.Contains(out, "imported "+other) || !strings.Contains(out, "skipped "+junk) || !strings.Contains(out, "imported 1 backup(s), skipped 1.") {
		t.Fatalf("import:\n%s", out)
	}
	got := archives(t, main)
	if len(got) != 3 || strings.Contains(strings.Join(got, " "), junk) || strings.Contains(strings.Join(got, " "), ".incoming") {
		t.Fatalf("main folder after import: %v", got)
	}
	cli(t, "config", "copy-dir", "off")
	if out := cli(t, "config"); !strings.Contains(out, "copy-dir:    - (none)") {
		t.Fatal(out)
	}
	if out := cli(t, "backup", "--force"); strings.Contains(out, "copied") {
		t.Fatalf("copied with the copy folder off:\n%s", out)
	}
}

// An older config with its own backup folder: the backups are copied into
// the fixed main folder and the old folder becomes the copy folder.
func TestBackupDirMigration(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("ARCHIVUM_CONFIG", cfgPath)
	cli(t, "add", testutil.Game(t))
	cli(t, "backup")
	main := filepath.Join(filepath.Dir(cfgPath), "backups", "forever")
	made := archives(t, main)
	// Pretend the backups were made by an old version into its own folder.
	old := filepath.Join(t.TempDir(), "b")
	if err := os.Rename(filepath.Join(filepath.Dir(cfgPath), "backups"), old); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(old, "forever", "forever_2020-01-02_000000Z.tar.gz"), []byte("junk"), 0o644); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	if _, ok := m["backup_dir"]; ok {
		t.Fatal("the fixed main folder is stored in the config file")
	}
	m["backup_dir"] = old
	raw, _ = json.Marshal(m)
	if err := os.WriteFile(cfgPath, raw, 0o644); err != nil {
		t.Fatal(err)
	}

	cli(t, "list") // any command migrates
	if got := archives(t, main); len(got) != 1 || got[0] != made[0] {
		t.Fatalf("main folder: %v", got)
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.CopyDir != old || cfg.LegacyBackupDir() != "" {
		t.Fatalf("after migration: copy %q legacy %q", cfg.CopyDir, cfg.LegacyBackupDir())
	}
	// The old folder is untouched (it is the copy folder now).
	if got := archives(t, filepath.Join(old, "forever")); len(got) != 2 {
		t.Fatalf("old folder: %v", got)
	}

	// An old folder that is gone (wiped/unmounted disk) is forgotten and
	// does NOT become the copy folder.
	raw, err = os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	m = map[string]any{}
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	gone := filepath.Join(t.TempDir(), "gone")
	m["backup_dir"] = gone
	delete(m, "copy_dir")
	raw, _ = json.Marshal(m)
	if err := os.WriteFile(cfgPath, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	cli(t, "list")
	if cfg, err = config.Load(cfgPath); err != nil {
		t.Fatal(err)
	}
	if cfg.CopyDir != "" || cfg.LegacyBackupDir() != "" {
		t.Fatalf("missing old folder: copy %q legacy %q", cfg.CopyDir, cfg.LegacyBackupDir())
	}
	if _, err := os.Stat(gone); !os.IsNotExist(err) {
		t.Fatalf("missing old folder was recreated: %v", err)
	}
}
