package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ItemRaro/archivum/internal/addondl"
	"github.com/ItemRaro/archivum/internal/addoninst"
	"github.com/ItemRaro/archivum/internal/addonqueue"
	"github.com/ItemRaro/archivum/internal/addons"
	"github.com/ItemRaro/archivum/internal/backup"
	"github.com/ItemRaro/archivum/internal/cffile"
	"github.com/ItemRaro/archivum/internal/proc"
)

// Every addon process (install, update, match the backup, uninstall) goes
// through the queue (Marcus): it is queued, then run right away when the
// game is closed, or by the tray app when the game closes (after the
// game-exit backup).

// enqueue puts one process in the queue and says so. The same process
// already waiting is not queued twice.
func (a *app) enqueue(spec addonqueue.Spec, addonsDir string) error {
	it, _, err := addonQueue().Put(spec, addonsDir, addoninst.DefaultLimits)
	if errors.Is(err, addonqueue.ErrQueued) {
		a.printf("Already queued (id %s): %s\n", it.ID, it.Label())
		return nil
	}
	if err != nil {
		return err
	}
	a.printf("Queued %s (id %s): %s\n", queueName(it), it.ID, it.Label())
	return nil
}

func queueName(it addonqueue.Item) string {
	switch {
	case it.Name != "":
		return it.Name
	case it.Title != "":
		return it.Title
	}
	return strings.Join(it.Folders, ", ")
}

// afterQueue runs the game's queue now, unless the game runs (the tray app
// runs it when the game closes) or the caller only wanted to queue.
func (a *app) afterQueue(s *backup.Service, queueOnly bool) error {
	running, pid, supported := proc.Running(s.Inst.Exe)
	switch {
	case queueOnly:
		a.println("Runs when the game closes, or with `archivum addons queue --run`.")
		return nil
	case running:
		a.printf("The game is running (pid %d): the queue runs when it closes, right after the game-exit backup.\n", pid)
		return nil
	case !supported:
		a.println("warning: cannot check whether the game is running on this OS; make sure it is closed.")
	}
	a.println()
	return a.runQueue(s)
}

// runQueue processes the game's queue (the game must be closed) and tells
// every step: what each item is, the download, the zip check, versions
// before and after, where replaced folders went, how long it took.
func (a *app) runQueue(s *backup.Service) error {
	q := addonQueue()
	items, err := q.For(s.Inst.Name)
	if err != nil {
		return err
	}
	if len(items) == 0 {
		a.println("The addon queue is empty.")
		return nil
	}
	build := gameBuild(s)
	stop := func() bool { r, _, _ := proc.Running(s.Inst.Exe); return r }
	infos := map[string]cffile.Info{}
	h := addonqueue.Hooks{
		Stop: stop,
		Fetch: func(it addonqueue.Item, dir string) (string, error) {
			res, err := a.fetchTo(it.Link, dir)
			return res.Path, err
		},
		Check: func(it addonqueue.Item, p addoninst.Plan) error {
			return a.queueCheck(it, p, s, build, infos)
		},
		Log: func(line string) { a.println(line) },
		Done: func(o addonqueue.Outcome) {
			if o.Err != nil || o.Item.KindOf() == addonqueue.KindUninstall || len(o.Installed) == 0 {
				return
			}
			name := o.Item.Name
			if name == "" {
				name = o.Zip
			}
			src := installSource(name, o.Item.Link, o.SHA256)
			info, ok := infos[o.Item.ID]
			addFileInfo(&src, info, ok, s.Inst.Flavor, build)
			a.recordInstall(s, o.Installed, src)
			if o.Item.NoCompare {
				a.recordNoCompare(s, o.Item.Folders, o.Installed)
			}
		},
	}
	a.printf("Addon queue of %s: %d item(s).\n", s.Inst.Name, len(items))
	start := time.Now()
	outs, err := q.Run(s.Inst.Name, s.Inst.AddOnsDir(), addoninst.DefaultLimits, h)
	done := map[string]int{}
	failed := 0
	for _, o := range outs {
		if o.Err != nil {
			failed++
			continue
		}
		done[o.Item.KindOf()]++
	}
	var parts []string
	for _, k := range []struct{ kind, word string }{
		{addonqueue.KindInstall, "installed"}, {addonqueue.KindUpdate, "updated"},
		{addonqueue.KindBackup, "matched to the backup"}, {addonqueue.KindUninstall, "removed"},
	} {
		if n := done[k.kind]; n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", n, k.word))
		}
	}
	if failed > 0 {
		parts = append(parts, fmt.Sprintf("%d failed", failed))
	}
	if len(parts) == 0 {
		parts = append(parts, "nothing done")
	}
	a.printf("\nQueue finished in %.1f s: %s.\n", time.Since(start).Seconds(), strings.Join(parts, ", "))
	if left := len(items) - len(outs); left > 0 {
		a.printf("%d item(s) still wait in the queue.\n", left)
	}
	ok := len(outs) - failed
	a.printf("Install queue: installed %d, failed %d.\n", ok, failed)
	if ok > 0 && !stop() {
		a.pruneTrash(s.Inst.AddOnsDir())
	}
	if err == nil && failed > 0 {
		err = fmt.Errorf("%d queued item(s) failed; they stay in the queue with the reason", failed)
	}
	return err
}

// recordNoCompare keeps an update made with --no-compare out of the
// comparison with the backups made before it: the addon's folders as
// installed now become what those backups expect.
func (a *app) recordNoCompare(s *backup.Service, before, installed []string) {
	list, err := addons.Scan(s.Inst.AddOnsDir())
	if err == nil {
		now := map[string]bool{}
		for _, f := range installed {
			now[strings.ToLower(f)] = true
		}
		var after []addons.Addon
		for _, x := range list {
			if now[strings.ToLower(x.Folder)] {
				after = append(after, x)
			}
		}
		err = s.RecordNoCompare(before, after, time.Now())
	}
	if err != nil {
		a.printf("  warning: couldn't keep the update out of the backup comparison: %v\n", err)
		return
	}
	a.println("  not compared with older backups (updated without comparison)")
}

// fetchTo downloads a queued link into dir, telling what it fetches.
func (a *app) fetchTo(link, dir string) (addondl.Result, error) {
	l, err := addonDownloader.Parse(link)
	if err != nil {
		return addondl.Result{}, err
	}
	if l.ModID != "" {
		a.printf("  downloading from CurseForge (project %s, file %s)\n", l.ModID, l.File)
	} else {
		a.printf("  downloading %s\n", strings.TrimSpace(link))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	res, err := addonDownloader.Download(ctx, link, dir)
	if err != nil {
		return res, err
	}
	a.printf("  downloaded %s (%s)\n", res.Name, humanBytes(res.Size))
	return res, nil
}

// queueCheck is the game-version rule right before a queued zip is
// installed: what CurseForge says about the file, else the addon's own
// .toc. A file the user accepted for another version (AnyVersion) passes.
func (a *app) queueCheck(it addonqueue.Item, p addoninst.Plan, s *backup.Service, build string, infos map[string]cffile.Info) error {
	if info, ok := a.curseForgeFile(it.Link); ok {
		infos[it.ID] = info
		a.printf("  CurseForge file: %s, updated %s, for WoW %s\n", dash(info.FileName),
			fileDate(info.Updated), dash(strings.Join(info.GameVersions, ", ")))
		if fits, known := cffile.Compatible(info.GameVersions, build); known {
			if !fits && !it.AnyVersion {
				return &addons.GameVersionError{Msg: fmt.Sprintf("%s is made for WoW %s, not for this game (%s %s)",
					dash(info.FileName), strings.Join(info.GameVersions, ", "), s.Inst.Flavor, build)}
			}
			return nil
		}
	}
	if it.AnyVersion {
		return nil
	}
	if other, _ := tocVersionCheck(p, build); len(other) > 0 {
		return &addons.GameVersionError{Msg: fmt.Sprintf("the .toc of %s is made for another game version, not for this game (%s %s)",
			strings.Join(other, ", "), s.Inst.Flavor, build)}
	}
	return nil
}

// fileDate is a CurseForge file date for the output ("-" when unknown).
func fileDate(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	return t.Local().Format("2006-01-02")
}
