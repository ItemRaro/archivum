package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"strconv"
	"strings"
	"time"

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
	if args[0] == "--json" && len(args) == 1 {
		return a.deviceJSON()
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
		old := ""
		if a.cfg.Device != nil {
			old = a.cfg.Device.Name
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
		if d.Name != old {
			a.renameCloudSession(d.Name)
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
	return errors.New("usage: archivum device [show | --json | set [--name N] [--comment C] | forget <id>]")
}

// DeviceList is `archivum device --json`: this PC and, with a Cloudsync
// remote, the account's PCs. CloudErr carries why the account list could
// not be read (offline, signed out) instead of failing the command, so
// the window can still show and edit this PC.
type DeviceList struct {
	This     DeviceEntry   `json:"this"`
	Cloud    bool          `json:"cloud"`
	CloudErr string        `json:"cloudErr,omitempty"`
	Devices  []DeviceEntry `json:"devices"`
	Legacy   int           `json:"legacy"` // backups uploaded before device ids
}

// DeviceEntry is one PC of the account (or this PC).
type DeviceEntry struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Comment string `json:"comment"`
	Seen    string `json:"seen,omitempty"` // RFC 3339
	Backups int    `json:"backups"`
	Current bool   `json:"current"`
}

func (a *app) deviceJSON() error {
	from, err := a.origin()
	if err != nil {
		return err
	}
	out := DeviceList{
		This:    DeviceEntry{ID: from.Device, Name: from.Machine, Comment: from.Comment, Current: true},
		Cloud:   a.cfg.Remote != nil && a.cfg.Remote.Type == "cloud",
		Devices: []DeviceEntry{},
	}
	if out.Cloud {
		if err := a.deviceCloud(&out); err != nil {
			out.CloudErr = err.Error()
			out.Devices, out.Legacy = []DeviceEntry{}, 0
		}
	}
	b, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return err
	}
	a.println(string(b))
	return nil
}

func (a *app) deviceCloud(out *DeviceList) error {
	b, err := a.backend()
	if err != nil {
		return err
	}
	cb, ok := b.(*cloudsync.Backend)
	if !ok {
		return errors.New("the remote is not Cloudsync")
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
	for _, d := range devs {
		out.Devices = append(out.Devices, DeviceEntry{ID: d.ID, Name: d.Name, Comment: d.Comment,
			Seen: d.Seen.UTC().Format(time.RFC3339), Backups: count[d.ID], Current: d.ID == out.This.ID})
	}
	out.Legacy = count[""]
	return nil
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
