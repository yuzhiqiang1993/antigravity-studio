package store

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 用虚拟时钟分别跨过滚动窗口的下界、上界。两个边界均包含同一毫秒内的所有记录。
func TestActivityRollingWindowCache(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, err := NewActivityStore(NewAppDataPaths(t.TempDir()), nil)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		now := time.Now()
		add := func(id string, offset time.Duration) {
			s.Enqueue(&model.ActivityLog{ID: id, Timestamp: now.Add(offset).UnixMilli(), Method: "POST", Path: "/v1/messages", StatusCode: 200}, nil)
		}
		add("old", -24*time.Hour+time.Millisecond)
		add("recent", -time.Hour)
		add("future-a", 3*time.Millisecond)
		add("future-b", 3*time.Millisecond)
		s.Flush(t.Context())

		q := model.ActivityLogFilter{TimeRange: "24h", PageSize: 10}
		check := func(want int) {
			t.Helper()
			page, err := s.QueryLogsFilter(q)
			if err != nil || len(page.Items) != want || page.Total != want || page.Statistics.TotalCount != want {
				t.Fatalf("at %s: rows=%d total=%d stats=%d err=%v", time.Since(now), len(page.Items), page.Total, page.Statistics.TotalCount, err)
			}
			facets, err := s.ActivityFilterFacetsForQuery(10, &q)
			if err != nil || len(facets.Endpoints) != 1 || facets.Endpoints[0].Count != int64(want) {
				t.Fatalf("at %s: endpoints=%v err=%v", time.Since(now), facets.Endpoints, err)
			}
		}
		check(2)
		time.Sleep(time.Millisecond)
		check(2)
		if len(s.queryCache.stats) != 1 || len(s.queryCache.facets) != 1 {
			t.Fatal("相同记录集未复用分页统计与筛选项")
		}
		time.Sleep(time.Millisecond)
		check(1)
		time.Sleep(time.Millisecond)
		check(3)
		add("inside", -time.Minute)
		s.Flush(t.Context())
		check(4)
		s.ShrinkMemory(true)
		if len(s.queryCache.stats)+len(s.queryCache.facets) != 0 {
			t.Fatal("轻量模式没有清空查询缓存")
		}
		check(4)
	})
}
