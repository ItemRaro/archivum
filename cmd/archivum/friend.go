package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path"
	"path/filepath"

	"github.com/ItemRaro/archivum/internal/backup"
	"github.com/ItemRaro/archivum/internal/proc"
)

// restoreFriend: archivum restore-friend [-g game] <file> [--config]
// [--characters] [--account ACCT] [--from ACCT] [--dry-run] [--yes]
//
// Applies a friend's backup file (see backup.RestoreFriend): by default
// only the account-wide addon settings (SavedVariables/*.lua of their
// account folder, written into this PC's account folder); --config adds
// their Config.wtf, --characters the folders of characters that exist here
// with the same realm + name. Nothing else here is changed or removed; a
// safety backup comes first (archivum restore undo).
func (a *app) restoreFriend(args []string) (err error) {
	fs := flag.NewFlagSet("restore-friend", flag.ContinueOnError)
	game := fs.String("g", "", "game name")
	conf := fs.Bool("config", false, "also their Config.wtf (graphics, sound, ...)")
	chars := fs.Bool("characters", false, "also the settings of characters that exist here too (same realm + name)")
	to := fs.String("account", "", "your account folder in WTF/Account (when there is more than one)")
	from := fs.String("from", "", "their account folder in the backup (when it has more than one)")
	dry := fs.Bool("dry-run", false, "show what would change, change nothing")
	yes := fs.Bool("yes", false, "do not ask for confirmation")
	force := fs.Bool("force", false, "allow a backup made for another flavor")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return errors.New("usage: archivum restore-friend [-g game] <file> [--config] [--characters] [--account ACCT] [--from ACCT] [--dry-run] [--yes]")
	}
	file, err := filepath.Abs(pos[0])
	if err != nil {
		return err
	}
	if st, err := os.Stat(file); err != nil || !st.Mode().IsRegular() {
		return fmt.Errorf("%s is not a backup file", pos[0])
	}
	s, err := a.service(*game)
	if err != nil {
		return err
	}
	opt := backup.FriendOptions{To: *to, From: *from, Config: *conf, Characters: *chars, DryRun: true, Force: *force}
	plan, err := s.RestoreFriend(file, opt)
	if plan != nil {
		a.printFriendPlan(file, plan)
	}
	if err != nil {
		return err
	}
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
	if !*yes && !a.confirm("Apply these files? A safety backup of the current WTF is taken first. [y/N] ") {
		return errors.New("aborted")
	}
	unlock, err := a.lockGame(s, "friend restore")
	if err != nil {
		return err
	}
	defer unlock(&err)
	opt.DryRun = false
	res, err := s.RestoreFriend(file, opt)
	if err != nil {
		return err
	}
	a.printf("Applied %d file(s) from the friend's backup.\n", len(res.Files))
	if res.PreRestore != nil {
		a.printf("Previous state saved as %s\n  to go back: archivum restore undo\n", filepath.Base(res.PreRestore.Path))
	}
	if n := len(res.AddonChanges); n > 0 {
		a.printf("\nReminder: %d addon(s) above are missing or need an update; their settings only apply once they're installed.\n", n)
	}
	return nil
}

func (a *app) printFriendPlan(file string, p *backup.FriendResult) {
	m := p.Manifest
	who, _ := m.Origin(a.cfg.Device, "")
	a.printf("Backup:  %s\n         %s, build %s, made on %s\n", filepath.Base(file),
		m.Created.Local().Format("2006-01-02 15:04"), dash(m.GameVersion), dash(who))
	a.printf("Account: their %s -> your %s\n", p.From, p.To)
	var sv []string
	for _, f := range p.Files {
		if path.Base(path.Dir(f)) == "SavedVariables" && path.Dir(path.Dir(f)) == "Account/"+p.To {
			sv = append(sv, path.Base(f))
		}
	}
	a.printf("Addon settings (account-wide): %d file(s)\n", len(sv))
	a.printList(sv, 15)
	if p.Config {
		a.println("Config.wtf: theirs (graphics, sound, keybinding mode...)")
	} else {
		a.println("Config.wtf: yours is kept (--config to take theirs)")
	}
	switch {
	case len(p.Characters) > 0:
		a.printf("Characters (same realm + name here): %d\n", len(p.Characters))
		a.printList(p.Characters, 15)
	case len(p.NoMatch) == 0:
		a.println("Characters: not included (--characters for the ones that exist here too)")
	}
	if len(p.NoMatch) > 0 {
		a.printf("Characters in the backup that don't exist here (skipped): %d\n", len(p.NoMatch))
		a.printList(p.NoMatch, 10)
	}
	a.printf("Changes: %d file(s) written; nothing of yours is removed\n", len(p.Files))
	if len(p.AddonChanges) > 0 {
		a.println("\nAddons their configuration expects, compared with your Interface/AddOns:")
		a.printAddonChanges(p.AddonChanges, manifestAddons(p.Manifest))
	}
}
