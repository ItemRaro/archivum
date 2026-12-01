//go:build wails

package wui

import (
	"github.com/wailsapp/wails/v3/pkg/application"
)

// Run opens the window and blocks until the application quits. Only built
// with -tags wails (Wails v3: GTK 4 + WebKitGTK 6.0 on Linux via cgo,
// WebView2 on Windows without cgo).
func Run(b Backend) error {
	a := New(b)
	app := application.New(application.Options{
		Name:        "archivum",
		Description: "World of Warcraft addon and settings manager",
		Services:    []application.Service{application.NewService(a)},
		Assets:      application.AssetOptions{Handler: application.BundledAssetFileServer(Assets())},
	})
	a.host = v3Host{app}
	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             "main",
		Title:            "archivum " + b.Version,
		Width:            1040,
		Height:           720,
		MinWidth:         760,
		MinHeight:        520,
		BackgroundColour: application.NewRGB(0x14, 0x17, 0x1f),
		URL:              "/",
	})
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
