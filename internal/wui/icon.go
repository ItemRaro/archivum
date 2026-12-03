package wui

import "io/fs"

// The app icon is the archivum logo (frontend/img/logo.svg: a grimoire
// with a stylized "A" inside the gold portrait ring). Tray and window want raster
// bytes, so two PNGs rendered from logo.svg ship next to it
// (frontend/img/icon-64.png, icon-256.png; re-render them with
// scripts/render-icons.sh when the logo changes).

// TrayIcon is the 64 x 64 PNG for the system tray.
func TrayIcon() []byte { return iconPNG("img/icon-64.png") }

// AppIcon is the 256 x 256 PNG for the window and the task bar.
func AppIcon() []byte { return iconPNG("img/icon-256.png") }

func iconPNG(name string) []byte {
	b, err := fs.ReadFile(Assets(), name)
	if err != nil {
		panic(err) // embedded at build time: missing = broken build
	}
	return b
}
