package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"shiva.ddns.net/aerona-bot/archivum/internal/backup"
	"shiva.ddns.net/aerona-bot/archivum/internal/config"
	"shiva.ddns.net/aerona-bot/archivum/internal/testutil"
)

// TestRetentionDays: `config retention-days` turns the keep counts into a
// floor (prune --days and the prune after each backup), `trash-days`
// empties old addon trash dirs after the next uninstall, off = old rules.
func TestRetentionDays(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("ARCHIVUM_CONFIG", cfgPath)
	exe := testutil.Game(t)
	cli(t, "add", exe)
	cli(t, "config", "keep", "2")
	if out := cli(t, "config"); !strings.Contains(out, "retention-days: off") || !strings.Contains(out, "trash-days:  off") {
		t.Fatal(out)
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(cfg.BackupDir, cfg.Installs[0].Flavor)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	var names []string
	for _, ago := range []int{100, 60, 20, 10, 3} { // manual, days ago
		n := backup.Name{Flavor: cfg.Installs[0].Flavor, Time: now.Add(-time.Duration(ago) * 24 * time.Hour), Kind: backup.KindManual}
		if err := os.WriteFile(filepath.Join(dir, n.String()), nil, 0o644); err != nil {
			t.Fatal(err)
		}
		names = append(names, n.String())
	}
	// Cap (today's rule): 3 of 5 would go.
	if out := cli(t, "prune", "--dry-run"); strings.Count(out, "Would delete") != 3 {
		t.Fatal(out)
	}
	// 30 days, floor 2: only the 100- and 60-day-old ones.
	out := cli(t, "prune", "--dry-run", "--days", "30")
	if strings.Count(out, "Would delete") != 2 || !strings.Contains(out, names[0]) || !strings.Contains(out, names[1]) {
		t.Fatal(out)
	}
	// Floor wins over age: 1 day would drop all but the newest 2.
	if out := cli(t, "prune", "--dry-run", "--days", "1"); strings.Count(out, "Would delete") != 3 {
		t.Fatal(out)
	}
	var buf bytes.Buffer
	for _, bad := range [][]string{{"prune", "--days", "-1"}, {"config", "retention-days", "x"}, {"config", "trash-days", "99999"}} {
		if err := run(bad, &buf, strings.NewReader("")); err == nil {
			t.Fatalf("%v accepted", bad)
		}
	}
	cli(t, "config", "retention-days", "30")
	cli(t, "config", "trash-days", "7")
	if out := cli(t, "config"); !strings.Contains(out, "retention-days: 30 days") || !strings.Contains(out, "trash-days:  7 days") {
		t.Fatal(out)
	}
	// A new backup prunes with the configured rule: the 20-day-old stays.
	if out := cli(t, "backup", "--force"); !strings.Contains(out, "pruned 2 old backup(s) (keeping 30 days, at least 2 manual") {
		t.Fatal(out)
	}
	for i, n := range names {
		_, err := os.Stat(filepath.Join(dir, n))
		if gone := i < 2; gone != os.IsNotExist(err) {
			t.Fatalf("%s: gone=%v err=%v", n, gone, err)
		}
	}

	// Addon trash: an old trash dir goes after the next uninstall, the
	// fresh one (this uninstall) stays.
	iface := filepath.Join(filepath.Dir(exe), "Interface")
	old := filepath.Join(iface, "archivum-trash", now.Add(-10*24*time.Hour).Format("2006-01-02_150405Z"), "Old")
	z := writeZip(t, map[string]string{"Grid/Grid.toc": "## Title: Grid\n", "Grid/a.lua": "x"})
	cli(t, "addons", "install", z)
	if err := os.MkdirAll(old, 0o755); err != nil {
		t.Fatal(err)
	}
	if out := cli(t, "addons", "uninstall", "Grid", "--yes"); !strings.Contains(out, "Emptied 1 trash folder(s) older than 7 days") {
		t.Fatal(out)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatal("old trash dir kept")
	}
	if left, _ := filepath.Glob(filepath.Join(iface, "archivum-trash", "*", "Grid")); len(left) != 1 {
		t.Fatalf("fresh trash: %v", left)
	}
	// off = the trash is never emptied.
	cli(t, "config", "trash-days", "off")
	if err := os.MkdirAll(old, 0o755); err != nil {
		t.Fatal(err)
	}
	cli(t, "addons", "install", z)
	if out := cli(t, "addons", "uninstall", "Grid", "--yes"); strings.Contains(out, "Emptied") {
		t.Fatal(out)
	}
	if _, err := os.Stat(old); err != nil {
		t.Fatal("trash emptied with trash-days off")
	}
}
