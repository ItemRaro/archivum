//go:build wails

package wui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"
)

// Run opens the window and blocks until the application quits. Only built
// with -tags wails (Wails v3: GTK 3 + WebKitGTK 4.1 with -tags gtk3 on
// Linux via cgo, WebView2 on Windows without cgo).
//
// archivum lives in the system tray: closing the window only hides it, the
// tray menu has Show and Quit, and a second launch shows the running
// window instead of starting another copy. b.Hidden starts with the window
// hidden (used by "start with the system").
//
// On Linux the tray and the single-instance lock need a D-Bus session bus.
// Without one (Wails would exit with status 1 and no message) archivum
// runs as a plain window: no tray, closing it quits, a warning says why.
func Run(b Backend) error {
	a := New(b)
	warn := b.Warn
	if warn == nil {
		warn = func(string) {}
	}
	tray := !noSessionBus()
	if !tray {
		warn("no D-Bus session bus: running without the system tray and the single-instance check; closing the window quits")
		b.Hidden = false // nothing would bring a hidden window back
	}
	var win *application.WebviewWindow
	// Desktop notifications (D-Bus org.freedesktop.Notifications on Linux,
	// toasts on Windows) for what the timer did while the window is hidden.
	notes := notifications.New()
	show := func() {
		if win != nil {
			win.Show()
			win.Focus()
		}
	}
	services := []application.Service{application.NewService(a)}
	if tray {
		// Without a session bus the notifications service fails to start,
		// and Wails treats a failed service as fatal (exit 1).
		services = append(services, application.NewService(notes))
	}
	opts := application.Options{
		Name:         "archivum",
		Description:  "World of Warcraft addon and settings manager",
		Icon:         AppIcon(),
		Services:     services,
		Assets:       application.AssetOptions{Handler: application.BundledAssetFileServer(Assets())},
		ErrorHandler: func(err error) { warn(err.Error()) },
	}
	if tray {
		opts.SingleInstance = &application.SingleInstanceOptions{
			UniqueID: "br.com.occuria.archivum",
			OnSecondInstanceLaunch: func(d application.SecondInstanceData) {
				// A curseforge:// link opened while archivum runs comes in
				// as the second launch's --open-uri argument.
				for i := 0; i+1 < len(d.Args); i++ {
					if d.Args[i] == "--open-uri" {
						a.receiveURI(d.Args[i+1])
					}
				}
				show()
			},
		}
	}
	app := application.New(opts)
	host := &v3Host{app: app, relabel: func() {}, notes: notes, bus: tray, show: show}
	// archivum's own notices (they need no D-Bus); the system notification
	// when one fails
	host.own = a.newNoticer(func(n Notice) { _ = host.system(n) })
	a.host = host
	// The timer (package autosync) runs as long as the app does. It starts
	// once the app has started: before that the services (notifications'
	// D-Bus connection) aren't up, and a first-poll notification panicked
	// inside Wails' notifier.
	a.sched = a.newScheduler()
	ctx, stop := context.WithCancel(context.Background())
	app.OnShutdown(func() {
		stop()
		// Settings go to the Cloudsync account on every app exit.
		if err := a.pushSettingsOnExit(); err != nil {
			warn("settings not saved to the Cloudsync account: " + err.Error())
		}
	})
	var startOnce sync.Once
	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		startOnce.Do(func() {
			host.ready.Store(true)
			go a.sched.Run(ctx)
		})
	})
	win = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             "main",
		Title:            "archivum " + b.Version,
		Width:            1040,
		Height:           720,
		MinWidth:         760,
		MinHeight:        520,
		Hidden:           b.Hidden,
		BackgroundColour: application.NewRGB(0x14, 0x17, 0x1f),
		URL:              "/",
	})
	if !tray {
		// Without a tray the last window closing ends the app (Wails default).
		return app.Run()
	}
	// Closing the window keeps archivum running in the tray.
	win.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		win.Hide()
		e.Cancel()
	})

	st := app.SystemTray.New()
	// Without a label Wails names the Linux tray item "Wails" (its
	// StatusNotifierItem Title/Id and the tooltip's first line).
	st.SetLabel("archivum")
	st.SetIcon(TrayIcon())
	st.SetTooltip(trayTooltip(a))
	menu := app.NewMenu()
	showItem := menu.Add(a.t("tray_show")).OnClick(func(*application.Context) { show() })
	checkItem := menu.Add(a.t("tray_check")).OnClick(func(*application.Context) { a.CheckNow() })
	pauseItem := menu.AddCheckbox(a.t("tray_pause"), a.AutoSync().Paused)
	pauseItem.OnClick(func(*application.Context) { a.SetSyncPaused(pauseItem.Checked()) })
	menu.AddSeparator()
	quitItem := menu.Add(a.t("tray_quit")).OnClick(func(*application.Context) { app.Quit() })
	st.SetMenu(menu)
	st.OnClick(show)
	// The tray menu follows the language switch (SetLang -> LangChanged)
	// and the pause state set from Settings (SetSyncPaused -> LangChanged).
	host.relabel = func() {
		st.SetTooltip(trayTooltip(a))
		showItem.SetLabel(a.t("tray_show"))
		checkItem.SetLabel(a.t("tray_check"))
		pauseItem.SetLabel(a.t("tray_pause"))
		pauseItem.SetChecked(a.AutoSync().Paused)
		quitItem.SetLabel(a.t("tray_quit"))
		menu.Update()
	}
	return app.Run()
}

// autostartID names the login entry (archivum.desktop / Run value "archivum").
const autostartID = "archivum"

// pushSettingsOnExit saves the settings to the Cloudsync account when the
// app quits (Marcus: settings sync on sign-in and on every app exit). Only
// with the cloud remote; errors are returned for the log, never shown.
func (a *App) pushSettingsOnExit() error {
	cfg, err := a.b.LoadConfig()
	if err != nil || cfg.Remote == nil || cfg.Remote.Type != "cloud" {
		return err
	}
	if len(cfg.Installs) == 0 {
		return nil // fresh install: may still become one of the account's PCs
	}
	_, err = a.b.Run("settings", "push")
	return err
}

// v3Host is the Host on top of a Wails v3 application.
type v3Host struct {
	app     *application.App
	relabel func()
	notes   *notifications.NotificationService
	bus     bool        // Linux notifications need the session bus
	ready   atomic.Bool // the app (and its services) has started
	show    func()      // shows the main window
	own     *noticer    // archivum's own notices (nil = system ones only)
}

func (h *v3Host) LangChanged() { h.relabel() }

// Quit closes the app a moment later: the bound call that asked for it
// (RestartApp) still returns to the page first.
func (h *v3Host) Quit() {
	time.AfterFunc(300*time.Millisecond, h.app.Quit)
}

// Notify shows archivum's own notice, or the system notification when
// the user picked those or the own one isn't possible here.
func (h *v3Host) Notify(n Notice) error {
	if !n.System && h.own != nil && h.ready.Load() {
		if err := h.own.show(n); err == nil {
			return nil
		}
	}
	return h.system(n)
}

// ShowWindow brings the main window up.
func (h *v3Host) ShowWindow() {
	if h.show != nil {
		application.InvokeAsync(h.show)
	}
}

// system shows a system notification (D-Bus / Windows toast).
func (h *v3Host) system(n Notice) (err error) {
	title, body := n.Title, n.Body
	if !h.bus || !h.ready.Load() {
		return errors.New("notifications not available")
	}
	// The caller falls back to stderr; a notifier bug must not take the
	// tray app down with it.
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("notification failed: %v", r)
		}
	}()
	return h.notes.SendNotification(notifications.NotificationOptions{
		ID: "archivum-" + strconv.FormatInt(time.Now().UnixNano(), 36), Title: title, Body: body})
}

func (h *v3Host) Autostart() (bool, string, error) {
	st, err := h.app.Autostart.Status()
	return st.Enabled, st.Path, err
}

func (h *v3Host) SetAutostart(on bool) error {
	if !on {
		return h.app.Autostart.Disable()
	}
	// Started at login = hidden in the tray, not a window in the face.
	return h.app.Autostart.EnableWithOptions(application.AutostartOptions{
		Identifier: autostartID, Arguments: []string{"--tray"}})
}

func (h *v3Host) OpenURL(u string) error { return h.app.Browser.OpenURL(u) }

func (h *v3Host) OpenFile(title, pattern string) (string, error) {
	return h.app.Dialog.OpenFile().SetTitle(title).AddFilter(pattern, pattern).
		CanChooseFiles(true).PromptForSingleSelection()
}

func (h *v3Host) OpenDir(title string) (string, error) {
	return h.app.Dialog.OpenFile().SetTitle(title).CanChooseFiles(false).
		CanChooseDirectories(true).CanCreateDirectories(true).PromptForSingleSelection()
}

func (h *v3Host) SaveFile(title, name string) (string, error) {
	dir, _ := os.UserHomeDir() // not the cwd (run.sh = the source tree)
	return h.app.Dialog.SaveFileWithOptions(&application.SaveFileDialogOptions{
		Title: title, Filename: name, Directory: dir, CanCreateDirectories: true,
	}).PromptForSingleSelection()
}

// trayTooltip is the tray icon's hover text. On Linux the host shows the
// label ("archivum") as the title and this as the line below it; on
// Windows the tooltip is the only text, so it carries the name.
func trayTooltip(a *App) string {
	if runtime.GOOS == "linux" {
		return a.t("tray_tooltip")
	}
	return "archivum - " + a.t("tray_tooltip")
}
