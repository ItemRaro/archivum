// Package wui is archivum's desktop window: a Wails v3 shell (system
// webview) around plain HTML + CSS + vanilla JS embedded in the binary.
// No JS framework, no npm package, no local server: Wails serves the
// embedded files (plus its own runtime at /wails/runtime.js) to the webview
// and App is a Wails service whose exported methods JS calls by name
// (window.wails.Call.ByName("<pkg>.App.<Method>")).
//
// It stays thin: actions run the same in-process CLI
// command a terminal user would type (Backend.Run), so window and CLI never
// drift. The methods below are plain Go and are tested without a webview.
package wui

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ItemRaro/archivum/internal/addons"
	"github.com/ItemRaro/archivum/internal/autosync"
	"github.com/ItemRaro/archivum/internal/backup"
	"github.com/ItemRaro/archivum/internal/config"
	"github.com/ItemRaro/archivum/internal/gameinstall"
	"github.com/ItemRaro/archivum/internal/i18n"
	"github.com/ItemRaro/archivum/internal/launch"
	"github.com/ItemRaro/archivum/internal/peicon"
)

// Backend is what the window needs from the rest of the program.
type Backend struct {
	// Run executes an archivum CLI command in-process and returns its output.
	Run func(args ...string) (string, error)
	// Running reports whether the game exe is running (proc.Running).
	Running func(exe string) (running bool, pid int, supported bool)
	// WaitExit blocks until process pid ends (proc.WaitExit); nil = the
	// tray timer finds the game's exit by polling.
	WaitExit func(ctx context.Context, pid int) error
	// LoadConfig reads archivum.json (config.DefaultPath + config.Load).
	LoadConfig func() (*config.Config, error)
	// Launcher returns the command that opens a game's launcher and where
	// it came from (the CLI's launcherCmd).
	Launcher func(in gameinstall.Install) (cmd []string, source string, err error)
	// SessionPath is the cloudsync session file (cloudsync.json, 0600).
	SessionPath func() (string, error)
	Version     string
	// Locale is the system locale used when no language is configured.
	Locale string
	// Hidden starts with the window hidden in the system tray.
	Hidden bool
	// Warn prints a problem the window can't show (stderr; nil = drop).
	Warn func(msg string)
	// OpenURI is a curseforge:// link archivum was started with
	// (--open-uri); the window offers to install it.
	OpenURI string
	// Relaunch starts a new archivum that opens once this process has
	// ended (hidden = in the tray); nil = restarting isn't possible.
	Relaunch func(hidden bool) error
}

// App is bound to the webview. Every exported method is callable from JS.
type App struct {
	b    Backend
	host Host // the window toolkit (run.go); nil in tests

	mu    sync.Mutex
	lang  string
	icons map[string]iconCache // exe path -> icon
	sched *autosync.Scheduler  // the tray timer; nil in tests

	lastAuto    time.Time      // last automatic sync that ran (under mu)
	lastAutoErr string         // its errors, "" = fine
	uris        []string       // received curseforge:// links not shown yet (under mu)
	friendFile  string         // friend's backup chosen in the file dialog (under mu)
	export      *pendingExport // export waiting for "replace?" (under mu)
	page        string         // page a notice's "Open" asked for (under mu)

	// ro runs read-only CLI commands (the cached update check) without
	// waiting for a long command such as a queue run.
	ro    func(args ...string) (string, error)
	runMu *sync.Mutex // held while b.Run runs a command
	qmu   sync.Mutex
	qruns map[string]*queueRun // game -> its queue run (under qmu)
}

// receiveURI queues a link handed over by the desktop (at start or from
// a second launch). The raw text is logged: the exact curseforge:// form
// is not documented, so real links help to check the parser.
func (a *App) receiveURI(uri string) {
	uri = strings.TrimSpace(uri)
	if uri == "" || len(uri) > 4096 {
		return
	}
	if a.b.Warn != nil {
		a.b.Warn("link received: " + strconv.Quote(uri))
	}
	a.mu.Lock()
	if len(a.uris) < 20 {
		a.uris = append(a.uris, uri)
	}
	a.mu.Unlock()
}

// TakeURI returns the next received link ("" = none); the window polls it
// and opens Addons > Install with the link filled in.
func (a *App) TakeURI() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.uris) == 0 {
		return ""
	}
	u := a.uris[0]
	a.uris = a.uris[1:]
	return u
}

// New creates the bound object.
func New(b Backend) *App {
	// The timer runs CLI commands from its own goroutine: one command at a
	// time, so a background sync never overlaps a click's backup/restore.
	ro := b.Run
	var mu sync.Mutex
	if run := b.Run; run != nil {
		b.Run = func(args ...string) (string, error) {
			mu.Lock()
			defer mu.Unlock()
			return run(args...)
		}
	}
	a := &App{b: b, lang: i18n.FromLocale(b.Locale), icons: map[string]iconCache{}, ro: ro, runMu: &mu, qruns: map[string]*queueRun{}}
	if cfg, err := b.LoadConfig(); err == nil && cfg.Language != "" {
		a.lang = cfg.Language
	}
	if b.OpenURI != "" {
		a.receiveURI(b.OpenURI)
	}
	return a
}

// Host is what the bound methods need from the window toolkit: the system
// browser and file dialogs. Run sets it; tests leave it nil.
type Host interface {
	OpenURL(u string) error
	// OpenFile returns the chosen file ("" = cancelled); pattern like "*.zip".
	OpenFile(title, pattern string) (string, error)
	// OpenDir returns the chosen folder ("" = cancelled).
	OpenDir(title string) (string, error)
	// SaveFile asks where to save a file named name ("" = cancelled).
	SaveFile(title, name string) (string, error)
	// Autostart reports whether archivum is registered to start at login
	// and where (the .desktop file or the registry key).
	Autostart() (enabled bool, where string, err error)
	// SetAutostart registers (with --tray, so it starts hidden) or removes
	// the start-at-login entry.
	SetAutostart(on bool) error
	// LangChanged lets the toolkit relabel what lives outside the page
	// (the tray menu).
	LangChanged()
	// Notify shows a notice (the result of the automatic work while the
	// window is hidden): archivum's own notice window, or the system
	// notification when n.System is set or the own one can't show.
	Notify(n Notice) error
	// ShowWindow brings the main window up (a notice's "Open").
	ShowWindow()
	// Quit closes the application (a moment later, so the call that asked
	// for it still gets its answer).
	Quit()
}

func (a *App) t(key string, args ...any) string {
	a.mu.Lock()
	l := a.lang
	a.mu.Unlock()
	return i18n.T(l, key, args...)
}

// Result is the outcome of an action: CLI output and, on failure, the error.
type Result struct {
	Out string `json:"out"`
	Err string `json:"err"`
	// OtherVersion: the addon was refused because it is made for another
	// game version; the page may offer to install it anyway.
	OtherVersion bool `json:"otherVersion,omitempty"`
	// Queue: what happens to a queued addon process: "started" (the queue
	// runs now, see the Queue page), "waiting" (the game is open), "".
	Queue string `json:"queue,omitempty"`
}

func result(out string, err error) Result {
	r := Result{Out: strings.TrimRight(out, "\n")}
	if err != nil {
		r.Err = err.Error()
		var ve *addons.GameVersionError
		r.OtherVersion = errors.As(err, &ve)
	}
	return r
}

// Boot is everything the page needs on load.
type Boot struct {
	Version     string                       `json:"version"`
	Lang        string                       `json:"lang"`
	Texts       map[string]map[string]string `json:"texts"`
	SideCompact bool                         `json:"sideCompact"` // side menu collapsed to icons
	Theme       string                       `json:"theme"`       // color theme ("" = default)
	// UpdateNoCompare: the last choice of the update dialogs' "don't
	// compare with the previous backup" box.
	UpdateNoCompare bool `json:"updateNoCompare"`
}

// Init returns the version, the active language and both catalogs, so the
// page can switch language without a round trip.
func (a *App) Init() Boot {
	compact, theme, noCompare := false, "", false
	if cfg, err := a.b.LoadConfig(); err == nil {
		compact, theme, noCompare = cfg.SideCompact, cfg.Theme, cfg.UpdateNoCompare
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return Boot{Version: a.b.Version, Lang: a.lang, SideCompact: compact, Theme: theme, UpdateNoCompare: noCompare, Texts: map[string]map[string]string{
		i18n.EN: i18n.All(i18n.EN), i18n.PT: i18n.All(i18n.PT),
	}}
}

// SetTheme saves the window's color theme (config.Themes).
func (a *App) SetTheme(theme string) Result {
	return result(a.b.Run("config", "theme", theme))
}

// SetSideCompact remembers whether the side menu is collapsed to icons.
func (a *App) SetSideCompact(compact bool) Result {
	v := "full"
	if compact {
		v = "compact"
	}
	return result(a.b.Run("config", "side-menu", v))
}

// SetLang switches the language and saves it in archivum.json.
func (a *App) SetLang(l string) Result {
	norm, ok := i18n.Parse(l)
	if !ok || norm == "" {
		return Result{Err: fmt.Sprintf("unknown language %q", l)}
	}
	a.mu.Lock()
	a.lang = norm
	a.mu.Unlock()
	if a.host != nil {
		a.host.LangChanged()
	}
	return result(a.b.Run("config", "language", norm))
}

// AutostartInfo is the "start with the system" state.
type AutostartInfo struct {
	Supported bool   `json:"supported"`
	Enabled   bool   `json:"enabled"`
	Where     string `json:"where"`
	Err       string `json:"err"`
}

// Autostart reports whether archivum starts at login.
func (a *App) Autostart() AutostartInfo {
	if a.host == nil {
		return AutostartInfo{}
	}
	on, where, err := a.host.Autostart()
	info := AutostartInfo{Supported: true, Enabled: on, Where: where}
	if err != nil {
		info.Err = err.Error()
	}
	return info
}

// SetAutostart turns "start with the system" on (hidden in the tray) or off.
func (a *App) SetAutostart(on bool) Result {
	if a.host == nil {
		return Result{Err: a.t("autostart_unsupported")}
	}
	if err := a.host.SetAutostart(on); err != nil {
		return result("", err)
	}
	if !on {
		return Result{Out: a.t("autostart_off")}
	}
	_, where, err := a.host.Autostart()
	return result(a.t("autostart_on", where), err)
}

// Game is one registered install as the games page shows it.
type Game struct {
	Name       string `json:"name"`
	Flavor     string `json:"flavor"`
	Version    string `json:"version"`
	Exe        string `json:"exe"`
	Backups    int    `json:"backups"`
	LastBackup string `json:"lastBackup"` // newest manual backup, local time ("" = never)
	Running    bool   `json:"running"`
	PID        int    `json:"pid"`
	RunCheck   bool   `json:"runCheck"` // false: this OS can't tell whether it runs
	Icon       string `json:"icon"`     // data: URL of the exe's own icon ("" = generic)
}

type iconCache struct {
	mod  int64
	size int64
	url  string
}

// icon returns the exe's icon as a data: URL, cached per exe file state.
func (a *App) icon(exe string) string {
	st, err := os.Stat(exe)
	if err != nil {
		return ""
	}
	a.mu.Lock()
	c, ok := a.icons[exe]
	a.mu.Unlock()
	if ok && c.mod == st.ModTime().UnixNano() && c.size == st.Size() {
		return c.url
	}
	url := ""
	if data, mime, err := peicon.Icon(exe); err == nil {
		url = "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data)
	}
	a.mu.Lock()
	a.icons[exe] = iconCache{mod: st.ModTime().UnixNano(), size: st.Size(), url: url}
	a.mu.Unlock()
	return url
}

// Games lists the registered installs.
func (a *App) Games() ([]Game, error) {
	cfg, err := a.b.LoadConfig()
	if err != nil {
		return nil, err
	}
	out := make([]Game, 0, len(cfg.Installs))
	for _, in := range cfg.Installs {
		g := Game{Name: in.Name, Flavor: in.Flavor, Version: in.Version, Exe: in.Exe}
		svc := &backup.Service{Cfg: cfg, Inst: in, Version: a.b.Version}
		if entries, err := svc.List(); err == nil {
			g.Backups = len(entries)
			for i := len(entries) - 1; i >= 0; i-- {
				if entries[i].Name.Kind == backup.KindManual {
					g.LastBackup = entries[i].Name.Time.Local().Format("2006-01-02 15:04")
					break
				}
			}
		}
		g.Running, g.PID, g.RunCheck = a.b.Running(in.Exe)
		g.Icon = a.icon(in.Exe)
		out = append(out, g)
	}
	return out, nil
}

func (a *App) service(game string) (*backup.Service, error) {
	cfg, err := a.b.LoadConfig()
	if err != nil {
		return nil, err
	}
	in, err := cfg.Find(game)
	if err != nil {
		return nil, err
	}
	return &backup.Service{Cfg: cfg, Inst: in, Version: a.b.Version}, nil
}

// BackupItem is one backup file, newest first in lists.
type BackupItem struct {
	File  string `json:"file"`
	Time  string `json:"time"`
	Kind  string `json:"kind"` // "" = manual, else the auto kind
	Build string `json:"build"`
	Note  string `json:"note"`
	Size  string `json:"size"`
	// From = name of the PC that made it; Here = this install made it.
	From string `json:"from"`
	Here bool   `json:"here"`
}

// Backups lists a game's backups, newest first.
func (a *App) Backups(game string) ([]BackupItem, error) {
	svc, err := a.service(game)
	if err != nil {
		return nil, err
	}
	entries, err := svc.List()
	if err != nil {
		return nil, err
	}
	host, _ := os.Hostname()
	out := make([]BackupItem, 0, len(entries))
	for i := len(entries) - 1; i >= 0; i-- {
		out = append(out, originItem(entries[i], svc.Cfg.Device, host))
	}
	return out, nil
}

func item(e backup.Entry) BackupItem { return originItem(e, nil, "") }

// originItem is item plus which PC made the backup (self = this install).
func originItem(e backup.Entry, self *config.Device, host string) BackupItem {
	it := BackupItem{File: filepath.Base(e.Path), Time: e.Name.Time.Local().Format("2006-01-02 15:04:05"), Here: true}
	if e.Name.Kind != backup.KindManual {
		it.Kind = e.Name.Kind
	}
	if m, err := backup.ReadManifest(e.Path); err == nil {
		it.Build, it.Note = m.GameVersion, m.Note
		it.From, it.Here = m.Origin(self, host)
	}
	if st, err := os.Stat(e.Path); err == nil {
		it.Size = humanSize(st.Size())
	}
	return it
}

// entry resolves a backup by plain file name from List(): the page never
// hands us a path.
func entry(svc *backup.Service, file string) (backup.Entry, error) {
	entries, err := svc.List()
	if err != nil {
		return backup.Entry{}, err
	}
	for _, e := range entries {
		if filepath.Base(e.Path) == file {
			return e, nil
		}
	}
	return backup.Entry{}, fmt.Errorf("no backup named %q", file)
}

// Status is the `archivum status` output for a game.
func (a *App) Status(game string) Result { return result(a.b.Run("status", "-g", game)) }

// blocked returns the "game is running" message for key, or "".
func (a *App) blocked(svc *backup.Service, key string) string {
	if running, pid, _ := a.b.Running(svc.Inst.Exe); running {
		return a.t(key, pid)
	}
	return ""
}

// BackupNow makes a manual backup with an optional note.
func (a *App) BackupNow(game, note string) Result {
	svc, err := a.service(game)
	if err != nil {
		return result("", err)
	}
	if msg := a.blocked(svc, "blocked_backup"); msg != "" {
		return Result{Err: msg}
	}
	args := []string{"backup", "-g", svc.Inst.Name}
	if n := strings.TrimSpace(note); n != "" {
		args = append(args, "--note", n)
	}
	return result(a.b.Run(args...))
}

// Restore previews (dryRun) or runs a restore. keepConf keeps this PC's
// Config.wtf (--no-conf).
func (a *App) Restore(game, file string, keepConf, dryRun bool) Result {
	svc, err := a.service(game)
	if err != nil {
		return result("", err)
	}
	if msg := a.blocked(svc, "blocked_restore"); msg != "" {
		return Result{Err: msg}
	}
	e, err := entry(svc, file)
	if err != nil {
		return result("", err)
	}
	args := []string{"restore", "-g", svc.Inst.Name, e.Path}
	if keepConf {
		args = append(args, "--no-conf")
	}
	if dryRun {
		args = append(args, "--dry-run")
	} else {
		args = append(args, "--yes")
	}
	return result(a.b.Run(args...))
}

// RestoreChoice is one addon a custom restore can bring back (see
// backup.AddonSetting; Kind: "addon", "other" = not in the backup's addon
// list, "game" = Blizzard's own interface).
type RestoreChoice struct {
	Key        string `json:"key"`
	Name       string `json:"name"`
	Version    string `json:"version"`
	Files      int    `json:"files"`
	Characters int    `json:"characters"`
	Folders    int    `json:"folders"`
	Kind       string `json:"kind"`
}

// RestoreAddons lists the addons whose settings a backup holds
// (`restore <file> --list-addons --json`), for the custom restore.
func (a *App) RestoreAddons(game, file string) ([]RestoreChoice, error) {
	svc, err := a.service(game)
	if err != nil {
		return nil, err
	}
	e, err := entry(svc, file)
	if err != nil {
		return nil, err
	}
	out, err := a.b.Run("restore", "-g", svc.Inst.Name, e.Path, "--list-addons", "--json")
	if err != nil {
		return nil, err
	}
	var list []backup.AddonSetting
	if err := json.Unmarshal([]byte(out), &list); err != nil {
		return nil, err
	}
	res := make([]RestoreChoice, 0, len(list))
	for _, s := range list {
		c := RestoreChoice{Key: s.Key, Name: s.Name, Version: s.Version, Files: s.Files,
			Characters: s.Characters, Folders: len(s.Folders), Kind: "addon"}
		switch {
		case s.Key == backup.BlizzardKey:
			c.Kind, c.Name = "game", a.t("custom_blizzard")
		case !s.Listed:
			c.Kind = "other"
		}
		res = append(res, c)
	}
	return res, nil
}

// RestoreCustom previews (dryRun) or runs a custom restore: only the
// settings of the chosen addons (keys from RestoreAddons); keepConf false
// also brings back the backup's Config.wtf (--conf).
func (a *App) RestoreCustom(game, file string, keys []string, keepConf, dryRun bool) Result {
	svc, err := a.service(game)
	if err != nil {
		return result("", err)
	}
	if msg := a.blocked(svc, "blocked_restore"); msg != "" {
		return Result{Err: msg}
	}
	if len(keys) == 0 {
		return Result{Err: a.t("custom_none")}
	}
	e, err := entry(svc, file)
	if err != nil {
		return result("", err)
	}
	args := []string{"restore", "-g", svc.Inst.Name, e.Path}
	for _, k := range keys {
		args = append(args, "--addon", k)
	}
	if !keepConf {
		args = append(args, "--conf")
	}
	if dryRun {
		args = append(args, "--dry-run")
	} else {
		args = append(args, "--yes")
	}
	return result(a.b.Run(args...))
}

// Delete removes one backup file.
func (a *App) Delete(game, file string) Result {
	svc, err := a.service(game)
	if err != nil {
		return result("", err)
	}
	e, err := entry(svc, file)
	if err == nil {
		err = os.Remove(e.Path)
	}
	if err != nil {
		return result("", err)
	}
	return Result{Out: a.t("deleted", file)}
}

// Add registers a game by its exe path.
func (a *App) Add(path string) Result {
	p := strings.TrimSpace(path)
	if p == "" {
		return Result{Err: a.t("path_empty")}
	}
	return result(a.b.Run("add", p))
}

// Forget removes a game's registration (files and backups stay).
func (a *App) Forget(name string) Result { return result(a.b.Run("forget", name)) }

// LauncherInfo is the command that opens a game's launcher, for the card.
type LauncherInfo struct {
	Cmd    string `json:"cmd"`    // one line, quoted like the CLI reads it
	Source string `json:"source"` // translated: own command / detected file
	Err    string `json:"err"`    // nothing detected
}

// Launcher shows the game's launcher command (own or detected).
func (a *App) Launcher(game string) LauncherInfo {
	svc, err := a.service(game)
	if err != nil {
		return LauncherInfo{Err: err.Error()}
	}
	cmd, source, err := a.b.Launcher(svc.Inst)
	if err != nil {
		return LauncherInfo{Err: a.t("launcher_none")}
	}
	info := LauncherInfo{Cmd: launch.Join(cmd), Source: a.t("launcher_own")}
	if source != "" {
		info.Source = a.t("launcher_detected", source)
	}
	return info
}

// SetLauncher saves the user's own command; empty = detect again.
func (a *App) SetLauncher(game, cmd string) Result {
	if c := strings.TrimSpace(cmd); c != "" {
		return result(a.b.Run("launcher", "-g", game, "--set", c))
	}
	return result(a.b.Run("launcher", "-g", game, "--auto"))
}

// Launch opens Battle.net for the game (refused while the game runs).
func (a *App) Launch(game string) Result {
	svc, err := a.service(game)
	if err != nil {
		return result("", err)
	}
	if msg := a.blocked(svc, "blocked_launch"); msg != "" {
		return Result{Err: msg}
	}
	if out, err := a.b.Run("launcher", "-g", svc.Inst.Name, "--start"); err != nil {
		return result(out, err)
	}
	return Result{Out: a.t("launcher_started")}
}

// Candidate is a game exe found by Detect.
type Candidate struct {
	Exe        string `json:"exe"`
	Flavor     string `json:"flavor"`
	Version    string `json:"version"`
	Err        string `json:"err"`
	Registered string `json:"registered"`
}

// Detection is what Detect searched and found.
type Detection struct {
	Searched []string    `json:"searched"`
	Found    []Candidate `json:"found"`
}

// Detect looks for game exes under path, the common install locations and
// the folders of the games already registered.
func (a *App) Detect(path string) (Detection, error) {
	cfg, err := a.b.LoadConfig()
	if err != nil {
		return Detection{}, err
	}
	roots := gameinstall.CommonLocations()
	if p := strings.TrimSpace(path); p != "" {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			p = filepath.Dir(p)
		}
		roots = append([]string{p}, roots...)
	}
	for _, in := range cfg.Installs {
		roots = append(roots, in.GameRoot())
	}
	d := Detection{Searched: []string{}, Found: []Candidate{}}
	seen := map[string]bool{}
	for _, root := range roots {
		if !seen[root] {
			seen[root] = true
			d.Searched = append(d.Searched, root)
		}
		for _, exe := range gameinstall.FindExes(root) {
			if seen[exe] {
				continue
			}
			seen[exe] = true
			c := Candidate{Exe: exe}
			if inst, err := gameinstall.Detect(exe, ""); err != nil {
				c.Err = err.Error()
			} else {
				c.Flavor, c.Version = inst.Flavor, inst.Version
			}
			for _, in := range cfg.Installs {
				if in.Exe == exe {
					c.Registered = in.Name
				}
			}
			d.Found = append(d.Found, c)
		}
	}
	return d, nil
}

// Settings are the backup settings: BackupDir is the fixed main folder
// (shown only); CopyDir, Keep, KeepAuto and RetentionDays (0 = off) are
// editable. TrashDays is shown on Settings > Addons (SetTrashDays).
type Settings struct {
	BackupDir     string `json:"backupDir"`
	CopyDir       string `json:"copyDir"`
	Keep          int    `json:"keep"`
	KeepAuto      int    `json:"keepAuto"`
	RetentionDays int    `json:"retentionDays"`
	TrashDays     int    `json:"trashDays"`
}

// GetSettings reads the current settings from the config.
func (a *App) GetSettings() (Settings, error) {
	cfg, err := a.b.LoadConfig()
	if err != nil {
		return Settings{}, err
	}
	return Settings{BackupDir: cfg.BackupDir, CopyDir: cfg.CopyDir, Keep: cfg.KeepManual, KeepAuto: cfg.KeepAuto,
		RetentionDays: cfg.RetentionDays, TrashDays: cfg.TrashDays}, nil
}

// daysArg is the `config retention-days|trash-days` value (0 = off).
func daysArg(n int) string {
	if n == 0 {
		return "off"
	}
	return strconv.Itoa(n)
}

// SetTrashDays runs `archivum config trash-days <n|off>`.
func (a *App) SetTrashDays(n int) Result {
	cur, err := a.GetSettings()
	if err != nil {
		return result("", err)
	}
	if n == cur.TrashDays {
		return Result{Out: a.t("nothing_changed")}
	}
	return result(a.b.Run("config", "trash-days", daysArg(n)))
}

// SaveSettings runs `archivum config <key> <value>` for every changed field.
func (a *App) SaveSettings(s Settings) Result {
	cur, err := a.GetSettings()
	if err != nil {
		return result("", err)
	}
	copyDir := strings.TrimSpace(s.CopyDir)
	if copyDir == "" && cur.CopyDir != "" {
		copyDir = "off"
	}
	var outs []string
	var errs []error
	for _, k := range []struct{ key, val, cur string }{
		{"copy-dir", copyDir, cur.CopyDir},
		{"keep", strconv.Itoa(s.Keep), strconv.Itoa(cur.Keep)},
		{"keep-auto", strconv.Itoa(s.KeepAuto), strconv.Itoa(cur.KeepAuto)},
		{"retention-days", daysArg(s.RetentionDays), daysArg(cur.RetentionDays)},
	} {
		if k.val == "" || k.val == k.cur {
			continue
		}
		out, err := a.b.Run("config", k.key, k.val)
		outs = append(outs, strings.TrimRight(out, "\n"))
		if err != nil {
			errs = append(errs, err)
		}
	}
	if len(outs) == 0 && len(errs) == 0 {
		return Result{Out: a.t("nothing_changed")}
	}
	return result(strings.Join(outs, "\n"), errors.Join(errs...))
}

// ImportCopies brings backups found only in the copy folder into the main
// folder (`archivum copies import`; checked, never restored).
func (a *App) ImportCopies() Result { return result(a.b.Run("copies", "import")) }

// Size is one measured folder.
type Size struct {
	Label string `json:"label"`
	Path  string `json:"path"`
	Size  string `json:"size"`
	Err   string `json:"err"`
}

// Sizes measures the backup folder (total and per flavor) and each game's
// WTF and AddOns folders. It walks the trees, so the page calls it lazily.
func (a *App) Sizes() ([]Size, error) {
	cfg, err := a.b.LoadConfig()
	if err != nil {
		return nil, err
	}
	measure := func(label, dir string) Size {
		n, err := dirSize(dir)
		s := Size{Label: label, Path: dir, Size: humanSize(n)}
		if err != nil {
			s.Err = err.Error()
		}
		return s
	}
	out := []Size{measure(a.t("size_backups_total"), cfg.BackupDir)}
	if cfg.CopyDir != "" {
		out = append(out, measure(a.t("size_copy_dir"), cfg.CopyDir))
	}
	seen := map[string]bool{}
	for _, in := range cfg.Installs {
		if !seen[in.Flavor] {
			seen[in.Flavor] = true
			out = append(out, measure(a.t("size_backups_flavor", in.Flavor), filepath.Join(cfg.BackupDir, in.Flavor)))
		}
	}
	for _, in := range cfg.Installs {
		out = append(out, measure(a.t("size_wtf", in.Name), in.WTFDir()), measure(a.t("size_addons", in.Name), in.AddOnsDir()))
	}
	return out, nil
}

func dirSize(dir string) (int64, error) {
	var n int64
	err := filepath.WalkDir(dir, func(_ string, d os.DirEntry, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if d.Type().IsRegular() {
			if info, err := d.Info(); err == nil {
				n += info.Size()
			}
		}
		return nil
	})
	return n, err
}

// OpenURL opens a CurseForge page in the system browser. Only https links to
// curseforge.com are allowed: the page must not become a generic opener.
func (a *App) OpenURL(link string) Result {
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "https" || (u.Host != "www.curseforge.com" && u.Host != "curseforge.com") {
		return Result{Err: fmt.Sprintf("refusing to open %q", link)}
	}
	if a.host != nil {
		if err := a.host.OpenURL(u.String()); err != nil {
			return Result{Err: err.Error()}
		}
	}
	return Result{}
}

// BrowseExe asks for the game exe with the system file dialog ("" = cancelled).
func (a *App) BrowseExe() (string, error) {
	if a.host == nil {
		return "", errors.New("no window")
	}
	return a.host.OpenFile(a.t("browse"), "*.exe")
}

// BrowseFolder asks for a folder with the system dialog ("" = cancelled).
func (a *App) BrowseFolder() (string, error) {
	if a.host == nil {
		return "", errors.New("no window")
	}
	return a.host.OpenDir(a.t("browse_folder"))
}

// BrowseZip asks for an addon .zip with the system dialog ("" = cancelled).
func (a *App) BrowseZip() (string, error) {
	if a.host == nil {
		return "", errors.New("no window")
	}
	return a.host.OpenFile(a.t("browse_zip"), "*.zip")
}

func humanSize(b int64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(b)/float64(div), "KMGTPE"[exp])
}
