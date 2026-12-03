// Package gui is archivum's desktop window (Fyne). It stays thin: every
// action runs the same in-process CLI command a terminal user would type
// (Backend.Run) and shows its output, so the GUI and the CLI never drift.
package gui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/lang"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"shiva.ddns.net/aerona-bot/archivum/internal/backup"
	"shiva.ddns.net/aerona-bot/archivum/internal/config"
	"shiva.ddns.net/aerona-bot/archivum/internal/gameinstall"
	"shiva.ddns.net/aerona-bot/archivum/internal/i18n"
)

// Backend is what the window needs from the rest of the program.
type Backend struct {
	// Run executes an archivum CLI command in-process and returns its output.
	Run func(args ...string) (string, error)
	// Running reports whether the game exe is running (proc.Running).
	Running func(exe string) (running bool, pid int, supported bool)
	// LoadConfig reads archivum.json (config.DefaultPath + config.Load).
	LoadConfig func() (*config.Config, error)
	Version    string
	// Async runs f off the UI thread (default: a goroutine). Tests run it
	// inline; the Fyne test driver then applies fyne.Do immediately.
	Async func(f func())
}

// Pages of the window.
const (
	PageGames    = "games"
	PageSettings = "settings"
	PageGame     = "game"
)

// GUI is the main window and its state. All fields are touched on the Fyne
// thread only; long commands run in a goroutine and report back via fyne.Do.
type GUI struct {
	b   Backend
	app fyne.App
	win fyne.Window

	lang   string
	page   string
	game   string // selected game on PageGame
	out    string // output of the last command
	outErr bool

	status     string // `archivum status` output for the selected game
	candidates []candidate
	searched   bool
	locations  []string

	gameTab      int    // selected tab on PageGame (backups, addons)
	addonsBackup string // backup file the addons tab compares with ("" = newest)

	// async runs f off the UI thread; tests replace it to run inline.
	async func(f func())
	// busy is the modal progress dialog while a command runs.
	busy dialog.Dialog
}

type candidate struct {
	Exe, Flavor, Version, Err string
	Registered                string
}

// New creates the window. lang "" = the configured language, else the
// system locale.
func New(a fyne.App, b Backend) *GUI {
	g := &GUI{b: b, app: a, page: PageGames, async: func(f func()) { go f() }}
	if b.Async != nil {
		g.async = b.Async
	}
	g.lang = i18n.EN
	if cfg, err := b.LoadConfig(); err == nil && cfg.Language != "" {
		g.lang = cfg.Language
	} else {
		g.lang = i18n.FromLocale(lang.SystemLocale().String())
	}
	g.win = a.NewWindow("archivum " + b.Version)
	g.win.Resize(fyne.NewSize(980, 680))
	g.win.SetMaster()
	g.refresh()
	return g
}

// Window returns the main window (ShowAndRun it).
func (g *GUI) Window() fyne.Window { return g.win }

// Lang is the active UI language.
func (g *GUI) Lang() string { return g.lang }

func (g *GUI) t(key string, args ...any) string { return i18n.T(g.lang, key, args...) }

// SetLang switches the language on the fly and saves it in archivum.json.
func (g *GUI) SetLang(l string) {
	g.lang = l
	if _, err := g.b.Run("config", "language", l); err != nil {
		g.setOutput("", err)
	}
	g.refresh()
}

// Show switches to a page (game = install name for PageGame).
func (g *GUI) Show(page, game string) {
	if game != g.game {
		g.gameTab, g.addonsBackup = 0, ""
	}
	g.page, g.game = page, game
	g.candidates, g.searched, g.locations = nil, false, nil
	if page == PageGame {
		g.status = g.t("loading")
		g.loadStatus()
	}
	g.refresh()
}

// refresh rebuilds the whole window content (cheap; this is also how a
// language switch takes effect without a restart).
func (g *GUI) refresh() {
	var body fyne.CanvasObject
	switch g.page {
	case PageSettings:
		body = g.settingsPage()
	case PageGame:
		body = g.gamePage()
	default:
		body = g.gamesPage()
	}
	g.win.SetContent(container.NewBorder(g.header(), g.outputPanel(), nil, nil, body))
}

func (g *GUI) header() fyne.CanvasObject {
	title := widget.NewLabelWithStyle("archivum", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	games := widget.NewButtonWithIcon(g.t("nav_games"), theme.HomeIcon(), func() { g.Show(PageGames, "") })
	settings := widget.NewButtonWithIcon(g.t("nav_settings"), theme.SettingsIcon(), func() { g.Show(PageSettings, "") })
	other := i18n.PT
	if g.lang == i18n.PT {
		other = i18n.EN
	}
	// The flag shows the language a click switches TO (icon only).
	flag := widget.NewButtonWithIcon("", flagIcon(other), func() { g.SetLang(other) })
	return container.NewVBox(
		container.NewHBox(title, games, settings, layout.NewSpacer(), flag),
		widget.NewSeparator(),
	)
}

func (g *GUI) outputPanel() fyne.CanvasObject {
	text := g.out
	if text == "" {
		text = g.t("output_empty")
	}
	l := widget.NewLabelWithStyle(text, fyne.TextAlignLeading, fyne.TextStyle{Monospace: true})
	l.Selectable = true
	l.Wrapping = fyne.TextWrapWord
	scroll := container.NewVScroll(l)
	scroll.SetMinSize(fyne.NewSize(0, 130))
	head := g.t("output")
	if g.outErr {
		head = g.t("output_error")
	}
	return container.NewVBox(widget.NewSeparator(),
		widget.NewLabelWithStyle(head, fyne.TextAlignLeading, fyne.TextStyle{Bold: true}), scroll)
}

func (g *GUI) setOutput(out string, err error) {
	g.out = strings.TrimRight(out, "\n")
	g.outErr = err != nil
	if err != nil {
		if g.out != "" {
			g.out += "\n"
		}
		g.out += g.t("error_prefix") + err.Error()
	}
}

// do runs an archivum command off the UI thread behind a modal progress
// dialog, then shows its output and calls after (on the UI thread).
func (g *GUI) do(what string, args []string, after func(out string, err error)) {
	bar := widget.NewProgressBarInfinite()
	g.busy = dialog.NewCustomWithoutButtons(what, container.NewVBox(widget.NewLabel(g.t("working")), bar), g.win)
	g.busy.Show()
	g.async(func() {
		out, err := g.b.Run(args...)
		fyne.Do(func() {
			g.busy.Hide()
			g.busy = nil
			g.setOutput(out, err)
			if after != nil {
				after(out, err)
			}
			if err != nil {
				dialog.ShowError(err, g.win)
			}
			g.refresh()
		})
	})
}

// ---- Games -----------------------------------------------------------

func (g *GUI) gamesPage() fyne.CanvasObject {
	cfg, err := g.b.LoadConfig()
	if err != nil {
		return widget.NewLabel(g.t("error_prefix") + err.Error())
	}
	if len(cfg.Installs) == 0 {
		return container.NewVBox(
			widget.NewLabelWithStyle(g.t("no_games"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
			widget.NewLabel(g.t("no_games_hint")),
			widget.NewButtonWithIcon(g.t("nav_settings"), theme.SettingsIcon(), func() { g.Show(PageSettings, "") }),
		)
	}
	cards := container.NewVBox()
	for _, in := range cfg.Installs {
		in := in
		svc := &backup.Service{Cfg: cfg, Inst: in, Version: g.b.Version}
		entries, _ := svc.List()
		last := g.t("never")
		for i := len(entries) - 1; i >= 0; i-- {
			if entries[i].Name.Kind == backup.KindManual {
				last = entries[i].Name.Time.Local().Format("2006-01-02 15:04")
				break
			}
		}
		state := g.t("game_not_running")
		if running, pid, _ := g.b.Running(in.Exe); running {
			state = g.t("game_running", pid)
		}
		info := widget.NewLabel(g.t("game_summary", len(entries), last, state))
		open := widget.NewButtonWithIcon(g.t("open"), theme.NavigateNextIcon(), func() { g.Show(PageGame, in.Name) })
		open.Importance = widget.HighImportance
		cards.Add(widget.NewCard(in.Name, g.t("game_sub", in.Flavor, dash(in.Version)),
			container.NewBorder(nil, nil, nil, open, info)))
	}
	return container.NewVScroll(cards)
}

// ---- Game ------------------------------------------------------------

func (g *GUI) service() (*backup.Service, error) {
	cfg, err := g.b.LoadConfig()
	if err != nil {
		return nil, err
	}
	in, err := cfg.Find(g.game)
	if err != nil {
		return nil, err
	}
	return &backup.Service{Cfg: cfg, Inst: in, Version: g.b.Version}, nil
}

func (g *GUI) loadStatus() {
	name := g.game
	g.async(func() {
		out, err := g.b.Run("status", "-g", name)
		if err != nil {
			out += g.t("error_prefix") + err.Error()
		}
		fyne.Do(func() {
			if g.page == PageGame && g.game == name {
				g.status = strings.TrimRight(out, "\n")
				g.refresh()
			}
		})
	})
}

// guardRunning shows why an action is blocked while the game runs.
func (g *GUI) guardRunning(svc *backup.Service, key string) bool {
	if running, pid, _ := g.b.Running(svc.Inst.Exe); running {
		dialog.ShowInformation(g.t("blocked_title"), g.t(key, pid), g.win)
		return true
	}
	return false
}

func (g *GUI) gamePage() fyne.CanvasObject {
	svc, err := g.service()
	if err != nil {
		return widget.NewLabel(g.t("error_prefix") + err.Error())
	}
	name := svc.Inst.Name
	note := widget.NewEntry()
	note.SetPlaceHolder(g.t("note_placeholder"))
	backupBtn := widget.NewButtonWithIcon(g.t("backup_now"), theme.DocumentSaveIcon(), func() {
		if g.guardRunning(svc, "blocked_backup") {
			return
		}
		args := []string{"backup", "-g", name}
		if n := strings.TrimSpace(note.Text); n != "" {
			args = append(args, "--note", n)
		}
		g.do(g.t("backup_now"), args, func(string, error) { g.loadStatus() })
	})
	backupBtn.Importance = widget.HighImportance
	refresh := widget.NewButtonWithIcon(g.t("refresh"), theme.ViewRefreshIcon(), func() { g.Show(PageGame, name) })
	state := g.t("game_not_running")
	if running, pid, _ := g.b.Running(svc.Inst.Exe); running {
		state = g.t("game_running", pid)
	}
	top := container.NewVBox(
		widget.NewLabelWithStyle(name, fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		widget.NewLabel(svc.Inst.Exe+"\n"+state),
		container.NewBorder(nil, nil, nil, container.NewHBox(backupBtn, refresh), note),
	)

	list := container.NewVBox(widget.NewLabelWithStyle(g.t("backups"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}))
	entries, err := svc.List()
	if err != nil {
		list.Add(widget.NewLabel(g.t("error_prefix") + err.Error()))
	}
	if err == nil && len(entries) == 0 {
		list.Add(widget.NewLabel(g.t("no_backups")))
	}
	for i := len(entries) - 1; i >= 0; i-- {
		list.Add(g.backupRow(svc, entries[i], len(entries)-i))
	}
	statusLabel := widget.NewLabelWithStyle(g.status, fyne.TextAlignLeading, fyne.TextStyle{Monospace: true})
	statusLabel.Selectable = true
	statusBox := container.NewBorder(widget.NewLabelWithStyle(g.t("status"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		nil, nil, nil, container.NewScroll(statusLabel))
	split := container.NewHSplit(container.NewVScroll(list), statusBox)
	split.Offset = 0.55
	tabs := container.NewAppTabs(
		container.NewTabItemWithIcon(g.t("tab_backups"), theme.HistoryIcon(), split),
		container.NewTabItemWithIcon(g.t("tab_addons"), theme.ListIcon(), g.addonsTab(svc, entries)),
	)
	tabs.SelectIndex(g.gameTab)
	tabs.OnSelected = func(*container.TabItem) { g.gameTab = tabs.SelectedIndex() }
	return container.NewBorder(top, nil, nil, nil, tabs)
}

func (g *GUI) backupRow(svc *backup.Service, e backup.Entry, n int) fyne.CanvasObject {
	kind := g.t("kind_manual")
	if e.Name.Kind != backup.KindManual {
		kind = g.t("kind_auto", e.Name.Kind)
	}
	build, note, sz := "?", "", ""
	if m, err := backup.ReadManifest(e.Path); err == nil {
		build, note = dash(m.GameVersion), m.Note
	}
	if st, err := os.Stat(e.Path); err == nil {
		sz = humanSize(st.Size())
	}
	text := fmt.Sprintf("%d. %s  %s  %s  %s", n, e.Name.Time.Local().Format("2006-01-02 15:04:05"), kind, build, sz)
	if note != "" {
		text += "\n    " + note
	}
	restore := widget.NewButtonWithIcon(g.t("restore"), theme.HistoryIcon(), func() { g.restoreDialog(svc, e, false) })
	del := widget.NewButtonWithIcon("", theme.DeleteIcon(), func() { g.deleteDialog(svc, e) })
	del.Importance = widget.DangerImportance
	return container.NewBorder(nil, nil, nil, container.NewHBox(restore, del), widget.NewLabel(text))
}

func restoreArgs(svc *backup.Service, e backup.Entry, noConf bool, extra ...string) []string {
	args := []string{"restore", "-g", svc.Inst.Name, e.Path}
	if noConf {
		args = append(args, "--no-conf")
	}
	return append(args, extra...)
}

// restoreDialog previews the restore (same output as --dry-run) and asks
// before running it.
func (g *GUI) restoreDialog(svc *backup.Service, e backup.Entry, noConf bool) {
	if g.guardRunning(svc, "blocked_restore") {
		return
	}
	g.do(g.t("restore_preview"), restoreArgs(svc, e, noConf, "--dry-run"), func(plan string, err error) {
		if err != nil {
			return
		}
		g.out = "" // the plan is shown in the dialog, not twice
		check := widget.NewCheck(g.t("keep_conf"), nil)
		check.SetChecked(noConf)
		planLabel := widget.NewLabelWithStyle(strings.TrimRight(plan, "\n"), fyne.TextAlignLeading, fyne.TextStyle{Monospace: true})
		scroll := container.NewScroll(planLabel)
		scroll.SetMinSize(fyne.NewSize(720, 380))
		var bottom fyne.CanvasObject = check
		if _, _, supported := g.b.Running(svc.Inst.Exe); !supported {
			warn := widget.NewLabelWithStyle(g.t("cant_check_running"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
			warn.Wrapping = fyne.TextWrapWord
			bottom = container.NewVBox(warn, check)
		}
		content := container.NewBorder(widget.NewLabel(g.t("restore_ask", filepath.Base(e.Path))), bottom, nil, nil, scroll)
		d := dialog.NewCustomConfirm(g.t("restore"), g.t("restore_confirm"), g.t("cancel"), content, func(ok bool) {
			if !ok {
				return
			}
			if g.guardRunning(svc, "blocked_restore") {
				return
			}
			g.do(g.t("restore"), restoreArgs(svc, e, noConf, "--yes"), func(string, error) { g.loadStatus() })
		}, g.win)
		check.OnChanged = func(v bool) {
			d.Hide()
			g.restoreDialog(svc, e, v)
		}
		d.Show()
	})
}

func (g *GUI) deleteDialog(svc *backup.Service, e backup.Entry) {
	file := filepath.Base(e.Path)
	g.confirm(g.t("delete_title"), g.t("delete_ask", file), g.t("delete"), func() {
		// Resolve again by plain file name from List(): never a stale path.
		entries, err := svc.List()
		if err == nil {
			err = fmt.Errorf("no backup named %q", file)
			for _, x := range entries {
				if filepath.Base(x.Path) == file {
					err = os.Remove(x.Path)
					break
				}
			}
		}
		out := ""
		if err == nil {
			out = g.t("deleted", file)
		}
		g.setOutput(out, err)
		g.refresh()
	})
}

// confirm asks a yes/no question with translated buttons; yes runs onYes.
func (g *GUI) confirm(title, msg, yes string, onYes func()) {
	d := dialog.NewConfirm(title, msg, func(ok bool) {
		if ok {
			onYes()
		}
	}, g.win)
	d.SetConfirmText(yes)
	d.SetDismissText(g.t("cancel"))
	d.SetConfirmImportance(widget.DangerImportance)
	d.Show()
}

// ---- Settings --------------------------------------------------------

func (g *GUI) settingsPage() fyne.CanvasObject {
	cfg, err := g.b.LoadConfig()
	if err != nil {
		return widget.NewLabel(g.t("error_prefix") + err.Error())
	}
	bold := func(s string) *widget.Label {
		return widget.NewLabelWithStyle(s, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	}
	box := container.NewVBox(bold(g.t("registered_games")))
	if len(cfg.Installs) == 0 {
		box.Add(widget.NewLabel(g.t("no_games")))
	}
	for _, in := range cfg.Installs {
		in := in
		forget := widget.NewButtonWithIcon(g.t("forget"), theme.ContentRemoveIcon(), func() {
			g.confirm(g.t("forget"), g.t("forget_ask", in.Name), g.t("forget"), func() {
				g.do(g.t("forget"), []string{"forget", in.Name}, nil)
			})
		})
		box.Add(container.NewBorder(nil, nil, nil, forget,
			widget.NewLabel(fmt.Sprintf("%s  (%s %s)\n%s", in.Name, in.Flavor, dash(in.Version), in.Exe))))
	}

	box.Add(widget.NewSeparator())
	box.Add(bold(g.t("add_game")))
	box.Add(widget.NewLabel(g.t("add_game_hint")))
	path := widget.NewEntry()
	path.SetPlaceHolder(g.t("path_placeholder"))
	browse := widget.NewButtonWithIcon(g.t("browse"), theme.FolderOpenIcon(), func() {
		fd := dialog.NewFileOpen(func(r fyne.URIReadCloser, err error) {
			if err != nil || r == nil {
				return
			}
			path.SetText(r.URI().Path())
			_ = r.Close() // only the path was needed
		}, g.win)
		fd.Resize(g.win.Canvas().Size())
		fd.Show()
	})
	add := widget.NewButtonWithIcon(g.t("add"), theme.ContentAddIcon(), func() {
		if p := strings.TrimSpace(path.Text); p != "" {
			g.do(g.t("add_game"), []string{"add", p}, nil)
		}
	})
	detect := widget.NewButtonWithIcon(g.t("detect"), theme.SearchIcon(), func() { g.detect(cfg, strings.TrimSpace(path.Text)) })
	box.Add(container.NewBorder(nil, nil, nil, container.NewHBox(browse, detect, add), path))
	if g.searched {
		box.Add(widget.NewLabel(g.t("searched_in", strings.Join(g.locations, "\n"))))
		if len(g.candidates) == 0 {
			box.Add(widget.NewLabel(g.t("nothing_found")))
		}
		for _, c := range g.candidates {
			c := c
			switch {
			case c.Err != "":
				box.Add(widget.NewLabel(c.Exe + "\n    " + c.Err))
			case c.Registered != "":
				box.Add(widget.NewLabel(c.Exe + "\n    " + g.t("registered_as", c.Registered)))
			default:
				addC := widget.NewButtonWithIcon(g.t("add"), theme.ContentAddIcon(), func() {
					g.do(g.t("add_game"), []string{"add", c.Exe}, func(_ string, err error) {
						if err == nil {
							g.searched, g.candidates = false, nil
						}
					})
				})
				addC.Importance = widget.HighImportance
				box.Add(container.NewBorder(nil, nil, nil, addC,
					widget.NewLabel(fmt.Sprintf("%s\n    %s %s", c.Exe, c.Flavor, dash(c.Version)))))
			}
		}
	}

	box.Add(widget.NewSeparator())
	box.Add(bold(g.t("backups")))
	dir := widget.NewEntry()
	dir.SetText(cfg.BackupDir)
	dir.Disable() // fixed main folder; the copy folder is set in the new window / CLI
	dirBrowse := widget.NewButtonWithIcon(g.t("browse_folder"), theme.FolderOpenIcon(), func() {
		fd := dialog.NewFolderOpen(func(u fyne.ListableURI, err error) {
			if err == nil && u != nil {
				dir.SetText(u.Path())
			}
		}, g.win)
		fd.Resize(g.win.Canvas().Size())
		fd.Show()
	})
	dirBrowse.Disable()
	keep := widget.NewEntry()
	keep.SetText(strconv.Itoa(cfg.KeepManual))
	keepAuto := widget.NewEntry()
	keepAuto.SetText(strconv.Itoa(cfg.KeepAuto))
	form := widget.NewForm(
		widget.NewFormItem(g.t("backup_dir"), container.NewBorder(nil, nil, nil, dirBrowse, dir)),
		widget.NewFormItem(g.t("keep"), keep),
		widget.NewFormItem(g.t("keep_auto"), keepAuto),
	)
	save := widget.NewButtonWithIcon(g.t("save"), theme.DocumentSaveIcon(), func() {
		g.saveSettings(cfg, dir.Text, keep.Text, keepAuto.Text)
	})
	save.Importance = widget.HighImportance
	box.Add(form)
	box.Add(container.NewHBox(save))
	return container.NewVScroll(box)
}

// saveSettings runs `archivum config <key> <value>` for every changed field.
func (g *GUI) saveSettings(cfg *config.Config, dir, keep, keepAuto string) {
	var sets [][]string
	for _, k := range []struct{ key, val, cur string }{
		{"backup-dir", dir, cfg.BackupDir},
		{"keep", keep, strconv.Itoa(cfg.KeepManual)},
		{"keep-auto", keepAuto, strconv.Itoa(cfg.KeepAuto)},
	} {
		if v := strings.TrimSpace(k.val); v != "" && v != k.cur {
			sets = append(sets, []string{"config", k.key, v})
		}
	}
	if len(sets) == 0 {
		g.setOutput(g.t("nothing_changed"), nil)
		g.refresh()
		return
	}
	var outs []string
	var errs []error
	for _, args := range sets {
		out, err := g.b.Run(args...)
		outs = append(outs, strings.TrimRight(out, "\n"))
		if err != nil {
			errs = append(errs, err)
		}
	}
	err := errors.Join(errs...)
	g.setOutput(strings.Join(outs, "\n"), err)
	if err != nil {
		dialog.ShowError(err, g.win)
	}
	g.refresh()
}

// detect looks for game exes under path, the common install locations and
// the folders of the games already registered.
func (g *GUI) detect(cfg *config.Config, path string) {
	roots := gameinstall.CommonLocations()
	if path != "" {
		if st, err := os.Stat(path); err == nil && !st.IsDir() {
			path = filepath.Dir(path)
		}
		roots = append([]string{path}, roots...)
	}
	for _, in := range cfg.Installs {
		roots = append(roots, in.GameRoot())
	}
	g.searched, g.candidates, g.locations = true, nil, nil
	seen := map[string]bool{}
	for _, root := range roots {
		if !seen[root] {
			seen[root] = true
			g.locations = append(g.locations, root)
		}
		for _, exe := range gameinstall.FindExes(root) {
			if seen[exe] {
				continue
			}
			seen[exe] = true
			c := candidate{Exe: exe}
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
			g.candidates = append(g.candidates, c)
		}
	}
	g.refresh()
}

func dash(s string) string {
	if s == "" {
		return "-"
	}
	return s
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
