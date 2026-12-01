//go:build windows

package proc

import (
	"errors"
	"syscall"
	"unsafe"
)

// PROCESS_QUERY_LIMITED_INFORMATION: enough for the image path, granted
// for most processes of the same user without elevation.
const processQueryLimitedInformation = 0x1000

var procQueryFullProcessImageName = syscall.NewLazyDLL("kernel32.dll").NewProc("QueryFullProcessImageNameW")

// detect lists processes with a Toolhelp snapshot (stdlib syscall only)
// and matches them with matchWindows. If the snapshot itself fails the
// check is reported as unsupported, so callers warn instead of trusting it.
func detect(exe string) (bool, int, bool) {
	procs, err := snapshot()
	if err != nil {
		return false, 0, false
	}
	ok, pid := matchWindows(exe, procs)
	return ok, pid, true
}

func snapshot() (procs []Proc, err error) {
	snap, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer func() {
		if cerr := syscall.CloseHandle(snap); err == nil && cerr != nil {
			procs, err = nil, cerr
		}
	}()
	var e syscall.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	if err = syscall.Process32First(snap, &e); err != nil {
		return nil, err
	}
	for {
		procs = append(procs, Proc{PID: int(e.ProcessID), Name: syscall.UTF16ToString(e.ExeFile[:]),
			Path: imagePath(e.ProcessID)})
		if err = syscall.Process32Next(snap, &e); err != nil {
			if errors.Is(err, syscall.ERROR_NO_MORE_FILES) {
				return procs, nil
			}
			return nil, err
		}
	}
}

// imagePath returns the full exe path of pid, "" when it can't be read
// (or the handle doesn't close cleanly: unknown path = treated as the game).
func imagePath(pid uint32) (path string) {
	if pid == 0 {
		return ""
	}
	h, err := syscall.OpenProcess(processQueryLimitedInformation, false, pid)
	if err != nil {
		return ""
	}
	defer func() {
		if syscall.CloseHandle(h) != nil {
			path = ""
		}
	}()
	buf := make([]uint16, 32768)
	n := uint32(len(buf))
	r, _, _ := procQueryFullProcessImageName.Call(uintptr(h), 0,
		uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n)))
	if r == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:n])
}
