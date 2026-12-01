package main

import (
	"errors"
	"flag"
	"fmt"
	"path/filepath"
	"strings"

	"shiva.ddns.net/aerona-bot/archivum/internal/addoninst"
	"shiva.ddns.net/aerona-bot/archivum/internal/addonqueue"
	"shiva.ddns.net/aerona-bot/archivum/internal/config"
	"shiva.ddns.net/aerona-bot/archivum/internal/proc"
)

// gameClosed refuses AddOns writes while the game runs (WoW holds the
// addon files and would mix old and new code).
func (a *app) gameClosed(exe string) error {
	running, pid, supported := proc.Running(exe)
	if running {
		return fmt.Errorf("the game is running (pid %d); quit it before changing addons", pid)
	}
	if !supported {
		a.println("warning: cannot check whether the game is running on this OS; make sure it is closed.")
	}
	return nil
}

// addonsInstall: archivum addons install [-g game] <file.zip> [--yes]
func (a *app) addonsInstall(args []string) error {
	fs := flag.NewFlagSet("addons install", flag.ContinueOnError)
	game := fs.String("g", "", "game name")
	yes := fs.Bool("yes", false, "replace installed folders without asking")
	dry := fs.Bool("dry-run", false, "only check the zip and show what would change")
	queue := fs.Bool("queue", false, "queue the install for when the game closes")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return errors.New("usage: archivum addons install [-g game] <file.zip> [--yes] [--dry-run] [--queue]")
	}
	s, err := a.service(*game)
	if err != nil {
		return err
	}
	dir := s.Inst.AddOnsDir()
	p, err := addoninst.Inspect(pos[0], dir, addoninst.DefaultLimits)
	if err != nil {
		return fmt.Errorf("%s: %w", filepath.Base(pos[0]), err)
	}
	a.printf("%s: %d addon folder(s), %d files, %s\n", filepath.Base(pos[0]), len(p.Folders), p.Files, humanBytes(p.Size))
	replace := map[string]bool{}
	for _, r := range p.Replace {
		replace[strings.ToLower(r)] = true
	}
	for _, ad := range p.Addons {
		state := "new"
		if replace[strings.ToLower(ad.Folder)] {
			state = "replaces the installed folder"
		}
		a.printf("  %-28s %-12s %s (%s)\n", ad.Folder, dash(ad.Version), dash(ad.Title), state)
	}
	if *dry {
		a.println("Dry run: nothing changed.")
		return nil
	}
	if running, _, _ := proc.Running(s.Inst.Exe); running && !*queue {
		return errors.New("the game is running; quit it first, or add --queue to install it when the game closes")
	}
	if !*queue {
		if err := a.gameClosed(s.Inst.Exe); err != nil {
			return err
		}
	}
	if len(p.Replace) > 0 && !*yes &&
		!a.confirm(fmt.Sprintf("Replace %s? The old folders are moved to %s, not deleted. [y/N] ",
			strings.Join(p.Replace, ", "), addoninst.TrashName)) {
		return errors.New("aborted")
	}
	if *queue {
		it, _, err := addonQueue().Add(s.Inst.Name, pos[0], dir, len(p.Replace) > 0, addoninst.DefaultLimits)
		if err != nil {
			return err
		}
		a.printf("Queued %s (id %s): installed when the game closes (after the game-exit backup), or with `archivum addons queue --run`.\n", it.Name, it.ID)
		return nil
	}
	_, res, err := addoninst.Install(pos[0], dir, true, addoninst.DefaultLimits)
	if err != nil {
		return err
	}
	a.printf("Installed: %s\n", strings.Join(res.Installed, ", "))
	if res.Trash != "" {
		a.printf("Old folders moved to: %s\n", res.Trash)
	}
	return nil
}

// addonsUninstall: archivum addons uninstall [-g game] <folder>... [--yes]
func (a *app) addonsUninstall(args []string) error {
	fs := flag.NewFlagSet("addons uninstall", flag.ContinueOnError)
	game := fs.String("g", "", "game name")
	yes := fs.Bool("yes", false, "don't ask")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) == 0 {
		return errors.New("usage: archivum addons uninstall [-g game] <folder>... [--yes]")
	}
	s, err := a.service(*game)
	if err != nil {
		return err
	}
	if err := a.gameClosed(s.Inst.Exe); err != nil {
		return err
	}
	if !*yes && !a.confirm(fmt.Sprintf("Uninstall %s? The folders are moved to %s (undo = move them back); saved settings in WTF stay. [y/N] ",
		strings.Join(pos, ", "), addoninst.TrashName)) {
		return errors.New("aborted")
	}
	res, err := addoninst.Uninstall(s.Inst.AddOnsDir(), pos)
	if len(res.Moved) > 0 {
		a.printf("Moved to %s: %s\n", res.Trash, strings.Join(res.Moved, ", "))
	}
	return err
}

// addonQueue is the install queue in archivum's data folder.
func addonQueue() addonqueue.Queue {
	return addonqueue.Queue{Dir: filepath.Join(config.DataDir(), "queue")}
}

// addonsQueue: archivum addons queue [-g game] [--remove id...] [--run]
func (a *app) addonsQueue(args []string) error {
	fs := flag.NewFlagSet("addons queue", flag.ContinueOnError)
	game := fs.String("g", "", "game name")
	remove := fs.Bool("remove", false, "remove the given queued installs (ids)")
	run := fs.Bool("run", false, "install the queued addons now (game must be closed)")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	q := addonQueue()
	switch {
	case *remove:
		if len(pos) == 0 {
			return errors.New("usage: archivum addons queue --remove <id> [<id>]")
		}
		if err := q.Remove(pos...); err != nil {
			return err
		}
		a.printf("Removed %d queued install(s).\n", len(pos))
		return nil
	case len(pos) > 0:
		return errors.New("usage: archivum addons queue [-g game] [--remove <id>...] [--run]")
	}
	s, err := a.service(*game)
	if err != nil {
		return err
	}
	if *run {
		if err := a.gameClosed(s.Inst.Exe); err != nil {
			return err
		}
		stop := func() bool { r, _, _ := proc.Running(s.Inst.Exe); return r }
		outs, err := q.Run(s.Inst.Name, s.Inst.AddOnsDir(), addoninst.DefaultLimits, stop)
		failed := 0
		for _, o := range outs {
			if o.Err != nil {
				failed++
				a.printf("Failed %s (id %s): %v\n", o.Item.Name, o.Item.ID, o.Err)
				continue
			}
			a.printf("Installed %s: %s\n", o.Item.Name, strings.Join(o.Installed, ", "))
			if o.Trash != "" {
				a.printf("  old folders moved to: %s\n", o.Trash)
			}
		}
		a.printf("Install queue: installed %d, failed %d.\n", len(outs)-failed, failed)
		if err == nil && failed > 0 {
			err = fmt.Errorf("%d queued install(s) failed; they stay in the queue", failed)
		}
		return err
	}
	items, err := q.For(s.Inst.Name)
	if err != nil {
		return err
	}
	if len(items) == 0 {
		a.println("Install queue is empty.")
		return nil
	}
	for _, it := range items {
		rep := ""
		if it.Replace {
			rep = " (replaces installed folders)"
		}
		a.printf("%s  %s  %s  %s%s\n", it.ID, it.Added.Local().Format("2006-01-02 15:04"), it.Name, strings.Join(it.Folders, ", "), rep)
		if it.Error != "" {
			a.printf("    last attempt failed: %s\n", it.Error)
		}
	}
	return nil
}

func humanBytes(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MiB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KiB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}
