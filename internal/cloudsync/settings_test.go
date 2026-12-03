package cloudsync

import (
	"bytes"
	"context"
	"testing"

	"shiva.ddns.net/aerona-bot/archivum/internal/cloudsynctest"
	"shiva.ddns.net/aerona-bot/archivum/internal/remote"
)

func TestBackendSettings(t *testing.T) {
	f := cloudsynctest.New()
	defer f.Close()
	a := newBackend(t, f, true)
	b := newBackend(t, f, false)
	ctx := context.Background()
	idA, idB := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	fromA := remote.Origin{Device: idA, Machine: "desk"}

	if s, devs, err := a.Settings(ctx); err != nil || s != nil || len(devs) != 0 {
		t.Fatalf("empty account: %+v %+v %v", s, devs, err)
	}
	own := DeviceSettings{BackupDir: "/home/m/.local/share/archivum/backups", Installs: []InstallPaths{
		{Name: "forever", Exe: "/mnt/games/wow/_forever_/Wow.exe", Flavor: "forever", Launcher: []string{"lutris", "lutris:rungame/battlenet"}}}}
	if err := a.PutSettings(ctx, fromA, &SharedSettings{Language: "pt-BR", KeepManual: 20, KeepAuto: 5, SyncInterval: 30}, &own); err != nil {
		t.Fatal(err)
	}
	// B saves only its own section; A's shared settings stay.
	if err := b.PutSettings(ctx, remote.Origin{Device: idB, Machine: "laptop"}, nil, &DeviceSettings{BackupDir: `D:\archivum`}); err != nil {
		t.Fatal(err)
	}
	// A re-registers (rename): its section must survive.
	if err := a.RegisterDevice(ctx, remote.Origin{Device: idA, Machine: "desk-2"}); err != nil {
		t.Fatal(err)
	}
	s, devs, err := b.Settings(ctx)
	if err != nil || s == nil || s.Language != "pt-BR" || s.KeepManual != 20 || s.By != idA || s.Updated.IsZero() {
		t.Fatalf("shared = %+v, %v", s, err)
	}
	got := map[string]*DeviceSettings{}
	for _, d := range devs {
		got[d.ID] = d.Settings
	}
	if got[idA] == nil || len(got[idA].Installs) != 1 || got[idA].Installs[0].Launcher[1] != "lutris:rungame/battlenet" ||
		got[idB] == nil || got[idB].BackupDir != `D:\archivum` {
		t.Fatalf("device sections = %+v", got)
	}

	// Bad values are refused when saving...
	for _, bad := range []SharedSettings{{Language: "xx"}, {Theme: "neon"}, {KeepManual: -1}, {SyncInterval: 2},
		{CopyDirs: map[string]string{"../x": "/a"}}, {CopyDirs: map[string]string{"linux": "\xff"}}} {
		if err := a.PutSettings(ctx, fromA, &bad, nil); err == nil {
			t.Fatalf("bad shared settings saved: %+v", bad)
		}
	}

	// Copy folders are per system: a Windows PC saving its folder keeps
	// the Linux one (and the other way round).
	if err := a.PutSettings(ctx, fromA, &SharedSettings{KeepManual: 1, CopyDirs: map[string]string{"linux": "/home/m/Drive"}}, nil); err != nil {
		t.Fatal(err)
	}
	if err := b.PutSettings(ctx, remote.Origin{Device: idB, Machine: "laptop"}, &SharedSettings{KeepManual: 2, CopyDirs: map[string]string{"windows": `D:\Drive`}}, nil); err != nil {
		t.Fatal(err)
	}
	if s, _, err := a.Settings(ctx); err != nil || s.KeepManual != 2 || s.CopyDirs["linux"] != "/home/m/Drive" || s.CopyDirs["windows"] != `D:\Drive` {
		t.Fatalf("copy folders after two systems: %+v %v", s, err)
	}
	if err := a.PutSettings(ctx, fromA, &SharedSettings{KeepManual: 3, CopyDirs: map[string]string{"linux": ""}}, nil); err != nil {
		t.Fatal(err)
	}
	if s, _, err := b.Settings(ctx); err != nil || s.CopyDirs["linux"] != "" || s.CopyDirs["windows"] != `D:\Drive` {
		t.Fatalf("copy folders after turning Linux off: %+v %v", s, err)
	}
	if err := a.PutSettings(ctx, fromA, nil, &DeviceSettings{Installs: []InstallPaths{{Name: "x"}}}); err == nil {
		t.Fatal("game entry without exe saved")
	}
	if err := a.PutSettings(ctx, remote.Origin{}, nil, &own); err == nil {
		t.Fatal("settings without a device id saved")
	}
	// ...and when a sealed manifest carries them (buggy or hostile client).
	for _, bad := range []string{
		`"settings":{"language":"de","keep_manual":1,"keep_auto":1,"updated":"2026-01-01T00:00:00Z","by":""}`,
		`"settings":{"keep_manual":1,"keep_auto":1,"sync_interval_min":99999,"updated":"2026-01-01T00:00:00Z","by":""}`,
		`"devices":[{"id":"` + idA + `","name":"x","seen":"2026-01-01T00:00:00Z","settings":{"installs":[{"name":"a","exe":"","flavor":"f"}],"updated":"2026-01-01T00:00:00Z"}}]`,
	} {
		var sealed bytes.Buffer
		plain := `{"format":1,"counter":999,"backups":[],` + bad + `}`
		if err := Seal(&sealed, bytes.NewReader([]byte(plain)), a.S.DataKey); err != nil {
			t.Fatal(err)
		}
		f.Manifest, f.ManifestVer = sealed.Bytes(), f.ManifestVer+1
		if _, _, err := a.Settings(ctx); err == nil {
			t.Fatalf("damaged settings accepted: %s", bad)
		}
	}
}
