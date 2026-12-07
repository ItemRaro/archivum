package addons

import (
	"strconv"
	"strings"
)

// GameVersionError is returned when an addon is refused because it is
// made for another game version (CurseForge's file details or the
// addon's own .toc say so). Callers that can override the check (the
// CLI's --any-version, the window's "Install anyway") look for it with
// errors.As.
type GameVersionError struct{ Msg string }

func (e *GameVersionError) Error() string { return e.Msg }

// InterfaceFits tells whether .toc "## Interface" values (one value or a
// comma-separated list, as in "120000, 16001") fit a game at build (e.g.
// "1.60.1.71139"). The interface number encodes major.minor.patch as
// major*10000 + minor*100 + patch (1.60.1 = 16001, 11.2.5 = 110205), and
// a value fits when its major.minor is the game's. known is false when
// nothing can be compared (no build, no usable value).
func InterfaceFits(values []string, build string) (ok, known bool) {
	parts := strings.Split(strings.TrimSpace(build), ".")
	if len(parts) < 2 {
		return false, false
	}
	major, err1 := strconv.Atoi(parts[0])
	minor, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil || major < 0 || minor < 0 || minor > 99 {
		return false, false
	}
	want := major*100 + minor
	for _, v := range values {
		for _, f := range strings.Split(v, ",") {
			n, err := strconv.Atoi(strings.TrimSpace(f))
			if err != nil || n <= 0 || n > 9_999_999 {
				continue
			}
			known = true
			if n/100 == want {
				return true, true
			}
		}
	}
	return false, known
}

// InterfaceList is the distinct interface numbers in .toc values, in
// order of appearance, for messages.
func InterfaceList(values []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, v := range values {
		for _, f := range strings.Split(v, ",") {
			f = strings.TrimSpace(f)
			if n, err := strconv.Atoi(f); err != nil || n <= 0 || n > 9_999_999 || seen[f] {
				continue
			}
			seen[f] = true
			out = append(out, f)
		}
	}
	return out
}
