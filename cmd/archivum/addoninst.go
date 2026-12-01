package main

import (
	"errors"
	"flag"
	"fmt"
	"path/filepath"
	"strings"

	"shiva.ddns.net/aerona-bot/archivum/internal/addoninst"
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
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return errors.New("usage: archivum addons install [-g game] <file.zip> [--yes] [--dry-run]")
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
	if err := a.gameClosed(s.Inst.Exe); err != nil {
		return err
	}
	if len(p.Replace) > 0 && !*yes &&
		!a.confirm(fmt.Sprintf("Replace %s? The old folders are moved to %s, not deleted. [y/N] ",
			strings.Join(p.Replace, ", "), addoninst.TrashName)) {
		return errors.New("aborted")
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

func humanBytes(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MiB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KiB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}
