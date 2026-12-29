package store

import (
	"sync"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const (
	maxCachedActivityStats  = 16
	maxCachedActivityFacets = 8
)

type activityStatsCacheKey struct {
	version uint64
	base    string
	band    string
	values  string
}

type activityStatsCacheVal struct {
	stats    model.ActivityStatistics
	filtered int
}

type activityFacetsCacheKey struct {
	version uint64
	limit   int
	base    string
	values  string
}

type activityQueryCache struct {
	mu     sync.RWMutex
	stats  map[activityStatsCacheKey]activityStatsCacheVal
	facets map[activityFacetsCacheKey]model.ActivityFilterFacets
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
	cp := func(s []model.ActivityFilterFacet) []model.ActivityFilterFacet {
		if s == nil {
			return nil
		}
		out := make([]model.ActivityFilterFacet, len(s))
		copy(out, s)
		return out
	}
	return model.ActivityFilterFacets{
		Clients:           cp(in.Clients),
		Endpoints:         cp(in.Endpoints),
		Routes:            cp(in.Routes),
		Statuses:          cp(in.Statuses),
		CompressionStates: cp(in.CompressionStates),
		Models:            cp(in.Models),
		Sessions:          cp(in.Sessions),
	}
}
