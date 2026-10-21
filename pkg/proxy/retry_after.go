package proxy

import (
	"net/http"
	"strconv"
	"strings"
	"time"
)

// 官方透传原地重试与退避策略常量（对齐 Kotlin OfficialPassthroughRetryHandler）
const (
	// maxOfficialRetries 单次请求最多允许的上游重试次数
	maxOfficialRetries = 6
	// retryBaseDelayMs 指数退避基准间隔
	retryBaseDelayMs = 500
	// maxInPlaceBackoffMs 原地退避上限，避免长时间占住客户端连接
	maxInPlaceBackoffMs = 3000
	// relayCooldownSeconds 触发接力后失败账号的冷却时长兜底值
	relayCooldownSeconds = 30
)

// ParseRetryAfterMs 解析上游 Retry-After 系列响应头，返回建议等待毫秒数。
// 依次识别 retry-after-ms、Retry-After（秒或 RFC1123 时间）、x-ratelimit-reset-*。
func ParseRetryAfterMs(h http.Header) (int64, bool) {
	if h == nil {
		return 0, false
	}

	if raw := strings.TrimSpace(h.Get("retry-after-ms")); raw != "" {
		if ms, err := strconv.ParseInt(raw, 10, 64); err == nil && ms > 0 {
			return ms, true
		}
	}

	if raw := strings.TrimSpace(h.Get("Retry-After")); raw != "" {
		if secs, err := strconv.ParseInt(raw, 10, 64); err == nil && secs > 0 {
			return secs * 1000, true
		}
		if ts, err := http.ParseTime(raw); err == nil {
			if diff := time.Until(ts).Milliseconds(); diff > 0 {
				return diff, true
			}
		}
	}

	for _, key := range []string{"x-ratelimit-reset-requests", "x-ratelimit-reset-tokens", "x-ratelimit-reset"} {
		raw := strings.TrimSpace(h.Get(key))
		if raw == "" {
			continue
		}
		trimmed := strings.TrimSuffix(strings.TrimSuffix(raw, "s"), "S")
		if secs, err := strconv.ParseFloat(trimmed, 64); err == nil && secs > 0 {
			return int64(secs * 1000), true
		}
	}

	return 0, false
}

// ShouldRetryUpstream 判定该状态码是否属于可重试的上游瞬时故障。
func ShouldRetryUpstream(statusCode int) bool {
	switch statusCode {
	case http.StatusTooManyRequests,
		http.StatusRequestTimeout,
		http.StatusBadGateway,
		http.StatusServiceUnavailable,
		http.StatusGatewayTimeout,
		http.StatusInternalServerError:
		return true
	}
	return false
}

// CalculateBackoffMs 依据已重试次数计算指数退避时长，并遵守 Retry-After 建议值。
func CalculateBackoffMs(attempt int, retryAfterMs int64, hasRetryAfter bool) int64 {
	backoff := int64(retryBaseDelayMs) << uint(attempt)
	if backoff > maxInPlaceBackoffMs {
		backoff = maxInPlaceBackoffMs
	}
	if hasRetryAfter && retryAfterMs > backoff {
		suggested := retryAfterMs
		if suggested > maxInPlaceBackoffMs {
			suggested = maxInPlaceBackoffMs
		}
		backoff = suggested
	}
	if backoff < 0 {
		backoff = 0
	}
	return backoff
}
