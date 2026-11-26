package gameinstall

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"shiva.ddns.net/aerona-bot/archivum/internal/testutil"
)

func TestDetectForever(t *testing.T) {
	exe := testutil.Game(t)
	in, err := Detect(exe, "")
	if err != nil {
		t.Fatal(err)
	}
	if in.Flavor != "forever" || in.Product != "wowf" || in.Version != "1.60.1.71139" || in.Name != "forever" {
		t.Fatalf("got %+v", in)
	}
	if !strings.HasSuffix(in.WTFDir(), filepath.Join("_forever_", "WTF")) {
		t.Fatalf("WTFDir = %s", in.WTFDir())
	}
}

func TestDetectPicksRowByFlavorDir(t *testing.T) {
	root := t.TempDir()
	testutil.Write(t, root, map[string]string{
		".build.info": "Branch!STRING:0|Active!DEC:1|Version!STRING:0|Product!STRING:0\n" +
			"us|1|11.0.7.1|wow\nus|1|1.15.5.2|wow_classic_era\nus|0|0.0|wowf\n",
		"_classic_era_/WowClassic.exe": "MZ",
		"_retail_/Wow.exe":             "MZ",
	})
	in, err := Detect(filepath.Join(root, "_classic_era_", "WowClassic.exe"), "")
	if err != nil {
		t.Fatal(err)
	}
	if in.Flavor != "classic_era" || in.Version != "1.15.5.2" {
		t.Fatalf("got %+v", in)
	}
	in, err = Detect(filepath.Join(root, "_retail_", "Wow.exe"), "")
	if err != nil || in.Flavor != "retail" {
		t.Fatalf("got %+v %v", in, err)
	}
}

func TestDetectUnknownFallsBackToDirName(t *testing.T) {
	root := t.TempDir()
	testutil.Write(t, root, map[string]string{"_anniversary_/WowClassic.exe": "MZ"})
	in, err := Detect(filepath.Join(root, "_anniversary_", "WowClassic.exe"), "")
	if err != nil || in.Flavor != "anniversary" || in.Product != "" {
		t.Fatalf("got %+v %v", in, err)
	}
	in, err = Detect(filepath.Join(root, "_anniversary_", "WowClassic.exe"), "My Flavor")
	if err != nil || in.Flavor != "my_flavor" {
		t.Fatalf("override: got %+v %v", in, err)
	}
}

func TestDetectRejectsNonExe(t *testing.T) {
	root := t.TempDir()
	p := filepath.Join(root, "Wow")
	if err := os.WriteFile(p, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Detect(p, ""); err == nil {
		t.Fatal("expected error for non-.exe")
	}
	if _, err := Detect(filepath.Join(root, "missing.exe"), ""); err == nil {
		t.Fatal("expected error for missing file")
	}
}

func TestParseBuildInfoSkipsInactive(t *testing.T) {
	rows, err := ParseBuildInfo(strings.NewReader("Active!DEC:1|Product!STRING:0\r\n1|wow\r\n0|wowt\r\n"))
	if err != nil || len(rows) != 1 || rows[0]["Product"] != "wow" {
		t.Fatalf("rows=%v err=%v", rows, err)
	}
}
