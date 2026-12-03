package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"shiva.ddns.net/aerona-bot/archivum/internal/config"
	"shiva.ddns.net/aerona-bot/archivum/internal/testutil"
)

// archivum restore-friend: a backup made on another Battle.net account
// gives this PC only its account-wide addon settings by default.
func TestRestoreFriendCommand(t *testing.T) {
	// The friend's PC: account folder 999#1.
	friendGame := testutil.Game(t)
	fw := filepath.Join(filepath.Dir(friendGame), "WTF")
	if err := os.Rename(filepath.Join(fw, "Account", "300954433#1"), filepath.Join(fw, "Account", "999#1")); err != nil {
		t.Fatal(err)
	}
	testutil.Write(t, fw, map[string]string{
		"Config.wtf": "FRIEND_CONFIG",
		"Account/999#1/SavedVariables/Auctionator.lua": "FRIEND_AUCT",
	})
	t.Setenv("ARCHIVUM_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	cli(t, "add", friendGame)
	cli(t, "device", "set", "--name", "FRIEND-PC")
	cli(t, "backup")
	fc, err := config.Load(os.Getenv("ARCHIVUM_CONFIG"))
	if err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob(filepath.Join(fc.BackupDir, "forever", "*.tar.gz"))
	if len(files) != 1 {
		t.Fatalf("friend backups: %v", files)
	}
	shared := filepath.Join(t.TempDir(), "from-a-friend.tar.gz")
	b, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(shared, b, 0o644); err != nil {
		t.Fatal(err)
	}

	// My PC.
	game := testutil.Game(t)
	w := filepath.Join(filepath.Dir(game), "WTF")
	t.Setenv("ARCHIVUM_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	cli(t, "add", game)
	out := cli(t, "restore-friend", shared, "--dry-run")
	for _, want := range []string{"made on FRIEND-PC", "Account: their 999#1 -> your 300954433#1", "Auctionator.lua",
		"Config.wtf: yours is kept", "Dry run: nothing changed."} {
		if !strings.Contains(out, want) {
			t.Fatalf("plan lacks %q:\n%s", want, out)
		}
	}
	if err := run([]string{"restore-friend", shared}, io.Discard, strings.NewReader("n\n")); err == nil {
		t.Fatal("not confirmed but applied")
	}
	out = cli(t, "restore-friend", shared, "--yes")
	if !strings.Contains(out, "to go back: archivum restore undo") {
		t.Fatalf("restore-friend:\n%s", out)
	}
	read := func(rel string) string {
		b, _ := os.ReadFile(filepath.Join(w, filepath.FromSlash(rel)))
		return string(b)
	}
	if read("Account/300954433#1/SavedVariables/Auctionator.lua") != "FRIEND_AUCT" || read("Config.wtf") == "FRIEND_CONFIG" {
		t.Fatal("default friend restore took the wrong files")
	}
	cli(t, "restore-friend", shared, "--config", "--yes")
	if read("Config.wtf") != "FRIEND_CONFIG" {
		t.Fatal("--config did not take their Config.wtf")
	}
	if err := run([]string{"restore-friend", filepath.Join(t.TempDir(), "nope.tar.gz")}, io.Discard, strings.NewReader("")); err == nil {
		t.Fatal("missing file accepted")
	}
}
