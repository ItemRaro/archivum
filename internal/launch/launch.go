// Package launch finds the command that opens a game's launcher: Battle.net
// through Lutris on Linux (the Lutris entry is Battle.net itself, so this
// opens Battle.net, where the user clicks Play), Battle.net.exe on Windows.
// No sqlite: Lutris' per-game YAML files carry the prefix and the slug.
package launch

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// Env is where to look (tests replace it).
type Env struct {
	GOOS     string
	Home     string
	DataHome string   // $XDG_DATA_HOME, default ~/.local/share
	Config   string   // $XDG_CONFIG_HOME, default ~/.config
	Programs []string // Windows: Program Files folders
	LookPath func(string) (string, error)
}

// SystemEnv is the running system's Env.
func SystemEnv(goos string) Env {
	home, _ := os.UserHomeDir()
	e := Env{GOOS: goos, Home: home, DataHome: os.Getenv("XDG_DATA_HOME"), Config: os.Getenv("XDG_CONFIG_HOME"),
		LookPath: exec.LookPath}
	if e.DataHome == "" {
		e.DataHome = filepath.Join(home, ".local", "share")
	}
	if e.Config == "" {
		e.Config = filepath.Join(home, ".config")
	}
	for _, k := range []string{"ProgramFiles(x86)", "ProgramFiles"} {
		if v := os.Getenv(k); v != "" {
			e.Programs = append(e.Programs, v)
		}
	}
	return e
}

// Found is a detected launcher command.
type Found struct {
	Cmd    []string
	Source string // where it came from, for the user
}

// ErrNotFound means nothing was detected; the user can type a command.
var ErrNotFound = errors.New("no launcher found (set one with: archivum launcher --set \"command\")")

// Detect finds the launcher command for the game exe.
func Detect(exe string, env Env) (Found, error) {
	if env.GOOS == "windows" {
		for _, p := range env.Programs {
			bn := filepath.Join(p, "Battle.net", "Battle.net.exe")
			if st, err := os.Stat(bn); err == nil && !st.IsDir() {
				return Found{Cmd: []string{bn}, Source: bn}, nil
			}
		}
		return Found{}, ErrNotFound
	}
	type cand struct {
		prefix, yml, slug string
		flatpak           bool
	}
	var cands []cand
	dirs := []struct {
		dir     string
		flatpak bool
	}{
		{filepath.Join(env.DataHome, "lutris", "games"), false},
		{filepath.Join(env.Config, "lutris", "games"), false},
		{filepath.Join(env.Home, ".var", "app", "net.lutris.Lutris", "data", "lutris", "games"), true},
		{filepath.Join(env.Home, ".var", "app", "net.lutris.Lutris", "config", "lutris", "games"), true},
	}
	for _, d := range dirs {
		ymls, _ := filepath.Glob(filepath.Join(d.dir, "*.yml"))
		sort.Strings(ymls)
		for _, y := range ymls {
			prefix, slug, err := readLutrisYML(y)
			if err != nil || prefix == "" {
				continue
			}
			if slug == "" { // older files: the name is <slug>-<id>.yml
				slug = strings.TrimSuffix(filepath.Base(y), ".yml")
				if i := strings.LastIndex(slug, "-"); i > 0 {
					slug = slug[:i]
				}
			}
			if within(exe, prefix) {
				cands = append(cands, cand{prefix: prefix, yml: y, slug: slug, flatpak: d.flatpak})
			}
		}
	}
	if len(cands) == 0 {
		return Found{}, ErrNotFound
	}
	// The most specific prefix wins.
	sort.SliceStable(cands, func(i, j int) bool { return len(cands[i].prefix) > len(cands[j].prefix) })
	c := cands[0]
	uri := "lutris:rungame/" + c.slug
	if c.flatpak {
		return Found{Cmd: []string{"flatpak", "run", "net.lutris.Lutris", uri}, Source: c.yml}, nil
	}
	return Found{Cmd: []string{"lutris", uri}, Source: c.yml}, nil
}

// within reports whether path is inside dir (both cleaned, no symlink games).
func within(path, dir string) bool {
	p, d := filepath.Clean(path), filepath.Clean(dir)
	return d != "." && d != "/" && strings.HasPrefix(p, d+string(filepath.Separator))
}

// readLutrisYML pulls game.prefix and game_slug out of a Lutris game file.
// Only these two keys are needed, so a line reader is enough: top-level
// keys start at column 0, the game section's keys are indented under it.
func readLutrisYML(path string) (prefix, slug string, err error) {
	f, err := os.Open(path)
	if err != nil {
		return "", "", err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	section := ""
	for sc.Scan() {
		line := strings.TrimRight(sc.Text(), " \t\r")
		if line == "" || strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		if line[0] != ' ' && line[0] != '\t' {
			k, v, _ := strings.Cut(line, ":")
			section = k
			if k == "game_slug" {
				slug = unquote(v)
			}
			continue
		}
		if section == "game" {
			k, v, _ := strings.Cut(strings.TrimSpace(line), ":")
			if k == "prefix" {
				prefix = unquote(v)
			}
		}
	}
	return prefix, slug, sc.Err()
}

func unquote(v string) string {
	v = strings.TrimSpace(v)
	if len(v) >= 2 && (v[0] == '"' && v[len(v)-1] == '"' || v[0] == '\'' && v[len(v)-1] == '\'') {
		v = v[1 : len(v)-1]
	}
	return v
}

// Split turns a typed command line into arguments: spaces separate, single
// or double quotes group, backslash escapes inside double quotes and outside
// quotes. No shell is involved when the command runs.
func Split(s string) ([]string, error) {
	var out []string
	var cur strings.Builder
	in, quote, esc := false, rune(0), false
	for _, r := range s {
		switch {
		case esc:
			cur.WriteRune(r)
			esc = false
		case r == '\\' && quote != '\'':
			esc, in = true, true
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '"' || r == '\'':
			quote, in = r, true
		case r == ' ' || r == '\t':
			if in {
				out = append(out, cur.String())
				cur.Reset()
				in = false
			}
		default:
			cur.WriteRune(r)
			in = true
		}
	}
	if quote != 0 || esc {
		return nil, fmt.Errorf("unfinished quote or escape in %q", s)
	}
	if in {
		out = append(out, cur.String())
	}
	return out, nil
}

// Join shows arguments as one line that Split reads back.
func Join(args []string) string {
	parts := make([]string, len(args))
	for i, a := range args {
		if a != "" && !strings.ContainsAny(a, " \t\"'\\") {
			parts[i] = a
			continue
		}
		parts[i] = `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(a) + `"`
	}
	return strings.Join(parts, " ")
}

// Start runs the command detached: archivum doesn't wait for the launcher.
func Start(cmd []string) error {
	if len(cmd) == 0 {
		return errors.New("empty launcher command")
	}
	c := exec.Command(cmd[0], cmd[1:]...)
	if err := c.Start(); err != nil {
		return err
	}
	go func() { _ = c.Wait() }() // reap it; its exit status doesn't matter
	return nil
}
