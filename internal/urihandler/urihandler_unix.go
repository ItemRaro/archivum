//go:build !windows

package urihandler

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// DesktopID is the hidden desktop entry that receives the links.
const DesktopID = "archivum-curseforge.desktop"

const mimeKey = "x-scheme-handler/" + Scheme

func xdgDir(env, fallback string) (string, error) {
	if d := os.Getenv(env); d != "" && filepath.IsAbs(d) {
		return d, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, fallback), nil
}

func paths() (desktop, mimeapps string, err error) {
	data, err := xdgDir("XDG_DATA_HOME", filepath.Join(".local", "share"))
	if err != nil {
		return "", "", err
	}
	cfg, err := xdgDir("XDG_CONFIG_HOME", ".config")
	if err != nil {
		return "", "", err
	}
	return filepath.Join(data, "applications", DesktopID), filepath.Join(cfg, "mimeapps.list"), nil
}

// Status reports who handles curseforge:// links for this user.
func Status() (State, error) {
	desktop, mimeapps, err := paths()
	if err != nil {
		return State{}, err
	}
	cur, err := getDefault(mimeapps)
	if err != nil {
		return State{}, err
	}
	_, statErr := os.Stat(desktop)
	return State{On: isOurs(cur) && statErr == nil, Current: cur, Where: mimeapps}, nil
}

func isOurs(v string) bool {
	return strings.TrimSuffix(strings.TrimSpace(v), ";") == DesktopID
}

// Enable makes archivum (exe) the handler. It returns the previous handler
// so Disable can give it back ("" = there was none for this user).
func Enable(exe string) (prev string, err error) {
	desktop, mimeapps, err := paths()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(desktop), 0o755); err != nil {
		return "", err
	}
	entry := "[Desktop Entry]\nType=Application\nName=archivum (CurseForge links)\n" +
		"Comment=Install CurseForge addons with archivum\n" +
		"Exec=" + execQuote(exe) + " " + OpenArg + " %u\n" +
		"Icon=archivum\nNoDisplay=true\nTerminal=false\nMimeType=" + mimeKey + ";\n"
	if err := writeAtomic(desktop, []byte(entry), 0o644); err != nil {
		return "", err
	}
	old, err := setDefault(mimeapps, DesktopID)
	if err != nil {
		return "", err
	}
	if isOurs(old) {
		old = "" // already ours: the real previous one is in the config
	}
	return old, nil
}

// Disable gives curseforge:// links back to prev ("" = no user default,
// the system's applies again) when archivum is still the handler, and
// removes archivum's desktop entry.
func Disable(prev string) error {
	desktop, mimeapps, err := paths()
	if err != nil {
		return err
	}
	cur, err := getDefault(mimeapps)
	if err != nil {
		return err
	}
	if isOurs(cur) {
		if _, err := setDefault(mimeapps, prev); err != nil {
			return err
		}
	}
	if err := os.Remove(desktop); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func getDefault(path string) (string, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	section := ""
	sc := bufio.NewScanner(strings.NewReader(string(data)))
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "[") {
			section = line
			continue
		}
		if section != "[Default Applications]" {
			continue
		}
		if k, v, ok := strings.Cut(line, "="); ok && strings.TrimSpace(k) == mimeKey {
			return strings.TrimSpace(v), nil
		}
	}
	return "", sc.Err()
}

// setDefault sets (value "" = removes) the curseforge default in a
// mimeapps.list, keeping every other line, and returns the old value.
func setDefault(path, value string) (old string, err error) {
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	if len(data) > 4<<20 {
		return "", fmt.Errorf("%s is too large", path)
	}
	var out []string
	section, done, sawSection := "", false, false
	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	if len(data) == 0 {
		lines = nil
	}
	for i, raw := range lines {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "[") {
			if section == "[Default Applications]" && !done && value != "" {
				out = append(out, mimeKey+"="+value)
				done = true
			}
			section = line
			if line == "[Default Applications]" {
				sawSection = true
			}
		} else if section == "[Default Applications]" {
			if k, v, ok := strings.Cut(line, "="); ok && strings.TrimSpace(k) == mimeKey {
				old = strings.TrimSpace(v)
				if value != "" && !done {
					out = append(out, mimeKey+"="+value)
					done = true
				}
				continue
			}
		}
		out = append(out, raw)
		if i == len(lines)-1 && section == "[Default Applications]" && !done && value != "" {
			out = append(out, mimeKey+"="+value)
			done = true
		}
	}
	if !sawSection && value != "" {
		if len(out) > 0 {
			out = append(out, "")
		}
		out = append(out, "[Default Applications]", mimeKey+"="+value)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	return old, writeAtomic(path, []byte(strings.Join(out, "\n")+"\n"), 0o644)
}

func writeAtomic(path string, data []byte, mode os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".archivum-*")
	if err != nil {
		return err
	}
	_, err = tmp.Write(data)
	err = errors.Join(err, tmp.Chmod(mode), tmp.Close())
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		return errors.Join(err, os.Remove(tmp.Name()))
	}
	return nil
}
