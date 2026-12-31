//go:build wails

package wui

import (
	"fmt"
	"io"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// noticeWidth is the notice window's width (its height follows the text).
const noticeWidth = 380

// noticeMargin keeps the notice off the screen edges / the taskbar.
const noticeMargin = 16

// noticeBG is each theme's page color, so the window doesn't flash
// another color before the page is drawn (the CSS has the real colors).
var noticeBG = map[string][3]uint8{
	"": {0x12, 0x13, 0x17}, "dark": {0x12, 0x13, 0x17}, "light": {0xf4, 0xf3, 0xf0},
	"classic": {0x12, 0x0e, 0x0a}, "retail": {0x0c, 0x13, 0x20}, "forever": {0x13, 0x0f, 0x22},
}

// RunNotice is `archivum --notice`: one notice window (NoticeShow as JSON
// on in), then "open" or "close" on out. Started by the tray app.
func RunNotice(in io.Reader, out io.Writer) error {
	p, err := readNotice(in)
	if err != nil {
		return fmt.Errorf("notice: %w", err)
	}
	svc := &NoticeService{show: p}
	bg, ok := noticeBG[p.Theme]
	if !ok {
		bg = noticeBG[""]
	}
	app := application.New(application.Options{
		Name:     "archivum",
		Icon:     AppIcon(),
		Services: []application.Service{application.NewService(svc)},
		Assets:   application.AssetOptions{Handler: application.BundledAssetFileServer(Assets())},
	})
	win := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             "notice",
		Title:            "archivum",
		Width:            noticeWidth,
		Height:           120,
		Frameless:        true,
		AlwaysOnTop:      true,
		DisableResize:    true,
		Hidden:           true,
		BackgroundColour: application.NewRGB(bg[0], bg[1], bg[2]),
		URL:              "/notice.html",
		Windows:          application.WindowsWindow{HiddenOnTaskbar: true},
	})
	shown := false
	svc.fit = func(h int) {
		application.InvokeAsync(func() {
			win.SetSize(noticeWidth, h)
			if s := app.Screen.GetPrimary(); s != nil {
				wa := s.WorkArea
				win.SetPosition(wa.X+wa.Width-noticeWidth-noticeMargin, wa.Y+wa.Height-h-noticeMargin)
			}
			if !shown {
				shown = true
				win.Show()
			}
		})
	}
	svc.done = func(answer string) {
		_, _ = fmt.Fprintln(out, answer)
		application.InvokeAsync(app.Quit)
	}
	// The page closes itself after p.Seconds (longer while the pointer is
	// over it); this is the backstop if the page never loads.
	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		time.AfterFunc(time.Duration(p.Seconds)*time.Second+time.Minute, func() { svc.Done("close") })
	})
	return app.Run()
}
