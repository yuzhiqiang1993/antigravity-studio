//go:build !windows

package host

import (
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"syscall"
	"time"
)

func runProcessTreeTestHelper(mode string) {
	switch mode {
	case "child":
		// 模拟忽略 SIGTERM 且独立进程组的 sidecar Helper。
		signal.Ignore(syscall.SIGTERM)
		time.Sleep(30 * time.Second)
	case "parent":
		child := exec.Command(os.Args[0], "-test.run=^TestGracefulTerminateCleansDetachedProcessGroupDescendant$")
		child.Env = append(os.Environ(), "ANTIGRAVITY_TREE_HELPER_MODE=child")
		child.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		if err := child.Start(); err != nil {
			os.Exit(2)
		}
		_ = os.WriteFile(os.Getenv("ANTIGRAVITY_TREE_CHILD_PID_FILE"), []byte(strconv.Itoa(child.Process.Pid)), 0o600)
		ch := make(chan os.Signal, 1)
		signal.Notify(ch, syscall.SIGTERM)
		select {
		case <-ch:
			// 模拟 Electron 主进程优雅退出但不回收独立进程组 sidecar。
			os.Exit(0)
		case <-time.After(30 * time.Second):
			os.Exit(0)
		}
	}
}
