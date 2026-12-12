//go:build !windows

package nodecheck

import (
	"os"
	"path/filepath"
	"syscall"
)

// Lstat every component below the user's home, including the binary and home.
// Resolving a link first would lose the evidence that it escaped its installation directory.
func secureUserKernelPath(path, home string) bool {
	rel, err := filepath.Rel(home, path)
	if err != nil || !filepath.IsLocal(rel) || rel == "." {
		return false
	}
	for current := path; ; current = filepath.Dir(current) {
		info, err := os.Lstat(current)
		if err != nil || info.Mode()&os.ModeSymlink != 0 || info.Mode().Perm()&0022 != 0 {
			return false
		}
		stat, ok := info.Sys().(*syscall.Stat_t)
		if !ok || stat.Uid != uint32(os.Geteuid()) {
			return false
		}
		if current == path {
			if !info.Mode().IsRegular() || info.Mode().Perm()&0100 == 0 {
				return false
			}
		} else if !info.IsDir() {
			return false
		}
		if current == home {
			return true
		}
	}
}
