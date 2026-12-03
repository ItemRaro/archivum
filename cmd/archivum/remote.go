package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"shiva.ddns.net/aerona-bot/archivum/internal/archive"
	"shiva.ddns.net/aerona-bot/archivum/internal/backup"
	"shiva.ddns.net/aerona-bot/archivum/internal/cloudsync"
	"shiva.ddns.net/aerona-bot/archivum/internal/config"
	"shiva.ddns.net/aerona-bot/archivum/internal/remote"
	"shiva.ddns.net/aerona-bot/archivum/internal/syncstate"
	"shiva.ddns.net/aerona-bot/archivum/internal/wtf"
)

// backend opens the configured remote.
func (a *app) backend() (remote.Backend, error) {
	r := a.cfg.Remote
	if r == nil {
		return nil, errors.New("no remote set up. Run: archivum remote set folder <path>")
	}
	switch r.Type {
	case "folder":
		return &remote.Folder{Root: r.Path}, nil
	case "cloud":
		path, err := sessionPath()
		if err != nil {
			return nil, err
		}
		s, err := cloudsync.LoadSession(path)
		if err != nil {
			return nil, fmt.Errorf("remote is cloudsync but %w (archivum cloud login)", err)
		}
		c, err := cloudsync.NewClient(s.Server)
		if err != nil {
			return nil, err
		}
		c.Token = s.Token
		return &cloudsync.Backend{C: c, S: s, SessionPath: path}, nil
	}
	return nil, fmt.Errorf("unknown remote type %q in %s", r.Type, a.cfg.Path())
}

// origin stamps uploads with this install's device (ID made and saved on
// first use; name defaults to the host name; never part of a file name).
func (a *app) origin() (remote.Origin, error) {
	d, changed, err := a.cfg.EnsureDevice()
	if err != nil {
		return remote.Origin{}, err
	}
	if changed {
		if err := a.cfg.Save(); err != nil {
			return remote.Origin{}, err
		}
	}
	return remote.Origin{Device: d.ID, Machine: d.Name, Comment: d.Comment}, nil
}

func (a *app) remote(args []string) error {
	if len(args) == 0 || args[0] == "show" {
		return a.remoteShow()
	}
	switch {
	case args[0] == "set" && len(args) == 3 && args[1] == "folder":
		p, err := filepath.Abs(args[2])
		if err != nil {
			return err
		}
		if st, err := os.Stat(p); err != nil || !st.IsDir() {
			return fmt.Errorf("%s is not a folder (create it, or point to the folder your sync app keeps in sync)", p)
		}
		a.cfg.Remote = &config.Remote{Type: "folder", Path: p}
		if err := a.cfg.Save(); err != nil {
			return err
		}
		a.printf("Remote set: synced folder %s\n", p)
		return nil
	case args[0] == "set" && len(args) == 2 && args[1] == "cloud":
		path, err := sessionPath()
		if err != nil {
			return err
		}
		s, err := cloudsync.LoadSession(path)
		if err != nil {
			return fmt.Errorf("%w: run `archivum cloud login <username>` first", err)
		}
		a.cfg.Remote = &config.Remote{Type: "cloud"}
		if err := a.cfg.Save(); err != nil {
			return err
		}
		a.printf("Remote set: archivum-cloudsync %s as %s (end-to-end encrypted)\n", s.Server, s.Username)
		return nil
	case args[0] == "off" && len(args) == 1:
		a.cfg.Remote = nil
		if err := a.cfg.Save(); err != nil {
			return err
		}
		a.println("Remote removed (nothing was deleted on it).")
		return nil
	}
	return errors.New("usage: archivum remote [show | set folder <path> | set cloud | off]")
}

func (a *app) remoteShow() error {
	b, err := a.backend()
	if err != nil {
		return err
	}
	if cb, ok := b.(*cloudsync.Backend); ok {
		a.printf("Remote: cloud %s\n", cb.Describe())
	} else {
		a.printf("Remote: %s %s\n", a.cfg.Remote.Type, a.cfg.Remote.Path)
	}
	for _, inst := range a.cfg.Installs {
		objs, err := b.List(context.Background(), inst.Flavor)
		if err != nil {
			return err
		}
		a.printf("\n%s (%s): %d backup(s)\n", inst.Name, inst.Flavor, len(objs))
		if st, err := syncstate.Load(syncstate.PathFor(a.cfg.Path())); err == nil {
			if base, ok := st.Get(inst.Flavor); ok {
				_, name, _ := remote.SplitKey(base.Key)
				a.printf("synced with: %s (%s)\n", name, base.At.Local().Format("2006-01-02 15:04"))
			}
		}
		if len(objs) == 0 {
			continue
		}
		s := &backup.Service{Cfg: a.cfg, Inst: inst, Version: version}
		t := table{{"#", "DATE (local)", "FROM", "SIZE", "HERE"}}
		for i := len(objs) - 1; i >= 0; i-- {
			o := objs[i]
			_, name, _ := remote.SplitKey(o.Key)
			n, _ := backup.ParseName(name)
			here := "no"
			if _, err := os.Stat(filepath.Join(s.Dir(), name)); err == nil {
				here = "yes"
			}
			t = append(t, []string{strconv.Itoa(len(objs) - i), n.Time.Local().Format("2006-01-02 15:04:05"),
				dash(o.Machine), humanSize(o.Size), here})
		}
		a.printTable(t)
	}
	return nil
}

// remoteNotice prints one line when the remote has a backup of this game
// newer than every local one and not downloaded yet. Remote errors are
// not shown here (the remote may be offline); `remote show` reports them.
func (a *app) remoteNotice(s *backup.Service) {
	if a.cfg.Remote == nil {
		return
	}
	b, err := a.backend()
	if err != nil {
		return
	}
	objs, err := b.List(context.Background(), s.Inst.Flavor)
	if err != nil || len(objs) == 0 {
		return
	}
	o := objs[len(objs)-1]
	_, name, _ := remote.SplitKey(o.Key)
	n, _ := backup.ParseName(name)
	if _, err := os.Stat(filepath.Join(s.Dir(), name)); err == nil {
		return
	}
	entries, _ := s.List()
	for _, e := range entries {
		if e.Name.Kind == backup.KindManual && !e.Name.Time.Before(n.Time) {
			return
		}
	}
	a.printf("\nnote: the remote has a newer backup (%s, from %s). Get it with: archivum pull\n",
		n.Time.Local().Format("2006-01-02 15:04"), dash(o.Machine))
}

// baseAfterRestore records e as the sync base when it is on the remote.
// Best effort: the restore already succeeded, so errors only print a note.
func (a *app) baseAfterRestore(s *backup.Service, e backup.Entry) {
	if a.cfg.Remote == nil {
		return
	}
	b, err := a.backend()
	if err != nil {
		return
	}
	key := remote.Key(s.Inst.Flavor, filepath.Base(e.Path))
	objs, err := b.List(context.Background(), s.Inst.Flavor)
	if err != nil {
		return
	}
	for _, o := range objs {
		if o.Key == key {
			if err := a.recordBase(s, key); err != nil {
				a.printf("note: could not record the sync base: %v\n", err)
			}
			return
		}
	}
}

// recordBase remembers that this PC's WTF matches remote backup key.
func (a *app) recordBase(s *backup.Service, key string) error {
	h, err := wtf.SyncHash(s.Inst.WTFDir())
	if err != nil {
		return err
	}
	st, err := syncstate.Load(syncstate.PathFor(a.cfg.Path()))
	if err != nil {
		return err
	}
	return st.Set(s.Inst.Flavor, syncstate.Base{Key: key, SyncHash: h, At: time.Now().UTC()})
}

func (a *app) push(args []string) error {
	fs := flag.NewFlagSet("push", flag.ContinueOnError)
	game := fs.String("g", "", "game name")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 1 {
		return errors.New("usage: archivum push [-g game] [ref]")
	}
	b, err := a.backend()
	if err != nil {
		return err
	}
	s, err := a.service(*game)
	if err != nil {
		return err
	}
	ref := "latest"
	if len(pos) == 1 {
		ref = pos[0]
	}
	e, err := s.Resolve(ref)
	if err != nil {
		return err
	}
	if e.Name.Flavor != s.Inst.Flavor || !backup.Synced(e.Name.Kind) || filepath.Dir(e.Path) != s.Dir() {
		return fmt.Errorf("%s: only manual and game-exit backups in %s are pushed", filepath.Base(e.Path), s.Dir())
	}
	key := remote.Key(s.Inst.Flavor, filepath.Base(e.Path))
	ctx := context.Background()
	objs, err := b.List(ctx, s.Inst.Flavor)
	if err != nil {
		return err
	}
	pushed := false
	for _, o := range objs {
		if o.Key == key {
			a.printf("%s is already on the remote.\n", filepath.Base(e.Path))
			pushed = true
		}
	}
	if !pushed {
		from, err := a.origin()
		if err != nil {
			return err
		}
		o, err := b.Put(ctx, key, e.Path, from)
		if err != nil {
			return err
		}
		a.printf("Pushed %s (%s, sha256 %s…)\n", filepath.Base(e.Path), humanSize(o.Size), o.SHA256[:12])
	}
	// The pushed backup is this PC's sync base only if WTF still holds
	// exactly what it contains.
	if m, err := backup.ReadManifest(e.Path); err == nil {
		if h, err := wtf.Hash(s.Inst.WTFDir()); err == nil && h == m.WTFHash {
			return a.recordBase(s, key)
		}
	}
	return nil
}

func (a *app) pull(args []string) error {
	fs := flag.NewFlagSet("pull", flag.ContinueOnError)
	game := fs.String("g", "", "game name")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 1 {
		return errors.New("usage: archivum pull [-g game] [latest|N|file]")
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
	objs, err := b.List(ctx, s.Inst.Flavor)
	if err != nil {
		return err
	}
	if len(objs) == 0 {
		a.printf("No %s backups on the remote.\n", s.Inst.Flavor)
		return nil
	}
	o, err := pickRemote(objs, s.Inst.Flavor, pos)
	if err != nil {
		return err
	}
	_, name, _ := remote.SplitKey(o.Key)
	dst, fresh, err := a.fetch(ctx, b, s, o)
	if err != nil {
		return err
	}
	if !fresh {
		a.printf("%s is already here: %s\n", name, dst)
		return nil
	}
	a.printf("Pulled %s (from %s, %s)\n  saved as %s\n  to apply it: archivum restore %s --dry-run\n",
		name, dash(o.Machine), humanSize(o.Size), dst, name)
	return nil
}

// fetch downloads o into the local backup folder unless it is already
// there. It returns the local path and whether it was downloaded now.
func (a *app) fetch(ctx context.Context, b remote.Backend, s *backup.Service, o remote.Object) (string, bool, error) {
	_, name, err := remote.SplitKey(o.Key)
	if err != nil {
		return "", false, err
	}
	dst := filepath.Join(s.Dir(), name)
	if _, err := os.Stat(dst); err == nil {
		return dst, false, nil
	}
	// Download under a name List() ignores, check the archive, then move
	// it into place, so a bad download never shows up as a backup.
	tmp := filepath.Join(s.Dir(), ".incoming-"+name)
	if _, err := b.Get(ctx, o.Key, tmp); err != nil {
		return "", false, err
	}
	if err := checkPulled(tmp, s.Inst.Flavor); err != nil {
		return "", false, errors.Join(fmt.Errorf("%s: %w (not kept)", name, err), os.Remove(tmp))
	}
	if err := os.Rename(tmp, dst); err != nil {
		return "", false, errors.Join(err, os.Remove(tmp))
	}
	a.copyOutNotice(s)
	return dst, true, nil
}

// pickRemote resolves latest (default), N (1 = newest) or a file name.
func pickRemote(objs []remote.Object, flavor string, pos []string) (remote.Object, error) {
	ref := "latest"
	if len(pos) == 1 {
		ref = pos[0]
	}
	if ref == "latest" {
		return objs[len(objs)-1], nil
	}
	if n, err := strconv.Atoi(ref); err == nil {
		if n < 1 || n > len(objs) {
			return remote.Object{}, fmt.Errorf("remote backup #%d does not exist (have %d)", n, len(objs))
		}
		return objs[len(objs)-n], nil
	}
	key := remote.Key(flavor, filepath.Base(ref))
	for _, o := range objs {
		if o.Key == key {
			return o, nil
		}
	}
	return remote.Object{}, fmt.Errorf("no remote backup matches %q (try: archivum remote show)", ref)
}

// checkPulled validates a downloaded archive the same way restore does
// (whole archive, limits, paths) and checks it is a backup of this flavor.
func checkPulled(p, flavor string) error {
	if _, err := archive.List(p); err != nil {
		return err
	}
	m, err := backup.ReadManifest(p)
	if err != nil {
		return err
	}
	if m.Flavor != flavor {
		return fmt.Errorf("it is a %q backup, not %q", m.Flavor, flavor)
	}
	return nil
}
