package wui

import (
	"errors"
	"os"
	"path/filepath"
)

// Exporting a backup (e.g. to hand it to a friend). The destination comes
// ONLY from the system save dialog; JS never sends a path. When the chosen
// file already exists the window asks first (GTK's save dialog doesn't),
// then ExportReplace finishes the pending export.

// ExportResult is Result plus Replace = the existing file name to confirm.
type ExportResult struct {
	Result
	Replace string `json:"replace,omitempty"`
}

type pendingExport struct{ game, src, dst string }

// ExportBackup asks where to save a copy of backup file of game.
func (a *App) ExportBackup(game, file string) ExportResult {
	if a.host == nil {
		return ExportResult{Result: result("", errors.New("no window"))}
	}
	svc, err := a.service(game)
	if err != nil {
		return ExportResult{Result: result("", err)}
	}
	e, err := entry(svc, file)
	if err != nil {
		return ExportResult{Result: result("", err)}
	}
	dst, err := a.host.SaveFile(a.t("export_title"), file)
	if err != nil || dst == "" {
		return ExportResult{Result: result("", err)} // cancelled = nothing
	}
	p := pendingExport{game: svc.Inst.Name, src: e.Path, dst: dst}
	if _, err := os.Lstat(dst); err == nil {
		a.mu.Lock()
		a.export = &p
		a.mu.Unlock()
		return ExportResult{Replace: filepath.Base(dst)}
	}
	return ExportResult{Result: a.runExport(p, false)}
}

// ExportReplace finishes the export waiting for the replace confirmation.
func (a *App) ExportReplace() Result {
	a.mu.Lock()
	p := a.export
	a.export = nil
	a.mu.Unlock()
	if p == nil {
		return Result{Err: a.t("export_none")}
	}
	return a.runExport(*p, true)
}

func (a *App) runExport(p pendingExport, force bool) Result {
	args := []string{"export", "-g", p.game, p.src, p.dst}
	if force {
		args = append(args, "--force")
	}
	return result(a.b.Run(args...))
}
