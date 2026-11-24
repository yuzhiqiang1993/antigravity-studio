//go:build !windows

package host

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
)

func sendGracefulSignal(ctx context.Context, pid int) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	err := syscall.Kill(pid, syscall.SIGTERM)
	if errors.Is(err, syscall.ESRCH) {
		return nil
	}
	return err
}

func InspectProcessStatus(pid int64) ProcessState {
	// kill 的 pid_t 是有符号 32 位；禁止溢出后探测到另一个进程或进程组。
	if pid <= 0 || pid > 1<<31-1 {
		return ProcessStateUnknown
	}
	return inspectSignalStatus(syscall.Kill(int(pid), 0))
}

func inspectSignalStatus(err error) ProcessState {
	switch {
	case err == nil, errors.Is(err, syscall.EPERM):
		return ProcessStateAlive
	case errors.Is(err, syscall.ESRCH):
		return ProcessStateExited
	default:
		return ProcessStateUnknown
	}
}

func forceKillProcessTree(ctx context.Context, pid int) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if InspectProcessStatus(int64(pid)) == ProcessStateExited {
		return nil
	}
	descendants := collectDescendantPids(ctx, pid)
	// Capture the group before killing its leader. Never signal a shared process group.
	pgid, groupErr := syscall.Getpgid(pid)
	for i := len(descendants) - 1; i >= 0; i-- {
		_ = syscall.Kill(descendants[i], syscall.SIGKILL)
	}
	if err := syscall.Kill(pid, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
		return fmt.Errorf("kill PID %d: %w", pid, err)
	}
	if groupErr == nil && pgid == pid {
		_ = syscall.Kill(-pid, syscall.SIGKILL)
	}
	return waitHostProcessesExited(ctx, []int{pid})
}

func collectDescendantPids(ctx context.Context, parentPid int) []int {
	pids, err := collectDescendantPidsChecked(ctx, parentPid)
	logProbeError("collect descendant processes", err)
	return pids
}

func collectDescendantPidsChecked(ctx context.Context, parentPid int) ([]int, error) {
	var descendants []int
	queue := []int{parentPid}
	seen := map[int]bool{parentPid: true}
	for len(queue) > 0 {
		curr := queue[0]
		queue = queue[1:]
		out, err := runProbeCommand(ctx, "pgrep", "-P", strconv.Itoa(curr))
		if err != nil {
			var exitErr *exec.ExitError
			if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 && len(exitErr.Stderr) == 0 && len(out) == 0 {
				continue
			}
			return nil, fmt.Errorf("scan descendants of PID %d: %w", curr, err)
		}
		for _, line := range strings.Fields(string(out)) {
			child, err := strconv.Atoi(line)
			if err != nil || child <= 0 {
				return nil, fmt.Errorf("invalid descendant PID %q", line)
			}
			if !seen[child] {
				seen[child] = true
				descendants = append(descendants, child)
				queue = append(queue, child)
			}
		}
	}
	return descendants, nil
}
