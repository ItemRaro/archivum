package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ItemRaro/archivum/internal/addondl"
	"github.com/ItemRaro/archivum/internal/addoninst"
	"github.com/ItemRaro/archivum/internal/addonqueue"
	"github.com/ItemRaro/archivum/internal/addons"
	"github.com/ItemRaro/archivum/internal/backup"
	"github.com/ItemRaro/archivum/internal/cffile"
	"github.com/ItemRaro/archivum/internal/config"
	"github.com/ItemRaro/archivum/internal/gameinstall"
	"github.com/ItemRaro/archivum/internal/proc"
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
func (a *app) addonsInstall(args []string) (err error) {
	fs := flag.NewFlagSet("addons install", flag.ContinueOnError)
	game := fs.String("g", "", "game name")
	yes := fs.Bool("yes", false, "replace installed folders without asking")
	dry := fs.Bool("dry-run", false, "only check the zip and show what would change")
	queue := fs.Bool("queue", false, "queue the install for when the game closes")
	source := fs.String("source", "", "download link the zip came from (recorded in the addon list)")
	anyVersion := fs.Bool("any-version", false, "install even when CurseForge says the file is for another game version")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return errors.New("usage: archivum addons install [-g game] <file.zip | link> [--yes] [--dry-run] [--queue] [--source link] [--any-version]")
	}
	s, err := a.service(*game)
	if err != nil {
		return err
	}
	zipPath := pos[0]
	link := strings.TrimSpace(*source)
	if link != "" {
		if _, err := addonDownloader.Parse(link); err != nil {
			return fmt.Errorf("--source: %w", err)
		}
	}
	if addondl.IsURL(zipPath) {
		link = strings.TrimSpace(zipPath)
	}
	// What CurseForge says about the file; a file made for another game
	// version is refused before it is even downloaded.
	build := gameBuild(s)
	info, haveInfo := a.curseForgeFile(link)
	cfChecked := false
	if haveInfo {
		a.printf("CurseForge file: %s, updated %s, for WoW %s\n", dash(info.FileName),
			info.Updated.Local().Format("2006-01-02"), dash(strings.Join(info.GameVersions, ", ")))
		ok, known := cffile.Compatible(info.GameVersions, build)
		cfChecked = known
		if known && !ok {
			msg := fmt.Sprintf("%s is made for WoW %s, not for this game (%s %s)",
				dash(info.FileName), strings.Join(info.GameVersions, ", "), s.Inst.Flavor, build)
			if err := a.otherVersion(msg, "pick the file for your game version", *anyVersion, *dry); err != nil {
				return err
			}
		}
	}
	if addondl.IsURL(zipPath) {
		dl, err := a.download(zipPath)
		if err != nil {
			return err
		}
		// the queue keeps its own copy, so the download can always go
		defer func() {
			if rerr := addondl.Remove(dl); rerr != nil && err == nil {
				err = rerr
			}
		}()
		zipPath = dl.Path
	}
	dir := s.Inst.AddOnsDir()
	p, err := addoninst.Inspect(zipPath, dir, addoninst.DefaultLimits)
	if err != nil {
		return fmt.Errorf("%s: %w", filepath.Base(zipPath), err)
	}
	a.printf("Addon: %s\n", dash(p.Title()))
	a.printf("%s: %d addon folder(s), %d files, %s\n", filepath.Base(zipPath), len(p.Folders), p.Files, humanBytes(p.Size))
	if !cfChecked {
		// no word from CurseForge: the addon's own .toc says which game
		// version it is made for (## Interface)
		other, known := tocVersionCheck(p, build)
		switch {
		case len(other) > 0:
			msg := fmt.Sprintf("the .toc of %s is made for another game version, not for this game (%s %s)",
				strings.Join(other, ", "), s.Inst.Flavor, build)
			if err := a.otherVersion(msg, "get the version for your game", *anyVersion, *dry); err != nil {
				return err
			}
		case !known:
			a.println("note: couldn't check which game version this addon is made for.")
		}
	}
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
		it, _, err := addonQueue().AddLink(s.Inst.Name, zipPath, link, dir, len(p.Replace) > 0, addoninst.DefaultLimits)
		if err != nil {
			return err
		}
		a.printf("Queued %s (id %s): installed when the game closes (after the game-exit backup), or with `archivum addons queue --run`.\n", it.Name, it.ID)
		return nil
	}
	sum, err := addonqueue.FileSHA256(zipPath)
	if err != nil {
		return err
	}
	_, res, err := addoninst.Install(zipPath, dir, true, addoninst.DefaultLimits)
	if err != nil {
		return err
	}
	a.printf("Installed: %s\n", strings.Join(res.Installed, ", "))
	if res.Trash != "" {
		a.printf("Old folders moved to: %s\n", res.Trash)
	}
	src := installSource(filepath.Base(zipPath), link, sum)
	addFileInfo(&src, info, haveInfo, s.Inst.Flavor, build)
	a.recordInstall(s, res.Installed, src)
	a.pruneTrash(dir)
	return nil
}

// installSource describes an installed zip for addons.json. link is where
// it was downloaded from ("" = a file the user picked); a link archivum
// doesn't accept is left out.
func installSource(name, link, sum string) addons.Source {
	src := addons.Source{Kind: addons.SourceZip, File: name, SHA256: sum}
	if link == "" {
		return src
	}
	l, err := addonDownloader.Parse(link)
	if err != nil {
		return src
	}
	src.Kind = addons.SourceCurseForge
	src.Link = l.URL.String()
	src.ModID, _ = strconv.Atoi(l.ModID)
	src.FileID, _ = strconv.Atoi(l.File)
	return src
}

// cfFiles reads CurseForge file details (tests point it at a local server).
var cfFiles = cffile.Client{}

// tocVersionCheck compares each folder's .toc interface numbers with the
// game's build. other names the folders made for another game version
// ("Foo (interface 11508)"); known is false when no folder says.
func tocVersionCheck(p addoninst.Plan, build string) (other []string, known bool) {
	for i, f := range p.Folders {
		if i >= len(p.Interfaces) {
			break
		}
		ok, k := addons.InterfaceFits(p.Interfaces[i], build)
		if !k {
			continue
		}
		known = true
		if !ok {
			other = append(other, fmt.Sprintf("%s (interface %s)", f, strings.Join(addons.InterfaceList(p.Interfaces[i]), ", ")))
		}
	}
	return other, known
}

// curseForgeFile asks CurseForge about the file behind a download link.
// Any failure (not a CurseForge link, offline, the undocumented endpoint
// changed) just means "unknown".
func (a *app) curseForgeFile(link string) (cffile.Info, bool) {
	if link == "" {
		return cffile.Info{}, false
	}
	l, err := addonDownloader.Parse(link)
	if err != nil || l.ModID == "" || l.File == "" {
		return cffile.Info{}, false
	}
	mod, _ := strconv.Atoi(l.ModID)
	file, _ := strconv.Atoi(l.File)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	info, err := cfFiles.File(ctx, mod, file)
	if err != nil {
		a.printf("note: CurseForge file details unavailable (%v)\n", err)
		return cffile.Info{}, false
	}
	return info, true
}

// addFileInfo puts what CurseForge said and the game it went into on src.
func addFileInfo(src *addons.Source, info cffile.Info, ok bool, flavor, build string) {
	src.InstalledFor = strings.TrimSpace(flavor + " " + build)
	if src.ModID != 0 {
		src.Page = "https://www.curseforge.com/projects/" + strconv.Itoa(src.ModID)
	}
	if !ok {
		return
	}
	src.FileName = info.FileName
	if !info.Updated.IsZero() {
		src.Updated = info.Updated.UTC().Format(time.RFC3339)
	}
	src.GameVersions = info.GameVersions
}

// gameBuild is the game's build now (.build.info), or the one seen when
// it was registered.
func gameBuild(s *backup.Service) string {
	if in, err := gameinstall.Detect(s.Inst.Exe, s.Inst.Flavor); err == nil && in.Version != "" {
		return in.Version
	}
	return s.Inst.Version
}

// recordInstall notes the install in WTF/archivum/addons.json. The addon
// is already in place, so a failure here is only a warning.
func (a *app) recordInstall(s *backup.Service, folders []string, src addons.Source) {
	if err := s.RecordInstall(folders, src); err != nil {
		a.printf("warning: installed, but could not record it in the addon list: %v\n", err)
	}
}

// addonDownloader fetches pasted links (tests swap it for a local server).
var addonDownloader = addondl.Downloader{}

// downloadsDir holds links fetched for the window's Install page until
// they are installed or queued (pruned after a day).
func downloadsDir() string { return filepath.Join(config.DataDir(), "downloads") }

// download fetches an addon link into the downloads folder.
func (a *app) download(link string) (addondl.Result, error) {
	l, err := addonDownloader.Parse(link)
	if err != nil {
		return addondl.Result{}, err
	}
	if l.ModID != "" {
		a.printf("Downloading CurseForge mod %s, file %s...\n", l.ModID, l.File)
	} else {
		a.printf("Downloading %s...\n", strings.TrimSpace(link))
	}
	dir := downloadsDir()
	addondl.Prune(dir, 24*time.Hour)
	res, err := addonDownloader.Download(context.Background(), link, dir)
	if err != nil {
		return res, err
	}
	a.printf("Downloaded %s (%s).\n", res.Name, humanBytes(res.Size))
	return res, nil
}

// addonsDownload: archivum addons download <link> -- the window downloads
// first, then previews and installs the local file (one download, not two).
func (a *app) addonsDownload(args []string) error {
	fs := flag.NewFlagSet("addons download", flag.ContinueOnError)
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 || !addondl.IsURL(pos[0]) {
		return errors.New("usage: archivum addons download <link>")
	}
	res, err := a.download(pos[0])
	if err != nil {
		return err
	}
	a.printf("Saved to: %s\n", res.Path)
	return nil
}

// otherVersion handles an addon made for another game version: --any-version
// installs it with a warning; in a terminal the user is warned and asked
// (not for --dry-run, which only reports); otherwise it is refused with an
// addons.GameVersionError (the window shows it and offers "Install anyway").
func (a *app) otherVersion(msg, hint string, anyVersion, dry bool) error {
	if anyVersion {
		a.printf("warning: %s; installing anyway (--any-version)\n", msg)
		return nil
	}
	if !dry && a.canAsk() {
		a.printf("warning: %s; it may not work or may cause errors.\n", msg)
		if a.confirm("Install it anyway? [y/N] ") {
			a.println("Installing anyway.")
			return nil
		}
		return &addons.GameVersionError{Msg: msg + "; not installed"}
	}
	return &addons.GameVersionError{Msg: msg + "; " + hint + ", or add --any-version to install it anyway"}
}

// canAsk: the input can answer a question -- a terminal, or (tests) a
// reader with something in it. The window passes an empty reader and asks
// on its own, so no prompt text ends up in its output.
func (a *app) canAsk() bool {
	switch in := a.in.(type) {
	case *os.File:
		st, err := in.Stat()
		return err == nil && st.Mode()&os.ModeCharDevice != 0
	case interface{ Len() int }:
		return in.Len() > 0
	}
	return false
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
	if err == nil {
		a.pruneTrash(s.Inst.AddOnsDir())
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
			src := installSource(o.Item.Name, o.Item.Link, o.Item.SHA256)
			info, ok := a.curseForgeFile(o.Item.Link)
			addFileInfo(&src, info, ok, s.Inst.Flavor, gameBuild(s))
			a.recordInstall(s, o.Installed, src)
		}
		a.printf("Install queue: installed %d, failed %d.\n", len(outs)-failed, failed)
		if len(outs) > failed && !stop() {
			a.pruneTrash(s.Inst.AddOnsDir())
		}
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
