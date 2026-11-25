package proxy

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

type replayResponseBody struct {
	io.Reader
	io.Closer
}

// relayResponseInspection 描述对上游错误响应体的结构化归因结果。
type relayResponseInspection struct {
	stopRetry    bool // 拒绝当前请求不等于永久禁用账号；与池反馈的 FailureKind 分开。
	FailureKind  string
	Message      string
	RawBody      string
	ContextLimit int64
	RetryAfterMs int64
}

type officialErrorPayload struct {
	Error struct {
		Code    json.RawMessage `json:"code"`
		Type    string          `json:"type"`
		Status  string          `json:"status"`
		Message string          `json:"message"`
		Details []struct {
			Reason     string `json:"reason"`
			RetryDelay string `json:"retryDelay"`
		} `json:"details"`
	} `json:"error"`
}

var (
	contextOverflowPatterns = []*regexp.Regexp{
		regexp.MustCompile(`input\s+token\s+count(?:\s*\(\s*[\d,]+\s*\))?\s+exceed\w*`),
		regexp.MustCompile(`maximum\s+context\s+length`),
		regexp.MustCompile(`prompt\s+(?:is\s+)?too\s+long`),
		regexp.MustCompile(`prompt\s+exceeds\s+(?:the\s+)?(?:maximum\s+)?context\s+(?:length|window|limit)`),
		regexp.MustCompile(`max[\s_-]*tokens?\s+exceeded`),
		regexp.MustCompile(`(?:^|[^a-z0-9])context[\s_-]*(?:window|length|tokens?|limit|size|capacity)(?:[^a-z0-9].{0,120}?)?(?:exceed\w*|too\s+long)`),
	}
	rateLimitTokenMetricPattern = regexp.MustCompile(`\b(?:rpm|tpm)\b`)
	contextLimitExtractPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)maximum\s+(?:number\s+of\s+tokens\s+(?:allowed\s*)?\(?|context\s+(?:length|window|size|limit)\s*(?:is|of|:)?\s*\(?|tokens?\s*(?:allowed)?\s*(?:is|of|:)?\s*\(?)\s*([\d,]+)\b`),
		regexp.MustCompile(`(?i)context[\s_-]*(?:window|length|limit|size|capacity)\s*(?:is|of|:|=|\()\s*([\d,]+)\b`),
		regexp.MustCompile(`(?i)>\s*([\d,]+)\s*(?:tokens?\s*)?(?:maximum|max|limit)?\b`),
		regexp.MustCompile(`(?i)(?:allowed|limit(?:\s+of)?|max(?:imum)?)\s*(?:is|of|:|=|\()?\s*([\d,]+)\s*(?:tokens?)?\b`),
		regexp.MustCompile(`(?i)\b([\d,]+)\s*tokens?\s*(?:maximum|allowed|limit)\b`),
	}
	bodyRetryDelayPattern = regexp.MustCompile(`(?i)(?:please\s+)?(?:retry(?:\s+again)?\s+(?:in|after)|try\s+again\s+in|reset\s+(?:in|after)|wait\s+(?:for\s+)?)\s*(\d+(?:\.\d+)?\s*(?:milliseconds?|ms|hours?|hrs?|hr|h|minutes?|mins?|min|m|seconds?|secs?|sec|s)(?:\s*\d+(?:\.\d+)?\s*(?:milliseconds?|ms|hours?|hrs?|hr|h|minutes?|mins?|min|m|seconds?|secs?|sec|s))*)\b`)
)

func parseOfficialErrorPayload(data []byte) (officialErrorPayload, bool) {
	var payload officialErrorPayload
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) > 0 && trimmed[0] == '[' {
		var list []officialErrorPayload
		if err := json.Unmarshal(trimmed, &list); err == nil && len(list) > 0 {
			return list[0], true
		}
	}
	if err := json.Unmarshal(trimmed, &payload); err == nil {
		codeTrimmed := bytes.TrimSpace(payload.Error.Code)
		hasCode := len(codeTrimmed) > 0 && !bytes.Equal(codeTrimmed, []byte("null"))
		if payload.Error.Message != "" || len(payload.Error.Details) > 0 ||
			strings.TrimSpace(payload.Error.Type) != "" || strings.TrimSpace(payload.Error.Status) != "" || hasCode {
			return payload, true
		}
	}
	return payload, false
}

// inspectRelayResponse 审查错误响应体，返回失败类别、上游消息、上下文 token 上限与退避建议时长。
// Only bounded error bodies are inspected. The original bytes and Close semantics
// are preserved for forwarding; successful SSE streams are never buffered here.
func inspectRelayResponse(resp *http.Response) relayResponseInspection {
	if resp == nil {
		return relayResponseInspection{}
	}
	headerRetryAfterMs, _ := ParseRetryAfterMs(resp.Header)
	if resp.Body == nil || resp.StatusCode < 400 {
		return relayResponseInspection{RetryAfterMs: headerRetryAfterMs}
	}
	if resp.StatusCode == 499 {
		return relayResponseInspection{
			FailureKind:  "client_cancelled",
			RetryAfterMs: headerRetryAfterMs,
		}
	}

	body := resp.Body
	prefix, err := io.ReadAll(io.LimitReader(body, 64*1024+1))
	resp.Body = &replayResponseBody{Reader: io.MultiReader(bytes.NewReader(prefix), body), Closer: body}
	res := inspectUnparsedError(resp.StatusCode, headerRetryAfterMs)
	if err != nil || len(prefix) > 64*1024 {
		res.stopRetry = true // 无法确定拒绝原因，不换身份试探（仅允许原地请求体清洗）。
		return res
	}
	raw := string(prefix)
	if payload, ok := parseOfficialErrorPayload(prefix); ok {
		res = classifyRelayError(resp.StatusCode, payload, headerRetryAfterMs)
		res.RawBody = strings.TrimSpace(raw)
		code := strings.Trim(string(bytes.TrimSpace(payload.Error.Code)), `"`)
		errStatus := strings.ToUpper(strings.TrimSpace(payload.Error.Status))
		if code == "403" || errStatus == "PERMISSION_DENIED" {
			res.stopRetry = true
		}
	} else if (resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusForbidden) &&
		isLocationUnsupportedMessage(raw) {
		res.FailureKind = "location_unsupported"
		res.RawBody = strings.TrimSpace(raw)
	}
	if model.IsAccountSuspendedMessage(raw) {
		res.FailureKind = "account_unavailable"
		res.stopRetry = true
	}
	if resp.StatusCode == http.StatusForbidden {
		res.stopRetry = true
	}
	if (resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusUnauthorized) && hasAccessDenial(raw) {
		res.stopRetry = true
	}
	if res.FailureKind == "location_unsupported" {
		res.stopRetry = false
	}
	if res.FailureKind == "account_unavailable" {
		res.stopRetry = true
	}
	return res
}

func isLocationUnsupportedMessage(raw string) bool {
	lower := strings.ToLower(strings.TrimSpace(raw))
	if lower == "" {
		return false
	}
	for _, marker := range []string{
		"user location is not supported",
		"location is not supported for the api use",
		"unsupported_location",
		"user_location_not_supported",
		"location_not_supported",
	} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

func hasAccessDenial(raw string) bool {
	text := strings.ToLower(raw)
	if model.IsAccountSuspendedMessage(text) {
		return true
	}
	for _, marker := range []string{
		"permission_denied", "permission denied", "permission_error", "insufficient permission", "does not have permission",
		"access denied", "access_denied", "access to this model", "forbidden", "not authorized", "not permitted",
		"account disabled", "account is disabled", "account has been disabled", "account suspended", "account is suspended",
		"tos_rejected", "tos_denied", "tos_not_accepted", "tos violation", "terms_of_service",
	} {
		if strings.Contains(text, marker) {
			return true
		}
	}
	return false
}

func classifyRelayError(status int, payload officialErrorPayload, headerRetryAfterMs int64) relayResponseInspection {
	result := relayResponseInspection{
		Message:      payload.Error.Message,
		RetryAfterMs: headerRetryAfterMs,
	}
	if result.RetryAfterMs <= 0 {
		result.RetryAfterMs = extractDetailsRetryAfterMs(payload)
	}
	if result.RetryAfterMs <= 0 {
		result.RetryAfterMs = extractBodyRetryAfterMs(payload.Error.Message)
	}

	for _, detail := range payload.Error.Details {
		switch strings.ToUpper(detail.Reason) {
		case "ACCOUNT_DISABLED", "ACCOUNT_BANNED", "CREDENTIALS_REVOKED",
			"TOS_VIOLATION", "PROJECT_SUSPENDED", "CONSUMER_SUSPENDED",
			"SERVICE_DISABLED", "BILLING_DISABLED", "USER_PROJECT_DENIED":
			result.FailureKind = "account_unavailable"
			return result
		case "ACCESS_TOKEN_SCOPE_INSUFFICIENT":
			// 令牌缺少当前接口权限不代表账号被封禁，终止本次请求但不触发封号式切号或整号标红。
			result.FailureKind = "insufficient_scope"
			result.stopRetry = true
			return result
		case "UNSUPPORTED_LOCATION", "USER_LOCATION_NOT_SUPPORTED", "LOCATION_NOT_SUPPORTED":
			result.FailureKind = "location_unsupported"
			return result
		}
	}

	lowerMsg := strings.ToLower(payload.Error.Message)
	errorCode := normalizeJSONErrorCode(payload.Error.Code)
	errorType := strings.ToLower(strings.TrimSpace(payload.Error.Type))
	errorStatus := strings.ToUpper(strings.TrimSpace(payload.Error.Status))

	if (status == http.StatusBadRequest || status == http.StatusForbidden) &&
		!model.IsAccountSuspendedMessage(lowerMsg) && isLocationUnsupportedMessage(lowerMsg) {
		result.FailureKind = "location_unsupported"
		return result
	}

	// 上下文超限识别（显式排除网络/流超时，防止误拦截正常故障转移）
	if isContextOverflowStatus(status) && !isTimeoutExclusion(lowerMsg, errorCode, errorStatus) {
		if matchesContextOverflow(lowerMsg, errorCode, errorType) {
			result.FailureKind = "context_overflow"
			result.ContextLimit = extractContextLimitTokens(payload.Error.Message)
			return result
		}
	}

	if status == 429 {
		return classifyRateLimit(result, payload, lowerMsg, errorCode, errorType)
	}

	if status == http.StatusServiceUnavailable || status == http.StatusInternalServerError || status == 529 {
		for _, detail := range payload.Error.Details {
			switch strings.ToUpper(detail.Reason) {
			case "MODEL_CAPACITY_EXCEEDED", "OVERLOADED":
				result.FailureKind = "server_overloaded"
				return result
			}
		}
		if errorCode == "overloaded_error" || errorCode == "model_capacity_exceeded" ||
			errorType == "overloaded_error" || errorType == "model_capacity_exceeded" ||
			matchesServerOverloadedMessage(lowerMsg) {
			result.FailureKind = "server_overloaded"
			return result
		}
	}

	if kind, ok := classifyExplicitErrorMessage(status, lowerMsg); ok {
		result.FailureKind = kind
		return result
	}

	return result
}

func classifyExplicitErrorMessage(status int, lowerMsg string) (string, bool) {
	if status == 403 || status == 400 {
		for _, explicit := range []string{
			"violation of terms of service",
			"service has been disabled in this account",
			"account has been suspended",
			"project has been suspended",
			"project has been deleted",
			"tos_violation",
		} {
			if strings.Contains(lowerMsg, explicit) {
				return "account_unavailable", true
			}
		}
	}

	if status == http.StatusBadRequest {
		for _, explicit := range []string{
			"thinking level is unsupported",
			"thinking_level is unsupported",
			"unsupported thinking level",
			"thinking is not supported",
			"thinking is not enabled for",
			"model is not supported",
			"unsupported model",
		} {
			if strings.Contains(lowerMsg, explicit) {
				return "model_unsupported", true
			}
		}
	}

	return "", false
}

func normalizeJSONErrorCode(raw json.RawMessage) string {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return ""
	}
	var str string
	if err := json.Unmarshal(trimmed, &str); err == nil {
		return strings.ToLower(strings.TrimSpace(str))
	}
	return ""
}

func isContextOverflowStatus(statusCode int) bool {
	switch statusCode {
	case http.StatusBadRequest, http.StatusRequestEntityTooLarge, http.StatusUnprocessableEntity, http.StatusTooManyRequests, http.StatusInternalServerError:
		return true
	default:
		return false
	}
}

func isTimeoutExclusion(lowerMsg, errorCode, errorStatus string) bool {
	if errorStatus == "DEADLINE_EXCEEDED" || errorCode == "context_deadline_exceeded" || errorCode == "deadline_exceeded" {
		return true
	}
	for _, excluded := range []string{
		"context deadline exceeded",
		"deadline exceeded",
		"stream idle timeout",
	} {
		if strings.Contains(lowerMsg, excluded) {
			return true
		}
	}
	return false
}

func matchesContextOverflow(lowerMsg, errorCode, errorType string) bool {
	switch errorCode {
	case "context_length_exceeded", "context_window_exceeded", "max_tokens_exceeded":
		return true
	}
	switch errorType {
	case "context_length_exceeded", "context_window_exceeded":
		return true
	}
	for _, pat := range contextOverflowPatterns {
		if pat.MatchString(lowerMsg) {
			return true
		}
	}
	return false
}

func extractContextLimitTokens(message string) int64 {
	for _, pat := range contextLimitExtractPatterns {
		if m := pat.FindStringSubmatch(message); len(m) >= 2 {
			cleaned := strings.ReplaceAll(m[1], ",", "")
			if v, err := strconv.ParseInt(cleaned, 10, 64); err == nil && v > 0 {
				return v
			}
		}
	}
	return 0
}

func extractDetailsRetryAfterMs(payload officialErrorPayload) int64 {
	for _, detail := range payload.Error.Details {
		raw := strings.TrimSpace(detail.RetryDelay)
		if raw == "" {
			continue
		}
		if d, err := time.ParseDuration(raw); err == nil && d > 0 {
			return d.Milliseconds()
		}
	}
	return 0
}

func extractBodyRetryAfterMs(message string) int64 {
	m := bodyRetryDelayPattern.FindStringSubmatch(message)
	if len(m) < 2 {
		return 0
	}
	normalized := strings.ToLower(strings.ReplaceAll(m[1], " ", ""))
	replacer := strings.NewReplacer(
		"milliseconds", "ms", "millisecond", "ms",
		"hours", "h", "hour", "h", "hrs", "h", "hr", "h",
		"minutes", "m", "minute", "m", "mins", "m", "min", "m",
		"seconds", "s", "second", "s", "secs", "s", "sec", "s",
	)
	if d, err := time.ParseDuration(replacer.Replace(normalized)); err == nil && d > 0 {
		return d.Milliseconds()
	}
	return 0
}

func matchesRateLimitMessage(lowerMsg string) bool {
	if rateLimitTokenMetricPattern.MatchString(lowerMsg) {
		return true
	}
	for _, hint := range []string{
		"rate limit",
		"rate_limit",
		"too many requests",
		"requests per min",
		"tokens per min",
		"per minute",
		"concurrency limit",
		"concurrent requests limit",
		"requests limit exceeded",
		"slow down",
	} {
		if strings.Contains(lowerMsg, hint) {
			return true
		}
	}
	return false
}

func matchesServerOverloadedMessage(lowerMsg string) bool {
	for _, hint := range []string{
		"no capacity available",
		"model capacity exceeded",
		"model_capacity_exceeded",
		"capacity exhausted",
		"server is overloaded",
		"model is overloaded",
		"service is overloaded",
		"currently overloaded",
		"temporarily overloaded",
		"experiencing high demand",
	} {
		if strings.Contains(lowerMsg, hint) {
			return true
		}
	}
	return false
}

func inspectUnparsedError(status int, headerRetryAfterMs int64) relayResponseInspection {
	if status == 429 && headerRetryAfterMs > 0 {
		return relayResponseInspection{
			FailureKind:  "rate_limited",
			RetryAfterMs: headerRetryAfterMs,
		}
	}
	return relayResponseInspection{RetryAfterMs: headerRetryAfterMs}
}

func classifyRateLimit(result relayResponseInspection, payload officialErrorPayload, lowerMsg, errorCode, errorType string) relayResponseInspection {
	for _, detail := range payload.Error.Details {
		switch strings.ToUpper(detail.Reason) {
		case "QUOTA_EXHAUSTED", "WEEKLY_QUOTA_EXHAUSTED":
			result.FailureKind = "quota_exhausted"
			return result
		}
	}
	if errorCode == "insufficient_quota" || errorType == "insufficient_quota" {
		result.FailureKind = "quota_exhausted"
		return result
	}
	for _, explicit := range []string{
		"weekly quota exhausted",
		"weekly quota has been exhausted",
		"weekly quota exceeded",
		"weekly limit reached",
		"weekly quota limit exceeded",
		"exceeded your current quota",
		"insufficient quota",
		"insufficient_quota",
		"quota exhausted",
		"quota has been exhausted",
	} {
		if strings.Contains(lowerMsg, explicit) {
			result.FailureKind = "quota_exhausted"
			return result
		}
	}

	for _, detail := range payload.Error.Details {
		switch strings.ToUpper(detail.Reason) {
		case "MODEL_CAPACITY_EXCEEDED":
			result.FailureKind = "server_overloaded"
			return result
		}
	}
	if errorCode == "overloaded_error" || errorType == "overloaded_error" || matchesServerOverloadedMessage(lowerMsg) {
		result.FailureKind = "server_overloaded"
		return result
	}

	for _, detail := range payload.Error.Details {
		switch strings.ToUpper(detail.Reason) {
		case "RATE_LIMIT_EXCEEDED", "TOO_MANY_REQUESTS":
			result.FailureKind = "rate_limited"
			return result
		}
	}
	switch errorCode {
	case "rate_limit_exceeded", "too_many_requests", "rate_limited":
		result.FailureKind = "rate_limited"
		return result
	}
	switch errorType {
	case "rate_limit_error", "rate_limit_exceeded", "tokens_limit_exceeded":
		result.FailureKind = "rate_limited"
		return result
	}
	if result.RetryAfterMs > 0 || matchesRateLimitMessage(lowerMsg) {
		result.FailureKind = "rate_limited"
		return result
	}
	return result
}
