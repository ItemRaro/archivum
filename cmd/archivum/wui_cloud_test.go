package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"shiva.ddns.net/aerona-bot/archivum/internal/cloudsync"
	"shiva.ddns.net/aerona-bot/archivum/internal/cloudsynctest"
	"shiva.ddns.net/aerona-bot/archivum/internal/wui"
)

// TestWailsCloud drives Settings > Cloudsync against the fake server, and
// the CLI against the same session file.
func TestWailsCloud(t *testing.T) {
	t.Setenv("ARCHIVUM_CONFIG", filepath.Join(t.TempDir(), "archivum.json"))
	f := cloudsynctest.New()
	defer f.Close()
	a := wui.New(wui.Backend{Run: cliRun, LoadConfig: loadConfig, SessionPath: sessionPath, Version: "test",
		Running: func(string) (bool, int, bool) { return false, 0, true }})

	st, err := a.CloudStatus()
	if err != nil || st.SignedIn || st.DefaultServer != cloudsync.DefaultServer || st.Device == "" {
		t.Fatalf("status signed out: %+v %v", st, err)
	}
	if r := a.CloudSignIn(f.URL, "alice", "pw-one-two", "pc1", true, "", "nope"); !strings.Contains(r.Err, "invite") {
		t.Fatalf("signup without a good invite: %+v", r)
	}
	if r := a.CloudSignIn(f.URL, "alice", "", "pc1", true, "", "good-invite"); r.Err == "" {
		t.Fatal("empty password accepted")
	}
	r := a.CloudSignIn(f.URL, "alice", "pw-one-two", "pc1", true, "", "good-invite")
	if r.Err != "" || len(strings.Split(r.Recovery, "-")) != 13 {
		t.Fatalf("signup: %+v", r)
	}
	// Signing in made the account the sync target and synced the settings.
	if cfg, err := loadConfig(); err != nil || cfg.Remote == nil || cfg.Remote.Type != "cloud" ||
		!strings.Contains(r.Out, "Sync target: archivum-cloudsync") || !strings.Contains(r.Out, "Settings:") {
		t.Fatalf("after sign-in: %+v %v", r, err)
	}
	path, _ := sessionPath()
	raw, err := os.ReadFile(path)
	if err != nil || strings.Contains(string(raw), "pw-one-two") {
		t.Fatalf("session file: %v (password stored?)", err)
	}
	if r := a.CloudSignIn(f.URL, "alice", "pw-one-two", "pc1", false, "", ""); r.Err == "" {
		t.Fatal("second sign-in while signed in accepted")
	}
	st, err = a.CloudStatus()
	if err != nil || !st.SignedIn || st.Username != "alice" || st.Err != "" || st.Quota != "1.0 GiB" {
		t.Fatalf("status: %+v %v", st, err)
	}
	// The CLI sees the same session.
	if out, err := cliRun("cloud", "status"); err != nil || !strings.Contains(out, "User:     alice") {
		t.Fatalf("cli status: %q %v", out, err)
	}
	// A second PC signs in with the password; the first one removes it.
	c, _ := cloudsync.NewClient(f.URL)
	other, err := c.SignIn(t.Context(), "alice", "pw-one-two", "pc2")
	if err != nil {
		t.Fatal(err)
	}
	devs, err := a.CloudDevices()
	if err != nil || len(devs) != 2 {
		t.Fatalf("devices: %+v %v", devs, err)
	}
	if r := a.CloudRemoveDevice(other.DeviceID); r.Err != "" {
		t.Fatalf("remove device: %+v", r)
	}
	if r := a.CloudRemoveDevice("../x"); r.Err == "" {
		t.Fatal("bad device id accepted")
	}
	if r := a.CloudSignOut(); r.Err != "" || f.LoggedOut != 1 {
		t.Fatalf("sign out: %+v", r)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("session file left after sign-out")
	}
	if r := a.CloudSignIn(f.URL, "alice", "wrong", "pc1", false, "", ""); !strings.Contains(r.Err, "invalid_credentials") {
		t.Fatalf("wrong password: %+v", r)
	}
	if r := a.CloudSignIn("http://example.com", "alice", "pw-one-two", "pc1", false, "", ""); r.Err == "" {
		t.Fatal("plain http to a remote host accepted")
	}
}
