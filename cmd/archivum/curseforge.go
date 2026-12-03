package main

import (
	"errors"
	"os"
	"path/filepath"

	"shiva.ddns.net/aerona-bot/archivum/internal/urihandler"
)

// Hooks the tests replace: the OS handler registration and the path of
// this binary (what the desktop entry / registry key starts).
var (
	uriStatus  = urihandler.Status
	uriEnable  = urihandler.Enable
	uriDisable = urihandler.Disable
	selfExe    = func() (string, error) {
		exe, err := os.Executable()
		if err != nil {
			return "", err
		}
		if r, err := filepath.EvalSymlinks(exe); err == nil {
			exe = r
		}
		return exe, nil
	}
)

// curseforgeLinks shows or switches whether archivum handles curseforge://
// links (the Install button on the CurseForge site). Opt-in; "off" gives
// the links back to the handler that was set before.
func (a *app) curseforgeLinks(args []string) error {
	if len(args) > 1 {
		return errors.New("usage: archivum curseforge-links [status | on | off]")
	}
	cmd := "status"
	if len(args) == 1 {
		cmd = args[0]
	}
	st, err := uriStatus()
	if err != nil {
		return err
	}
	switch cmd {
	case "status":
	case "on":
		exe, err := selfExe()
		if err != nil {
			return err
		}
		prev, err := uriEnable(exe)
		if err != nil {
			return err
		}
		if !st.On { // keep the handler saved the first time
			a.cfg.CurseForgePrev = prev
			if err := a.cfg.Save(); err != nil {
				return err
			}
		}
	case "off":
		if err := uriDisable(a.cfg.CurseForgePrev); err != nil {
			return err
		}
		if a.cfg.CurseForgePrev != "" {
			a.cfg.CurseForgePrev = ""
			if err := a.cfg.Save(); err != nil {
				return err
			}
		}
	default:
		return errors.New("usage: archivum curseforge-links [status | on | off]")
	}
	if cmd != "status" {
		if st, err = uriStatus(); err != nil {
			return err
		}
	}
	if st.On {
		a.printf("CurseForge links: on (archivum opens curseforge:// links)\n")
		prev := a.cfg.CurseForgePrev
		if prev == "" {
			prev = "none"
		}
		a.printf("  given back on \"off\": %s\n", prev)
	} else {
		cur := st.Current
		if cur == "" {
			cur = "none set for this user"
		}
		a.printf("CurseForge links: off (handler: %s)\n", cur)
	}
	a.printf("  where: %s\n", st.Where)
	return nil
}
