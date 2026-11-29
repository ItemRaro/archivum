package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"shiva.ddns.net/aerona-bot/archivum/internal/testutil"
)

// The sync decision table from docs/sync.md, across two machines that
// share one synced folder.
func TestSyncTwoMachines(t *testing.T) {
	shared := t.TempDir()
	type machine struct{ cfg, exe string }
	use := func(m machine) { t.Setenv("ARCHIVUM_CONFIG", m.cfg) }
	setup := func() machine {
		m := machine{cfg: filepath.Join(t.TempDir(), "config.json"), exe: testutil.Game(t)}
		use(m)
		cli(t, "config", "backup-dir", t.TempDir())
		cli(t, "add", m.exe)
		cli(t, "remote", "set", "folder", shared)
		return m
	}
	wtfFile := func(m machine, rel string) string {
		return filepath.Join(filepath.Dir(m.exe), "WTF", filepath.FromSlash(rel))
	}
	const sv = "Account/300954433#1/SavedVariables/Auctionator.lua"
	write := func(m machine, rel, s string) {
		t.Helper()
		if err := os.WriteFile(wtfFile(m, rel), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	read := func(m machine, rel string) string {
		b, _ := os.ReadFile(wtfFile(m, rel))
		return string(b)
	}
	// Backup names have one-second resolution; machines must not collide.
	tick := func() { time.Sleep(1100 * time.Millisecond) }

	a := setup()
	write(a, sv, "A1")
	if out := cli(t, "sync"); !strings.Contains(out, "Pushed forever_") {
		t.Fatalf("first sync on A:\n%s", out)
	}
	if out := cli(t, "sync"); !strings.Contains(out, "Up to date") {
		t.Fatal(out)
	}
	// A graphics-only change is not a reason to sync.
	write(a, "Config.wtf", "SET gxWindow \"0\"\r\n")
	if out := cli(t, "sync"); !strings.Contains(out, "Up to date") {
		t.Fatalf("Config.wtf change triggered a sync:\n%s", out)
	}

	tick()
	b := setup()
	out, err := runErr("sync")
	if err == nil || !strings.Contains(out, "never synced") || !strings.Contains(out, "--keep remote") {
		t.Fatalf("first sync on B: %v\n%s", err, out)
	}
	if read(b, sv) != "AUCTIONATOR_V1" {
		t.Fatal("stopped sync changed WTF")
	}
	if out := cli(t, "sync", "--keep", "remote", "--yes"); !strings.Contains(out, "Restored entire WTF (keeping this PC's game config") {
		t.Fatal(out)
	}
	if read(b, sv) != "A1" || !strings.Contains(read(b, "Config.wtf"), "graphicsQuality") {
		t.Fatalf("B after pull: %q / %q", read(b, sv), read(b, "Config.wtf"))
	}
	if out := cli(t, "sync"); !strings.Contains(out, "Up to date") {
		t.Fatal(out)
	}

	// B changes -> push; A unchanged -> pull + restore.
	write(b, sv, "B1")
	if out := cli(t, "sync"); !strings.Contains(out, "Pushed") {
		t.Fatal(out)
	}
	use(a)
	if out := cli(t, "status"); !strings.Contains(out, "newer backup") {
		t.Fatalf("no notice on A:\n%s", out)
	}
	// Without --yes the restore asks; no answer = abort, nothing changed.
	if _, err := runErr("sync"); err == nil || read(a, sv) != "A1" {
		t.Fatalf("unconfirmed sync: %v, %q", err, read(a, sv))
	}
	if out := cli(t, "sync", "--yes"); !strings.Contains(out, "Restored") {
		t.Fatal(out)
	}
	if read(a, sv) != "B1" || read(a, "Config.wtf") != "SET gxWindow \"0\"\r\n" {
		t.Fatalf("A after pull: %q / %q", read(a, sv), read(a, "Config.wtf"))
	}

	// Both change -> stop; --keep local wins.
	tick()
	write(a, sv, "A2")
	if out := cli(t, "sync"); !strings.Contains(out, "Pushed") {
		t.Fatal(out)
	}
	use(b)
	write(b, sv, "B2")
	out, err = runErr("sync")
	if err == nil || !strings.Contains(out, "Both sides changed") {
		t.Fatalf("diverged: %v\n%s", err, out)
	}
	if read(b, sv) != "B2" {
		t.Fatal("stopped sync changed WTF")
	}
	tick()
	if out := cli(t, "sync", "--keep", "local"); !strings.Contains(out, "Pushed") {
		t.Fatal(out)
	}
	use(a)
	if out := cli(t, "sync", "--yes"); !strings.Contains(out, "Restored") || read(a, sv) != "B2" {
		t.Fatalf("A after B won: %q\n%s", read(a, sv), out)
	}
	if _, err := runErr("sync", "--keep", "maybe"); err == nil {
		t.Fatal("bad --keep accepted")
	}
}
