package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ItemRaro/archivum/internal/i18n"
	"github.com/ItemRaro/archivum/internal/testutil"
	"github.com/ItemRaro/archivum/internal/wui"
)

// TestWailsBackend drives the methods the Wails page calls, without a
// webview: the same in-process CLI underneath.
func TestWailsBackend(t *testing.T) {
	t.Setenv("ARCHIVUM_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	exe := testutil.Game(t)
	cli(t, "add", exe)
	cli(t, "config", "language", "pt-BR")
	running := false
	a := wui.New(wui.Backend{Run: cliRun, LoadConfig: loadConfig, Version: "test",
		Running: func(string) (bool, int, bool) { return running, 4242, true }})

	boot := a.Init()
	if boot.Lang != i18n.PT || boot.Texts[i18n.EN]["details"] != "Details" || boot.Texts[i18n.PT]["details"] != "Detalhes" {
		t.Fatalf("Init: lang %q, texts %v", boot.Lang, boot.Texts[i18n.PT]["details"])
	}
	games, err := a.Games()
	if err != nil || len(games) != 1 || games[0].Backups != 0 || games[0].LastBackup != "" {
		t.Fatalf("Games = %+v, %v", games, err)
	}
	name := games[0].Name

	running = true
	if r := a.BackupNow(name, ""); !strings.Contains(r.Err, "4242") {
		t.Fatalf("backup while running: %+v", r)
	}
	running = false
	if r := a.BackupNow(name, "first"); r.Err != "" {
		t.Fatalf("backup: %+v", r)
	}
	items, err := a.Backups(name)
	if err != nil || len(items) != 1 || items[0].Note != "first" || items[0].Kind != "" {
		t.Fatalf("Backups = %+v, %v", items, err)
	}
	file := items[0].File

	wtfFile := filepath.Join(filepath.Dir(exe), "WTF", "Account", "ACC", "SavedVariables", "Test.lua")
	if err := os.MkdirAll(filepath.Dir(wtfFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(wtfFile, []byte("x = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	plan := a.Restore(name, file, true, true)
	if plan.Err != "" || !strings.Contains(plan.Out, "1 file(s) not in the backup will be removed") {
		t.Fatalf("restore plan: %+v", plan)
	}
	if _, err := os.Stat(wtfFile); err != nil {
		t.Fatal("dry run changed WTF")
	}
	if r := a.Restore(name, file, false, false); r.Err != "" {
		t.Fatalf("restore: %+v", r)
	}
	if _, err := os.Stat(wtfFile); !os.IsNotExist(err) {
		t.Fatal("restore kept a file the backup doesn't have")
	}
	if r := a.Restore(name, "../../etc/passwd", false, true); r.Err == "" {
		t.Fatal("restore accepted a path")
	}

	v, err := a.Addons(name, "")
	if err != nil || len(v.Backups) != 2 || v.Chosen != v.Backups[0].File || len(v.OK) != 2 {
		t.Fatalf("Addons = %+v, %v", v, err)
	}
	if v, err := a.Addons(name, file); err != nil || v.Chosen != file {
		t.Fatalf("Addons(%s) chose %q, %v", file, v.Chosen, err)
	}

	if r := a.SaveSettings(wui.Settings{BackupDir: "", Keep: 7, KeepAuto: 3}); r.Err != "" {
		t.Fatalf("save settings: %+v", r)
	}
	if s, _ := a.GetSettings(); s.Keep != 7 || s.KeepAuto != 3 {
		t.Fatalf("settings = %+v", s)
	}
	if r := a.SaveSettings(wui.Settings{Keep: 7, KeepAuto: 3}); r.Out != "Nada mudou." {
		t.Fatalf("unchanged settings: %+v", r)
	}
	if r := a.SaveSettings(wui.Settings{Keep: 7, KeepAuto: 3, RetentionDays: 30}); r.Err != "" {
		t.Fatalf("retention: %+v", r)
	}
	if r := a.SetTrashDays(14); r.Err != "" {
		t.Fatalf("trash days: %+v", r)
	}
	if s, _ := a.GetSettings(); s.RetentionDays != 30 || s.TrashDays != 14 {
		t.Fatalf("settings = %+v", s)
	}
	if r := a.SetTrashDays(-1); r.Err == "" {
		t.Fatal("negative trash days accepted")
	}
	if r := a.SaveSettings(wui.Settings{Keep: 7, KeepAuto: 3}); r.Err != "" {
		t.Fatalf("retention off: %+v", r)
	}
	if s, _ := a.GetSettings(); s.RetentionDays != 0 || s.TrashDays != 14 {
		t.Fatalf("settings after off = %+v", s)
	}
	sizes, err := a.Sizes()
	if err != nil || len(sizes) != 4 || sizes[0].Size == "0 B" {
		t.Fatalf("Sizes = %+v, %v", sizes, err)
	}

	if r := a.OpenURL("file:///etc/passwd"); r.Err == "" {
		t.Fatal("OpenURL accepted a non-CurseForge link")
	}
	if r := a.OpenURL("https://www.curseforge.com/projects/1"); r.Err != "" {
		t.Fatalf("OpenURL: %+v", r)
	}

	if r := a.Delete(name, file); r.Err != "" || !strings.Contains(r.Out, file) {
		t.Fatalf("delete: %+v", r)
	}
	if items, _ := a.Backups(name); len(items) != 1 || items[0].File == file {
		t.Fatalf("after delete: %+v", items)
	}

	d, err := a.Detect(filepath.Dir(filepath.Dir(exe)))
	if err != nil || len(d.Found) == 0 || d.Found[0].Registered != name {
		t.Fatalf("Detect = %+v, %v", d, err)
	}
	if r := a.SetLang("en"); r.Err != "" {
		t.Fatalf("SetLang: %+v", r)
	}
	if cfg, _ := loadConfig(); cfg.Language != i18n.EN {
		t.Fatalf("language not saved: %q", cfg.Language)
	}
	if r := a.Forget(name); r.Err != "" {
		t.Fatalf("forget: %+v", r)
	}
	if games, _ := a.Games(); len(games) != 0 {
		t.Fatalf("after forget: %+v", games)
	}
}

// TestWailsAddonInstall: preview writes nothing, install/uninstall refuse
// while the game runs, uninstall moves folders to the trash.
func TestWailsAddonInstall(t *testing.T) {
	t.Setenv("ARCHIVUM_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	exe := testutil.Game(t)
	cli(t, "add", exe)
	running := false
	a := wui.New(wui.Backend{Run: cliRun, LoadConfig: loadConfig, Version: "test",
		Running: func(string) (bool, int, bool) { return running, 4242, true }})
	games, err := a.Games()
	if err != nil || len(games) != 1 {
		t.Fatal(games, err)
	}
	name := games[0].Name
	dir := filepath.Join(filepath.Dir(exe), "Interface", "AddOns")
	z := writeZip(t, map[string]string{"Grid/Grid.toc": "## Title: Grid\n## Version: 7\n", "Grid/g.lua": "G=1"})

	if r := a.InstallZip(name, " ", true, "", false); r.Err == "" {
		t.Fatal("empty path accepted")
	}
	if r := a.InstallZip(name, z, true, "", false); r.Err != "" || !strings.Contains(r.Out, "Grid") || !strings.Contains(r.Out, "Dry run") {
		t.Fatalf("preview: %+v", r)
	}
	if _, err := os.Stat(filepath.Join(dir, "Grid")); !os.IsNotExist(err) {
		t.Fatal("preview installed")
	}
	// every addon process goes to the queue; with the game open it waits
	running = true
	if r := a.InstallZip(name, z, false, "", false); r.Err != "" || r.Queue != "waiting" || !strings.Contains(r.Out, "Queued") {
		t.Fatalf("install while running: %+v", r)
	}
	if _, err := os.Stat(filepath.Join(dir, "Grid")); !os.IsNotExist(err) {
		t.Fatal("installed while the game runs")
	}
	running = false
	if r := a.QueueRun(name); r.Err != "" || r.Queue != "started" {
		t.Fatalf("queue run: %+v", r)
	}
	if w := a.QueueWait(name, time.Minute); w.Err != "" || !strings.Contains(w.Out, "[1/1] Install Grid 7") || !strings.Contains(w.Out, "Installed: Grid") {
		t.Fatalf("queue log: %+v", w)
	}
	if _, err := os.Stat(filepath.Join(dir, "Grid", "g.lua")); err != nil {
		t.Fatal("not installed:", err)
	}
	// game closed: the queue starts right away
	z2 := writeZip(t, map[string]string{"Bag/Bag.toc": "## Title: Bag\n## Version: 2\n"})
	if r := a.InstallZip(name, z2, false, "", false); r.Err != "" || r.Queue != "started" {
		t.Fatalf("install: %+v", r)
	}
	if w := a.QueueWait(name, time.Minute); !strings.Contains(w.Out, "Installed: Bag") {
		t.Fatalf("queue log: %+v", w)
	}
	evil := writeZip(t, map[string]string{"Grid/Grid.toc": "x", "../evil/evil.toc": "x"})
	if r := a.InstallZip(name, evil, true, "", false); r.Err == "" {
		t.Fatalf("hostile zip accepted: %+v", r)
	}
	running = true
	if r := a.Uninstall(name, []string{"Grid"}, "Grid"); r.Err != "" || r.Queue != "waiting" {
		t.Fatalf("uninstall while running: %+v", r)
	}
	if _, err := os.Stat(filepath.Join(dir, "Grid")); err != nil {
		t.Fatal("uninstalled while the game runs")
	}
	running = false
	if r := a.QueueRun(name); r.Queue != "started" {
		t.Fatalf("queue run: %+v", r)
	}
	if w := a.QueueWait(name, time.Minute); w.Err != "" || !strings.Contains(w.Out, "Uninstall Grid") || !strings.Contains(w.Out, "archivum-trash") {
		t.Fatalf("uninstall: %+v", w)
	}
	if _, err := os.Stat(filepath.Join(dir, "Grid")); !os.IsNotExist(err) {
		t.Fatal("still installed")
	}
	st, err := a.QueueState(name)
	if err != nil || len(st.Items) != 0 || len(st.History) != 3 || st.History[0].Kind != "uninstall" || st.History[0].Trash == "" || st.Running {
		t.Fatalf("queue state: %+v %v", st, err)
	}
	if r := a.Uninstall(name, []string{"../WTF"}, ""); r.Err == "" {
		t.Fatal("uninstall accepted a path")
	}
}

// TestWailsAssets makes sure the page files are embedded.
func TestWailsAssets(t *testing.T) {
	for _, f := range []string{"index.html", "app.js", "style.css", "img/flag-br.svg", "img/flag-us.svg", "img/game.svg", "img/logo.svg"} {
		if b, err := fsRead(f); err != nil || len(b) == 0 {
			t.Errorf("asset %s: %v", f, err)
		}
	}
}

func fsRead(name string) ([]byte, error) { return fs.ReadFile(wui.Assets(), name) }

// TestWailsAddonQueue: the Queue page's methods (queue while "running",
// list, run refused while running, remove, run after exit).
func TestWailsAddonQueue(t *testing.T) {
	t.Setenv("ARCHIVUM_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	exe := testutil.Game(t)
	cli(t, "add", exe)
	running := true
	a := wui.New(wui.Backend{Run: cliRun, LoadConfig: loadConfig, Version: "test",
		Running: func(string) (bool, int, bool) { return running, 4242, true }})
	games, err := a.Games()
	if err != nil || len(games) != 1 {
		t.Fatal(games, err)
	}
	name := games[0].Name
	dir := filepath.Join(filepath.Dir(exe), "Interface", "AddOns")
	z1 := writeZip(t, map[string]string{"Grid/Grid.toc": "## Version: 7\n"})
	z2 := writeZip(t, map[string]string{"Bag/Bag.toc": "## Version: 1\n"})
	for _, z := range []string{z1, z2} {
		if r := a.QueueZip(name, z, "", false); r.Err != "" || !strings.Contains(r.Out, "Queued") {
			t.Fatalf("queue: %+v", r)
		}
	}
	q, err := a.Queue(name)
	if err != nil || len(q) != 2 || q[0].Folders[0] != "Grid" {
		t.Fatalf("list: %+v %v", q, err)
	}
	if r := a.QueueRun(name); !strings.Contains(r.Err, "4242") {
		t.Fatalf("run while running: %+v", r)
	}
	if r := a.QueueRemove([]string{q[1].ID}); r.Err != "" {
		t.Fatalf("remove: %+v", r)
	}
	running = false
	if r := a.QueueRun(name); r.Err != "" || r.Queue != "started" {
		t.Fatalf("run: %+v", r)
	}
	if w := a.QueueWait(name, time.Minute); !strings.Contains(w.Out, "installed 1, failed 0") {
		t.Fatalf("run log: %+v", w)
	}
	if _, err := os.Stat(filepath.Join(dir, "Grid", "Grid.toc")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "Bag")); !os.IsNotExist(err) {
		t.Fatal("removed item installed")
	}
	if q, _ := a.Queue(name); len(q) != 0 {
		t.Fatalf("left: %+v", q)
	}
}

// TestWailsAddonAlerts: the Addons tab dot is on when a game differs from
// its newest backup (missing or extra addons) or has queued installs; no
// backup yet = nothing to compare.
func TestWailsAddonAlerts(t *testing.T) {
	t.Setenv("ARCHIVUM_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	exe := testutil.Game(t)
	cli(t, "add", exe)
	running := false
	a := wui.New(wui.Backend{Run: cliRun, LoadConfig: loadConfig, Version: "test",
		Running: func(string) (bool, int, bool) { return running, 1, true }})
	games, _ := a.Games()
	name := games[0].Name
	check := func(what string, alert bool, want wui.GameAlerts) {
		t.Helper()
		m, err := a.AddonAlerts()
		if err != nil || m.Alert != alert || m.Games[name] != want {
			t.Fatalf("%s: %+v, %v (want alert %v, %+v)", what, m, err, alert, want)
		}
	}
	check("no backup yet", false, wui.GameAlerts{})
	if r := a.BackupNow(name, ""); r.Err != "" {
		t.Fatal(r.Err)
	}
	check("in sync", false, wui.GameAlerts{})

	addonsDir := filepath.Join(filepath.Dir(exe), "Interface", "AddOns")
	moved := filepath.Join(t.TempDir(), "Auctionator")
	if err := os.Rename(filepath.Join(addonsDir, "Auctionator"), moved); err != nil {
		t.Fatal(err)
	}
	check("one missing", true, wui.GameAlerts{Missing: 1})
	if err := os.Rename(moved, filepath.Join(addonsDir, "Auctionator")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(addonsDir, "Extra"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(addonsDir, "Extra", "Extra.toc"), []byte("## Title: Extra\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	check("one extra", true, wui.GameAlerts{Extra: 1})
	cli(t, "backup", "--force") // only AddOns changed: a plain backup says "unchanged"
	check("in sync again", false, wui.GameAlerts{})

	zip := writeZip(t, map[string]string{"Queued/Queued.toc": "## Version: 1\n"})
	running = true
	if r := a.QueueZip(name, zip, "", false); r.Err != "" {
		t.Fatalf("queue: %+v", r)
	}
	check("queued install", true, wui.GameAlerts{Queue: 1})
}
