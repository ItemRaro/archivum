// Package proc detects whether the game is currently running.
package proc

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Running reports whether a process for exe appears to be alive. Under
// Wine/Proton the command line holds the Windows path
// (C:\...\_forever_\Wow.exe), so we match on "<flavorDir>/<exe>" with
// normalized separators. A process whose name equals the exe but whose
// flavor cannot be determined counts as running: when in doubt, refuse to
// touch WTF.
//
// supported is false on platforms where detection is not implemented.
func Running(exe string) (running bool, pid int, supported bool) {
	return detect(exe)
}

// Proc is one process as the Windows snapshot reports it.
type Proc struct {
	PID  int
	Name string // exe file name (szExeFile)
	Path string // full image path; "" when it couldn't be read
}

// matchWindows picks the game among a Windows process list. Same rules as
// the /proc scan: the full path decides; a process with the same exe name
// whose path can't be read (access denied) counts as running, because when
// in doubt we refuse to touch WTF; another flavor's Wow.exe doesn't count.
func matchWindows(exe string, procs []Proc) (bool, int) {
	want := norm(filepath.Clean(exe))
	exeBase := strings.ToLower(filepath.Base(exe))
	flavorDir := strings.ToLower(filepath.Base(filepath.Dir(exe)))
	for _, p := range procs {
		if strings.ToLower(p.Name) != exeBase {
			continue
		}
		if p.Path == "" {
			return true, p.PID
		}
		np := norm(p.Path)
		if np == want {
			return true, p.PID
		}
		if b := pathBase(pathDir(np)); isFlavorDir(b) && b != flavorDir {
			continue // e.g. _retail_\Wow.exe while we guard _forever_
		}
		if strings.HasSuffix(np, "/"+flavorDir+"/"+exeBase) {
			return true, p.PID // same flavor, other install path (junction, subst)
		}
	}
	return false, 0
}

func norm(s string) string { return strings.ToLower(strings.ReplaceAll(s, "\\", "/")) }

func pathBase(s string) string {
	s = strings.TrimRight(s, "/")
	return s[strings.LastIndex(s, "/")+1:]
}

func pathDir(s string) string {
	if i := strings.LastIndex(s, "/"); i >= 0 {
		return s[:i]
	}
	return ""
}

func isFlavorDir(s string) bool {
	return len(s) > 2 && strings.HasPrefix(s, "_") && strings.HasSuffix(s, "_")
}

func running0(exe, procRoot string) (bool, int, bool) {
	entries, err := os.ReadDir(procRoot)
	if err != nil {
		return false, 0, false
	}
	exeBase := strings.ToLower(filepath.Base(exe))
	flavorDir := strings.ToLower(filepath.Base(filepath.Dir(exe)))
	suffix := "/" + flavorDir + "/" + exeBase
	self := os.Getpid()
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil || pid == self {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(procRoot, e.Name(), "cmdline"))
		if err != nil || len(raw) == 0 {
			continue
		}
		args := strings.Split(strings.TrimRight(string(raw), "\x00"), "\x00")
		// Only the first two args can be the game binary: either it is
		// argv[0] or a loader (wine64-preloader, wine) is argv[0] and the
		// exe is argv[1]. Later args (e.g. "archivum add .../Wow.exe")
		// are just parameters of an unrelated process.
		for i, a := range args {
			if i > 1 {
				break
			}
			na := norm(a)
			if strings.HasSuffix(na, suffix) {
				return true, pid, true
			}
			if na != exeBase && !strings.HasSuffix(na, "/"+exeBase) {
				continue
			}
			// Same exe name. If the path names another flavor dir
			// (e.g. _retail_/Wow.exe vs _forever_/Wow.exe), it's not ours.
			if strings.Contains(na, "/") && isFlavorDir(pathBase(pathDir(na))) {
				continue // a different flavor (ours matched the suffix above)
			}
			// No usable path: fall back to the working directory.
			cwd, err := os.Readlink(filepath.Join(procRoot, e.Name(), "cwd"))
			if err == nil {
				if b := pathBase(norm(cwd)); isFlavorDir(b) && b != flavorDir {
					continue
				}
			}
			return true, pid, true
		}
	}
	return false, 0, true
}
