package main

import (
	"path/filepath"
	"strings"
	"testing"

	"shiva.ddns.net/aerona-bot/archivum/internal/cloudsynctest"
	"shiva.ddns.net/aerona-bot/archivum/internal/remote"
	"shiva.ddns.net/aerona-bot/archivum/internal/wui"
)

// TestWailsDevices drives Settings > This PC: name/comment edits, and the
// account's PC list once Cloudsync is the remote (fake server).
func TestWailsDevices(t *testing.T) {
	t.Setenv("ARCHIVUM_CONFIG", filepath.Join(t.TempDir(), "archivum.json"))
	f := cloudsynctest.New()
	defer f.Close()
	a := wui.New(wui.Backend{Run: cliRun, LoadConfig: loadConfig, SessionPath: sessionPath, Version: "test",
		Running: func(string) (bool, int, bool) { return false, 0, true }})

	d := a.Devices()
	if d.Err != "" || d.Cloud || !remote.ValidDevice(d.This.ID) || d.This.Name == "" || !d.This.Current {
		t.Fatalf("first look: %+v", d)
	}
	id := d.This.ID
	if r := a.SetDevice("", "x"); r.Err == "" {
		t.Fatal("empty name accepted")
	}
	if r := a.SetDevice("raid-pc", "notebook\x07"); r.Err == "" {
		t.Fatal("control character in the comment accepted")
	}
	if r := a.SetDevice("raid-pc", "notebook, raids only"); r.Err != "" {
		t.Fatalf("set: %+v", r)
	}
	d = a.Devices()
	if d.This.ID != id || d.This.Name != "raid-pc" || d.This.Comment != "notebook, raids only" {
		t.Fatalf("after set: %+v", d.This)
	}

	// Cloudsync as the remote: this PC shows up in the account's list.
	if r := a.CloudSignIn(f.URL, "alice", "pw-one-two", true, "", "good-invite"); r.Err != "" {
		t.Fatalf("signup: %+v", r)
	}
	// The session is named after this PC, not a separate sign-in name.
	if devs, err := a.CloudDevices(); err != nil || len(devs) != 1 || devs[0].Name != "raid-pc" {
		t.Fatalf("session name: %+v %v", devs, err)
	}
	if st, err := a.CloudStatus(); err != nil || st.Device != "raid-pc" {
		t.Fatalf("status device: %+v %v", st, err)
	}
	if out, err := cliRun("remote", "set", "cloud"); err != nil {
		t.Fatalf("remote set cloud: %q %v", out, err)
	}
	// Renaming the PC renames the session too (one name per PC).
	if r := a.SetDevice("shar", "notebook, raids only"); r.Err != "" || !strings.Contains(r.Out, "session renamed") {
		t.Fatalf("rename with session: %+v", r)
	}
	if devs, err := a.CloudDevices(); err != nil || len(devs) != 1 || devs[0].Name != "shar" {
		t.Fatalf("session after PC rename: %+v %v", devs, err)
	}
	// A server without the rename endpoint: the PC name still changes,
	// the session keeps its name, and the user is told why.
	f.NoRename = true
	if r := a.SetDevice("raid-pc", "notebook, raids only"); r.Err != "" || !strings.Contains(r.Out, "can't rename sessions yet") {
		t.Fatalf("rename on an old server: %+v", r)
	}
	if devs, err := a.CloudDevices(); err != nil || len(devs) != 1 || devs[0].Name != "shar" || a.Devices().This.Name != "raid-pc" {
		t.Fatalf("old server: %+v %v", devs, err)
	}
	f.NoRename = false
	// Only the comment changed: no session call, no note.
	if r := a.SetDevice("raid-pc", "only raids"); r.Err != "" || !strings.Contains(r.Out, "Cloudsync") || strings.Contains(r.Out, "session") {
		t.Fatalf("set with cloud: %+v", r)
	}
	d = a.Devices()
	if !d.Cloud || d.CloudErr != "" || len(d.Devices) != 1 {
		t.Fatalf("cloud list: %+v", d)
	}
	if p := d.Devices[0]; p.ID != id || !p.Current || p.Comment != "only raids" || p.Seen == "" {
		t.Fatalf("this PC in the account: %+v", p)
	}
	if r := a.ForgetDevice(id); r.Err == "" {
		t.Fatal("forgetting this PC accepted")
	}
	if r := a.ForgetDevice("../x"); r.Err == "" {
		t.Fatal("bad id accepted")
	}
	// Settings round trip: push, change the language here, pull it back.
	if r := a.SetLang("pt-BR"); r.Err != "" {
		t.Fatal(r.Err)
	}
	if r := a.SettingsPush(); r.Err != "" || !strings.Contains(r.Out, "Saved to the Cloudsync account") {
		t.Fatalf("push: %+v", r)
	}
	if r := a.SetLang("en"); r.Err != "" {
		t.Fatal(r.Err)
	}
	if r := a.SettingsPull(""); r.Err != "" || a.Init().Lang != "pt-BR" {
		t.Fatalf("pull: %+v lang %s", r, a.Init().Lang)
	}
	if r := a.SettingsPull("../x"); r.Err == "" {
		t.Fatal("bad --as accepted")
	}

	// Signed out: this PC is still shown and editable, the list says why.
	if r := a.CloudSignOut(); r.Err != "" {
		t.Fatalf("sign out: %+v", r)
	}
	d = a.Devices()
	if d.Err != "" || !d.Cloud || d.CloudErr == "" || len(d.Devices) != 0 || d.This.ID != id {
		t.Fatalf("signed out: %+v", d)
	}
}
