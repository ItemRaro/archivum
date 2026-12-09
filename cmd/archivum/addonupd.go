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
	"github.com/ItemRaro/archivum/internal/addons"
	"github.com/ItemRaro/archivum/internal/addonupd"
	"github.com/ItemRaro/archivum/internal/backup"
	"github.com/ItemRaro/archivum/internal/config"
	"github.com/ItemRaro/archivum/internal/proc"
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
	Game    string            `json:"game"`
	Build   string            `json:"build"`
	Updates int               `json:"updates"`
	Maybe   int               `json:"maybe"`
	Addons  []addonupd.Result `json:"addons"`
}

// addonUpdates checks the game's installed addons.
func (a *app) addonUpdates(s *backup.Service, refresh, offline bool) (OutdatedReport, error) {
	list, err := addons.Scan(s.Inst.AddOnsDir())
	if err != nil {
		return OutdatedReport{}, err
	}
	s.ApplySources(list)
	build := gameBuild(s)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	rs := updateChecker().Check(ctx, addonupd.Addons(list, s.AddonLinks()), build, refresh, offline)
	rep := OutdatedReport{Game: s.Inst.Name, Build: build, Addons: rs}
	rep.Updates, rep.Maybe = addonupd.Count(rs)
	return rep, nil
}

// addonsOutdated: archivum addons outdated [-g game] [--json] [--refresh] [--offline]
func (a *app) addonsOutdated(args []string) error {
	fs := flag.NewFlagSet("addons outdated", flag.ContinueOnError)
	game := fs.String("g", "", "game name")
	asJSON := fs.Bool("json", false, "print JSON")
	refresh := fs.Bool("refresh", false, "ask CurseForge again (ignore answers cached for 6 hours)")
	offline := fs.Bool("offline", false, "use only cached answers (no network)")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 0 {
		return errors.New("usage: archivum addons outdated [-g game] [--json] [--refresh] [--offline]")
	}
	s, err := a.service(*game)
	if err != nil {
		return err
	}
	rep, err := a.addonUpdates(s, *refresh, *offline)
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
	t := table{{"ADDON", "INSTALLED", "NEWEST FOR THIS GAME", "STATUS"}}
	unlinked := 0
	for _, r := range rep.Addons {
		latest := "-"
		if r.Latest != nil {
			latest = r.Latest.Name
		}
		if r.Status == addonupd.Unlinked {
			unlinked++
		}
		t = append(t, []string{r.Name, dash(r.Version), latest, statusText(r)})
	}
	a.printTable(t)
	a.printf("\n%s %s: %d update(s), %d maybe, %d without a CurseForge link.\n", rep.Game, rep.Build, rep.Updates, rep.Maybe, unlinked)
	if unlinked > 0 {
		a.println("Link one with `archivum addons link <folder> <CurseForge project id or link>`.")
	}
	if rep.Updates+rep.Maybe > 0 {
		a.println("Update with `archivum addons update <name>` or `archivum addons update --all`.")
	}
	return nil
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

// addonsUpdate: archivum addons update [-g game] <name|folder>... | --all [--yes] [--any-version]
func (a *app) addonsUpdate(args []string) error {
	fs := flag.NewFlagSet("addons update", flag.ContinueOnError)
	game := fs.String("g", "", "game name")
	all := fs.Bool("all", false, "update every addon with an update available")
	yes := fs.Bool("yes", false, "don't ask")
	refresh := fs.Bool("refresh", false, "ask CurseForge again first")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if *all == (len(pos) > 0) {
		return errors.New("usage: archivum addons update [-g game] <name|folder>... | --all [--yes]")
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
	running, _, _ := proc.Running(s.Inst.Exe)
	for _, r := range todo {
		a.printf("  %-28s %s -> %s\n", r.Name, dash(r.Version), r.Latest.Name)
	}
	what := "Update"
	if running {
		what = "The game is running: queue the update of"
	}
	if !*yes && !a.confirm(fmt.Sprintf("%s %d addon(s)? Replaced folders are moved to %s. [y/N] ", what, len(todo), "Interface/archivum-trash")) {
		return errors.New("aborted")
	}
	var failed []string
	for _, r := range todo {
		a.printf("\n== %s\n", r.Name)
		in := []string{"-g", s.Inst.Name, r.Latest.DownloadURL, "--yes"}
		if running {
			in = append(in, "--queue")
		}
		if err := a.addonsInstall(in); err != nil {
			a.printf("error: %s: %v\n", r.Name, err)
			failed = append(failed, r.Name)
		}
	}
	a.printf("\nAddon updates: %d done, %d failed.\n", len(todo)-len(failed), len(failed))
	if len(failed) > 0 {
		return fmt.Errorf("not updated: %s", strings.Join(failed, ", "))
	}
	return nil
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
	groups := addonupd.Addons(list, links)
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
	if r.Via == "archivum" || r.Via == "toc" {
		return fmt.Errorf("%s already knows its CurseForge project (%d, from %s)", r.Name, r.ModID, map[string]string{"archivum": "archivum's install record", "toc": "its .toc"}[r.Via])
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
