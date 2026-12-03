package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"shiva.ddns.net/aerona-bot/archivum/internal/testutil"
)

// sync --background between two PCs: pushes manual + game-exit backups,
// downloads the other PC's ones, skips identical ones, keeps the local
// file on a name clash, never restores.
func TestSyncBackground(t *testing.T) {
	shared := t.TempDir()
	type machine struct{ cfg, exe, dir string }
	use := func(m machine) { t.Setenv("ARCHIVUM_CONFIG", m.cfg) }
	setup := func() machine {
		m := machine{cfg: filepath.Join(t.TempDir(), "config.json"), exe: testutil.Game(t)}
		m.dir = filepath.Join(filepath.Dir(m.cfg), "backups") // the fixed main folder
		use(m)
		cli(t, "add", m.exe)
		cli(t, "remote", "set", "folder", shared)
		return m
	}
	const sv = "Account/300954433#1/SavedVariables/Auctionator.lua"
	write := func(m machine, s string) {
		t.Helper()
		p := filepath.Join(filepath.Dir(m.exe), "WTF", filepath.FromSlash(sv))
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	read := func(m machine) string {
		b, _ := os.ReadFile(filepath.Join(filepath.Dir(m.exe), "WTF", filepath.FromSlash(sv)))
		return string(b)
	}
	files := func(m machine) []string {
		t.Helper()
		var out []string
		_ = filepath.Walk(m.dir, func(p string, fi os.FileInfo, err error) error {
			if err == nil && !fi.IsDir() && strings.HasSuffix(p, ".tar.gz") {
				out = append(out, filepath.Base(p))
			}
			return nil
		})
		return out
	}
	tick := func() { time.Sleep(1100 * time.Millisecond) }

	a := setup()
	write(a, "A1")
	cli(t, "backup")
	tick()
	write(a, "A2")
	if out := cli(t, "backup", "--exit"); !strings.Contains(out, "_auto-exit.tar.gz") {
		t.Fatalf("exit backup:\n%s", out)
	}
	out := cli(t, "sync", "--background")
	if !strings.Contains(out, "Background sync: pushed 2, downloaded 0, conflicts 0.") {
		t.Fatalf("A first:\n%s", out)
	}
	if out := cli(t, "sync", "--background"); !strings.Contains(out, "pushed 0, downloaded 0, conflicts 0.") {
		t.Fatalf("A again:\n%s", out)
	}

	tick()
	b := setup()
	write(b, "B1")
	cli(t, "backup")
	out = cli(t, "sync", "--background")
	if !strings.Contains(out, "Background sync: pushed 1, downloaded 2, conflicts 0.") ||
		!strings.Contains(out, "Nothing was restored") {
		t.Fatalf("B first:\n%s", out)
	}
	if read(b) != "B1" {
		t.Fatal("background sync changed WTF")
	}
	if n := len(files(b)); n != 3 {
		t.Fatalf("B has %d backups: %v", n, files(b))
	}

	// Name clash with different content: the local file stays, reported.
	use(a)
	cli(t, "sync", "--background") // gets B's backup
	name := files(b)[0]
	var bPath, other string
	_ = filepath.Walk(b.dir, func(p string, fi os.FileInfo, err error) error {
		if err == nil && filepath.Base(p) == name {
			bPath = p
		}
		if err == nil && filepath.Base(p) == files(b)[2] {
			other = p
		}
		return nil
	})
	// A valid backup archive, just not the same bytes as the remote one.
	clash, err := os.ReadFile(other)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bPath, clash, 0o644); err != nil {
		t.Fatal(err)
	}
	use(b)
	out, _ = runErr("sync", "--background")
	if !strings.Contains(out, "Conflict: "+name) || !strings.Contains(out, "conflicts 1.") {
		t.Fatalf("conflict:\n%s", out)
	}
	if got, _ := os.ReadFile(bPath); string(got) != string(clash) {
		t.Fatal("local file overwritten")
	}

	if _, err := runErr("sync", "--background", "--yes"); err == nil {
		t.Fatal("--background --yes accepted")
	}
}

func TestConfigSyncKeys(t *testing.T) {
	t.Setenv("ARCHIVUM_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	if out := cli(t, "config"); !strings.Contains(out, "sync-interval: default (30 minutes)") || !strings.Contains(out, "sync-pause:  off") {
		t.Fatal(out)
	}
	cli(t, "config", "sync-interval", "15")
	cli(t, "config", "sync-pause", "on")
	if out := cli(t, "config"); !strings.Contains(out, "sync-interval: 15 minutes") || !strings.Contains(out, "sync-pause:  on") {
		t.Fatal(out)
	}
	for _, bad := range [][]string{{"sync-interval", "1"}, {"sync-interval", "x"}, {"sync-pause", "maybe"}} {
		if _, err := runErr(append([]string{"config"}, bad...)...); err == nil {
			t.Fatalf("accepted %v", bad)
		}
	}
	cli(t, "config", "sync-interval", "default")
	if out := cli(t, "config"); !strings.Contains(out, "default (30 minutes)") {
		t.Fatal(out)
	}
}
