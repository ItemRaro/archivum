package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"path/filepath"
	"runtime"
	"sort"
	"time"

	"shiva.ddns.net/aerona-bot/archivum/internal/cloudsync"
	"shiva.ddns.net/aerona-bot/archivum/internal/config"
	"shiva.ddns.net/aerona-bot/archivum/internal/gameinstall"
	"shiva.ddns.net/aerona-bot/archivum/internal/remote"
)

// settings keeps archivum's settings in the Cloudsync account (encrypted,
// inside the manifest):
//
//	archivum settings                 what the account has
//	archivum settings push            save shared prefs + this PC's section
//	archivum settings pull [--as ID]  apply the shared prefs; --as also
//	                                  adopts that PC's id, name, comment,
//	                                  backup folder and games (reinstall)
//
// Shared = everything except the game paths: language, keep counts,
// retention days (backups + addon trash), sync interval, side menu and the
// copy folder (one per operating system, used
// only if it works on the receiving PC). This PC's section = registered
// games (paths, launcher command): they never go to another PC unless
// `pull --as` says this PC IS that PC. Sync pause, curseforge:// links and
// autostart are this PC's state (OS entries), not settings. Session,
// password and recovery key are never uploaded.
func (a *app) settings(args []string) error {
	cb := a.cloudBackend()
	if cb == nil {
		if a.cfg.Remote == nil || a.cfg.Remote.Type != "cloud" {
			return errors.New("settings live in the Cloudsync account: set it as remote first (archivum remote set cloud)")
		}
		_, err := a.backend() // the reason (not signed in, ...)
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if len(args) == 0 || args[0] == "show" {
		return a.settingsShow(ctx, cb)
	}
	switch args[0] {
	case "push":
		if len(args) != 1 {
			return errors.New("usage: archivum settings push")
		}
		from, err := a.origin()
		if err != nil {
			return err
		}
		shared, own := a.sharedSettings(), a.ownSettings()
		if err := cb.PutSettings(ctx, from, &shared, &own); err != nil {
			return err
		}
		a.printf("Saved to the Cloudsync account: shared settings + this PC (%s, %d game(s)).\n", from.Machine, len(own.Installs))
		return nil
	case "sync":
		if len(args) != 1 {
			return errors.New("usage: archivum settings sync")
		}
		return a.settingsSync(ctx, cb)
	case "pull":
		fs := flag.NewFlagSet("settings pull", flag.ContinueOnError)
		as := fs.String("as", "", "adopt this device id (this PC is that PC, e.g. after a reinstall)")
		pos, err := parse(fs, args[1:])
		if err != nil {
			return err
		}
		if len(pos) > 0 || (*as != "" && !remote.ValidDevice(*as)) {
			return errors.New("usage: archivum settings pull [--as <device id>]")
		}
		return a.settingsPull(ctx, cb, *as)
	}
	return errors.New("usage: archivum settings [show | push | sync | pull [--as <device id>]]")
}

// sharedSettings are the prefs every PC of the account shares: all of
// archivum's settings except the game paths (Marcus' rule). The copy
// folder is kept per operating system (see cloudsync.SharedSettings).
func (a *app) sharedSettings() cloudsync.SharedSettings {
	compact := a.cfg.SideCompact
	days, trash := a.cfg.RetentionDays, a.cfg.TrashDays
	return cloudsync.SharedSettings{Language: a.cfg.Language, KeepManual: a.cfg.KeepManual,
		KeepAuto: a.cfg.KeepAuto, SyncInterval: a.cfg.SyncInterval, SideCompact: &compact, Theme: a.cfg.Theme,
		RetentionDays: &days, TrashDays: &trash, CopyDirs: map[string]string{runtime.GOOS: a.cfg.CopyDir}}
}

// ownSettings is this PC's section: the registered games (paths and
// launcher command), the only settings that never go to another PC.
func (a *app) ownSettings() cloudsync.DeviceSettings {
	var own cloudsync.DeviceSettings
	for _, in := range a.cfg.Installs {
		own.Installs = append(own.Installs, cloudsync.InstallPaths{Name: in.Name, Exe: in.Exe, Flavor: in.Flavor, Launcher: in.Launcher})
	}
	return own
}

// applyShared applies the account's shared settings to this PC (not
// saved yet). The games are never touched. The copy folder of this
// system is used only if it works here (checkCopyDir); otherwise this
// PC keeps its own and says why.
func (a *app) applyShared(s *cloudsync.SharedSettings) {
	a.cfg.Language, a.cfg.KeepManual, a.cfg.KeepAuto, a.cfg.SyncInterval = s.Language, s.KeepManual, s.KeepAuto, s.SyncInterval
	if s.SideCompact != nil {
		a.cfg.SideCompact = *s.SideCompact
	}
	if s.RetentionDays != nil { // nil: an older client didn't save it
		a.cfg.RetentionDays = *s.RetentionDays
	}
	if s.TrashDays != nil {
		a.cfg.TrashDays = *s.TrashDays
	}
	if s.Theme != "" { // an older client doesn't save it: keep this PC's
		a.cfg.Theme = s.Theme
	}
	dir, ok := s.CopyDirs[runtime.GOOS]
	switch {
	case !ok || dir == a.cfg.CopyDir:
	case dir == "":
		a.cfg.CopyDir = ""
		a.println("Copy folder: none (account setting).")
	default:
		if err := checkCopyDir(dir, a.cfg.BackupDir); err != nil {
			a.printf("Copy folder from the account (%s) not used on this PC: %v. Kept: %s\n", dir, err, copyDirText(a.cfg))
			return
		}
		a.cfg.CopyDir = filepath.Clean(dir)
		a.printf("Copy folder: %s (account setting)\n", a.cfg.CopyDir)
	}
}

const sharedText = "language, keep counts, retention days, sync interval, side menu, copy folder"

// settingsSync is the automatic sync right after signing in: when the
// account already has shared settings they are applied here (the account
// wins over this PC's defaults) and only this PC's section is saved;
// otherwise this PC's settings become the account's.
func (a *app) settingsSync(ctx context.Context, cb *cloudsync.Backend) error {
	s, _, err := cb.Settings(ctx)
	if err != nil {
		return err
	}
	if s != nil && len(a.cfg.Installs) == 0 {
		// A fresh install: take the shared prefs, but don't register this
		// PC yet -- it may be one of the account's PCs (reinstall).
		a.applyShared(s)
		if err := a.cfg.Save(); err != nil {
			return err
		}
		a.println("Settings: applied the account's shared settings. This PC has no games yet: if it is one of the " +
			"account's PCs (reinstall), pick it in Settings > This PC (archivum settings pull --as <id>).")
		return nil
	}
	from, err := a.origin()
	if err != nil {
		return err
	}
	own := a.ownSettings()
	if s == nil {
		shared := a.sharedSettings()
		if err := cb.PutSettings(ctx, from, &shared, &own); err != nil {
			return err
		}
		a.println("Settings: the account had none; saved this PC's (shared settings + this PC).")
		return nil
	}
	a.applyShared(s)
	if err := a.cfg.Save(); err != nil {
		return err
	}
	if err := cb.PutSettings(ctx, from, nil, &own); err != nil {
		return err
	}
	a.println("Settings: applied the account's shared settings (" + sharedText + "); saved this PC's games.")
	return nil
}

func (a *app) settingsShow(ctx context.Context, cb *cloudsync.Backend) error {
	s, devs, err := cb.Settings(ctx)
	if err != nil {
		return err
	}
	names := map[string]string{}
	for _, d := range devs {
		names[d.ID] = d.Name
	}
	if s == nil {
		a.println("Shared settings: none saved yet (archivum settings push).")
	} else {
		a.printf("Shared settings (saved %s by %s):\n  language: %s\n  keep: %d manual, %d automatic\n  sync interval: %s\n",
			s.Updated.Local().Format("2006-01-02 15:04"), dash(names[s.By]), dashAuto(s.Language),
			s.KeepManual, s.KeepAuto, intervalText(s.SyncInterval))
		if s.SideCompact != nil {
			a.printf("  side menu: %s\n", sideMenuText(*s.SideCompact))
		}
		if s.RetentionDays != nil {
			a.printf("  retention: %s\n", daysText(*s.RetentionDays))
		}
		if s.TrashDays != nil {
			a.printf("  addon trash: %s\n", daysText(*s.TrashDays))
		}
		if s.Theme != "" {
			a.printf("  theme: %s\n", s.Theme)
		}
		systems := make([]string, 0, len(s.CopyDirs))
		for k := range s.CopyDirs {
			systems = append(systems, k)
		}
		sort.Strings(systems)
		for _, k := range systems {
			a.printf("  copy folder (%s): %s\n", k, dash(s.CopyDirs[k]))
		}
	}
	me := ""
	if a.cfg.Device != nil {
		me = a.cfg.Device.ID
	}
	for _, d := range devs {
		label := d.Name
		if d.ID == me {
			label += " (this PC)"
		}
		a.printf("\n%s  %s\n", label, d.ID)
		if d.Settings == nil {
			a.println("  no settings saved")
			continue
		}
		if dir := cmp.Or(d.Settings.CopyDir, d.Settings.BackupDir); dir != "" {
			a.printf("  copy folder (older client): %s\n", dir)
		}
		for _, in := range d.Settings.Installs {
			a.printf("  game %s (%s): %s\n", in.Name, in.Flavor, in.Exe)
		}
	}
	return nil
}

func intervalText(m int) string {
	if m == 0 {
		return "default"
	}
	return fmt.Sprintf("%d min", m)
}

func (a *app) settingsPull(ctx context.Context, cb *cloudsync.Backend, as string) error {
	s, devs, err := cb.Settings(ctx)
	if err != nil {
		return err
	}
	if s == nil && as == "" {
		return errors.New("the account has no shared settings yet (archivum settings push on another PC)")
	}
	if s != nil {
		a.applyShared(s)
		a.println("Applied the shared settings (" + sharedText + ").")
	}
	if as != "" {
		var dev *cloudsync.DeviceInfo
		for i := range devs {
			if devs[i].ID == as {
				dev = &devs[i]
			}
		}
		if dev == nil {
			return fmt.Errorf("no device %s in the account (see: archivum device)", as)
		}
		a.cfg.Device = &config.Device{ID: dev.ID, Name: dev.Name, Comment: dev.Comment}
		a.printf("This PC is now %q (%s): its new backups count as that PC's.\n", dev.Name, dev.ID)
		if ds := dev.Settings; ds != nil {
			// Older clients kept the folder in the PC's section (a user-
			// chosen backup folder becomes the copy folder, like a local
			// migration); used only when the account has none for this
			// system and the folder works here.
			shared := false
			if s != nil {
				_, shared = s.CopyDirs[runtime.GOOS]
			}
			if dir := cmp.Or(ds.CopyDir, ds.BackupDir); dir != "" && !shared && checkCopyDir(dir, a.cfg.BackupDir) == nil {
				a.cfg.CopyDir = filepath.Clean(dir)
				a.printf("Copy folder: %s\n", dir)
			}
			for _, in := range ds.Installs {
				a.adoptInstall(in)
			}
		}
	}
	return a.cfg.Save()
}

// adoptInstall registers a game from the account if its exe is really
// there (paths are checked again like `archivum add`).
func (a *app) adoptInstall(p cloudsync.InstallPaths) {
	inst, err := gameinstall.Detect(p.Exe, p.Flavor)
	if err != nil {
		a.printf("Game %s: not found at %s (%v); add it again or use Detect.\n", p.Name, p.Exe, err)
		return
	}
	inst.Name, inst.Launcher = p.Name, p.Launcher
	for _, other := range a.cfg.Installs {
		if other.Name != inst.Name && other.Flavor == inst.Flavor {
			a.printf("Game %s: flavor %s is already registered as %q; skipped.\n", p.Name, inst.Flavor, other.Name)
			return
		}
	}
	a.cfg.Upsert(inst)
	a.printf("Game %s (%s): %s\n", inst.Name, inst.Flavor, inst.Exe)
}
