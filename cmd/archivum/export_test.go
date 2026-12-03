package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"shiva.ddns.net/aerona-bot/archivum/internal/config"
	"shiva.ddns.net/aerona-bot/archivum/internal/testutil"
)

// archivum export copies one backup out (folder or file name), never
// overwrites without --force, never "exports" a backup onto itself, and the
// copy is what restore-friend takes on the other PC.
func TestExportCommand(t *testing.T) {
	game := testutil.Game(t)
	t.Setenv("ARCHIVUM_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	cli(t, "add", game)
	cli(t, "backup")
	cfg, err := config.Load(os.Getenv("ARCHIVUM_CONFIG"))
	if err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob(filepath.Join(cfg.BackupDir, "forever", "*.tar.gz"))
	if len(files) != 1 {
		t.Fatalf("backups: %v", files)
	}
	orig, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	out := cli(t, "export", "1", dir)
	inDir := filepath.Join(dir, filepath.Base(files[0]))
	if !strings.Contains(out, "Saved to: "+inDir) {
		t.Fatalf("export to folder:\n%s", out)
	}
	if b, err := os.ReadFile(inDir); err != nil || !bytes.Equal(b, orig) {
		t.Fatalf("exported copy differs (err %v)", err)
	}
	if st, err := os.Stat(inDir); err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("exported mode: %v %v", st, err)
	}

	named := filepath.Join(dir, "for-a-friend.tar.gz")
	cli(t, "export", "latest", named)
	if err := run([]string{"export", "latest", named}, io.Discard, strings.NewReader("")); err == nil ||
		!strings.Contains(err.Error(), "--force") {
		t.Fatalf("existing file replaced without --force: %v", err)
	}
	if err := os.WriteFile(named, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	cli(t, "export", "latest", named, "--force")
	if b, _ := os.ReadFile(named); !bytes.Equal(b, orig) {
		t.Fatal("--force did not replace the file")
	}
	if err := run([]string{"export", "1", files[0], "--force"}, io.Discard, strings.NewReader("")); err == nil {
		t.Fatal("backup exported onto itself")
	}
	if b, _ := os.ReadFile(files[0]); !bytes.Equal(b, orig) {
		t.Fatal("the backup itself was changed")
	}
	if err := run([]string{"export", "1", filepath.Join(dir, "no", "such", "x.tar.gz")}, io.Discard, strings.NewReader("")); err == nil {
		t.Fatal("missing destination folder accepted")
	}
	left, _ := filepath.Glob(filepath.Join(dir, ".archivum-export-*"))
	if len(left) != 0 {
		t.Fatalf("temp files left: %v", left)
	}

	// The other PC applies it.
	other := testutil.Game(t)
	t.Setenv("ARCHIVUM_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	cli(t, "add", other)
	if out := cli(t, "restore-friend", named, "--dry-run"); !strings.Contains(out, "Dry run: nothing changed.") {
		t.Fatalf("restore-friend of the export:\n%s", out)
	}
}
