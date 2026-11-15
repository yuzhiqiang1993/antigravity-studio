//go:build !windows

package network

import "os/exec"

// HideCommandWindow 在非 Windows 平台为空实现。
func HideCommandWindow(cmd *exec.Cmd) {}
