package nodecheck

import (
	"context"
	"io"
	"net/http"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func (p *Probe) Deep(ctx context.Context, beforeTransfer func() bool) (Stats, string) {
	return p.deepWithProgress(ctx, beforeTransfer, nil, nil)
}

func (p *Probe) deepWithProgress(
	ctx context.Context,
	beforeTransfer func() bool,
	withTransferLock func(func()),
	onStep func(step string, current, total int, latencyMs int64),
) (Stats, string) {
	var stats Stats
	var elapsed int64
	for i := range probeRounds {
		if ctx.Err() != nil {
			return stats, "unstable"
		}
		if i%3 == 0 {
			p.closeIdle()
		}
		if onStep != nil {
			onStep("requests", i+1, probeRounds, stats.WorstMS)
		}
		ms, failure := p.reachOne(ctx, reachURLs[0])
		if ms > stats.WorstMS {
			stats.WorstMS = ms
		}
		if failure != "" {
			return stats, failure
		}
		stats.Success++
		elapsed += ms
		if onStep != nil {
			onStep("requests", stats.Success, probeRounds, ms)
		}
	}
	stats.MeanMS = elapsed / int64(stats.Success)
	var transferFailure string
	runTransfers := func() {
		for i := range transferRounds {
			if ctx.Err() != nil {
				transferFailure = "unstable"
				return
			}
			if beforeTransfer != nil && !beforeTransfer() {
				transferFailure = "busy"
				return
			}
			if onStep != nil {
				onStep("transfer", i+1, transferRounds, 0)
			}
			bps, failure := p.transfer(ctx)
			if failure != "" {
				transferFailure = failure
				return
			}
			stats.Transfers++
			if stats.BytesPerSec == 0 || bps < stats.BytesPerSec {
				stats.BytesPerSec = bps
			}
		}
	}
	// 并发复测时只对下载测速阶段加锁错峰，避免多节点同时下载互相抢占带宽。
	if withTransferLock != nil {
		withTransferLock(runTransfers)
	} else {
		runTransfers()
	}
	return stats, transferFailure
}

// transfer consumes the entire body with a one-byte overrun bound. HTTP 200 alone never passes.
func (p *Probe) transfer(ctx context.Context) (int64, string) {
	ctx, cancel := context.WithTimeout(ctx, probeRequestTimeout)
	defer cancel()
	start := time.Now()
	resp, err := p.get(ctx, transferURL)
	if err != nil {
		if probeFailure(err) == "certificate" {
			return 0, "certificate"
		}
		return 0, "transfer"
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusTooManyRequests {
		return 0, "rate_limited"
	}
	if resp.StatusCode != http.StatusOK || (resp.ContentLength >= 0 && resp.ContentLength != transferBytes) || resp.Header.Get(model.HeaderContentEncoding) != "" {
		return 0, "transfer"
	}
	n, err := io.Copy(io.Discard, io.LimitReader(resp.Body, transferBytes+1))
	if err != nil || n != transferBytes || ctx.Err() != nil {
		return 0, "transfer"
	}
	seconds := time.Since(start).Seconds()
	if seconds < 0.001 {
		seconds = 0.001
	}
	return int64(float64(n) / seconds), ""
}
