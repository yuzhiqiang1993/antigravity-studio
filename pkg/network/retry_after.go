package network

import (
	"net/http"
	"strconv"
	"strings"
	"time"
)

// ParseRetryAfterHeader 解析标准 HTTP Retry-After 响应头（秒数或 RFC1123 日期）。
// 仅在解析出大于 0 的等待时长时返回 true。
func ParseRetryAfterHeader(raw string) (time.Duration, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, false
	}
	if secs, err := strconv.ParseInt(trimmed, 10, 64); err == nil {
		if secs <= 0 {
			return 0, false
		}
		return time.Duration(secs) * time.Second, true
	}
	if at, err := http.ParseTime(trimmed); err == nil {
		if d := time.Until(at); d > 0 {
			return d, true
		}
	}
	return 0, false
}
