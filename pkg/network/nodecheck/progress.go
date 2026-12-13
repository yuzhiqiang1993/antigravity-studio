package nodecheck

import (
	"slices"
	"sync"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

const maxRecentProgressItems = 18

type liveProgress struct {
	mu          sync.Mutex
	activeOrder []*candidate
	active      map[*candidate]model.NodeCheckActiveItem
	recent      []model.NodeCheckResult
}

func (p *liveProgress) updateActive(c *candidate, item model.NodeCheckActiveItem) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.active == nil {
		p.active = make(map[*candidate]model.NodeCheckActiveItem)
	}
	if _, exists := p.active[c]; !exists {
		p.activeOrder = append(p.activeOrder, c)
	}
	p.active[c] = item
}

func (p *liveProgress) finishActive(c *candidate, result model.NodeCheckResult) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, exists := p.active[c]; exists {
		delete(p.active, c)
		p.activeOrder = slices.DeleteFunc(p.activeOrder, func(item *candidate) bool { return item == c })
	}
	p.prependRecentLocked(result)
}

func (p *liveProgress) recordRecent(result model.NodeCheckResult) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.prependRecentLocked(result)
}

func (p *liveProgress) prependRecentLocked(result model.NodeCheckResult) {
	p.recent = append([]model.NodeCheckResult{result}, p.recent...)
	if len(p.recent) > maxRecentProgressItems {
		p.recent = p.recent[:maxRecentProgressItems]
	}
}

func (p *liveProgress) clearActive() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.activeOrder = nil
	clear(p.active)
}

func (p *liveProgress) snapshot() ([]model.NodeCheckActiveItem, []model.NodeCheckResult) {
	p.mu.Lock()
	defer p.mu.Unlock()
	var active []model.NodeCheckActiveItem
	if len(p.activeOrder) > 0 {
		active = make([]model.NodeCheckActiveItem, 0, len(p.activeOrder))
		for _, c := range p.activeOrder {
			if item, ok := p.active[c]; ok {
				active = append(active, item)
			}
		}
	}
	var recent []model.NodeCheckResult
	if len(p.recent) > 0 {
		recent = make([]model.NodeCheckResult, len(p.recent))
		copy(recent, p.recent)
	}
	return active, recent
}

func (r *run) emitProgress() {
	if r.Progress == nil {
		return
	}
	r.stateMu.Lock()
	snap := r.state
	r.stateMu.Unlock()
	snap.Active, snap.Recent = r.live.snapshot()
	r.Progress(snap)
}

func (r *run) setStageTotal(stage string, total int, resetCompleted bool) {
	r.stateMu.Lock()
	r.state.Stage = stage
	r.state.Total = total
	if resetCompleted {
		r.state.Completed = 0
	}
	r.stateMu.Unlock()
	r.emitProgress()
}

func (r *run) setStageOnly(stage string) {
	r.stateMu.Lock()
	r.state.Stage = stage
	r.stateMu.Unlock()
	r.emitProgress()
}

func (r *run) markCompleted(qualified bool) {
	r.stateMu.Lock()
	r.state.Completed++
	if qualified {
		r.state.Qualified++
	}
	r.stateMu.Unlock()
}

func (r *run) reportActiveStep(c *candidate, step string, current, total int, latencyMs int64) {
	r.live.updateActive(c, model.NodeCheckActiveItem{
		Provider:  c.result.Provider,
		Name:      c.result.Name,
		Protocol:  c.result.Protocol,
		Region:    c.result.Region,
		Step:      step,
		Current:   current,
		Total:     total,
		LatencyMS: latencyMs,
	})
	r.emitProgress()
}
