//go:build linux

package backupdest

import (
	"os"
	"path/filepath"
	"strings"
)

// isMountPoint reports whether path, or a folder above it other than the root,
// is a mount listed in /proc/self/mountinfo. known is false when the list
// cannot be read, so the check never blocks a copy on a system it does not
// understand.
func isMountPoint(path string) (mounted, known bool) {
	b, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return false, false
	}
	points := map[string]bool{}
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) > 4 {
			points[unescape(f[4])] = true
		}
	}
	for p := path; p != "/" && p != "." && p != ""; p = filepath.Dir(p) {
		if points[p] {
			return true, true
		}
	}
	return false, true
}

func unescape(s string) string { return strings.ReplaceAll(s, `\040`, " ") }

// isUnderMountRoot is true for the places drives and shares are normally
// mounted, where an empty folder usually means "not connected".
func isUnderMountRoot(path string) bool {
	for _, p := range []string{"/mnt/", "/media/", "/run/media/", "/Volumes/"} {
		if strings.HasPrefix(path+"/", p) && path != strings.TrimSuffix(p, "/") {
			return true
		}
	}
	return false
}
