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
//   - otherwise a folder whose .toc says "## Group: <root>" (the group the
//     game's own addon list shows it in) joins that root folder when it is
//     in the same list and the main authors match (Polestar_Nav ->
//     Polestar) -- sharing the root's key, CurseForge ID included;
//   - otherwise the folder joins the shortest other folder of the same list
//     whose name its own starts with, when both .toc files name the same
//     main author (EllesmereUI + EllesmereUIActionBars, Details +
//     Details_Streamer). Plugins by other authors (ElvUI_WindTools) stay
//     apart, with or without a Group line;
//   - "f:<folder>" (lower case) for everything else.
//
// The main author is the part before the first ";" ("Polestar; walking
// maps: ..." = "Polestar"), case and spaces ignored. Only fields saved in
// addons.json are used, so backups group the same way; backups made
// before Group was saved fall back to the name rule.
func GroupKeys(list []Addon) map[string]string {
	sorted := make([]Addon, len(list))
	copy(sorted, list)
	// Shorter names first: a name-rule root comes before its modules.
	sort.SliceStable(sorted, func(i, j int) bool { return len(sorted[i].Folder) < len(sorted[j].Folder) })
	byName := make(map[string]Addon, len(list))
	for _, a := range sorted {
		low := strings.ToLower(a.Folder)
		if _, dup := byName[low]; !dup {
			byName[low] = a
		}
	}
	keys := make(map[string]string, len(list))
	visiting := map[string]bool{}
	var key func(a Addon) string
	key = func(a Addon) string {
		low := strings.ToLower(a.Folder)
		if k, ok := keys[low]; ok {
			return k
		}
		k := "f:" + low
		if visiting[low] { // a Group loop: stop here
			return k
		}
		visiting[low] = true
		defer delete(visiting, low)
		g, inList := byName[strings.ToLower(strings.TrimSpace(a.Group))]
		switch {
		case a.CurseID != 0:
			k = "c:" + strconv.Itoa(a.CurseID)
		case inList && !strings.EqualFold(g.Folder, a.Folder) && sameAuthor(a, g):
			k = key(g)
		default:
			for _, r := range sorted {
				if len(r.Folder) >= len(a.Folder) {
					break
				}
				if partOf(a, r) {
					k = key(r)
					break
				}
			}
		}
		keys[low] = k
		return k
	}
	for _, a := range sorted {
		key(byName[strings.ToLower(a.Folder)])
	}
	return keys
}

// partOf reports whether module m looks like a part of addon r: m's folder
// name extends r's and both have the same (non-empty) main author.
func partOf(m, r Addon) bool {
	mf, rf := strings.ToLower(m.Folder), strings.ToLower(r.Folder)
	ma := mainAuthor(m.Author)
	return len(rf) >= 3 && len(mf) > len(rf) && strings.HasPrefix(mf, rf) &&
		ma != "" && ma == mainAuthor(r.Author)
}

// sameAuthor (for a Group line): both main authors match, or one of the
// two .toc files names none.
func sameAuthor(m, r Addon) bool {
	ma, ra := mainAuthor(m.Author), mainAuthor(r.Author)
	return ma == "" || ra == "" || ma == ra
}

// mainAuthor is the author before any credits ("A; maps by B" = "a"),
// lower case, spaces folded.
func mainAuthor(s string) string {
	s, _, _ = strings.Cut(s, ";")
	return strings.ToLower(strings.Join(strings.Fields(s), " "))
}
