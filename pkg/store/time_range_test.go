package store

import (
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func TestActivityTimeRangeBounds(t *testing.T) {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 11, 2, 12, 30, 15, 123000000, loc)
	for _, tc := range []struct {
		kind       string
		custom     *model.CustomDateRange
		start, end time.Time
	}{
		{"today", nil, time.Date(2026, 11, 2, 0, 0, 0, 0, loc), now},
		{"1d", nil, now.Add(-24 * time.Hour), now},
		{"24h", nil, now.Add(-24 * time.Hour), now},
		{"7d", nil, time.Date(2026, 10, 26, 12, 30, 15, 123000000, loc), now},
		{"14d", nil, time.Date(2026, 10, 19, 12, 30, 15, 123000000, loc), now},
		{"30d", nil, time.Date(2026, 10, 3, 12, 30, 15, 123000000, loc), now},
		{"custom", &model.CustomDateRange{StartDate: "2026-11-01", EndDate: "2026-11-01"},
			time.Date(2026, 11, 1, 0, 0, 0, 0, loc), time.Date(2026, 11, 2, 0, 0, 0, 0, loc).Add(-time.Millisecond)},
		{"custom", &model.CustomDateRange{StartDate: "2026-11-02", StartTime: "09:15", EndDate: "2026-11-02", EndTime: "10:20"},
			time.Date(2026, 11, 2, 9, 15, 0, 0, loc), time.Date(2026, 11, 2, 10, 20, 59, 999000000, loc)},
		{"custom", &model.CustomDateRange{StartDate: "2026-11-01T05:30:00.123Z", EndDate: "2026-11-01T06:30:00.456Z", StartTime: "ignored", EndTime: "ignored"},
			time.Date(2026, 11, 1, 5, 30, 0, 123000000, time.UTC), time.Date(2026, 11, 1, 6, 30, 0, 456000000, time.UTC)},
		{"custom", &model.CustomDateRange{StartDate: "2026-11-01", EndDate: "ignored", EndTime: "ignored", FollowNow: true},
			time.Date(2026, 11, 1, 0, 0, 0, 0, loc), now},
		{"custom", &model.CustomDateRange{StartDate: "2026-11-01"},
			time.Date(2026, 11, 1, 0, 0, 0, 0, loc), now},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			bounds, err := resolveActivityTimeBounds(&model.ActivityLogFilter{TimeRange: tc.kind, CustomRange: tc.custom}, now)
			if err != nil || bounds == nil {
				t.Fatalf("resolve %s %+v: %v", tc.kind, tc.custom, err)
			}
			if bounds.start != tc.start.UnixMilli() || bounds.end != tc.end.UnixMilli() {
				t.Fatalf("bounds = %d..%d, want %d..%d", bounds.start, bounds.end, tc.start.UnixMilli(), tc.end.UnixMilli())
			}
		})
	}
	for _, filter := range []*model.ActivityLogFilter{nil, {}, {TimeRange: "all"}} {
		if bounds, err := resolveActivityTimeBounds(filter, now); err != nil || bounds != nil {
			t.Fatalf("unbounded filter %+v = %+v, %v", filter, bounds, err)
		}
	}
}
