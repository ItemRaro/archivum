//go:build !wails

package main

import (
	"fmt"
	"os"
)

// runGUI in a build without the window (no `wails` tag: tests, `go build`,
// `go vet`). The real binary comes from ./build.sh, which builds with
// -tags wails,production (plus gtk3 on Linux). The CLI subcommands work
// the same in both builds.
func runNotice() {
	fmt.Fprintln(os.Stderr, "archivum: this build has no window")
	os.Exit(2)
}

func runGUI(hidden bool, uri string) {
	_, _ = hidden, uri
	fmt.Fprintln(os.Stderr, "archivum: this build has no window (build it with ./build.sh);"+
		" the CLI works: archivum help")
	os.Exit(2)
}
