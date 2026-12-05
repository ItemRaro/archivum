package main

import (
	"fmt"
	"time"

	"shiva.ddns.net/aerona-bot/archivum/internal/addoninst"
	"shiva.ddns.net/aerona-bot/archivum/internal/backup"
)

// retention is the configured backup retention (see backup.Retention).
func (a *app) retention() backup.Retention {
	return backup.Retention{KeepManual: a.cfg.KeepManual, KeepAuto: a.cfg.KeepAuto, Days: a.cfg.RetentionDays}
}

// retentionText describes the rules for prune messages.
func retentionText(keep, keepAuto, days int) string {
	if days <= 0 {
		return fmt.Sprintf("keeping %d manual, %d automatic", keep, keepAuto)
	}
	return fmt.Sprintf("keeping %d days, at least %d manual and %d automatic", days, keep, keepAuto)
}

func daysText(n int) string {
	if n <= 0 {
		return "off"
	}
	return fmt.Sprintf("%d days", n)
}

// pruneTrash empties addon trash dirs older than `config trash-days`
// after an addon install/uninstall (the caller already made sure the game
// is closed). Off by default: the trash is the undo of every addon change.
func (a *app) pruneTrash(addonsDir string) {
	if a.cfg.TrashDays <= 0 {
		return
	}
	done, err := addoninst.PruneTrash(addonsDir, time.Duration(a.cfg.TrashDays)*24*time.Hour, time.Now())
	if len(done) > 0 {
		a.printf("Emptied %d trash folder(s) older than %d days from %s.\n", len(done), a.cfg.TrashDays, addoninst.TrashName)
	}
	if err != nil {
		a.printf("Warning: emptying old %s folders: %v\n", addoninst.TrashName, err)
	}
}
