package backup

import (
	"fmt"
	"sort"
	"strings"

	"github.com/ItemRaro/archivum/internal/addons"
	"github.com/ItemRaro/archivum/internal/archive"
	"github.com/ItemRaro/archivum/internal/wtf"
)

// BlizzardKey names the group of the game's own interface settings
// (SavedVariables/Blizzard_*.lua) in AddonSettings.
const BlizzardKey = "Blizzard"

// AddonSetting is one addon's settings (SavedVariables files) in a backup,
// with multi-folder addons as one entry (addons.GroupKeys), as the custom
// restore offers them.
type AddonSetting struct {
	// Key picks this entry in RestoreOptions.Addons (its main folder, or
	// BlizzardKey).
	Key     string   `json:"key"`
	Name    string   `json:"name"`
	Version string   `json:"version,omitempty"`
	Folders []string `json:"folders"` // addon folders with settings
	Files   int      `json:"files"`   // SavedVariables files (.lua + .lua.bak)
	// Characters with their own settings for it (the rest is account-wide).
	Characters int `json:"characters"`
	// Listed: the addon is in the backup's addon list (false = settings
	// left by an addon that wasn't installed then, or the game's own).
	Listed bool `json:"listed"`
}

// AddonSettings lists the addons whose settings a backup holds, sorted by
// name, the game's own (Blizzard_*) last.
func AddonSettings(path string) ([]AddonSetting, *Manifest, error) {
	m, err := ReadManifest(path)
	if err != nil {
		return nil, nil, err
	}
	files, err := archive.List(path)
	if err != nil {
		return nil, nil, err
	}
	var rels []string
	for _, f := range files {
		if rel, ok := strings.CutPrefix(f.Name, "WTF/"); ok && wtf.IsGameFile(rel) {
			rels = append(rels, rel)
		}
	}
	return addonSettings(rels, m.Addons), m, nil
}

func addonSettings(rels []string, list []addons.Addon) []AddonSetting {
	keys := addons.GroupKeys(list)
	byFolder := map[string]addons.Addon{}
	roots := map[string]addons.Addon{} // group key -> main (shortest) folder
	for _, a := range list {
		low := strings.ToLower(a.Folder)
		byFolder[low] = a
		k := keys[low]
		if r, ok := roots[k]; !ok || len(a.Folder) < len(r.Folder) {
			roots[k] = a
		}
	}
	type acc struct {
		s       AddonSetting
		folders map[string]bool
		chars   map[string]bool
	}
	// Settings left by addons that aren't in the list join a shorter name
	// they extend with "_" (Details_Streamer -> Details), listed or not.
	svNames := map[string]string{} // lower -> as written
	for _, rel := range rels {
		if n := wtf.AddonSVName(rel); n != "" {
			svNames[strings.ToLower(n)] = n
		}
	}
	owner := func(low string) string {
		best := ""
		for c := range svNames {
			if strings.HasPrefix(low, c+"_") && (best == "" || len(c) < len(best)) {
				best = c
			}
		}
		for c := range byFolder {
			if strings.HasPrefix(low, c+"_") && (best == "" || len(c) < len(best)) {
				best = c
			}
		}
		return best
	}
	groups := map[string]*acc{}
	for _, rel := range rels {
		name := wtf.AddonSVName(rel)
		if name == "" {
			continue
		}
		low := strings.ToLower(name)
		var k string
		var s AddonSetting
		a, listed := byFolder[low]
		lead := low
		if !listed && !strings.HasPrefix(low, "blizzard_") {
			if o := owner(low); o != "" {
				lead = o
			}
		}
		la, leadListed := byFolder[lead]
		switch {
		case listed || leadListed:
			if !listed {
				a = la
			}
			k = keys[strings.ToLower(a.Folder)]
			r := roots[k]
			s = AddonSetting{Key: r.Folder, Name: settingName(r), Version: r.Version, Listed: true}
		case strings.HasPrefix(low, "blizzard_"):
			k = "blizzard"
			s = AddonSetting{Key: BlizzardKey, Name: BlizzardKey}
		default:
			k = "f:" + lead
			s = AddonSetting{Key: svNames[lead], Name: svNames[lead]}
		}
		g := groups[k]
		if g == nil {
			g = &acc{s: s, folders: map[string]bool{}, chars: map[string]bool{}}
			groups[k] = g
		}
		if listed {
			name = a.Folder
		}
		if !g.folders[strings.ToLower(name)] {
			g.folders[strings.ToLower(name)] = true
			g.s.Folders = append(g.s.Folders, name)
		}
		g.s.Files++
		// Account/<acct>/<realm>/<char>/SavedVariables/<file>
		if parts := strings.Split(rel, "/"); len(parts) >= 6 && parts[0] == "Account" {
			g.chars[strings.Join(parts[:len(parts)-2], "/")] = true
		}
	}
	out := make([]AddonSetting, 0, len(groups))
	for _, g := range groups {
		g.s.Characters = len(g.chars)
		sort.Slice(g.s.Folders, func(i, j int) bool { return strings.ToLower(g.s.Folders[i]) < strings.ToLower(g.s.Folders[j]) })
		out = append(out, g.s)
	}
	sort.Slice(out, func(i, j int) bool {
		bi, bj := out[i].Key == BlizzardKey, out[j].Key == BlizzardKey
		if bi != bj {
			return bj
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

// settingName is an addon's display name: its cleaned .toc title, else
// its folder.
func settingName(a addons.Addon) string {
	if t := addons.CleanTitle(a.Title); t != "" {
		return t
	}
	return a.Folder
}

// expandAddons turns the names a restore asks for (an entry's key or name,
// or any folder of it) into the set of addon folders (lower case) whose
// SavedVariables are restored, plus the entry names for the scope line.
func expandAddons(settings []AddonSetting, names []string) (map[string]bool, []string, error) {
	folders := map[string]bool{}
	var picked []string
	seen := map[string]bool{}
	for _, n := range names {
		n = strings.TrimSpace(n)
		if n == "" {
			continue
		}
		found := false
		// A key picks its own entry only; names and folders are the
		// fallback for people typing them.
		byKey := false
		for _, s := range settings {
			byKey = byKey || strings.EqualFold(s.Key, n)
		}
		for _, s := range settings {
			hit := strings.EqualFold(s.Key, n)
			if !byKey {
				hit = strings.EqualFold(s.Name, n)
				for _, f := range s.Folders {
					hit = hit || strings.EqualFold(f, n)
				}
			}
			if !hit {
				continue
			}
			found = true
			if !seen[s.Key] {
				seen[s.Key] = true
				picked = append(picked, s.Name)
				for _, f := range s.Folders {
					folders[strings.ToLower(f)] = true
				}
			}
		}
		if !found {
			return nil, nil, fmt.Errorf("this backup has no settings for addon %q (see: archivum restore <ref> --list-addons)", n)
		}
	}
	if len(folders) == 0 {
		return nil, nil, fmt.Errorf("no addon chosen")
	}
	return folders, picked, nil
}
