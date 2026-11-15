package host

import (
	"context"
	"fmt"
	"time"
)

// HostProcessController 进程生命周期控制契约（对齐 Backend Spec 6.1.4 与 5.2 规范）
type HostProcessController interface {
	GracefulTerminate(ctx context.Context, pid int) error
	ForceKillTree(ctx context.Context, pid int) error
}

type ProcessController struct{}

func NewProcessController() *ProcessController {
	return &ProcessController{}
}

// GracefulTerminate 第一阶段：尝试优雅退出目标进程，并在 3 秒内轮询检测
func (p *ProcessController) GracefulTerminate(ctx context.Context, pid int) error {
	if pid <= 0 {
		return fmt.Errorf("invalid pid: %d", pid)
	}

	if err := sendGracefulSignal(ctx, pid); err != nil {
		return fmt.Errorf("graceful terminate signal failed: %w", err)
	}

	// 轮询等待最多 3 秒 (200ms 间隔)
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	timeout := time.After(3 * time.Second)

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timeout:
			// 超时仍存活，返回未完全退出错误
			if checkPidAlive(pid) {
				return fmt.Errorf("pid %d did not terminate gracefully within 3 seconds", pid)
			}
			return nil
		case <-ticker.C:
			if !checkPidAlive(pid) {
				return nil
			}
		}
	}
}

// ForceKillTree 第二阶段：超时未退出的情况下强制杀死整棵进程树
func (p *ProcessController) ForceKillTree(ctx context.Context, pid int) error {
	if pid <= 0 {
		return fmt.Errorf("invalid pid: %d", pid)
	}
	return forceKillProcessTree(ctx, pid)
}

func checkPidAlive(pid int) bool {
	// Unknown (including access denied) must never be interpreted as confirmed exit.
	return pid > 0 && accountSwitchProcessStatus(int64(pid)) != accountSwitchProcessExited
}
