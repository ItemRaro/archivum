//go:build wails

package main

import (
	"fmt"
	"os"

	"shiva.ddns.net/aerona-bot/archivum/internal/proc"
	"shiva.ddns.net/aerona-bot/archivum/internal/wui"
)

// runGUI opens the Wails v3 window (prototype, built with -tags
// wails,production plus gtk3 on Linux) and blocks until the app quits.
func runGUI() {
	err := wui.Run(wui.Backend{Run: cliRun, Running: proc.Running, LoadConfig: loadConfig,
		Launcher: launcherCmd, SessionPath: sessionPath, Version: version, Locale: wui.SystemLocale()})
	if err != nil {
		attachConsole()
		fmt.Fprintln(os.Stderr, "archivum:", err)
		os.Exit(1)
	}
}
