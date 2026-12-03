package wui

import (
	"encoding/json"
	"strings"
)

// AppUpdate is `archivum update --json`: this version vs the newest
// release on the public update server.
type AppUpdate struct {
	Current  string `json:"current"`
	Latest   string `json:"latest"`
	Released string `json:"released"`
	Newer    bool   `json:"newer"`
	DevBuild bool   `json:"dev_build"`
	CanApply bool   `json:"can_apply"`
	Error    string `json:"error"`
}

// UpdateCheck asks the update server for the newest archivum release.
func (a *App) UpdateCheck() AppUpdate {
	out, err := a.b.Run("update", "--json")
	var u AppUpdate
	if err != nil {
		u.Current, u.Error = a.b.Version, err.Error()
		return u
	}
	if jerr := json.Unmarshal([]byte(strings.TrimSpace(out)), &u); jerr != nil {
		u.Current, u.Error = a.b.Version, jerr.Error()
	}
	return u
}

// UpdateInstall downloads the new release (size + SHA-256 checked) and
// replaces this binary; the user restarts archivum to use it.
func (a *App) UpdateInstall() Result {
	return result(a.b.Run("update", "install"))
}

// notifyAppUpdate is the app-version half of the tray's "Check for
// updates": one notification when a newer release exists (errors and
// "up to date" stay quiet, the sync notification already answered the
// click).
func (a *App) notifyAppUpdate() {
	if u := a.UpdateCheck(); u.Newer {
		a.notify(a.t("notify_app_update_title"), a.t("notify_app_update", u.Latest, u.Current))
	}
}
