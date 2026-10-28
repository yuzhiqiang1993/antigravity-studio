//go:build windows

package host

import (
	"os/exec"
	"syscall"
)

// hideWindow 确保在 Windows 环境下创建的后台/探测子进程不分配或弹出控制台窗口（cmd/conhost）。
func hideWindow(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.HideWindow = true
	cmd.SysProcAttr.CreationFlags |= 0x08000000 // CREATE_NO_WINDOW
}
