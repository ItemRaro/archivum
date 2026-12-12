package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ItemRaro/archivum/internal/testutil"
	"github.com/ItemRaro/archivum/internal/wui"
)

// Custom restore: the CLI lists a backup's addon settings and restores the
// chosen ones (+ the game config with --conf); the window's methods drive
// the same commands.
func TestCustomRestore(t *testing.T) {
	t.Setenv("ARCHIVUM_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	exe := testutil.Game(t)
	cli(t, "add", exe)
	cli(t, "backup")
	wtfDir := filepath.Join(filepath.Dir(exe), "WTF")
	auct := filepath.Join(wtfDir, "Account", "123456789#1", "SavedVariables", "Auctionator.lua")
	bag := filepath.Join(wtfDir, "Account", "123456789#1", "SavedVariables", "Baganator.lua")
	conf := filepath.Join(wtfDir, "Config.wtf")
	dirty := func() {
		t.Helper()
		for _, p := range []string{auct, bag, conf} {
			if err := os.WriteFile(p, []byte("CHANGED"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	read := func(p string) string { b, _ := os.ReadFile(p); return string(b) }

	out := cli(t, "restore", "latest", "--list-addons")
	if !strings.Contains(out, "Auctionator") || !strings.Contains(out, "account + 1 character(s)") || !strings.Contains(out, "the game's own interface") {
		t.Fatal(out)
	}
	var list []map[string]any
	if err := json.Unmarshal([]byte(cli(t, "restore", "latest", "--list-addons", "--json")), &list); err != nil || len(list) != 3 {
		t.Fatalf("json: %v %v", list, err)
	}

	dirty()
	out = cli(t, "restore", "latest", "--addon", "Auctionator", "--yes")
	if !strings.Contains(out, "Restored Auctionator SavedVariables") || read(auct) != "AUCTIONATOR_V1" || read(bag) != "CHANGED" || read(conf) != "CHANGED" {
		t.Fatalf("--addon: %s", out)
	}
	dirty()
	cli(t, "restore", "latest", "--addon", "Auctionator,Baganator", "--conf", "--yes")
	if read(auct) != "AUCTIONATOR_V1" || read(bag) != "BAGANATOR_V1" || !strings.Contains(read(conf), "graphicsQuality") {
		t.Fatal("--addon A,B --conf")
	}
	var buf bytes.Buffer
	if err := run([]string{"restore", "latest", "--conf", "--dry-run"}, &buf, strings.NewReader("")); err == nil {
		t.Fatal("--conf without --addon accepted")
	}

	// The window.
	running := false
	a := wui.New(wui.Backend{Run: cliRun, LoadConfig: loadConfig, Version: "test",
		Running: func(string) (bool, int, bool) { return running, 4242, true }})
	items, err := a.Backups("forever")
	if err != nil || len(items) == 0 {
		t.Fatalf("Backups: %v %v", items, err)
	}
	var file string
	for _, it := range items {
		if it.Kind == "" {
			file = it.File
		}
	}
	choices, err := a.RestoreAddons("forever", file)
	if err != nil || len(choices) != 3 {
		t.Fatalf("RestoreAddons = %+v, %v", choices, err)
	}
	kinds := map[string]string{}
	for _, c := range choices {
		kinds[c.Key] = c.Kind
	}
	if kinds["Auctionator"] != "addon" || kinds["Blizzard"] != "game" {
		t.Fatalf("kinds %v", kinds)
	}
	if r := a.RestoreCustom("forever", file, nil, true, true); r.Err == "" {
		t.Fatal("nothing chosen accepted")
	}
	dirty()
	plan := a.RestoreCustom("forever", file, []string{"Baganator"}, true, true)
	if plan.Err != "" || !strings.Contains(plan.Out, "Baganator SavedVariables") || strings.Contains(plan.Out, "game config") || read(bag) != "CHANGED" {
		t.Fatalf("plan: %+v", plan)
	}
	running = true
	if r := a.RestoreCustom("forever", file, []string{"Baganator"}, true, false); !strings.Contains(r.Err, "4242") || read(bag) != "CHANGED" {
		t.Fatalf("restored while the game runs: %+v", r)
	}
	running = false
	if r := a.RestoreCustom("forever", file, []string{"Baganator"}, false, false); r.Err != "" {
		t.Fatalf("run: %+v", r)
	}
	if read(bag) != "BAGANATOR_V1" || read(auct) != "CHANGED" || !strings.Contains(read(conf), "graphicsQuality") {
		t.Fatal("window custom restore wrote the wrong files")
	}
}
