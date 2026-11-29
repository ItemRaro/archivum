package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"shiva.ddns.net/aerona-bot/archivum/internal/archive"
	"shiva.ddns.net/aerona-bot/archivum/internal/backup"
	"shiva.ddns.net/aerona-bot/archivum/internal/config"
	"shiva.ddns.net/aerona-bot/archivum/internal/remote"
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
	}
	return nil, fmt.Errorf("unknown remote type %q in %s", r.Type, a.cfg.Path())
}

// machineName labels uploads (informational, never part of a file name).
func machineName() string {
	h, err := os.Hostname()
	if err != nil || h == "" {
		return "unknown"
	}
	return h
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
	case args[0] == "off" && len(args) == 1:
		a.cfg.Remote = nil
		if err := a.cfg.Save(); err != nil {
			return err
		}
		a.println("Remote removed (nothing was deleted on it).")
		return nil
	}
	return errors.New("usage: archivum remote [show | set folder <path> | off]")
}

func (a *app) remoteShow() error {
	b, err := a.backend()
	if err != nil {
		return err
	}
	a.printf("Remote: %s %s\n", a.cfg.Remote.Type, a.cfg.Remote.Path)
	for _, inst := range a.cfg.Installs {
		objs, err := b.List(context.Background(), inst.Flavor)
		if err != nil {
			return err
		}
		a.printf("\n%s (%s): %d backup(s)\n", inst.Name, inst.Flavor, len(objs))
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
	if e.Name.Flavor != s.Inst.Flavor || e.Name.Kind != backup.KindManual || filepath.Dir(e.Path) != s.Dir() {
		return fmt.Errorf("%s: only manual backups in %s are pushed", filepath.Base(e.Path), s.Dir())
	}
	key := remote.Key(s.Inst.Flavor, filepath.Base(e.Path))
	ctx := context.Background()
	objs, err := b.List(ctx, s.Inst.Flavor)
	if err != nil {
		return err
	}
	for _, o := range objs {
		if o.Key == key {
			a.printf("%s is already on the remote.\n", filepath.Base(e.Path))
			return nil
		}
	}
	o, err := b.Put(ctx, key, e.Path, machineName())
	if err != nil {
		return err
	}
	a.printf("Pushed %s (%s, sha256 %s…)\n", filepath.Base(e.Path), humanSize(o.Size), o.SHA256[:12])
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
	dst := filepath.Join(s.Dir(), name)
	if _, err := os.Stat(dst); err == nil {
		a.printf("%s is already here: %s\n", name, dst)
		return nil
	}
	// Download under a name List() ignores, check the archive, then move
	// it into place, so a bad download never shows up as a backup.
	tmp := filepath.Join(s.Dir(), ".incoming-"+name)
	if _, err := b.Get(ctx, o.Key, tmp); err != nil {
		return err
	}
	if err := checkPulled(tmp, s.Inst.Flavor); err != nil {
		return errors.Join(fmt.Errorf("%s: %w (not kept)", name, err), os.Remove(tmp))
	}
	if err := os.Rename(tmp, dst); err != nil {
		return errors.Join(err, os.Remove(tmp))
	}
	a.printf("Pulled %s (from %s, %s)\n  saved as %s\n  to apply it: archivum restore %s --dry-run\n",
		name, dash(o.Machine), humanSize(o.Size), dst, name)
	return nil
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
