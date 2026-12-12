// Package backup creates, lists, restores and prunes WTF snapshots.
package backup

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ItemRaro/archivum/internal/addons"
	"github.com/ItemRaro/archivum/internal/archive"
	"github.com/ItemRaro/archivum/internal/config"
	"github.com/ItemRaro/archivum/internal/gameinstall"
	"github.com/ItemRaro/archivum/internal/wtf"
)

// Kinds of snapshot. Auto snapshots are taken by archivum itself before a
// destructive operation and are pruned separately from manual ones.
const (
	KindManual     = "manual"
	KindPreRestore = "prerestore"
	// KindExit is taken by the tray app when the game closes: the rollback
	// point before queued addon installs. Pruned with the automatic ones,
	// but synced like a manual backup (see Synced).
	KindExit = "exit"
)

// Synced reports whether backups of this kind go to the remote. Safety
// backups (prerestore) stay on the PC that took them.
func Synced(kind string) bool { return kind == KindManual || kind == KindExit }

const timeLayout = "2006-01-02_150405Z"

// Manifest is stored as archivum.json inside every archive.
type Manifest struct {
	Format      int            `json:"format"`
	Tool        string         `json:"tool"`
	Created     time.Time      `json:"created"`
	Kind        string         `json:"kind"`
	Note        string         `json:"note,omitempty"`
	Flavor      string         `json:"flavor"`
	Product     string         `json:"product,omitempty"`
	GameVersion string         `json:"game_version,omitempty"`
	Accounts    []string       `json:"accounts"`
	BattleTag   string         `json:"battletag,omitempty"`
	Characters  []string       `json:"characters"`
	Addons      []addons.Addon `json:"addons"`
	WTFHash     string         `json:"wtf_hash"`
	Files       int            `json:"files"`
	Ignored     []string       `json:"ignored,omitempty"` // files of other types left out (see wtf.IsGameFile)
	Machine     string         `json:"machine,omitempty"` // informational only
	// Device / DeviceName: the archivum install (config.Device) that made
	// the backup, so backups from other PCs can be told apart. Empty in
	// backups made before 0.6 (Machine is the only hint there).
	Device     string `json:"device,omitempty"`
	DeviceName string `json:"device_name,omitempty"`
}

// Name is the parsed form of a backup filename:
//
//	<flavor>_<YYYY-MM-DD_HHMMSS>Z[_auto-<kind>].tar.gz
//	forever_2026-11-27_173012Z.tar.gz
//
// The time is UTC, so names sort by date on every machine and in every
// time zone. Accounts, characters and the BattleTag live in the
// archivum.json inside the archive, not in the name.
type Name struct {
	Flavor string
	Time   time.Time
	Kind   string
}

func (n Name) String() string {
	s := n.Flavor + "_" + n.Time.UTC().Format(timeLayout)
	if n.Kind != "" && n.Kind != KindManual {
		s += "_auto-" + n.Kind
	}
	return s + ".tar.gz"
}

var (
	reName = regexp.MustCompile(`^([a-z0-9_]+?)_(\d{4}-\d{2}-\d{2}_\d{6}Z)(?:_auto-([a-z]+))?\.tar\.gz$`)
	// Names written by archivum 0.1.x: <flavor>_wtf_<time>_<account>[_auto-<kind>].tar.gz
	reLegacyName = regexp.MustCompile(`^([a-z0-9_]+)_wtf_(\d{4}-\d{2}-\d{2}_\d{6}Z)_[^_/\\]+(?:_auto-([a-z]+))?\.tar\.gz$`)
)

// ParseName parses a backup filename (base name only), in the current or
// the 0.1.x format.
func ParseName(s string) (Name, bool) {
	m := reName.FindStringSubmatch(s)
	if m == nil {
		m = reLegacyName.FindStringSubmatch(s)
	}
	if m == nil {
		return Name{}, false
	}
	t, err := time.Parse(timeLayout, m[2])
	if err != nil {
		return Name{}, false
	}
	kind := m[3]
	if kind == "" {
		kind = KindManual
	}
	return Name{Flavor: m[1], Time: t, Kind: kind}, true
}

// Entry is a backup file on disk.
type Entry struct {
	Path string
	Name Name
}

// Service operates on one install.
type Service struct {
	Cfg     *config.Config
	Inst    gameinstall.Install
	Version string
	Now     func() time.Time
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// Dir is where this flavor's backups live. Keyed by flavor (not the
// install's local name) so the same folder works on every machine.
func (s *Service) Dir() string { return filepath.Join(s.Cfg.BackupDir, s.Inst.Flavor) }

// AddonManifestPath is WTF/archivum/addons.json.
func (s *Service) AddonManifestPath() string {
	return filepath.Join(s.Inst.WTFDir(), wtf.ManifestDir, "addons.json")
}

// RefreshAddonManifest scans Interface/AddOns and writes the result into
// WTF/archivum/addons.json, so every snapshot (and later every sync)
// carries the list of addons this configuration expects.
func (s *Service) RefreshAddonManifest() ([]addons.Addon, error) {
	return s.writeAddonManifest(nil, addons.Source{}, nil)
}

// RecordInstall notes in addons.json that archivum just installed folders
// from src (zip name, CurseForge link, checksum), then refreshes the list
// like RefreshAddonManifest.
func (s *Service) RecordInstall(folders []string, src addons.Source) error {
	if len(folders) == 0 {
		return nil
	}
	if src.Installed.IsZero() {
		src.Installed = s.now().UTC().Truncate(time.Second)
	}
	_, err := s.writeAddonManifest(folders, src, nil)
	return err
}

// ApplySources fills list (a fresh addons.Scan) with the install records
// of addons.json, read-only (see addons.CarrySources).
func (s *Service) ApplySources(list []addons.Addon) {
	var prev addonFile
	if old, err := os.ReadFile(s.AddonManifestPath()); err == nil && json.Unmarshal(old, &prev) == nil && prev.Flavor == s.Inst.Flavor {
		addons.CarrySources(list, prev.Addons)
	}
}

// addonFile is the content of WTF/archivum/addons.json.
type addonFile struct {
	Generated time.Time      `json:"generated"`
	Flavor    string         `json:"flavor"`
	Addons    []addons.Addon `json:"addons"`
	// Links ties addon folders (lower case) to a CurseForge project the
	// user chose, for addons whose .toc has no X-Curse-Project-ID and that
	// archivum didn't install. Kept until the user removes it.
	Links map[string]int `json:"links,omitempty"`
	// Projects keeps the CurseForge project of folders archivum installed
	// from CurseForge after their install record was dropped (the folder's
	// version changed by hand or by another tool): the file is unknown
	// then, the project isn't.
	Projects map[string]int `json:"projects,omitempty"`
}

// AddonProjects returns the CurseForge projects archivum knows from its own
// installs (folder in lower case -> project id), also for folders whose
// version changed since (their install record no longer applies).
func (s *Service) AddonProjects() map[string]int {
	var prev addonFile
	out := map[string]int{}
	if old, err := os.ReadFile(s.AddonManifestPath()); err == nil && json.Unmarshal(old, &prev) == nil && prev.Flavor == s.Inst.Flavor {
		for k, v := range prev.Projects {
			if v > 0 && k != "" {
				out[strings.ToLower(k)] = v
			}
		}
		for _, a := range prev.Addons {
			if a.Source != nil && a.Source.Kind == addons.SourceCurseForge && a.Source.ModID > 0 {
				out[strings.ToLower(a.Folder)] = a.Source.ModID
			}
		}
	}
	return out
}

// AddonLinks returns the CurseForge links the user set (folder in lower
// case -> project id); empty when there are none.
func (s *Service) AddonLinks() map[string]int {
	var prev addonFile
	out := map[string]int{}
	if old, err := os.ReadFile(s.AddonManifestPath()); err == nil && json.Unmarshal(old, &prev) == nil && prev.Flavor == s.Inst.Flavor {
		for k, v := range prev.Links {
			if v > 0 && k != "" {
				out[strings.ToLower(k)] = v
			}
		}
	}
	return out
}

// SetAddonLink ties folder to CurseForge project mod (0 = remove the
// link) and refreshes addons.json.
func (s *Service) SetAddonLink(folder string, mod int) error {
	folder = strings.ToLower(strings.TrimSpace(folder))
	if folder == "" || strings.ContainsAny(folder, `/\`) {
		return fmt.Errorf("bad addon folder %q", folder)
	}
	if mod < 0 {
		return fmt.Errorf("bad CurseForge project id %d", mod)
	}
	_, err := s.writeAddonManifest(nil, addons.Source{}, func(links map[string]int) {
		if mod == 0 {
			delete(links, folder)
		} else {
			links[folder] = mod
		}
	})
	return err
}

func (s *Service) writeAddonManifest(installed []string, src addons.Source, editLinks func(map[string]int)) ([]addons.Addon, error) {
	list, err := addons.Scan(s.Inst.AddOnsDir())
	if err != nil {
		return nil, err
	}
	if list == nil {
		list = []addons.Addon{}
	}
	p := s.AddonManifestPath()
	var prev addonFile
	havePrev := false
	if old, err := os.ReadFile(p); err == nil && json.Unmarshal(old, &prev) == nil && prev.Flavor == s.Inst.Flavor {
		havePrev = true
		addons.CarrySources(list, prev.Addons)
	}
	links := map[string]int{}
	for k, v := range prev.Links {
		if v > 0 && k != "" {
			links[strings.ToLower(k)] = v
		}
	}
	if editLinks != nil {
		editLinks(links)
	}
	if len(links) == 0 {
		links = nil
	}
	if len(installed) > 0 {
		addons.SetSource(list, installed, src)
	}
	projects := keptProjects(prev, list)
	// Only rewrite when the addon set changed, so an untouched WTF stays
	// byte-identical (no false "changed" for backups or sync).
	// Compared as saved (JSON): fields kept out of the file (Deps) must not
	// count, or every backup would rewrite it.
	if havePrev && sameJSON(prev.Addons, list) && sameLinks(prev.Links, links) && sameLinks(prev.Projects, projects) {
		return list, nil
	}
	data, err := json.MarshalIndent(addonFile{s.now().UTC(), s.Inst.Flavor, list, links, projects}, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return nil, err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o644); err != nil {
		return nil, err
	}
	return list, os.Rename(tmp, p)
}

// keptProjects: the projects of installed folders that lost their install
// record (see addonFile.Projects); folders with a record or no longer
// installed drop out.
func keptProjects(prev addonFile, list []addons.Addon) map[string]int {
	now := map[string]bool{}
	for _, a := range list {
		if a.Source == nil {
			now[strings.ToLower(a.Folder)] = true
		}
	}
	out := map[string]int{}
	for k, v := range prev.Projects {
		if k = strings.ToLower(k); v > 0 && now[k] {
			out[k] = v
		}
	}
	for _, a := range prev.Addons {
		k := strings.ToLower(a.Folder)
		if a.Source != nil && a.Source.Kind == addons.SourceCurseForge && a.Source.ModID > 0 && now[k] {
			out[k] = a.Source.ModID
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func sameLinks(a, b map[string]int) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

// sameJSON compares two addon lists the way they are saved.
func sameJSON(a, b []addons.Addon) bool {
	x, err1 := json.Marshal(a)
	y, err2 := json.Marshal(b)
	return err1 == nil && err2 == nil && bytes.Equal(x, y)
}

// ErrUnchanged is returned by Create when WTF is identical to an existing
// backup and force is false.
type ErrUnchanged struct{ Existing Entry }

func (e ErrUnchanged) Error() string {
	return "WTF has not changed since " + filepath.Base(e.Existing.Path)
}

// Create snapshots WTF. Unless force is set, it refuses (ErrUnchanged) when
// the newest backup already holds identical content.
func (s *Service) Create(kind, note string, force bool) (Entry, *Manifest, error) {
	wtfDir := wtf.Resolve(s.Inst.WTFDir())
	if st, err := os.Stat(wtfDir); err != nil || !st.IsDir() {
		return Entry{}, nil, fmt.Errorf("no WTF folder at %s (has the game been started at least once?)", wtfDir)
	}
	list, err := s.RefreshAddonManifest()
	if err != nil {
		return Entry{}, nil, fmt.Errorf("scan addons: %w", err)
	}
	hash, err := wtf.Hash(wtfDir)
	if err != nil {
		return Entry{}, nil, err
	}
	if !force {
		if entries, err := s.List(); err == nil && len(entries) > 0 {
			newest := entries[len(entries)-1]
			if m, err := ReadManifest(newest.Path); err == nil && m.WTFHash == hash {
				return Entry{}, nil, ErrUnchanged{newest}
			}
		}
	}
	accts, err := wtf.Accounts(wtfDir)
	if err != nil {
		return Entry{}, nil, err
	}
	chars, err := wtf.Characters(wtfDir)
	if err != nil {
		return Entry{}, nil, err
	}
	host, _ := os.Hostname()
	m := &Manifest{
		Format: 1, Tool: "archivum " + s.Version, Created: s.now().UTC().Truncate(time.Second),
		Kind: kind, Note: note, Flavor: s.Inst.Flavor, Product: s.Inst.Product,
		GameVersion: s.currentVersion(), Accounts: nonNil(accts), BattleTag: s.Inst.BattleTag,
		Addons: list, WTFHash: hash, Machine: host, Characters: []string{},
	}
	if s.Cfg != nil && s.Cfg.Device != nil {
		m.Device, m.DeviceName = s.Cfg.Device.ID, s.Cfg.Device.Name
	}
	for _, c := range chars {
		m.Characters = append(m.Characters, c.Account+"/"+c.ID())
	}
	m.Files, m.Ignored, err = countFiles(wtfDir)
	if err != nil {
		return Entry{}, nil, err
	}

	name := Name{Flavor: s.Inst.Flavor, Time: m.Created, Kind: kind}
	dst := filepath.Join(s.Dir(), name.String())
	for {
		if _, err := os.Stat(dst); errors.Is(err, os.ErrNotExist) {
			break
		}
		name.Time = name.Time.Add(time.Second)
		m.Created = name.Time
		dst = filepath.Join(s.Dir(), name.String())
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return Entry{}, nil, err
	}
	if err := archive.Create(dst, data, wtfDir, "WTF", skipNonGame); err != nil {
		return Entry{}, nil, err
	}
	return Entry{Path: dst, Name: name}, m, nil
}

// skipNonGame keeps files archivum doesn't manage out of archives.
func skipNonGame(rel string, isDir bool) bool { return !isDir && !wtf.IsGameFile(rel) }

// currentVersion re-reads .build.info so snapshots record the build that
// actually wrote the files, not the one seen at registration.
func (s *Service) currentVersion() string {
	in, err := gameinstall.Detect(s.Inst.Exe, s.Inst.Flavor)
	if err == nil && in.Version != "" {
		return in.Version
	}
	return s.Inst.Version
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// countFiles counts the game files under dir and lists the regular files of
// other types, which backups leave out.
func countFiles(dir string) (n int, ignored []string, err error) {
	err = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		rel, rerr := filepath.Rel(dir, p)
		if rerr != nil {
			return rerr
		}
		rel = filepath.ToSlash(rel)
		if wtf.IsGameFile(rel) {
			n++
		} else {
			ignored = append(ignored, rel)
		}
		return nil
	})
	return n, ignored, err
}

// ReadManifest reads and decodes archivum.json from a backup.
func ReadManifest(p string) (*Manifest, error) {
	data, err := archive.ReadManifest(p)
	if err != nil {
		return nil, err
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("%s: bad manifest: %w", filepath.Base(p), err)
	}
	return &m, nil
}

// List returns this flavor's backups, oldest first.
func (s *Service) List() ([]Entry, error) {
	entries, err := os.ReadDir(s.Dir())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Entry
	for _, e := range entries {
		n, ok := ParseName(e.Name())
		if !ok || e.IsDir() || n.Flavor != s.Inst.Flavor {
			continue
		}
		out = append(out, Entry{Path: filepath.Join(s.Dir(), e.Name()), Name: n})
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].Name.Time.Equal(out[j].Name.Time) {
			return out[i].Name.Time.Before(out[j].Name.Time)
		}
		return out[i].Path < out[j].Path
	})
	return out, nil
}

// Resolve turns a user reference into a backup. Accepted forms:
//
//	latest      newest manual backup
//	undo        newest automatic pre-restore backup
//	N           Nth newest backup as numbered by `archivum list` (1 = newest)
//	<file>      a filename in the backup dir, or any path to an archive
func (s *Service) Resolve(ref string) (Entry, error) {
	entries, err := s.List()
	if err != nil {
		return Entry{}, err
	}
	pick := func(kind string) (Entry, error) {
		for i := len(entries) - 1; i >= 0; i-- {
			if entries[i].Name.Kind == kind {
				return entries[i], nil
			}
		}
		return Entry{}, fmt.Errorf("no %s backups for %s in %s", kind, s.Inst.Flavor, s.Dir())
	}
	switch ref {
	case "", "latest":
		return pick(KindManual)
	case "undo":
		return pick(KindPreRestore)
	}
	if n, err := strconv.Atoi(ref); err == nil {
		if n < 1 || n > len(entries) {
			return Entry{}, fmt.Errorf("backup #%d does not exist (have %d)", n, len(entries))
		}
		return entries[len(entries)-n], nil
	}
	for _, cand := range []string{ref, filepath.Join(s.Dir(), ref)} {
		if st, err := os.Stat(cand); err == nil && !st.IsDir() {
			abs, _ := filepath.Abs(cand)
			n, _ := ParseName(filepath.Base(abs))
			return Entry{Path: abs, Name: n}, nil
		}
	}
	return Entry{}, fmt.Errorf("no backup matches %q (try: archivum list)", ref)
}

// RestoreOptions control what Restore touches.
type RestoreOptions struct {
	Char string // only this character (Name, Realm/Name, Acct/Realm/Name)
	// Addons: only these addons' SavedVariables (account + characters).
	// Each name is an AddonSettings key or name, or a folder of one: a
	// multi-folder addon comes back whole.
	Addons []string
	// Conf: with Addons, also the backup's own game config (see
	// wtf.IsMachineConfig: Config.wtf = graphics, sound; gamepad files).
	Conf   bool
	NoConf bool // keep this PC's own game config (see wtf.IsMachineConfig)
	DryRun bool
	Force  bool // allow restoring a backup from another flavor
}

// RestoreResult summarizes a restore.
type RestoreResult struct {
	Manifest   *Manifest
	PreRestore *Entry // safety snapshot taken first (nil if not needed)
	Written    int
	Removed    int
	Ignored    []string // archive entries of other file types, never written
	Scope      string
	// Addons the backup expects that are missing, older than in the backup,
	// or of a version that can't be compared (see addons.Check). Empty when
	// the backup has no addon list or Interface/AddOns can't be read.
	AddonChanges []addons.Change
}

// Restore applies a backup to WTF. A safety snapshot of the current WTF is
// always taken first (restorable with `archivum restore undo`).
func (s *Service) Restore(e Entry, opt RestoreOptions) (*RestoreResult, error) {
	m, err := ReadManifest(e.Path)
	if err != nil {
		return nil, err
	}
	if m.Flavor != s.Inst.Flavor && !opt.Force {
		return nil, fmt.Errorf("backup is for %q but this game is %q (use --force to restore anyway)", m.Flavor, s.Inst.Flavor)
	}
	files, err := archive.List(e.Path)
	if err != nil {
		return nil, err
	}
	var rels []string
	res := &RestoreResult{Manifest: m}
	for _, f := range files {
		rel, ok := strings.CutPrefix(f.Name, "WTF/")
		switch {
		case !ok:
			res.Ignored = append(res.Ignored, f.Name)
		case wtf.IsGameFile(rel):
			rels = append(rels, rel)
		default:
			res.Ignored = append(res.Ignored, rel)
		}
	}

	// Work out the scope.
	var charPrefix string
	if opt.Char != "" {
		var hits []wtf.Character
		for _, c := range wtf.CharactersFromPaths(rels) {
			if c.Matches(opt.Char) {
				hits = append(hits, c)
			}
		}
		switch len(hits) {
		case 0:
			return nil, fmt.Errorf("character %q is not in this backup (it has: %s)", opt.Char, strings.Join(m.Characters, ", "))
		case 1:
			charPrefix = hits[0].Rel() + "/"
		default:
			var ids []string
			for _, h := range hits {
				ids = append(ids, h.Account+"/"+h.ID())
			}
			return nil, fmt.Errorf("%q is ambiguous: %s", opt.Char, strings.Join(ids, ", "))
		}
	}
	var only map[string]bool // addon folders (lower case), nil = all
	var picked []string
	if len(opt.Addons) > 0 {
		only, picked, err = expandAddons(addonSettings(rels, m.Addons), opt.Addons)
		if err != nil {
			return nil, err
		}
	}
	withConf := only != nil && opt.Conf && !opt.NoConf && charPrefix == ""
	selected := func(rel string) bool {
		if !wtf.IsGameFile(rel) {
			return false
		}
		if charPrefix != "" && !strings.HasPrefix(rel, charPrefix) {
			return false
		}
		if only != nil && !only[strings.ToLower(wtf.AddonSVName(rel))] &&
			(!withConf || !wtf.IsMachineConfig(rel)) {
			return false
		}
		if opt.NoConf && wtf.IsMachineConfig(rel) {
			return false
		}
		return true
	}
	var chosen []string
	for _, r := range rels {
		if selected(r) {
			chosen = append(chosen, r)
		}
	}
	switch {
	case only != nil && charPrefix != "":
		res.Scope = fmt.Sprintf("%s SavedVariables of %s", addonList(picked), strings.TrimSuffix(charPrefix, "/"))
	case only != nil:
		res.Scope = addonList(picked) + " SavedVariables (account + all characters)"
		if withConf {
			res.Scope += " + the backup's game config (Config.wtf: graphics, sound; gamepad)"
		}
	case charPrefix != "":
		res.Scope = "character " + strings.TrimSuffix(charPrefix, "/")
	default:
		res.Scope = "entire WTF"
		if opt.NoConf {
			res.Scope += " (keeping this PC's game config: Config.wtf, gamepad)"
		}
	}
	if len(chosen) == 0 {
		return nil, fmt.Errorf("nothing in this backup matches %s", res.Scope)
	}

	// Replace a whole tree (full WTF or one character dir) or just files?
	wtfDir := wtf.Resolve(s.Inst.WTFDir())
	replaceTree := only == nil
	treeRoot := wtfDir
	if charPrefix != "" {
		treeRoot = wtf.Resolve(filepath.Join(wtfDir, filepath.FromSlash(strings.TrimSuffix(charPrefix, "/"))))
	}
	if replaceTree {
		cur, err := listTree(treeRoot)
		if err != nil {
			return nil, err
		}
		want := map[string]bool{}
		for _, r := range chosen {
			want[strings.TrimPrefix(r, charPrefix)] = true
		}
		for _, c := range cur {
			keptConfig := opt.NoConf && charPrefix == "" && wtf.IsMachineConfig(c)
			if !want[c] && !keptConfig {
				res.Removed++
			}
		}
	}
	res.Written = len(chosen)
	// The addons this configuration expects, checked against what is
	// installed. Done in the plan, so --dry-run shows it before anything
	// changes. Interface/AddOns isn't touched by a restore.
	if installed, err := addons.Scan(s.Inst.AddOnsDir()); err == nil {
		res.AddonChanges, _ = addons.Check(m.Addons, installed)
	}
	if opt.DryRun {
		return res, nil
	}

	// Safety snapshot of the current state.
	if st, err := os.Stat(wtfDir); err == nil && st.IsDir() {
		// Always written (force) so `restore undo` reliably means "the state
		// right before the last restore", even if a manual backup matches.
		pre, _, err := s.Create(KindPreRestore, "before restoring "+filepath.Base(e.Path), true)
		if err != nil {
			return nil, fmt.Errorf("safety backup failed, nothing was restored: %w", err)
		}
		res.PreRestore = &pre
	}

	if !replaceTree {
		_, err := archive.Extract(e.Path, wtfDir, func(name string) (string, bool) {
			rel, ok := strings.CutPrefix(name, "WTF/")
			return rel, ok && selected(rel)
		})
		if err != nil {
			return nil, err
		}
	} else if err := s.swapTree(e.Path, treeRoot, charPrefix, selected, opt.NoConf && charPrefix == ""); err != nil {
		return nil, err
	}

	return res, nil
}

// addonList names the addons of a custom restore: "A", "A, B" or
// "3 addons (A, B, C)".
func addonList(names []string) string {
	if len(names) <= 2 {
		return strings.Join(names, ", ")
	}
	return fmt.Sprintf("%d addons (%s)", len(names), strings.Join(names, ", "))
}

// swapTree extracts the selected files into a staging dir next to treeRoot
// and then swaps it in with renames, so the target is never half-written.
func (s *Service) swapTree(src, treeRoot, charPrefix string, selected func(string) bool, keepMachineConf bool) (err error) {
	stamp := strconv.FormatInt(s.now().UnixNano(), 36)
	parent := filepath.Dir(treeRoot)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	stage := filepath.Join(parent, ".archivum-restore-"+stamp)
	old := filepath.Join(parent, ".archivum-old-"+stamp)
	defer func() {
		// The stage is gone after a successful swap; this only cleans up
		// after a failure.
		if rerr := os.RemoveAll(stage); rerr != nil {
			err = errors.Join(err, fmt.Errorf("could not remove staging folder %s: %w", stage, rerr))
		}
	}()

	if err := os.MkdirAll(stage, 0o755); err != nil {
		return err
	}
	_, err = archive.Extract(src, stage, func(name string) (string, bool) {
		rel, ok := strings.CutPrefix(name, "WTF/")
		if !ok || !selected(rel) {
			return "", false
		}
		return strings.TrimPrefix(rel, charPrefix), true
	})
	if err != nil {
		return fmt.Errorf("extract failed, WTF untouched: %w", err)
	}
	if keepMachineConf {
		// Keep this PC's own game config: copy the current files into the
		// stage (the archive's copies were never extracted).
		cur, err := os.ReadDir(treeRoot)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		for _, d := range cur {
			if !d.Type().IsRegular() || !wtf.IsMachineConfig(d.Name()) {
				continue
			}
			if err := copyFile(filepath.Join(treeRoot, d.Name()), filepath.Join(stage, d.Name())); err != nil {
				return fmt.Errorf("could not keep %s, WTF untouched: %w", d.Name(), err)
			}
		}
	}
	// Done after extraction, so nothing from the archive is ever written
	// through a carried-over link.
	if err := carryOver(treeRoot, stage); err != nil {
		return fmt.Errorf("could not keep unmanaged files, WTF untouched: %w", err)
	}
	hadOld := false
	if _, err := os.Stat(treeRoot); err == nil {
		if err := os.Rename(treeRoot, old); err != nil {
			return fmt.Errorf("cannot move current folder aside, WTF untouched: %w", err)
		}
		hadOld = true
	}
	if err := os.Rename(stage, treeRoot); err != nil {
		if hadOld {
			if rerr := os.Rename(old, treeRoot); rerr != nil {
				return fmt.Errorf("restore failed (%v) and rollback failed (%v): your previous WTF is at %s", err, rerr, old)
			}
		}
		return fmt.Errorf("restore failed, previous WTF put back: %w", err)
	}
	if hadOld {
		return os.RemoveAll(old)
	}
	return nil
}

// carryOver copies what archivum doesn't manage from the current tree into
// the staging folder, so replacing a folder never deletes it: files of
// other types (see wtf.IsGameFile) and symlinks the user made. Entries the
// backup already provides win.
func carryOver(treeRoot, stage string) error {
	err := filepath.WalkDir(treeRoot, func(p string, d os.DirEntry, err error) error {
		if errors.Is(err, os.ErrNotExist) && p == treeRoot {
			return filepath.SkipAll
		}
		if err != nil || p == treeRoot || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(treeRoot, p)
		if err != nil {
			return err
		}
		symlink := d.Type()&os.ModeSymlink != 0
		if !symlink && (!d.Type().IsRegular() || wtf.IsGameFile(filepath.ToSlash(rel))) {
			return nil
		}
		dst := filepath.Join(stage, rel)
		if _, err := os.Lstat(dst); err == nil {
			return nil
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		if symlink {
			target, err := os.Readlink(p)
			if err != nil {
				return err
			}
			return os.Symlink(target, dst)
		}
		return copyFile(p, dst)
	})
	return err
}

func copyFile(src, dst string) (err error) {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, in.Close()) }()
	st, err := in.Stat()
	if err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, st.Mode().Perm())
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	err = errors.Join(err, out.Close())
	if err == nil {
		_ = os.Chtimes(dst, st.ModTime(), st.ModTime())
	}
	return err
}

// listTree lists the game files under root (what a restore replaces).
func listTree(root string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if errors.Is(err, os.ErrNotExist) {
			return filepath.SkipAll
		}
		if err != nil {
			return err
		}
		if d.Type().IsRegular() {
			rel, _ := filepath.Rel(root, p)
			if rel = filepath.ToSlash(rel); wtf.IsGameFile(rel) {
				out = append(out, rel)
			}
		}
		return nil
	})
	return out, err
}

// Retention says which backups Prune deletes. Manual and automatic
// backups are counted separately.
//
//   - Days == 0: the keep counts are a CAP -- only the newest KeepManual /
//     KeepAuto stay.
//   - Days > 0: backups are kept for Days days and the keep counts become
//     a FLOOR -- a backup goes only when it is older than Days AND not one
//     of the newest N of its kind, so a long break from the game never
//     wipes every backup.
type Retention struct {
	KeepManual, KeepAuto int
	Days                 int
	Now                  time.Time // zero = time.Now()
}

// Prune deletes the backups the retention rules drop. Returns them.
func (s *Service) Prune(r Retention, dryRun bool) ([]Entry, error) {
	entries, err := s.List()
	if err != nil {
		return nil, err
	}
	var manual, auto []Entry
	for _, e := range entries {
		if e.Name.Kind == KindManual {
			manual = append(manual, e)
		} else {
			auto = append(auto, e)
		}
	}
	if r.Now.IsZero() {
		r.Now = time.Now()
	}
	drop := append(r.drop(manual, r.KeepManual), r.drop(auto, r.KeepAuto)...)
	if dryRun {
		return drop, nil
	}
	for _, e := range drop {
		if err := os.Remove(e.Path); err != nil {
			return nil, err
		}
	}
	return drop, nil
}

// drop picks the entries of one kind (oldest first, as List sorts them)
// that the rules delete.
func (r Retention) drop(list []Entry, keep int) []Entry {
	if keep < 0 || len(list) <= keep {
		return nil
	}
	old := list[:len(list)-keep]
	if r.Days <= 0 {
		return old
	}
	cut := r.Now.Add(-time.Duration(r.Days) * 24 * time.Hour)
	var out []Entry
	for _, e := range old {
		if e.Name.Time.Before(cut) {
			out = append(out, e)
		}
	}
	return out
}

// CharName extracts the display name from "Acct/Realm/Name".
func CharName(id string) string { return path.Base(id) }
