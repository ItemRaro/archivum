package config

import (
	"path/filepath"
	"strings"
	"testing"

	"shiva.ddns.net/aerona-bot/archivum/internal/gameinstall"
)

func TestLoadDefaultsSaveAndFind(t *testing.T) {
	p := filepath.Join(t.TempDir(), "sub", "config.json")
	c, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if c.KeepManual != DefaultKeepManual || c.KeepAuto != DefaultKeepAuto || c.BackupDir == "" {
		t.Fatalf("defaults: %+v", c)
	}
	if _, err := c.Find(""); err == nil || !strings.Contains(err.Error(), "archivum add") {
		t.Fatalf("empty config should point at `archivum add`: %v", err)
	}

	c.Upsert(gameinstall.Install{Name: "forever", Flavor: "forever", Exe: "/x/_forever_/Wow.exe"})
	if err := c.Save(); err != nil {
		t.Fatal(err)
	}
	c2, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if in, err := c2.Find(""); err != nil || in.Name != "forever" {
		t.Fatalf("single install should be the default: %+v %v", in, err)
	}

	c2.Upsert(gameinstall.Install{Name: "retail", Flavor: "retail"})
	if _, err := c2.Find(""); err == nil {
		t.Fatal("two installs and no name must be an error")
	}
	if in, err := c2.Find("RETAIL"); err != nil || in.Name != "retail" {
		t.Fatalf("case-insensitive lookup: %v", err)
	}
	if !c2.Remove("retail") || c2.Remove("retail") {
		t.Fatal("remove")
	}
}

func TestDevice(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.json")
	c, _ := Load(p)
	d, changed, err := c.EnsureDevice()
	if err != nil || !changed || len(d.ID) != 32 || d.Name == "" {
		t.Fatalf("EnsureDevice = %+v %v %v", d, changed, err)
	}
	if err := c.Save(); err != nil {
		t.Fatal(err)
	}
	c2, _ := Load(p)
	d2, changed, _ := c2.EnsureDevice()
	if changed || d2 != d {
		t.Fatalf("id not stable across loads: %+v vs %+v", d2, d)
	}
	name, comment := "  Gaming PC ", "living room"
	if err := c2.SetDevice(&name, &comment); err != nil || c2.Device.Name != "Gaming PC" || c2.Device.Comment != "living room" || c2.Device.ID != d.ID {
		t.Fatalf("SetDevice: %+v %v", c2.Device, err)
	}
	for _, bad := range []string{"", "a\nb", strings.Repeat("x", MaxDeviceName+1)} {
		if err := c2.SetDevice(&bad, nil); err == nil {
			t.Fatalf("bad name %q accepted", bad)
		}
	}
	long := strings.Repeat("é", MaxDeviceComment+1)
	if err := c2.SetDevice(nil, &long); err == nil {
		t.Fatal("long comment accepted")
	}
	// A broken id is replaced; name and comment are kept.
	c2.Device.ID = "../nope"
	d3, changed, _ := c2.EnsureDevice()
	if !changed || d3.ID == d.ID || d3.Name != "Gaming PC" || d3.Comment != "living room" {
		t.Fatalf("broken id: %+v", d3)
	}
}
