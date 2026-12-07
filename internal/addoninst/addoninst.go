// Package addoninst installs addons from .zip files into Interface/AddOns
// and uninstalls them. Archives are UNTRUSTED (downloaded by the user):
//
//   - the whole zip is checked before anything is written: no absolute
//     paths, no "..", no symlinks or special files, no duplicate names
//     (case-insensitive, Windows), file count and size limits;
//   - every top-level entry must be a folder with its own .toc
//     (<Folder>.toc or <Folder>_<flavor>.toc), Blizzard_* is refused;
//   - files are extracted into a temp dir next to AddOns (same disk), with
//     the real byte counts enforced (declared sizes can lie), then each
//     folder is renamed into place;
//   - folders that get replaced, and uninstalled folders, are MOVED to a
//     trash dir next to AddOns (Interface/archivum-trash/<time>/), not
//     deleted, so every change can be undone; PruneTrash empties trash
//     dirs older than the user's opt-in trash retention. WTF is never
//     touched.
//
// Refusing to run while the game is open is the caller's job.
package addoninst

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/ItemRaro/archivum/internal/addons"
)

// Limits bound what one zip may unpack to.
type Limits struct {
	MaxFiles int   // entries (files + dirs)
	MaxTotal int64 // uncompressed bytes, all files
	MaxFile  int64 // uncompressed bytes, one file
}

// DefaultLimits fit the biggest real addon packs (ElvUI, DBM, WeakAuras are
// a few thousand files and well under 100 MB) with a wide margin.
var DefaultLimits = Limits{MaxFiles: 20000, MaxTotal: 1 << 30, MaxFile: 256 << 20}

// TrashName is the folder next to AddOns that holds moved-away addons.
const TrashName = "archivum-trash"

// Plan is what a zip would install.
type Plan struct {
	Folders []string       // top-level addon folders in the zip, sorted
	Addons  []addons.Addon // their .toc data (same order as Folders)
	Replace []string       // folders that already exist in AddOns
	// Interfaces holds, per folder (same order as Folders), the
	// "## Interface" values of every .toc the game could load from it
	// (<Folder>.toc and <Folder>_<flavor>.toc files).
	Interfaces [][]string
	Files      int   // regular files in the zip
	Size       int64 // their uncompressed size
	entries    map[string]*zip.File
}

// ErrExists is returned by Install when folders would be replaced and the
// caller didn't allow it.
var ErrExists = errors.New("addon folders already installed")

// Title names the zip for the user. Packs ship one main addon plus modules
// (EllesmereUI + EllesmereUI_Options, DBM-Core + DBM-GUI, ...): the main
// folder is the one the others depend on (## Dependencies) or that starts
// their names; ties go to the shorter name, then A-Z. Its .toc title is
// used (the folder name when there is none). Folders that don't belong
// together are all named: "Alpha + Zeta" (at most 3, then "...").
func (p Plan) Title() string {
	if len(p.Folders) == 0 {
		return ""
	}
	name := func(i int) string {
		if i < len(p.Addons) && strings.TrimSpace(p.Addons[i].Title) != "" {
			return strings.TrimSpace(p.Addons[i].Title)
		}
		return p.Folders[i]
	}
	best, bestScore := 0, -1
	for i, f := range p.Folders {
		score := 0
		for j, g := range p.Folders {
			if i == j {
				continue
			}
			if strings.HasPrefix(strings.ToLower(g), strings.ToLower(f)) {
				score++
			}
			if j < len(p.Addons) && slices.ContainsFunc(p.Addons[j].Deps, func(d string) bool { return strings.EqualFold(d, f) }) {
				score++
			}
		}
		if score > bestScore || (score == bestScore && len(f) < len(p.Folders[best])) {
			best, bestScore = i, score
		}
	}
	if bestScore > 0 || len(p.Folders) == 1 {
		return name(best)
	}
	var names []string
	for i := range p.Folders {
		if i == 3 {
			names = append(names, "...")
			break
		}
		names = append(names, name(i))
	}
	return strings.Join(names, " + ")
}

// entryName validates one zip entry name and returns it cleaned ("a/b").
func entryName(raw string) (string, error) {
	n := raw
	if strings.Contains(n, "\\") {
		return "", fmt.Errorf("zip entry %q: backslash in name", raw)
	}
	if strings.HasPrefix(n, "/") || (len(n) >= 2 && n[1] == ':') {
		return "", fmt.Errorf("zip entry %q: absolute path", raw)
	}
	n = strings.TrimSuffix(n, "/")
	if n == "" || !fs.ValidPath(n) || path.Clean(n) != n {
		return "", fmt.Errorf("zip entry %q: invalid path", raw)
	}
	for _, part := range strings.Split(n, "/") {
		if strings.ContainsAny(part, "\x00:*?\"<>|") || strings.TrimRight(part, ". ") != part {
			return "", fmt.Errorf("zip entry %q: name not valid on Windows", raw)
		}
	}
	return n, nil
}

// Inspect validates the whole zip and reads the addon list, writing nothing.
// addonsDir is used only to report which folders would be replaced.
func Inspect(zipPath, addonsDir string, lim Limits) (p Plan, err error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return Plan{}, err
	}
	defer func() { err = errors.Join(err, zr.Close()) }()
	return inspect(&zr.Reader, addonsDir, lim)
}

func inspect(zr *zip.Reader, addonsDir string, lim Limits) (Plan, error) {
	p := Plan{entries: map[string]*zip.File{}}
	if len(zr.File) > lim.MaxFiles {
		return Plan{}, fmt.Errorf("zip has %d entries, limit %d", len(zr.File), lim.MaxFiles)
	}
	seen := map[string]bool{} // lower-case names, files and dirs
	tops := map[string]bool{}
	for _, f := range zr.File {
		if strings.HasPrefix(f.Name, "__MACOSX/") {
			continue // macOS resource forks: not part of the addon
		}
		n, err := entryName(f.Name)
		if err != nil {
			return Plan{}, err
		}
		mode := f.Mode()
		isDir := mode.IsDir() || strings.HasSuffix(f.Name, "/")
		if !isDir && !mode.IsRegular() {
			return Plan{}, fmt.Errorf("zip entry %q: not a regular file (%s)", f.Name, mode.Type())
		}
		top, _, nested := strings.Cut(n, "/")
		if !nested && !isDir {
			return Plan{}, fmt.Errorf("zip entry %q: files must be inside an addon folder", f.Name)
		}
		if strings.HasPrefix(top, ".") || strings.HasPrefix(strings.ToLower(top), "blizzard_") {
			return Plan{}, fmt.Errorf("zip entry %q: %q is not an addon folder archivum installs", f.Name, top)
		}
		low := strings.ToLower(n)
		if seen[low] && !isDir {
			return Plan{}, fmt.Errorf("zip entry %q: duplicate name", f.Name)
		}
		seen[low] = true
		tops[top] = true
		if isDir {
			if _, ok := p.entries[low]; ok && p.entries[low] != nil {
				return Plan{}, fmt.Errorf("zip entry %q: duplicate name", f.Name)
			}
			p.entries[low] = nil
			continue
		}
		if f.UncompressedSize64 > uint64(lim.MaxFile) {
			return Plan{}, fmt.Errorf("zip entry %q: %d bytes, limit %d", f.Name, f.UncompressedSize64, lim.MaxFile)
		}
		p.Size += int64(f.UncompressedSize64)
		if p.Size > lim.MaxTotal {
			return Plan{}, fmt.Errorf("zip unpacks to more than %d bytes", lim.MaxTotal)
		}
		p.Files++
		p.entries[low] = f
	}
	// A file can't also be a folder ("a/b" file and "a/b/c"), whatever the
	// entry order.
	for n := range p.entries {
		for d := path.Dir(n); d != "."; d = path.Dir(d) {
			if f, ok := p.entries[d]; ok && f != nil {
				return Plan{}, fmt.Errorf("zip entry %q: %q is a file and a folder", n, d)
			}
		}
	}
	// Two top folders differing only in case would collide on Windows.
	lowTops := map[string]string{}
	for t := range tops {
		if o, ok := lowTops[strings.ToLower(t)]; ok {
			return Plan{}, fmt.Errorf("zip has folders %q and %q (same name on Windows)", o, t)
		}
		lowTops[strings.ToLower(t)] = t
		p.Folders = append(p.Folders, t)
	}
	if len(p.Folders) == 0 {
		return Plan{}, errors.New("zip has no addon folders")
	}
	sort.Strings(p.Folders)
	existing := map[string]string{}
	if des, err := os.ReadDir(addonsDir); err == nil {
		for _, de := range des {
			existing[strings.ToLower(de.Name())] = de.Name()
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return Plan{}, err
	}
	for _, t := range p.Folders {
		toc := tocIn(p.entries, t)
		if toc == nil {
			return Plan{}, fmt.Errorf("folder %q in the zip has no %s.toc: not an addon", t, t)
		}
		a, err := readTOC(toc)
		if err != nil {
			return Plan{}, fmt.Errorf("%s: %w", toc.Name, err)
		}
		a.Folder = t
		p.Addons = append(p.Addons, a)
		var ifaces []string
		for _, f := range tocsIn(p.entries, t) {
			ta, err := readTOC(f)
			if err != nil {
				return Plan{}, fmt.Errorf("%s: %w", f.Name, err)
			}
			if ta.Interface != "" {
				ifaces = append(ifaces, ta.Interface)
			}
		}
		p.Interfaces = append(p.Interfaces, ifaces)
		if name, ok := existing[strings.ToLower(t)]; ok {
			p.Replace = append(p.Replace, name)
		}
	}
	return p, nil
}

// tocIn finds <Folder>.toc or <Folder>_<x>.toc / <Folder>-<x>.toc directly
// inside the top folder (same rule as addons.Scan).
func tocIn(entries map[string]*zip.File, folder string) *zip.File {
	tocs := tocsIn(entries, folder)
	if len(tocs) == 0 {
		return nil
	}
	return tocs[0]
}

// maxTOCs caps how many .toc files of one folder are read (real addons
// ship one per game flavor, under ten).
const maxTOCs = 32

// tocsIn lists the folder's .toc files the game may load: <Folder>.toc
// first, then <Folder>_<x>.toc / <Folder>-<x>.toc sorted by name (at most
// maxTOCs).
func tocsIn(entries map[string]*zip.File, folder string) []*zip.File {
	low := strings.ToLower(folder)
	var exact *zip.File
	var cands []string
	for n, f := range entries {
		if f == nil || path.Dir(n) != low || path.Ext(n) != ".toc" {
			continue
		}
		base := strings.TrimSuffix(path.Base(n), ".toc")
		if base == low {
			exact = f
			continue
		}
		if len(base) > len(low) && base[:len(low)] == low && (base[len(low)] == '_' || base[len(low)] == '-') {
			cands = append(cands, n)
		}
	}
	sort.Strings(cands)
	var out []*zip.File
	if exact != nil {
		out = append(out, exact)
	}
	for _, n := range cands {
		if len(out) == maxTOCs {
			break
		}
		out = append(out, entries[n])
	}
	return out
}

// readTOC parses a .toc from the zip (capped at 1 MB) via addons.ParseTOC.
func readTOC(f *zip.File) (a addons.Addon, err error) {
	rc, err := f.Open()
	if err != nil {
		return a, err
	}
	defer func() { err = errors.Join(err, rc.Close()) }()
	return addons.ParseTOC(io.LimitReader(rc, 1<<20))
}

// Result is what Install or Uninstall did.
type Result struct {
	Installed []string // folders now in AddOns (Install)
	Moved     []string // folders moved to the trash
	Trash     string   // trash dir of this operation ("" = none used)
}

// trashDir is Interface/archivum-trash/<UTC time>[-n]: next to AddOns, so
// moving there is a rename on the same disk.
func trashDir(addonsDir string, now time.Time) (string, error) {
	root := filepath.Join(filepath.Dir(addonsDir), TrashName)
	if err := os.MkdirAll(root, 0o755); err != nil {
		return "", err
	}
	base := filepath.Join(root, now.UTC().Format("2006-01-02_150405Z"))
	d := base
	for i := 2; ; i++ {
		err := os.Mkdir(d, 0o755)
		if err == nil {
			return d, nil
		}
		if !errors.Is(err, fs.ErrExist) || i > 100 {
			return "", err
		}
		d = fmt.Sprintf("%s-%d", base, i)
	}
}

// Install unpacks zipPath into addonsDir. Existing folders are replaced only
// with replace=true, and are moved to the trash first.
func Install(zipPath, addonsDir string, replace bool, lim Limits) (p Plan, res Result, err error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return Plan{}, Result{}, err
	}
	defer func() { err = errors.Join(err, zr.Close()) }()
	if p, err = inspect(&zr.Reader, addonsDir, lim); err != nil {
		return Plan{}, Result{}, err
	}
	if len(p.Replace) > 0 && !replace {
		return p, Result{}, fmt.Errorf("%w: %s", ErrExists, strings.Join(p.Replace, ", "))
	}
	if err := os.MkdirAll(addonsDir, 0o755); err != nil {
		return p, Result{}, err
	}
	tmp, err := os.MkdirTemp(filepath.Dir(addonsDir), ".archivum-install-")
	if err != nil {
		return p, Result{}, err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, os.RemoveAll(tmp)) // our own temp dir only
		}
	}()
	if err := extract(p, tmp, lim); err != nil {
		return p, Result{}, err
	}
	if len(p.Replace) > 0 {
		if res.Trash, err = trashDir(addonsDir, time.Now()); err != nil {
			return p, res, err
		}
		for _, name := range p.Replace {
			if err := os.Rename(filepath.Join(addonsDir, name), filepath.Join(res.Trash, name)); err != nil {
				return p, res, fmt.Errorf("move old %s to the trash: %w", name, err)
			}
			res.Moved = append(res.Moved, name)
		}
	}
	for _, name := range p.Folders {
		if err := os.Rename(filepath.Join(tmp, name), filepath.Join(addonsDir, name)); err != nil {
			return p, res, fmt.Errorf("install %s: %w (old folders are in %s)", name, err, res.Trash)
		}
		res.Installed = append(res.Installed, name)
	}
	return p, res, os.Remove(tmp)
}

// extract writes every file of p under dir with the real sizes enforced.
func extract(p Plan, dir string, lim Limits) error {
	names := make([]string, 0, len(p.entries))
	for n := range p.entries {
		names = append(names, n)
	}
	sort.Strings(names)
	var total int64
	for _, low := range names {
		f := p.entries[low]
		if f == nil {
			continue // dirs are created on demand
		}
		n, _ := entryName(f.Name) // validated in inspect
		dst := filepath.Join(dir, filepath.FromSlash(n))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		w, err := writeFile(f, dst, lim.MaxFile)
		if err != nil {
			return fmt.Errorf("unpack %s: %w", f.Name, err)
		}
		if total += w; total > lim.MaxTotal {
			return fmt.Errorf("zip unpacks to more than %d bytes", lim.MaxTotal)
		}
	}
	return nil
}

func writeFile(f *zip.File, dst string, maxFile int64) (n int64, err error) {
	rc, err := f.Open()
	if err != nil {
		return 0, err
	}
	defer func() { err = errors.Join(err, rc.Close()) }()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return 0, err
	}
	defer func() { err = errors.Join(err, out.Close()) }()
	limit := min(int64(f.UncompressedSize64), maxFile)
	n, err = io.Copy(out, io.LimitReader(rc, limit+1))
	if err != nil {
		return n, err
	}
	if n > limit {
		return n, errors.New("file is bigger than the zip says")
	}
	return n, nil
}

// Uninstall moves the named folders from addonsDir to a new trash dir.
// Names must be plain folder names of installed addons.
func Uninstall(addonsDir string, folders []string) (Result, error) {
	if len(folders) == 0 {
		return Result{}, errors.New("no addon folders given")
	}
	for _, name := range folders {
		if name == "" || name != filepath.Base(name) || name == "." || name == ".." ||
			strings.ContainsAny(name, `/\`) {
			return Result{}, fmt.Errorf("%q is not an addon folder name", name)
		}
		st, err := os.Lstat(filepath.Join(addonsDir, name))
		if err != nil {
			return Result{}, fmt.Errorf("%s: not installed", name)
		}
		if !st.IsDir() {
			return Result{}, fmt.Errorf("%s: not a folder", name)
		}
	}
	trash, err := trashDir(addonsDir, time.Now())
	if err != nil {
		return Result{}, err
	}
	res := Result{Trash: trash}
	for _, name := range folders {
		if err := os.Rename(filepath.Join(addonsDir, name), filepath.Join(trash, name)); err != nil {
			return res, fmt.Errorf("move %s to the trash: %w", name, err)
		}
		res.Moved = append(res.Moved, name)
	}
	return res, nil
}
