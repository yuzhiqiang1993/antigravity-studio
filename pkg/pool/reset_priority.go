package pool

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// CalculateWeeklyResetScore 根据周重置剩余秒数计算优先分 (Use-it-or-lose-it)
// Score = 100.0 * (86400.0 / (86400.0 + Δt))
func CalculateWeeklyResetScore(secondsUntilReset int64) float64 {
	if secondsUntilReset <= 0 {
		return 100.0
	}
	deltaT := float64(secondsUntilReset)
	return 100.0 * (86400.0 / (86400.0 + deltaT))
}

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
	mu      sync.Mutex
	serving map[string]string // key: hostID + ":" + family
}

func NewResetFirstAccountSelector() *ResetFirstAccountSelector {
	return &ResetFirstAccountSelector{
		serving: make(map[string]string),
	}
}

// GetServingAccount 获取宿主主号针对指定模型族当前选出的服务账号 ID。
func (s *ResetFirstAccountSelector) GetServingAccount(hostID, family string) string {
	if hostID == "" {
		return ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.serving[servingKey(hostID, family)]
}

// SetServingAccount 更新宿主主号的代跑映射。
func (s *ResetFirstAccountSelector) SetServingAccount(hostID, family, servingID string) {
	if hostID == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	key := servingKey(hostID, family)
	if servingID == "" || servingID == hostID {
		delete(s.serving, key)
		return
	}
	s.serving[key] = servingID
}

// Clear 清空全部代跑映射。
func (s *ResetFirstAccountSelector) Clear() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.serving = make(map[string]string)
}

// GetServingMap 返回内部映射副本 (key: hostID:family, value: servingID)
func (s *ResetFirstAccountSelector) GetServingMap() map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	res := make(map[string]string, len(s.serving))
	for k, v := range s.serving {
		res[k] = v
	}
	return res
}

// GetHostServingAccounts 返回宿主到当前代跑号的映射 (key: hostID, value: servingID)
func (s *ResetFirstAccountSelector) GetHostServingAccounts() map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	res := make(map[string]string)
	for k, v := range s.serving {
		hostID := k
		if idx := strings.Index(k, ":"); idx != -1 {
			hostID = k[:idx]
		}
		res[hostID] = v
	}
	return res
}

// GetAllServingAccountIDs 返回当前正在承担代跑职责的所有账号 ID（去重）
func (s *ResetFirstAccountSelector) GetAllServingAccountIDs() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	seen := make(map[string]bool)
	var res []string
	for _, v := range s.serving {
		if v != "" && !seen[v] {
			seen[v] = true
			res = append(res, v)
		}
	}
	return res
}

// GetActiveRelayAssignments 返回结构化的代跑分配记录列表
func (s *ResetFirstAccountSelector) GetActiveRelayAssignments() []model.RelayServingAssignment {
	s.mu.Lock()
	defer s.mu.Unlock()
	var res []model.RelayServingAssignment
	for k, v := range s.serving {
		if v == "" {
			continue
		}
		hostID := k
		family := "gemini"
		if idx := strings.Index(k, ":"); idx != -1 {
			hostID = k[:idx]
			family = k[idx+1:]
		}
		res = append(res, model.RelayServingAssignment{
			HostAccountID:    hostID,
			ServingAccountID: v,
			Family:           ResolveModelFamily(family),
			SchedulingGroup:  family,
		})
	}
	return res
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
