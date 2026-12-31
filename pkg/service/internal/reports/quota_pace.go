package reports

import (
	"math"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// QuotaPace 使用采样时刻比较消耗与时间进度。所有阈值仅用于展示，不参与调度。
type QuotaPace struct {
	Used, Elapsed         float64
	Fast, Slow, NearReset bool
	ExhaustAt             int64
}

// WindowPace 仅接受重置时间明确且仍在当前周期内的 5 小时或周窗口。
func WindowPace(q *model.ModelQuotaInfo, fetchedAt, now int64, live *model.QuotaWindowLiveSnapshot) (QuotaPace, bool) {
	var pace QuotaPace
	if q == nil || q.Disabled || (q.Window != model.QuotaWindowFiveHour && q.Window != model.QuotaWindowWeekly) || model.IsSpecialQuotaSubBucket(q.ID) {
		return pace, false
	}
	if fetchedAt >= 100_000_000_000 {
		fetchedAt /= 1000
	}
	reset := q.ResetUnix()
	span := quotaWindowDurationMS(q.Window) / 1000
	start := reset - span
	left := q.DisplayRemaining()
	if !(left >= 0 && left <= 1) || now <= 0 || fetchedAt <= 0 || fetchedAt > now || now >= reset || fetchedAt < start {
		return pace, false
	}
	// 5 小时窗口最多接受 15 分钟前的快照，周窗口最多 30 分钟。
	if now-fetchedAt > min(span/20, int64(30*time.Minute/time.Second)) {
		return pace, false
	}
	pace.Used = quotaDelta(1, left)
	pace.Elapsed = float64(fetchedAt-start) / float64(span)
	// 10 个百分点内视作正常波动。周期最后一成仍剩至少两成时，提示即将重置。
	diff := quotaDelta(pace.Used, pace.Elapsed)
	pace.Fast, pace.Slow = diff >= .1, diff <= -.1
	pace.NearReset = reset-now <= span/10 && left >= .2
	if !pace.Fast || left == 0 || pace.Elapsed < .05 || live == nil || !live.CanEstimatePace || live.IsColdBackfill || live.SuspectedOffGateway ||
		live.ResetAtEpochSec == nil || *live.ResetAtEpochSec != reset || live.BucketID != q.ID || math.Abs(live.ConsumedPercent-pace.Used*100) > .01 {
		return pace, true
	}
	// 用周期已过时长除以已使用比例，若趋势已失效或重置前不会耗尽，省略预测。
	if eta := start + int64(math.Ceil(float64(fetchedAt-start)/pace.Used)); eta > now && eta < reset {
		pace.ExhaustAt = eta
	}
	return pace, true
}
