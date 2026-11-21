package pool

import (
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// CooldownTracker 429 冷却与退避追踪器（模型族细粒度分片）
type CooldownTracker struct {
	mu                sync.RWMutex
	cooldowns         map[string]time.Time // key: accountID 或 accountID + ":" + family
	exhaustedVersions map[string]int64     // 429 时的配额快照版本（fetchedAt），key 同上
	breaker           *AccountCircuitBreaker
}

func NewCooldownTracker() *CooldownTracker {
	return &CooldownTracker{
		cooldowns:         make(map[string]time.Time),
		exhaustedVersions: make(map[string]int64),
	}
}

// SetCircuitBreaker 绑定断路器，使配额恢复时可以同步复位对应模型族状态。
func (ct *CooldownTracker) SetCircuitBreaker(breaker *AccountCircuitBreaker) {
	ct.mu.Lock()
	defer ct.mu.Unlock()
	ct.breaker = breaker
}

func cooldownKey(accountID, family string) string {
	if family == "" {
		return accountID
	}
	return accountID + ":" + strings.ToLower(family)
}

// MarkCooldown 针对指定账号标记冷却。若指定了模型族，则仅冷却该模型族调用
func (ct *CooldownTracker) MarkCooldown(accountID string, duration time.Duration, family ...string) {
	ct.mu.Lock()
	defer ct.mu.Unlock()
	key := accountID
	if len(family) > 0 && family[0] != "" {
		key = cooldownKey(accountID, family[0])
	}
	if duration <= 0 {
		delete(ct.cooldowns, key)
		return
	}
	ct.cooldowns[key] = time.Now().Add(duration)
}

// Record429 记录 429：写入冷却截止时间与配额版本锁。
// 版本锁保证即便时间冷却结束，也必须等到更新的健康配额快照才能恢复调度，
// 避免“冷却一过立刻又被同一耗尽账号打崩”的振荡。
func (ct *CooldownTracker) Record429(accountID, family string, duration time.Duration, fetchedAt int64) {
	var until time.Time
	if duration > 0 {
		until = time.Now().Add(duration)
	}
	ct.record429Until(accountID, family, until, fetchedAt)
}

func (ct *CooldownTracker) record429Until(accountID, family string, until time.Time, fetchedAt int64) {
	ct.mu.Lock()
	defer ct.mu.Unlock()
	key := cooldownKey(accountID, family)
	if until.After(ct.cooldowns[key]) {
		ct.cooldowns[key] = until
	}
	if previous, ok := ct.exhaustedVersions[key]; !ok || fetchedAt > previous {
		ct.exhaustedVersions[key] = fetchedAt
	}
}

// RecordForbidden 记录 403：保留长冷却，但不写入配额版本锁。
func (ct *CooldownTracker) RecordForbidden(accountID, family string, duration time.Duration) {
	ct.mu.Lock()
	defer ct.mu.Unlock()
	if duration > 0 {
		ct.cooldowns[cooldownKey(accountID, family)] = time.Now().Add(duration)
	}
}

func (ct *CooldownTracker) ClearCooldown(accountID string) {
	ct.mu.Lock()
	defer ct.mu.Unlock()
	prefix := accountID + ":"
	for k := range ct.cooldowns {
		if k == accountID || strings.HasPrefix(k, prefix) {
			delete(ct.cooldowns, k)
		}
	}
	for k := range ct.exhaustedVersions {
		if k == accountID || strings.HasPrefix(k, prefix) {
			delete(ct.exhaustedVersions, k)
		}
	}
}

// Clear 清空全部冷却倒计时与配额版本锁，并复位关联的断路器
func (ct *CooldownTracker) Clear() {
	ct.mu.Lock()
	ct.cooldowns = make(map[string]time.Time)
	ct.exhaustedVersions = make(map[string]int64)
	breaker := ct.breaker
	ct.mu.Unlock()
	if breaker != nil {
		breaker.ResetAll()
	}
}

// HasQuotaExhaustionLock 仅检查指定额度作用域的版本锁，不继承全局或 default 锁。
func (ct *CooldownTracker) HasQuotaExhaustionLock(accountID, scope string) bool {
	ct.mu.RLock()
	defer ct.mu.RUnlock()
	_, ok := ct.exhaustedVersions[cooldownKey(accountID, "quota/"+scope)]
	return ok
}

// IsCoolingDown 检查账号是否处于冷却期（支持模型族隔离）。
// 时间窗未过，或仍存在未清理的配额版本锁，都视为不可调度。
func (ct *CooldownTracker) IsCoolingDown(accountID string, family ...string) bool {
	ct.mu.RLock()
	defer ct.mu.RUnlock()
	now := time.Now()

	// 1. 若检查指定模型族，看特定模型族冷却或全局冷却
	if len(family) > 0 && family[0] != "" {
		famKey := cooldownKey(accountID, family[0])
		if until, ok := ct.cooldowns[famKey]; ok && now.Before(until) {
			return true
		}
		if until, ok := ct.cooldowns[accountID]; ok && now.Before(until) {
			return true
		}
		if _, ok := ct.exhaustedVersions[famKey]; ok {
			return true
		}
		if _, ok := ct.exhaustedVersions[accountID+":default"]; ok {
			return true
		}
		if _, ok := ct.exhaustedVersions[accountID]; ok {
			return true
		}
		return false
	}

	// 2. 未指定模型族时，检查是否存在任意有效冷却（全局或任一模型族）
	prefix := accountID + ":"
	for k, until := range ct.cooldowns {
		if (k == accountID || strings.HasPrefix(k, prefix)) && now.Before(until) {
			return true
		}
	}
	for k := range ct.exhaustedVersions {
		if k == accountID || strings.HasPrefix(k, prefix) {
			return true
		}
	}
	return false
}

// CleanRecovered 在配额快照更新后扫描并解除已恢复健康的冷却与版本锁。
// 时间窗已过 + 快照非错误 + 版本已前进 + 配额健康，四者同时满足才解锁。
func (ct *CooldownTracker) CleanRecovered(quotas map[string]model.AccountQuotaSnapshot, thresholdPercent int) {
	now := time.Now()

	type recoveredEntry struct {
		accountID string
		family    string
	}
	var recovered []recoveredEntry

	ct.mu.Lock()
	// 同步清理已到期且不带配额版本锁的孤儿冷却记录（如 MarkCooldown / RecordForbidden），防止 map 无界膨胀。
	for key, until := range ct.cooldowns {
		if _, hasVersionLock := ct.exhaustedVersions[key]; !hasVersionLock && !now.Before(until) {
			delete(ct.cooldowns, key)
		}
	}
	breaker := ct.breaker
	if len(quotas) > 0 {
		for key, failedVersion := range ct.exhaustedVersions {
			if until, ok := ct.cooldowns[key]; ok && now.Before(until) {
				continue
			}

			accountID, family := splitCooldownKey(key)
			snap, ok := quotas[accountID]
			if !ok || snap.IsError || snap.IsForbidden {
				continue
			}
			if snap.FetchedAt <= failedVersion {
				continue
			}
			if !quotasHealthyForFamily(&snap, family, thresholdPercent) {
				continue
			}

			delete(ct.exhaustedVersions, key)
			delete(ct.cooldowns, key)
			if breaker != nil && !strings.HasPrefix(family, "quota/") {
				recovered = append(recovered, recoveredEntry{accountID: accountID, family: family})
			}
		}
	}
	ct.mu.Unlock()

	for _, item := range recovered {
		breaker.RecordSuccess(item.accountID, item.family)
	}
}

func splitCooldownKey(key string) (accountID, family string) {
	if idx := strings.LastIndex(key, ":"); idx > 0 {
		return key[:idx], key[idx+1:]
	}
	return key, "default"
}

func quotasHealthyForFamily(snap *model.AccountQuotaSnapshot, family string, thresholdPercent int) bool {
	if snap == nil {
		return false
	}
	if scope, ok := strings.CutPrefix(family, "quota/"); ok {
		// An independent pool disappearing must not recover from shared Gemini evidence.
		if scope == model.QuotaGroupGeminiArgon {
			return hasIndependentArgonQuota(snap) && eligibleArgonQuota(snap, 0, time.Now().Unix())
		}
		buckets := FamilyFiveHourQuotas(snap, scope)
		if weekly := FamilyWeeklyQuota(snap, scope); weekly != nil {
			buckets = append(buckets, *weekly)
		}
		// Recovery needs positive balances, not the thresholds or reset metadata used for selection.
		return allQuotaBalancesPositive(buckets)
	}
	thresholdFraction := float64(effectiveCandidateMinPercent(thresholdPercent)) / 100.0

	var checks []model.ModelQuotaInfo
	if family == "default" {
		// 全局检查：所有分组桶 + 模型桶
		for _, g := range snap.Groups {
			checks = append(checks, g.Buckets...)
		}
		checks = append(checks, snap.Models...)
	} else {
		if weekly := FamilyWeeklyQuota(snap, family); weekly != nil {
			checks = append(checks, *weekly)
		}
		checks = append(checks, FamilyFiveHourQuotas(snap, family)...)
	}

	if len(checks) == 0 {
		return false
	}
	for _, q := range checks {
		// 周窗口只要求非零；5h（及旧快照未标记窗口的桶）使用实际余量判断阈值。
		minimum := thresholdFraction
		if q.Window == model.QuotaWindowWeekly {
			minimum = 0
		}
		if q.IsExhausted || !isFiniteFraction(q.RemainingFraction) || q.RemainingFraction <= minimum {
			return false
		}
	}
	return true
}

func (ct *CooldownTracker) GetThawTime(accountID string, family ...string) (time.Time, bool) {
	ct.mu.RLock()
	defer ct.mu.RUnlock()
	if len(family) > 0 && family[0] != "" {
		famKey := accountID + ":" + strings.ToLower(family[0])
		if until, ok := ct.cooldowns[famKey]; ok {
			return until, true
		}
	}
	until, ok := ct.cooldowns[accountID]
	return until, ok
}

// RemainingTransientCooldown 返回账号在指定模型族上的瞬时冷却剩余时长。
// 若存在配额耗尽版本锁（exhaustedVersions），单纯等待时间无法解冻，返回 (0, false)。
func (ct *CooldownTracker) RemainingTransientCooldown(accountID, family string) (time.Duration, bool) {
	ct.mu.RLock()
	defer ct.mu.RUnlock()

	famKey := cooldownKey(accountID, family)
	if family != "" {
		if _, ok := ct.exhaustedVersions[famKey]; ok {
			return 0, false
		}
		if _, ok := ct.exhaustedVersions[accountID+":default"]; ok {
			return 0, false
		}
	}
	if _, ok := ct.exhaustedVersions[accountID]; ok {
		return 0, false
	}

	now := time.Now()
	var latest time.Time
	if family != "" {
		if until, ok := ct.cooldowns[famKey]; ok && until.After(latest) {
			latest = until
		}
	}
	if until, ok := ct.cooldowns[accountID]; ok && until.After(latest) {
		latest = until
	}
	if latest.After(now) {
		return latest.Sub(now), true
	}
	return 0, true
}

// ActiveScopesByAccount 返回各账号当前有效的冷却或配额版本锁作用域（"*" 表示全局，否则为分组/quota/model 作用域）。
func (ct *CooldownTracker) ActiveScopesByAccount(now time.Time) map[string][]string {
	out := make(map[string][]string)
	if ct == nil {
		return out
	}
	ct.mu.RLock()
	for key, until := range ct.cooldowns {
		if now.Before(until) {
			accountID, scope := splitAccountScopeKey(key)
			appendUniqueScope(out, accountID, scope)
		}
	}
	for key := range ct.exhaustedVersions {
		accountID, scope := splitAccountScopeKey(key)
		appendUniqueScope(out, accountID, scope)
	}
	ct.mu.RUnlock()
	for accountID := range out {
		sort.Strings(out[accountID])
	}
	return out
}
