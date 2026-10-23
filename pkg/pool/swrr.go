package pool

import (
	"context"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// SWRRAccountSelector NGINX 平滑加权轮询算法调度器。
//
// 权重公式与 CMP RoundRobinAccountSelector 对齐：
//   - 周紧迫分 = 100 * 86400 / max(距周重置秒数, 60)
//   - 5h 紧迫分 = 5h 剩余比例 * 100 * 3600 / max(距 5h 重置秒数, 60)
//   - 综合分 = 5h 分 + 周分 * 1.5
//   - 仅当周临期或 5h 临期且 5h 分 >= 35 时启用加权：boost = 1 + clamp(综合分/80, 0, 1.5)
//   - 有效权重 = max(1, round(boost * EWMA 健康分 * 10))
type SWRRAccountSelector struct {
	mu               sync.Mutex
	currentWeights   map[string]int
	telemetry        *AccountTelemetryTracker
	sticky           *StickySessionAccountSelector
	thresholdPercent int
}

func NewSWRRAccountSelector(telemetry *AccountTelemetryTracker, sticky ...*StickySessionAccountSelector) *SWRRAccountSelector {
	s := &SWRRAccountSelector{
		currentWeights:   make(map[string]int),
		telemetry:        telemetry,
		thresholdPercent: 5,
	}
	if len(sticky) > 0 {
		s.sticky = sticky[0]
	}
	return s
}

func (s *SWRRAccountSelector) Clear() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.currentWeights = make(map[string]int)
}

func (s *SWRRAccountSelector) SetThresholdPercent(thresholdPercent int) {
	if thresholdPercent <= 0 {
		thresholdPercent = 5
	}
	s.mu.Lock()
	s.thresholdPercent = thresholdPercent
	s.mu.Unlock()
}

func (s *SWRRAccountSelector) Strategy() model.AccountSelectionStrategy {
	return model.StrategyRoundRobin
}

func (s *SWRRAccountSelector) SetStickySelector(sticky *StickySessionAccountSelector) {
	s.mu.Lock()
	s.sticky = sticky
	s.mu.Unlock()
}

func (s *SWRRAccountSelector) stickySelector() *StickySessionAccountSelector {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sticky
}

func (s *SWRRAccountSelector) computeEffectiveWeights(
	accounts []model.AccountInfo,
	quotas map[string]model.AccountQuotaSnapshot,
	family string,
	thresholdPercent int,
) map[string]int {
	nowSec := time.Now().Unix()
	weights := make(map[string]int, len(accounts))

	for _, acc := range accounts {
		var snap *model.AccountQuotaSnapshot
		if quotas != nil {
			if v, ok := quotas[acc.ID]; ok {
				cp := v
				snap = &cp
			}
		}

		weeklyUrgent := !IsNearDeath(acc, snap, family, thresholdPercent) &&
			IsWeeklyUrgent(snap, family, thresholdPercent, nowSec)
		fiveHourUrgent := !IsNearDeath(acc, snap, family, thresholdPercent) &&
			!weeklyUrgent && IsFiveHourUrgent(snap, family, thresholdPercent, nowSec)
		fiveHourScore := FiveHourUrgencyScore(snap, family, nowSec)
		combinedScore := CombinedUrgencyScore(snap, family, nowSec)

		urgencyBoost := 1.0
		if weeklyUrgent || (fiveHourUrgent && fiveHourScore >= 35.0) {
			urgencyBoost = 1.0 + clamp(combinedScore/80.0, 0.0, 1.5)
		}

		healthScore := 1.0
		if s.telemetry != nil {
			healthScore = clamp(s.telemetry.GetHealthScore(acc.ID, family), 0.01, 1.0)
		}

		w := int(math.Round(urgencyBoost * healthScore * 10.0))
		if w < 1 {
			w = 1
		}
		weights[acc.ID] = w
	}
	return weights
}

func (s *SWRRAccountSelector) getThresholdPercent() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.thresholdPercent
}

// step 执行一次 NGINX SWRR 步进，返回本轮选中的账号。
func (s *SWRRAccountSelector) step(accounts []model.AccountInfo, weights map[string]int, group string) *model.AccountInfo {
	s.mu.Lock()
	defer s.mu.Unlock()

	// 清理已下线的账号权重
	validIDs := make(map[string]bool, len(accounts))
	for _, a := range accounts {
		validIDs[group+":"+a.ID] = true
	}
	for id := range s.currentWeights {
		if strings.HasPrefix(id, group+":") && !validIDs[id] {
			delete(s.currentWeights, id)
		}
	}

	totalEffectiveWeight := 0
	var chosen *model.AccountInfo
	maxCurrentWeight := math.MinInt64

	for i := range accounts {
		acc := &accounts[i]
		effW := weights[acc.ID]
		totalEffectiveWeight += effW

		s.currentWeights[group+":"+acc.ID] += effW
		if s.currentWeights[group+":"+acc.ID] > maxCurrentWeight {
			maxCurrentWeight = s.currentWeights[group+":"+acc.ID]
			chosen = acc
		}
	}

	if chosen != nil {
		s.currentWeights[group+":"+chosen.ID] -= totalEffectiveWeight
		return chosen
	}
	return &accounts[0]
}

func (s *SWRRAccountSelector) SelectAccount(
	ctx context.Context,
	accounts []model.AccountInfo,
	quotas map[string]model.AccountQuotaSnapshot,
	dCtx model.AccountDecisionContext,
) (*model.AccountSelectionDecision, error) {
	if len(accounts) == 0 {
		return nil, fmt.Errorf("no candidate accounts available")
	}

	family := ResolveQuotaFamily(dCtx.ModelID)
	threshold := s.getThresholdPercent()
	weights := s.computeEffectiveWeights(accounts, quotas, ResolveQuotaFamily(dCtx.ModelID), threshold)
	chosen := s.step(accounts, weights, family)

	// 记录主会话本次分配到的账号，供后续子代理透明跟随（对齐 CMP RoundRobin）。
	if sticky := s.stickySelector(); sticky != nil && dCtx.SessionID != "" && !dCtx.IsAuxiliaryTask && !dCtx.IsSubagent && dCtx.ParentSessionID == "" {
		sticky.BindSession(dCtx.SessionID, family, chosen.ID)
	}

	host := ResolveHostAccount(accounts, dCtx)
	return &model.AccountSelectionDecision{
		SelectedAccount: chosen,
		Strategy:        model.StrategyRoundRobin,
		IsRelayed:       IsRelayedAccount(chosen, host),
		Reason:          fmt.Sprintf("Selected by SWRR (weight=%d)", weights[chosen.ID]),
	}, nil
}

func (s *SWRRAccountSelector) SelectNextAfterFailure(
	ctx context.Context,
	failedAccountID string,
	accounts []model.AccountInfo,
	quotas map[string]model.AccountQuotaSnapshot,
	dCtx model.AccountDecisionContext,
) (*model.AccountSelectionDecision, error) {
	// 清理失败账号的会话绑定，避免子代理继续跟随已故障账号。
	if s.sticky != nil {
		s.sticky.InvalidateAccountFamily(failedAccountID, ResolveQuotaFamily(dCtx.ModelID))
	}

	remaining := make([]model.AccountInfo, 0, len(accounts))
	for _, a := range accounts {
		if a.ID != failedAccountID {
			remaining = append(remaining, a)
		}
	}
	if len(remaining) == 0 {
		return nil, fmt.Errorf("no candidate accounts available after failure")
	}

	family := ResolveQuotaFamily(dCtx.ModelID)
	quotaFamily := ResolveQuotaFamily(dCtx.ModelID)
	threshold := s.getThresholdPercent()
	nowSec := time.Now().Unix()

	// 与 CMP 对齐：失败重选时按效用排序，并对临期最优账号施加 2x 权重。
	sorted := SortAccountsByUtility(remaining, quotas, quotaFamily, threshold)
	top := sorted[0]
	var topSnap *model.AccountQuotaSnapshot
	if quotas != nil {
		if v, ok := quotas[top.ID]; ok {
			cp := v
			topSnap = &cp
		}
	}
	hasHighUrgency := !IsNearDeath(top, topSnap, quotaFamily, threshold) &&
		(IsWeeklyUrgent(topSnap, quotaFamily, threshold, nowSec) ||
			(IsFiveHourUrgent(topSnap, quotaFamily, threshold, nowSec) &&
				FiveHourUrgencyScore(topSnap, quotaFamily, nowSec) >= 20.0))

	weights := make(map[string]int, len(remaining))
	for _, acc := range remaining {
		baseMultiplier := 1.0
		if hasHighUrgency && acc.ID == top.ID {
			baseMultiplier = 2.0
		}
		health := 1.0
		if s.telemetry != nil {
			health = clamp(s.telemetry.GetHealthScore(acc.ID, family), 0.01, 1.0)
		}
		w := int(math.Round(baseMultiplier * health * 10.0))
		if w < 1 {
			w = 1
		}
		weights[acc.ID] = w
	}

	chosen := s.step(remaining, weights, family)

	// 失败重选时把新账号绑定到父会话（若有），保证子代理后续跟随。
	if s.sticky != nil && dCtx.SessionID != "" && !dCtx.IsAuxiliaryTask {
		sessionID := dCtx.SessionID
		if dCtx.ParentSessionID != "" {
			sessionID = dCtx.ParentSessionID
		}
		s.sticky.BindSession(sessionID, family, chosen.ID)
	}

	host := ResolveHostAccount(remaining, dCtx)
	return &model.AccountSelectionDecision{
		SelectedAccount: chosen,
		Strategy:        model.StrategyRoundRobin,
		IsRelayed:       IsRelayedAccount(chosen, host),
		Reason:          fmt.Sprintf("Selected by SWRR after failure (weight=%d)", weights[chosen.ID]),
	}, nil
}
