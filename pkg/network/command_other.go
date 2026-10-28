//go:build !windows

package network

import "os/exec"

// hideCommandWindow 在非 Windows 平台为空实现。
func hideCommandWindow(cmd *exec.Cmd) {}
