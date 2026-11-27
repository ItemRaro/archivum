package main

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"shiva.ddns.net/aerona-bot/archivum/internal/testutil"
)

func cli(t *testing.T, args ...string) string {
	t.Helper()
	var out bytes.Buffer
	if err := run(args, &out, strings.NewReader("")); err != nil {
		t.Fatalf("archivum %s: %v\n%s", strings.Join(args, " "), err, out.String())
	}
	return out.String()
}

func TestEndToEnd(t *testing.T) {
	t.Setenv("ARCHIVUM_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	exe := testutil.Game(t)
	backups := t.TempDir()

	cli(t, "config", "backup-dir", backups)
	if out := cli(t, "add", exe, "--battletag", "Aerona#1234"); !strings.Contains(out, "flavor:  forever") {
		t.Fatal(out)
	}
	if out := cli(t, "backup", "--note", "baseline"); !regexp.MustCompile(`/forever_\d{4}-\d{2}-\d{2}_\d{6}Z\.tar\.gz\n`).MatchString(out) {
		t.Fatal(out)
	}
	if out := cli(t, "backup"); !strings.Contains(out, "Nothing changed") {
		t.Fatal(out)
	}
	if out := cli(t, "list"); !strings.Contains(out, "baseline") || !strings.Contains(out, "1.60.1.71139") {
		t.Fatal(out)
	}

	sv := filepath.Join(filepath.Dir(exe), "WTF", "Account", "300954433#1", "SavedVariables", "Auctionator.lua")
	if err := os.WriteFile(sv, []byte("BROKEN"), 0o644); err != nil {
		t.Fatal(err)
	}

	if out := cli(t, "restore", "latest", "--dry-run"); !strings.Contains(out, "Dry run") {
		t.Fatal(out)
	}
	var out bytes.Buffer
	if err := run([]string{"restore", "latest"}, &out, strings.NewReader("n\n")); err == nil {
		t.Fatal("answering no must abort")
	}
	if b, _ := os.ReadFile(sv); string(b) != "BROKEN" {
		t.Fatal("aborted restore changed files")
	}
	if out := cli(t, "restore", "latest", "--yes"); !strings.Contains(out, "restore undo") {
		t.Fatal(out)
	}
	if b, _ := os.ReadFile(sv); string(b) != "AUCTIONATOR_V1" {
		t.Fatalf("restored content %q", b)
	}
	if out := cli(t, "status"); !strings.Contains(out, "WTF unchanged since") {
		t.Fatal(out)
	}
	if out := cli(t, "show", "1"); !strings.Contains(out, "prerestore") {
		t.Fatal(out)
	}
}
