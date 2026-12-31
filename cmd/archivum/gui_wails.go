//go:build wails

package main

import (
	"fmt"
	"os"

	"github.com/ItemRaro/archivum/internal/proc"
	"github.com/ItemRaro/archivum/internal/wui"
)

// runGUI opens the Wails v3 window (built with -tags
// wails,production plus gtk3 on Linux) and blocks until the app quits.
// hidden (--tray) starts in the system tray without the window; uri is a
// curseforge:// link to offer for install (--open-uri).
func runGUI(hidden bool, uri string) {
	err := wui.Run(wui.Backend{Run: cliRun, Running: proc.Running, WaitExit: proc.WaitExit, LoadConfig: loadConfig,
		Launcher: launcherCmd, SessionPath: sessionPath, Version: version, Locale: wui.SystemLocale(),
		Hidden: hidden, Warn: guiWarn, OpenURI: uri, Relaunch: relaunch})
	if err != nil {
		guiWarn(err.Error())
		os.Exit(1)
	}
}

// runNotice shows one notice window for the running tray app.
func runNotice() {
	if err := wui.RunNotice(os.Stdin, os.Stdout); err != nil {
		guiWarn(err.Error())
		os.Exit(1)
	}
}

// guiWarn prints to the terminal archivum was started from (if any).
func guiWarn(msg string) {
	attachConsole()
	fmt.Fprintln(os.Stderr, "archivum:", msg)
}
