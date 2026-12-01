package main

import (
	"context"
	"errors"
	"flag"
	"strconv"
	"strings"

	"shiva.ddns.net/aerona-bot/archivum/internal/cloudsync"
	"shiva.ddns.net/aerona-bot/archivum/internal/remote"
)

// device shows or changes this install's sync identity (config Device):
//
//	archivum device                      this PC + (cloud) the account's PCs
//	archivum device set [--name N] [--comment C]
//	archivum device forget <id>          drop a PC from the account's list
//
// With a Cloudsync remote, set also updates the encrypted device list so
// other PCs see the new name/comment right away.
func (a *app) device(args []string) error {
	if len(args) == 0 || args[0] == "show" {
		return a.deviceShow()
	}
	switch args[0] {
	case "set":
		fs := flag.NewFlagSet("device set", flag.ContinueOnError)
		name := fs.String("name", "", "device name")
		comment := fs.String("comment", "", "free comment")
		pos, err := parse(fs, args[1:])
		if err != nil {
			return err
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if len(pos) > 0 || (!set["name"] && !set["comment"]) {
			return errors.New("usage: archivum device set [--name NAME] [--comment TEXT]")
		}
		var np, cp *string
		if set["name"] {
			np = name
		}
		if set["comment"] {
			cp = comment
		}
		if err := a.cfg.SetDevice(np, cp); err != nil {
			return err
		}
		if err := a.cfg.Save(); err != nil {
			return err
		}
		d := *a.cfg.Device
		a.printf("This PC: %s\n", d.Name)
		if d.Comment != "" {
			a.printf("Comment: %s\n", d.Comment)
		}
		if cb := a.cloudBackend(); cb != nil {
			from := remote.Origin{Device: d.ID, Machine: d.Name, Comment: d.Comment}
			if err := cb.RegisterDevice(context.Background(), from); err != nil {
				return err
			}
			a.println("Updated in the Cloudsync account.")
		}
		return nil
	case "forget":
		if len(args) != 2 || !remote.ValidDevice(args[1]) {
			return errors.New("usage: archivum device forget <device id>")
		}
		if a.cfg.Device != nil && a.cfg.Device.ID == args[1] {
			return errors.New("that is this PC; it would come back with the next upload")
		}
		cb := a.cloudBackend()
		if cb == nil {
			return errors.New("the device list lives in the Cloudsync account: set it as remote first (archivum remote set cloud)")
		}
		if err := cb.ForgetDevice(context.Background(), args[1]); err != nil {
			return err
		}
		a.println("Removed from the account's device list (its backups stay).")
		return nil
	}
	return errors.New("usage: archivum device [show | set [--name N] [--comment C] | forget <id>]")
}

// cloudBackend returns the Cloudsync backend when it is the remote.
func (a *app) cloudBackend() *cloudsync.Backend {
	if a.cfg.Remote == nil || a.cfg.Remote.Type != "cloud" {
		return nil
	}
	b, err := a.backend()
	if err != nil {
		return nil
	}
	cb, _ := b.(*cloudsync.Backend)
	return cb
}

func (a *app) deviceShow() error {
	from, err := a.origin()
	if err != nil {
		return err
	}
	a.printf("This PC:  %s\nID:       %s\n", from.Machine, from.Device)
	if from.Comment != "" {
		a.printf("Comment:  %s\n", from.Comment)
	}
	if a.cfg.Remote == nil || a.cfg.Remote.Type != "cloud" {
		return nil
	}
	cb := a.cloudBackend()
	if cb == nil {
		_, err := a.backend() // the reason (not signed in, ...)
		return err
	}
	ctx := context.Background()
	devs, err := cb.Devices(ctx)
	if err != nil {
		return err
	}
	count := map[string]int{}
	for _, inst := range a.cfg.Installs {
		objs, err := cb.List(ctx, inst.Flavor)
		if err != nil {
			return err
		}
		for _, o := range objs {
			count[o.Device]++
		}
	}
	a.printf("\nPCs in the Cloudsync account: %d\n", len(devs))
	t := table{{"NAME", "ID", "LAST SEEN", "BACKUPS", "COMMENT"}}
	for _, d := range devs {
		name := d.Name
		if d.ID == from.Device {
			name += " (this PC)"
		}
		t = append(t, []string{name, d.ID, d.Seen.Local().Format("2006-01-02 15:04"),
			strconv.Itoa(count[d.ID]), dash(strings.TrimSpace(d.Comment))})
	}
	if n := count[""]; n > 0 {
		t = append(t, []string{"(before device ids)", "-", "-", strconv.Itoa(n), "-"})
	}
	a.printTable(t)
	return nil
}
