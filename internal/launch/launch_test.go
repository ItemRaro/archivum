package launch

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func write(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Shape of Marcus' real Lutris 0.5.23 file (keys trimmed).
const realYML = `game:
  exe: /mnt/games/battlenet/drive_c/Program Files (x86)/Battle.net/Battle.net Launcher.exe
  prefix: /mnt/games/battlenet
game_slug: battlenet
name: Battle.net
runner: wine
slug: battlenet
system:
  env:
    DXVK_HUD: compiler
wine:
  version: wine-ge-8-26
`

func linuxEnv(t *testing.T) Env {
	home := t.TempDir()
	return Env{GOOS: "linux", Home: home, DataHome: filepath.Join(home, ".local", "share"),
		Config: filepath.Join(home, ".config")}
}

const wow = "/mnt/games/battlenet/drive_c/Program Files (x86)/World of Warcraft/_forever_/Wow.exe"

func TestDetectLutris(t *testing.T) {
	env := linuxEnv(t)
	write(t, filepath.Join(env.DataHome, "lutris", "games", "battlenet-1796078573.yml"), realYML)
	// An unrelated game and a broader prefix must lose.
	write(t, filepath.Join(env.DataHome, "lutris", "games", "other-1.yml"), "game:\n  prefix: /mnt/games/other\ngame_slug: other\n")
	write(t, filepath.Join(env.Config, "lutris", "games", "wide-2.yml"), "game:\n  prefix: '/mnt/games'\n")
	f, err := Detect(wow, env)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"lutris", "lutris:rungame/battlenet"}; !reflect.DeepEqual(f.Cmd, want) {
		t.Fatalf("cmd = %q, want %q", f.Cmd, want)
	}
	if filepath.Base(f.Source) != "battlenet-1796078573.yml" {
		t.Fatalf("source = %s", f.Source)
	}
}

func TestDetectSlugFromFileName(t *testing.T) {
	env := linuxEnv(t)
	write(t, filepath.Join(env.Config, "lutris", "games", "battle-net-12.yml"), "game:\n  prefix: \"/mnt/games/battlenet\"\n")
	f, err := Detect(wow, env)
	if err != nil {
		t.Fatal(err)
	}
	if f.Cmd[1] != "lutris:rungame/battle-net" {
		t.Fatalf("cmd = %q", f.Cmd)
	}
}

func TestDetectFlatpak(t *testing.T) {
	env := linuxEnv(t)
	write(t, filepath.Join(env.Home, ".var", "app", "net.lutris.Lutris", "data", "lutris", "games", "battlenet-1.yml"), realYML)
	f, err := Detect(wow, env)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"flatpak", "run", "net.lutris.Lutris", "lutris:rungame/battlenet"}; !reflect.DeepEqual(f.Cmd, want) {
		t.Fatalf("cmd = %q", f.Cmd)
	}
}

func TestDetectNothing(t *testing.T) {
	env := linuxEnv(t)
	// Prefix "/" or a sibling with the same leading text must not match.
	write(t, filepath.Join(env.DataHome, "lutris", "games", "root-1.yml"), "game:\n  prefix: /\n")
	write(t, filepath.Join(env.DataHome, "lutris", "games", "sib-1.yml"), "game:\n  prefix: /mnt/games/battle\n")
	if _, err := Detect(wow, env); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v", err)
	}
}

func TestDetectWindows(t *testing.T) {
	pf := t.TempDir()
	env := Env{GOOS: "windows", Programs: []string{filepath.Join(pf, "missing"), pf}}
	if _, err := Detect(`C:\Games\World of Warcraft\_retail_\Wow.exe`, env); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v", err)
	}
	bn := filepath.Join(pf, "Battle.net", "Battle.net.exe")
	write(t, bn, "MZ")
	f, err := Detect(`C:\Games\World of Warcraft\_retail_\Wow.exe`, env)
	if err != nil || !reflect.DeepEqual(f.Cmd, []string{bn}) {
		t.Fatalf("f = %+v, err = %v", f, err)
	}
}

func TestSplitJoin(t *testing.T) {
	cases := map[string][]string{
		`lutris lutris:rungame/battlenet`:                {"lutris", "lutris:rungame/battlenet"},
		`  "C:\\Program Files\\Battle.net\\x.exe"  --a `: {`C:\Program Files\Battle.net\x.exe`, "--a"},
		`'C:\Program Files (x86)\Battle.net\B.exe' ""`:   {`C:\Program Files (x86)\Battle.net\B.exe`, ""},
		`a\ b c`: {"a b", "c"},
		``:       nil,
		`env WINEPREFIX="/mnt/games/my prefix" wine x.exe`: {"env", "WINEPREFIX=/mnt/games/my prefix", "wine", "x.exe"},
	}
	for in, want := range cases {
		got, err := Split(in)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("Split(%q) = %q, %v; want %q", in, got, err, want)
			continue
		}
		back, err := Split(Join(got))
		if err != nil || !reflect.DeepEqual(back, want) {
			t.Errorf("Split(Join(%q)) = %q, %v", got, back, err)
		}
	}
	for _, bad := range []string{`"open`, `'open`, `trailing\`} {
		if _, err := Split(bad); err == nil {
			t.Errorf("Split(%q): no error", bad)
		}
	}
}

func TestStartEmpty(t *testing.T) {
	if err := Start(nil); err == nil {
		t.Fatal("no error for an empty command")
	}
	if err := Start([]string{filepath.Join(t.TempDir(), "nope")}); err == nil {
		t.Fatal("no error for a missing program")
	}
}
