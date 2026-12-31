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
}

const proxyRiskConsecutiveTransportThreshold = 3

// DefaultBaselineLatencyMs 遥测基线延迟（毫秒）。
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
// 首次观测以 baseline 400ms / 100% 成功率为起点，按 alpha 平滑纳入，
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
	s := t.statsLocked(accountID, now)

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

// RecordFailureSignal 记录代理传输异常信号，返回当前连续传输故障次数。
func (t *AccountTelemetryTracker) RecordFailureSignal(accountID, signalKind string) int {
	if accountID == "" || strings.ToLower(strings.TrimSpace(signalKind)) != "transport" {
		return 0
	}
	t.mu.Lock()
	defer t.mu.Unlock()

	s := t.statsLocked(accountID, time.Now())
	s.consecutiveTransportFailures++
	return s.consecutiveTransportFailures
}

// ProxyRiskAccounts 返回已达到代理风险阈值的账号及其连续上游传输失败次数。
func (t *AccountTelemetryTracker) ProxyRiskAccounts() map[string]int {
	out := make(map[string]int)
	if t == nil {
		return out
	}
	t.mu.RLock()
	defer t.mu.RUnlock()
	for id, s := range t.stats {
		if strings.Contains(id, ":") || s == nil {
			continue
		}
		if s.consecutiveTransportFailures >= proxyRiskConsecutiveTransportThreshold {
			out[id] = s.consecutiveTransportFailures
		}
	}
	return out
}

// ResetFailureSignal 在切换代理或恢复账号后清零其连续上游传输故障计数。
func (t *AccountTelemetryTracker) ResetFailureSignal(accountID string) {
	if t == nil || accountID == "" {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if s, ok := t.stats[accountID]; ok && s != nil {
		s.consecutiveTransportFailures = 0
	}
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

// ResetAll 清空全部遥测数据
func (t *AccountTelemetryTracker) ResetAll() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.stats = make(map[string]*accountStats)
}

func (t *AccountTelemetryTracker) statsLocked(accountID string, now time.Time) *accountStats {
	s, exists := t.stats[accountID]
	if !exists {
		s = &accountStats{
			ewmaLatencyMs:       DefaultBaselineLatencyMs,
			ewmaSuccessRate:     1.0,
			lastObservationTime: now,
		}
		t.stats[accountID] = s
	}
	return s
}
