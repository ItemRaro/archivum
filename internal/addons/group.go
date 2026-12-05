package addons

import (
	"sort"
	"strconv"
	"strings"
)

// GroupKeys says which addon group each folder of list belongs to, as the
// user knows it ("EllesmereUI" rather than its 23 folders). The result
// maps the lower-cased folder name to a group key:
//
//   - "c:<id>" for folders with a CurseForge project ID (folders sharing an
//     ID are one addon: DBM, ElvUI, WeakAuras);
//   - otherwise the folder joins the shortest other folder of the same list
//     whose name its own starts with, when both .toc files name the same
//     author (EllesmereUI + EllesmereUIActionBars, Details +
//     Details_Streamer) -- and then shares that folder's key, CurseForge ID
//     included. Plugins by other authors (ElvUI_WindTools) stay apart;
//   - "f:<folder>" (lower case) for everything else.
//
// Only fields saved in addons.json are used, so backups made before this
// grouping existed group the same way.
func GroupKeys(list []Addon) map[string]string {
	sorted := make([]Addon, len(list))
	copy(sorted, list)
	// Shorter names first: a root is always decided before its modules.
	sort.SliceStable(sorted, func(i, j int) bool { return len(sorted[i].Folder) < len(sorted[j].Folder) })
	keys := make(map[string]string, len(list))
	var roots []Addon // folders already seen, shortest first
	for _, a := range sorted {
		low := strings.ToLower(a.Folder)
		if _, dup := keys[low]; dup {
			continue
		}
		if a.CurseID != 0 {
			keys[low] = "c:" + strconv.Itoa(a.CurseID)
		} else {
			keys[low] = "f:" + low
			for _, r := range roots {
				if partOf(a, r) {
					keys[low] = keys[strings.ToLower(r.Folder)]
					break
				}
			}
		}
		roots = append(roots, a)
	}
	return keys
}

// partOf reports whether module m looks like a part of addon r: m's folder
// name extends r's and both have the same (non-empty) author.
func partOf(m, r Addon) bool {
	mf, rf := strings.ToLower(m.Folder), strings.ToLower(r.Folder)
	return len(rf) >= 3 && len(mf) > len(rf) && strings.HasPrefix(mf, rf) &&
		m.Author != "" && strings.EqualFold(strings.TrimSpace(m.Author), strings.TrimSpace(r.Author))
}
