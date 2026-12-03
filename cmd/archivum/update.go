package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"runtime"
	"time"

	"shiva.ddns.net/aerona-bot/archivum/internal/appupdate"
)

// updateClient is replaced by tests (fake server, fake platform).
var updateClient = func() *appupdate.Client {
	return &appupdate.Client{URL: appupdate.URL()}
}

// updateExe is the binary `update install` replaces (tests point it at a
// temp file).
var updateExe = os.Executable

// cleanupUpdate removes leftovers of an earlier in-app update (Windows
// <exe>.old, stale downloads) when the window starts. Best effort: a file
// still locked is simply tried again on the next start.
func cleanupUpdate() {
	if exe, err := updateExe(); err == nil {
		_ = appupdate.Cleanup(exe, runtime.GOOS, time.Now())
	}
}

// UpdateJSON is `archivum update --json` (read by the window).
type UpdateJSON struct {
	Current  string `json:"current"`
	Latest   string `json:"latest,omitempty"`
	Released string `json:"released,omitempty"`
	Newer    bool   `json:"newer"`
	DevBuild bool   `json:"dev_build"`
	CanApply bool   `json:"can_apply"` // a binary for this platform exists
	Error    string `json:"error,omitempty"`
}

// update: archivum update [check] [--json] | install
func (a *app) update(args []string) error {
	sub, jsonOut := "check", false
	for _, s := range args {
		switch s {
		case "check", "install":
			sub = s
		case "--json":
			jsonOut = true
		default:
			return fmt.Errorf("update: unknown argument %q (usage: archivum update [check] [--json] | install)", s)
		}
	}
	if sub == "install" && jsonOut {
		return errors.New("update: --json is only for check")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	c := updateClient()
	info, err := c.Check(ctx, version)
	if jsonOut {
		j := UpdateJSON{Current: version}
		if err != nil {
			j.Error = err.Error()
		} else {
			j.Latest, j.Released, j.Newer, j.DevBuild = info.Latest, info.Released, info.Newer, info.DevBuild
			j.CanApply = info.Newer && info.Asset != nil
		}
		b, merr := json.Marshal(j)
		if merr != nil {
			return merr
		}
		a.println(string(b))
		return nil
	}
	if err != nil {
		return err
	}
	a.printf("This version: %s\nLatest release: %s", version, info.Latest)
	if info.Released != "" {
		a.printf(" (%s)", info.Released)
	}
	a.println()
	switch {
	case info.DevBuild:
		a.println("This is a development build (from source): update it with git, not with `archivum update`.")
		if sub == "install" {
			return errors.New("update: development builds are not replaced")
		}
		return nil
	case !info.Newer:
		a.println("archivum is up to date.")
		return nil
	case info.Asset == nil:
		a.println("A new version exists, but there is no ready-made binary for this system.")
		if sub == "install" {
			return appupdate.ErrNoAsset
		}
		return nil
	case sub == "check":
		a.println("A new version is available: run `archivum update install`.")
		return nil
	}
	exe, err := updateExe()
	if err != nil {
		return err
	}
	a.printf("Downloading %s (%d bytes)...\n", info.Asset.Name, info.Asset.Size)
	if err := c.Install(ctx, info, exe); err != nil {
		return fmt.Errorf("update: %w", err)
	}
	a.printf("Updated to %s (size and SHA-256 checked). Restart archivum to use it.\n", info.Latest)
	return nil
}
