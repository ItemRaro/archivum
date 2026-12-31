package backup

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ItemRaro/archivum/internal/addons"
	"github.com/ItemRaro/archivum/internal/archive"
	"github.com/ItemRaro/archivum/internal/config"
	"github.com/ItemRaro/archivum/internal/gameinstall"
	"github.com/ItemRaro/archivum/internal/testutil"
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
	acctAuct = "Account/123456789#1/SavedVariables/Auctionator.lua"
	acctBag  = "Account/123456789#1/SavedVariables/Baganator.lua"
	charAuct = "Account/123456789#1/91/Lylleen-Cappin/SavedVariables/Auctionator.lua"
	charEark = "Account/123456789#1/91/Eark-Delf/AddOns.txt"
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
		"classic_era_wtf_2026-11-26_173012Z_123456789-1_auto-prerestore.tar.gz": {Flavor: "classic_era", Time: time.Date(2026, 11, 26, 17, 30, 12, 0, time.UTC), Kind: KindPreRestore},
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
	if n, ok := ParseName(filepath.Base(e.Path)); !ok || n.Flavor != "forever" || n.Kind != KindManual || strings.Contains(e.Path, "123456789") {
		t.Fatalf("name %s", e.Path)
	}
	if len(m.Accounts) != 1 || m.Accounts[0] != "123456789#1" {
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
	write(t, s, "Account/123456789#1/stray.txt", "new file")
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
	if read(t, s, "Account/123456789#1/stray.txt") != "<missing>" {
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
	if read(t, s, acctAuct) != "BROKEN" || read(t, s, "Account/123456789#1/stray.txt") != "new file" {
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
	write(t, s, "Account/123456789#1/config-cache.wtf", "ACCOUNT_CVARS_V1")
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
	write(t, s, "Account/123456789#1/config-cache.wtf", "ACCOUNT_CVARS_BROKEN")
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
		"Account/123456789#1/config-cache.wtf": "ACCOUNT_CVARS_V1",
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
	write(t, s, "Account/123456789#1/91/Lylleen-Cappin/extra.txt", "x")
	write(t, s, charEark, "EARK CHANGED")
	write(t, s, acctAuct, "ACCOUNT CHANGED")

	if _, err := s.Restore(e, RestoreOptions{Char: "lylleen-cappin"}); err != nil {
		t.Fatal(err)
	}
	if read(t, s, charAuct) != "CHAR_AUCT_V1" || read(t, s, "Account/123456789#1/91/Lylleen-Cappin/extra.txt") != "<missing>" {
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

	res, err := s.Restore(e, RestoreOptions{Addons: []string{"Auctionator"}})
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
	if _, err := s.Restore(e, RestoreOptions{Addons: []string{"Auctionator"}, Char: "Lylleen-Cappin"}); err != nil {
		t.Fatal(err)
	}
	if read(t, s, charAuct) != "CHAR_AUCT_V1" || read(t, s, acctAuct) != "BROKEN" {
		t.Fatal("addon+char scope wrong")
	}
}

// The custom restore: several addons at once, a multi-folder addon comes
// back whole, the game config only with Conf (and never with NoConf).
func TestRestoreCustomAddons(t *testing.T) {
	s := newService(t)
	testutil.Write(t, s.Inst.AddOnsDir(), map[string]string{
		"EllesmereUI/EllesmereUI.toc":         "## Title: EllesmereUI\n## Author: Elle\n## Version: 2.0\n",
		"EllesmereUIChat/EllesmereUIChat.toc": "## Title: EUI Chat\n## Author: Elle\n## Version: 2.0\n",
	})
	const (
		elle = "Account/123456789#1/SavedVariables/EllesmereUI.lua"
		chat = "Account/123456789#1/91/Lylleen-Cappin/SavedVariables/EllesmereUIChat.lua"
		old  = "Account/123456789#1/SavedVariables/GoneAddon.lua"
		oldX = "Account/123456789#1/SavedVariables/GoneAddon_Extra.lua"
		aucX = "Account/123456789#1/SavedVariables/Auctionator_Old.lua"
	)
	write(t, s, elle, "ELLE_V1")
	write(t, s, chat, "CHAT_V1")
	write(t, s, old, "GONE_V1")
	write(t, s, oldX, "GONEX_V1")
	write(t, s, aucX, "AUCX_V1")
	e, _, err := s.Create(KindManual, "", false)
	if err != nil {
		t.Fatal(err)
	}

	list, _, err := AddonSettings(e.Path)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]AddonSetting{}
	var order []string
	for _, x := range list {
		got[x.Key] = x
		order = append(order, x.Key)
	}
	if x := got["EllesmereUI"]; x.Name != "EllesmereUI" || strings.Join(x.Folders, ",") != "EllesmereUI,EllesmereUIChat" || x.Files != 2 || x.Characters != 1 || !x.Listed {
		t.Fatalf("EllesmereUI entry = %+v", x)
	}
	if x := got["Auctionator"]; x.Name != "Auctionator" || x.Version != "354" || x.Files != 3 || strings.Join(x.Folders, ",") != "Auctionator,Auctionator_Old" || x.Characters != 1 {
		t.Fatalf("Auctionator entry = %+v", x)
	}
	if x := got["GoneAddon"]; x.Listed || x.Files != 2 || len(list) != 5 {
		t.Fatalf("unlisted entry = %+v", x)
	}
	if x := got[BlizzardKey]; len(x.Folders) != 2 || order[len(order)-1] != BlizzardKey {
		t.Fatalf("Blizzard entry = %+v, order %v", x, order)
	}

	dirty := func() {
		for _, r := range []string{elle, chat, old, oldX, aucX, acctAuct, charAuct, acctBag, "Config.wtf"} {
			write(t, s, r, "CHANGED")
		}
	}
	dirty()
	res, err := s.Restore(e, RestoreOptions{Addons: []string{"EllesmereUIChat", "auctionator"}})
	if err != nil {
		t.Fatal(err)
	}
	if res.Written != 5 || res.Removed != 0 || !strings.Contains(res.Scope, "EllesmereUI, Auctionator") {
		t.Fatalf("plan = %+v", res)
	}
	for r, want := range map[string]string{elle: "ELLE_V1", chat: "CHAT_V1", acctAuct: "AUCTIONATOR_V1", charAuct: "CHAR_AUCT_V1", aucX: "AUCX_V1",
		acctBag: "CHANGED", old: "CHANGED", "Config.wtf": "CHANGED"} {
		if g := read(t, s, r); g != want {
			t.Fatalf("%s = %q, want %q", r, g, want)
		}
	}

	dirty()
	if _, err := s.Restore(e, RestoreOptions{Addons: []string{"GoneAddon"}, Conf: true}); err != nil {
		t.Fatal(err)
	}
	if read(t, s, old) != "GONE_V1" || read(t, s, oldX) != "GONEX_V1" || !strings.Contains(read(t, s, "Config.wtf"), "graphicsQuality") || read(t, s, elle) != "CHANGED" {
		t.Fatal("Conf: game config not restored with the addon")
	}

	dirty()
	if _, err := s.Restore(e, RestoreOptions{Addons: []string{"GoneAddon"}, Conf: true, NoConf: true}); err != nil {
		t.Fatal(err)
	}
	if read(t, s, "Config.wtf") != "CHANGED" {
		t.Fatal("NoConf lost to Conf")
	}

	if _, err := s.Restore(e, RestoreOptions{Addons: []string{"Nope"}, DryRun: true}); err == nil || !strings.Contains(err.Error(), `"Nope"`) {
		t.Fatalf("unknown addon: %v", err)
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
	write(t, s, "Account/123456789#1/notes.md", "my notes")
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
	if read(t, s, "Account/123456789#1/notes.md") != "my notes" || read(t, s, "run.sh") != "#!/bin/sh" {
		t.Fatal("a full restore deleted files archivum doesn't manage")
	}
}

// An archive that carries other file types (edited by hand or by an
// attacker) restores only the game files and reports the rest.
func TestRestoreSkipsNonGameFilesFromArchive(t *testing.T) {
	s := newService(t)
	write(t, s, "Account/123456789#1/payload.exe", "MZ evil")
	data := []byte(`{"format":1,"flavor":"forever","kind":"manual"}`)
	evil := filepath.Join(s.Dir(), "forever_2026-11-26_150000Z.tar.gz")
	if err := archive.Create(evil, data, s.Inst.WTFDir(), "WTF", nil); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(s.Inst.WTFDir(), "Account", "123456789#1", "payload.exe")); err != nil {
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
	if len(res.Ignored) != 1 || res.Ignored[0] != "Account/123456789#1/payload.exe" {
		t.Fatalf("ignored %v", res.Ignored)
	}
	if read(t, s, "Account/123456789#1/payload.exe") != "<missing>" {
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
	if err := os.Symlink(elsewhere, filepath.Join(real, "Account", "123456789#1", "shared")); err != nil {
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
	if target, err := os.Readlink(filepath.Join(real, "Account", "123456789#1", "shared")); err != nil || target != elsewhere {
		t.Fatalf("inner link lost: %q %v", target, err)
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(real), ".archivum-*")); len(left) != 0 {
		t.Fatalf("staging left behind: %v", left)
	}
}
