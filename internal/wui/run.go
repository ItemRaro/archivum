//go:build wails

package wui

import (
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// Run opens the window and blocks until the application quits. Only built
// with -tags wails (Wails v3: GTK 3 + WebKitGTK 4.1 with -tags gtk3 on
// Linux via cgo, WebView2 on Windows without cgo).
//
// archivum lives in the system tray: closing the window only hides it, the
// tray menu has Show and Quit, and a second launch shows the running
// window instead of starting another copy. b.Hidden starts with the window
// hidden (used by "start with the system").
func Run(b Backend) error {
	a := New(b)
	var win *application.WebviewWindow
	show := func() {
		if win != nil {
			win.Show()
			win.Focus()
		}
	}
	app := application.New(application.Options{
		Name:        "archivum",
		Description: "World of Warcraft addon and settings manager",
		Icon:        TrayIcon(256),
		Services:    []application.Service{application.NewService(a)},
		Assets:      application.AssetOptions{Handler: application.BundledAssetFileServer(Assets())},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID:               "br.com.occuria.archivum",
			OnSecondInstanceLaunch: func(application.SecondInstanceData) { show() },
		},
	})
	a.host = &v3Host{app: app, relabel: func() {}}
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
	// Closing the window keeps archivum running in the tray.
	win.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		win.Hide()
		e.Cancel()
	})

	tray := app.SystemTray.New()
	tray.SetIcon(TrayIcon(64))
	tray.SetTooltip("archivum")
	menu := app.NewMenu()
	showItem := menu.Add(a.t("tray_show")).OnClick(func(*application.Context) { show() })
	menu.AddSeparator()
	quitItem := menu.Add(a.t("tray_quit")).OnClick(func(*application.Context) { app.Quit() })
	tray.SetMenu(menu)
	tray.OnClick(show)
	// The tray menu follows the language switch (SetLang -> LangChanged).
	a.host.(*v3Host).relabel = func() {
		showItem.SetLabel(a.t("tray_show"))
		quitItem.SetLabel(a.t("tray_quit"))
		menu.Update()
	}
	return app.Run()
}

// autostartID names the login entry (archivum.desktop / Run value "archivum").
const autostartID = "archivum"

// v3Host is the Host on top of a Wails v3 application.
type v3Host struct {
	app     *application.App
	relabel func()
}

func (h *v3Host) LangChanged() { h.relabel() }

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
