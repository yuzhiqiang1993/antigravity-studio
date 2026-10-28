//go:build windows

package network

import (
	"os/exec"
	"syscall"
)

// hideCommandWindow 确保在 Windows 环境下创建的子进程不分配或弹出控制台窗口。
func hideCommandWindow(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.HideWindow = true
	cmd.SysProcAttr.CreationFlags |= 0x08000000 // CREATE_NO_WINDOW
}
