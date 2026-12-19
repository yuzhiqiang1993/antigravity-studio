package pool

import (
	"context"
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// ExtractFamilyQuotaInfo 从快照中提取目标模型族的周配额与 5h 配额
func ExtractFamilyQuotaInfo(snap *model.AccountQuotaSnapshot, family string) (weeklyInfo *model.ModelQuotaInfo, fiveHourInfo *model.ModelQuotaInfo) {
	weeklyInfo = FamilyWeeklyQuota(snap, family)
	if bucket := lowestFiveHourBucket(snap, family); bucket != nil {
		fiveHourInfo = new(*bucket)
	}
	return weeklyInfo, fiveHourInfo
}

// AccountSortKey 账号多维排序键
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
	weekly := lowestWeeklyBucket(snap, family)
	var fiveHour *model.ModelQuotaInfo
	anyFiveHourRemaining := false
	resetSeconds := int64(math.MaxInt64)
	visitFiveHourBuckets(snap, family, func(q *model.ModelQuotaInfo) {
		if fiveHour == nil || quotaLess(*q, *fiveHour) {
			fiveHour = q
		}
		if !q.IsExhausted && q.RemainingFraction > 0 {
			anyFiveHourRemaining = true
		}
		if q.ResetTimeEpochSeconds != nil && *q.ResetTimeEpochSeconds > nowSec {
			resetSeconds = min(resetSeconds, *q.ResetTimeEpochSeconds-nowSec)
		}
	})
	isExhausted := fiveHour != nil && !anyFiveHourRemaining
	if weekly != nil {
		isExhausted = weekly.IsExhausted || weekly.RemainingFraction <= 0
		if weekly.ResetTimeEpochSeconds != nil && *weekly.ResetTimeEpochSeconds > nowSec {
			resetSeconds = *weekly.ResetTimeEpochSeconds - nowSec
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
		// 无周配额时用 5h 余量参与周余量比较。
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

func resetBefore(a, b *AccountSortKey) bool {
	// 1. 耗尽账号置底
	if a.IsExhausted != b.IsExhausted {
		return !a.IsExhausted
	}
	// 2. 未来重置时间升序（越早重置越优先；无有效重置时间置底）
	if a.ResetSeconds != b.ResetSeconds {
		return a.ResetSeconds < b.ResetSeconds
	}
	// 3. 周额度剩余比例从大到小
	if a.WeeklyRemaining != b.WeeklyRemaining {
		return a.WeeklyRemaining > b.WeeklyRemaining
	}
	// 4. 5h 剩余比例从大到小
	if a.FiveHourRemaining != b.FiveHourRemaining {
		return a.FiveHourRemaining > b.FiveHourRemaining
	}
	// 5. AddedAt 升序 (早期加入的号优先)
	if a.AddedAt != b.AddedAt {
		return a.AddedAt < b.AddedAt
	}
	// 6. ID 字典序稳定打破平局
	return a.ID < b.ID
}

// 选举只需要第一名，复用预览排序的比较规则，同分时保留输入顺序。
func firstByReset(accounts []model.AccountInfo, quotas map[string]model.AccountQuotaSnapshot, family string) *model.AccountInfo {
	if len(accounts) == 0 {
		return nil
	}
	if len(accounts) == 1 {
		return new(accounts[0])
	}
	now := time.Now().Unix()
	best := BuildSortKey(accounts[0], snapshotForAccount(quotas, accounts[0].ID), family, now)
	for i := 1; i < len(accounts); i++ {
		key := BuildSortKey(accounts[i], snapshotForAccount(quotas, accounts[i].ID), family, now)
		if resetBefore(&key, &best) {
			best = key
		}
	}
	return new(best.Account)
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

	sort.SliceStable(keys, func(i, j int) bool { return resetBefore(&keys[i], &keys[j]) })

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
	chosen := firstByReset(accounts, quotas, family)
	host := ResolveHostAccount(accounts, dCtx)
	hostID := ResolveHostKey(host, dCtx)
	if hostID != "" && !dCtx.IsAuxiliaryTask {
		if host != nil && chosen.ID == host.ID {
			s.SetServingAccount(hostID, family, "")
		} else {
			s.SetServingAccount(hostID, family, chosen.ID)
		}
	}
	isRelayed := IsRelayedAccount(chosen, host)

	return &model.AccountSelectionDecision{
		SelectedAccount: chosen,
		Strategy:        model.StrategyResetFirst,
		IsRelayed:       isRelayed,
		ReasonCode:      model.ReasonResetFirstEarliestWeekly,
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
	remaining := accountsWithoutID(accounts, failedAccountID)
	return s.SelectAccount(ctx, remaining, quotas, dCtx)
}
