package pool

import (
	"math"
	"math/rand"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

const (
	BaseBackoffMs            int64 = 5000            // 5s 基础退避
	MaxBackoffMs             int64 = 300000          // 5m 最大退避
	FailuresToTrip           int   = 3               // 连续 3 次 429/5xx 触发熔断
	ProbeTimeoutSecs         int64 = 30              // 半开探针超时时间 (秒)
	FailureResetIdleWindow         = 3 * time.Minute // CLOSED 态超过该时间无新失败则归零连续失败计数
	TripCountDecayIdleWindow       = 5 * time.Minute // 上次退避到期后超过该时间再遇失败则归零历史 tripCount
)

// breakerEntry 单账号在单模型族下的断路器状态记录
type breakerEntry struct {
	mu                  sync.Mutex
	state               model.CircuitBreakerState
	consecutiveFailures int
	tripCount           int
	lastFailureTime     time.Time
	nextRetryTime       time.Time
	halfOpenProbeLeased bool
	probeLeaseTime      time.Time
	generation          uint64
}

// AccountCircuitBreaker 三态断路器 (CLOSED, OPEN, HALF_OPEN)
type AccountCircuitBreaker struct {
	mu             sync.RWMutex
	entries        map[string]*breakerEntry // key: accountID + ":" + family
	rng            *rand.Rand
	rngMu          sync.Mutex
	nextGeneration atomic.Uint64
}

func NewAccountCircuitBreaker() *AccountCircuitBreaker {
	return &AccountCircuitBreaker{
		entries: make(map[string]*breakerEntry),
		rng:     rand.New(rand.NewSource(time.Now().UnixNano())),
	}
}

func (cb *AccountCircuitBreaker) getEntry(accountID, family string) *breakerEntry {
	if family == "" {
		family = "gemini"
	}
	key := accountID + ":" + family

	cb.mu.RLock()
	entry, exists := cb.entries[key]
	cb.mu.RUnlock()
	if exists {
		return entry
	}

	cb.mu.Lock()
	defer cb.mu.Unlock()
	if entry, exists = cb.entries[key]; exists {
		return entry
	}
	entry = &breakerEntry{
		state:      model.CircuitBreakerClosed,
		generation: cb.nextGeneration.Add(1),
	}
	cb.entries[key] = entry
	return entry
}

// CanAcquireLease 检查该账号是否可被调度执行。若处于 HALF_OPEN 且 dryRun=false，原子抢占单探针许可证
func (cb *AccountCircuitBreaker) CanAcquireLease(accountID, family string, dryRun bool) bool {
	_, ok := cb.acquireLease(accountID, family, dryRun)
	return ok
}

// AcquireLease returns the reservation from the same critical section that grants it.
func (cb *AccountCircuitBreaker) AcquireLease(accountID, group string) (*model.RelayReservation, bool) {
	return cb.acquireLease(accountID, group, false)
}

func (cb *AccountCircuitBreaker) acquireLease(accountID, family string, dryRun bool) (*model.RelayReservation, bool) {
	entry := cb.getEntry(accountID, family)
	entry.mu.Lock()
	defer entry.mu.Unlock()

	now := time.Now()

	switch entry.state {
	case model.CircuitBreakerClosed:
		return &model.RelayReservation{AccountID: accountID, SchedulingGroup: family, Generation: entry.generation}, true

	case model.CircuitBreakerOpen:
		if now.Before(entry.nextRetryTime) {
			return nil, false
		}
		// 退避时间已到，自动转移至 HALF_OPEN
		entry.state = model.CircuitBreakerHalfOpen
		entry.halfOpenProbeLeased = false
		fallthrough

	case model.CircuitBreakerHalfOpen:
		// 检查之前的探针是否超时
		if entry.halfOpenProbeLeased && now.Sub(entry.probeLeaseTime) > time.Duration(ProbeTimeoutSecs)*time.Second {
			entry.halfOpenProbeLeased = false
		}

		if !entry.halfOpenProbeLeased {
			if !dryRun {
				entry.halfOpenProbeLeased = true
				entry.probeLeaseTime = now
				entry.generation = cb.nextGeneration.Add(1)
			}
			return &model.RelayReservation{AccountID: accountID, SchedulingGroup: family, Generation: entry.generation}, true
		}
		return nil, false

	default:
		return &model.RelayReservation{AccountID: accountID, SchedulingGroup: family, Generation: entry.generation}, true
	}
}

// RecordSuccess 记录请求成功 (200 OK)。
// 与 CMP 对齐：若断路器已处于 OPEN，在途迟滞成功不得冲刷熔断状态。
func (cb *AccountCircuitBreaker) RecordSuccess(accountID, family string, generation ...uint64) {
	entry := cb.getEntry(accountID, family)
	entry.mu.Lock()
	defer entry.mu.Unlock()

	if entry.state == model.CircuitBreakerOpen || (len(generation) > 0 && generation[0] != entry.generation) {
		return
	}
	if entry.state == model.CircuitBreakerHalfOpen {
		entry.generation = cb.nextGeneration.Add(1)
	}

	entry.state = model.CircuitBreakerClosed
	entry.consecutiveFailures = 0
	entry.tripCount = 0
	entry.lastFailureTime = time.Time{}
	entry.halfOpenProbeLeased = false
}

// IsNonAccountFailureKind 判断失败归因是否属于非账号原因（上下文超限、客户端取消、下游错误、服务端全局算力过载）。
// 这类失败与账号自身配额或可用性无关，不得触发账号断路器失败计数或账号异常标记。
func IsNonAccountFailureKind(failureKind string) bool {
	switch strings.TrimSpace(strings.ToLower(failureKind)) {
	case "context_overflow", "client_cancelled", "downstream_error", "server_overloaded":
		return true
	default:
		return false
	}
}

// RecordAttemptFailure 结合 HTTP 状态码与失败归因记录断路器失败计数；
// 对 context_overflow、客户端取消（499 / client_cancelled）、下游写入失败与服务端全局算力过载显式豁免，防止误判熔断。
func (cb *AccountCircuitBreaker) RecordAttemptFailure(accountID, family string, statusCode int, failureKind string, generation ...uint64) {
	if statusCode == 499 || IsNonAccountFailureKind(failureKind) {
		return
	}
	cb.RecordFailure(accountID, family, statusCode, generation...)
}

// RecordFailure 记录请求失败 (429 Too Many Requests 或 5xx Server Error)。
// 403 仅由 CooldownTracker 记录长冷却，499（客户端取消）及普通 4xx 不计入断路器（对齐 CMP）。
func (cb *AccountCircuitBreaker) RecordFailure(accountID, family string, statusCode int, generation ...uint64) {
	if statusCode == 499 || (statusCode != 429 && (statusCode < 500 || statusCode > 599)) {
		return
	}

	entry := cb.getEntry(accountID, family)
	entry.mu.Lock()
	defer entry.mu.Unlock()

	// 已经 OPEN 时，后续在途失败不再重复递增 tripCount / 延长退避。
	if entry.state == model.CircuitBreakerOpen || (len(generation) > 0 && generation[0] != entry.generation) {
		return
	}

	now := time.Now()
	// 长期未收到成功请求的备用账号（如 RESET_FIRST / FAILOVER_RELAY）不应跨越数小时累加历史偶发失败。
	if entry.state == model.CircuitBreakerClosed &&
		!entry.lastFailureTime.IsZero() && now.Sub(entry.lastFailureTime) > FailureResetIdleWindow {
		entry.consecutiveFailures = 0
		entry.tripCount = 0
	} else if entry.state == model.CircuitBreakerHalfOpen &&
		!entry.nextRetryTime.IsZero() && now.Sub(entry.nextRetryTime) > TripCountDecayIdleWindow {
		entry.tripCount = 0
	}
	entry.lastFailureTime = now
	entry.consecutiveFailures++

	if entry.state == model.CircuitBreakerHalfOpen || entry.consecutiveFailures >= FailuresToTrip {
		entry.state = model.CircuitBreakerOpen
		entry.generation = cb.nextGeneration.Add(1)
		entry.tripCount++
		entry.halfOpenProbeLeased = false

		backoffMs := cb.CalculateBackoffMs(entry.tripCount)
		entry.nextRetryTime = now.Add(time.Duration(backoffMs) * time.Millisecond)
	}
}

// Unreserved legacy attempts may observe a closed breaker, but must never adopt
// a half-open probe belonging to another request.
func (cb *AccountCircuitBreaker) closedReservation(accountID, group string) *model.RelayReservation {
	entry := cb.getEntry(accountID, group)
	entry.mu.Lock()
	defer entry.mu.Unlock()
	if entry.state != model.CircuitBreakerClosed {
		return nil
	}
	return &model.RelayReservation{AccountID: accountID, SchedulingGroup: group, Generation: entry.generation}
}

// ReleaseLease releases a probe on outcomes that do not trip or close the breaker.
func (cb *AccountCircuitBreaker) ReleaseLease(accountID, group string, generation ...uint64) {
	entry := cb.getEntry(accountID, group)
	entry.mu.Lock()
	defer entry.mu.Unlock()
	if len(generation) == 0 || generation[0] == entry.generation {
		entry.halfOpenProbeLeased = false
	}
}

// CalculateBackoffMs 导出计算退避时长的辅助方法
func (cb *AccountCircuitBreaker) CalculateBackoffMs(tripCount int) int64 {
	tripCount = max(tripCount, 1)

	// 5000 * 2^(tripCount - 1), capped at 300000
	shift := min(tripCount-1, 10)
	raw := min(float64(BaseBackoffMs)*math.Pow(2, float64(shift)), float64(MaxBackoffMs))

	// Jitter: ±20%
	cb.rngMu.Lock()
	factor := (cb.rng.Float64()*0.4 - 0.2) // [-0.2, 0.2]
	cb.rngMu.Unlock()

	jittered := max(raw*(1.0+factor), 1)
	return int64(jittered)
}

// GetState 获取账号断路器的当前状态信息
func (cb *AccountCircuitBreaker) GetState(accountID, family string) (model.CircuitBreakerState, int, time.Time) {
	entry := cb.getEntry(accountID, family)
	entry.mu.Lock()
	defer entry.mu.Unlock()

	if entry.state == model.CircuitBreakerOpen && time.Now().After(entry.nextRetryTime) {
		entry.state = model.CircuitBreakerHalfOpen
		entry.halfOpenProbeLeased = false
	}
	return entry.state, entry.consecutiveFailures, entry.nextRetryTime
}

// RemainingOpenWait 返回断路器从 OPEN 转入 HALF_OPEN 所需的剩余等待时间。
// 若处于 HALF_OPEN 且单探针正被并发占用（未超时），返回 (0, false)。
func (cb *AccountCircuitBreaker) RemainingOpenWait(accountID, family string) (time.Duration, bool) {
	entry := cb.getEntry(accountID, family)
	entry.mu.Lock()
	defer entry.mu.Unlock()

	now := time.Now()
	switch entry.state {
	case model.CircuitBreakerOpen:
		if now.Before(entry.nextRetryTime) {
			return entry.nextRetryTime.Sub(now), true
		}
		return 0, true
	case model.CircuitBreakerHalfOpen:
		if entry.halfOpenProbeLeased && now.Sub(entry.probeLeaseTime) <= time.Duration(ProbeTimeoutSecs)*time.Second {
			return 0, false
		}
		return 0, true
	default:
		return 0, true
	}
}

// Reset 清除指定账号断路器记录
func (cb *AccountCircuitBreaker) Reset(accountID string) {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	for k := range cb.entries {
		if k == accountID || len(k) > len(accountID) && k[:len(accountID)+1] == accountID+":" {
			delete(cb.entries, k)
		}
	}
}

// ResetAll 清空全部断路器记录（1:1 对齐 CMP AccountCircuitBreaker.resetAll）
func (cb *AccountCircuitBreaker) ResetAll() {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	cb.entries = make(map[string]*breakerEntry)
}

// CooldownTracker 429 冷却与退避追踪器（模型族细粒度分片，1:1 对齐 CMP AccountCooldownTracker）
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

// MarkCooldown 针对指定账号标记冷却。若指定了模型族，则仅冷却该模型族调用（对齐 CMP rateLimitExpirations）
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

// Clear 清空全部冷却倒计时与配额版本锁，并复位关联的断路器（1:1 对齐 CMP AccountCooldownTracker.clear）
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
// 与 CMP cleanRecoveredExpirations 对齐：时间窗已过 + 快照非错误 + 版本已前进 + 配额健康，四者同时满足才解锁。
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
		if len(buckets) == 0 {
			return false
		}
		// Ordinary recovery needs fresh positive balances, not reset metadata.
		for _, q := range buckets {
			if q.Disabled || q.IsExhausted || !isFiniteFraction(q.RemainingFraction) || q.RemainingFraction <= 0 {
				return false
			}
		}
		// Thresholds belong to selection: a recovered low positive pool may still
		// be used by Sticky/RR's relaxed tier, but never by a strict strategy.
		return true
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

func appendUniqueScope(out map[string][]string, accountID, scope string) {
	if accountID == "" {
		return
	}
	normalized := strings.ToLower(strings.TrimSpace(scope))
	if normalized == "" || normalized == "default" {
		normalized = "*"
	}
	if slices.Contains(out[accountID], normalized) {
		return
	}
	out[accountID] = append(out[accountID], normalized)
}

func splitAccountScopeKey(key string) (accountID, scope string) {
	if idx := strings.IndexByte(key, ':'); idx > 0 {
		return key[:idx], key[idx+1:]
	}
	return key, "*"
}

// BlockedFamiliesByAccount 返回当前因断路器处于 OPEN 或半开单探针占满而不可用的模型族集合。
func (cb *AccountCircuitBreaker) BlockedFamiliesByAccount(now time.Time) map[string][]string {
	out := make(map[string][]string)
	if cb == nil {
		return out
	}
	type item struct {
		key   string
		entry *breakerEntry
	}
	cb.mu.RLock()
	items := make([]item, 0, len(cb.entries))
	for k, e := range cb.entries {
		items = append(items, item{key: k, entry: e})
	}
	cb.mu.RUnlock()

	probeWindow := time.Duration(ProbeTimeoutSecs) * time.Second
	for _, it := range items {
		accountID, family := splitAccountScopeKey(it.key)
		it.entry.mu.Lock()
		blocked := (it.entry.state == model.CircuitBreakerOpen && now.Before(it.entry.nextRetryTime)) ||
			(it.entry.state == model.CircuitBreakerHalfOpen && it.entry.halfOpenProbeLeased && now.Sub(it.entry.probeLeaseTime) <= probeWindow)
		it.entry.mu.Unlock()
		if blocked {
			appendUniqueScope(out, accountID, family)
		}
	}
	for accountID := range out {
		sort.Strings(out[accountID])
	}
	return out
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
