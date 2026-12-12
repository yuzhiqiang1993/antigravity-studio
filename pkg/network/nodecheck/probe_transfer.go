package nodecheck

import (
	"context"
	"io"
	"net/http"
	"time"
)

func (p *Probe) Deep(ctx context.Context, beforeTransfer func() bool) (Stats, string) {
	var stats Stats
	var elapsed int64
	for i := range probeRounds {
		if ctx.Err() != nil {
			return stats, "unstable"
		}
		if i%3 == 0 {
			p.closeIdle()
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
	}
	stats.MeanMS = elapsed / int64(stats.Success)
	for range transferRounds {
		if beforeTransfer != nil && !beforeTransfer() {
			return stats, "busy"
		}
		bps, failure := p.transfer(ctx)
		if failure != "" {
			return stats, failure
		}
		stats.Transfers++
		if stats.BytesPerSec == 0 || bps < stats.BytesPerSec {
			stats.BytesPerSec = bps
		}
	}
	return stats, ""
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
	if resp.StatusCode != http.StatusOK || (resp.ContentLength >= 0 && resp.ContentLength != transferBytes) || resp.Header.Get("Content-Encoding") != "" {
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
