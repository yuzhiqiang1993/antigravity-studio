package store

import (
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// ExchangeRateCache 持久化在本地的 USD -> CNY 汇率缓存结构。
type ExchangeRateCache struct {
	UsdToCny  float64 `json:"usdToCny"`
	UpdatedAt int64   `json:"updatedAt"`
}

// UsageTimeRange 解析活动日志与用量大盘共享的时间区间，返回 [startMs, endMs] 及是否有效。
func UsageTimeRange(kind string, custom *model.CustomDateRange, now time.Time) (int64, int64, bool) {
	end := now
	var start time.Time
	if kind == "custom" {
		if custom == nil {
			return 0, 0, false
		}
		var ok bool
		start, ok = parseFlexibleInstant(custom.StartDate, custom.StartTime, false, now.Location())
		if !ok {
			return 0, 0, false
		}
		if !custom.FollowNow && strings.TrimSpace(custom.EndDate) != "" {
			end, ok = parseFlexibleInstant(custom.EndDate, custom.EndTime, true, now.Location())
			if !ok {
				return 0, 0, false
			}
		}
	} else {
		switch kind {
		case "today":
			start = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
		case "1d", "24h":
			start = now.Add(-24 * time.Hour)
		case "14d":
			start = now.AddDate(0, 0, -14)
		case "30d":
			start = now.AddDate(0, 0, -30)
		default:
			start = now.AddDate(0, 0, -7)
		}
	}
	return start.UnixMilli(), end.UnixMilli(), start.Before(end)
}

func parseFlexibleInstant(dateText, timeText string, isEnd bool, loc *time.Location) (time.Time, bool) {
	dateText = strings.TrimSpace(dateText)
	if dateText == "" {
		return time.Time{}, false
	}
	normalized := strings.ReplaceAll(dateText, "/", "-")
	if t, err := time.Parse(time.RFC3339Nano, normalized); err == nil {
		return t.In(loc), true
	}
	date, err := time.ParseInLocation("2006-01-02", normalized, loc)
	if err != nil {
		return time.Time{}, false
	}
	timeText = strings.TrimSpace(timeText)
	if timeText != "" {
		clock, err := time.Parse("15:04", timeText)
		if err != nil {
			clock, err = time.Parse("15:04:05", timeText)
		}
		if err != nil {
			return time.Time{}, false
		}
		result := time.Date(date.Year(), date.Month(), date.Day(), clock.Hour(), clock.Minute(), clock.Second(), 0, loc)
		if isEnd {
			return result.Add(time.Minute - time.Nanosecond), true
		}
		return result, true
	}
	if isEnd {
		return date.AddDate(0, 0, 1).Add(-time.Nanosecond), true
	}
	return date, true
}
