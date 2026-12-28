package reports

import (
	"context"
	"time"
)

const (
	benchmarkInitialSummaryDelay = 15 * time.Second
	benchmarkUploadDelay         = 30 * time.Second
	benchmarkSyncInterval        = 6 * time.Hour
	benchmarkUploadBurstMinCount = 3
	benchmarkUploadCooldown      = 15 * time.Minute
)

// StartBenchmarkSync 由同一个后台任务串行上报。启动时的积压和新入队的首条样本都留 30 秒合并。
func (s *QuotaValueService) StartBenchmarkSync(ctx context.Context) {
	if s == nil || s.Tasks == nil || !s.Automatic {
		return
	}
	s.Tasks.GoTracked(func() {
		summary := time.NewTimer(benchmarkInitialSummaryDelay)
		defer summary.Stop()
		delay := benchmarkSyncInterval
		if s.Ledger.PendingCommunityCount() > 0 {
			delay = benchmarkUploadDelay
		}
		next := s.now().Add(delay)
		upload := time.NewTimer(delay)
		defer upload.Stop()
		for ctx.Err() == nil {
			select {
			case <-ctx.Done():
				return
			case <-summary.C:
				_ = s.FetchCommunitySummary(ctx, false)
				summary.Reset(s.nextSummaryDelay())
			case <-s.uploadWakeCh:
				count := s.Ledger.PendingCommunityCount()
				if count == 0 {
					continue
				}
				due := s.now()
				if count < benchmarkUploadBurstMinCount {
					due = due.Add(benchmarkUploadDelay)
				}
				// 第二条不能推迟首条，第三条可以提前唤醒。发送前再检查限流。
				if due.Before(next) {
					next = due
					upload.Reset(next.Sub(s.now()))
				}
			case <-upload.C:
				_ = s.FlushPendingCommunitySamples(ctx)
				// 冷却期间新入队不再唤醒，期满主动检查一次，包括分批发送的余量。
				next = s.uploadAllowedAt()
				now := s.now()
				if !next.After(now) {
					next = now.Add(benchmarkSyncInterval)
				}
				upload.Reset(next.Sub(now))
			}
		}
	})
}

// 启动时已有缓存或前台刚刷新过，只等剩余有效期，避免跳过整轮后台刷新。
func (s *QuotaValueService) nextSummaryDelay() time.Duration {
	s.syncMu.Lock()
	defer s.syncMu.Unlock()
	if c := s.cachedBenchmark; c != nil && c.Summary != nil {
		age := s.now().Sub(time.UnixMilli(c.FetchedAtMs))
		if age > 0 && age < benchmarkSyncInterval {
			return benchmarkSyncInterval - age
		}
	}
	return benchmarkSyncInterval
}

func (s *QuotaValueService) uploadAllowedAt() time.Time {
	s.syncMu.Lock()
	defer s.syncMu.Unlock()
	return s.uploadCooldownUntil
}

func (s *QuotaValueService) recordUploadResult(err error, retryAfter time.Duration) {
	s.syncMu.Lock()
	defer s.syncMu.Unlock()
	if err == nil {
		s.uploadRetryStep = 0
		retryAfter = benchmarkUploadCooldown
	} else if retryAfter == 0 {
		minutes := [...]int{5, 15, 30, 60}
		retryAfter = time.Duration(minutes[s.uploadRetryStep]) * time.Minute
		s.uploadRetryStep = min(s.uploadRetryStep+1, len(minutes)-1)
	}
	s.uploadCooldownUntil = s.now().Add(retryAfter)
}

func (s *QuotaValueService) maybeWakeUploadWorker() {
	if s == nil || !s.isCommunityShareEnabled() || s.resolvedAPIBaseURL() == "" || s.now().Before(s.uploadAllowedAt()) {
		return
	}
	select {
	case s.uploadWakeCh <- struct{}{}:
	default:
	}
}

// OnShareConfigChanged 关闭时清空待发队列。重新开启也遵守服务端已下发的冷却时间。
func (s *QuotaValueService) OnShareConfigChanged(enabled bool) {
	if s == nil {
		return
	}
	if !enabled {
		_ = s.Ledger.ClearPendingCommunitySamples()
		return
	}
	s.maybeWakeUploadWorker()
}
