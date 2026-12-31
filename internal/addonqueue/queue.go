// Package addonqueue is the one way archivum changes addons.
//
// Every addon process (install, update, match the backup's version,
// uninstall) is put in the queue, whether the game runs or not: with the
// game closed the queue runs right away, with the game open it waits for
// the game to close (the tray app takes the game-exit backup first, the
// rollback point, then runs the queue). The game holds its addon files, so
// archivum never writes into AddOns while it runs.
//
// A zip the user picked is checked (addoninst.Inspect) and COPIED into
// archivum's own data folder (never into AddOns or WTF) when it is queued.
// Updates are queued as a CurseForge link and downloaded only when the
// item runs (no network work while the game runs). Every zip is checked
// again (SHA-256 for copies, Inspect for all) right before it is
// installed. A failed item stays in the queue with the reason; the queue
// survives restarts; finished items are kept in a short history with what
// was done, for the window's Queue page.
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
	"github.com/ItemRaro/archivum/internal/addons"
)

// FileName is the queue index inside the queue folder.
const FileName = "queue.json"

// HistoryName is the list of finished items inside the queue folder.
const HistoryName = "history.json"

// MaxItems bounds the queue (each item may be a zip copy on disk).
const MaxItems = 100

// MaxHistory is how many finished items the history keeps.
const MaxHistory = 50

// Item kinds.
const (
	KindInstall   = "install"   // a zip or link the user picked
	KindUpdate    = "update"    // the newest CurseForge file for this game
	KindBackup    = "backup"    // the version the newest backup lists
	KindUninstall = "uninstall" // move folders to the addon trash
)

// Item is one queued addon process.
type Item struct {
	ID      string    `json:"id"`      // random hex, also the zip copy's name
	Game    string    `json:"game"`    // registered game name
	Name    string    `json:"name"`    // original zip file name (display only; "" for downloads)
	SHA256  string    `json:"sha256"`  // of the copy, checked before install ("" = downloaded when run)
	Size    int64     `json:"size"`    // zip size
	Folders []string  `json:"folders"` // addon folders in the zip / to update / to remove
	Replace bool      `json:"replace"` // the user allowed replacing folders
	Added   time.Time `json:"added"`
	Link    string    `json:"link,omitempty"`  // download link the zip came from (or is fetched from)
	Error   string    `json:"error,omitempty"` // last failed attempt
	// Kind is KindInstall when empty (queues from before 0.10).
	Kind       string `json:"kind,omitempty"`
	Title      string `json:"title,omitempty"` // addon name for the user
	From       string `json:"from,omitempty"`  // installed version when queued (AddOns folder)
	To         string `json:"to,omitempty"`    // target version / file
	AnyVersion bool   `json:"any_version,omitempty"`
	// NoCompare (updates): once installed, the update is kept out of the
	// comparison with older backups (backup.RecordNoCompare).
	NoCompare bool `json:"no_compare,omitempty"`
	// State is "running" while the item is being processed (the window
	// shows it), empty while it waits.
	State string `json:"state,omitempty"`
}

// KindOf is the item's kind (old items have none: install).
func (it Item) KindOf() string {
	if it.Kind == "" {
		return KindInstall
	}
	return it.Kind
}

// Download says whether the zip is fetched from Link when the item runs.
func (it Item) Download() bool {
	return it.KindOf() != KindUninstall && it.SHA256 == "" && it.Link != ""
}

// Label is a one-line description: "Update DialogKey 1.2.62 -> 1.2.63".
func (it Item) Label() string {
	name := it.DisplayName()
	verb := map[string]string{KindInstall: "Install", KindUpdate: "Update", KindBackup: "Match backup:", KindUninstall: "Uninstall"}[it.KindOf()]
	return verb + " " + name + Versions(it.From, it.To)
}

// DisplayName is the addon's name for the user: title, else zip name,
// else the folders.
func (it Item) DisplayName() string {
	name := it.Title
	if name == "" {
		name = it.Name
	}
	if name == "" {
		name = strings.Join(it.Folders, ", ")
	}
	return name
}

// Versions is " from -> to" (or just the one known, or "").
func Versions(from, to string) string {
	switch {
	case from != "" && to != "":
		return " " + from + " -> " + to
	case to != "":
		return " " + to
	case from != "":
		return " " + from
	}
	return ""
}

// Queue is the queue folder (zip copies + queue.json + history.json).
type Queue struct{ Dir string }

// ErrNeedsReplace: the zip would replace installed folders and the user
// didn't confirm that when queueing.
var ErrNeedsReplace = errors.New("would replace installed addon folders")

// ErrQueued: the same process is already waiting in the queue.
var ErrQueued = errors.New("already in the queue")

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
		if err := it.check(); err != nil {
			return nil, fmt.Errorf("%s: %w", q.index(), err)
		}
	}
	return items, nil
}

// check refuses an index entry archivum wouldn't have written.
func (it Item) check() error {
	if !validID(it.ID) {
		return fmt.Errorf("bad item id %q", it.ID)
	}
	switch it.KindOf() {
	case KindInstall, KindUpdate, KindBackup:
	case KindUninstall:
		if len(it.Folders) == 0 {
			return fmt.Errorf("item %s: no folders to remove", it.ID)
		}
		for _, f := range it.Folders {
			if !folderName(f) {
				return fmt.Errorf("item %s: bad folder %q", it.ID, f)
			}
		}
		return nil
	default:
		return fmt.Errorf("item %s: unknown kind %q", it.ID, it.Kind)
	}
	if it.SHA256 == "" && it.Link == "" {
		return fmt.Errorf("item %s: neither a zip nor a link", it.ID)
	}
	if it.SHA256 != "" {
		if b, err := hex.DecodeString(it.SHA256); err != nil || len(b) != sha256.Size {
			return fmt.Errorf("item %s: bad checksum", it.ID)
		}
	}
	return nil
}

func folderName(name string) bool {
	return name != "" && name == filepath.Base(name) && name != "." && name != ".." && !strings.ContainsAny(name, `/\`)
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

func (q Queue) save(items []Item) error {
	if items == nil {
		items = []Item{}
	}
	return q.writeJSON(q.index(), items)
}

func (q Queue) writeJSON(name string, v any) (err error) {
	if err := os.MkdirAll(q.Dir, 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(v, "", "  ")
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
	return os.Rename(tmp.Name(), name)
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

// Spec describes a new queue item.
type Spec struct {
	Game  string
	Kind  string // "" = KindInstall
	Title string // addon name ("" = taken from the zip)
	From  string // installed version now
	To    string // target version / file
	// Zip is a local zip, checked and copied into the queue now. Without
	// it, Link is downloaded when the item runs.
	Zip  string
	Link string
	// Folders: the folders to remove (uninstall) or the ones a download
	// will update (display; the zip decides what is installed).
	Folders    []string
	Replace    bool // the user allowed replacing installed folders
	AnyVersion bool // the user accepted a file made for another game version
	NoCompare  bool // don't compare the updated addon with older backups
}

// Add checks zipPath against addonsDir, copies it into the queue and lists
// it. replace = the user confirmed replacing folders that exist now;
// without it a zip that would replace something is refused with
// ErrNeedsReplace (the plan is returned so the caller can ask).
func (q Queue) Add(game, zipPath, addonsDir string, replace bool, lim addoninst.Limits) (Item, addoninst.Plan, error) {
	return q.Put(Spec{Game: game, Zip: zipPath, Replace: replace}, addonsDir, lim)
}

// AddLink is Add for a zip downloaded from link (kept with the item, so
// the install can record where the addon came from).
func (q Queue) AddLink(game, zipPath, link, addonsDir string, replace bool, lim addoninst.Limits) (Item, addoninst.Plan, error) {
	return q.Put(Spec{Game: game, Zip: zipPath, Link: link, Replace: replace}, addonsDir, lim)
}

// Put queues one addon process. The same process already waiting (same
// game and link, or same folders to remove) is not queued twice: the
// waiting item is returned with ErrQueued.
func (q Queue) Put(s Spec, addonsDir string, lim addoninst.Limits) (Item, addoninst.Plan, error) {
	var p addoninst.Plan
	if len(s.Link) > 2048 {
		return Item{}, p, errors.New("download link too long")
	}
	it := Item{Game: s.Game, Kind: s.Kind, Title: s.Title, From: s.From, To: s.To, Link: s.Link,
		Folders: append([]string(nil), s.Folders...), Replace: s.Replace, AnyVersion: s.AnyVersion,
		NoCompare: s.NoCompare && s.Kind == KindUpdate, Added: time.Now().UTC().Truncate(time.Second)}
	if it.Kind == KindInstall {
		it.Kind = "" // same index as before 0.10 for plain installs
	}
	switch it.KindOf() {
	case KindUninstall:
		if len(it.Folders) == 0 {
			return Item{}, p, errors.New("no addon folders given")
		}
		for _, f := range it.Folders {
			if !folderName(f) {
				return Item{}, p, fmt.Errorf("%q is not an addon folder name", f)
			}
			if st, err := os.Lstat(filepath.Join(addonsDir, f)); err != nil || !st.IsDir() {
				return Item{}, p, fmt.Errorf("%s: not installed", f)
			}
		}
		sort.Strings(it.Folders)
	case KindInstall, KindUpdate, KindBackup:
		if s.Zip == "" && s.Link == "" {
			return Item{}, p, errors.New("nothing to install: no zip and no link")
		}
	default:
		return Item{}, p, fmt.Errorf("unknown queue item kind %q", s.Kind)
	}
	items, err := q.List()
	if err != nil {
		return Item{}, p, err
	}
	sum := ""
	if s.Zip != "" && it.KindOf() != KindUninstall {
		if sum, err = fileSHA256(s.Zip); err != nil {
			return Item{}, p, err
		}
	}
	if dup, ok := sameWaiting(items, it, sum); ok {
		if it.NoCompare && !dup.NoCompare {
			// asked again, now without the comparison: the waiting item takes it
			for i := range items {
				if items[i].ID == dup.ID {
					items[i].NoCompare, dup.NoCompare = true, true
				}
			}
			if err := q.save(items); err != nil {
				return Item{}, p, err
			}
		}
		return dup, p, ErrQueued
	}
	if len(items) >= MaxItems {
		return Item{}, p, fmt.Errorf("the install queue is full (%d items)", MaxItems)
	}
	if it.ID, err = newID(); err != nil {
		return Item{}, p, err
	}
	if s.Zip != "" && it.KindOf() != KindUninstall {
		if p, err = q.copyIn(&it, s.Zip, addonsDir, lim); err != nil {
			return Item{}, p, err
		}
	}
	if err := q.save(append(items, it)); err != nil {
		if it.SHA256 != "" {
			err = errors.Join(err, os.Remove(q.zipPath(it.ID)))
		}
		return Item{}, p, err
	}
	return it, p, nil
}

// sameWaiting finds a waiting item doing the same thing: same folders to
// remove, same zip (sum = its SHA-256) or, for downloads, the same link.
func sameWaiting(items []Item, it Item, sum string) (Item, bool) {
	for _, x := range items {
		if x.Game != it.Game || x.KindOf() != it.KindOf() || x.State != "" {
			continue
		}
		switch {
		case it.KindOf() == KindUninstall:
			if strings.Join(x.Folders, "\x00") == strings.Join(it.Folders, "\x00") {
				return x, true
			}
		case sum != "":
			if x.SHA256 == sum {
				return x, true
			}
		case it.Link != "" && x.Download() && x.Link == it.Link:
			return x, true
		}
	}
	return Item{}, false
}

// copyIn checks a local zip and copies it into the queue.
func (q Queue) copyIn(it *Item, zipPath, addonsDir string, lim addoninst.Limits) (addoninst.Plan, error) {
	p, err := addoninst.Inspect(zipPath, addonsDir, lim)
	if err != nil {
		return p, err
	}
	if len(p.Replace) > 0 && !it.Replace {
		return p, fmt.Errorf("%w: %s", ErrNeedsReplace, strings.Join(p.Replace, ", "))
	}
	if err := os.MkdirAll(q.Dir, 0o700); err != nil {
		return p, err
	}
	sum, size, err := copyZip(zipPath, q.zipPath(it.ID), lim.MaxTotal)
	if err != nil {
		return p, err
	}
	// Check the copy itself: the source could change between Inspect and copy.
	if _, err := addoninst.Inspect(q.zipPath(it.ID), addonsDir, lim); err != nil {
		return p, errors.Join(fmt.Errorf("queued copy: %w", err), os.Remove(q.zipPath(it.ID)))
	}
	it.Name, it.SHA256, it.Size, it.Folders = filepath.Base(zipPath), sum, size, p.Folders
	if it.Title == "" {
		it.Title = p.Title()
	}
	if it.To == "" {
		it.To = planVersions(p)
	}
	return p, nil
}

// planVersions is the zip's main version for display ("" when none).
func planVersions(p addoninst.Plan) string {
	for _, a := range p.Addons {
		if v := strings.TrimSpace(addons.CleanTitle(a.Version)); v != "" {
			return v
		}
	}
	return ""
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
		if it.State == stateRunning {
			keep = append(keep, it)
			errs = append(errs, fmt.Errorf("%s is being processed now", it.Label()))
			continue
		}
		if err := os.Remove(q.zipPath(it.ID)); err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	for id := range drop {
		errs = append(errs, fmt.Errorf("no queued install %q", id))
	}
	return errors.Join(append(errs, q.save(keep))...)
}

const stateRunning = "running"

// Outcome is what Run did with one item.
type Outcome struct {
	Item      Item
	Plan      addoninst.Plan // the zip that was installed (empty for uninstall)
	SHA256    string         // of that zip
	Zip       string         // its file name (the download's name for link items)
	Installed []string       // folders installed
	Moved     []string       // folders moved to the trash
	Trash     string         // where replaced/removed folders went
	Took      time.Duration
	Err       error
}

// Hooks lets the caller take part in Run. Every field may be nil.
type Hooks struct {
	// Stop is asked before each item (the game opened again -> stop, keep
	// the rest).
	Stop func() bool
	// Fetch downloads a link item into dir and returns the zip's path
	// (required for link items; without it they fail).
	Fetch func(it Item, dir string) (string, error)
	// Check runs after the zip passed Inspect, before anything is
	// written (e.g. the game-version check of a CurseForge file).
	Check func(it Item, p addoninst.Plan) error
	// Log gets the progress lines (one per step, already formatted).
	Log func(line string)
	// Done runs after each item, before the next one (e.g. record the
	// install in addons.json).
	Done func(o Outcome)
}

func (h Hooks) logf(format string, args ...any) {
	if h.Log != nil {
		h.Log(fmt.Sprintf(format, args...))
	}
}

// Run processes the game's queued items in order. Done items leave the
// queue (and go into the history); failed ones stay with the reason in
// Item.Error.
func (q Queue) Run(game, addonsDir string, lim addoninst.Limits, h Hooks) ([]Outcome, error) {
	items, err := q.List()
	if err != nil {
		return nil, err
	}
	var mine []string
	for _, it := range items {
		if it.Game == game {
			mine = append(mine, it.ID)
		}
	}
	var out []Outcome
	var errs []error
	for n, id := range mine {
		if h.Stop != nil && h.Stop() {
			h.logf("The game is running again: %d item(s) wait for it to close.", len(mine)-n)
			break
		}
		// Every change re-reads the index: items queued meanwhile (another
		// archivum, a click in the window) are kept.
		var it Item
		found := false
		if err := q.update(func(items []Item) []Item {
			for i := range items {
				if items[i].ID == id {
					items[i].State = stateRunning
					it, found = items[i], true
				}
			}
			return items
		}); err != nil {
			errs = append(errs, err)
			break
		}
		if !found {
			continue // removed by the user meanwhile
		}
		h.logf("[%d/%d] %s", n+1, len(mine), it.Label())
		start := time.Now()
		o := q.process(it, addonsDir, lim, h)
		o.Took = time.Since(start)
		it.State, it.Error = "", ""
		if o.Err != nil {
			it.Error = o.Err.Error()
			h.logf("  failed: %v (kept in the queue)", o.Err)
		} else {
			h.logf("  done in %.1f s", o.Took.Seconds())
			if err := os.Remove(q.zipPath(it.ID)); err != nil && !errors.Is(err, os.ErrNotExist) {
				errs = append(errs, err)
			}
		}
		o.Item = it
		out = append(out, o)
		errs = append(errs, q.update(func(items []Item) []Item {
			keep := []Item{}
			for _, x := range items {
				switch {
				case x.ID != id:
					keep = append(keep, x)
				case o.Err != nil:
					keep = append(keep, it)
				}
			}
			return keep
		}), q.remember(o))
		if h.Done != nil {
			h.Done(o)
		}
	}
	return out, errors.Join(errs...)
}

// update re-reads the index, applies f and saves the result.
func (q Queue) update(f func([]Item) []Item) error {
	items, err := q.List()
	if err != nil {
		return err
	}
	return q.save(f(items))
}

// Running is the item being processed now, if any (the window's live view).
func (q Queue) Running(game string) (Item, bool) {
	items, _ := q.For(game)
	for _, it := range items {
		if it.State == stateRunning {
			return it, true
		}
	}
	return Item{}, false
}

// process does one item and logs each step.
func (q Queue) process(it Item, addonsDir string, lim addoninst.Limits, h Hooks) (o Outcome) {
	o.Item = it
	if it.KindOf() == KindUninstall {
		res, err := addoninst.Uninstall(addonsDir, it.Folders)
		o.Moved, o.Trash, o.Err = res.Moved, res.Trash, err
		if len(res.Moved) > 0 {
			h.logf("  Moved to %s: %s", res.Trash, strings.Join(res.Moved, ", "))
		}
		return o
	}
	zp := q.zipPath(it.ID)
	if it.Download() {
		if h.Fetch == nil {
			o.Err = errors.New("can't download: no downloader")
			return o
		}
		dir, err := os.MkdirTemp(q.Dir, ".dl-")
		if err != nil {
			o.Err = err
			return o
		}
		defer func() { o.Err = errors.Join(o.Err, os.RemoveAll(dir)) }() // our own temp dir only
		if zp, err = h.Fetch(it, dir); err != nil {
			o.Err = err
			return o
		}
	}
	sum, err := fileSHA256(zp)
	if err != nil {
		o.Err = err
		return o
	}
	o.SHA256, o.Zip = sum, filepath.Base(zp)
	if !it.Download() && sum != it.SHA256 {
		o.Err = errors.New("queued zip changed on disk (checksum mismatch); remove it and queue it again")
		return o
	}
	p, err := addoninst.Inspect(zp, addonsDir, lim)
	if err != nil {
		o.Err = err
		return o
	}
	o.Plan = p
	h.logf("  zip checked: %d addon folder(s), %d files, %s unpacked", len(p.Folders), p.Files, humanBytes(p.Size))
	if len(p.Replace) > 0 && !it.Replace {
		o.Err = fmt.Errorf("%w: %s (not confirmed when queued)", ErrNeedsReplace, strings.Join(p.Replace, ", "))
		return o
	}
	if h.Check != nil {
		if o.Err = h.Check(it, p); o.Err != nil {
			return o
		}
	}
	old := installedVersions(addonsDir, p.Replace)
	_, res, err := addoninst.Install(zp, addonsDir, it.Replace, lim)
	o.Installed, o.Moved, o.Trash, o.Err = res.Installed, res.Moved, res.Trash, err
	if err != nil {
		return o
	}
	sort.Strings(o.Installed)
	for i, f := range p.Folders {
		nv := "-"
		if i < len(p.Addons) && p.Addons[i].Version != "" {
			nv = addons.CleanTitle(p.Addons[i].Version)
		}
		if ov, ok := old[strings.ToLower(f)]; ok {
			h.logf("  %s: %s -> %s", f, dash(ov), nv)
		} else {
			h.logf("  %s: new, %s", f, nv)
		}
	}
	h.logf("  Installed: %s", strings.Join(o.Installed, ", "))
	if o.Trash != "" {
		h.logf("  Old folders moved to: %s", o.Trash)
	}
	return o
}

// installedVersions reads the .toc version of the given folders.
func installedVersions(addonsDir string, folders []string) map[string]string {
	out := map[string]string{}
	if len(folders) == 0 {
		return out
	}
	want := map[string]bool{}
	for _, f := range folders {
		want[strings.ToLower(f)] = true
	}
	list, _ := addons.Scan(addonsDir)
	for _, a := range list {
		if want[strings.ToLower(a.Folder)] {
			out[strings.ToLower(a.Folder)] = addons.CleanTitle(a.Version)
		}
	}
	return out
}

func dash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "-"
	}
	return s
}

func humanBytes(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MiB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KiB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}

// Record is one finished item in the history.
type Record struct {
	ID        string    `json:"id"`
	Game      string    `json:"game"`
	Kind      string    `json:"kind"`
	Label     string    `json:"label"` // English (CLI)
	Title     string    `json:"title,omitempty"`
	From      string    `json:"from,omitempty"`
	To        string    `json:"to,omitempty"`
	Finished  time.Time `json:"finished"`
	Seconds   float64   `json:"seconds"`
	Installed []string  `json:"installed,omitempty"`
	Moved     []string  `json:"moved,omitempty"`
	Trash     string    `json:"trash,omitempty"`
	Error     string    `json:"error,omitempty"`
}

func (q Queue) historyPath() string { return filepath.Join(q.Dir, HistoryName) }

// History returns the finished items of a game, newest first ("" = all).
func (q Queue) History(game string) ([]Record, error) {
	all, err := q.readHistory()
	out := []Record{}
	for i := len(all) - 1; i >= 0; i-- {
		if game == "" || all[i].Game == game {
			out = append(out, all[i])
		}
	}
	return out, err
}

func (q Queue) readHistory() ([]Record, error) {
	data, err := os.ReadFile(q.historyPath())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var rs []Record
	if err := json.Unmarshal(data, &rs); err != nil {
		return nil, fmt.Errorf("%s: %w", q.historyPath(), err)
	}
	return rs, nil
}

// remember appends o to the history (a broken history starts over).
func (q Queue) remember(o Outcome) error {
	rs, _ := q.readHistory()
	r := Record{ID: o.Item.ID, Game: o.Item.Game, Kind: o.Item.KindOf(), Label: o.Item.Label(),
		Title: o.Item.DisplayName(), From: o.Item.From, To: o.Item.To,
		Finished: time.Now().UTC().Truncate(time.Second), Seconds: float64(o.Took.Milliseconds()) / 1000,
		Installed: o.Installed, Moved: o.Moved, Trash: o.Trash}
	if o.Err != nil {
		r.Error = o.Err.Error()
	}
	rs = append(rs, r)
	if len(rs) > MaxHistory {
		rs = rs[len(rs)-MaxHistory:]
	}
	return q.writeJSON(q.historyPath(), rs)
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
