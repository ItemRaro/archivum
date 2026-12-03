package wui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"shiva.ddns.net/aerona-bot/archivum/internal/backup"
	"shiva.ddns.net/aerona-bot/archivum/internal/config"
	"shiva.ddns.net/aerona-bot/archivum/internal/gameinstall"
	"shiva.ddns.net/aerona-bot/archivum/internal/testutil"
)

// Export: only listed backups, the place only from the save dialog, an
// existing file only after the replace confirmation (ExportReplace).
func TestExportBackup(t *testing.T) {
	exe := testutil.Game(t)
	inst, err := gameinstall.Detect(exe, "")
	if err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{BackupDir: t.TempDir(), Installs: []gameinstall.Install{inst}}
	e, _, err := (&backup.Service{Cfg: cfg, Inst: inst, Version: "test"}).Create("", "", false)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Base(e.Path)
	var calls []string
	a := New(Backend{
		Run: func(args ...string) (string, error) {
			calls = append(calls, strings.Join(args, " "))
			return "Saved", nil
		},
		LoadConfig: func() (*config.Config, error) { return cfg, nil },
		Locale:     "en_US.UTF-8",
	})
	game := inst.Name
	if r := a.ExportBackup(game, file); r.Err == "" {
		t.Fatal("no window: the dialog can't open")
	}
	h := &fakeHost{}
	a.host = h
	if r := a.ExportBackup(game, "../../etc/passwd"); r.Err == "" || len(calls) != 0 {
		t.Fatalf("unlisted file exported: %+v", r)
	}
	if r := a.ExportBackup(game, file); r.Err != "" || r.Out != "" || len(calls) != 0 || h.saveName != file {
		t.Fatalf("cancelled dialog: %+v %v (offered %q)", r, calls, h.saveName)
	}
	dir := t.TempDir()
	h.save = filepath.Join(dir, "new.tar.gz")
	if r := a.ExportBackup(game, file); r.Out != "Saved" || r.Replace != "" {
		t.Fatalf("export: %+v", r)
	}
	h.save = filepath.Join(dir, "old.tar.gz")
	if err := os.WriteFile(h.save, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if r := a.ExportBackup(game, file); r.Replace != "old.tar.gz" || len(calls) != 1 {
		t.Fatalf("existing file: %+v %v", r, calls)
	}
	a.ExportReplace()
	if r := a.ExportReplace(); r.Err == "" {
		t.Fatal("second ExportReplace ran again")
	}
	want := []string{
		"export -g " + game + " " + e.Path + " " + filepath.Join(dir, "new.tar.gz"),
		"export -g " + game + " " + e.Path + " " + filepath.Join(dir, "old.tar.gz") + " --force",
	}
	if strings.Join(calls, "\n") != strings.Join(want, "\n") {
		t.Fatalf("calls:\n%s", strings.Join(calls, "\n"))
	}
}
