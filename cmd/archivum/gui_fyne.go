//go:build !wails

package main

import (
	fyneapp "fyne.io/fyne/v2/app"

	"shiva.ddns.net/aerona-bot/archivum/internal/gui"
	"shiva.ddns.net/aerona-bot/archivum/internal/proc"
)

// appID names archivum's Fyne preferences/storage folder.
const appID = "br.com.occuria.archivum"

// runGUI opens the desktop window and blocks until it is closed. The Fyne
// window has no tray, so hidden (--tray) is ignored.
func runGUI(hidden bool) {
	_ = hidden
	a := fyneapp.NewWithID(appID)
	g := gui.New(a, gui.Backend{Run: cliRun, Running: proc.Running, LoadConfig: loadConfig, Version: version})
	g.Window().ShowAndRun()
}
