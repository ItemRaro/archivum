package backup

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"shiva.ddns.net/aerona-bot/archivum/internal/addons"
	"shiva.ddns.net/aerona-bot/archivum/internal/archive"
	"shiva.ddns.net/aerona-bot/archivum/internal/config"
	"shiva.ddns.net/aerona-bot/archivum/internal/gameinstall"
	"shiva.ddns.net/aerona-bot/archivum/internal/testutil"
)

type clock struct{ t time.Time }

func (c *clock) now() time.Time { c.t = c.t.Add(time.Minute); return c.t }

func newService(t *testing.T) *Service {
	t.Helper()
	in, err := gameinstall.Detect(testutil.Game(t), "")
	if err != nil {
		t.Fatal(err)
	}
	cfg, _ := config.Load(filepath.Join(t.TempDir(), "config.json"))
	cfg.BackupDir = t.TempDir()
	c := &clock{t: time.Date(2026, 11, 26, 14, 0, 0, 0, time.UTC)}
	return &Service{Cfg: cfg, Inst: in, Version: "test", Now: c.now}
}

func read(t *testing.T, s *Service, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(s.Inst.WTFDir(), filepath.FromSlash(rel)))
	if err != nil {
		return "<missing>"
	}
	return string(b)
}

func write(t *testing.T, s *Service, rel, content string) {
	testutil.Write(t, s.Inst.WTFDir(), map[string]string{rel: content})
}

const (
	acctAuct = "Account/300954433#1/SavedVariables/Auctionator.lua"
	acctBag  = "Account/300954433#1/SavedVariables/Baganator.lua"
	charAuct = "Account/300954433#1/91/Lylleen-Cappin/SavedVariables/Auctionator.lua"
	charEark = "Account/300954433#1/91/Eark-Delf/AddOns.txt"
)

func TestNameRoundTrip(t *testing.T) {
	for want, n := range map[string]Name{
		"classic_era_2026-11-26_173012Z_auto-prerestore.tar.gz": {Flavor: "classic_era", Time: time.Date(2026, 11, 26, 17, 30, 12, 0, time.UTC), Kind: KindPreRestore},
		"forever_2026-11-27_090000Z.tar.gz":                     {Flavor: "forever", Time: time.Date(2026, 11, 27, 9, 0, 0, 0, time.UTC), Kind: KindManual},
	} {
		if s := n.String(); s != want {
			t.Fatalf("String() = %q, want %q", s, want)
		}
		if got, ok := ParseName(want); !ok || got != n {
			t.Fatalf("ParseName(%q) = %+v %v", want, got, ok)
		}
	}
	// Names written by 0.1.x keep working.
	legacy := map[string]Name{
		"forever_wtf_2026-11-26_173012Z_Aerona-1234.tar.gz":                     {Flavor: "forever", Time: time.Date(2026, 11, 26, 17, 30, 12, 0, time.UTC), Kind: KindManual},
		"classic_era_wtf_2026-11-26_173012Z_300954433-1_auto-prerestore.tar.gz": {Flavor: "classic_era", Time: time.Date(2026, 11, 26, 17, 30, 12, 0, time.UTC), Kind: KindPreRestore},
	}
	for s, want := range legacy {
		if got, ok := ParseName(s); !ok || got != want {
			t.Errorf("legacy %q = %+v %v", s, got, ok)
		}
	}
	for _, bad := range []string{"forever_config.tar", "forever_wtf_2026-11-26_173012Z_a_b.tar.gz", "x_wtf_2026-13-40_000000Z_a.tar.gz",
		"forever_2026-11-26_173012Z_extra.tar.gz", "_2026-11-26_173012Z.tar.gz", "Forever_2026-11-26_173012Z.tar.gz"} {
		if _, ok := ParseName(bad); ok {
			t.Errorf("%q parsed", bad)
		}
	}
}

func TestCreateWritesManifestAndSkipsUnchanged(t *testing.T) {
	s := newService(t)
	e, m, err := s.Create(KindManual, "first", false)
	if err != nil {
		t.Fatal(err)
	}
	if n, ok := ParseName(filepath.Base(e.Path)); !ok || n.Flavor != "forever" || n.Kind != KindManual || strings.Contains(e.Path, "300954433") {
		t.Fatalf("name %s", e.Path)
	}
	if len(m.Accounts) != 1 || m.Accounts[0] != "300954433#1" {
		t.Fatalf("account must still be recorded in the manifest: %v", m.Accounts)
	}
	if m.GameVersion != "1.60.1.71139" || len(m.Characters) != 2 || len(m.Addons) != 2 || m.Note != "first" {
		t.Fatalf("manifest %+v", m)
	}
	// addon list is also stored inside WTF so it travels with the config
	if read(t, s, "archivum/addons.json") == "<missing>" {
		t.Fatal("addons.json not written into WTF")
	}
	before := read(t, s, "archivum/addons.json")
	if _, err := s.RefreshAddonManifest(); err != nil || read(t, s, "archivum/addons.json") != before {
		t.Fatal("addons.json rewritten although the addon set did not change")
	}
	_, _, err = s.Create(KindManual, "", false)
	var u ErrUnchanged
	if !errors.As(err, &u) {
		t.Fatalf("want ErrUnchanged, got %v", err)
	}
	if _, _, err := s.Create(KindManual, "", true); err != nil {
		t.Fatal(err)
	}
	write(t, s, acctAuct, "changed")
	if _, _, err := s.Create(KindManual, "", false); err != nil {
		t.Fatal(err)
	}
	list, _ := s.List()
	if len(list) != 3 {
		t.Fatalf("want 3 backups, got %d", len(list))
	}
}

func TestFullRestoreAndUndo(t *testing.T) {
	s := newService(t)
	e, _, err := s.Create(KindManual, "", false)
	if err != nil {
		t.Fatal(err)
	}
	write(t, s, acctAuct, "BROKEN")
	write(t, s, "Account/300954433#1/stray.txt", "new file")
	if err := os.Remove(filepath.Join(s.Inst.WTFDir(), filepath.FromSlash(acctBag))); err != nil {
		t.Fatal(err)
	}

	plan, err := s.Restore(e, RestoreOptions{DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if plan.Removed != 1 || read(t, s, acctAuct) != "BROKEN" {
		t.Fatalf("dry run changed things or wrong plan: %+v", plan)
	}

	res, err := s.Restore(e, RestoreOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if read(t, s, acctAuct) != "AUCTIONATOR_V1" || read(t, s, acctBag) != "BAGANATOR_V1" {
		t.Fatal("content not restored")
	}
	if read(t, s, "Account/300954433#1/stray.txt") != "<missing>" {
		t.Fatal("stray file survived a full restore")
	}
	if res.PreRestore == nil {
		t.Fatal("no safety backup")
	}
	leftovers, _ := filepath.Glob(filepath.Join(s.Inst.FlavorDir(), ".archivum-*"))
	if len(leftovers) != 0 {
		t.Fatalf("staging dirs left behind: %v", leftovers)
	}

	undo, err := s.Resolve("undo")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Restore(undo, RestoreOptions{}); err != nil {
		t.Fatal(err)
	}
	if read(t, s, acctAuct) != "BROKEN" || read(t, s, "Account/300954433#1/stray.txt") != "new file" {
		t.Fatal("undo did not bring back the pre-restore state")
	}
}

// --no-conf: the PC keeps its own Config.wtf and gamepad files; everything
// that belongs to the player (account config-cache, addons, keybinds) is
// still restored.
func TestRestoreNoConf(t *testing.T) {
	s := newService(t)
	write(t, s, "GamePadConfig_Default.json", "PAD_FROM_BACKUP")
	write(t, s, "gamecontrollerdb.txt", "DB_FROM_BACKUP")
	write(t, s, "Account/300954433#1/config-cache.wtf", "ACCOUNT_CVARS_V1")
	e, _, err := s.Create(KindManual, "", false)
	if err != nil {
		t.Fatal(err)
	}
	// This PC: its own graphics and gamepad, no controller db, broken addon data.
	write(t, s, "Config.wtf", `SET graphicsQuality "9"`)
	write(t, s, "GamePadConfig_Default.json", "PAD_THIS_PC")
	if err := os.Remove(filepath.Join(s.Inst.WTFDir(), "gamecontrollerdb.txt")); err != nil {
		t.Fatal(err)
	}
	write(t, s, "Account/300954433#1/config-cache.wtf", "ACCOUNT_CVARS_BROKEN")
	write(t, s, acctAuct, "BROKEN")

	plan, err := s.Restore(e, RestoreOptions{NoConf: true, DryRun: true})
	if err != nil || plan.Removed != 0 || !strings.Contains(plan.Scope, "keeping this PC's game config") {
		t.Fatalf("plan %+v err %v", plan, err)
	}
	if _, err := s.Restore(e, RestoreOptions{NoConf: true}); err != nil {
		t.Fatal(err)
	}
	for rel, want := range map[string]string{
		"Config.wtf":                           `SET graphicsQuality "9"`,
		"GamePadConfig_Default.json":           "PAD_THIS_PC",
		"gamecontrollerdb.txt":                 "<missing>",
		"Account/300954433#1/config-cache.wtf": "ACCOUNT_CVARS_V1",
		acctAuct:                               "AUCTIONATOR_V1",
	} {
		if got := read(t, s, rel); got != want {
			t.Errorf("%s = %q, want %q", rel, got, want)
		}
	}
	// Without the flag the backup's machine config comes back too.
	if _, err := s.Restore(e, RestoreOptions{}); err != nil {
		t.Fatal(err)
	}
	if read(t, s, "GamePadConfig_Default.json") != "PAD_FROM_BACKUP" || read(t, s, "gamecontrollerdb.txt") != "DB_FROM_BACKUP" {
		t.Fatal("full restore did not bring back the machine config")
	}
}

func TestRestoreOneCharacter(t *testing.T) {
	s := newService(t)
	e, _, _ := s.Create(KindManual, "", false)
	write(t, s, charAuct, "BROKEN")
	write(t, s, "Account/300954433#1/91/Lylleen-Cappin/extra.txt", "x")
	write(t, s, charEark, "EARK CHANGED")
	write(t, s, acctAuct, "ACCOUNT CHANGED")

	if _, err := s.Restore(e, RestoreOptions{Char: "lylleen-cappin"}); err != nil {
		t.Fatal(err)
	}
	if read(t, s, charAuct) != "CHAR_AUCT_V1" || read(t, s, "Account/300954433#1/91/Lylleen-Cappin/extra.txt") != "<missing>" {
		t.Fatal("character not restored cleanly")
	}
	if read(t, s, charEark) != "EARK CHANGED" || read(t, s, acctAuct) != "ACCOUNT CHANGED" {
		t.Fatal("restore touched files outside the character")
	}
	if _, err := s.Restore(e, RestoreOptions{Char: "Nobody"}); err == nil {
		t.Fatal("unknown character accepted")
	}
}

func TestRestoreOneAddon(t *testing.T) {
	s := newService(t)
	e, _, _ := s.Create(KindManual, "", false)
	write(t, s, acctAuct, "BROKEN")
	write(t, s, charAuct, "BROKEN")
	write(t, s, acctBag, "BAG CHANGED")

	res, err := s.Restore(e, RestoreOptions{Addon: "Auctionator"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Written != 2 || read(t, s, acctAuct) != "AUCTIONATOR_V1" || read(t, s, charAuct) != "CHAR_AUCT_V1" {
		t.Fatalf("addon not restored: %+v", res)
	}
	if read(t, s, acctBag) != "BAG CHANGED" {
		t.Fatal("other addon touched")
	}

	write(t, s, acctAuct, "BROKEN")
	write(t, s, charAuct, "BROKEN")
	if _, err := s.Restore(e, RestoreOptions{Addon: "Auctionator", Char: "Lylleen-Cappin"}); err != nil {
		t.Fatal(err)
	}
	if read(t, s, charAuct) != "CHAR_AUCT_V1" || read(t, s, acctAuct) != "BROKEN" {
		t.Fatal("addon+char scope wrong")
	}
}

// The plan (so also --dry-run) reports addons the backup expects that are
// missing or older than when the backup was made.
func TestRestoreReportsAddonChanges(t *testing.T) {
	s := newService(t)
	e, _, _ := s.Create(KindManual, "", false)
	if err := os.RemoveAll(filepath.Join(s.Inst.AddOnsDir(), "Baganator")); err != nil {
		t.Fatal(err)
	}
	testutil.Write(t, s.Inst.AddOnsDir(), map[string]string{
		"Auctionator/Auctionator.toc": "## Title: Auctionator\n## Version: 353\n## X-Curse-Project-ID: 21500\n",
	})
	res, err := s.Restore(e, RestoreOptions{DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.AddonChanges) != 2 {
		t.Fatalf("changes = %+v", res.AddonChanges)
	}
	miss, old := res.AddonChanges[0], res.AddonChanges[1]
	if miss.Status != addons.Missing || miss.Expected.Folder != "Baganator" {
		t.Errorf("missing = %+v", miss)
	}
	if old.Status != addons.Outdated || old.Expected.Version != "354" || old.Installed.Version != "353" {
		t.Errorf("outdated = %+v", old)
	}
}

func TestRestoreRefusesOtherFlavor(t *testing.T) {
	s := newService(t)
	e, _, _ := s.Create(KindManual, "", false)
	s.Inst.Flavor = "retail"
	if _, err := s.Restore(e, RestoreOptions{}); err == nil {
		t.Fatal("cross-flavor restore accepted without --force")
	}
}

func TestResolveAndPrune(t *testing.T) {
	s := newService(t)
	for i := 0; i < 5; i++ {
		write(t, s, acctAuct, string(rune('a'+i)))
		if _, _, err := s.Create(KindManual, "", false); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 3; i++ {
		write(t, s, acctAuct, string(rune('x'+i)))
		if _, _, err := s.Create(KindPreRestore, "", false); err != nil {
			t.Fatal(err)
		}
	}
	list, _ := s.List()
	latest, err := s.Resolve("latest")
	if err != nil || latest.Name.Kind != KindManual || latest.Path != list[4].Path {
		t.Fatalf("latest = %+v %v", latest, err)
	}
	first, _ := s.Resolve("1")
	if first.Path != list[len(list)-1].Path {
		t.Fatal("#1 should be the newest of any kind")
	}
	if _, err := s.Resolve("99"); err == nil {
		t.Fatal("out of range accepted")
	}
	byName, err := s.Resolve(filepath.Base(list[0].Path))
	if err != nil || byName.Path != list[0].Path {
		t.Fatalf("by name: %v", err)
	}

	drop, err := s.Prune(Retention{KeepManual: 2, KeepAuto: 1}, false)
	if err != nil || len(drop) != 5 {
		t.Fatalf("dropped %d %v", len(drop), err)
	}
	list, _ = s.List()
	if len(list) != 3 {
		t.Fatalf("left %d", len(list))
	}
}

// Files of other types are never backed up and never deleted by a restore.
func TestNonGameFilesStayOutAndInPlace(t *testing.T) {
	s := newService(t)
	write(t, s, "Account/300954433#1/notes.md", "my notes")
	write(t, s, "run.sh", "#!/bin/sh")
	e, m, err := s.Create(KindManual, "", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Ignored) != 2 {
		t.Fatalf("ignored %v", m.Ignored)
	}
	files, err := archive.List(e.Path)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if strings.HasSuffix(f.Name, ".md") || strings.HasSuffix(f.Name, ".sh") {
			t.Fatalf("%s was backed up", f.Name)
		}
	}
	plan, err := s.Restore(e, RestoreOptions{DryRun: true})
	if err != nil || plan.Removed != 0 {
		t.Fatalf("plan %+v err %v", plan, err)
	}
	if _, err := s.Restore(e, RestoreOptions{}); err != nil {
		t.Fatal(err)
	}
	if read(t, s, "Account/300954433#1/notes.md") != "my notes" || read(t, s, "run.sh") != "#!/bin/sh" {
		t.Fatal("a full restore deleted files archivum doesn't manage")
	}
}

// An archive that carries other file types (edited by hand or by an
// attacker) restores only the game files and reports the rest.
func TestRestoreSkipsNonGameFilesFromArchive(t *testing.T) {
	s := newService(t)
	write(t, s, "Account/300954433#1/payload.exe", "MZ evil")
	data := []byte(`{"format":1,"flavor":"forever","kind":"manual"}`)
	evil := filepath.Join(s.Dir(), "forever_2026-11-26_150000Z.tar.gz")
	if err := archive.Create(evil, data, s.Inst.WTFDir(), "WTF", nil); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(s.Inst.WTFDir(), "Account", "300954433#1", "payload.exe")); err != nil {
		t.Fatal(err)
	}
	e, err := s.Resolve(evil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := s.Restore(e, RestoreOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Ignored) != 1 || res.Ignored[0] != "Account/300954433#1/payload.exe" {
		t.Fatalf("ignored %v", res.Ignored)
	}
	if read(t, s, "Account/300954433#1/payload.exe") != "<missing>" {
		t.Fatal("non-game file was restored")
	}
	if read(t, s, acctAuct) != "AUCTIONATOR_V1" {
		t.Fatal("game files not restored")
	}
}

// A symlinked WTF (shared between installs) is backed up through the link,
// and a restore replaces the real folder while keeping the link and any
// links inside it.
func TestSymlinkedWTF(t *testing.T) {
	s := newService(t)
	wtfDir := s.Inst.WTFDir()
	real := filepath.Join(t.TempDir(), "shared-WTF")
	if err := os.Rename(wtfDir, real); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, wtfDir); err != nil {
		t.Fatal(err)
	}
	elsewhere := t.TempDir()
	if err := os.Symlink(elsewhere, filepath.Join(real, "Account", "300954433#1", "shared")); err != nil {
		t.Fatal(err)
	}
	e, m, err := s.Create(KindManual, "", false)
	if err != nil {
		t.Fatal(err)
	}
	if m.Files < 9 {
		t.Fatalf("backup through the link has only %d files", m.Files)
	}
	write(t, s, acctAuct, "BROKEN")
	if _, err := s.Restore(e, RestoreOptions{}); err != nil {
		t.Fatal(err)
	}
	if st, err := os.Lstat(wtfDir); err != nil || st.Mode()&os.ModeSymlink == 0 {
		t.Fatal("the WTF symlink was replaced by a folder")
	}
	if read(t, s, acctAuct) != "AUCTIONATOR_V1" {
		t.Fatal("not restored")
	}
	if target, err := os.Readlink(filepath.Join(real, "Account", "300954433#1", "shared")); err != nil || target != elsewhere {
		t.Fatalf("inner link lost: %q %v", target, err)
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(real), ".archivum-*")); len(left) != 0 {
		t.Fatalf("staging left behind: %v", left)
	}
}
