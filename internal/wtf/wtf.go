// Package wtf understands the layout of the game's WTF directory:
//
//	WTF/Config.wtf
//	WTF/SavedVariables/                     (global)
//	WTF/Account/SavedVariables/             (pre-login, global)
//	WTF/Account/<ACCOUNT>/SavedVariables/   (account-wide)
//	WTF/Account/<ACCOUNT>/<Realm>/<Char>/   (per character)
package wtf

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// ManifestDir is archivum's own folder inside WTF (WoW ignores it).
const ManifestDir = "archivum"

// Character is a character directory inside an account.
type Character struct {
	Account string `json:"account"`
	Realm   string `json:"realm"`
	Name    string `json:"name"`
}

// Rel returns the slash path relative to WTF.
func (c Character) Rel() string { return path.Join("Account", c.Account, c.Realm, c.Name) }

// ID is "Realm/Name", unique within an account.
func (c Character) ID() string { return c.Realm + "/" + c.Name }

// Matches reports whether a --char selector refers to c. Accepts "Name",
// "Realm/Name" or "Account/Realm/Name" (case-insensitive).
func (c Character) Matches(sel string) bool {
	sel = strings.Trim(strings.ReplaceAll(sel, "\\", "/"), "/")
	for _, cand := range []string{c.Name, c.ID(), c.Account + "/" + c.ID()} {
		if strings.EqualFold(sel, cand) {
			return true
		}
	}
	return false
}

// Accounts lists account directories (e.g. "123456789#1").
func Accounts(wtfDir string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(wtfDir, "Account"))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() && e.Name() != "SavedVariables" {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	return out, nil
}

// Characters lists every character directory in every account.
func Characters(wtfDir string) ([]Character, error) {
	accts, err := Accounts(wtfDir)
	if err != nil {
		return nil, err
	}
	var out []Character
	for _, a := range accts {
		realms, err := os.ReadDir(filepath.Join(wtfDir, "Account", a))
		if err != nil {
			return nil, err
		}
		for _, r := range realms {
			if !r.IsDir() || r.Name() == "SavedVariables" {
				continue
			}
			chars, err := os.ReadDir(filepath.Join(wtfDir, "Account", a, r.Name()))
			if err != nil {
				return nil, err
			}
			for _, ch := range chars {
				if ch.IsDir() {
					out = append(out, Character{Account: a, Realm: r.Name(), Name: ch.Name()})
				}
			}
		}
	}
	return out, nil
}

// CharactersFromPaths derives characters from slash paths relative to WTF
// (as stored in an archive). A path counts when it is a file directly inside
// Account/<acct>/<realm>/<char>/ or deeper.
func CharactersFromPaths(rels []string) []Character {
	seen := map[string]Character{}
	for _, p := range rels {
		parts := strings.Split(p, "/")
		if len(parts) < 5 || parts[0] != "Account" || parts[1] == "SavedVariables" || parts[2] == "SavedVariables" {
			continue
		}
		c := Character{Account: parts[1], Realm: parts[2], Name: parts[3]}
		seen[c.Rel()] = c
	}
	out := make([]Character, 0, len(seen))
	for _, c := range seen {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Rel() < out[j].Rel() })
	return out
}

// IsAddonSV reports whether rel (slash path relative to WTF) is a
// SavedVariables file belonging to addon (Addon.lua or Addon.lua.bak).
func IsAddonSV(rel, addon string) bool {
	dir, file := path.Split(rel)
	if path.Base(strings.TrimSuffix(dir, "/")) != "SavedVariables" {
		return false
	}
	return strings.EqualFold(file, addon+".lua") || strings.EqualFold(file, addon+".lua.bak")
}

// AddonSVName returns the addon (folder) name a SavedVariables file
// belongs to ("Details" for .../SavedVariables/Details.lua or
// Details.lua.bak), or "" when rel isn't one.
func AddonSVName(rel string) string {
	dir, file := path.Split(rel)
	if path.Base(strings.TrimSuffix(dir, "/")) != "SavedVariables" {
		return ""
	}
	low := strings.ToLower(file)
	for _, ext := range []string{".lua", ".lua.bak"} {
		if strings.HasSuffix(low, ext) && len(file) > len(ext) {
			return file[:len(file)-len(ext)]
		}
	}
	return ""
}

// gameExts are the file types the game (and archivum) keep in WTF:
// SavedVariables (.lua, .lua.bak), Blizzard caches and layouts (.txt, .wtf,
// .md5), the game's own rotated copies (.old) and archivum's addons.json.
var gameExts = map[string]bool{
	".lua": true, ".bak": true, ".old": true, ".txt": true,
	".wtf": true, ".md5": true, ".json": true,
}

// IsGameFile reports whether rel (a slash path relative to WTF) is a file
// type archivum manages. Anything else is never backed up, never written
// by a restore, and left in place when a restore replaces a folder. This
// keeps a tampered or hand-edited archive from planting other kinds of
// files (scripts, executables) in WTF.
func IsGameFile(rel string) bool {
	return gameExts[strings.ToLower(path.Ext(rel))]
}

// IsMachineConfig reports whether rel (a slash path relative to WTF) holds
// settings that belong to the PC rather than to the player: Config.wtf
// (graphics, resolution, sound devices, CVars, plus the .old/.bak copies the
// game keeps) and the gamepad files (GamePadConfig_*.json,
// gamecontrollerdb.txt). They only exist at the WTF root. Restores skip
// them with --no-conf; account and character config-cache.wtf files are
// not included because Blizzard syncs those to the account.
func IsMachineConfig(rel string) bool {
	if strings.Contains(rel, "/") {
		return false
	}
	n := strings.ToLower(rel)
	return n == "config.wtf" || strings.HasPrefix(n, "config.wtf.") ||
		(strings.HasPrefix(n, "gamepadconfig") && strings.HasSuffix(n, ".json")) ||
		n == "gamecontrollerdb.txt"
}

// Resolve follows a symlinked WTF (or character) folder to its real
// location, so walking and swapping act on the real folder and the link
// itself is preserved. It returns dir unchanged when it can't be resolved
// (e.g. it doesn't exist yet).
func Resolve(dir string) string {
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		return real
	}
	return dir
}

// AddonList is archivum's addon list inside WTF (WTF/archivum/addons.json).
// It is the only file of archivum's folder that counts in Hash: installing
// or removing addons is a change worth a new backup.
const AddonList = ManifestDir + "/addons.json"

// Hash returns a content hash over every game file (see IsGameFile) under
// wtfDir plus archivum's addon list (AddonList); the rest of archivum's
// folder (lock file, ...) doesn't count. Used to detect whether two
// snapshots differ.
func Hash(wtfDir string) (string, error) {
	h, _, err := hashFiles(wtfDir, IsGameFile)
	return h, err
}

// Hashes returns Hash and the legacy hash (archivum 0.7 and older: no
// addon list), so a WTF can still be matched with a sync base or a backup
// recorded by an older version.
func Hashes(wtfDir string) (cur, legacy string, err error) {
	return hashFiles(wtfDir, IsGameFile)
}

// Matches reports whether wtfDir holds exactly what a backup recorded with
// hash (current or legacy form).
func Matches(wtfDir, hash string) bool {
	cur, legacy, err := Hashes(wtfDir)
	return err == nil && hash != "" && (hash == cur || hash == legacy)
}

// SyncHash is Hash without the machine config files (IsMachineConfig).
// Sync uses it to tell whether the player's settings changed: new graphics
// settings on one PC are not a reason to sync.
func SyncHash(wtfDir string) (string, error) {
	h, _, err := SyncHashes(wtfDir)
	return h, err
}

// SyncHashes is SyncHash plus its legacy form (see Hashes).
func SyncHashes(wtfDir string) (cur, legacy string, err error) {
	return hashFiles(wtfDir, func(rel string) bool { return IsGameFile(rel) && !IsMachineConfig(rel) })
}

func hashFiles(wtfDir string, include func(rel string) bool) (string, string, error) {
	wtfDir = Resolve(wtfDir)
	h, old := sha256.New(), sha256.New()
	err := filepath.WalkDir(wtfDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(wtfDir, p)
		rel = filepath.ToSlash(rel)
		inOwn := strings.HasPrefix(rel, ManifestDir+"/")
		if d.IsDir() {
			if inOwn {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || !include(rel) || (inOwn && rel != AddonList) {
			return nil
		}
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		// hash.Hash writes never fail; only reading the file can.
		w := io.Writer(h)
		if !inOwn {
			w = io.MultiWriter(h, old)
		}
		_, _ = w.Write([]byte(rel))
		_, _ = w.Write([]byte{0})
		_, err = io.Copy(w, f)
		_, _ = w.Write([]byte{0})
		return errors.Join(err, f.Close())
	})
	if err != nil {
		return "", "", err
	}
	return hex.EncodeToString(h.Sum(nil)), hex.EncodeToString(old.Sum(nil)), nil
}
