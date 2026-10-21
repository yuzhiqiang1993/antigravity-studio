//go:build !windows

package host

import (
	"context"
	"errors"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func sendGracefulSignal(ctx context.Context, pid int) error {
	return syscall.Kill(pid, syscall.SIGTERM)
}

func forceKillProcessTree(ctx context.Context, pid int) error {
	// 收集所有子进程 PID
	descendants := collectDescendantPids(ctx, pid)
	allPids := append(descendants, pid)

	// 倒序强杀（先子后父）
	for i := len(allPids) - 1; i >= 0; i-- {
		pID := allPids[i]
		_ = syscall.Kill(pID, syscall.SIGKILL)
	}

	// 仅当目标进程为其自身进程组 leader 时，才执行负数进程组强杀，防止误伤其他进程组
	if pgid, err := syscall.Getpgid(pid); err == nil && pgid == pid {
		_ = syscall.Kill(-pid, syscall.SIGKILL)
	}

	// 确认回收
	time.Sleep(100 * time.Millisecond)
	return nil
}

func checkPidAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

func collectDescendantPids(ctx context.Context, parentPid int) []int {
	var descendants []int
	queue := []int{parentPid}

	for len(queue) > 0 {
		curr := queue[0]
		queue = queue[1:]

		cmd := exec.CommandContext(ctx, "pgrep", "-P", strconv.Itoa(curr))
		out, err := cmd.Output()
		if err == nil {
			lines := strings.Split(strings.TrimSpace(string(out)), "\n")
			for _, line := range lines {
				line = strings.TrimSpace(line)
				if childPid, err := strconv.Atoi(line); err == nil && childPid > 0 {
					descendants = append(descendants, childPid)
					queue = append(queue, childPid)
				}
			}
		}
	}
	return descendants
}
