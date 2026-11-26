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
