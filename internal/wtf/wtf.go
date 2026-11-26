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

func isDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

// Accounts lists account directories (e.g. "300954433#1").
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

// Hash returns a content hash over every regular file under wtfDir except
// archivum's own folder. Used to detect whether two snapshots differ.
func Hash(wtfDir string) (string, error) {
	h := sha256.New()
	err := filepath.WalkDir(wtfDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(wtfDir, p)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if rel == ManifestDir {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		defer f.Close()
		io.WriteString(h, rel)
		h.Write([]byte{0})
		if _, err := io.Copy(h, f); err != nil {
			return err
		}
		h.Write([]byte{0})
		return nil
	})
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
