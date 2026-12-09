package wui

import (
	"encoding/json"
	"strings"
	"time"
)

// AddonUpdate is what the last CurseForge check said about one addon
// (`archivum addons outdated --json`).
type AddonUpdate struct {
	Status  string `json:"status"` // update | maybe | current | nofile | unlinked | unknown
	Main    string `json:"main"`   // main folder (for Link/Update)
	ModID   int    `json:"modId"`
	Via     string `json:"via"`     // archivum | toc | link
	Latest  string `json:"latest"`  // newest file for this game (display name)
	Created string `json:"created"` // its date, local
	Err     string `json:"err"`
}

// outdated mirrors the CLI's JSON (cmd/archivum OutdatedReport).
type outdated struct {
	Updates int `json:"updates"`
	Maybe   int `json:"maybe"`
	Addons  []struct {
		Main    string   `json:"main"`
		Folders []string `json:"folders"`
		ModID   int      `json:"modId"`
		Via     string   `json:"via"`
		Status  string   `json:"status"`
		Err     string   `json:"err"`
		Latest  *struct {
			Name    string    `json:"name"`
			Created time.Time `json:"created"`
		} `json:"latest"`
	} `json:"addons"`
}

// addonUpdates runs the CLI check. offline = cached answers only (pages
// render without waiting for the network); refresh = ask CurseForge again.
func (a *App) addonUpdates(game string, refresh, offline bool) (outdated, error) {
	args := []string{"addons", "outdated", "-g", game, "--json"}
	if refresh {
		args = append(args, "--refresh")
	}
	if offline {
		args = append(args, "--offline")
	}
	var o outdated
	out, err := a.b.Run(args...)
	if err != nil {
		return o, err
	}
	return o, json.Unmarshal([]byte(out), &o)
}

// byFolder indexes the check by folder (lower case).
func (o outdated) byFolder() map[string]*AddonUpdate {
	m := map[string]*AddonUpdate{}
	for _, r := range o.Addons {
		u := &AddonUpdate{Status: r.Status, Main: r.Main, ModID: r.ModID, Via: r.Via, Err: r.Err}
		if r.Latest != nil {
			u.Latest = r.Latest.Name
			if !r.Latest.Created.IsZero() {
				u.Created = r.Latest.Created.Local().Format("2006-01-02")
			}
		}
		for _, f := range r.Folders {
			m[strings.ToLower(f)] = u
		}
	}
	return m
}

// attachUpdates puts the cached check on the installed addon cards.
func (a *App) attachUpdates(game string, list []AddonGroup) {
	o, err := a.addonUpdates(game, false, true)
	if err != nil {
		return // the cards just show no update line
	}
	m := o.byFolder()
	for i := range list {
		for _, f := range list[i].Folders {
			if u := m[strings.ToLower(f)]; u != nil {
				list[i].Update = u
				break
			}
		}
	}
}

// UpdatesResult answers the page's "Check for updates" button.
type UpdatesResult struct {
	Updates int    `json:"updates"`
	Maybe   int    `json:"maybe"`
	Err     string `json:"err"`
}

// CheckAddonUpdates asks CurseForge now (network; read-only, so allowed
// while the game runs).
func (a *App) CheckAddonUpdates(game string) UpdatesResult {
	svc, err := a.service(game)
	if err != nil {
		return UpdatesResult{Err: err.Error()}
	}
	o, err := a.addonUpdates(svc.Inst.Name, true, false)
	if err != nil {
		return UpdatesResult{Err: err.Error()}
	}
	return UpdatesResult{Updates: o.Updates, Maybe: o.Maybe}
}

// UpdateAddon downloads and installs the newest file of one addon (the
// page asked first). While the game runs it is queued for the game's exit.
func (a *App) UpdateAddon(game, folder string) Result {
	svc, err := a.service(game)
	if err != nil {
		return result("", err)
	}
	if strings.TrimSpace(folder) == "" {
		return Result{Err: "no addon given"}
	}
	return result(a.b.Run("addons", "update", "-g", svc.Inst.Name, "--yes", "--", folder))
}

// LinkAddon ties an addon without a CurseForge id to a project (number,
// /projects/<id> link or download link); project "" removes the link.
func (a *App) LinkAddon(game, folder, project string) Result {
	svc, err := a.service(game)
	if err != nil {
		return result("", err)
	}
	if strings.TrimSpace(folder) == "" {
		return Result{Err: "no addon given"}
	}
	if msg := a.blocked(svc, "blocked_addons"); msg != "" {
		return Result{Err: msg} // addons.json lives in WTF: no writes while the game runs
	}
	if strings.TrimSpace(project) == "" {
		return result(a.b.Run("addons", "link", "-g", svc.Inst.Name, "--remove", "--", folder))
	}
	return result(a.b.Run("addons", "link", "-g", svc.Inst.Name, "--", folder, strings.TrimSpace(project)))
}

// addonUpdateCounts sums the cached checks of every registered game (the
// tray notification and the Addons badge).
func (a *App) addonUpdateCounts(refresh, offline bool) (total int, err error) {
	cfg, err := a.b.LoadConfig()
	if err != nil {
		return 0, err
	}
	for _, in := range cfg.Installs {
		o, e := a.addonUpdates(in.Name, refresh, offline)
		if e != nil {
			err = e
			continue
		}
		total += o.Updates
	}
	return total, err
}

// notifyAddonUpdates is the addon half of the tray's "Check for updates"
// and of the daily check: one notification when updates exist. daily
// announces the same count only once.
func (a *App) notifyAddonUpdates(daily bool) {
	n, _ := a.addonUpdateCounts(false, false)
	st := loadUpdateState(a.updateStatePath())
	if n > 0 && (!daily || st.AddonsNotified != n) {
		a.notify(a.t("notify_addon_updates_title"), a.t("notify_addon_updates", n))
	}
	if st.AddonsNotified != n {
		st.AddonsNotified = n
		a.saveUpdateState(st)
	}
}
