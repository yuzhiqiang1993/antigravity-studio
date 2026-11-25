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
	MaxBackoffMs             int64 = 30000           // 30s 最大退避（长周期限流/封禁由 CooldownTracker 独立管控）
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
	lastFailureCode     int
	lastFailureKind     string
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
// 若断路器已处于 OPEN，在途迟滞成功不得冲刷熔断状态。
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
	entry.lastFailureCode = 0
	entry.lastFailureKind = ""
	entry.lastFailureTime = time.Time{}
	entry.halfOpenProbeLeased = false
}

// ConfirmHalfOpenStream 在半开探针收到 HTTP 200 及首个有效流分片时立即将断路器转正为 CLOSED，
// 避免长流式请求持续独占探针阻塞并发请求，并防止流尾偶发断连将半开探针一击打回翻倍 OPEN。
func (cb *AccountCircuitBreaker) ConfirmHalfOpenStream(accountID, family string, generation uint64) (uint64, bool) {
	entry := cb.getEntry(accountID, family)
	entry.mu.Lock()
	defer entry.mu.Unlock()

	if entry.state != model.CircuitBreakerHalfOpen || entry.generation != generation {
		return entry.generation, false
	}
	entry.generation = cb.nextGeneration.Add(1)
	entry.state = model.CircuitBreakerClosed
	entry.consecutiveFailures = 0
	entry.tripCount = 0
	entry.lastFailureCode = 0
	entry.lastFailureKind = ""
	entry.lastFailureTime = time.Time{}
	entry.halfOpenProbeLeased = false
	return entry.generation, true
}

// RecordSoftBypassSuccess 允许在断路器 OPEN 后新发起的软熔断兜底请求在真实成功时主动治愈断路器，
// 但不抢夺其他并发请求正在持有的半开探针租约，也不允许早于最近失败的迟滞请求冲刷状态。
func (cb *AccountCircuitBreaker) RecordSoftBypassSuccess(accountID, family string, startedAt time.Time) {
	entry := cb.getEntry(accountID, family)
	entry.mu.Lock()
	defer entry.mu.Unlock()

	if !startedAt.IsZero() && !entry.lastFailureTime.IsZero() && startedAt.Before(entry.lastFailureTime) {
		return
	}
	if entry.state == model.CircuitBreakerHalfOpen && entry.halfOpenProbeLeased &&
		time.Since(entry.probeLeaseTime) <= time.Duration(ProbeTimeoutSecs)*time.Second {
		return
	}
	entry.generation = cb.nextGeneration.Add(1)
	entry.state = model.CircuitBreakerClosed
	entry.consecutiveFailures = 0
	entry.tripCount = 0
	entry.lastFailureCode = 0
	entry.lastFailureKind = ""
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
	cb.recordFailure(accountID, family, statusCode, strings.TrimSpace(strings.ToLower(failureKind)), generation...)
}

// RecordFailure 记录请求失败 (429 Too Many Requests 或 5xx Server Error)。
// 403 仅由 CooldownTracker 记录长冷却，499（客户端取消）及普通 4xx 不计入断路器。
func (cb *AccountCircuitBreaker) RecordFailure(accountID, family string, statusCode int, generation ...uint64) {
	cb.recordFailure(accountID, family, statusCode, "", generation...)
}

func (cb *AccountCircuitBreaker) recordFailure(accountID, family string, statusCode int, failureKind string, generation ...uint64) {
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
	entry.lastFailureCode = statusCode
	entry.lastFailureKind = failureKind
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

// LastFailureCode 返回该账号在指定调度分组最近一次记录断路器失败的状态码（502 代表上游网络传输中断）。
func (cb *AccountCircuitBreaker) LastFailureCode(accountID, family string) int {
	entry := cb.getEntry(accountID, family)
	entry.mu.Lock()
	defer entry.mu.Unlock()
	return entry.lastFailureCode
}

// CanSoftBypassTransportFailure 在同一把锁内判断是否允许对该账号分组执行网络传输故障软放行：
// 仅当断路器处于未到期的 OPEN 态且触发原因为明确的 upstream_transport（无上游 HTTP 响应）时返回 true；
// 上游真实返回的 HTTP 502、已进入 HALF_OPEN（尤其是半开单探针被占用时）或 CLOSED 一律返回 false。
func (cb *AccountCircuitBreaker) CanSoftBypassTransportFailure(accountID, family string) bool {
	entry := cb.getEntry(accountID, family)
	entry.mu.Lock()
	defer entry.mu.Unlock()
	return entry.state == model.CircuitBreakerOpen &&
		time.Now().Before(entry.nextRetryTime) &&
		entry.lastFailureKind == "upstream_transport"
}

// IsBlockedByTransportFailure 在同一把锁内判断该账号分组当前是否被断路器拦截，以及是否源于 upstream_transport。
func (cb *AccountCircuitBreaker) IsBlockedByTransportFailure(accountID, family string) (blocked bool, transportInduced bool) {
	entry := cb.getEntry(accountID, family)
	entry.mu.Lock()
	defer entry.mu.Unlock()
	now := time.Now()
	switch entry.state {
	case model.CircuitBreakerOpen:
		if now.Before(entry.nextRetryTime) {
			return true, entry.lastFailureKind == "upstream_transport"
		}
		return false, false
	case model.CircuitBreakerHalfOpen:
		if entry.halfOpenProbeLeased && now.Sub(entry.probeLeaseTime) <= time.Duration(ProbeTimeoutSecs)*time.Second {
			return true, entry.lastFailureKind == "upstream_transport"
		}
		return false, false
	default:
		return false, false
	}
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

// ResetAll 清空全部断路器记录
func (cb *AccountCircuitBreaker) ResetAll() {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	cb.entries = make(map[string]*breakerEntry)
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
