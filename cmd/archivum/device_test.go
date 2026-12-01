package main

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"shiva.ddns.net/aerona-bot/archivum/internal/config"
	"shiva.ddns.net/aerona-bot/archivum/internal/remote"
	"shiva.ddns.net/aerona-bot/archivum/internal/testutil"
)

// archivum device: a stable random id made once, name/comment editable,
// and every pushed backup carries the id (folder record here; the
// Cloudsync registry is covered in internal/cloudsync).
func TestDeviceCommand(t *testing.T) {
	shared := t.TempDir()
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("ARCHIVUM_CONFIG", cfgPath)
	cli(t, "config", "backup-dir", t.TempDir())
	cli(t, "add", testutil.Game(t))

	out := cli(t, "device")
	c, err := config.Load(cfgPath)
	if err != nil || c.Device == nil || !remote.ValidDevice(c.Device.ID) {
		t.Fatalf("no device saved: %+v %v", c.Device, err)
	}
	id := c.Device.ID
	if !strings.Contains(out, "ID:       "+id) {
		t.Fatalf("device output:\n%s", out)
	}
	if out := cli(t, "device", "set", "--name", "Gaming PC", "--comment", "living room"); !strings.Contains(out, "This PC: Gaming PC") || !strings.Contains(out, "Comment: living room") {
		t.Fatalf("device set:\n%s", out)
	}
	if err := run([]string{"device", "set", "--name", ""}, io.Discard, strings.NewReader("")); err == nil {
		t.Fatal("empty name accepted")
	}
	if err := run([]string{"device", "set"}, io.Discard, strings.NewReader("")); err == nil {
		t.Fatal("device set without flags accepted")
	}
	if err := run([]string{"device", "forget", strings.Repeat("a", 32)}, io.Discard, strings.NewReader("")); err == nil || !strings.Contains(err.Error(), "Cloudsync") {
		t.Fatalf("forget without cloud: %v", err)
	}
	if out := cli(t, "device"); !strings.Contains(out, "This PC:  Gaming PC") || !strings.Contains(out, id) {
		t.Fatalf("id changed or name lost:\n%s", out)
	}

	cli(t, "remote", "set", "folder", shared)
	cli(t, "backup")
	cli(t, "push")
	recs, _ := filepath.Glob(filepath.Join(shared, "*", "*"+remote.RecordSuffix))
	if len(recs) != 1 {
		t.Fatalf("records: %v", recs)
	}
	raw, err := os.ReadFile(recs[0])
	if err != nil {
		t.Fatal(err)
	}
	var r remote.Record
	if err := json.Unmarshal(raw, &r); err != nil || r.Device != id || r.Machine != "Gaming PC" {
		t.Fatalf("record = %+v, %v", r, err)
	}
}
