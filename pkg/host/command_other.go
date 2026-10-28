//go:build !windows

package host

import "os/exec"

// hideWindow 在非 Windows 平台为空实现。
func hideWindow(cmd *exec.Cmd) {}
