// Command archivum is a World of Warcraft addon & configuration manager.
package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"archivum/internal/addons"
	"archivum/internal/backup"
	"archivum/internal/config"
	"archivum/internal/gameinstall"
	"archivum/internal/proc"
	"archivum/internal/wtf"
)

// version is set at build time with -ldflags "-X main.version=..."
var version = "dev"

const usage = `archivum - the WoW Addon & Config Manager

Usage:
  archivum add <path/to/Wow.exe> [--name N] [--flavor F] [--battletag Name#1234]
  archivum games                      list registered games
  archivum forget <name>              unregister a game (files untouched)

  archivum backup  [-g game] [--note "text"] [--force]
  archivum list    [-g game]          backups, newest first (numbered)
  archivum show    [-g game] <ref>    details of one backup
  archivum restore [-g game] <ref> [--char Name] [--addon Name]
                   [--keep-config] [--dry-run] [--yes]
  archivum prune   [-g game] [--keep N] [--keep-auto N] [--dry-run]

  archivum status  [-g game]          paths, last backup, addon drift
  archivum addons  [-g game]          installed addons (from .toc files)
  archivum config  [backup-dir <path> | keep <N> | keep-auto <N>]
  archivum version

<ref> is: latest (newest manual backup), undo (state before the last
restore), a number from "archivum list" (1 = newest), or a file name/path.

-g can be omitted when only one game is registered.
`

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stdin); err != nil {
		fmt.Fprintln(os.Stderr, "archivum:", err)
		os.Exit(1)
	}
}

type app struct {
	cfg *config.Config
	out io.Writer
	in  io.Reader
}

func run(args []string, out io.Writer, in io.Reader) error {
	if len(args) == 0 {
		fmt.Fprint(out, usage)
		return nil
	}
	cmd, rest := args[0], args[1:]
	switch cmd {
	case "help", "-h", "--help":
		fmt.Fprint(out, usage)
		return nil
	case "version", "--version":
		fmt.Fprintln(out, "archivum", version)
		return nil
	}
	p, err := config.DefaultPath()
	if err != nil {
		return err
	}
	cfg, err := config.Load(p)
	if err != nil {
		return err
	}
	a := &app{cfg: cfg, out: out, in: in}
	switch cmd {
	case "add":
		return a.add(rest)
	case "games":
		return a.games(rest)
	case "forget":
		return a.forget(rest)
	case "backup":
		return a.backup(rest)
	case "list", "ls":
		return a.list(rest)
	case "show":
		return a.show(rest)
	case "restore":
		return a.restore(rest)
	case "prune":
		return a.prune(rest)
	case "status":
		return a.status(rest)
	case "addons":
		return a.addons(rest)
	case "config":
		return a.config(rest)
	}
	return fmt.Errorf("unknown command %q (see: archivum help)", cmd)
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
	return &backup.Service{Cfg: a.cfg, Inst: inst, Out: a.out, Version: version}, nil
}

func (a *app) add(args []string) error {
	fs := flag.NewFlagSet("add", flag.ContinueOnError)
	name := fs.String("name", "", "local name for this game (default: flavor)")
	flavor := fs.String("flavor", "", "override detected flavor")
	tag := fs.String("battletag", "", "BattleTag used to label backups, e.g. Name#1234")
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
		if other.Name == inst.Name && *tag == "" {
			inst.BattleTag = other.BattleTag // re-adding keeps the label
		}
		if other.Name != inst.Name && other.Flavor == inst.Flavor {
			return fmt.Errorf("flavor %q is already registered as %q; backups are shared per flavor, use: archivum forget %s", inst.Flavor, other.Name, other.Name)
		}
	}
	a.cfg.Upsert(inst)
	if err := a.cfg.Save(); err != nil {
		return err
	}
	fmt.Fprintf(a.out, "Registered %q\n  flavor:  %s", inst.Name, inst.Flavor)
	if inst.Product != "" {
		fmt.Fprintf(a.out, " (product %s, build %s)", inst.Product, inst.Version)
	}
	fmt.Fprintf(a.out, "\n  WTF:     %s\n  AddOns:  %s\n  backups: %s\n", inst.WTFDir(), inst.AddOnsDir(),
		filepath.Join(a.cfg.BackupDir, inst.Flavor))
	if _, err := os.Stat(inst.WTFDir()); err != nil {
		fmt.Fprintln(a.out, "  note: no WTF folder yet; start the game once before backing up")
	}
	return nil
}

func (a *app) games([]string) error {
	if len(a.cfg.Installs) == 0 {
		fmt.Fprintln(a.out, "No games registered. Run: archivum add <path/to/Wow.exe>")
		return nil
	}
	tw := tabwriter.NewWriter(a.out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "NAME\tFLAVOR\tBUILD\tBATTLETAG\tEXE")
	for _, in := range a.cfg.Installs {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", in.Name, in.Flavor, dash(in.Version), dash(in.BattleTag), in.Exe)
	}
	return tw.Flush()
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
	fmt.Fprintf(a.out, "Forgot %q (game files and backups were not touched)\n", args[0])
	return nil
}

func (a *app) backup(args []string) error {
	fs := flag.NewFlagSet("backup", flag.ContinueOnError)
	game := fs.String("g", "", "game name")
	note := fs.String("note", "", "note stored with the backup")
	force := fs.Bool("force", false, "back up even if nothing changed")
	if _, err := parse(fs, args); err != nil {
		return err
	}
	s, err := a.service(*game)
	if err != nil {
		return err
	}
	if running, pid, _ := proc.Running(s.Inst.Exe); running {
		fmt.Fprintf(a.out, "note: the game is running (pid %d). WoW saves addon settings on logout or /reload,\n"+
			"      so this backup holds the state as of the last one.\n", pid)
	}
	e, m, err := s.Create(backup.KindManual, *note, *force)
	var unchanged backup.ErrUnchanged
	if errors.As(err, &unchanged) {
		fmt.Fprintf(a.out, "Nothing changed since the last backup (%s). Use --force to save another copy.\n",
			filepath.Base(unchanged.Existing.Path))
		return nil
	}
	if err != nil {
		return err
	}
	st, _ := os.Stat(e.Path)
	fmt.Fprintf(a.out, "Saved %s\n  %d files, %d characters, %d addons, %s\n", e.Path, m.Files,
		len(m.Characters), len(m.Addons), size(st))
	if dropped, err := s.Prune(a.cfg.KeepManual, a.cfg.KeepAuto, false); err == nil && len(dropped) > 0 {
		fmt.Fprintf(a.out, "  pruned %d old backup(s) (keeping %d manual, %d automatic)\n", len(dropped), a.cfg.KeepManual, a.cfg.KeepAuto)
	}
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
		fmt.Fprintf(a.out, "No backups yet in %s. Run: archivum backup\n", s.Dir())
		return nil
	}
	tw := tabwriter.NewWriter(a.out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "#\tDATE (local)\tKIND\tBUILD\tSIZE\tNOTE")
	for i := len(entries) - 1; i >= 0; i-- {
		e := entries[i]
		st, _ := os.Stat(e.Path)
		build, note := "?", ""
		if m, err := backup.ReadManifest(e.Path); err == nil {
			build, note = dash(m.GameVersion), m.Note
		}
		kind := e.Name.Kind
		if kind != backup.KindManual {
			kind = "auto:" + kind
		}
		fmt.Fprintf(tw, "%d\t%s\t%s\t%s\t%s\t%s\n", len(entries)-i, e.Name.Time.Local().Format("2006-01-02 15:04:05"),
			kind, build, size(st), note)
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	fmt.Fprintf(a.out, "\nFolder: %s\n", s.Dir())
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
	fmt.Fprintf(a.out, "File:       %s (%s)\n", e.Path, size(st))
	fmt.Fprintf(a.out, "Created:    %s (from %s, %s)\n", m.Created.Local().Format("2006-01-02 15:04:05 MST"), dash(m.Machine), m.Tool)
	fmt.Fprintf(a.out, "Kind:       %s\n", m.Kind)
	if m.Note != "" {
		fmt.Fprintf(a.out, "Note:       %s\n", m.Note)
	}
	fmt.Fprintf(a.out, "Game:       %s, build %s\n", m.Flavor, dash(m.GameVersion))
	fmt.Fprintf(a.out, "Accounts:   %s\n", strings.Join(m.Accounts, ", "))
	fmt.Fprintf(a.out, "Files:      %d\n", m.Files)
	fmt.Fprintf(a.out, "Characters: %d\n", len(m.Characters))
	for _, c := range m.Characters {
		fmt.Fprintf(a.out, "  %s\n", c)
	}
	fmt.Fprintf(a.out, "Addons:     %d\n", len(m.Addons))
	for _, ad := range m.Addons {
		fmt.Fprintf(a.out, "  %-32s %s\n", ad.Folder, ad.Version)
	}
	return nil
}

func (a *app) restore(args []string) error {
	fs := flag.NewFlagSet("restore", flag.ContinueOnError)
	game := fs.String("g", "", "game name")
	char := fs.String("char", "", "restore only this character (Name or Realm/Name)")
	addon := fs.String("addon", "", "restore only this addon's SavedVariables")
	keepCfg := fs.Bool("keep-config", false, "keep the current Config.wtf (graphics, CVars)")
	dry := fs.Bool("dry-run", false, "show what would change, change nothing")
	yes := fs.Bool("yes", false, "do not ask for confirmation")
	force := fs.Bool("force", false, "allow restoring a backup made for another flavor")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return errors.New("usage: archivum restore <latest|undo|N|file> [--char Name] [--addon Name] [--keep-config] [--dry-run]")
	}
	s, err := a.service(*game)
	if err != nil {
		return err
	}
	e, err := s.Resolve(pos[0])
	if err != nil {
		return err
	}
	opt := backup.RestoreOptions{Char: *char, Addon: *addon, KeepConfig: *keepCfg, DryRun: true, Force: *force}
	plan, err := s.Restore(e, opt)
	if err != nil {
		return err
	}
	m := plan.Manifest
	fmt.Fprintf(a.out, "Backup:  %s\n         %s, build %s, %s", filepath.Base(e.Path),
		m.Created.Local().Format("2006-01-02 15:04"), dash(m.GameVersion), m.Kind)
	if m.Note != "" {
		fmt.Fprintf(a.out, ", %q", m.Note)
	}
	fmt.Fprintf(a.out, "\nScope:   %s\nChanges: %d file(s) written", plan.Scope, plan.Written)
	if plan.Removed > 0 {
		fmt.Fprintf(a.out, ", %d file(s) not in the backup will be removed", plan.Removed)
	}
	fmt.Fprintln(a.out)
	if *dry {
		fmt.Fprintln(a.out, "Dry run: nothing changed.")
		return nil
	}

	running, pid, supported := proc.Running(s.Inst.Exe)
	if running {
		return fmt.Errorf("the game is running (pid %d). Quit it first: WoW rewrites WTF on exit and would undo the restore", pid)
	}
	if !supported {
		fmt.Fprintln(a.out, "warning: cannot check whether the game is running on this OS; make sure it is closed.")
	}
	if !*yes && !a.confirm("Restore now? A safety backup of the current WTF is taken first. [y/N] ") {
		return errors.New("aborted")
	}
	opt.DryRun = false
	res, err := s.Restore(e, opt)
	if err != nil {
		return err
	}
	fmt.Fprintf(a.out, "Restored %s (%d files).\n", res.Scope, res.Written)
	if res.PreRestore != nil {
		fmt.Fprintf(a.out, "Previous state saved as %s\n  to go back: archivum restore undo\n", filepath.Base(res.PreRestore.Path))
	}
	if len(res.MissingAddons) > 0 {
		fmt.Fprintf(a.out, "\nThis configuration expects %d addon(s) that are not installed:\n", len(res.MissingAddons))
		for _, ad := range res.MissingAddons {
			id := ""
			if ad.CurseID != 0 {
				id = fmt.Sprintf("  (CurseForge %d)", ad.CurseID)
			}
			fmt.Fprintf(a.out, "  %s %s%s\n", ad.Folder, ad.Version, id)
		}
	}
	return nil
}

func (a *app) confirm(prompt string) bool {
	if f, ok := a.in.(*os.File); ok {
		if st, err := f.Stat(); err != nil || st.Mode()&os.ModeCharDevice == 0 {
			fmt.Fprintln(a.out, "not a terminal; pass --yes to confirm")
			return false
		}
	}
	fmt.Fprint(a.out, prompt)
	line, _ := bufio.NewReader(a.in).ReadString('\n')
	line = strings.ToLower(strings.TrimSpace(line))
	return line == "y" || line == "yes"
}

func (a *app) prune(args []string) error {
	fs := flag.NewFlagSet("prune", flag.ContinueOnError)
	game := fs.String("g", "", "game name")
	keep := fs.Int("keep", a.cfg.KeepManual, "manual backups to keep")
	keepAuto := fs.Int("keep-auto", a.cfg.KeepAuto, "automatic backups to keep")
	dry := fs.Bool("dry-run", false, "only show what would be deleted")
	if _, err := parse(fs, args); err != nil {
		return err
	}
	s, err := a.service(*game)
	if err != nil {
		return err
	}
	drop, err := s.Prune(*keep, *keepAuto, *dry)
	if err != nil {
		return err
	}
	verb := "Deleted"
	if *dry {
		verb = "Would delete"
	}
	if len(drop) == 0 {
		fmt.Fprintf(a.out, "Nothing to prune (keeping %d manual, %d automatic).\n", *keep, *keepAuto)
	}
	for _, e := range drop {
		fmt.Fprintf(a.out, "%s %s\n", verb, filepath.Base(e.Path))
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
	fmt.Fprintf(a.out, "Game:     %s (flavor %s", in.Name, in.Flavor)
	if in.BattleTag != "" {
		fmt.Fprintf(a.out, ", %s", in.BattleTag)
	}
	fmt.Fprintf(a.out, ")\nExe:      %s\nWTF:      %s\nBackups:  %s\n", in.Exe, in.WTFDir(), s.Dir())
	running, pid, _ := proc.Running(in.Exe)
	if running {
		fmt.Fprintf(a.out, "Running:  yes (pid %d)\n", pid)
	} else {
		fmt.Fprintln(a.out, "Running:  no")
	}
	chars, _ := wtf.Characters(in.WTFDir())
	accts, _ := wtf.Accounts(in.WTFDir())
	fmt.Fprintf(a.out, "Accounts: %s\nChars:    %d\n", dash(strings.Join(accts, ", ")), len(chars))

	entries, _ := s.List()
	var last *backup.Entry
	for i := len(entries) - 1; i >= 0; i-- {
		if entries[i].Name.Kind == backup.KindManual {
			last = &entries[i]
			break
		}
	}
	if last == nil {
		fmt.Fprintln(a.out, "Last backup: never")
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
		fmt.Fprintf(a.out, "Last backup: %s (%s ago%s)\n", last.Name.Time.Local().Format("2006-01-02 15:04"), age, changed)
	}

	// Addon drift: compare WTF/archivum/addons.json (what this config was
	// last saved with) to what's installed now.
	installed, err := addons.Scan(in.AddOnsDir())
	if err != nil {
		return err
	}
	fmt.Fprintf(a.out, "Addons:   %d installed\n", len(installed))
	if entries != nil && last != nil {
		if m, err := backup.ReadManifest(last.Path); err == nil {
			missing, extra := diffAddons(m.Addons, installed)
			if len(missing)+len(extra) > 0 {
				fmt.Fprintf(a.out, "  since last backup: %d removed, %d added\n", len(missing), len(extra))
				for _, x := range missing {
					fmt.Fprintf(a.out, "    - %s\n", x)
				}
				for _, x := range extra {
					fmt.Fprintf(a.out, "    + %s\n", x)
				}
			}
		}
	}
	return nil
}

func diffAddons(before, now []addons.Addon) (missing, extra []string) {
	b := map[string]bool{}
	for _, x := range before {
		b[strings.ToLower(x.Folder)] = true
	}
	n := map[string]bool{}
	for _, x := range now {
		n[strings.ToLower(x.Folder)] = true
		if !b[strings.ToLower(x.Folder)] {
			extra = append(extra, x.Folder)
		}
	}
	for _, x := range before {
		if !n[strings.ToLower(x.Folder)] {
			missing = append(missing, x.Folder)
		}
	}
	return
}

func (a *app) addons(args []string) error {
	fs := flag.NewFlagSet("addons", flag.ContinueOnError)
	game := fs.String("g", "", "game name")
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
	tw := tabwriter.NewWriter(a.out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "FOLDER\tVERSION\tCURSEFORGE\tTITLE")
	for _, ad := range list {
		id := "-"
		if ad.CurseID != 0 {
			id = strconv.Itoa(ad.CurseID)
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", ad.Folder, dash(ad.Version), id, ad.Title)
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	fmt.Fprintf(a.out, "\n%d addons in %s\n", len(list), s.Inst.AddOnsDir())
	return nil
}

func (a *app) config(args []string) error {
	if len(args) == 0 {
		fmt.Fprintf(a.out, "config file: %s\nbackup-dir:  %s\nkeep:        %d manual backups per game\nkeep-auto:   %d automatic backups per game\n",
			a.cfg.Path(), a.cfg.BackupDir, a.cfg.KeepManual, a.cfg.KeepAuto)
		return nil
	}
	if len(args) != 2 {
		return errors.New("usage: archivum config [backup-dir <path> | keep <N> | keep-auto <N>]")
	}
	switch args[0] {
	case "backup-dir":
		abs, err := filepath.Abs(args[1])
		if err != nil {
			return err
		}
		a.cfg.BackupDir = abs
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
	default:
		return fmt.Errorf("unknown setting %q", args[0])
	}
	if err := a.cfg.Save(); err != nil {
		return err
	}
	fmt.Fprintf(a.out, "%s = %s\n", args[0], args[1])
	return nil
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
	n := float64(st.Size())
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", n/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0f KB", n/(1<<10))
	}
	return fmt.Sprintf("%d B", st.Size())
}
