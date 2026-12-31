package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/ItemRaro/archivum/internal/addondl"
	"github.com/ItemRaro/archivum/internal/addonqueue"
	"github.com/ItemRaro/archivum/internal/addons"
	"github.com/ItemRaro/archivum/internal/addonupd"
	"github.com/ItemRaro/archivum/internal/backup"
	"github.com/ItemRaro/archivum/internal/config"
)

// updateChecker asks CurseForge for addon updates (tests point Files at a
// local server and the cache into their temp dir via ARCHIVUM_CONFIG).
func updateChecker() addonupd.Checker {
	c := cfFiles
	c.Version = version
	return addonupd.Checker{Files: c, CachePath: filepath.Join(config.DataDir(), "addon-updates.json")}
}

// OutdatedReport is `addons outdated --json` (read by the window).
type OutdatedReport struct {
	Game      string            `json:"game"`
	Build     string            `json:"build"`
	Updates   int               `json:"updates"`
	Maybe     int               `json:"maybe"`
	Backup    string            `json:"backup"`    // backup compared with ("" = none)
	Differ    int               `json:"differ"`    // addons whose version differs from the backup's
	Match     int               `json:"match"`     // ... of those, how many can be matched (file found)
	NeedsLink int               `json:"needsLink"` // addons archivum can't tie to CurseForge
	Addons    []addonupd.Result `json:"addons"`
}

// addonUpdates checks the game's installed addons. The installed version
// is always the one in the AddOns folder (.toc); it is compared with
// CurseForge's newest file for this game and with the addon list of a
// backup (ref, "" = the newest backup).
func (a *app) addonUpdates(s *backup.Service, refresh, offline bool, ref ...string) (OutdatedReport, error) {
	list, err := addons.Scan(s.Inst.AddOnsDir())
	if err != nil {
		return OutdatedReport{}, err
	}
	s.ApplySources(list)
	build := gameBuild(s)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	c := updateChecker()
	rs := c.Check(ctx, addonupd.Addons(list, s.AddonLinks(), s.AddonProjects()), build, refresh, offline)
	rep := OutdatedReport{Game: s.Inst.Name, Build: build, Addons: rs}
	rep.Updates, rep.Maybe = addonupd.Count(rs)
	want := "latest"
	if len(ref) > 0 && ref[0] != "" {
		want = ref[0]
	}
	if e, err := s.Resolve(want); err == nil {
		if m, err := backup.ReadManifest(e.Path); err == nil {
			rep.Backup = filepath.Base(e.Path)
			ref, _ := s.ReferenceAddons(m)
			c.AttachBackup(ctx, rs, rep.Backup, ref, build, offline)
		}
	} else if want != "latest" {
		return rep, err
	}
	for _, r := range rs {
		if r.NeedsLink {
			rep.NeedsLink++
		}
		if b := r.Backup; b != nil && b.Listed && !b.Same {
			rep.Differ++
			if b.File != nil {
				rep.Match++
			}
		}
	}
	return rep, nil
}

// addonsOutdated: archivum addons outdated [-g game] [--json] [--refresh] [--offline]
func (a *app) addonsOutdated(args []string) error {
	fs := flag.NewFlagSet("addons outdated", flag.ContinueOnError)
	game := fs.String("g", "", "game name")
	asJSON := fs.Bool("json", false, "print JSON")
	refresh := fs.Bool("refresh", false, "ask CurseForge again (ignore answers cached for 6 hours)")
	offline := fs.Bool("offline", false, "use only cached answers (no network)")
	ref := fs.String("backup", "", "backup to compare with: latest (default), N or file")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 0 {
		return errors.New("usage: archivum addons outdated [-g game] [--json] [--refresh] [--offline] [--backup ref]")
	}
	s, err := a.service(*game)
	if err != nil {
		return err
	}
	rep, err := a.addonUpdates(s, *refresh, *offline, *ref)
	if err != nil {
		return err
	}
	if *asJSON {
		b, err := json.MarshalIndent(rep, "", "  ")
		if err != nil {
			return err
		}
		a.println(string(b))
		return nil
	}
	t := table{{"ADDON", "INSTALLED (AddOns)", "BACKUP", "NEWEST FOR THIS GAME", "STATUS"}}
	var unlinked []string
	for _, r := range rep.Addons {
		latest := "-"
		if r.Latest != nil {
			latest = r.Latest.Name
		}
		if r.NeedsLink {
			unlinked = append(unlinked, r.Main)
		}
		t = append(t, []string{r.Name, dash(r.Version), backupText(r.Backup), latest, statusText(r)})
	}
	a.printTable(t)
	a.printf("\n%s %s: %d update(s), %d maybe, %d without a working CurseForge link.\n", rep.Game, rep.Build, rep.Updates, rep.Maybe, len(unlinked))
	if rep.Backup != "" {
		a.printf("Compared with backup %s: %d addon(s) differ, %d can be matched.\n", rep.Backup, rep.Differ, rep.Match)
	}
	if rep.Updates+rep.Maybe > 0 {
		a.println("Update with `archivum addons update <name>` or `archivum addons update --all`.")
	}
	if rep.Match > 0 {
		a.println("Match the backup's versions with `archivum addons match-backup <name>` or `--all`.")
	}
	if len(unlinked) > 0 {
		a.printf("Not tied to CurseForge (no update check, no backup match): %s.\n", strings.Join(unlinked, ", "))
		a.println("Link one with `archivum addons link <folder> <CurseForge project id or link>` (the Project ID is on the addon's CurseForge page).")
	}
	return nil
}

// backupText is the BACKUP column: the backup's version, "=" when it is
// the installed one, "-" when the backup doesn't list the addon.
func backupText(b *addonupd.BackupVersion) string {
	switch {
	case b == nil || !b.Listed:
		return "-"
	case b.Same:
		return "= " + dash(b.Version)
	case b.File == nil:
		return dash(b.Version) + " (no file found)"
	}
	return dash(b.Version)
}

func statusText(r addonupd.Result) string {
	switch r.Status {
	case addonupd.Update:
		return "update available"
	case addonupd.Maybe:
		return "maybe newer (installed file unknown)"
	case addonupd.Current:
		return "up to date"
	case addonupd.NoFile:
		return "no file for this game version"
	case addonupd.Unlinked:
		return "no CurseForge link"
	}
	if r.Err != "" {
		return "unknown: " + r.Err
	}
	return "not checked"
}

// addonsUpdate: archivum addons update [-g game] <name|folder>... | --all [--yes] [--queue] [--no-compare]
//
// Each update is queued as the CurseForge link of the newest file; it is
// downloaded when the queue runs (now when the game is closed). With
// --no-compare the updated addon is not compared with the backups made
// before the update (see backup.RecordNoCompare).
func (a *app) addonsUpdate(args []string) error {
	fs := flag.NewFlagSet("addons update", flag.ContinueOnError)
	game := fs.String("g", "", "game name")
	all := fs.Bool("all", false, "update every addon with an update available")
	yes := fs.Bool("yes", false, "don't ask")
	refresh := fs.Bool("refresh", false, "ask CurseForge again first")
	queue := fs.Bool("queue", false, "only queue: don't run the queue now")
	noCompare := fs.Bool("no-compare", false, "after the update, don't compare the addon with the backups made before it")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if *all == (len(pos) > 0) {
		return errors.New("usage: archivum addons update [-g game] <name|folder>... | --all [--yes] [--queue] [--no-compare]")
	}
	s, err := a.service(*game)
	if err != nil {
		return err
	}
	rep, err := a.addonUpdates(s, *refresh, false)
	if err != nil {
		return err
	}
	var todo []addonupd.Result
	if *all {
		for _, r := range rep.Addons {
			if r.Status == addonupd.Update {
				todo = append(todo, r)
			}
		}
		if len(todo) == 0 {
			a.println("All addons with a CurseForge link are up to date.")
			return nil
		}
	} else {
		for _, name := range pos {
			r, ok := findAddon(rep.Addons, name)
			if !ok {
				return fmt.Errorf("%s: no installed addon with that name or folder", name)
			}
			switch {
			case r.Status == addonupd.Unlinked:
				return fmt.Errorf("%s: no CurseForge link; set one with `archivum addons link %s <project id>`", r.Name, r.Main)
			case r.Latest == nil && r.Err != "":
				return fmt.Errorf("%s: couldn't ask CurseForge (%s)", r.Name, r.Err)
			case r.Latest == nil:
				return fmt.Errorf("%s: %w", r.Name, addonupd.ErrNoUpdate)
			case r.Status == addonupd.Current:
				a.printf("%s is up to date (%s).\n", r.Name, r.Latest.Name)
				continue
			}
			todo = append(todo, r)
		}
		if len(todo) == 0 {
			return nil
		}
	}
	for _, r := range todo {
		a.printf("  %-28s %s -> %s\n", r.Name, dash(r.Version), r.Latest.Name)
	}
	if !*yes && !a.confirm(fmt.Sprintf("Update %d addon(s)? Replaced folders are moved to %s. [y/N] ", len(todo), "Interface/archivum-trash")) {
		return errors.New("aborted")
	}
	for _, r := range todo {
		if err := a.enqueue(addonqueue.Spec{Game: s.Inst.Name, Kind: addonqueue.KindUpdate, Title: r.Name,
			From: dash(r.Version), To: r.Latest.Name, Link: r.Latest.DownloadURL, Folders: r.Folders, Replace: true,
			NoCompare: *noCompare},
			s.Inst.AddOnsDir()); err != nil {
			return fmt.Errorf("%s: %w", r.Name, err)
		}
	}
	return a.afterQueue(s, *queue)
}

// addonsMatchBackup: archivum addons match-backup [-g game] <name|folder>... | --all [--backup ref] [--yes] [--queue]
//
// Puts the version a backup lists back in place (download of that exact
// CurseForge file): for addons whose AddOns version differs from the
// backup's, and for addons the backup lists that aren't installed.
func (a *app) addonsMatchBackup(args []string) error {
	fs := flag.NewFlagSet("addons match-backup", flag.ContinueOnError)
	game := fs.String("g", "", "game name")
	all := fs.Bool("all", false, "every addon whose version differs from the backup's")
	ref := fs.String("backup", "", "backup to match: latest (default), N or file")
	yes := fs.Bool("yes", false, "don't ask")
	queue := fs.Bool("queue", false, "only queue: don't run the queue now")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if *all == (len(pos) > 0) {
		return errors.New("usage: archivum addons match-backup [-g game] <name|folder>... | --all [--backup ref] [--yes] [--queue]")
	}
	s, err := a.service(*game)
	if err != nil {
		return err
	}
	rep, err := a.addonUpdates(s, false, false, *ref)
	if err != nil {
		return err
	}
	if rep.Backup == "" {
		return errors.New("no backup to match: make one first")
	}
	type job struct {
		name, from, to string
		folders        []string
		file           *addonupd.File
	}
	var todo []job
	add := func(r addonupd.Result) error {
		b := r.Backup
		switch {
		case b == nil || !b.Listed:
			return fmt.Errorf("%s: backup %s doesn't list it", r.Name, rep.Backup)
		case b.Same:
			a.printf("%s already has the backup's version (%s).\n", r.Name, dash(b.Version))
			return nil
		case b.File == nil && r.NeedsLink:
			return fmt.Errorf("%s: no CurseForge link to find version %s; link it with `archivum addons link %s <project id>`", r.Name, dash(b.Version), r.Main)
		case b.File == nil:
			return fmt.Errorf("%s: no CurseForge file with version %s among the project's newest files", r.Name, dash(b.Version))
		}
		todo = append(todo, job{r.Name, dash(r.Version), b.File.Name, r.Folders, b.File})
		return nil
	}
	// addons of the backup that aren't installed at all
	missing, err := a.backupOnly(s, *ref, rep)
	if err != nil {
		return err
	}
	if *all {
		for _, r := range rep.Addons {
			if b := r.Backup; b != nil && b.Listed && !b.Same && b.File != nil {
				todo = append(todo, job{r.Name, dash(r.Version), b.File.Name, r.Folders, b.File})
			}
		}
		for _, m := range missing {
			if m.file != nil {
				todo = append(todo, job{m.name, "not installed", m.file.Name, nil, m.file})
			}
		}
		if len(todo) == 0 {
			a.printf("Nothing to match: no addon differs from backup %s with a CurseForge file found.\n", rep.Backup)
			return nil
		}
	} else {
		for _, name := range pos {
			if r, ok := findAddon(rep.Addons, name); ok {
				if err := add(r); err != nil {
					return err
				}
				continue
			}
			m, ok := findMissing(missing, name)
			switch {
			case !ok:
				return fmt.Errorf("%s: neither installed nor in backup %s", name, rep.Backup)
			case m.file == nil:
				return fmt.Errorf("%s: no CurseForge file found for the backup's version %s", m.name, dash(m.version))
			}
			todo = append(todo, job{m.name, "not installed", m.file.Name, nil, m.file})
		}
		if len(todo) == 0 {
			return nil
		}
	}
	a.printf("Backup %s:\n", rep.Backup)
	for _, j := range todo {
		a.printf("  %-28s %s -> %s\n", j.name, j.from, j.to)
	}
	if !*yes && !a.confirm(fmt.Sprintf("Install the backup's version of %d addon(s)? Replaced folders are moved to Interface/archivum-trash. [y/N] ", len(todo))) {
		return errors.New("aborted")
	}
	for _, j := range todo {
		if err := a.enqueue(addonqueue.Spec{Game: s.Inst.Name, Kind: addonqueue.KindBackup, Title: j.name,
			From: j.from, To: j.to, Link: j.file.DownloadURL, Folders: j.folders, Replace: true, AnyVersion: true},
			s.Inst.AddOnsDir()); err != nil {
			return fmt.Errorf("%s: %w", j.name, err)
		}
	}
	return a.afterQueue(s, *queue)
}

// missingAddon is an addon a backup lists that isn't installed.
type missingAddon struct {
	name, main, version string
	folders             []string
	file                *addonupd.File
}

// backupOnly finds the backup's addons that aren't installed, grouped,
// with the CurseForge file of the backup's version when it can be found.
func (a *app) backupOnly(s *backup.Service, ref string, rep OutdatedReport) ([]missingAddon, error) {
	if ref == "" {
		ref = "latest"
	}
	e, err := s.Resolve(ref)
	if err != nil {
		return nil, err
	}
	m, err := backup.ReadManifest(e.Path)
	if err != nil {
		return nil, err
	}
	installed, err := addons.Scan(s.Inst.AddOnsDir())
	if err != nil {
		return nil, err
	}
	have := map[string]bool{}
	for _, x := range installed {
		have[strings.ToLower(x.Folder)] = true
	}
	var gone []addons.Addon
	expected, _ := s.ReferenceAddons(m)
	for _, x := range expected {
		if !have[strings.ToLower(x.Folder)] {
			gone = append(gone, x)
		}
	}
	if len(gone) == 0 {
		return nil, nil
	}
	links := s.AddonLinks()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	c := updateChecker()
	var out []missingAddon
	for _, g := range addonupd.Addons(gone, links, s.AddonProjects()) {
		var main addons.Addon
		for _, x := range gone {
			if strings.EqualFold(x.Folder, g.Main) {
				main = x
			}
		}
		ma := missingAddon{name: g.Name, main: g.Main, version: addons.CleanTitle(main.Version), folders: g.Folders}
		ma.file = c.FindBackupFile(ctx, main, g.ModID, rep.Build)
		out = append(out, ma)
	}
	return out, nil
}

func findMissing(list []missingAddon, name string) (missingAddon, bool) {
	name = strings.TrimSpace(name)
	for _, m := range list {
		if strings.EqualFold(m.name, name) {
			return m, true
		}
		for _, f := range m.folders {
			if strings.EqualFold(f, name) {
				return m, true
			}
		}
	}
	return missingAddon{}, false
}

// findAddon matches an addon by name or by any of its folders.
func findAddon(rs []addonupd.Result, name string) (addonupd.Result, bool) {
	name = strings.TrimSpace(name)
	for _, r := range rs {
		if strings.EqualFold(r.Name, name) {
			return r, true
		}
		for _, f := range r.Folders {
			if strings.EqualFold(f, name) {
				return r, true
			}
		}
	}
	return addonupd.Result{}, false
}

var (
	projectsPath = regexp.MustCompile(`^/projects/([0-9]{1,10})/?$`)
	slugPath     = regexp.MustCompile(`^/wow/addons/[^/]+`)
)

// ErrSlugLink explains why an addon page link can't be used.
var ErrSlugLink = errors.New("an addon page link (/wow/addons/<name>) has no project id; use the \"Project ID\" number shown on the page (About this Project) or a download link")

// parseProject reads a CurseForge project id from a number, a
// www.curseforge.com/projects/<id> link, a download link or a
// curseforge:// link.
func parseProject(raw string) (int, error) {
	raw = strings.TrimSpace(raw)
	if n, err := strconv.Atoi(raw); err == nil {
		if n <= 0 || n > 1e9 {
			return 0, fmt.Errorf("bad CurseForge project id %q", raw)
		}
		return n, nil
	}
	if l, err := addonDownloader.Parse(raw); err == nil && l.ModID != "" {
		return strconv.Atoi(l.ModID)
	} else if errors.Is(err, addondl.ErrInstallPage) {
		return 0, ErrSlugLink
	}
	low := strings.ToLower(raw)
	for _, p := range []string{"https://www.curseforge.com", "https://curseforge.com", "www.curseforge.com", "curseforge.com"} {
		if rest, ok := strings.CutPrefix(low, p); ok {
			rest, _, _ = strings.Cut(rest, "?")
			if m := projectsPath.FindStringSubmatch(rest); m != nil {
				return strconv.Atoi(m[1])
			}
			if slugPath.MatchString(rest) {
				return 0, ErrSlugLink
			}
		}
	}
	return 0, fmt.Errorf("not a CurseForge project id or link: %q", raw)
}

// addonsLink: archivum addons link [-g game] <folder|name> <project id|link>
//
//	archivum addons link [-g game] --remove <folder|name>
func (a *app) addonsLink(args []string) error {
	fs := flag.NewFlagSet("addons link", flag.ContinueOnError)
	game := fs.String("g", "", "game name")
	remove := fs.Bool("remove", false, "remove the link")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if (*remove && len(pos) != 1) || (!*remove && len(pos) != 2) {
		return errors.New("usage: archivum addons link [-g game] <folder|name> <CurseForge project id|link>  |  --remove <folder|name>")
	}
	s, err := a.service(*game)
	if err != nil {
		return err
	}
	list, err := addons.Scan(s.Inst.AddOnsDir())
	if err != nil {
		return err
	}
	s.ApplySources(list)
	links := s.AddonLinks()
	groups := addonupd.Addons(list, links, s.AddonProjects())
	rs := make([]addonupd.Result, len(groups))
	for i, g := range groups {
		rs[i] = addonupd.Result{Addon: g}
	}
	r, ok := findAddon(rs, pos[0])
	if !ok {
		return fmt.Errorf("%s: no installed addon with that name or folder", pos[0])
	}
	if *remove {
		found := false
		for _, f := range r.Folders {
			if links[strings.ToLower(f)] > 0 {
				found = true
				if err := s.SetAddonLink(f, 0); err != nil {
					return err
				}
			}
		}
		if !found {
			return fmt.Errorf("%s has no CurseForge link set by you", r.Name)
		}
		a.printf("Removed the CurseForge link of %s.\n", r.Name)
		return nil
	}
	if r.Via == "archivum" {
		return fmt.Errorf("%s already knows its CurseForge project (%d, from archivum's install record)", r.Name, r.ModID)
	}
	if r.Via == "toc" {
		a.printf("note: the .toc of %s names project %d; your link replaces it for archivum.\n", r.Name, r.ModID)
	}
	mod, err := parseProject(pos[1])
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	c := cfFiles
	c.Version = version
	if files, err := c.Files(ctx, mod, 1); err != nil {
		a.printf("note: couldn't ask CurseForge about project %d (%v); linked anyway.\n", mod, err)
	} else if len(files) == 0 {
		return fmt.Errorf("CurseForge has no files for project %d; check the Project ID on the addon's page", mod)
	}
	if err := s.SetAddonLink(r.Main, mod); err != nil {
		return err
	}
	a.printf("Linked %s to CurseForge project %d (https://www.curseforge.com/projects/%d).\n", r.Name, mod, mod)
	a.println("Check it with `archivum addons outdated`.")
	return nil
}
