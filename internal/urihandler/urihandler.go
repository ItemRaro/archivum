// Package urihandler makes archivum the handler of curseforge:// links
// (what the Install button on the CurseForge site opens), and gives the
// previous handler back when turned off. Opt-in only (Settings > Addons
// or `archivum curseforge-links on`).
//
// Linux: a hidden desktop entry archivum-curseforge.desktop in
// $XDG_DATA_HOME/applications plus the x-scheme-handler/curseforge default
// in $XDG_CONFIG_HOME/mimeapps.list (the file xdg-mime writes; GNOME, KDE
// and xdg-open read it). Windows: HKCU\Software\Classes\curseforge.
package urihandler

import (
	"strings"
)

// Scheme is the URI scheme archivum can take over.
const Scheme = "curseforge"

// State is what Status reports.
type State struct {
	On      bool   // archivum is the handler
	Current string // the handler now (desktop file id / command), "" = none
	Where   string // the file or registry key involved
}

// OpenArg is the argument archivum is started with: <exe> --open-uri <uri>.
const OpenArg = "--open-uri"

// execQuote quotes one argument for a desktop entry Exec line.
func execQuote(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "`", "\\`", "$", `\$`)
	return `"` + r.Replace(s) + `"`
}
