// Command archivum is a World of Warcraft addon & configuration manager.
package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ItemRaro/archivum/internal/addons"
	"github.com/ItemRaro/archivum/internal/autosync"
	"github.com/ItemRaro/archivum/internal/backup"
	"github.com/ItemRaro/archivum/internal/cloudsync"
	"github.com/ItemRaro/archivum/internal/config"
	"github.com/ItemRaro/archivum/internal/gameinstall"
	"github.com/ItemRaro/archivum/internal/i18n"
	"github.com/ItemRaro/archivum/internal/proc"
	"github.com/ItemRaro/archivum/internal/urihandler"
	"github.com/ItemRaro/archivum/internal/wtf"
	"github.com/ItemRaro/archivum/internal/wui"
)

// version is set at build time with -ldflags "-X main.version=..."
var version = "dev"

const usage = `archivum - the WoW Addon & Config Manager

Usage:
  archivum                            open the desktop window (same as: archivum gui)
  archivum add <path/to/Wow.exe> [--name N] [--flavor F] [--battletag Name#1234]
  archivum games                      list registered games
  archivum forget <name>              unregister a game (files untouched)

  archivum backup  [-g game] [--note "text"] [--force] [--exit]
  archivum list    [-g game]          backups, newest first (numbered)
  archivum show    [-g game] <ref>    details of one backup
  archivum restore [-g game] <ref> [--char Name] [--addon Name[,Name...] [--conf]]
                   [--no-conf] [--dry-run] [--yes]
  archivum restore [-g game] <ref> --list-addons [--json]
                                      the addons whose settings the backup
                                      has (custom restore: pick with --addon;
                                      --conf also brings back its Config.wtf)
  archivum restore-friend [-g game] <file> [--config] [--characters]
                   [--account ACCT] [--from ACCT] [--dry-run] [--yes]
                                      a friend's backup file: by default only
                                      the account-wide addon settings, mapped
                                      onto your account folder
  archivum export  [-g game] <ref> <file or folder> [--force]
                                      save a copy of a backup elsewhere (e.g.
                                      to send it to a friend)
  archivum prune   [-g game] [--keep N] [--keep-auto N] [--days D] [--dry-run]
                                      --days D: keep backups D days; the keep
                                      counts become the minimum kept

  archivum status  [-g game]          paths, last backup, addon drift
  archivum addons  [-g game] [--compare latest|N|file]
                                      installed addons (from .toc files), or
                                      what a backup's addons need here
  archivum addons install   [-g game] <file.zip | link> [--yes] [--dry-run] [--queue]
                                      link = CurseForge download link
                                      (.../api/v1/mods/<id>/files/<id>/download)
                                      or a forgecdn.net file link
  archivum addons download  <link>    download only; prints the local zip path
  archivum addons uninstall [-g game] <folder>... [--yes]
  archivum addons queue     [-g game] [--remove <id>...] [--run]
                                      replaced/uninstalled folders are moved to
                                      Interface/archivum-trash (emptied only
                                      with config trash-days)
  archivum addons outdated  [-g game] [--json] [--refresh] [--offline]
                                      newest CurseForge release for this game
                                      version of each addon (cached 6 hours)
  archivum addons update    [-g game] <name|folder>... | --all [--yes] [--no-compare]
                                      download + install it (queued while the
                                      game runs); --no-compare: older backups
                                      take the updated folders as expected
  archivum addons link      [-g game] <folder|name> <CurseForge project id|link>
  archivum addons link      [-g game] --remove <folder|name>
                                      for addons whose .toc has no project id
  archivum config  [copy-dir <path>|off | keep <N> | keep-auto <N> | language en|pt-BR|auto |
                    retention-days <N>|off | trash-days <N>|off | ...]
                                      backups live in a fixed folder; the copy
                                      folder gets a copy of each new backup
  archivum copies  [-g game] [push | import]
                                      compare / fill the copy folder, or import
                                      backups found only there (never restores)
  archivum launcher [-g game] [--set "command" | --auto] [--start]
                                      the command that opens Battle.net (Lutris
                                      on Linux, Battle.net.exe on Windows)

  archivum remote  [show | set folder <path> | set cloud | off]
                                      sync remote (synced folder, or the
                                      signed-in archivum-cloudsync account)
  archivum push    [-g game] [ref]    upload a manual backup (default: latest)
  archivum pull    [-g game] [latest|N|file]   download a remote backup
                                      (never restores; see docs/sync.md)
  archivum sync    [-g game] [--keep local|remote] [--yes]
                                      push or pull, whichever side changed
  archivum sync    [-g game] --background
                                      push new backups, download new remote
                                      ones, never restore (tray timer)

  archivum cloud   [status]           archivum-cloudsync account
  archivum cloud   signup|login <username> [--server URL]
                   [--email E] [--invite CODE]   password: one line on stdin
                                      signing in makes the account the sync
                                      target and syncs the settings once;
                                      the session is named after this PC
                                      (archivum device set --name)
  archivum cloud   use | logout | devices [--remove ID]
  archivum device  [show | --json | set [--name N] [--comment C] | forget <id>]
                                      this PC's sync identity (random id made
                                      once; backups carry it) and, with
                                      Cloudsync, the account's PCs
  archivum settings [show | push | sync | pull [--as <device id>]]
                                      settings in the Cloudsync account (sync =
                                      the sign-in step; the window pushes on Quit)
                                      (shared prefs + each PC's games and
                                      copy folder); --as = this PC is
                                      that PC (after a reinstall)
  archivum curseforge-links [status | on | off]
                                      open curseforge:// links (the site's
                                      Install button) in archivum; off gives
                                      them back to the previous handler
  archivum update  [check] [--json] | install
                                      new archivum release? install = download
                                      it from the update server, check size +
                                      SHA-256, replace this binary
  archivum version

<ref> is: latest (newest manual backup), undo (state before the last
restore), a number from "archivum list" (1 = newest), or a file name/path.

-g can be omitted when only one game is registered.
`

func main() {
	args := os.Args[1:]
	if len(args) == 0 || (len(args) == 1 && (args[0] == "gui" || args[0] == "--tray")) {
		cleanupUpdate()
		runGUI(len(args) == 1 && args[0] == "--tray", "")
		return
	}
	// One of the tray app's own notices (wui.RunNotice): JSON on stdin.
	if len(args) == 1 && args[0] == wui.NoticeArg {
		runNotice()
		return
	}
	// Relaunched by the window after an in-app update: wait for the old
	// archivum to close, then open (see relaunch).
	if pid, hidden, ok := parseRestart(args); ok {
		waitGone(pid)
		cleanupUpdate()
		runGUI(hidden, "")
		return
	}
	// A curseforge:// link handed over by the desktop (see
	// `archivum curseforge-links`): the window (or the running one) takes it.
	if len(args) == 2 && args[0] == urihandler.OpenArg {
		runGUI(false, args[1])
		return
	}
	attachConsole()
	if err := run(args, os.Stdout, os.Stdin); err != nil {
		fmt.Fprintln(os.Stderr, "archivum:", err)
		os.Exit(1)
	}
}

type app struct {
	cfg  *config.Config
	out  io.Writer
	in   io.Reader
	werr error
}

func run(args []string, out io.Writer, in io.Reader) error {
	a := &app{out: out, in: in}
	err := a.dispatch(args)
	if err == nil {
		err = a.werr // e.g. stdout closed (broken pipe)
	}
	return err
}

func (a *app) dispatch(args []string) error {
	if len(args) == 0 {
		a.print(usage)
		return nil
	}
	cmd, rest := args[0], args[1:]
	switch cmd {
	case "help", "-h", "--help":
		a.print(usage)
		return nil
	case "version", "--version":
		a.println("archivum", version)
		return nil
	case "update":
		return a.update(rest)
	}
	p, err := config.DefaultPath()
	if err != nil {
		return err
	}
	if a.cfg, err = config.Load(p); err != nil {
		return err
	}
	if err := a.migrateBackupDir(); err != nil {
		return err
	}
	switch cmd {
	case "copies":
		return a.copies(rest)
	case "add":
		return a.add(rest)
	case "games":
		return a.games(rest)
	case "forget":
		return a.forget(rest)
	case "backup":
		// backups carry this install's device id (made + saved once)
		if _, err := a.origin(); err != nil {
			return err
		}
		return a.backup(rest)
	case "list", "ls":
		return a.list(rest)
	case "show":
		return a.show(rest)
	case "restore":
		if _, err := a.origin(); err != nil { // the undo backup carries it too
			return err
		}
		return a.restore(rest)
	case "restore-friend":
		if _, err := a.origin(); err != nil { // the undo backup carries it too
			return err
		}
		return a.restoreFriend(rest)
	case "export":
		return a.exportBackup(rest)
	case "prune":
		return a.prune(rest)
	case "status":
		return a.status(rest)
	case "addons":
		return a.addons(rest)
	case "config":
		return a.config(rest)
	case "remote":
		return a.remote(rest)
	case "push":
		return a.push(rest)
	case "pull":
		return a.pull(rest)
	case "sync":
		return a.syncCmd(rest)
	case "launcher":
		return a.launcher(rest)
	case "cloud":
		return a.cloud(rest)
	case "device":
		return a.device(rest)
	case "settings":
		return a.settings(rest)
	case "curseforge-links":
		return a.curseforgeLinks(rest)
	}
	return fmt.Errorf("unknown command %q (see: archivum help)", cmd)
}

// Output helpers keep the first write error; run() reports it.
func (a *app) printf(format string, v ...any) {
	if a.werr == nil {
		_, a.werr = fmt.Fprintf(a.out, format, v...)
	}
}

func (a *app) println(v ...any) {
	if a.werr == nil {
		_, a.werr = fmt.Fprintln(a.out, v...)
	}
}

func (a *app) print(v ...any) {
	if a.werr == nil {
		_, a.werr = fmt.Fprint(a.out, v...)
	}
}

// printList prints up to limit items indented, then how many were left out.
func (a *app) printList(items []string, limit int) {
	for i, it := range items {
		if i == limit {
			a.printf("    ... and %d more\n", len(items)-limit)
			return
		}
		a.printf("    %s\n", it)
	}
}

// parse lets flags appear before or after positional arguments.
func parse(fs *flag.FlagSet, args []string) ([]string, error) {
	fs.SetOutput(io.Discard)
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, fmt.Errorf("%s: %w", fs.Name(), err)
		}
		args = fs.Args()
		if len(args) == 0 {
			return pos, nil
		}
		pos = append(pos, args[0])
		args = args[1:]
	}
}

func (a *app) service(game string) (*backup.Service, error) {
	inst, err := a.cfg.Find(game)
	if err != nil {
		return nil, err
	}
	return &backup.Service{Cfg: a.cfg, Inst: inst, Version: version}, nil
}

func (a *app) add(args []string) error {
	fs := flag.NewFlagSet("add", flag.ContinueOnError)
	name := fs.String("name", "", "local name for this game (default: flavor)")
	flavor := fs.String("flavor", "", "override detected flavor")
	tag := fs.String("battletag", "", "BattleTag shown in `archivum games` and stored in backups, e.g. Name#1234")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return errors.New("usage: archivum add <path/to/Wow.exe>")
	}
	inst, err := gameinstall.Detect(pos[0], *flavor)
	if err != nil {
		return err
	}
	if *name != "" {
		inst.Name = *name
	}
	inst.BattleTag = *tag
	for _, other := range a.cfg.Installs {
		if other.Name == inst.Name {
			if *tag == "" {
				inst.BattleTag = other.BattleTag // re-adding keeps the label
			}
			inst.Launcher = other.Launcher // and the launcher command
		}
		if other.Name != inst.Name && other.Flavor == inst.Flavor {
			return fmt.Errorf("flavor %q is already registered as %q; backups are shared per flavor, use: archivum forget %s", inst.Flavor, other.Name, other.Name)
		}
	}
	a.cfg.Upsert(inst)
	if err := a.cfg.Save(); err != nil {
		return err
	}
	a.printf("Registered %q\n  flavor:  %s", inst.Name, inst.Flavor)
	if inst.Product != "" {
		a.printf(" (product %s, build %s)", inst.Product, inst.Version)
	}
	a.printf("\n  WTF:     %s\n  AddOns:  %s\n  backups: %s\n", inst.WTFDir(), inst.AddOnsDir(),
		filepath.Join(a.cfg.BackupDir, inst.Flavor))
	if _, err := os.Stat(inst.WTFDir()); err != nil {
		a.println("  note: no WTF folder yet; start the game once before backing up")
	}
	return nil
}

func (a *app) games([]string) error {
	if len(a.cfg.Installs) == 0 {
		a.println("No games registered. Run: archivum add <path/to/Wow.exe>")
		return nil
	}
	t := table{{"NAME", "FLAVOR", "BUILD", "BATTLETAG", "EXE"}}
	for _, in := range a.cfg.Installs {
		t = append(t, []string{in.Name, in.Flavor, dash(in.Version), dash(in.BattleTag), in.Exe})
	}
	a.printTable(t)
	return nil
}

func (a *app) forget(args []string) error {
	if len(args) != 1 {
		return errors.New("usage: archivum forget <name>")
	}
	if !a.cfg.Remove(args[0]) {
		return fmt.Errorf("no game named %q", args[0])
	}
	if err := a.cfg.Save(); err != nil {
		return err
	}
	a.printf("Forgot %q (game files and backups were not touched)\n", args[0])
	return nil
}

func (a *app) backup(args []string) error {
	fs := flag.NewFlagSet("backup", flag.ContinueOnError)
	game := fs.String("g", "", "game name")
	note := fs.String("note", "", "note stored with the backup")
	force := fs.Bool("force", false, "back up even if nothing changed")
	exit := fs.Bool("exit", false, "game-exit backup (automatic kind; refused while the game runs)")
	if _, err := parse(fs, args); err != nil {
		return err
	}
	s, err := a.service(*game)
	if err != nil {
		return err
	}
	kind := backup.KindManual
	// Game running = game performance first (Marcus' rule): no backup at
	// all. A backup also writes WTF/archivum/addons.json, and WoW only
	// saves addon settings on logout or /reload anyway.
	if running, pid, _ := proc.Running(s.Inst.Exe); running {
		if *exit {
			return fmt.Errorf("the game is still running (pid %d): no game-exit backup", pid)
		}
		return fmt.Errorf("the game is running (pid %d): no backups while you play. Quit the game first "+
			"(the tray app backs up by itself when the game closes)", pid)
	}
	if *exit {
		kind = backup.KindExit
	}
	e, m, err := s.Create(kind, *note, *force)
	var unchanged backup.ErrUnchanged
	if errors.As(err, &unchanged) {
		a.printf("Nothing changed since the last backup (%s). Use --force to save another copy.\n",
			filepath.Base(unchanged.Existing.Path))
		a.remoteNotice(s)
		return nil
	}
	if err != nil {
		return err
	}
	st, _ := os.Stat(e.Path)
	a.printf("Saved %s\n  %d files, %d characters, %d addons, %s\n", e.Path, m.Files,
		len(m.Characters), len(m.Addons), size(st))
	if len(m.Ignored) > 0 {
		a.printf("  left out %d file(s) that aren't WoW config files:\n", len(m.Ignored))
		a.printList(m.Ignored, 10)
	}
	if dropped, err := s.Prune(a.retention(), false); err == nil && len(dropped) > 0 {
		a.printf("  pruned %d old backup(s) (%s)\n", len(dropped), retentionText(a.cfg.KeepManual, a.cfg.KeepAuto, a.cfg.RetentionDays))
	}
	a.copyOutNotice(s)
	a.remoteNotice(s)
	return nil
}

func (a *app) list(args []string) error {
	fs := flag.NewFlagSet("list", flag.ContinueOnError)
	game := fs.String("g", "", "game name")
	if _, err := parse(fs, args); err != nil {
		return err
	}
	s, err := a.service(*game)
	if err != nil {
		return err
	}
	entries, err := s.List()
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		a.printf("No backups yet in %s. Run: archivum backup\n", s.Dir())
		a.remoteNotice(s)
		return nil
	}
	t := table{{"#", "DATE (local)", "KIND", "BUILD", "SIZE", "PC", "NOTE"}}
	host, _ := os.Hostname()
	for i := len(entries) - 1; i >= 0; i-- {
		e := entries[i]
		st, _ := os.Stat(e.Path)
		build, note, pc := "?", "", "?"
		if m, err := backup.ReadManifest(e.Path); err == nil {
			build, note = dash(m.GameVersion), m.Note
			name, here := m.Origin(a.cfg.Device, host)
			pc = "this"
			if !here {
				pc = dash(name)
			}
		}
		kind := e.Name.Kind
		if kind != backup.KindManual {
			kind = "auto:" + kind
		}
		t = append(t, []string{strconv.Itoa(len(entries) - i), e.Name.Time.Local().Format("2006-01-02 15:04:05"),
			kind, build, size(st), pc, note})
	}
	a.printTable(t)
	a.printf("\nFolder: %s\n", s.Dir())
	a.remoteNotice(s)
	return nil
}

func (a *app) show(args []string) error {
	fs := flag.NewFlagSet("show", flag.ContinueOnError)
	game := fs.String("g", "", "game name")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	s, err := a.service(*game)
	if err != nil {
		return err
	}
	ref := "latest"
	if len(pos) > 0 {
		ref = pos[0]
	}
	e, err := s.Resolve(ref)
	if err != nil {
		return err
	}
	m, err := backup.ReadManifest(e.Path)
	if err != nil {
		return err
	}
	st, _ := os.Stat(e.Path)
	a.printf("File:       %s (%s)\n", e.Path, size(st))
	a.printf("Created:    %s (from %s, %s)\n", m.Created.Local().Format("2006-01-02 15:04:05 MST"), dash(m.Machine), m.Tool)
	host, _ := os.Hostname()
	if name, here := m.Origin(a.cfg.Device, host); m.Device != "" {
		where := "another PC"
		if here {
			where = "this PC"
		}
		a.printf("PC:         %s (%s)\n", dash(name), where)
	}
	a.printf("Kind:       %s\n", m.Kind)
	if m.Note != "" {
		a.printf("Note:       %s\n", m.Note)
	}
	a.printf("Game:       %s, build %s\n", m.Flavor, dash(m.GameVersion))
	a.printf("Accounts:   %s\n", strings.Join(m.Accounts, ", "))
	a.printf("Files:      %d\n", m.Files)
	if len(m.Ignored) > 0 {
		a.printf("Left out:   %d file(s) that aren't WoW config files\n", len(m.Ignored))
		a.printList(m.Ignored, 10)
	}
	a.printf("Characters: %d\n", len(m.Characters))
	for _, c := range m.Characters {
		a.printf("  %s\n", c)
	}
	a.printf("Addons:     %d\n", len(m.Addons))
	for _, ad := range m.Addons {
		a.printf("  %-32s %s\n", ad.Folder, ad.Version)
	}
	return nil
}

func (a *app) restore(args []string) error {
	fs := flag.NewFlagSet("restore", flag.ContinueOnError)
	game := fs.String("g", "", "game name")
	char := fs.String("char", "", "restore only this character (Name or Realm/Name)")
	var addonNames stringList
	fs.Var(&addonNames, "addon", "restore only these addons' settings (repeat it or use commas; see --list-addons)")
	conf := fs.Bool("conf", false, "with --addon: also the backup's game config (Config.wtf: graphics, sound; gamepad files)")
	listAddons := fs.Bool("list-addons", false, "list the addons whose settings the backup has, restore nothing")
	asJSON := fs.Bool("json", false, "with --list-addons: JSON output")
	noConf := fs.Bool("no-conf", false, "keep this PC's game config (Config.wtf: graphics, sound; gamepad files)")
	fs.BoolVar(noConf, "keep-config", false, "old name of --no-conf")
	dry := fs.Bool("dry-run", false, "show what would change, change nothing")
	yes := fs.Bool("yes", false, "do not ask for confirmation")
	force := fs.Bool("force", false, "allow restoring a backup made for another flavor")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return errors.New("usage: archivum restore <latest|undo|N|file> [--char Name] [--addon Name[,Name...] [--conf]] [--no-conf] [--dry-run] | --list-addons [--json]")
	}
	s, err := a.service(*game)
	if err != nil {
		return err
	}
	e, err := s.Resolve(pos[0])
	if err != nil {
		return err
	}
	if *listAddons {
		return a.listAddonSettings(e, *asJSON)
	}
	if *conf && len(addonNames) == 0 {
		return errors.New("--conf goes with --addon (a full restore already brings the game config back unless --no-conf)")
	}
	opt := backup.RestoreOptions{Char: *char, Addons: addonNames, Conf: *conf, NoConf: *noConf, DryRun: true, Force: *force}
	plan, err := s.Restore(e, opt)
	if err != nil {
		return err
	}
	a.printPlan(e, plan)
	if *dry {
		a.println("Dry run: nothing changed.")
		return nil
	}

	running, pid, supported := proc.Running(s.Inst.Exe)
	if running {
		return fmt.Errorf("the game is running (pid %d). Quit it first: WoW rewrites WTF on exit and would undo the restore", pid)
	}
	if !supported {
		a.println("warning: cannot check whether the game is running on this OS; make sure it is closed.")
	}
	if !*yes && !a.confirm("Restore now? A safety backup of the current WTF is taken first. [y/N] ") {
		return errors.New("aborted")
	}
	opt.DryRun = false
	res, err := s.Restore(e, opt)
	if err != nil {
		return err
	}
	a.printf("Restored %s (%d files).\n", res.Scope, res.Written)
	if res.PreRestore != nil {
		a.printf("Previous state saved as %s\n  to go back: archivum restore undo\n", filepath.Base(res.PreRestore.Path))
	}
	if n := len(res.AddonChanges); n > 0 {
		a.printf("\nReminder: %d addon(s) above are missing or need an update; the restored settings for them only apply once they're installed.\n", n)
	}
	// A full restore of a backup that is on the remote makes it the sync base.
	if opt.Char == "" && len(opt.Addons) == 0 {
		a.baseAfterRestore(s, e)
	}
	return nil
}

// stringList is a repeatable flag whose values may also be comma lists.
type stringList []string

func (l *stringList) String() string { return strings.Join(*l, ",") }

func (l *stringList) Set(v string) error {
	for _, p := range strings.Split(v, ",") {
		if p = strings.TrimSpace(p); p != "" {
			*l = append(*l, p)
		}
	}
	return nil
}

// listAddonSettings prints the addons whose settings a backup holds (the
// custom restore's choices).
func (a *app) listAddonSettings(e backup.Entry, asJSON bool) error {
	list, _, err := backup.AddonSettings(e.Path)
	if err != nil {
		return err
	}
	if asJSON {
		if list == nil {
			list = []backup.AddonSetting{}
		}
		b, err := json.MarshalIndent(list, "", "  ")
		if err != nil {
			return err
		}
		a.println(string(b))
		return nil
	}
	if len(list) == 0 {
		a.println("This backup has no addon settings.")
		return nil
	}
	a.printf("Addon settings in %s (restore some with --addon Name,Name):\n", filepath.Base(e.Path))
	label := func(s backup.AddonSetting) string {
		if strings.EqualFold(s.Key, s.Name) {
			return s.Name
		}
		return s.Name + " [" + s.Key + "]"
	}
	width := 0
	for _, s := range list {
		width = max(width, min(len(label(s)), 44))
	}
	for _, s := range list {
		where := "account"
		if s.Characters > 0 {
			where = fmt.Sprintf("account + %d character(s)", s.Characters)
		}
		extra := ""
		switch {
		case s.Key == backup.BlizzardKey:
			extra = ", the game's own interface"
		case !s.Listed:
			extra = ", not in the backup's addon list"
		}
		a.printf("  %-*s  %-10s %d file(s), %s%s\n", width, label(s), dash(s.Version), s.Files, where, extra)
	}
	return nil
}

// printPlan prints a restore plan (the dry-run result), shared by the CLI
// and the web UI.
func (a *app) printPlan(e backup.Entry, plan *backup.RestoreResult) {
	m := plan.Manifest
	a.printf("Backup:  %s\n         %s, build %s, %s", filepath.Base(e.Path),
		m.Created.Local().Format("2006-01-02 15:04"), dash(m.GameVersion), m.Kind)
	if m.Note != "" {
		a.printf(", %q", m.Note)
	}
	a.printf("\nScope:   %s\nChanges: %d file(s) written", plan.Scope, plan.Written)
	if plan.Removed > 0 {
		a.printf(", %d file(s) not in the backup will be removed", plan.Removed)
	}
	a.println()
	if len(plan.Ignored) > 0 {
		a.printf("Skipped: %d file(s) in the backup that aren't WoW config files (never restored):\n", len(plan.Ignored))
		a.printList(plan.Ignored, 10)
	}
	if len(plan.AddonChanges) > 0 {
		a.println("\nAddons this configuration expects, compared with Interface/AddOns:")
		a.printAddonChanges(plan.AddonChanges, manifestAddons(m))
	}
}

// addonCount is "21 addon(s) (61 folders)", or "3 addon(s)" when every
// addon is one folder.
func addonCount(n, folders int) string {
	s := strconv.Itoa(n) + " addon(s)"
	if n != folders {
		s += fmt.Sprintf(" (%d folders)", folders)
	}
	return s
}

// countText is "1 (2 folders)", or just "1" when the counts agree.
func countText(n, folders int) string {
	if n == folders {
		return strconv.Itoa(n)
	}
	return fmt.Sprintf("%d (%d folders)", n, folders)
}

// groupsOf counts the addons (group keys from addons.GroupKeys) the
// folders of sub belong to.
func groupsOf(keys map[string]string, sub []addons.Addon) int {
	seen := map[string]bool{}
	for _, x := range sub {
		seen[keys[strings.ToLower(x.Folder)]] = true
	}
	return len(seen)
}

// manifestAddons is the backup's addon list, nil-safe.
func manifestAddons(m *backup.Manifest) []addons.Addon {
	if m == nil {
		return nil
	}
	return m.Addons
}

// printAddonChanges lists the result of addons.Check. Addons made of many
// folders (DBM, ElvUI, EllesmereUI: addons.GroupKeys) usually share one
// version, so each such group is printed once with its folder count. ctx is
// the backup's whole addon list (nil = unknown): with it, missing parts of
// an addon whose main folder is installed print as "EllesmereUI parts: ...".
func (a *app) printAddonChanges(changes []addons.Change, ctx []addons.Addon) {
	type key struct {
		status            addons.Status
		group             string
		expected, current string
	}
	label := map[addons.Status]string{addons.Missing: "missing", addons.Outdated: "update", addons.Differs: "differs"}
	all := make([]addons.Addon, 0, len(changes)+len(ctx))
	for _, c := range changes {
		all = append(all, c.Expected)
	}
	all = append(all, ctx...)
	groups := addons.GroupKeys(all)
	roots := map[string]string{} // group key -> main (shortest) folder
	for _, x := range all {
		g := groups[strings.ToLower(x.Folder)]
		if r, ok := roots[g]; !ok || len(x.Folder) < len(r) {
			roots[g] = x.Folder
		}
	}
	seen := map[key]int{}
	folders := map[key][]string{}
	var order []key
	first := map[key]addons.Change{}
	for _, c := range changes {
		cur := ""
		if c.Installed != nil {
			cur = c.Installed.Version
		}
		k := key{c.Status, groups[strings.ToLower(c.Expected.Folder)], c.Expected.Version, cur}
		if seen[k] == 0 {
			order = append(order, k)
			first[k] = c
		} else if len(c.Expected.Folder) < len(first[k].Expected.Folder) {
			first[k] = c // name the group after its main (shortest) folder
		}
		seen[k]++
		folders[k] = append(folders[k], c.Expected.Folder)
	}
	for _, k := range order {
		c := first[k]
		name := c.Expected.Folder
		if c.Expected.Title != "" && !strings.EqualFold(c.Expected.Title, c.Expected.Folder) {
			name += " (" + c.Expected.Title + ")"
		}
		if r := roots[k.group]; !strings.EqualFold(r, c.Expected.Folder) {
			// The main folder isn't part of this line (installed, or
			// another status): name the addon, list the folders.
			sort.Strings(folders[k])
			name = r + " parts: " + strings.Join(folders[k], ", ")
		} else if n := seen[k]; n > 1 {
			name += fmt.Sprintf(" +%d more folder(s)", n-1)
		}
		detail := ""
		switch c.Status {
		case addons.Missing:
			detail = "not installed; backup had " + dash(c.Expected.Version)
		default:
			detail = fmt.Sprintf("installed %s, backup had %s", dash(c.Installed.Version), dash(c.Expected.Version))
		}
		if c.Expected.CurseID != 0 {
			detail += fmt.Sprintf(" (CurseForge %d)", c.Expected.CurseID)
		}
		a.printf("  %-8s %s: %s\n", label[c.Status], name, detail)
	}
}

func (a *app) confirm(prompt string) bool {
	if f, ok := a.in.(*os.File); ok {
		if st, err := f.Stat(); err != nil || st.Mode()&os.ModeCharDevice == 0 {
			a.println("not a terminal; pass --yes to confirm")
			return false
		}
	}
	a.print(prompt)
	line, _ := bufio.NewReader(a.in).ReadString('\n')
	line = strings.ToLower(strings.TrimSpace(line))
	return line == "y" || line == "yes"
}

func (a *app) prune(args []string) error {
	fs := flag.NewFlagSet("prune", flag.ContinueOnError)
	game := fs.String("g", "", "game name")
	keep := fs.Int("keep", a.cfg.KeepManual, "manual backups to keep")
	keepAuto := fs.Int("keep-auto", a.cfg.KeepAuto, "automatic backups to keep")
	days := fs.Int("days", a.cfg.RetentionDays, "keep backups this many days (0 = keep counts only); the keep counts become the minimum")
	dry := fs.Bool("dry-run", false, "only show what would be deleted")
	if _, err := parse(fs, args); err != nil {
		return err
	}
	if *days < 0 || *days > config.MaxDays {
		return fmt.Errorf("--days must be 0 to %d", config.MaxDays)
	}
	s, err := a.service(*game)
	if err != nil {
		return err
	}
	drop, err := s.Prune(backup.Retention{KeepManual: *keep, KeepAuto: *keepAuto, Days: *days}, *dry)
	if err != nil {
		return err
	}
	verb := "Deleted"
	if *dry {
		verb = "Would delete"
	}
	if len(drop) == 0 {
		a.printf("Nothing to prune (%s).\n", retentionText(*keep, *keepAuto, *days))
	}
	for _, e := range drop {
		a.printf("%s %s\n", verb, filepath.Base(e.Path))
	}
	return nil
}

func (a *app) status(args []string) error {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	game := fs.String("g", "", "game name")
	if _, err := parse(fs, args); err != nil {
		return err
	}
	s, err := a.service(*game)
	if err != nil {
		return err
	}
	in := s.Inst
	a.printf("Game:     %s (flavor %s", in.Name, in.Flavor)
	if in.BattleTag != "" {
		a.printf(", %s", in.BattleTag)
	}
	a.printf(")\nExe:      %s\nWTF:      %s\nBackups:  %s\n", in.Exe, in.WTFDir(), s.Dir())
	running, pid, _ := proc.Running(in.Exe)
	if running {
		a.printf("Running:  yes (pid %d)\n", pid)
	} else {
		a.println("Running:  no")
	}
	chars, _ := wtf.Characters(in.WTFDir())
	accts, _ := wtf.Accounts(in.WTFDir())
	a.printf("Accounts: %s\nChars:    %d\n", dash(strings.Join(accts, ", ")), len(chars))

	entries, _ := s.List()
	var last *backup.Entry
	for i := len(entries) - 1; i >= 0; i-- {
		if entries[i].Name.Kind == backup.KindManual {
			last = &entries[i]
			break
		}
	}
	if last == nil {
		a.println("Last backup: never")
	} else {
		age := time.Since(last.Name.Time).Round(time.Minute)
		changed := ""
		if m, err := backup.ReadManifest(last.Path); err == nil {
			if h, err := wtf.Hash(in.WTFDir()); err == nil {
				if h == m.WTFHash {
					changed = ", WTF unchanged since"
				} else {
					changed = ", WTF has changed since"
				}
			}
		}
		a.printf("Last backup: %s (%s ago%s)\n", last.Name.Time.Local().Format("2006-01-02 15:04"), age, changed)
	}
	if a.cfg.Remote != nil {
		if a.cfg.Remote.Type == "cloud" {
			desc := "(not signed in: archivum cloud login)"
			if p, err := sessionPath(); err == nil {
				if s, err := cloudsync.LoadSession(p); err == nil {
					desc = s.Username + " @ " + s.Server
				}
			}
			a.printf("Remote:   cloud %s\n", desc)
		} else {
			a.printf("Remote:   %s %s\n", a.cfg.Remote.Type, a.cfg.Remote.Path)
		}
	}
	a.remoteNotice(s)

	// Addon drift: the addons the last backup expects vs what's installed.
	installed, err := addons.Scan(in.AddOnsDir())
	if err != nil {
		return err
	}
	ik := addons.GroupKeys(installed)
	a.printf("Addons:   %s installed\n", addonCount(groupsOf(ik, installed), len(installed)))
	if last != nil {
		if m, err := backup.ReadManifest(last.Path); err == nil {
			ref, kept := s.ReferenceAddons(m)
			m.Addons = ref
			if kept > 0 {
				a.printf("  %d addon update(s) made without comparing with older backups count as expected\n", kept)
			}
			changes, extra := addons.Check(m.Addons, installed)
			if len(changes)+len(extra) > 0 {
				exp := make([]addons.Addon, len(changes))
				for i, c := range changes {
					exp[i] = c.Expected
				}
				a.printf("  compared with the last backup: %s missing or to update, %s new\n",
					countText(groupsOf(addons.GroupKeys(m.Addons), exp), len(changes)), countText(groupsOf(ik, extra), len(extra)))
				a.printAddonChanges(changes, m.Addons)
				for _, x := range extra {
					a.printf("  %-8s %s %s\n", "new", x.Folder, x.Version)
				}
			} else {
				a.println("  same addons and versions as the last backup")
			}
		}
	}
	return nil
}

func (a *app) addons(args []string) error {
	if len(args) > 0 {
		switch args[0] {
		case "install":
			return a.addonsInstall(args[1:])
		case "download":
			return a.addonsDownload(args[1:])
		case "uninstall":
			return a.addonsUninstall(args[1:])
		case "queue":
			return a.addonsQueue(args[1:])
		case "outdated":
			return a.addonsOutdated(args[1:])
		case "update":
			return a.addonsUpdate(args[1:])
		case "link":
			return a.addonsLink(args[1:])
		case "match-backup":
			return a.addonsMatchBackup(args[1:])
		}
	}
	fs := flag.NewFlagSet("addons", flag.ContinueOnError)
	game := fs.String("g", "", "game name")
	compare := fs.String("compare", "", "compare with a backup: latest, N or file")
	if _, err := parse(fs, args); err != nil {
		return err
	}
	s, err := a.service(*game)
	if err != nil {
		return err
	}
	list, err := addons.Scan(s.Inst.AddOnsDir())
	if err != nil {
		return err
	}
	if *compare != "" {
		return a.compareAddons(s, *compare, list)
	}
	t := table{{"FOLDER", "VERSION", "CURSEFORGE", "TITLE"}}
	for _, ad := range list {
		id := "-"
		if ad.CurseID != 0 {
			id = strconv.Itoa(ad.CurseID)
		}
		t = append(t, []string{ad.Folder, dash(ad.Version), id, ad.Title})
	}
	a.printTable(t)
	a.printf("\n%d addons in %s\n", len(list), s.Inst.AddOnsDir())
	return nil
}

// compareAddons prints what a backup's addon list needs on this install:
// missing, to update, and installed addons the backup didn't have.
func (a *app) compareAddons(s *backup.Service, ref string, installed []addons.Addon) error {
	e, err := s.Resolve(ref)
	if err != nil {
		return err
	}
	m, err := backup.ReadManifest(e.Path)
	if err != nil {
		return err
	}
	expected, kept := s.ReferenceAddons(m)
	m.Addons = expected
	changes, extra := addons.Check(m.Addons, installed)
	if kept > 0 {
		a.printf("%d addon update(s) made without comparing with older backups count as expected.\n", kept)
	}
	a.printAddonSummary(filepath.Base(e.Path), m.Addons, installed, changes, extra, s.Inst.AddOnsDir())
	if len(changes) > 0 {
		a.println()
		a.printAddonChanges(changes, m.Addons)
	}
	for _, x := range extra {
		a.printf("  %-8s %s %s\n", "new", x.Folder, dash(x.Version))
	}
	return nil
}

// printAddonSummary prints the two head lines of `addons --compare`.
// Counts are ADDONS (addons.GroupKeys, like the window), with the folder
// count next to them when it differs: EllesmereUI's 23 folders are one
// addon. An addon with some folders missing and others outdated counts in
// both; OK = addons with no change at all.
func (a *app) printAddonSummary(name string, list, installed []addons.Addon, changes []addons.Change, extra []addons.Addon, dir string) {
	bk := addons.GroupKeys(list)
	missF, diffF := 0, 0
	miss, diff := map[string]bool{}, map[string]bool{}
	for _, c := range changes {
		g := bk[strings.ToLower(c.Expected.Folder)]
		if c.Status == addons.Missing {
			missF++
			miss[g] = true
		} else {
			diffF++
			diff[g] = true
		}
	}
	all, ok := map[string]bool{}, map[string]bool{}
	okF := 0
	for _, x := range list {
		g := bk[strings.ToLower(x.Folder)]
		all[g] = true
		if !miss[g] && !diff[g] {
			ok[g] = true
			okF++
		}
	}
	ik := addons.GroupKeys(installed)
	inst, ext := map[string]bool{}, map[string]bool{}
	for _, x := range installed {
		inst[ik[strings.ToLower(x.Folder)]] = true
	}
	for _, x := range extra {
		ext[ik[strings.ToLower(x.Folder)]] = true
	}
	a.printf("Backup %s lists %s; %s installed in %s\n", name,
		addonCount(len(all), len(list)), addonCount(len(inst), len(installed)), dir)
	a.printf("Missing: %s   To update/differs: %s   OK: %s   Not in the backup: %s\n",
		countText(len(miss), missF), countText(len(diff), diffF),
		countText(len(ok), okF), countText(len(ext), len(extra)))
}

// notifyStyleText: how notices are shown (config notify-style).
func notifyStyleText(system bool) string {
	if system {
		return "system"
	}
	return "archivum"
}

func (a *app) config(args []string) error {
	if len(args) == 0 {
		a.printf("config file: %s\nbackup-dir:  %s (fixed)\ncopy-dir:    %s\nkeep:        %d manual backups per game\nkeep-auto:   %d automatic backups per game\nretention-days: %s\ntrash-days:  %s\nlanguage:    %s\nsync-interval: %s\nsync-pause:  %s\nside-menu:   %s\ntheme:       %s\nupdate-compare: %s\nnotify-app:  %s\nnotify-addons: %s\nnotify-style: %s\n",
			a.cfg.Path(), a.cfg.BackupDir, copyDirText(a.cfg), a.cfg.KeepManual, a.cfg.KeepAuto, daysText(a.cfg.RetentionDays),
			daysText(a.cfg.TrashDays), dashAuto(a.cfg.Language),
			syncIntervalText(a.cfg.SyncInterval), onOff(a.cfg.SyncPaused), sideMenuText(a.cfg.SideCompact), themeText(a.cfg.Theme),
			onOff(!a.cfg.UpdateNoCompare), onOff(!a.cfg.NotifyAppOff), onOff(!a.cfg.NotifyAddonsOff), notifyStyleText(a.cfg.NotifySystem))
		return nil
	}
	if len(args) != 2 {
		return errors.New("usage: archivum config [copy-dir <path>|off | keep <N> | keep-auto <N> | retention-days <N>|off |\n" +
			"                       trash-days <N>|off | language en|pt-BR|auto | sync-interval <minutes>|default |\n" +
			"                       sync-pause on|off | side-menu full|compact | theme " + strings.Join(config.Themes, "|") + " |\n" +
			"                       update-compare on|off | notify-app on|off | notify-addons on|off |\n" +
			"                       notify-style archivum|system]")
	}
	switch args[0] {
	case "update-compare", "notify-app", "notify-addons":
		if args[1] != "on" && args[1] != "off" {
			return fmt.Errorf("%s must be on or off", args[0])
		}
		off := args[1] == "off"
		switch args[0] {
		case "update-compare":
			a.cfg.UpdateNoCompare = off
		case "notify-app":
			a.cfg.NotifyAppOff = off
		default:
			a.cfg.NotifyAddonsOff = off
		}
	case "notify-style":
		if args[1] != "archivum" && args[1] != "system" {
			return errors.New("notify-style must be archivum or system")
		}
		a.cfg.NotifySystem = args[1] == "system"
	case "theme":
		if !config.ValidTheme(args[1]) || args[1] == "" {
			return errors.New("theme must be one of: " + strings.Join(config.Themes, ", "))
		}
		a.cfg.Theme = args[1]
		if a.cfg.Theme == config.Themes[0] {
			a.cfg.Theme = "" // the default: follows a future default change
		}
	case "side-menu":
		if args[1] != "full" && args[1] != "compact" {
			return errors.New("side-menu must be full or compact")
		}
		a.cfg.SideCompact = args[1] == "compact"
	case "sync-interval":
		n := 0
		if args[1] != "default" {
			v, err := strconv.Atoi(args[1])
			if err != nil || v < int(autosync.MinInterval/time.Minute) || v > 24*60 {
				return fmt.Errorf("sync-interval must be %d to 1440 minutes, or default", int(autosync.MinInterval/time.Minute))
			}
			n = v
		}
		a.cfg.SyncInterval = n
	case "sync-pause":
		if args[1] != "on" && args[1] != "off" {
			return errors.New("sync-pause must be on or off")
		}
		a.cfg.SyncPaused = args[1] == "on"
	case "language":
		l, ok := i18n.Parse(args[1])
		if !ok {
			return errors.New("language must be en, pt-BR or auto (system locale)")
		}
		a.cfg.Language = l
	case "backup-dir":
		return fmt.Errorf("the main backup folder is fixed now (%s); for a second folder that archivum copies backups into "+
			"(Google Drive, Syncthing, ...) use: archivum config copy-dir <path>", a.cfg.BackupDir)
	case "copy-dir":
		if args[1] == "off" || args[1] == "" {
			a.cfg.CopyDir = ""
			break
		}
		abs, err := filepath.Abs(args[1])
		if err != nil {
			return err
		}
		if filepath.Clean(abs) == filepath.Clean(a.cfg.BackupDir) || strings.HasPrefix(abs, filepath.Clean(a.cfg.BackupDir)+string(filepath.Separator)) {
			return fmt.Errorf("the copy folder can't be the main backup folder (%s) or inside it", a.cfg.BackupDir)
		}
		a.cfg.CopyDir = abs
	case "keep", "keep-auto":
		n, err := strconv.Atoi(args[1])
		if err != nil || n < 1 {
			return errors.New("keep values must be a number >= 1")
		}
		if args[0] == "keep" {
			a.cfg.KeepManual = n
		} else {
			a.cfg.KeepAuto = n
		}
	case "retention-days", "trash-days":
		n := 0
		if args[1] != "off" {
			v, err := strconv.Atoi(args[1])
			if err != nil || v < 0 || v > config.MaxDays {
				return fmt.Errorf("%s must be 1 to %d days, or off", args[0], config.MaxDays)
			}
			n = v
		}
		if args[0] == "retention-days" {
			a.cfg.RetentionDays = n
		} else {
			a.cfg.TrashDays = n
		}
	default:
		return fmt.Errorf("unknown setting %q", args[0])
	}
	if err := a.cfg.Save(); err != nil {
		return err
	}
	a.printf("%s = %s\n", args[0], args[1])
	return nil
}

// table is a list of rows; the first one is the header.
type table [][]string

// printTable aligns columns like tabwriter but builds the text first, so
// the only write that can fail is the final one (tracked in a.werr).
func (a *app) printTable(t table) {
	widths := map[int]int{}
	for _, row := range t {
		for i, c := range row {
			if n := utf8.RuneCountInString(c); n > widths[i] {
				widths[i] = n
			}
		}
	}
	var b strings.Builder
	for _, row := range t {
		var line strings.Builder
		for i, c := range row {
			line.WriteString(c)
			if i < len(row)-1 {
				line.WriteString(strings.Repeat(" ", widths[i]-utf8.RuneCountInString(c)+2))
			}
		}
		b.WriteString(strings.TrimRight(line.String(), " "))
		b.WriteString("\n")
	}
	a.print(b.String())
}

func dashAuto(s string) string {
	if s == "" {
		return "auto (system locale)"
	}
	return s
}

func dash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func size(st os.FileInfo) string {
	if st == nil {
		return "?"
	}
	return humanSize(st.Size())
}

func humanSize(b int64) string {
	n := float64(b)
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", n/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0f KB", n/(1<<10))
	}
	return fmt.Sprintf("%d B", b)
}
