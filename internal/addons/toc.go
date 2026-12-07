// Package addons reads installed addon metadata from .toc files.
package addons

import (
	"bufio"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Addon is one folder under Interface/AddOns.
type Addon struct {
	Folder    string `json:"folder"`
	Title     string `json:"title,omitempty"`
	Version   string `json:"version,omitempty"`
	Author    string `json:"author,omitempty"`
	Interface string `json:"interface,omitempty"`
	CurseID   int    `json:"curse_id,omitempty"`
	// Group is the .toc ## Group: the folder of the addon this one is a
	// part of, as the game's addon list groups them (GroupKeys).
	Group string `json:"group,omitempty"`
	// Notes is the .toc description (## Notes), cleaned of UI escapes.
	Notes string `json:"notes,omitempty"`
	// Icon is the .toc ## IconTexture path as written (game path, e.g.
	// Interface\AddOns\X\logo); see IconFile.
	Icon string `json:"icon,omitempty"`
	// Source = how archivum installed it (nil = not by archivum, or
	// changed since). Only in addons.json, never read from a .toc.
	Source *Source `json:"source,omitempty"`
	// Deps are the required dependencies (## Dependencies / RequiredDeps /
	// Dep...). Not saved in addons.json, so its content stays the same.
	Deps []string `json:"-"`
}

// Scan lists addon folders in dir. Blizzard_* folders are skipped. A missing
// dir yields an empty list.
func Scan(dir string) ([]Addon, error) {
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Addon
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), "Blizzard_") || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		toc := findTOC(filepath.Join(dir, e.Name()), e.Name())
		if toc == "" {
			continue // not an addon (no .toc)
		}
		a, err := parseTOC(toc)
		if err != nil {
			return nil, err
		}
		a.Folder = e.Name()
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Folder) < strings.ToLower(out[j].Folder) })
	return out, nil
}

// findTOC prefers <Folder>.toc, then any <Folder>_<flavor>.toc.
func findTOC(dir, folder string) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	var candidates []string
	for _, e := range entries {
		n := e.Name()
		if e.IsDir() || !strings.EqualFold(filepath.Ext(n), ".toc") {
			continue
		}
		base := strings.TrimSuffix(n, filepath.Ext(n))
		if strings.EqualFold(base, folder) {
			return filepath.Join(dir, n)
		}
		if len(base) > len(folder) && strings.EqualFold(base[:len(folder)], folder) &&
			(base[len(folder)] == '_' || base[len(folder)] == '-') {
			candidates = append(candidates, n)
		}
	}
	if len(candidates) == 0 {
		return ""
	}
	sort.Strings(candidates)
	return filepath.Join(dir, candidates[0])
}

var (
	reColor   = regexp.MustCompile(`\|c[0-9A-Fa-f]{8}|\|r`)
	reTexture = regexp.MustCompile(`\|[TA][^|]*\|[ta]`)
)

// CleanTitle strips WoW UI escape sequences (colors, textures).
func CleanTitle(s string) string {
	s = reTexture.ReplaceAllString(s, "")
	s = reColor.ReplaceAllString(s, "")
	return strings.Join(strings.Fields(s), " ")
}

func parseTOC(path string) (a Addon, err error) {
	f, err := os.Open(path)
	if err != nil {
		return Addon{}, err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	return ParseTOC(f)
}

// ParseTOC reads the ## header fields of a .toc file (Folder stays empty).
func ParseTOC(r io.Reader) (Addon, error) {
	var a Addon
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	first := true
	for sc.Scan() {
		line := sc.Text()
		if first {
			line = strings.TrimPrefix(line, "\ufeff")
			first = false
		}
		line = strings.TrimRight(line, "\r")
		if !strings.HasPrefix(line, "##") {
			continue
		}
		key, val, ok := strings.Cut(strings.TrimSpace(line[2:]), ":")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		val = strings.TrimSpace(val)
		switch strings.ToLower(key) {
		case "title":
			a.Title = CleanTitle(val)
		case "version":
			a.Version = val
		case "author":
			a.Author = CleanTitle(val)
		case "interface":
			a.Interface = val
		case "notes":
			a.Notes = truncate(CleanTitle(val), 500)
		case "group":
			a.Group = CleanTitle(val)
		case "icontexture":
			a.Icon = val
		case "x-curse-project-id":
			if n, err := strconv.Atoi(val); err == nil {
				a.CurseID = n
			}
		default:
			// WoW reads any "Dep..." key (Dependencies, Deps, Dep01) and
			// RequiredDeps as required dependencies.
			if k := strings.ToLower(key); strings.HasPrefix(k, "dep") || k == "requireddeps" {
				for _, d := range strings.Split(val, ",") {
					if d = strings.TrimSpace(d); d != "" {
						a.Deps = append(a.Deps, d)
					}
				}
			}
		}
	}
	return a, sc.Err()
}

// truncate cuts s to at most n bytes without splitting a character.
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}
