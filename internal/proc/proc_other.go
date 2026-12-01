//go:build !windows

package proc

// detect scans /proc (Linux). Where /proc doesn't exist (macOS, BSD) the
// result is "unsupported".
func detect(exe string) (bool, int, bool) { return running0(exe, "/proc") }
