package store

import (
	"slices"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const (
	maxCachedActivityStats  = 16
	maxCachedActivityFacets = 8
)

// 滚动区间的毫秒边界每次都变。用时间索引找到区间内首尾两条记录，
// 同一写入版本下，首尾不变就能复用统计。跨过任一记录时立即失效。
func (s *ActivityStore) activityCacheBounds(filter *model.ActivityLogFilter, now time.Time) (*activityTimeBounds, error) {
	bounds, err := resolveActivityTimeBounds(filter, now)
	// 未限制时间或结束时间固定的查询已可直接复用原键。
	if err != nil || bounds == nil || bounds.end != now.UnixMilli() {
		return bounds, err
	}
	const edges = `
		SELECT coalesce((SELECT min(timestamp) FROM activity_logs WHERE timestamp BETWEEN ?1 AND ?2), ?1),
		       coalesce((SELECT max(timestamp) FROM activity_logs WHERE timestamp BETWEEN ?1 AND ?2), ?2)`
	var window activityTimeBounds
	if err := s.db.QueryRow(edges, bounds.start, bounds.end).Scan(&window.start, &window.end); err != nil {
		return nil, err
	}
	return &window, nil
}

type activityStatsCacheKey struct {
	version   uint64
	selection activitySelection
}

type activityStatsCacheVal struct {
	stats    model.ActivityStatistics
	filtered int
}

type activityFacetsCacheKey struct {
	version   uint64
	limit     int
	selection activitySelection
}

type activityQueryCache struct {
	mu     sync.RWMutex
	stats  map[activityStatsCacheKey]activityStatsCacheVal
	facets map[activityFacetsCacheKey]model.ActivityFilterFacets
}

func (c *activityQueryCache) reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.stats = nil
	c.facets = nil
}

func (c *activityQueryCache) getStats(key activityStatsCacheKey) (model.ActivityStatistics, int, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	v, ok := c.stats[key]
	return v.stats, v.filtered, ok
}

func (c *activityQueryCache) putStats(key activityStatsCacheKey, stats model.ActivityStatistics, filtered int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.stats == nil || len(c.stats) >= maxCachedActivityStats {
		c.stats = make(map[activityStatsCacheKey]activityStatsCacheVal, maxCachedActivityStats)
	}
	c.stats[key] = activityStatsCacheVal{stats: stats, filtered: filtered}
}

func (c *activityQueryCache) getFacets(key activityFacetsCacheKey) (model.ActivityFilterFacets, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	v, ok := c.facets[key]
	if !ok {
		return model.ActivityFilterFacets{}, false
	}
	return cloneActivityFacets(v), true
}

func (c *activityQueryCache) putFacets(key activityFacetsCacheKey, facets model.ActivityFilterFacets) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.facets == nil || len(c.facets) >= maxCachedActivityFacets {
		c.facets = make(map[activityFacetsCacheKey]model.ActivityFilterFacets, maxCachedActivityFacets)
	}
	c.facets[key] = cloneActivityFacets(facets)
}

func cloneActivityFacets(in model.ActivityFilterFacets) model.ActivityFilterFacets {
	return model.ActivityFilterFacets{
		Clients:           slices.Clone(in.Clients),
		Endpoints:         slices.Clone(in.Endpoints),
		Routes:            slices.Clone(in.Routes),
		Statuses:          slices.Clone(in.Statuses),
		CompressionStates: slices.Clone(in.CompressionStates),
		Models:            slices.Clone(in.Models),
		Sessions:          slices.Clone(in.Sessions),
	}
}
