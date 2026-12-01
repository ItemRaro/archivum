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
	a.host = v3Host{app}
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
	menu.Add(a.t("tray_show")).OnClick(func(*application.Context) { show() })
	menu.AddSeparator()
	menu.Add(a.t("tray_quit")).OnClick(func(*application.Context) { app.Quit() })
	tray.SetMenu(menu)
	tray.OnClick(show)
	return app.Run()
}

// v3Host is the Host on top of a Wails v3 application.
type v3Host struct{ app *application.App }

func (h v3Host) OpenURL(u string) error { return h.app.Browser.OpenURL(u) }

func (h v3Host) OpenFile(title, pattern string) (string, error) {
	return h.app.Dialog.OpenFile().SetTitle(title).AddFilter(pattern, pattern).
		CanChooseFiles(true).PromptForSingleSelection()
}

func (h v3Host) OpenDir(title string) (string, error) {
	return h.app.Dialog.OpenFile().SetTitle(title).CanChooseFiles(false).
		CanChooseDirectories(true).CanCreateDirectories(true).PromptForSingleSelection()
}
