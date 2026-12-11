// Package addonupd finds addon updates on CurseForge without an API key.
//
// Each installed addon (folders grouped like the window shows them) is tied
// to a CurseForge project by, in order: archivum's install record (link
// installs), the .toc ## X-Curse-Project-ID, or a link the user set. For
// that project the newest RELEASE file made for this game's version
// (cffile.Newest) is compared with what is installed: by file id when
// archivum installed it from CurseForge, else by the .toc version found in
// the file's name; when neither tells, the answer is "maybe".
//
// The endpoint is undocumented: every error only marks that addon
// "unknown". Answers are cached in archivum's data folder for a while, one
// request per project, a few at a time.
package addonupd

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ItemRaro/archivum/internal/addons"
	"github.com/ItemRaro/archivum/internal/cffile"
)

// Status of one addon.
const (
	Update   = "update"   // a newer file for this game exists
	Maybe    = "maybe"    // a file exists, but the installed one can't be matched
	Current  = "current"  // the installed file is the newest one
	NoFile   = "nofile"   // CurseForge has no release for this game version
	Unlinked = "unlinked" // no CurseForge project known
	Unknown  = "unknown"  // the check failed (Err says why)
)

// Addon is one addon as the user knows it (all its folders).
type Addon struct {
	Name    string   `json:"name"`
	Main    string   `json:"main"` // main folder (key for links)
	Folders []string `json:"folders"`
	Version string   `json:"version"` // .toc version of the main folder
	ModID   int      `json:"modId"`   // CurseForge project (0 = unlinked)
	FileID  int      `json:"fileId"`  // installed CurseForge file, when archivum installed it
	Via     string   `json:"via"`     // where ModID comes from: archivum | toc | link
}

// File is the CurseForge file an addon is compared with.
type File struct {
	ID          int       `json:"id"`
	Name        string    `json:"name"`                  // displayName
	FileName    string    `json:"fileName"`              // the zip
	Created     time.Time `json:"created"`               // UTC
	Versions    []string  `json:"versions"`              // game versions
	DownloadURL string    `json:"downloadUrl,omitempty"` // API download link (built, not cached)
}

// Result is one addon's answer.
type Result struct {
	Addon
	Status string `json:"status"`
	Latest *File  `json:"latest,omitempty"`
	Err    string `json:"err,omitempty"`
	// NeedsLink: archivum can't tie the addon to a working CurseForge
	// project (none known, the id has no files, or no file for this game
	// from an id archivum didn't install itself): the user should link it.
	NeedsLink bool `json:"needsLink"`
	// Backup = the version the newest backup lists (AttachBackup).
	Backup *BackupVersion `json:"backup,omitempty"`
}

// BackupVersion compares the installed addon (AddOns folder) with a
// backup's addon list.
type BackupVersion struct {
	Backup  string `json:"backup"`  // backup file name
	Version string `json:"version"` // .toc version in the backup ("" = the backup doesn't list the addon)
	Listed  bool   `json:"listed"`  // the backup lists the addon
	Same    bool   `json:"same"`    // installed version == backup version
	// File is the CurseForge file holding the backup's version (nil =
	// unknown: no project, or no file with that version among the newest).
	File *File `json:"file,omitempty"`
}

// Addons groups an installed list (addons.Scan + install records) into
// addons and finds each one's CurseForge project. links are the user's
// (main folder in lower case -> project id); known are projects archivum
// installed from earlier whose folders changed since (no file id then).
// Order: install record > user link > known > .toc id.
func Addons(list []addons.Addon, links, known map[string]int) []Addon {
	keys := addons.GroupKeys(list)
	byKey := map[string]*Addon{}
	var order []string
	srcFile := map[string]int{} // group -> installed file id (with its mod)
	srcMod := map[string]int{}
	tocMod := map[string]int{}
	for _, a := range list {
		k := keys[strings.ToLower(a.Folder)]
		g := byKey[k]
		if g == nil {
			g = &Addon{}
			byKey[k] = g
			order = append(order, k)
		}
		g.Folders = append(g.Folders, a.Folder)
		if g.Main == "" || len(a.Folder) < len(g.Main) {
			g.Main, g.Version = a.Folder, a.Version
			g.Name = addons.CleanTitle(a.Title)
			if g.Name == "" {
				g.Name = a.Folder
			}
		}
		if s := a.Source; s != nil && s.Kind == addons.SourceCurseForge && s.ModID > 0 && srcMod[k] == 0 {
			srcMod[k], srcFile[k] = s.ModID, s.FileID
		}
		if a.CurseID > 0 && tocMod[k] == 0 {
			tocMod[k] = a.CurseID
		}
	}
	out := make([]Addon, 0, len(order))
	for _, k := range order {
		g := *byKey[k]
		sort.Strings(g.Folders)
		userLink, knownMod := 0, 0
		for _, f := range g.Folders {
			if id := links[strings.ToLower(f)]; id > 0 && userLink == 0 {
				userLink = id
			}
			if id := known[strings.ToLower(f)]; id > 0 && knownMod == 0 {
				knownMod = id
			}
		}
		// The user's link beats the .toc id: it is how a wrong or dead
		// project id in a .toc gets fixed.
		switch {
		case srcMod[k] > 0:
			g.ModID, g.FileID, g.Via = srcMod[k], srcFile[k], "archivum"
		case userLink > 0:
			g.ModID, g.Via = userLink, "link"
		case knownMod > 0:
			g.ModID, g.Via = knownMod, "archivum"
		case tocMod[k] > 0:
			g.ModID, g.Via = tocMod[k], "toc"
		}
		out = append(out, g)
	}
	sort.SliceStable(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

// Decide compares an addon with the newest file for its game: by file id
// when archivum installed it, else by the version numbers in the file's
// name against the .toc version.
func Decide(a Addon, latest cffile.Info) string {
	if a.FileID > 0 {
		if latest.FileID > a.FileID {
			return Update
		}
		return Current // same file, or the installed one is newer (a beta)
	}
	v := normVersion(a.Version)
	if len(v) < 2 {
		return Maybe
	}
	names := []string{latest.DisplayName, strings.TrimSuffix(latest.FileName, ".zip")}
	for _, s := range names {
		if strings.Contains(strings.ToLower(s), v) {
			return Current
		}
	}
	mine := versionRE.FindString(v)
	if mine == "" {
		return Maybe
	}
	want := len(strings.Split(mine, "."))
	for _, s := range names {
		for _, theirs := range versionRE.FindAllString(s, -1) {
			if len(strings.Split(theirs, ".")) != want {
				continue // e.g. a game version in the name
			}
			if compareVersions(theirs, mine) > 0 {
				return Update
			}
			return Current
		}
	}
	return Maybe
}

var versionRE = regexp.MustCompile(`[0-9]+(\.[0-9]+)+`)

// compareVersions compares dotted numbers part by part.
func compareVersions(a, b string) int {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(pa) && i < len(pb); i++ {
		x, err1 := strconv.Atoi(pa[i])
		y, err2 := strconv.Atoi(pb[i])
		if err1 != nil || err2 != nil {
			return 0
		}
		if x != y {
			if x > y {
				return 1
			}
			return -1
		}
	}
	return len(pa) - len(pb)
}

// normVersion drops the decorations addons put around a version.
func normVersion(v string) string {
	v = strings.ToLower(strings.TrimSpace(addons.CleanTitle(v)))
	v = strings.TrimLeft(v, "v#@ ")
	if strings.Contains(v, "project-version") { // unpackaged dev copy
		return ""
	}
	return v
}

// Checker runs the checks. Files is the CurseForge client; CachePath is
// the cache file ("" = no cache); TTL how long an answer is reused.
type Checker struct {
	Files     cffile.Client
	CachePath string
	TTL       time.Duration
	Workers   int
	Now       func() time.Time
}

// DefaultTTL keeps answers for 6 hours: the daily check and the page's
// button reuse them, a click on "check now" (Refresh) doesn't.
const DefaultTTL = 6 * time.Hour

// Check answers every addon for the game at build. refresh ignores the
// cache; offline only uses it (no network: addons without a cached answer
// are Unknown with an empty Err).
func (c Checker) Check(ctx context.Context, list []Addon, build string, refresh, offline bool) []Result {
	now := c.now()
	cache := c.load()
	mm := majorMinor(build)
	need := map[int]bool{}
	for _, a := range list {
		if a.ModID > 0 {
			e, ok := cache.Mods[key(a.ModID, mm)]
			age := now.Sub(e.Checked)
			if offline || (!refresh && ok && age > -time.Minute && age < c.ttl()) {
				continue
			}
			need[a.ModID] = true
		}
	}
	fresh := c.fetch(ctx, need, build, now)
	for id, e := range fresh {
		cache.Mods[key(id, mm)] = e
	}
	if len(fresh) > 0 {
		c.save(cache, now)
	}
	out := make([]Result, 0, len(list))
	for _, a := range list {
		r := Result{Addon: a}
		e, ok := cache.Mods[key(a.ModID, mm)]
		switch {
		case a.ModID <= 0:
			r.Status = Unlinked
		case !ok:
			r.Status = Unknown
		case e.Err != "":
			r.Status, r.Err = Unknown, e.Err
		case e.Latest == nil:
			r.Status = NoFile
		default:
			f := *e.Latest
			f.DownloadURL = c.Files.DownloadURL(a.ModID, f.ID) // never taken from the cache file
			r.Latest = &f
			r.Status = Decide(a, cffile.Info{FileID: f.ID, DisplayName: f.Name, FileName: f.FileName})
		}
		r.NeedsLink = needsLink(r)
		out = append(out, r)
	}
	return out
}

// needsLink: see Result.NeedsLink.
func needsLink(r Result) bool {
	switch {
	case r.Status == Unlinked:
		return true
	case r.Via == "archivum":
		return false // the file archivum installed came from that project
	case r.Status == NoFile:
		return true
	case r.Status == Unknown && r.Err == ErrNoFiles.Error():
		return true
	}
	return false
}

// compact keeps what a backup lookup needs of the project's files.
func compact(files []cffile.Info) []File {
	out := make([]File, 0, len(files))
	for _, f := range files {
		out = append(out, File{ID: f.FileID, Name: f.DisplayName, FileName: f.FileName, Created: f.Created, Versions: f.GameVersions})
	}
	return out
}

// fetch asks CurseForge about each project, Workers at a time.
func (c Checker) fetch(ctx context.Context, mods map[int]bool, build string, now time.Time) map[int]entry {
	out := map[int]entry{}
	if len(mods) == 0 {
		return out
	}
	ids := make([]int, 0, len(mods))
	for id := range mods {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	w := c.Workers
	if w <= 0 {
		w = 3
	}
	var mu sync.Mutex
	jobs := make(chan int)
	var wg sync.WaitGroup
	for i := 0; i < w && i < len(ids); i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for id := range jobs {
				e := entry{Checked: now.UTC()}
				files, err := c.Files.Files(ctx, id, cffile.MaxFiles)
				switch {
				case err != nil:
					e.Err = err.Error()
				case len(files) == 0:
					e.Err = ErrNoFiles.Error()
				}
				if f, ok := cffile.Newest(files, build, false); ok {
					e.Latest = &File{ID: f.FileID, Name: f.DisplayName, FileName: f.FileName, Created: f.Created,
						Versions: f.GameVersions}
				}
				e.Files = compact(files)
				mu.Lock()
				out[id] = e
				mu.Unlock()
			}
		}()
	}
	for _, id := range ids {
		select {
		case jobs <- id:
		case <-ctx.Done():
		}
	}
	close(jobs)
	wg.Wait()
	// a canceled check isn't an answer worth caching
	if ctx.Err() != nil {
		for id, e := range out {
			if e.Err != "" {
				delete(out, id)
			}
		}
	}
	return out
}

// Count tells how many results have a newer file (Update).
func Count(rs []Result) (updates, maybe int) {
	for _, r := range rs {
		switch r.Status {
		case Update:
			updates++
		case Maybe:
			maybe++
		}
	}
	return updates, maybe
}

// ---- cache --------------------------------------------------------------

type entry struct {
	Checked time.Time `json:"checked"`
	Latest  *File     `json:"latest,omitempty"`
	Err     string    `json:"err,omitempty"`
	// Files are the project's newest files (any game version, betas too):
	// where the file of a backup's version is looked up.
	Files []File `json:"files,omitempty"`
}

type cacheFile struct {
	Saved time.Time        `json:"saved"`
	Mods  map[string]entry `json:"mods"` // "<mod>@<major.minor>"
}

// maxCache caps the cache file read (a few hundred addons fit easily).
const maxCache = 4 << 20

func key(mod int, mm string) string { return strconv.Itoa(mod) + "@" + mm }

func majorMinor(build string) string {
	p := strings.Split(strings.TrimSpace(build), ".")
	if len(p) < 2 {
		return build
	}
	return p[0] + "." + p[1]
}

func (c Checker) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

func (c Checker) ttl() time.Duration {
	if c.TTL > 0 {
		return c.TTL
	}
	return DefaultTTL
}

// load reads the cache; a missing or broken file is an empty cache.
func (c Checker) load() cacheFile {
	cf := cacheFile{Mods: map[string]entry{}}
	if c.CachePath == "" {
		return cf
	}
	st, err := os.Stat(c.CachePath)
	if err != nil || st.Size() > maxCache {
		return cf
	}
	raw, err := os.ReadFile(c.CachePath)
	if err != nil || json.Unmarshal(raw, &cf) != nil || cf.Mods == nil {
		return cacheFile{Mods: map[string]entry{}}
	}
	return cf
}

// save writes the cache (best effort: a lost cache only costs requests).
func (c Checker) save(cf cacheFile, now time.Time) {
	if c.CachePath == "" {
		return
	}
	// forget answers older than a week (projects no longer installed)
	for k, e := range cf.Mods {
		if now.Sub(e.Checked) > 7*24*time.Hour {
			delete(cf.Mods, k)
		}
	}
	cf.Saved = now.UTC()
	raw, err := json.MarshalIndent(cf, "", "  ")
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(c.CachePath), 0o700); err != nil {
		return
	}
	tmp := c.CachePath + ".tmp"
	if err := os.WriteFile(tmp, append(raw, '\n'), 0o600); err != nil {
		return
	}
	if err := os.Rename(tmp, c.CachePath); err != nil {
		_ = os.Remove(tmp)
	}
}

// ErrNoFiles: CurseForge lists no file at all for the project (most
// likely a wrong project id).
var ErrNoFiles = errors.New("CurseForge has no files for this project id")

// ErrNoUpdate is returned when an addon asked to update has nothing newer.
var ErrNoUpdate = errors.New("no newer file for this game version")
