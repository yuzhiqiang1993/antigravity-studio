//go:build windows

package host

import (
	"context"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

func sendGracefulSignal(ctx context.Context, pid int) error {
	// Windows 没有原生 SIGTERM，taskkill 不带 /F 参数会发送 WM_CLOSE 消息给窗口或通知进程退出
	cmd := exec.CommandContext(ctx, "taskkill", "/PID", strconv.Itoa(pid))
	return cmd.Run()
}

func forceKillProcessTree(ctx context.Context, pid int) error {
	// Windows: taskkill /F /T 递归强杀整棵树
	cmd := exec.CommandContext(ctx, "taskkill", "/F", "/T", "/PID", strconv.Itoa(pid))
	return cmd.Run()
}

func checkPidAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	proc, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	// 在 Windows 上 os.FindProcess 始终返回非空 proc，需通过 tasklist 确认是否存活
	cmd := exec.Command("tasklist", "/FI", "PID eq "+strconv.Itoa(pid), "/FO", "CSV", "/NH")
	out, err := cmd.Output()
	if err != nil {
		return proc.Signal(os.Signal(nil)) == nil
	}
	output := strings.TrimSpace(string(out))
	return output != "" && !strings.Contains(output, "No tasks are running") && !strings.Contains(output, "INFO:")
}
