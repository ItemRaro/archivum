package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"shiva.ddns.net/aerona-bot/archivum/internal/testutil"
)

// Two machines (own config, install and backup folder) share one synced
// folder: push on A, pull on B, restore on B gives A's settings.
func TestPushPullTwoMachines(t *testing.T) {
	shared := t.TempDir()
	type machine struct{ cfg, exe string }
	setup := func() machine {
		m := machine{cfg: filepath.Join(t.TempDir(), "config.json"), exe: testutil.Game(t)}
		t.Setenv("ARCHIVUM_CONFIG", m.cfg)
		cli(t, "config", "backup-dir", t.TempDir())
		cli(t, "add", m.exe)
		return m
	}
	use := func(m machine) { t.Setenv("ARCHIVUM_CONFIG", m.cfg) }
	sv := func(m machine) string {
		return filepath.Join(filepath.Dir(m.exe), "WTF", "Account", "300954433#1", "SavedVariables", "Auctionator.lua")
	}

	a := setup()
	if _, err := runErr("push"); err == nil || !strings.Contains(err.Error(), "no remote") {
		t.Fatalf("push without remote: %v", err)
	}
	if _, err := runErr("remote", "set", "folder", filepath.Join(shared, "missing")); err == nil {
		t.Fatal("remote set accepted a missing folder")
	}
	cli(t, "remote", "set", "folder", shared)
	if err := os.WriteFile(sv(a), []byte("FROM_A"), 0o644); err != nil {
		t.Fatal(err)
	}
	cli(t, "backup")
	if out := cli(t, "push"); !strings.Contains(out, "Pushed forever_") {
		t.Fatal(out)
	}
	if out := cli(t, "push"); !strings.Contains(out, "already on the remote") {
		t.Fatal(out)
	}
	if out := cli(t, "remote", "show"); !strings.Contains(out, "1 backup(s)") || !strings.Contains(out, "yes") ||
		!strings.Contains(out, "synced with: forever_") {
		t.Fatal(out)
	}

	b := setup()
	cli(t, "remote", "set", "folder", shared)
	if out := cli(t, "list"); !strings.Contains(out, "remote has a newer backup") {
		t.Fatalf("no new-backup notice:\n%s", out)
	}
	if out := cli(t, "remote", "show"); !strings.Contains(out, "1 backup(s)") || !strings.Contains(out, " no") {
		t.Fatal(out)
	}
	out := cli(t, "pull")
	if !strings.Contains(out, "Pulled forever_") || !strings.Contains(out, "archivum restore") {
		t.Fatal(out)
	}
	if b, _ := os.ReadFile(sv(b)); string(b) != "AUCTIONATOR_V1" {
		t.Fatal("pull changed WTF")
	}
	if out := cli(t, "pull"); !strings.Contains(out, "already here") {
		t.Fatal(out)
	}
	cli(t, "restore", "latest", "--yes")
	if got, _ := os.ReadFile(sv(b)); string(got) != "FROM_A" {
		t.Fatalf("after restore on B: %q", got)
	}
	if out := cli(t, "remote", "show"); !strings.Contains(out, "synced with: forever_") {
		t.Fatalf("no base after restore on B:\n%s", out)
	}
	if out := cli(t, "status"); strings.Contains(out, "newer backup") || !strings.Contains(out, "Remote:   folder") {
		t.Fatal(out)
	}

	// A corrupted remote backup is refused and leaves nothing behind.
	use(a)
	if err := os.WriteFile(sv(a), []byte("FROM_A_2"), 0o644); err != nil {
		t.Fatal(err)
	}
	cli(t, "backup")
	cli(t, "push")
	ents, _ := filepath.Glob(filepath.Join(shared, "forever", "*.tar.gz"))
	if len(ents) != 2 {
		t.Fatalf("remote has %d backups", len(ents))
	}
	newest := ents[1]
	data, _ := os.ReadFile(newest)
	data[len(data)/2] ^= 0xff
	if err := os.WriteFile(newest, data, 0o644); err != nil {
		t.Fatal(err)
	}
	use(b)
	if _, err := runErr("pull"); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("pull of corrupted backup: %v", err)
	}
	if out := cli(t, "list"); strings.Count(out, "manual") != 1 {
		t.Fatalf("corrupted pull left a backup:\n%s", out)
	}
	if out := cli(t, "pull", "2"); !strings.Contains(out, "already here") {
		t.Fatal(out)
	}
	cli(t, "remote", "off")
	if _, err := runErr("remote", "show"); err == nil {
		t.Fatal("remote show after off")
	}
}

func runErr(args ...string) (string, error) {
	var out strings.Builder
	err := run(args, &out, strings.NewReader(""))
	return out.String(), err
}
