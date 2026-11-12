package pool

import (
	"context"
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// ExtractFamilyQuotaInfo 从快照中提取目标模型族的周配额与 5h 配额
func ExtractFamilyQuotaInfo(snap *model.AccountQuotaSnapshot, family string) (weeklyInfo *model.ModelQuotaInfo, fiveHourInfo *model.ModelQuotaInfo) {
	weeklyInfo = FamilyWeeklyQuota(snap, family)
	fiveHourInfo = pickLowestQuota(FamilyFiveHourQuotas(snap, family))
	return weeklyInfo, fiveHourInfo
}

// AccountSortKey 账号多维排序键
// 与 CMP WeeklyResetPriorityComparator 对齐：
// 耗尽置底 → 未来重置时间升序 → 周余量降序 → 5h 余量降序 → addedAt → id。
type AccountSortKey struct {
	Account           model.AccountInfo
	IsExhausted       bool
	ResetSeconds      int64
	WeeklyRemaining   float64
	FiveHourRemaining float64
	AddedAt           int64
	ID                string
}

// BuildSortKey 构建指定账号与模型族的排序键
func BuildSortKey(acc model.AccountInfo, snap *model.AccountQuotaSnapshot, family string, nowSec int64) AccountSortKey {
	weekly := FamilyWeeklyQuota(snap, family)
	fiveHours := FamilyFiveHourQuotas(snap, family)
	fiveHour := pickLowestQuota(fiveHours)

	isExhausted := false
	if weekly != nil {
		isExhausted = weekly.IsExhausted || weekly.RemainingFraction <= 0
	} else if len(fiveHours) > 0 {
		isExhausted = true
		for _, q := range fiveHours {
			if !q.IsExhausted && q.RemainingFraction > 0 {
				isExhausted = false
				break
			}
		}
	}

	resetSeconds := int64(math.MaxInt64)
	if weekly != nil && weekly.ResetTimeEpochSeconds != nil && *weekly.ResetTimeEpochSeconds > nowSec {
		resetSeconds = *weekly.ResetTimeEpochSeconds - nowSec
	} else {
		for _, q := range fiveHours {
			if q.ResetTimeEpochSeconds != nil && *q.ResetTimeEpochSeconds > nowSec {
				sec := *q.ResetTimeEpochSeconds - nowSec
				if sec < resetSeconds {
					resetSeconds = sec
				}
			}
		}
	}

	fiveHourRem := 0.0
	if fiveHour != nil {
		fiveHourRem = fiveHour.RemainingFraction
	}

	weeklyRem := 0.0
	if weekly != nil {
		weeklyRem = weekly.RemainingFraction
	} else {
		// CMP 在无周配额时用 5h 余量参与周余量比较。
		weeklyRem = fiveHourRem
	}

	return AccountSortKey{
		Account:           acc,
		IsExhausted:       isExhausted,
		ResetSeconds:      resetSeconds,
		WeeklyRemaining:   weeklyRem,
		FiveHourRemaining: fiveHourRem,
		AddedAt:           acc.AddedAt,
		ID:                acc.ID,
	}
}

// SortAccountsByResetPriority 根据周重置优先分与多维平局打破规则排序候选切片
func SortAccountsByResetPriority(accounts []model.AccountInfo, quotas map[string]model.AccountQuotaSnapshot, family string) []model.AccountInfo {
	if len(accounts) <= 1 {
		return accounts
	}

	nowSec := time.Now().Unix()
	keys := make([]AccountSortKey, len(accounts))
	for i, acc := range accounts {
		var snap *model.AccountQuotaSnapshot
		if quotas != nil {
			if s, ok := quotas[acc.ID]; ok {
				snap = &s
			}
		}
		keys[i] = BuildSortKey(acc, snap, family, nowSec)
	}

	sort.SliceStable(keys, func(i, j int) bool {
		// 1. 耗尽账号置底
		if keys[i].IsExhausted != keys[j].IsExhausted {
			return !keys[i].IsExhausted
		}
		// 2. 未来重置时间升序（越早重置越优先；无有效重置时间置底）
		if keys[i].ResetSeconds != keys[j].ResetSeconds {
			return keys[i].ResetSeconds < keys[j].ResetSeconds
		}
		// 3. 周额度剩余比例从大到小
		if keys[i].WeeklyRemaining != keys[j].WeeklyRemaining {
			return keys[i].WeeklyRemaining > keys[j].WeeklyRemaining
		}
		// 4. 5h 剩余比例从大到小
		if keys[i].FiveHourRemaining != keys[j].FiveHourRemaining {
			return keys[i].FiveHourRemaining > keys[j].FiveHourRemaining
		}
		// 5. AddedAt 升序 (早期加入的号优先)
		if keys[i].AddedAt != keys[j].AddedAt {
			return keys[i].AddedAt < keys[j].AddedAt
		}
		// 6. ID 字典序稳定打破平局
		return keys[i].ID < keys[j].ID
	})

	sorted := make([]model.AccountInfo, len(keys))
	for i, k := range keys {
		sorted[i] = k.Account
	}
	return sorted
}

// AccountSelector 各策略独立实现的契约接口
type AccountSelector interface {
	Strategy() model.AccountSelectionStrategy
	SelectAccount(ctx context.Context, accounts []model.AccountInfo, quotas map[string]model.AccountQuotaSnapshot, dCtx model.AccountDecisionContext) (*model.AccountSelectionDecision, error)
	SelectNextAfterFailure(ctx context.Context, failedAccountID string, accounts []model.AccountInfo, quotas map[string]model.AccountQuotaSnapshot, dCtx model.AccountDecisionContext) (*model.AccountSelectionDecision, error)
}

// ResetFirstAccountSelector 周重置优先选择器
type ResetFirstAccountSelector struct {
	servingMapStore
}

func NewResetFirstAccountSelector() *ResetFirstAccountSelector {
	return &ResetFirstAccountSelector{servingMapStore: newServingMapStore()}
}

func (s *ResetFirstAccountSelector) Strategy() model.AccountSelectionStrategy {
	return model.StrategyResetFirst
}

func (s *ResetFirstAccountSelector) SelectAccount(
	ctx context.Context,
	accounts []model.AccountInfo,
	quotas map[string]model.AccountQuotaSnapshot,
	dCtx model.AccountDecisionContext,
) (*model.AccountSelectionDecision, error) {
	if len(accounts) == 0 {
		return nil, fmt.Errorf("no candidate accounts available")
	}

	family := ResolveQuotaFamily(dCtx.ModelID)
	sorted := SortAccountsByResetPriority(accounts, quotas, ResolveQuotaFamily(dCtx.ModelID))

	chosen := sorted[0]
	host := ResolveHostAccount(accounts, dCtx)
	hostID := ResolveHostKey(host, dCtx)
	if hostID != "" {
		if host != nil && chosen.ID == host.ID {
			s.SetServingAccount(hostID, family, "")
		} else {
			s.SetServingAccount(hostID, family, chosen.ID)
		}
	}
	isRelayed := IsRelayedAccount(&chosen, host)

	return &model.AccountSelectionDecision{
		SelectedAccount: &chosen,
		Strategy:        model.StrategyResetFirst,
		IsRelayed:       isRelayed,
		Reason:          "Selected by earliest weekly reset priority",
	}, nil
}

func (s *ResetFirstAccountSelector) SelectNextAfterFailure(
	ctx context.Context,
	failedAccountID string,
	accounts []model.AccountInfo,
	quotas map[string]model.AccountQuotaSnapshot,
	dCtx model.AccountDecisionContext,
) (*model.AccountSelectionDecision, error) {
	var remaining []model.AccountInfo
	for _, a := range accounts {
		if a.ID != failedAccountID {
			remaining = append(remaining, a)
		}
	}
	return s.SelectAccount(ctx, remaining, quotas, dCtx)
}
