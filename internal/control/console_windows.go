//go:build windows

package control

import "syscall"

// attachParentConsoleIfNeeded 在 Windows GUI 子系统主程序以 CLI 模式从控制台启动时附加父控制台。
// 若父进程已通过管道重定向 stdout/stderr（如 AI Agent exec），AttachConsole 会安全忽略，不破坏管道句柄。
func attachParentConsoleIfNeeded() {
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	attachConsole := kernel32.NewProc("AttachConsole")
	const attachParentProcess = ^uintptr(0)
	_, _, _ = attachConsole.Call(attachParentProcess)
}
