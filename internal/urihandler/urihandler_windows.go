//go:build windows

package urihandler

import (
	"bytes"
	"fmt"
	"os/exec"
	"strings"
	"syscall"
)

const regKey = `HKCU\Software\Classes\` + Scheme

const cmdKey = regKey + `\shell\open\command`

// reg runs reg.exe without flashing a console window.
func reg(args ...string) (string, error) {
	cmd := exec.Command("reg.exe", args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	if err != nil {
		return out.String(), fmt.Errorf("reg %s: %w: %s", args[0], err, strings.TrimSpace(out.String()))
	}
	return out.String(), nil
}

// current reads the open command of curseforge:// for this user ("" = none).
func current() string {
	out, err := reg("query", cmdKey, "/ve")
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(out, "\n") {
		if _, v, ok := strings.Cut(line, "REG_SZ"); ok {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func ourCommand(exe string) string { return `"` + exe + `" ` + OpenArg + ` "%1"` }

func isOursCmd(v string) bool {
	return strings.Contains(v, OpenArg) && strings.Contains(strings.ToLower(v), "archivum")
}

// Status reports who handles curseforge:// links for this user.
func Status() (State, error) {
	cur := current()
	return State{On: isOursCmd(cur), Current: cur, Where: regKey}, nil
}

// Enable makes archivum (exe) the handler; it returns the previous open
// command ("" = none for this user).
func Enable(exe string) (string, error) {
	prev := current()
	if isOursCmd(prev) {
		prev = ""
	}
	for _, args := range [][]string{
		{"add", regKey, "/ve", "/d", "URL:CurseForge link", "/f"},
		{"add", regKey, "/v", "URL Protocol", "/d", "", "/f"},
		{"add", cmdKey, "/ve", "/d", ourCommand(exe), "/f"},
	} {
		if _, err := reg(args...); err != nil {
			return "", err
		}
	}
	return prev, nil
}

// Disable gives the previous open command back, or removes the key when
// there was none; a handler the user set meanwhile is left alone.
func Disable(prev string) error {
	if !isOursCmd(current()) {
		return nil
	}
	if prev != "" {
		_, err := reg("add", cmdKey, "/ve", "/d", prev, "/f")
		return err
	}
	_, err := reg("delete", regKey, "/f")
	return err
}
