package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"shiva.ddns.net/aerona-bot/archivum/internal/autosync"
	"shiva.ddns.net/aerona-bot/archivum/internal/backup"
	"shiva.ddns.net/aerona-bot/archivum/internal/config"
	"shiva.ddns.net/aerona-bot/archivum/internal/remote"
	"shiva.ddns.net/aerona-bot/archivum/internal/wtf"
)

// syncBackground is `archivum sync --background`, the tray timer's sync:
// it pushes every local manual or game-exit backup the remote lacks and
// downloads every remote backup this PC lacks. It never restores and
// never touches WTF or AddOns, only the backup folder.
//
// The local copy always wins: a remote backup with the name of a local
// one but a different size or SHA-256 is left on the remote and reported
// as a conflict. Same name + size + SHA-256 = already here, skipped.
//
// The last line is a fixed summary the window reads:
//
//	Background sync: pushed N, downloaded M, conflicts K.
func (a *app) syncBackground(ctx context.Context, b remote.Backend, s *backup.Service) error {
	objs, err := b.List(ctx, s.Inst.Flavor)
	if err != nil {
		return err
	}
	onRemote := make(map[string]remote.Object, len(objs))
	for _, o := range objs {
		onRemote[o.Key] = o
	}
	entries, err := s.List()
	if err != nil {
		return err
	}
	from, err := a.origin()
	if err != nil {
		return err
	}
	local := make(map[string]backup.Entry, len(entries))
	var pushed, downloaded, conflicts int
	var errs []error
	var lastPushed *backup.Entry
	for _, e := range entries { // oldest first
		name := filepath.Base(e.Path)
		local[name] = e
		if !backup.Synced(e.Name.Kind) || filepath.Dir(e.Path) != s.Dir() || e.Name.Flavor != s.Inst.Flavor {
			continue
		}
		key := remote.Key(s.Inst.Flavor, name)
		if _, ok := onRemote[key]; ok {
			continue
		}
		o, err := b.Put(ctx, key, e.Path, from)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		onRemote[key] = o
		pushed++
		lastPushed = &e
		a.printf("Pushed %s (%s)\n", name, humanSize(o.Size))
	}
	for _, o := range objs {
		_, name, err := remote.SplitKey(o.Key)
		if err != nil {
			continue // backends never list invalid keys; be safe anyway
		}
		if e, ok := local[name]; ok {
			same, err := sameFile(e.Path, o)
			switch {
			case err != nil:
				errs = append(errs, err)
			case !same:
				conflicts++
				a.printf("Conflict: %s on the remote (from %s) differs from the local file; kept the local one\n",
					name, dash(o.Machine))
			}
			continue
		}
		if _, err := os.Stat(filepath.Join(s.Dir(), name)); err == nil {
			continue // in the folder but not a listed backup (e.g. other flavor name clash)
		}
		if _, _, err := a.fetch(ctx, b, s, o); err != nil {
			errs = append(errs, err)
			continue
		}
		downloaded++
		a.printf("Downloaded %s (from %s, %s)\n", name, dash(o.Machine), humanSize(o.Size))
	}
	// The newest pushed backup is this PC's sync base only if WTF still
	// holds exactly what it contains (same rule as push).
	if lastPushed != nil {
		if m, err := backup.ReadManifest(lastPushed.Path); err == nil {
			if h, err := wtf.Hash(s.Inst.WTFDir()); err == nil && h == m.WTFHash {
				errs = append(errs, a.recordBase(s, remote.Key(s.Inst.Flavor, filepath.Base(lastPushed.Path))))
			}
		}
	}
	if downloaded > 0 {
		a.println("Nothing was restored. To apply a downloaded backup: archivum restore <file> --dry-run")
	}
	a.printf("Background sync: pushed %d, downloaded %d, conflicts %d.\n", pushed, downloaded, conflicts)
	return errors.Join(errs...)
}

// syncIntervalText shows the configured tray sync interval.
func syncIntervalText(minutes int) string {
	if minutes <= 0 {
		return fmt.Sprintf("default (%d minutes)", int(autosync.DefaultInterval/time.Minute))
	}
	return fmt.Sprintf("%d minutes", minutes)
}

func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

// themeText is the window theme for `archivum config`.
func themeText(t string) string {
	if t == "" {
		return config.Themes[0] + " (default)"
	}
	return t
}

// sideMenuText is the window's side menu mode for `archivum config`.
func sideMenuText(compact bool) string {
	if compact {
		return "compact"
	}
	return "full"
}

// sameFile reports whether the local file has o's size and SHA-256.
func sameFile(path string, o remote.Object) (bool, error) {
	st, err := os.Stat(path)
	if err != nil {
		return false, err
	}
	if st.Size() != o.Size {
		return false, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	h := sha256.New()
	_, err = io.Copy(h, f)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return false, err
	}
	return hex.EncodeToString(h.Sum(nil)) == o.SHA256, nil
}
