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
