package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/ItemRaro/archivum/internal/backup"
	"github.com/ItemRaro/archivum/internal/remote"
	"github.com/ItemRaro/archivum/internal/syncstate"
	"github.com/ItemRaro/archivum/internal/wtf"
)

// syncCmd implements `archivum sync` (decision table in docs/sync.md).
// It never restores without the restore plan and a confirmation (or --yes).
func (a *app) syncCmd(args []string) error {
	fs := flag.NewFlagSet("sync", flag.ContinueOnError)
	game := fs.String("g", "", "game name")
	keep := fs.String("keep", "", "when both sides changed: local or remote")
	yes := fs.Bool("yes", false, "restore without asking")
	bg := fs.Bool("background", false, "push new backups and download new remote ones; never restore")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 0 || (*keep != "" && *keep != "local" && *keep != "remote") || (*bg && (*keep != "" || *yes)) {
		return errors.New("usage: archivum sync [-g game] [--keep local|remote] [--yes] | archivum sync [-g game] --background")
	}
	b, err := a.backend()
	if err != nil {
		return err
	}
	s, err := a.service(*game)
	if err != nil {
		return err
	}
	ctx := context.Background()
	if *bg {
		return a.syncBackground(ctx, b, s)
	}
	objs, err := b.List(ctx, s.Inst.Flavor)
	if err != nil {
		return err
	}
	st, err := syncstate.Load(syncstate.PathFor(a.cfg.Path()))
	if err != nil {
		return err
	}
	base, hasBase := st.Get(s.Inst.Flavor)
	local, legacy, err := wtf.SyncHashes(s.Inst.WTFDir())
	if err != nil {
		return err
	}
	var newest *remote.Object
	if len(objs) > 0 {
		newest = &objs[len(objs)-1]
	}
	// legacy: a base recorded by archivum 0.7 or older (no addon list in
	// the hash) still counts as unchanged.
	localChanged := !hasBase || (local != base.SyncHash && legacy != base.SyncHash)
	remoteChanged := newest != nil && (!hasBase || newest.Key != base.Key)

	switch {
	case newest == nil:
		return a.syncPush(s)
	case !localChanged && !remoteChanged:
		_, name, _ := remote.SplitKey(base.Key)
		a.printf("Up to date (synced with %s).\n", name)
		return nil
	case localChanged && !remoteChanged:
		return a.syncPush(s)
	case !localChanged && remoteChanged:
		return a.syncPull(ctx, b, s, *newest, *yes)
	}
	// Both sides changed since the base (or this PC never synced and the
	// remote already has backups).
	switch *keep {
	case "local":
		return a.syncPush(s)
	case "remote":
		return a.syncPull(ctx, b, s, *newest, *yes)
	}
	_, rname, _ := remote.SplitKey(newest.Key)
	rn, _ := backup.ParseName(rname)
	if hasBase {
		_, bname, _ := remote.SplitKey(base.Key)
		a.printf("Both sides changed since the last sync (%s):\n", bname)
		a.println("  this PC: WTF has changed since then")
	} else {
		a.println("This PC has never synced and the remote already has backups:")
		a.println("  this PC: its current WTF")
	}
	a.printf("  remote:  %s, from %s\n", rn.Time.Local().Format("2006-01-02 15:04"), dash(newest.Machine))
	a.println("Nothing was changed. Choose which one wins:")
	a.println("  archivum sync --keep local    back up this PC and push it")
	a.println("  archivum sync --keep remote   restore the remote backup here (safety backup first)")
	return errors.New("sync stopped: both sides changed")
}

// syncPush backs up WTF (reusing the newest backup if nothing changed)
// and pushes it; push records the base.
func (a *app) syncPush(s *backup.Service) (err error) {
	unlock, err := a.lockGame(s, "sync")
	if err != nil {
		return err
	}
	defer unlock(&err)
	e, m, err := s.Create(backup.KindManual, "sync", false)
	var unchanged backup.ErrUnchanged
	if errors.As(err, &unchanged) && !backup.Synced(unchanged.Existing.Name.Kind) {
		// Same content as a safety backup, which is never pushed.
		e, m, err = s.Create(backup.KindManual, "sync", true)
	}
	switch {
	case errors.As(err, &unchanged):
		e = unchanged.Existing
	case err != nil:
		return err
	default:
		st, _ := os.Stat(e.Path)
		a.printf("Saved %s (%d files, %s)\n", filepath.Base(e.Path), m.Files, size(st))
	}
	return a.push([]string{"-g", s.Inst.Name, filepath.Base(e.Path)})
}

// syncPull downloads o and runs the normal restore (plan, confirmation,
// safety backup), keeping this PC's machine config. The restore records
// the base.
func (a *app) syncPull(ctx context.Context, b remote.Backend, s *backup.Service, o remote.Object, yes bool) error {
	dst, fresh, err := a.fetch(ctx, b, s, o)
	if err != nil {
		return err
	}
	if fresh {
		a.printf("Pulled %s (from %s, %s)\n", filepath.Base(dst), dash(o.Machine), humanSize(o.Size))
	}
	args := []string{"-g", s.Inst.Name, filepath.Base(dst), "--no-conf"}
	if yes {
		args = append(args, "--yes")
	}
	if err := a.restore(args); err != nil {
		return fmt.Errorf("%w (the backup stays in %s)", err, s.Dir())
	}
	return nil
}
