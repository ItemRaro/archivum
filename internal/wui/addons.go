package wui

import (
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ItemRaro/archivum/internal/addons"
	"github.com/ItemRaro/archivum/internal/backup"
)

// AddonGroup is one addon as the user knows it. Addons made of many folders
// (DBM, ElvUI, WeakAuras) share a CurseForge ID and are shown once.
type AddonGroup struct {
	Name      string   `json:"name"`
	Folders   []string `json:"folders"`
	Expected  string   `json:"expected"`  // version in the backup
	Installed string   `json:"installed"` // installed version ("" when missing)
	Author    string   `json:"author"`
	CurseID   int      `json:"curseId"`
	Link      string   `json:"link"` // CurseForge page, or a search by name
	// Source = how archivum installed it (nil = not installed by archivum).
	Source *AddonSource `json:"source,omitempty"`
	Notes  string       `json:"notes"` // .toc description
	// Icon is the addon's .toc icon as a data: URL ("" = none readable).
	Icon     string `json:"icon"`
	iconPath string // .toc ## IconTexture of the main folder
	// Update = the last CurseForge update check (installed list only).
	Update *AddonUpdate `json:"update,omitempty"`
}

// AddonSource is addons.Source for the page (local date).
type AddonSource struct {
	Kind         string   `json:"kind"` // zip | curseforge
	File         string   `json:"file"`
	FileID       int      `json:"fileId"`
	Installed    string   `json:"installed"` // local time
	FileName     string   `json:"fileName"`
	Updated      string   `json:"updated"` // CurseForge file date, local
	GameVersions []string `json:"gameVersions"`
	InstalledFor string   `json:"installedFor"` // "<flavor> <build>"
	Page         string   `json:"page"`
	Image        string   `json:"image"`
	Summary      string   `json:"summary"`
}

func addonSource(s *addons.Source) *AddonSource {
	if s == nil {
		return nil
	}
	out := &AddonSource{Kind: s.Kind, File: s.File, FileID: s.FileID, FileName: s.FileName,
		GameVersions: s.GameVersions, InstalledFor: s.InstalledFor, Page: s.Page, Image: s.Image, Summary: s.Summary}
	if out.GameVersions == nil {
		out.GameVersions = []string{}
	}
	if !s.Installed.IsZero() {
		out.Installed = s.Installed.Local().Format("2006-01-02 15:04")
	}
	if t, err := time.Parse(time.RFC3339, s.Updated); err == nil {
		out.Updated = t.Local().Format("2006-01-02")
	}
	if !strings.HasPrefix(out.Page, "https://www.curseforge.com/") {
		out.Page = ""
	}
	if !strings.HasPrefix(out.Image, "https://") {
		out.Image = ""
	}
	return out
}

// groupAddons merges the folders of one addon (addons.GroupKeys: same
// CurseForge ID, or modules named after a main folder by the same author).
// The group is named after its shortest folder, which is the main one for
// the usual "Addon", "Addon_Options" layouts. ctx is the whole list the
// subset comes from (e.g. the backup's addons for its missing ones): with
// it, three missing EllesmereUI modules show as one "EllesmereUI" entry
// even though the main folder itself is installed. Only list's folders are
// in Folders (what is missing, or what Uninstall would move).
func groupAddons(list []addons.Addon, installed func(addons.Addon) string, ctx []addons.Addon) []AddonGroup {
	type acc struct {
		g    AddonGroup
		main string
	}
	all := append(append([]addons.Addon{}, list...), ctx...)
	keys := addons.GroupKeys(all)
	roots := map[string]addons.Addon{} // group key -> its main folder in all
	for _, a := range all {
		k := keys[strings.ToLower(a.Folder)]
		if r, ok := roots[k]; !ok || len(a.Folder) < len(r.Folder) {
			roots[k] = a
		}
	}
	byKey := map[string]*acc{}
	var order []string
	for _, a := range list {
		k := keys[strings.ToLower(a.Folder)]
		x := byKey[k]
		if x == nil {
			x = &acc{}
			byKey[k] = x
			order = append(order, k)
		}
		if x.g.CurseID == 0 {
			x.g.CurseID = a.CurseID
		}
		if x.g.Source == nil && a.Source != nil {
			x.g.Source = addonSource(a.Source)
			if x.g.CurseID == 0 {
				x.g.CurseID = a.Source.ModID // installed from a CurseForge link
			}
		}
		if x.main == "" || len(a.Folder) < len(x.main) {
			x.main = a.Folder
			x.g.Name, x.g.Expected, x.g.Author = displayName(a), a.Version, a.Author
			x.g.Notes, x.g.iconPath = a.Notes, a.Icon
			if installed != nil {
				x.g.Installed = installed(a)
			}
		}
		x.g.Folders = append(x.g.Folders, a.Folder)
	}
	out := make([]AddonGroup, 0, len(order))
	for _, k := range order {
		g := byKey[k].g
		if r := roots[k]; len(g.Folders) > 1 && !strings.EqualFold(r.Folder, byKey[k].main) {
			g.Name = displayName(r) // parts of an addon: name the addon
			if g.CurseID == 0 {
				g.CurseID = r.CurseID
			}
		}
		sort.Strings(g.Folders)
		g.Link = curseLink(g)
		out = append(out, g)
	}
	sort.SliceStable(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

func displayName(a addons.Addon) string {
	if t := addons.CleanTitle(a.Title); t != "" {
		return t
	}
	return a.Folder
}

func curseLink(g AddonGroup) string {
	if g.CurseID != 0 {
		return "https://www.curseforge.com/projects/" + strconv.Itoa(g.CurseID)
	}
	return (&url.URL{Scheme: "https", Host: "www.curseforge.com", Path: "/wow/search",
		RawQuery: url.Values{"search": {g.Name}}.Encode()}).String()
}

// InstallZip checks (preview=true: dry run, writes nothing) or installs an
// addon .zip into the game's AddOns. The page asks before the real install;
// replaced folders are moved to Interface/archivum-trash by the CLI.
// anyVersion installs an addon made for another game version (the page
// asks first; Result.OtherVersion marks that refusal).
func (a *App) InstallZip(game, zipPath string, preview bool, source string, anyVersion bool) Result {
	svc, err := a.service(game)
	if err != nil {
		return result("", err)
	}
	p := strings.TrimSpace(zipPath)
	if p == "" {
		return Result{Err: a.t("zip_empty")}
	}
	args := []string{"addons", "install", "-g", svc.Inst.Name, p}
	if preview {
		args = append(args, "--dry-run")
	} else {
		if msg := a.blocked(svc, "blocked_addons"); msg != "" {
			return Result{Err: msg}
		}
		args = append(args, "--yes")
	}
	return result(a.b.Run(withVersion(withSource(args, source), anyVersion)...))
}

// withVersion adds --any-version when the user chose to install anyway.
func withVersion(args []string, anyVersion bool) []string {
	if anyVersion {
		return append(args, "--any-version")
	}
	return args
}

// withSource adds the link a downloaded zip came from (recorded in the
// addon list); "" = a file the user picked.
func withSource(args []string, source string) []string {
	if s := strings.TrimSpace(source); s != "" {
		return append(args, "--source", s)
	}
	return args
}

// QueueItem is one queued install for the Addons > Queue page.
type QueueItem struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Added   string   `json:"added"` // local time
	Folders []string `json:"folders"`
	Replace bool     `json:"replace"`
	Error   string   `json:"error"`
}

// Fetched is a downloaded addon link: the local zip the page then previews
// and installs (one download, not one per step).
type Fetched struct {
	Path string `json:"path"`
	Out  string `json:"out"`
	Err  string `json:"err"`
}

// FetchAddon downloads a pasted CurseForge link into archivum's downloads
// folder (allowed hosts + https on every redirect, size cap; the zip is
// checked like any other before anything is installed).
func (a *App) FetchAddon(link string) Fetched {
	r := result(a.b.Run("addons", "download", strings.TrimSpace(link)))
	f := Fetched{Out: r.Out, Err: r.Err}
	if r.Err == "" {
		for _, l := range strings.Split(r.Out, "\n") {
			if p, ok := strings.CutPrefix(l, "Saved to: "); ok {
				f.Path = strings.TrimSpace(p)
			}
		}
		if f.Path == "" {
			f.Err = "download finished without a file"
		}
	}
	return f
}

// QueueZip puts a checked zip into the install queue (the page asked the
// user first, replace confirmation included). Allowed while the game runs:
// nothing is written into AddOns until the game closes.
func (a *App) QueueZip(game, zipPath, source string, anyVersion bool) Result {
	svc, err := a.service(game)
	if err != nil {
		return result("", err)
	}
	p := strings.TrimSpace(zipPath)
	if p == "" {
		return Result{Err: a.t("zip_empty")}
	}
	return result(a.b.Run(withVersion(withSource([]string{"addons", "install", "-g", svc.Inst.Name, p, "--queue", "--yes"}, source), anyVersion)...))
}

// Queue lists the game's queued installs (read-only).
func (a *App) Queue(game string) ([]QueueItem, error) {
	svc, err := a.service(game)
	if err != nil {
		return nil, err
	}
	items, err := addonQueue().For(svc.Inst.Name)
	out := []QueueItem{}
	for _, it := range items {
		out = append(out, QueueItem{ID: it.ID, Name: it.Name, Added: it.Added.Local().Format("2006-01-02 15:04"),
			Folders: it.Folders, Replace: it.Replace, Error: it.Error})
	}
	return out, err
}

// QueueRemove drops queued installs (and their zip copies).
func (a *App) QueueRemove(ids []string) Result {
	if len(ids) == 0 {
		return Result{Err: "no queued installs given"}
	}
	return result(a.b.Run(append([]string{"addons", "queue", "--remove", "--"}, ids...)...))
}

// QueueRun installs the game's queue now (game closed only).
func (a *App) QueueRun(game string) Result {
	svc, err := a.service(game)
	if err != nil {
		return result("", err)
	}
	if msg := a.blocked(svc, "blocked_addons"); msg != "" {
		return Result{Err: msg}
	}
	return result(a.b.Run("addons", "queue", "-g", svc.Inst.Name, "--run"))
}

// Uninstall moves addon folders to Interface/archivum-trash (undo = move
// them back). WTF SavedVariables are not touched.
func (a *App) Uninstall(game string, folders []string) Result {
	svc, err := a.service(game)
	if err != nil {
		return result("", err)
	}
	if len(folders) == 0 {
		return Result{Err: "no addon folders given"}
	}
	if msg := a.blocked(svc, "blocked_addons"); msg != "" {
		return Result{Err: msg}
	}
	args := append([]string{"addons", "uninstall", "-g", svc.Inst.Name, "--yes", "--"}, folders...)
	return result(a.b.Run(args...))
}

// AddonsView compares the addons a backup expects with Interface/AddOns.
type AddonsView struct {
	Dir       string       `json:"dir"`
	Backups   []BackupItem `json:"backups"` // choices, newest first
	Chosen    string       `json:"chosen"`  // file compared with ("" = no backups)
	NoList    bool         `json:"noList"`  // the chosen backup has no addon list
	Missing   []AddonGroup `json:"missing"`
	Update    []AddonGroup `json:"update"`
	OK        []AddonGroup `json:"ok"`
	Extra     []AddonGroup `json:"extra"`
	Installed []AddonGroup `json:"installed"` // everything in AddOns, grouped
}

// Addons builds the comparison with backup file ("" = the newest one) plus
// the grouped installed list.
func (a *App) Addons(game, file string) (AddonsView, error) {
	v := AddonsView{Backups: []BackupItem{}, Missing: []AddonGroup{}, Update: []AddonGroup{},
		OK: []AddonGroup{}, Extra: []AddonGroup{}, Installed: []AddonGroup{}}
	svc, err := a.service(game)
	if err != nil {
		return v, err
	}
	v.Dir = svc.Inst.AddOnsDir()
	installed, err := addons.Scan(v.Dir)
	if err != nil {
		return v, err
	}
	svc.ApplySources(installed)
	have := map[string]string{}
	for _, in := range installed {
		have[strings.ToLower(in.Folder)] = in.Version
	}
	installedVer := func(x addons.Addon) string { return have[strings.ToLower(x.Folder)] }
	v.Installed = groupAddons(installed, installedVer, nil)
	a.addonIcons(v.Dir, v.Installed)
	a.attachUpdates(svc.Inst.Name, v.Installed)

	entries, err := svc.List()
	if err != nil {
		return v, err
	}
	if len(entries) == 0 {
		v.Extra = v.Installed
		return v, nil
	}
	chosen := entries[len(entries)-1] // newest by default
	for i := len(entries) - 1; i >= 0; i-- {
		it := item(entries[i])
		v.Backups = append(v.Backups, it)
		if it.File == file {
			chosen = entries[i]
		}
	}
	v.Chosen = item(chosen).File
	m, err := backup.ReadManifest(chosen.Path)
	if err != nil {
		return v, err
	}
	v.NoList = len(m.Addons) == 0
	changes, extra := addons.Check(m.Addons, installed)
	var missing, update []addons.Addon
	changed := map[string]bool{}
	for _, c := range changes {
		changed[strings.ToLower(c.Expected.Folder)] = true
		if c.Status == addons.Missing {
			missing = append(missing, c.Expected)
		} else {
			update = append(update, c.Expected)
		}
	}
	var ok []addons.Addon
	for _, e := range m.Addons {
		if !changed[strings.ToLower(e.Folder)] {
			ok = append(ok, e)
		}
	}
	v.Missing = groupAddons(missing, nil, m.Addons)
	v.Update = groupAddons(update, installedVer, m.Addons)
	v.OK = groupAddons(ok, installedVer, m.Addons)
	v.Extra = groupAddons(extra, installedVer, installed)
	for _, l := range [][]AddonGroup{v.Update, v.OK, v.Extra} {
		a.addonIcons(v.Dir, l)
	}
	return v, nil
}

// AddonAlerts says whether any game needs a look on the Addons pages:
// differences with its newest backup (missing or extra addons, grouped like
// the Differences list), installs waiting in the queue, or addon updates
// found by the last CurseForge check. The window shows
// it as a red dot on the Addons tab.
type AddonAlerts struct {
	Alert bool                  `json:"alert"`
	Games map[string]GameAlerts `json:"games"`
}

// GameAlerts are one game's counts behind AddonAlerts.
type GameAlerts struct {
	Missing int `json:"missing"`
	Extra   int `json:"extra"`
	Queue   int `json:"queue"`
	Updates int `json:"updates"` // addons with a newer CurseForge file (last check)
}

// AddonAlerts checks every registered game. A game that can't be compared
// (no backups, unreadable AddOns) only counts its queue: the dot is a hint,
// the pages show the details and errors.
func (a *App) AddonAlerts() (AddonAlerts, error) {
	out := AddonAlerts{Games: map[string]GameAlerts{}}
	cfg, err := a.b.LoadConfig()
	if err != nil {
		return out, err
	}
	for _, in := range cfg.Installs {
		var g GameAlerts
		if v, err := a.Addons(in.Name, ""); err == nil {
			if v.Chosen != "" {
				g.Missing, g.Extra = len(v.Missing), len(v.Extra)
			}
			for _, x := range v.Installed {
				if x.Update != nil && x.Update.Status == "update" {
					g.Updates++
				}
			}
		}
		if q, err := a.Queue(in.Name); err == nil {
			g.Queue = len(q)
		}
		out.Games[in.Name] = g
		if g.Missing+g.Extra+g.Queue+g.Updates > 0 {
			out.Alert = true
		}
	}
	return out, nil
}
