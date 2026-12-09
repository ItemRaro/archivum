package wui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ItemRaro/archivum/internal/autosync"
	"github.com/ItemRaro/archivum/internal/config"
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
		st := loadUpdateState(a.updateStatePath())
		st.Notified = u.Latest // the daily check won't repeat this version
		a.saveUpdateState(st)
	}
}

// The tray app's own daily update check (Marcus: once a day, both OSes,
// only a notification -- never an install --, never while the game runs,
// one notification per version). The scheduler (package autosync) decides
// when; this file keeps the state across restarts.

// UpdateState is <data dir>/update-check.json.
type UpdateState struct {
	Checked  time.Time `json:"checked"`  // last daily check (zero = never)
	Notified string    `json:"notified"` // newest version already announced
	// AddonsNotified = the addon update count the daily check announced.
	AddonsNotified int `json:"addons_notified,omitempty"`
}

// updateStartDelay keeps the first check off the app start.
const updateStartDelay = 2 * time.Minute

func (a *App) updateStatePath() string {
	return filepath.Join(config.DataDir(), "update-check.json")
}

// loadUpdateState reads the state; a missing or broken file = zero state
// (worst case one extra check and notification).
func loadUpdateState(path string) UpdateState {
	var st UpdateState
	raw, err := os.ReadFile(path) // #nosec G304 -- our own data file
	if err != nil || len(raw) > 4096 || json.Unmarshal(raw, &st) != nil {
		return UpdateState{}
	}
	if len(st.Notified) > 64 {
		st.Notified = ""
	}
	return st
}

func (a *App) saveUpdateState(st UpdateState) {
	path := a.updateStatePath()
	raw, err := json.Marshal(st)
	if err == nil {
		err = os.MkdirAll(filepath.Dir(path), 0o700)
	}
	if err == nil {
		tmp := path + ".tmp"
		if err = os.WriteFile(tmp, raw, 0o600); err == nil {
			err = os.Rename(tmp, path)
		}
	}
	if err != nil {
		a.warn("update check state not saved: " + err.Error())
	}
}

// dailyUpdateNext is when the first daily check is due: a day after the
// saved one, and never right at start.
func (a *App) dailyUpdateNext(now time.Time) time.Time {
	next := now.Add(updateStartDelay)
	if st := loadUpdateState(a.updateStatePath()); !st.Checked.IsZero() && st.Checked.Before(now) {
		if due := st.Checked.Add(autosync.DefaultDaily); due.After(next) {
			next = due
		}
	}
	return next
}

// dailyUpdateCheck is the scheduler's daily job: ask the update server,
// notify once per new version, remember the check. Dev builds, errors and
// "up to date" stay quiet.
func (a *App) dailyUpdateCheck() {
	st := loadUpdateState(a.updateStatePath())
	u := a.UpdateCheck()
	st.Checked = time.Now().UTC()
	if u.Error == "" && u.Newer && !u.DevBuild && u.Latest != "" && u.Latest != st.Notified {
		a.notify(a.t("notify_app_update_title"), a.t("notify_app_update", u.Latest, u.Current))
		st.Notified = u.Latest
	}
	a.saveUpdateState(st)
	a.notifyAddonUpdates(true)
}
