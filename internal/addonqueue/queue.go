// Package addonqueue keeps addon installs asked for while the game runs.
//
// The game holds its addon files, so archivum never writes into AddOns
// while it runs. Instead the zip is checked (addoninst.Inspect), COPIED into
// archivum's own data folder (never into AddOns or WTF) and listed in
// queue.json. When the game closes the tray app takes the game-exit backup
// first (the rollback point) and then runs the queue: every copy is
// checked again (SHA-256 + Inspect) right before it is installed. A failed
// item stays in the queue with the reason; the queue survives restarts.
package addonqueue

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/ItemRaro/archivum/internal/addoninst"
)

// FileName is the queue index inside the queue folder.
const FileName = "queue.json"

// MaxItems bounds the queue (each item is a zip copy on disk).
const MaxItems = 100

// Item is one queued install.
type Item struct {
	ID      string    `json:"id"`      // random hex, also the zip copy's name
	Game    string    `json:"game"`    // registered game name
	Name    string    `json:"name"`    // original zip file name (display only)
	SHA256  string    `json:"sha256"`  // of the copy, checked before install
	Size    int64     `json:"size"`    // zip size
	Folders []string  `json:"folders"` // addon folders in the zip
	Replace bool      `json:"replace"` // the user allowed replacing folders
	Added   time.Time `json:"added"`
	Link    string    `json:"link,omitempty"`  // download link the zip came from
	Error   string    `json:"error,omitempty"` // last failed attempt
}

// Queue is the queue folder (zip copies + queue.json).
type Queue struct{ Dir string }

// ErrNeedsReplace: the zip would replace installed folders and the user
// didn't confirm that when queueing.
var ErrNeedsReplace = errors.New("would replace installed addon folders")

func (q Queue) index() string { return filepath.Join(q.Dir, FileName) }

func (q Queue) zipPath(id string) string { return filepath.Join(q.Dir, id+".zip") }

// List returns the queued items in the order they will run.
func (q Queue) List() ([]Item, error) {
	data, err := os.ReadFile(q.index())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var items []Item
	if err := json.Unmarshal(data, &items); err != nil {
		return nil, fmt.Errorf("%s: %w", q.index(), err)
	}
	for _, it := range items {
		if !validID(it.ID) {
			return nil, fmt.Errorf("%s: bad item id %q", q.index(), it.ID)
		}
	}
	return items, nil
}

// For returns the items of one game.
func (q Queue) For(game string) ([]Item, error) {
	all, err := q.List()
	var out []Item
	for _, it := range all {
		if it.Game == game {
			out = append(out, it)
		}
	}
	return out, err
}

func (q Queue) save(items []Item) (err error) {
	if err := os.MkdirAll(q.Dir, 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(items, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(q.Dir, ".queue-*.json")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, os.Remove(tmp.Name()))
		}
	}()
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		return errors.Join(err, tmp.Close())
	}
	if err := tmp.Sync(); err != nil {
		return errors.Join(err, tmp.Close())
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), q.index())
}

func validID(id string) bool {
	if len(id) != 16 {
		return false
	}
	_, err := hex.DecodeString(id)
	return err == nil && strings.ToLower(id) == id
}

func newID() (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

// Add checks zipPath against addonsDir, copies it into the queue and lists
// it. replace = the user confirmed replacing folders that exist now;
// without it a zip that would replace something is refused with
// ErrNeedsReplace (the plan is returned so the caller can ask).
func (q Queue) Add(game, zipPath, addonsDir string, replace bool, lim addoninst.Limits) (Item, addoninst.Plan, error) {
	return q.AddLink(game, zipPath, "", addonsDir, replace, lim)
}

// AddLink is Add for a zip downloaded from link (kept with the item, so
// the install can record where the addon came from).
func (q Queue) AddLink(game, zipPath, link, addonsDir string, replace bool, lim addoninst.Limits) (Item, addoninst.Plan, error) {
	if len(link) > 2048 {
		return Item{}, addoninst.Plan{}, errors.New("download link too long")
	}
	p, err := addoninst.Inspect(zipPath, addonsDir, lim)
	if err != nil {
		return Item{}, p, err
	}
	if len(p.Replace) > 0 && !replace {
		return Item{}, p, fmt.Errorf("%w: %s", ErrNeedsReplace, strings.Join(p.Replace, ", "))
	}
	items, err := q.List()
	if err != nil {
		return Item{}, p, err
	}
	if len(items) >= MaxItems {
		return Item{}, p, fmt.Errorf("the install queue is full (%d items)", MaxItems)
	}
	id, err := newID()
	if err != nil {
		return Item{}, p, err
	}
	if err := os.MkdirAll(q.Dir, 0o700); err != nil {
		return Item{}, p, err
	}
	sum, size, err := copyZip(zipPath, q.zipPath(id), lim.MaxTotal)
	if err != nil {
		return Item{}, p, err
	}
	// Check the copy itself: the source could change between Inspect and copy.
	if _, err := addoninst.Inspect(q.zipPath(id), addonsDir, lim); err != nil {
		return Item{}, p, errors.Join(fmt.Errorf("queued copy: %w", err), os.Remove(q.zipPath(id)))
	}
	it := Item{ID: id, Game: game, Name: filepath.Base(zipPath), SHA256: sum, Size: size, Link: link,
		Folders: p.Folders, Replace: replace, Added: time.Now().UTC().Truncate(time.Second)}
	if err := q.save(append(items, it)); err != nil {
		return Item{}, p, errors.Join(err, os.Remove(q.zipPath(id)))
	}
	return it, p, nil
}

// copyZip copies src to dst (new file, 0600) and returns its SHA-256 and
// size; a zip bigger than max is refused.
func copyZip(src, dst string, max int64) (sum string, n int64, err error) {
	in, err := os.Open(src)
	if err != nil {
		return "", 0, err
	}
	defer func() { err = errors.Join(err, in.Close()) }()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", 0, err
	}
	h := sha256.New()
	n, err = io.Copy(io.MultiWriter(out, h), io.LimitReader(in, max+1))
	if err == nil && n > max {
		err = fmt.Errorf("zip is bigger than %d bytes", max)
	}
	if err == nil {
		err = out.Sync()
	}
	err = errors.Join(err, out.Close())
	if err != nil {
		return "", 0, errors.Join(err, os.Remove(dst))
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

// Remove drops items by id and deletes their zip copies.
func (q Queue) Remove(ids ...string) error {
	items, err := q.List()
	if err != nil {
		return err
	}
	drop := map[string]bool{}
	for _, id := range ids {
		drop[id] = true
	}
	var keep []Item
	var errs []error
	for _, it := range items {
		if !drop[it.ID] {
			keep = append(keep, it)
			continue
		}
		delete(drop, it.ID)
		if err := os.Remove(q.zipPath(it.ID)); err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	for id := range drop {
		errs = append(errs, fmt.Errorf("no queued install %q", id))
	}
	return errors.Join(append(errs, q.save(keep))...)
}

// Outcome is what Run did with one item.
type Outcome struct {
	Item      Item
	Installed []string // folders installed
	Trash     string   // where replaced folders went
	Err       error
}

// Run installs the game's queued items in order. stop is asked before each
// item (the game opened again -> stop, keep the rest). Installed items
// leave the queue; failed ones stay with the reason in Item.Error.
func (q Queue) Run(game, addonsDir string, lim addoninst.Limits, stop func() bool) ([]Outcome, error) {
	items, err := q.List()
	if err != nil {
		return nil, err
	}
	var out []Outcome
	done := map[string]bool{}
	for i := range items {
		it := &items[i]
		if it.Game != game {
			continue
		}
		if stop != nil && stop() {
			break
		}
		o := Outcome{Item: *it}
		o.Installed, o.Trash, o.Err = q.install(*it, addonsDir, lim)
		if o.Err != nil {
			it.Error = o.Err.Error()
		} else {
			done[it.ID] = true
		}
		o.Item = *it
		out = append(out, o)
	}
	var keep []Item
	var errs []error
	for _, it := range items {
		if !done[it.ID] {
			keep = append(keep, it)
		} else if err := os.Remove(q.zipPath(it.ID)); err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	if len(out) > 0 {
		errs = append(errs, q.save(keep))
	}
	return out, errors.Join(errs...)
}

func (q Queue) install(it Item, addonsDir string, lim addoninst.Limits) ([]string, string, error) {
	zp := q.zipPath(it.ID)
	sum, err := fileSHA256(zp)
	if err != nil {
		return nil, "", err
	}
	if sum != it.SHA256 {
		return nil, "", errors.New("queued zip changed on disk (checksum mismatch); remove it and queue it again")
	}
	p, err := addoninst.Inspect(zp, addonsDir, lim)
	if err != nil {
		return nil, "", err
	}
	if len(p.Replace) > 0 && !it.Replace {
		return nil, "", fmt.Errorf("%w: %s (not confirmed when queued)", ErrNeedsReplace, strings.Join(p.Replace, ", "))
	}
	_, res, err := addoninst.Install(zp, addonsDir, it.Replace, lim)
	if err != nil {
		return nil, "", err
	}
	sort.Strings(res.Installed)
	return res.Installed, res.Trash, nil
}

// FileSHA256 is the hex SHA-256 of a file.
func FileSHA256(name string) (string, error) { return fileSHA256(name) }

func fileSHA256(name string) (sum string, err error) {
	f, err := os.Open(name)
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
