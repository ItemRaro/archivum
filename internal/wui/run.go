package wui

import (
	"context"
	"embed"
	"io/fs"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed frontend
var frontend embed.FS

// Assets are the embedded page files (index.html at the root).
func Assets() fs.FS {
	sub, err := fs.Sub(frontend, "frontend")
	if err != nil {
		panic(err) // the embed pattern guarantees the directory
	}
	return sub
}

// Run opens the window and blocks until it is closed. The binary must be
// built with the Wails tags (desktop,production; webkit2_41 on Linux),
// otherwise Wails returns an error explaining that.
func Run(b Backend) error {
	a := New(b)
	return wails.Run(&options.App{
		Title:            "archivum " + b.Version,
		Width:            1040,
		Height:           720,
		MinWidth:         760,
		MinHeight:        520,
		BackgroundColour: &options.RGBA{R: 0x14, G: 0x17, B: 0x1f, A: 0xff},
		AssetServer:      &assetserver.Options{Assets: Assets()},
		OnStartup:        a.startup,
		Bind:             []any{a},
	})
}

func openURL(ctx context.Context, u string) { runtime.BrowserOpenURL(ctx, u) }

func openFile(ctx context.Context, title string) (string, error) {
	return runtime.OpenFileDialog(ctx, runtime.OpenDialogOptions{Title: title,
		Filters: []runtime.FileFilter{{DisplayName: "Wow*.exe", Pattern: "*.exe"}}})
}

func openZip(ctx context.Context, title string) (string, error) {
	return runtime.OpenFileDialog(ctx, runtime.OpenDialogOptions{Title: title,
		Filters: []runtime.FileFilter{{DisplayName: "*.zip", Pattern: "*.zip"}}})
}

func openDir(ctx context.Context, title string) (string, error) {
	return runtime.OpenDirectoryDialog(ctx, runtime.OpenDialogOptions{Title: title, CanCreateDirectories: true})
}
