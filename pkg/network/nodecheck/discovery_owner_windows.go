//go:build windows

package nodecheck

// User-local automatic execution is currently supported on Unix installation paths.
func secureUserKernelPath(path, home string) bool { return false }
