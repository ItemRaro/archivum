package wui

import (
	"encoding/json"
	"strings"
	"time"
)

// AddonUpdate is what the last CurseForge check said about one addon
// (`archivum addons outdated --json`).
type AddonUpdate struct {
	Status    string `json:"status"` // update | maybe | current | nofile | unlinked | unknown
	Main      string `json:"main"`   // main folder (for Link/Update)
	ModID     int    `json:"modId"`
	Via       string `json:"via"`       // archivum | toc | link
	Installed string `json:"installed"` // version in the AddOns folder (.toc), always
	Latest    string `json:"latest"`    // newest file for this game (display name)
	Created   string `json:"created"`   // its date, local
	Err       string `json:"err"`
	NeedsLink bool   `json:"needsLink"` // can't be tied to CurseForge: suggest linking
	// The newest backup's version of the addon.
	Backup        string `json:"backup"`        // backup file ("" = no backup)
	BackupListed  bool   `json:"backupListed"`  // the backup lists the addon
	BackupVersion string `json:"backupVersion"` // its version there
	BackupSame    bool   `json:"backupSame"`    // = the installed version
	BackupFile    string `json:"backupFile"`    // CurseForge file with that version ("" = not found)
}

// outdated mirrors the CLI's JSON (cmd/archivum OutdatedReport).
type outdated struct {
	Updates   int    `json:"updates"`
	Maybe     int    `json:"maybe"`
	Backup    string `json:"backup"`
	Differ    int    `json:"differ"`
	Match     int    `json:"match"`
	NeedsLink int    `json:"needsLink"`
	Addons    []struct {
		Main      string   `json:"main"`
		Folders   []string `json:"folders"`
		Version   string   `json:"version"`
		ModID     int      `json:"modId"`
		Via       string   `json:"via"`
		Status    string   `json:"status"`
		Err       string   `json:"err"`
		NeedsLink bool     `json:"needsLink"`
		Latest    *struct {
			Name    string    `json:"name"`
			Created time.Time `json:"created"`
		} `json:"latest"`
		Backup *struct {
			Backup  string `json:"backup"`
			Version string `json:"version"`
			Listed  bool   `json:"listed"`
			Same    bool   `json:"same"`
			File    *struct {
				Name string `json:"name"`
			} `json:"file"`
		} `json:"backup"`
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
	run := a.b.Run
	if offline && a.ro != nil {
		run = a.ro // cached answers only: needn't wait for a queue run
	}
	out, err := run(args...)
	if err != nil {
		return o, err
	}
	return o, json.Unmarshal([]byte(out), &o)
}

// byFolder indexes the check by folder (lower case).
func (o outdated) byFolder() map[string]*AddonUpdate {
	m := map[string]*AddonUpdate{}
	for _, r := range o.Addons {
		u := &AddonUpdate{Status: r.Status, Main: r.Main, ModID: r.ModID, Via: r.Via, Err: r.Err,
			Installed: r.Version, NeedsLink: r.NeedsLink}
		if b := r.Backup; b != nil {
			u.Backup, u.BackupListed, u.BackupVersion, u.BackupSame = b.Backup, b.Listed, b.Version, b.Same
			if b.File != nil {
				u.BackupFile = b.File.Name
			}
		}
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
	Updates   int    `json:"updates"`
	Maybe     int    `json:"maybe"`
	Differ    int    `json:"differ"`    // versions that differ from the newest backup
	Match     int    `json:"match"`     // ... that can be matched
	NeedsLink int    `json:"needsLink"` // addons to link to CurseForge
	Err       string `json:"err"`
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
	return UpdatesResult{Updates: o.Updates, Maybe: o.Maybe, Differ: o.Differ, Match: o.Match, NeedsLink: o.NeedsLink}
}

// UpdateAddon queues the newest file of one addon (the page asked
// first); the queue runs now when the game is closed, else when it closes.
// noCompare = the dialog's "don't compare with the previous backup" box.
func (a *App) UpdateAddon(game, folder string, noCompare bool) Result {
	svc, err := a.service(game)
	if err != nil {
		return result("", err)
	}
	if strings.TrimSpace(folder) == "" {
		return Result{Err: "no addon given"}
	}
	a.rememberNoCompare(noCompare)
	return a.enqueue(svc.Inst.Name, updateArgs(svc.Inst.Name, noCompare, "--", folder)...)
}

// UpdateAll queues every addon with an update ("Update all").
func (a *App) UpdateAll(game string, noCompare bool) Result {
	svc, err := a.service(game)
	if err != nil {
		return result("", err)
	}
	a.rememberNoCompare(noCompare)
	return a.enqueue(svc.Inst.Name, updateArgs(svc.Inst.Name, noCompare, "--all")...)
}

// updateArgs is the queue-only `addons update` command line.
func updateArgs(game string, noCompare bool, what ...string) []string {
	args := []string{"addons", "update", "-g", game, "--yes", "--queue"}
	if noCompare {
		args = append(args, "--no-compare")
	}
	return append(args, what...)
}

// rememberNoCompare saves the box's state as the next default (only when
// it changed: config writes are cheap but not free).
func (a *App) rememberNoCompare(on bool) {
	cfg, err := a.b.LoadConfig()
	if err != nil || cfg.UpdateNoCompare == on {
		return
	}
	v := "on"
	if on {
		v = "off"
	}
	if _, err := a.b.Run("config", "update-compare", v); err != nil {
		a.warn("update-compare not saved: " + err.Error())
	}
}

// MatchBackup queues the backup's version of one addon (folder) or of
// every addon that differs (folder ""): the exact CurseForge file the
// backup lists, downloaded when the queue runs. backup = file name ("" =
// the newest backup).
func (a *App) MatchBackup(game, folder, backup string) Result {
	svc, err := a.service(game)
	if err != nil {
		return result("", err)
	}
	args := []string{"addons", "match-backup", "-g", svc.Inst.Name, "--yes", "--queue"}
	if b := strings.TrimSpace(backup); b != "" {
		args = append(args, "--backup", b)
	}
	if strings.TrimSpace(folder) == "" {
		args = append(args, "--all")
	} else {
		args = append(args, "--", folder)
	}
	return a.enqueue(svc.Inst.Name, args...)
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
		a.notify("addons/manage", a.t("notify_addon_updates_title"), a.t("notify_addon_updates", n))
	}
	if st.AddonsNotified != n {
		st.AddonsNotified = n
		a.saveUpdateState(st)
	}
}
