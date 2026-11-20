package pool

import (
	"math"
	"strings"
	"sync"
	"time"
)

type accountStats struct {
	ewmaLatencyMs                float64
	ewmaSuccessRate              float64
	lastObservationTime          time.Time
	observationCount             int64
	consecutiveTransportFailures int
	totalTransportFailures       int64
	totalAuthFailures            int64
}

// AccountRiskSummary 描述账号近期的网络代理与凭据风险遥测摘要。
type AccountRiskSummary struct {
	AccountID                    string
	EWMALatencyMs                float64
	EWMASuccessRate              float64
	ConsecutiveTransportFailures int
	TotalTransportFailures       int64
	TotalAuthFailures            int64
	HasProxyRisk                 bool
}

const proxyRiskConsecutiveTransportThreshold = 3

// DefaultBaselineLatencyMs 与 CMP AccountTelemetryTracker 对齐的基线延迟。
const DefaultBaselineLatencyMs = 400.0

// AccountTelemetryTracker EWMA 遥测性能追踪器
type AccountTelemetryTracker struct {
	mu    sync.RWMutex
	stats map[string]*accountStats
}

func NewAccountTelemetryTracker() *AccountTelemetryTracker {
	return &AccountTelemetryTracker{
		stats: make(map[string]*accountStats),
	}
}

func clamp(val, minVal, maxVal float64) float64 {
	if val < minVal {
		return minVal
	}
	if val > maxVal {
		return maxVal
	}
	return val
}

// RecordObservation 记录一次请求执行结果（耗时与是否成功）。
// 与 CMP 对齐：首次观测以 baseline 400ms / 100% 成功率为起点，按 alpha 平滑纳入，
// 避免首请求直接把历史基线冲成瞬时值。
func (t *AccountTelemetryTracker) RecordObservation(accountID string, durationMs int64, isSuccess bool, group ...string) {
	if accountID == "" {
		return
	}
	if len(group) > 0 && group[0] != "" {
		t.recordObservation(accountID+":"+group[0], durationMs, isSuccess)
	}
	t.recordObservation(accountID, durationMs, isSuccess)
}

func (t *AccountTelemetryTracker) recordObservation(accountID string, durationMs int64, isSuccess bool) {
	if accountID == "" {
		return
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	now := time.Now()
	s, exists := t.stats[accountID]
	if !exists {
		s = &accountStats{
			ewmaLatencyMs:       DefaultBaselineLatencyMs,
			ewmaSuccessRate:     1.0,
			lastObservationTime: now,
		}
		t.stats[accountID] = s
	}

	// 计算时间衰减因子 alpha
	deltaSeconds := max(now.Sub(s.lastObservationTime).Seconds(), 0.001)

	alpha := clamp(1.0-math.Exp(-deltaSeconds/60.0), 0.05, 0.5)

	// 更新 EWMA 延迟
	s.ewmaLatencyMs = alpha*float64(durationMs) + (1.0-alpha)*s.ewmaLatencyMs

	// 更新 EWMA 成功率
	obsSR := 0.0
	if isSuccess {
		obsSR = 1.0
	}
	s.ewmaSuccessRate = alpha*obsSR + (1.0-alpha)*s.ewmaSuccessRate

	s.lastObservationTime = now
	s.observationCount++
	if isSuccess {
		s.consecutiveTransportFailures = 0
	}
}

// RecordFailureSignal 记录代理传输异常或鉴权/封禁风险信号，返回当前连续传输故障次数。
func (t *AccountTelemetryTracker) RecordFailureSignal(accountID, signalKind string) int {
	if accountID == "" {
		return 0
	}
	t.mu.Lock()
	defer t.mu.Unlock()

	now := time.Now()
	s, exists := t.stats[accountID]
	if !exists {
		s = &accountStats{
			ewmaLatencyMs:       DefaultBaselineLatencyMs,
			ewmaSuccessRate:     1.0,
			lastObservationTime: now,
		}
		t.stats[accountID] = s
	}
	switch strings.ToLower(strings.TrimSpace(signalKind)) {
	case "transport":
		s.consecutiveTransportFailures++
		s.totalTransportFailures++
	case "auth":
		s.totalAuthFailures++
	}
	return s.consecutiveTransportFailures
}

// GetRiskSummary 返回账号的网络与鉴权风险摘要。
func (t *AccountTelemetryTracker) GetRiskSummary(accountID string) AccountRiskSummary {
	summary := AccountRiskSummary{
		AccountID:       accountID,
		EWMALatencyMs:   DefaultBaselineLatencyMs,
		EWMASuccessRate: 1.0,
	}
	if t == nil || accountID == "" {
		return summary
	}
	t.mu.RLock()
	defer t.mu.RUnlock()
	s, exists := t.stats[accountID]
	if !exists {
		return summary
	}
	summary.EWMALatencyMs = s.ewmaLatencyMs
	summary.EWMASuccessRate = s.ewmaSuccessRate
	summary.ConsecutiveTransportFailures = s.consecutiveTransportFailures
	summary.TotalTransportFailures = s.totalTransportFailures
	summary.TotalAuthFailures = s.totalAuthFailures
	summary.HasProxyRisk = s.consecutiveTransportFailures >= proxyRiskConsecutiveTransportThreshold
	return summary
}

// GetHealthScore 计算动态健康分 [0.01, 1.0]
func (t *AccountTelemetryTracker) GetHealthScore(accountID string, group ...string) float64 {
	if len(group) > 0 && group[0] != "" {
		accountID += ":" + group[0]
	}
	t.mu.RLock()
	defer t.mu.RUnlock()

	s, exists := t.stats[accountID]
	if !exists || s.observationCount == 0 {
		return 1.0 // 默认新账号健康分为满分 1.0
	}

	maxLat := math.Max(DefaultBaselineLatencyMs, s.ewmaLatencyMs)
	latencyFactor := clamp(DefaultBaselineLatencyMs/maxLat, 0.1, 1.0)
	srFactor := clamp(s.ewmaSuccessRate*s.ewmaSuccessRate, 0.01, 1.0)

	return clamp(latencyFactor*srFactor, 0.01, 1.0)
}

// GetEWMA 获取指定账号当前的 EWMA 延迟与成功率
func (t *AccountTelemetryTracker) GetEWMA(accountID string, group ...string) (latencyMs float64, successRate float64) {
	if len(group) > 0 && group[0] != "" {
		accountID += ":" + group[0]
	}
	t.mu.RLock()
	defer t.mu.RUnlock()

	s, exists := t.stats[accountID]
	if !exists {
		return DefaultBaselineLatencyMs, 1.0
	}
	return s.ewmaLatencyMs, s.ewmaSuccessRate
}

// Reset 清除指定账号遥测数据
func (t *AccountTelemetryTracker) Reset(accountID string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for key := range t.stats {
		if key == accountID || strings.HasPrefix(key, accountID+":") {
			delete(t.stats, key)
		}
	}
}

// ResetAll 清空全部遥测数据
func (t *AccountTelemetryTracker) ResetAll() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.stats = make(map[string]*accountStats)
}
