//go:build !windows

package host

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	descendantNaturalExitWait = 1200 * time.Millisecond
	descendantGracefulWait    = 600 * time.Millisecond
	descendantKillReapWait    = 1000 * time.Millisecond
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

func snapshotDescendantTree(ctx context.Context, rootPID int) []trackedDescendant {
	if rootPID <= 0 {
		return nil
	}
	if descendants, ok := snapshotDescendantTreePlatform(ctx, rootPID); ok {
		return descendants
	}
	selfPID := os.Getpid()
	pids := collectDescendantPids(ctx, rootPID)
	result := make([]trackedDescendant, 0, len(pids))
	for _, pid := range pids {
		if pid <= 0 || pid == selfPID {
			continue
		}
		pgid, _ := syscall.Getpgid(pid)
		result = append(result, trackedDescendant{pid: pid, pgid: pgid})
	}
	return result
}

func mergeTrackedDescendants(pre, cur []trackedDescendant) []trackedDescendant {
	if len(pre) == 0 {
		return cur
	}
	if len(cur) == 0 {
		return pre
	}
	merged := make([]trackedDescendant, 0, len(pre)+len(cur))
	indexByPID := make(map[int]int, len(pre)+len(cur))
	for _, list := range [][]trackedDescendant{pre, cur} {
		for _, item := range list {
			if item.pid <= 0 {
				continue
			}
			if idx, exists := indexByPID[item.pid]; exists {
				if merged[idx].start == 0 && item.start != 0 {
					merged[idx].start = item.start
				}
				if merged[idx].pgid <= 0 && item.pgid > 0 {
					merged[idx].pgid = item.pgid
				}
				continue
			}
			indexByPID[item.pid] = len(merged)
			merged = append(merged, item)
		}
	}
	return merged
}

func filterAliveTrackedDescendants(descendants []trackedDescendant) []trackedDescendant {
	if len(descendants) == 0 {
		return nil
	}
	alive := make([]trackedDescendant, 0, len(descendants))
	for _, d := range descendants {
		if verifyDescendantIdentityPlatform(d) {
			alive = append(alive, d)
		}
	}
	return alive
}

func waitTrackedDescendantsExit(ctx context.Context, descendants []trackedDescendant, limit time.Duration) []trackedDescendant {
	alive := filterAliveTrackedDescendants(descendants)
	if len(alive) == 0 {
		return nil
	}
	waitCtx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	ticker := time.NewTicker(80 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-waitCtx.Done():
			return filterAliveTrackedDescendants(alive)
		case <-ticker.C:
			alive = filterAliveTrackedDescendants(alive)
			if len(alive) == 0 {
				return nil
			}
		}
	}
}

func signalTrackedDescendants(descendants []trackedDescendant, rootPID int, sig syscall.Signal) {
	selfPID := os.Getpid()
	selfPGID, selfPGIDErr := syscall.Getpgid(selfPID)
	for i := len(descendants) - 1; i >= 0; i-- {
		d := descendants[i]
		if d.pid == selfPID || !verifyDescendantIdentityPlatform(d) {
			continue
		}
		_ = syscall.Kill(d.pid, sig)
		if d.pgid == d.pid && d.pid != rootPID && (selfPGIDErr != nil || d.pgid != selfPGID) {
			_ = syscall.Kill(-d.pid, sig)
		}
	}
}

// cleanupSurvivingDescendants 在主进程优雅退出后清理未随主进程退出的残留后代
// （如独立进程组的 Antigravity Helper sidecar 或收尾卡住的 language_server）。
func cleanupSurvivingDescendants(ctx context.Context, rootPID int, descendants []trackedDescendant) {
	if len(descendants) == 0 || ctx.Err() != nil {
		return
	}
	alive := waitTrackedDescendantsExit(ctx, descendants, descendantNaturalExitWait)
	if len(alive) == 0 || ctx.Err() != nil {
		return
	}
	signalTrackedDescendants(alive, rootPID, syscall.SIGTERM)
	alive = waitTrackedDescendantsExit(ctx, alive, descendantGracefulWait)
	if len(alive) == 0 || ctx.Err() != nil {
		return
	}
	signalTrackedDescendants(alive, rootPID, syscall.SIGKILL)
	_ = waitTrackedDescendantsExit(ctx, alive, descendantKillReapWait)
}

func forceKillProcessTree(ctx context.Context, pid int, pre []trackedDescendant) error {
	if finished, err := hostProcessUnavailable(ctx, pid); finished || err != nil {
		if finished && len(pre) > 0 {
			cleanupSurvivingDescendants(ctx, pid, pre)
		}
		return err
	}
	descendants := mergeTrackedDescendants(pre, snapshotDescendantTree(ctx, pid))
	// Capture the group before killing its leader. Never signal a shared or self process group.
	pgid, groupErr := syscall.Getpgid(pid)
	selfPGID, selfPGIDErr := syscall.Getpgid(os.Getpid())
	signalTrackedDescendants(descendants, pid, syscall.SIGKILL)
	if err := syscall.Kill(pid, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
		return fmt.Errorf("kill PID %d: %w", pid, err)
	}
	if groupErr == nil && pgid == pid && (selfPGIDErr != nil || pgid != selfPGID) {
		_ = syscall.Kill(-pid, syscall.SIGKILL)
	}
	if err := waitHostProcessesExited(ctx, []int{pid}); err != nil {
		return err
	}
	// 短暂等待已强杀后代被内核回收，避免紧随其后的宿主状态检测误读到将退未退的残影。
	_ = waitTrackedDescendantsExit(ctx, descendants, descendantKillReapWait)
	return nil
}

func collectDescendantPids(ctx context.Context, parentPid int) []int {
	pids, err := collectDescendantPidsChecked(ctx, parentPid)
	LogProbeError("collect descendant processes", err)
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
