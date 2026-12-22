package host

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// HostProcessController 进程生命周期控制契约
type HostProcessController interface {
	GracefulTerminate(ctx context.Context, pid int) error
	ForceKillTree(ctx context.Context, pid int) error
}

type trackedDescendant struct {
	pid   int
	start uint64
	pgid  int
}

type ProcessController struct {
	mu           sync.Mutex
	trackedTrees map[int][]trackedDescendant
}

func NewProcessController() *ProcessController {
	return &ProcessController{}
}

func (p *ProcessController) captureDescendantTree(ctx context.Context, pid int) {
	descendants := snapshotDescendantTree(ctx, pid)
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.trackedTrees == nil {
		p.trackedTrees = make(map[int][]trackedDescendant, 4)
	} else if len(p.trackedTrees) > 64 {
		for trackedPID := range p.trackedTrees {
			if !checkPidAlive(trackedPID) {
				delete(p.trackedTrees, trackedPID)
			}
		}
	}
	p.trackedTrees[pid] = descendants
}

func (p *ProcessController) takeDescendantTree(pid int) []trackedDescendant {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.trackedTrees == nil {
		return nil
	}
	descendants := p.trackedTrees[pid]
	delete(p.trackedTrees, pid)
	return descendants
}

// GracefulTerminate 第一阶段：先快照进程树，再向目标主进程发送优雅退出信号，
// 3 秒内轮询确认主进程退出，并在主进程退出后清理残留后代（如独立进程组 sidecar）。
func (p *ProcessController) GracefulTerminate(ctx context.Context, pid int) error {
	if pid <= 0 {
		return fmt.Errorf("invalid pid: %d", pid)
	}
	p.captureDescendantTree(ctx, pid)
	if err := sendGracefulSignal(ctx, pid); err != nil {
		p.takeDescendantTree(pid)
		return fmt.Errorf("graceful terminate signal failed: %w", err)
	}

	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	timeout := time.After(3 * time.Second)
	for {
		select {
		case <-ctx.Done():
			p.takeDescendantTree(pid)
			return ctx.Err()
		case <-timeout:
			if checkPidAlive(pid) {
				return fmt.Errorf("pid %d did not terminate gracefully within 3 seconds", pid)
			}
			cleanupSurvivingDescendants(ctx, pid, p.takeDescendantTree(pid))
			return nil
		case <-ticker.C:
			if !checkPidAlive(pid) {
				cleanupSurvivingDescendants(ctx, pid, p.takeDescendantTree(pid))
				return nil
			}
		}
	}
}

// ForceKillTree 第二阶段：超时未退出的情况下合并事前快照与实时进程树，强制杀死整棵进程树。
func (p *ProcessController) ForceKillTree(ctx context.Context, pid int) error {
	if pid <= 0 {
		return fmt.Errorf("invalid pid: %d", pid)
	}
	return forceKillProcessTree(ctx, pid, p.takeDescendantTree(pid))
}

// ProcessState 表示目标 PID 的跨平台存活探测状态。
type ProcessState uint8

const (
	ProcessStateUnknown ProcessState = iota
	ProcessStateAlive
	ProcessStateExited
)

func checkPidAlive(pid int) bool {
	// Unknown (including access denied) must never be interpreted as confirmed exit.
	return pid > 0 && InspectProcessStatus(int64(pid)) != ProcessStateExited
}
