package wui

import (
	"embed"
	"io/fs"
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
