package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"shiva.ddns.net/aerona-bot/archivum/internal/cloudsync"
	"shiva.ddns.net/aerona-bot/archivum/internal/config"
)

// sessionPath is cloudsync.json next to archivum.json (0600, holds the
// session token and the data key, never the password).
func sessionPath() (string, error) {
	p, err := config.DefaultPath()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(p), "cloudsync.json"), nil
}

// readPassword reads one line from stdin. The CLI is for scripts and
// tests (the window has a password field); typed passwords would echo, so
// pipe it in: printf '%s\n' "$PW" | archivum cloud login alice
func (a *app) readPassword() (string, error) {
	line, err := bufio.NewReader(a.in).ReadString('\n')
	if err != nil && line == "" {
		return "", errors.New("no password on stdin (pipe it in, one line)")
	}
	pw := strings.TrimRight(line, "\r\n")
	if pw == "" {
		return "", errors.New("empty password")
	}
	return pw, nil
}

func (a *app) cloud(args []string) error {
	if len(args) == 0 {
		args = []string{"status"}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	path, err := sessionPath()
	if err != nil {
		return err
	}
	switch args[0] {
	case "signup", "login":
		return a.cloudSignIn(ctx, path, args[0] == "signup", args[1:])
	case "use":
		if len(args) != 1 {
			return errors.New("usage: archivum cloud use")
		}
		return a.cloudUse()
	case "logout":
		s, err := cloudsync.LoadSession(path)
		if err != nil {
			return err
		}
		c, err := cloudsync.NewClient(s.Server)
		if err != nil {
			return err
		}
		c.Token = s.Token
		serr := c.SignOut(ctx)
		if err := cloudsync.RemoveSession(path); err != nil {
			return err
		}
		if serr != nil && !cloudsync.IsCode(serr, "unauthorized") {
			a.printf("Signed out here; the server could not be told (%v).\n", serr)
			return nil
		}
		a.printf("Signed out of %s.\n", s.Server)
		return nil
	case "status", "devices":
		s, err := cloudsync.LoadSession(path)
		if errors.Is(err, cloudsync.ErrNoSession) && args[0] == "status" {
			a.println("Not signed in. archivum cloud signup|login <username> [--server URL]")
			return nil
		}
		if err != nil {
			return err
		}
		c, err := cloudsync.NewClient(s.Server)
		if err != nil {
			return err
		}
		c.Token = s.Token
		if args[0] == "devices" {
			return a.cloudDevices(ctx, c, args[1:])
		}
		a.printf("Server:   %s\nUser:     %s\nDevice:   %s (signed in %s)\n", s.Server, s.Username, s.DeviceID, s.Since.Local().Format("2006-01-02 15:04"))
		acc, err := c.Account(ctx)
		if err != nil {
			return err
		}
		a.printf("Storage:  %s of %s, %d backup(s)\n", humanBytes(acc.UsedBytes), humanBytes(acc.QuotaBytes), acc.Backups)
		return nil
	}
	return fmt.Errorf("unknown cloud command %q (signup, login, use, logout, status, devices)", args[0])
}

// renameCloudSession keeps the Cloudsync session name equal to this PC's
// name after `device set --name`. Not signed in = nothing to do; a server
// without the rename endpoint (before archivum-cloudsync 0.3.0) or any
// other failure is a note, not an error: the PC name is already saved and
// the next sign-in uses it.
func (a *app) renameCloudSession(name string) {
	path, err := sessionPath()
	if err != nil {
		return
	}
	s, err := cloudsync.LoadSession(path)
	if err != nil {
		return
	}
	c, err := cloudsync.NewClient(s.Server)
	if err != nil {
		return
	}
	c.Token = s.Token
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	switch err := c.RenameDevice(ctx, s.DeviceID, name); {
	case err == nil:
		a.println("Cloudsync session renamed too.")
	case cloudsync.IsCode(err, "not_found"):
		a.println("Note: this Cloudsync server can't rename sessions yet (needs archivum-cloudsync 0.3.0); the session keeps its old name until the next sign-in.")
	default:
		a.printf("Note: the Cloudsync session name was not changed (%v); the next sign-in uses the new name.\n", err)
	}
}

func (a *app) cloudSignIn(ctx context.Context, path string, signup bool, args []string) error {
	name := "login"
	if signup {
		name = "signup"
	}
	fs := flag.NewFlagSet("cloud "+name, flag.ContinueOnError)
	server := fs.String("server", cloudsync.DefaultServer, "server address")
	email := fs.String("email", "", "e-mail (signup, optional)")
	invite := fs.String("invite", "", "invite code (signup, when the server asks)")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return fmt.Errorf("usage: archivum cloud %s <username> [--server URL] (password on stdin)", name)
	}
	if s, err := cloudsync.LoadSession(path); err == nil {
		return fmt.Errorf("already signed in as %s on %s; run `archivum cloud logout` first", s.Username, s.Server)
	}
	c, err := cloudsync.NewClient(*server)
	if err != nil {
		return err
	}
	if _, err := c.Info(ctx); err != nil {
		return err
	}
	pw, err := a.readPassword()
	if err != nil {
		return err
	}
	// The session is named after this PC (archivum device), always: one
	// name per PC, changed in one place.
	d, changed, err := a.cfg.EnsureDevice()
	if err != nil {
		return err
	}
	if changed {
		if err := a.cfg.Save(); err != nil {
			return err
		}
	}
	var s *cloudsync.Session
	var recovery string
	if signup {
		s, recovery, err = c.SignUp(ctx, pos[0], pw, *email, *invite, d.Name)
	} else {
		s, err = c.SignIn(ctx, pos[0], pw, d.Name)
	}
	if err != nil {
		return err
	}
	if err := cloudsync.SaveSession(path, s); err != nil {
		return errors.Join(err, c.SignOut(ctx))
	}
	a.printf("Signed in to %s as %s (this PC: %s, session %s).\n", s.Server, s.Username, d.Name, s.DeviceID)
	if recovery != "" {
		a.printf("\nRECOVERY KEY (shown only now; write it down and keep it safe):\n\n  %s\n\n", recovery)
		a.println("Without it, a forgotten password means your cloud backups can't be decrypted by anyone.")
	}
	return a.cloudUse()
}

// cloudUse runs after every sign-in (and as `archivum cloud use`): the
// account becomes the sync remote (Marcus: signing in = Cloudsync is the
// sync target, no extra button) and the settings are synced once. Sync
// problems are warnings: the sign-in itself worked.
func (a *app) cloudUse() error {
	path, err := sessionPath()
	if err != nil {
		return err
	}
	s, err := cloudsync.LoadSession(path)
	if err != nil {
		return fmt.Errorf("%w: run `archivum cloud login <username>` first", err)
	}
	if a.cfg.Remote == nil || a.cfg.Remote.Type != "cloud" {
		if a.cfg.Remote != nil && a.cfg.Remote.Type == "folder" {
			a.printf("The synced folder %s is no longer the sync target (nothing there was deleted). "+
				"For a Drive/Syncthing copy use: archivum config copy-dir <path>\n", a.cfg.Remote.Path)
		}
		a.cfg.Remote = &config.Remote{Type: "cloud"}
		if err := a.cfg.Save(); err != nil {
			return err
		}
	}
	a.printf("Sync target: archivum-cloudsync %s as %s.\n", s.Server, s.Username)
	if err := a.settings([]string{"sync"}); err != nil {
		a.printf("warning: settings not synced: %v\n", err)
	}
	return nil
}

func (a *app) cloudDevices(ctx context.Context, c *cloudsync.Client, args []string) error {
	fs := flag.NewFlagSet("cloud devices", flag.ContinueOnError)
	remove := fs.String("remove", "", "sign this device id out")
	if _, err := parse(fs, args); err != nil {
		return err
	}
	if *remove != "" {
		if err := c.RemoveDevice(ctx, *remove); err != nil {
			return err
		}
		a.printf("Device %s signed out.\n", *remove)
		return nil
	}
	ds, err := c.Devices(ctx)
	if err != nil {
		return err
	}
	for _, d := range ds {
		cur := ""
		if d.Current {
			cur = "  (this PC)"
		}
		a.printf("%-24s %-20s last used %s%s\n", d.ID, d.Name, d.LastUsed.Local().Format("2006-01-02 15:04"), cur)
	}
	return nil
}
