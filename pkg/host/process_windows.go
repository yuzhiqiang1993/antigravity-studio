//go:build windows

package host

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"golang.org/x/sys/windows"
)

func InspectProcessStatus(pid int64) ProcessState {
	return queryWindowsProcessState(pid, windows.OpenProcess, windows.WaitForSingleObject, windows.CloseHandle)
}

func queryWindowsProcessState(
	pid int64,
	open func(uint32, bool, uint32) (windows.Handle, error),
	wait func(windows.Handle, uint32) (uint32, error),
	closeHandle func(windows.Handle) error,
) ProcessState {
	if pid <= 0 || pid > 1<<32-1 {
		return ProcessStateUnknown
	}
	handle, err := open(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
			return ProcessStateExited
		}
		return ProcessStateUnknown
	}
	defer closeHandle(handle)

	result, err := wait(handle, 0)
	if err != nil {
		return ProcessStateUnknown
	}
	switch result {
	case windows.WAIT_OBJECT_0:
		return ProcessStateExited
	case uint32(windows.WAIT_TIMEOUT):
		return ProcessStateAlive
	default:
		return ProcessStateUnknown
	}
}

func sendGracefulSignal(ctx context.Context, pid int) error {
	if finished, err := hostProcessUnavailable(ctx, pid); finished || err != nil {
		return err
	}
	_, err := runProbeCommand(ctx, "taskkill.exe", "/PID", strconv.Itoa(pid))
	if err != nil && InspectProcessStatus(int64(pid)) != ProcessStateExited {
		return fmt.Errorf("taskkill PID %d: %w", pid, err)
	}
	return nil
}

func snapshotDescendantTree(context.Context, int) []trackedDescendant {
	return nil
}

func cleanupSurvivingDescendants(context.Context, int, []trackedDescendant) {}

func forceKillProcessTree(ctx context.Context, pid int, _ []trackedDescendant) error {
	if finished, err := hostProcessUnavailable(ctx, pid); finished || err != nil {
		return err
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
