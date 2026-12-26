package assistance

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const (
	maxOfficialOptimizeInFlight     = 2
	defaultOfficialOptimizeCooldown = 1500 * time.Millisecond
)

func optimizeScopeKey(hostType model.HostType, convID string) string {
	return string(hostType) + "|" + strings.TrimSpace(convID)
}

func pruneOptimizeCooldownMap(m map[string]time.Time, now time.Time, cooldown time.Duration) {
	if len(m) <= 64 {
		return
	}
	for k, ts := range m {
		if now.Sub(ts) >= cooldown {
			delete(m, k)
		}
	}
}

type OptimizeGuard struct {
	mu       sync.Mutex
	inFlight int
	lastAt   map[string]time.Time
	Cooldown time.Duration

	// 同一用户轮次跨窗口只消费一次，不保留原文或模型结果。
	predicted  map[string]time.Time
	predicting map[string]context.CancelFunc
}

// acquireOfficialOptimizeSlot 为提示词优化施加并发上限与 HUD 来源短冷却防抖。
func (h *OptimizeGuard) acquireOfficialOptimizeSlot(ctx context.Context, convID, lang string) (func(applyCooldown bool), error) {
	if h == nil {
		return func(bool) {}, nil
	}
	rawHost, hasHost := ctx.Value(promptOptimizeHostKey{}).(model.HostType)
	hostType := rawHost
	if hasHost {
		if norm, ok := host.NormalizeCDPHostType(rawHost); ok {
			hostType = norm
		}
	}

	h.mu.Lock()
	if h.inFlight >= maxOfficialOptimizeInFlight {
		h.mu.Unlock()
		return nil, errors.New(msgPromptBusy.Text(lang))
	}
	cooldown := h.Cooldown
	if cooldown == 0 {
		cooldown = defaultOfficialOptimizeCooldown
	}
	scopeKey := optimizeScopeKey(hostType, convID)
	if hasHost && cooldown > 0 {
		if lastAt, ok := h.lastAt[scopeKey]; ok && time.Since(lastAt) < cooldown {
			h.mu.Unlock()
			return nil, errors.New(msgPromptCooldown.Text(lang))
		}
	}
	h.inFlight++
	h.mu.Unlock()

	var once sync.Once
	return func(applyCooldown bool) {
		once.Do(func() {
			h.mu.Lock()
			if h.inFlight > 0 {
				h.inFlight--
			}
			if applyCooldown && hasHost && cooldown > 0 {
				if h.lastAt == nil {
					h.lastAt = make(map[string]time.Time, 8)
				}
				now := time.Now()
				h.lastAt[scopeKey] = now
				pruneOptimizeCooldownMap(h.lastAt, now, cooldown)
			}
			h.mu.Unlock()
		})
	}, nil
}
