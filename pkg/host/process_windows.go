//go:build windows

package host

import (
	"context"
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
	if err != nil && accountSwitchProcessStatus(int64(pid)) != accountSwitchProcessExited {
		return fmt.Errorf("taskkill tree PID %d: %w", pid, err)
	}
	return waitHostProcessesExited(ctx, []int{pid})
}

func checkPidAlive(pid int) bool {
	// Unknown (including access denied) must never be interpreted as confirmed exit.
	return pid > 0 && accountSwitchProcessStatus(int64(pid)) != accountSwitchProcessExited
}
