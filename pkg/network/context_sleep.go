package network

import (
	"context"
	"time"
)

// SleepContext 等待 d。时长小于等于 0 时立即成功。ctx 为空时直接睡眠；ctx 结束时返回 false。
func SleepContext(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return true
	}
	if ctx == nil {
		time.Sleep(d)
		return true
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
