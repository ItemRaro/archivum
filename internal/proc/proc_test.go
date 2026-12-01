package proc

import (
	"os"
	"path/filepath"
	"testing"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func fakeProc(t *testing.T, procs map[string]string, cwd map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for pid, cmd := range procs {
		d := filepath.Join(root, pid)
		must(t, os.MkdirAll(d, 0o755))
		must(t, os.WriteFile(filepath.Join(d, "cmdline"), []byte(cmd), 0o644))
		if c, ok := cwd[pid]; ok {
			must(t, os.Symlink(c, filepath.Join(d, "cwd")))
		}
	}
	must(t, os.MkdirAll(filepath.Join(root, "self"), 0o755))
	return root
}

const exe = "/srv/games/battlenet/drive_c/Program Files (x86)/World of Warcraft/_forever_/Wow.exe"

func TestRunningWindowsPathUnderWine(t *testing.T) {
	root := fakeProc(t, map[string]string{
		"100": "/usr/bin/bash\x00-c\x00ls\x00",
		"200": "C:\\Program Files (x86)\\World of Warcraft\\_forever_\\Wow.exe\x00-launcherlogin\x00",
	}, nil)
	ok, pid, sup := running0(exe, root)
	if !ok || pid != 200 || !sup {
		t.Fatalf("ok=%v pid=%d", ok, pid)
	}
}

func TestRunningIgnoresOtherFlavorAndArgs(t *testing.T) {
	root := fakeProc(t, map[string]string{
		"300": "C:\\Program Files (x86)\\World of Warcraft\\_retail_\\Wow.exe\x00",
		"301": "archivum\x00add\x00" + exe + "\x00",
		"302": "Wow.exe\x00",
	}, map[string]string{"302": "/games/World of Warcraft/_retail_"})
	if ok, pid, _ := running0(exe, root); ok {
		t.Fatalf("false positive pid %d", pid)
	}
}

func TestRunningBareExeNameIsConservative(t *testing.T) {
	root := fakeProc(t, map[string]string{"400": "Wow.exe\x00"}, nil)
	if ok, _, _ := running0(exe, root); !ok {
		t.Fatal("bare exe name with unknown cwd should count as running")
	}
}

func TestUnsupported(t *testing.T) {
	if _, _, sup := running0(exe, filepath.Join(t.TempDir(), "none")); sup {
		t.Fatal("missing /proc should be unsupported")
	}
}

// The Windows snapshot matcher. Paths are Windows-style as the API returns
// them; exe is the registered path (same install as on Windows).
func TestMatchWindows(t *testing.T) {
	ours := "C:/Program Files (x86)/World of Warcraft/_forever_/Wow.exe"
	cases := []struct {
		name  string
		procs []Proc
		want  int // 0 = not running
	}{
		{"none", []Proc{{1, "explorer.exe", `C:\Windows\explorer.exe`}}, 0},
		{"exact path, other case", []Proc{{1, "explorer.exe", ""}, {42, "WOW.EXE", `c:\program files (x86)\world of warcraft\_FOREVER_\wow.exe`}}, 42},
		{"other flavor", []Proc{{7, "Wow.exe", `C:\Program Files (x86)\World of Warcraft\_retail_\Wow.exe`}}, 0},
		{"path unreadable", []Proc{{9, "Wow.exe", ""}}, 9},
		{"same flavor elsewhere", []Proc{{5, "Wow.exe", `D:\Games\WoW\_forever_\Wow.exe`}}, 5},
		{"other exe in flavor dir", []Proc{{6, "WowClassic.exe", `C:\x\_forever_\WowClassic.exe`}}, 0},
		{"archivum itself", []Proc{{8, "archivum.exe", `D:\apps\archivum.exe`}}, 0},
	}
	for _, c := range cases {
		ok, pid := matchWindows(ours, c.procs)
		if ok != (c.want != 0) || pid != c.want {
			t.Errorf("%s: ok=%v pid=%d, want %d", c.name, ok, pid, c.want)
		}
	}
}
