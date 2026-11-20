//go:build windows

package host

import (
	"context"
	"errors"
	"fmt"
	"strconv"
)

func sendGracefulSignal(ctx context.Context, pid int) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if accountSwitchProcessStatus(int64(pid)) == accountSwitchProcessExited {
		return nil
	}
	_, err := runProbeCommand(ctx, "taskkill.exe", "/PID", strconv.Itoa(pid))
	if err != nil && accountSwitchProcessStatus(int64(pid)) != accountSwitchProcessExited {
		return fmt.Errorf("taskkill PID %d: %w", pid, err)
	}
	return nil
}

func forceKillProcessTree(ctx context.Context, pid int) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if accountSwitchProcessStatus(int64(pid)) == accountSwitchProcessExited {
		return nil
	}
	_, err := runProbeCommand(ctx, "taskkill.exe", "/F", "/T", "/PID", strconv.Itoa(pid))
	// Electron 多进程树中部分子进程先退出时 taskkill /T 可能返回非零码（如 128/255），
	// 须先等待目标主进程确认退出，仅当仍未退出时才视作失败。
	if waitErr := waitHostProcessesExited(ctx, []int{pid}); waitErr != nil {
		if err != nil {
			return errors.Join(fmt.Errorf("taskkill tree PID %d: %w", pid, err), waitErr)
		}
		return waitErr
	}
	return nil
}
