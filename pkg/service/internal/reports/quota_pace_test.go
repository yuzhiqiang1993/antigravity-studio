package reports

import (
	"math"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestQuotaPace(t *testing.T) {
	const now int64 = 1800000000
	for _, window := range []string{model.QuotaWindowFiveHour, model.QuotaWindowWeekly} {
		span := quotaWindowDurationMS(window) / 1000
		reset := now + span*3/4
		q := &model.ModelQuotaInfo{ID: "gemini-" + window, Window: window, RemainingFraction: .5, ResetTimeEpochSeconds: &reset}
		live := model.QuotaWindowLiveSnapshot{BucketID: q.ID, CanEstimatePace: true, ConsumedPercent: 50, ResetAtEpochSec: &reset}
		p, ok := WindowPace(q, now*1000, now, &live)
		if !ok || !p.Fast || p.Slow || p.Elapsed != .25 || p.ExhaustAt != now+span/4 {
			t.Fatalf("pace %s: %+v", window, p)
		}
		for _, change := range []func(*model.QuotaWindowLiveSnapshot){
			func(l *model.QuotaWindowLiveSnapshot) { l.ResetAtEpochSec = new(reset - 1) },
			func(l *model.QuotaWindowLiveSnapshot) { l.IsColdBackfill = true },
			func(l *model.QuotaWindowLiveSnapshot) { l.CanEstimatePace = false },
			func(l *model.QuotaWindowLiveSnapshot) { l.ConsumedPercent = 20 },
			func(l *model.QuotaWindowLiveSnapshot) { l.BucketID = "another" },
		} {
			other := live
			change(&other)
			if p, ok := WindowPace(q, now, now, &other); !ok || p.ExhaustAt != 0 {
				t.Fatal("unreliable forecast")
			}
		}
		q.RemainingFraction = .75
		if p, ok := WindowPace(q, now, now, nil); !ok || p.Slow || p.Fast || p.NearReset {
			t.Fatal("normal pace")
		}
		reset = now + span/10
		q.RemainingFraction = .2
		if p, ok := WindowPace(q, now, now, nil); !ok || !p.Slow || !p.NearReset {
			t.Fatal("unused quota not signalled")
		}
		q.RemainingFraction = .1999
		if p, _ := WindowPace(q, now, now, nil); p.NearReset {
			t.Fatal("rounded balance triggered alert")
		}
		for _, at := range []int64{now + 1, 0, now - 3600} {
			if _, ok := WindowPace(q, at, now, nil); ok {
				t.Fatalf("invalid observation at %d", at)
			}
		}
		q.RemainingFraction = math.NaN()
		if _, ok := WindowPace(q, now, now, nil); ok {
			t.Fatal("invalid fraction")
		}
		q.RemainingFraction = .6
		for _, resetAt := range []int64{0, now, now + span + 1} {
			reset = resetAt
			if _, ok := WindowPace(q, now, now, nil); ok {
				t.Fatal("invalid reset")
			}
		}
	}
}
