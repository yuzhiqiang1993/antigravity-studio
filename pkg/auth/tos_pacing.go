package auth

import (
	"context"
	"math/rand/v2"
	"time"
)

func sleepRandomDelay(ctx context.Context, minMs, maxMs int) bool {
	if ctx != nil && ctx.Err() != nil {
		return false
	}
	if maxMs < minMs {
		maxMs = minMs
	}
	delay := time.Duration(minMs+rand.IntN(maxMs-minMs+1)) * time.Millisecond
	if delay <= 0 {
		return true
	}
	if ctx == nil {
		time.Sleep(delay)
		return true
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

var (
	wakeTargetDelayFn         = func(ctx context.Context) bool { return sleepRandomDelay(ctx, 1500, 4000) }
	wakeAccountJitterFn       = func(ctx context.Context) bool { return sleepRandomDelay(ctx, 600, 1600) }
	wakeCandidateRetryDelayFn = func(ctx context.Context) bool { return sleepRandomDelay(ctx, 400, 900) }
	claudeRoundDelayFn        = func(ctx context.Context) bool { return sleepRandomDelay(ctx, 1500, 3000) }
	claudeAccountJitterFn     = func(ctx context.Context) bool { return sleepRandomDelay(ctx, 600, 1600) }
	batchImportJitterFn       = func(ctx context.Context) bool { return sleepRandomDelay(ctx, 500, 1500) }
)

func waitAuthPacing(ctx context.Context, fn func(context.Context) bool) bool {
	if ctx != nil && ctx.Err() != nil {
		return false
	}
	if fn == nil {
		return true
	}
	return fn(ctx)
}
