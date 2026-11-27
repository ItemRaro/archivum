package addons

import (
	"sort"
	"strconv"
	"strings"
)

// Status of one expected addon compared with what is installed.
type Status int

// Possible statuses, worst first.
const (
	Missing  Status = iota // in the backup, not installed
	Outdated               // installed version is older than the backup's
	Differs                // versions differ but can't be ordered (e.g. "beta" vs "release")
	Newer                  // installed version is newer than the backup's: fine
	Same                   // same version, or no version to compare
)

// Change is one addon from a backup's list that isn't simply up to date.
type Change struct {
	Expected  Addon  // as recorded in the backup
	Installed *Addon // nil when missing
	Status    Status
}

// Check compares the addons a configuration expects (the list stored in a
// backup) with the addons installed now. It returns the addons that are
// missing, older than expected, or of a version that can't be ordered, plus
// the installed addons the backup didn't have. Up-to-date and newer
// installed addons are not returned. Folders match case-insensitively.
func Check(expected, installed []Addon) (changes []Change, extra []Addon) {
	have := make(map[string]*Addon, len(installed))
	for i := range installed {
		have[strings.ToLower(installed[i].Folder)] = &installed[i]
	}
	want := make(map[string]bool, len(expected))
	for _, e := range expected {
		want[strings.ToLower(e.Folder)] = true
		in, ok := have[strings.ToLower(e.Folder)]
		if !ok {
			changes = append(changes, Change{Expected: e, Status: Missing})
			continue
		}
		if st := compareStatus(in.Version, e.Version); st == Outdated || st == Differs {
			changes = append(changes, Change{Expected: e, Installed: in, Status: st})
		}
	}
	for _, in := range installed {
		if !want[strings.ToLower(in.Folder)] {
			extra = append(extra, in)
		}
	}
	sort.SliceStable(changes, func(i, j int) bool {
		if changes[i].Status != changes[j].Status {
			return changes[i].Status < changes[j].Status
		}
		return strings.ToLower(changes[i].Expected.Folder) < strings.ToLower(changes[j].Expected.Folder)
	})
	return changes, extra
}

func compareStatus(installed, expected string) Status {
	if installed == expected || expected == "" {
		return Same
	}
	c, ok := CompareVersions(installed, expected)
	switch {
	case !ok:
		return Differs
	case c < 0:
		return Outdated
	case c > 0:
		return Newer
	}
	return Same
}

// CompareVersions orders two addon versions by the numbers in them, so
// "v11.0.5" < "11.0.12", "r354" < "r355" and "1.2" < "1.2.1". ok is false
// when they can't be ordered: one has no numbers, or the numbers are equal
// but the text differs ("2.0-beta" vs "2.0").
func CompareVersions(a, b string) (cmp int, ok bool) {
	na, nb := numbers(a), numbers(b)
	if len(na) == 0 || len(nb) == 0 {
		return 0, a == b
	}
	for i := 0; i < len(na) && i < len(nb); i++ {
		if na[i] != nb[i] {
			if na[i] < nb[i] {
				return -1, true
			}
			return 1, true
		}
	}
	switch {
	case len(na) < len(nb):
		return -1, true
	case len(na) > len(nb):
		return 1, true
	case strings.EqualFold(strings.TrimPrefix(strings.ToLower(a), "v"), strings.TrimPrefix(strings.ToLower(b), "v")):
		return 0, true
	}
	return 0, false
}

// numbers extracts the runs of ASCII digits in s. A run too long for a
// uint64 counts as the largest number.
func numbers(s string) []uint64 {
	var out []uint64
	for _, f := range strings.FieldsFunc(s, func(r rune) bool { return r < '0' || r > '9' }) {
		n, err := strconv.ParseUint(f, 10, 64)
		if err != nil {
			n = ^uint64(0)
		}
		out = append(out, n)
	}
	return out
}
