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

func forceKillProcessTree(ctx context.Context, pid int) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if accountSwitchProcessStatus(int64(pid)) == accountSwitchProcessExited {
		return nil
	}
	descendants, err := collectDescendantPidsChecked(ctx, pid)
	if err != nil {
		return err
	}
	// Capture the group before killing its leader. Never signal a shared process group.
	pgid, groupErr := syscall.Getpgid(pid)
	var failures []error
	kill := func(target int) {
		if err := syscall.Kill(target, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
			failures = append(failures, fmt.Errorf("kill PID/group %d: %w", target, err))
		}
	}
	for i := len(descendants) - 1; i >= 0; i-- {
		kill(descendants[i])
	}
	kill(pid)
	if groupErr == nil && pgid == pid {
		kill(-pid)
	}
	if err := errors.Join(failures...); err != nil {
		return err
	}
	return waitHostProcessesExited(ctx, append(descendants, pid))
}

func checkPidAlive(pid int) bool {
	return pid > 0 && accountSwitchProcessStatus(int64(pid)) != accountSwitchProcessExited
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
