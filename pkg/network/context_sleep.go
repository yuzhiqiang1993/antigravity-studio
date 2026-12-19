package network

import (
	"context"
	"math/rand/v2"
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

// SleepJitter 在闭区间内随机等待指定毫秒数，取消后不再发起下一次请求。
func SleepJitter(ctx context.Context, minMs, maxMs int) bool {
	if ctx != nil && ctx.Err() != nil {
		return false
	}
	if maxMs < minMs {
		maxMs = minMs
	}
	delay := time.Duration(minMs+rand.IntN(maxMs-minMs+1)) * time.Millisecond
	return SleepContext(ctx, delay)
}

// SleepBatchJitter 错开后台额度刷新、目录补齐和批量导入的账号请求。
func SleepBatchJitter(ctx context.Context) bool { return SleepJitter(ctx, 500, 1500) }
