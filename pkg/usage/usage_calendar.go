package usage

import (
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

type usageTimeBucketKey struct {
	year   int
	month  time.Month
	day    int
	hour   int
	offset int
}

type usageCalendar struct{ hourly, shortHours bool }

func newUsageCalendar(kind string, start int64, loc *time.Location) usageCalendar {
	// Rolling 24h includes a date in the label, so equal hours on two days never merge.
	hourly := kind == "today" || kind == "1d" || kind == "24h"
	dayStart := time.UnixMilli(start).In(loc)
	dayStart = time.Date(dayStart.Year(), dayStart.Month(), dayStart.Day(), 0, 0, 0, 0, loc)
	shortHours := kind == "today" && dayStart.AddDate(0, 0, 1).Sub(dayStart) == 24*time.Hour
	return usageCalendar{hourly: hourly, shortHours: shortHours}
}

func (c usageCalendar) label(t time.Time) string {
	if c.shortHours {
		return t.Format("15:00")
	}
	if c.hourly {
		return t.Format("2006-01-02 15:00 -0700")
	}
	return t.Format("2006-01-02")
}
func (c usageCalendar) key(t time.Time) usageTimeBucketKey {
	if c.shortHours {
		return usageTimeBucketKey{hour: t.Hour()}
	}
	year, month, day := t.Date()
	if c.hourly {
		_, offset := t.Zone()
		return usageTimeBucketKey{year: year, month: month, day: day, hour: t.Hour(), offset: offset / 60}
	}
	return usageTimeBucketKey{year: year, month: month, day: day}
}

func (c usageCalendar) appendBuckets(stats *model.UsageStats, days map[usageTimeBucketKey]*model.DailyUsageBucket, start, end int64, loc *time.Location, kind string) {
	first, last := time.UnixMilli(start).In(loc), time.UnixMilli(end).In(loc)
	if c.hourly {
		first = first.Add(-time.Duration(first.Minute())*time.Minute - time.Duration(first.Second())*time.Second - time.Duration(first.Nanosecond()))
	} else {
		first = time.Date(first.Year(), first.Month(), first.Day(), 0, 0, 0, 0, loc)
	}
	if kind == "today" {
		last = time.Date(first.Year(), first.Month(), first.Day(), 0, 0, 0, 0, loc).AddDate(0, 0, 1).Add(-time.Millisecond)
	}
	for t := first; !t.After(last); {
		key := c.label(t)
		if bucket := days[c.key(t)]; bucket != nil {
			bucket.Date = key
			stats.DailyBuckets = append(stats.DailyBuckets, *bucket)
		} else {
			stats.DailyBuckets = append(stats.DailyBuckets, model.DailyUsageBucket{Date: key})
		}
		if c.hourly {
			t = t.Add(time.Hour)
		} else {
			t = t.AddDate(0, 0, 1)
		}
	}
}
