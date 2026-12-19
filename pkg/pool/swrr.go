package pool

import (
	"context"
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const (
	swrrInitialFiveHourScore = 35
	swrrRetryFiveHourScore   = 20
)

// SWRRAccountSelector NGINX 平滑加权轮询算法调度器。
//
// 权重公式：
//   - 周紧迫分 = 周剩余比例 * 100 * 86400 / max(距周重置秒数, 60)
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
		thresholdPercent: model.DefaultCandidateMinPercent,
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

// storeSelectorThreshold 写入配额准入阈值。小于等于 0 时使用默认 5%。
func storeSelectorThreshold(mu *sync.Mutex, dst *int, thresholdPercent int) {
	thresholdPercent = model.EffectiveCandidateMinPercent(thresholdPercent)
	mu.Lock()
	*dst = thresholdPercent
	mu.Unlock()
}

func (s *SWRRAccountSelector) SetThresholdPercent(thresholdPercent int) {
	storeSelectorThreshold(&s.mu, &s.thresholdPercent, thresholdPercent)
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

// 首选和失败重选共用临期判定，但对 5h 分数的要求不同。
// 失败重选单独使用临期判定，即使综合分为零也要保留周窗口的加权资格。
func swrrUrgency(
	acc model.AccountInfo,
	quotas map[string]model.AccountQuotaSnapshot,
	family string,
	thresholdPercent int,
	nowSec int64,
	minFiveHourScore float64,
) (score float64, urgent bool) {
	snap, ok := quotas[acc.ID]
	if !ok || !quotaSnapshotAvailable(&snap) || CredentialExpired(acc, &snap) {
		return 0, false
	}
	weekly, fiveHour := lowestWeeklyBucket(&snap, family), lowestFiveHourBucket(&snap, family)
	if quotaWindowsLow(weekly, fiveHour, thresholdPercent) {
		return 0, false
	}

	weeklyUrgent := quotaWindowUrgent(weekly, thresholdPercent, nowSec, weeklyUrgentWindowSeconds)
	if !weeklyUrgent && !quotaWindowUrgent(fiveHour, thresholdPercent, nowSec, fiveHourUrgentWindowSeconds) {
		return 0, false
	}
	fiveHourScore, combinedScore := windowUrgencyScores(weekly, fiveHour, nowSec)
	return combinedScore, weeklyUrgent || fiveHourScore >= minFiveHourScore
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
		combinedScore, urgent := swrrUrgency(acc, quotas, family, thresholdPercent, nowSec, swrrInitialFiveHourScore)
		urgencyBoost := 1.0
		if urgent {
			urgencyBoost = 1.0 + clamp(combinedScore/80.0, 0.0, 1.5)
		}

		healthScore := 1.0
		if s.telemetry != nil {
			healthScore = clamp(s.telemetry.GetHealthScore(acc.ID, family), 0.01, 1.0)
		}

		w := max(int(math.Round(urgencyBoost*healthScore*10.0)), 1)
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

	// 请求候选集可能只是同组的模型权限子集；暂时缺席不能抹掉账号的轮询债务。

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
	weights := s.computeEffectiveWeights(accounts, quotas, family, threshold)
	chosen := s.step(accounts, weights, family)

	// 记录主会话本次分配到的账号，供后续子代理透明跟随。
	if sticky := s.stickySelector(); sticky != nil && dCtx.SessionID != "" && !dCtx.IsAuxiliaryTask && !dCtx.IsSubagent && dCtx.ParentSessionID == "" && !dCtx.PreserveStickyOnModelMismatch {
		sticky.BindSession(dCtx.SessionID, family, chosen.ID)
	}

	host := ResolveHostAccount(accounts, dCtx)
	return &model.AccountSelectionDecision{
		SelectedAccount: chosen,
		Strategy:        model.StrategyRoundRobin,
		IsRelayed:       IsRelayedAccount(chosen, host),
		ReasonCode:      model.ReasonSWRRSelected,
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
	// 清理失败账号的会话绑定，避免子代理继续跟随已故障账号；
	// 单模型能力/权限拒绝时保留该账号在同族其他正常会话上的绑定。
	sticky := s.stickySelector()
	if sticky != nil && !dCtx.ModelScopedFailure {
		sticky.InvalidateAccountFamily(failedAccountID, ResolveQuotaFamily(dCtx.ModelID))
	}

	remaining := accountsWithoutID(accounts, failedAccountID)
	if len(remaining) == 0 {
		return nil, fmt.Errorf("no candidate accounts available after failure")
	}

	family := ResolveQuotaFamily(dCtx.ModelID)
	threshold := s.getThresholdPercent()
	nowSec := time.Now().Unix()

	// 失败重选时按效用排序，并对临期最优账号施加 2x 权重。
	sorted := SortAccountsByUtility(remaining, quotas, family, threshold)
	top := sorted[0]
	_, hasHighUrgency := swrrUrgency(top, quotas, family, threshold, nowSec, swrrRetryFiveHourScore)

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
		w := max(int(math.Round(baseMultiplier*health*10.0)), 1)
		weights[acc.ID] = w
	}

	chosen := s.step(remaining, weights, family)

	// 失败重选时把新账号绑定到父会话（若有），保证子代理后续跟随；
	// 子代理因单模型能力拒绝重选时，不覆写父会话在同族其他模型上的既有绑定。
	preserveSticky := dCtx.PreserveStickyOnModelMismatch || (dCtx.ModelScopedFailure && (dCtx.IsSubagent || dCtx.ParentSessionID != ""))
	if sticky != nil && dCtx.SessionID != "" && !dCtx.IsAuxiliaryTask && !preserveSticky {
		sessionID := dCtx.SessionID
		if dCtx.ParentSessionID != "" {
			sessionID = dCtx.ParentSessionID
		}
		sticky.BindSession(sessionID, family, chosen.ID)
	}

	host := ResolveHostAccount(remaining, dCtx)
	return &model.AccountSelectionDecision{
		SelectedAccount: chosen,
		Strategy:        model.StrategyRoundRobin,
		IsRelayed:       IsRelayedAccount(chosen, host),
		ReasonCode:      model.ReasonSWRRSelectedAfterFailure,
		Reason:          fmt.Sprintf("Selected by SWRR after failure (weight=%d)", weights[chosen.ID]),
	}, nil
}
