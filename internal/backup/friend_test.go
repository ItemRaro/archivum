package backup

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"shiva.ddns.net/aerona-bot/archivum/internal/wtf"
)

// friendBackup makes a backup on another install whose account folder is
// "999#1" (a friend's Battle.net account) and returns its file.
func friendBackup(t *testing.T) string {
	t.Helper()
	f := newService(t)
	w := f.Inst.WTFDir()
	if err := os.Rename(filepath.Join(w, "Account", "300954433#1"), filepath.Join(w, "Account", "999#1")); err != nil {
		t.Fatal(err)
	}
	write(t, f, "Config.wtf", "FRIEND_CONFIG")
	write(t, f, "Account/999#1/SavedVariables/Auctionator.lua", "FRIEND_AUCT")
	write(t, f, "Account/999#1/SavedVariables/Details.lua", "FRIEND_DETAILS")
	write(t, f, "Account/999#1/bindings-cache.wtf", "FRIEND_BIND")
	write(t, f, "Account/999#1/91/Lylleen-Cappin/SavedVariables/Auctionator.lua", "FRIEND_CHAR")
	write(t, f, "Account/999#1/91/Nobody-Here/AddOns.txt", "FRIEND_NOBODY")
	e, _, err := f.Create(KindManual, "friend", false)
	if err != nil {
		t.Fatal(err)
	}
	return e.Path
}

func TestRestoreFriend(t *testing.T) {
	file := friendBackup(t)
	s := newService(t)
	write(t, s, "Account/300954433#1/SavedVariables/Mine.lua", "MINE")
	before := map[string]string{}
	for _, rel := range []string{"Config.wtf", acctAuct, acctBag, charAuct, charEark,
		"Account/300954433#1/bindings-cache.wtf", "Account/300954433#1/SavedVariables/Mine.lua"} {
		before[rel] = read(t, s, rel)
	}

	// Plan: only the account-wide addon settings, mapped onto my account.
	plan, err := s.RestoreFriend(file, FriendOptions{DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	want := "Account/300954433#1/SavedVariables/Auctionator.lua Account/300954433#1/SavedVariables/Baganator.lua Account/300954433#1/SavedVariables/Details.lua"
	if got := strings.Join(plan.Files, " "); got != want || plan.From != "999#1" || plan.To != "300954433#1" || plan.Config {
		t.Fatalf("plan = %+v", plan)
	}
	if read(t, s, acctAuct) != before[acctAuct] {
		t.Fatal("dry run wrote")
	}

	res, err := s.RestoreFriend(file, FriendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if res.PreRestore == nil {
		t.Fatal("no safety backup")
	}
	if read(t, s, acctAuct) != "FRIEND_AUCT" || read(t, s, "Account/300954433#1/SavedVariables/Details.lua") != "FRIEND_DETAILS" {
		t.Fatal("friend's addon settings not applied")
	}
	for _, rel := range []string{"Config.wtf", charAuct, charEark, "Account/300954433#1/bindings-cache.wtf", "Account/300954433#1/SavedVariables/Mine.lua"} {
		if read(t, s, rel) != before[rel] {
			t.Fatalf("%s changed by the default friend restore: %q", rel, read(t, s, rel))
		}
	}
	if _, err := os.Stat(filepath.Join(s.Inst.WTFDir(), "Account", "999#1")); !os.IsNotExist(err) {
		t.Fatal("the friend's account folder was created here")
	}

	// Asked for: Config.wtf + matching characters only.
	res, err = s.RestoreFriend(file, FriendOptions{Config: true, Characters: true})
	if err != nil {
		t.Fatal(err)
	}
	if read(t, s, "Config.wtf") != "FRIEND_CONFIG" || read(t, s, charAuct) != "FRIEND_CHAR" || read(t, s, charEark) != before[charEark] {
		t.Fatal("config / character not applied as asked")
	}
	if strings.Join(res.Characters, ",") != "91/Eark-Delf,91/Lylleen-Cappin" || strings.Join(res.NoMatch, ",") != "91/Nobody-Here" {
		t.Fatalf("characters = %v, no match = %v", res.Characters, res.NoMatch)
	}
	chars, _ := wtf.Characters(s.Inst.WTFDir())
	for _, c := range chars {
		if c.Name == "Nobody-Here" {
			t.Fatal("a character that isn't here was created")
		}
	}

	// Undo = the state before the last friend restore.
	undo, err := s.Resolve("undo")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Restore(undo, RestoreOptions{}); err != nil {
		t.Fatal(err)
	}
	if read(t, s, "Config.wtf") != before["Config.wtf"] || read(t, s, charAuct) != before[charAuct] || read(t, s, acctAuct) != "FRIEND_AUCT" {
		t.Fatal("undo did not go back to the state before the second friend restore")
	}

	// Account choices.
	if _, err := s.RestoreFriend(file, FriendOptions{From: "nope", DryRun: true}); err == nil || !strings.Contains(err.Error(), "999#1") {
		t.Fatalf("unknown --from: %v", err)
	}
	write(t, s, "Account/111#2/SavedVariables/X.lua", "x")
	if _, err := s.RestoreFriend(file, FriendOptions{DryRun: true}); err == nil || !strings.Contains(err.Error(), "more than one") {
		t.Fatalf("two accounts here without a choice: %v", err)
	}
	if plan, err := s.RestoreFriend(file, FriendOptions{To: "111#2", DryRun: true}); err != nil || plan.To != "111#2" {
		t.Fatalf("--account: %+v %v", plan, err)
	}
}
