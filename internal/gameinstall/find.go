package gameinstall

import (
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// wowRelDirs are where Battle.net installs WoW inside a Windows drive or a
// Wine prefix's drive_c.
var wowRelDirs = []string{
	filepath.Join("Program Files (x86)", "World of Warcraft"),
	filepath.Join("Program Files", "World of Warcraft"),
}

// isGameExe reports whether name is a flavor's game executable (Wow.exe,
// WowClassic.exe, WowT.exe, ...) and not a helper such as WowVoiceProxy.exe.
func isGameExe(name string) bool {
	l := strings.ToLower(name)
	if !strings.HasPrefix(l, "wow") || filepath.Ext(l) != ".exe" {
		return false
	}
	return !strings.Contains(l, "voiceproxy") && !strings.Contains(l, "error") && !strings.Contains(l, "launcher")
}

// exesIn lists the game executables directly inside dir.
func exesIn(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() && isGameExe(e.Name()) {
			out = append(out, filepath.Join(dir, e.Name()))
		}
	}
	return out
}

// FindExes returns the game executables reachable from p, which may be a
// Wow*.exe, a flavor folder (_retail_, _forever_, ...), the "World of
// Warcraft" folder holding .build.info, a Wine prefix (or its drive_c) or a
// Windows drive root. Results are absolute, sorted and de-duplicated.
func FindExes(p string) []string {
	abs, err := filepath.Abs(p)
	if err != nil {
		return nil
	}
	st, err := os.Stat(abs)
	if err != nil {
		return nil
	}
	if !st.IsDir() {
		if isGameExe(filepath.Base(abs)) {
			return []string{abs}
		}
		return nil
	}
	seen := map[string]bool{}
	var out []string
	add := func(list []string) {
		for _, x := range list {
			if !seen[x] {
				seen[x] = true
				out = append(out, x)
			}
		}
	}
	gameRoot := func(root string) {
		entries, err := os.ReadDir(root)
		if err != nil {
			return
		}
		for _, e := range entries {
			n := e.Name()
			if e.IsDir() && len(n) > 2 && strings.HasPrefix(n, "_") && strings.HasSuffix(n, "_") {
				add(exesIn(filepath.Join(root, n)))
			}
		}
	}
	add(exesIn(abs)) // a flavor folder
	gameRoot(abs)    // "World of Warcraft"
	if filepath.Base(abs) != "World of Warcraft" {
		gameRoot(filepath.Join(abs, "World of Warcraft"))
		for _, base := range []string{abs, filepath.Join(abs, "drive_c")} {
			for _, rel := range wowRelDirs {
				gameRoot(filepath.Join(base, rel))
			}
		}
	}
	sort.Strings(out)
	return out
}

// CommonLocations lists the folders where WoW is usually installed on this
// OS: the Windows defaults, macOS /Applications, and on Linux the Wine,
// Lutris, Bottles and Steam (Proton) prefixes under the home directory and
// /srv/games. Only existing folders are returned.
func CommonLocations() []string {
	var cands []string
	switch runtime.GOOS {
	case "windows":
		for _, d := range []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles"), `C:\Program Files (x86)`, `C:\Program Files`} {
			if d != "" {
				cands = append(cands, filepath.Join(d, "World of Warcraft"))
			}
		}
	case "darwin":
		cands = append(cands, "/Applications/World of Warcraft")
	default:
		home, _ := os.UserHomeDir()
		var prefixes []string
		if home != "" {
			prefixes = append(prefixes, filepath.Join(home, ".wine"))
			for _, g := range []string{
				filepath.Join(home, "Games", "*"),
				filepath.Join(home, ".local", "share", "wineprefixes", "*"),
				filepath.Join(home, ".local", "share", "bottles", "bottles", "*"),
				filepath.Join(home, ".var", "app", "com.usebottles.bottles", "data", "bottles", "bottles", "*"),
				filepath.Join(home, ".steam", "steam", "steamapps", "compatdata", "*", "pfx"),
				filepath.Join(home, ".local", "share", "Steam", "steamapps", "compatdata", "*", "pfx"),
			} {
				m, _ := filepath.Glob(g)
				prefixes = append(prefixes, m...)
			}
		}
		m, _ := filepath.Glob("/srv/games/*")
		prefixes = append(prefixes, m...)
		for _, p := range prefixes {
			for _, rel := range wowRelDirs {
				cands = append(cands, filepath.Join(p, "drive_c", rel))
			}
		}
	}
	var out []string
	for _, c := range cands {
		if st, err := os.Stat(c); err == nil && st.IsDir() {
			out = append(out, c)
		}
	}
	return out
}
