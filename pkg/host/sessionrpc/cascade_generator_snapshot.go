package sessionrpc

import (
	"encoding/json"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"
)

func buildCascadeGeneratorSnapshot(cascadeID string, entries []rawCascadeGeneratorEntry) *CascadeGeneratorSnapshot {
	snap := &CascadeGeneratorSnapshot{
		CascadeID: cascadeID,
	}
	if len(entries) == 0 {
		return snap
	}

	var (
		ttftSum       int64
		ttftCount     int
		durSum        int64
		durCount      int
		tpsSamples    []float64
		latestChatErr json.RawMessage
		hadRetry      bool
		latestRetry   json.RawMessage
	)

	for _, entry := range entries {
		cm := entry.ChatModel
		if cm == nil {
			continue
		}
		snap.StepCount++
		modelID := pickCascadeModelID(cm)
		if modelID != "" && !strings.EqualFold(modelID, snap.LatestModelID) {
			// 换模型后，前一模型上报的窗口和用量不能用于当前轮次。
			snap.MaxContextTokens = 0
			snap.EstimatedTokensUsed = 0
			snap.LatestContextTokens = 0
			snap.LatestModelID = modelID
		}
		if cm.ChatStartMetadata != nil && cm.ChatStartMetadata.ContextWindowMetadata != nil {
			cw := cm.ChatStartMetadata.ContextWindowMetadata
			if cw.MaxContextTokens > 0 {
				snap.MaxContextTokens = int64(cw.MaxContextTokens)
			}
			if cw.EstimatedTokensUsed > 0 {
				snap.EstimatedTokensUsed = int64(cw.EstimatedTokensUsed)
			}
		}

		latestChatErr = cm.Error
		if len(cm.RetryInfos) > 0 {
			hadRetry = true
			latestRetry = cm.RetryInfos[len(cm.RetryInfos)-1].Error
		} else {
			hadRetry = false
			latestRetry = nil
		}

		usage := cm.Usage
		if usage == nil && len(cm.RetryInfos) > 0 {
			usage = cm.RetryInfos[len(cm.RetryInfos)-1].Usage
		}
		if usage == nil {
			continue
		}

		turn := buildCascadeTurn(modelID, cm, usage, snap.EstimatedTokensUsed)
		if extractCascadeErrorHint(cm.Error) == "" {
			if turn.FirstTokenMs != nil && *turn.FirstTokenMs > 0 {
				ttftSum += *turn.FirstTokenMs
				ttftCount++
			}
			if turn.DurationMs != nil && *turn.DurationMs > 0 && turn.OutputTokens > 0 {
				durSum += *turn.DurationMs
				durCount++
			}
			if turn.TokensPerSecond != nil && *turn.TokensPerSecond > 0 {
				tpsSamples = append(tpsSamples, *turn.TokensPerSecond)
			}
		}

		snap.appendTurn(turn)
	}

	if snap.LatestContextTokens == 0 && snap.EstimatedTokensUsed > 0 {
		snap.LatestContextTokens = snap.EstimatedTokensUsed
	}
	finalizeCascadeSnapshotMetrics(snap, ttftSum, ttftCount, durSum, durCount, tpsSamples)
	snap.Status, snap.ErrorHint = classifyCascadeErrorStatus(latestChatErr, hadRetry, latestRetry, snap.LatestOutputTokens > 0)
	return snap
}

func finalizeCascadeSnapshotMetrics(
	snap *CascadeGeneratorSnapshot,
	ttftSum int64, ttftCount int,
	durSum int64, durCount int,
	tpsSamples []float64,
) {
	if ttftCount > 0 {
		avg := int64(math.Round(float64(ttftSum) / float64(ttftCount)))
		snap.AvgFirstTokenMs = &avg
	}
	if durCount > 0 {
		avg := int64(math.Round(float64(durSum) / float64(durCount)))
		snap.AvgDurationMs = &avg
	}
	if len(tpsSamples) > 0 {
		slices.Sort(tpsSamples)
		n := len(tpsSamples)
		var med float64
		if n%2 == 1 {
			med = tpsSamples[n/2]
		} else {
			med = (tpsSamples[n/2-1] + tpsSamples[n/2]) / 2.0
		}
		rounded := math.Round(med*10) / 10
		snap.AvgTPS = &rounded
	}
	if (snap.LatestFirstTokenMs == nil || *snap.LatestFirstTokenMs <= 0) && snap.AvgFirstTokenMs != nil {
		v := *snap.AvgFirstTokenMs
		snap.LatestFirstTokenMs = &v
		snap.FirstTokenFallbackUsed = true
	}
	if (snap.LatestDurationMs == nil || *snap.LatestDurationMs <= 0) && snap.AvgDurationMs != nil {
		v := *snap.AvgDurationMs
		snap.LatestDurationMs = &v
		snap.DurationFallbackUsed = true
	}
	if (snap.LatestTPS == nil || *snap.LatestTPS <= 0) && snap.AvgTPS != nil {
		v := *snap.AvgTPS
		snap.LatestTPS = &v
		snap.TpsFallbackUsed = true
	}
}

func buildCascadeTurn(modelID string, cm *rawCascadeChatModel, usage *rawCascadeUsage, estimatedTokensUsed int64) CascadeGeneratorTurn {
	inTokens := clampNonNegative64(int64(usage.InputTokens))
	cacheRead := clampNonNegative64(int64(usage.CacheReadTokens))
	cacheWrite := clampNonNegative64(int64(usage.CacheWriteTokens))
	reasoning := clampNonNegative64(int64(usage.ThinkingOutputTokens))
	outTokens := clampNonNegative64(int64(usage.OutputTokens))
	if outTokens == 0 {
		outText := clampNonNegative64(int64(usage.ResponseOutputTokens))
		if outText > 0 || reasoning > 0 {
			outTokens = outText + reasoning
		}
	}

	ctxTokens := safeSumInt64(inTokens, cacheRead, cacheWrite)
	if ctxTokens == 0 && estimatedTokensUsed > 0 {
		ctxTokens = estimatedTokensUsed
	}

	ttftDur, hasTTFT := parseProtoDuration(cm.TimeToFirstToken)
	streamDur, hasStream := parseProtoDuration(cm.StreamingDuration)

	var ttftMsPtr *int64
	if hasTTFT && ttftDur >= 0 {
		ms := ttftDur.Milliseconds()
		ttftMsPtr = &ms
	}
	var durMsPtr *int64
	if hasStream || hasTTFT {
		var totalDur time.Duration
		if hasTTFT && ttftDur > 0 {
			totalDur += ttftDur
		}
		if hasStream && streamDur > 0 {
			totalDur += streamDur
		}
		if totalDur > 0 {
			ms := totalDur.Milliseconds()
			durMsPtr = &ms
		}
	}
	var tpsPtr *float64
	if hasStream && streamDur >= 250*time.Millisecond && outTokens > 0 {
		tps := float64(outTokens) / streamDur.Seconds()
		if !math.IsNaN(tps) && !math.IsInf(tps, 0) && tps > 0 && tps <= 600 {
			rounded := math.Round(tps*10) / 10
			tpsPtr = &rounded
		}
	}

	return CascadeGeneratorTurn{
		ModelID:          modelID,
		InputTokens:      inTokens,
		OutputTokens:     outTokens,
		CacheReadTokens:  cacheRead,
		CacheWriteTokens: cacheWrite,
		ReasoningTokens:  reasoning,
		FirstTokenMs:     ttftMsPtr,
		DurationMs:       durMsPtr,
		TokensPerSecond:  tpsPtr,
		ContextTokens:    ctxTokens,
	}
}

func (snap *CascadeGeneratorSnapshot) appendTurn(turn CascadeGeneratorTurn) {
	snap.Turns = append(snap.Turns, turn)

	turnTotal := safeSumInt64(turn.InputTokens, turn.CacheReadTokens, turn.CacheWriteTokens, turn.OutputTokens)
	if turnTotal > 0 && turnTotal <= math.MaxInt64-snap.TotalTokens {
		snap.TotalTokens += turnTotal
	}
	if turn.ContextTokens > 0 {
		snap.LatestContextTokens = turn.ContextTokens
	}
	snap.LatestInputTokens = turn.InputTokens
	snap.LatestOutputTokens = turn.OutputTokens
	snap.LatestCacheRead = turn.CacheReadTokens
	snap.LatestCacheWrite = turn.CacheWriteTokens
	snap.LatestReasoning = turn.ReasoningTokens
	snap.LatestFirstTokenMs = turn.FirstTokenMs
	snap.LatestDurationMs = turn.DurationMs
	snap.LatestTPS = turn.TokensPerSecond
	snap.FirstTokenFallbackUsed = false
	snap.DurationFallbackUsed = false
	snap.TpsFallbackUsed = false
}

func pickCascadeModelID(cm *rawCascadeChatModel) string {
	for _, candidate := range []string{cm.ResponseModel, cm.Model, cm.ModelDisplayName} {
		if trimmed := strings.TrimSpace(candidate); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func clampNonNegative64(v int64) int64 {
	if v < 0 {
		return 0
	}
	return v
}

func safeSumInt64(vals ...int64) int64 {
	var total int64
	for _, v := range vals {
		if v <= 0 {
			continue
		}
		if v > math.MaxInt64-total {
			return math.MaxInt64
		}
		total += v
	}
	return total
}

func parseProtoDuration(raw json.RawMessage) (time.Duration, bool) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return 0, false
	}
	if strings.HasPrefix(trimmed, "\"") {
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return 0, false
		}
		s = strings.TrimSpace(s)
		if s == "" {
			return 0, false
		}
		d, err := time.ParseDuration(s)
		if err == nil {
			return d, true
		}
		return 0, false
	}
	var secs float64
	if err := json.Unmarshal(raw, &secs); err == nil && !math.IsNaN(secs) && !math.IsInf(secs, 0) {
		return time.Duration(secs * float64(time.Second)), true
	}
	return 0, false
}

func classifyCascadeErrorStatus(chatErr json.RawMessage, hadRetry bool, retryErr json.RawMessage, hasFinalOutput bool) (string, string) {
	if msg := extractCascadeErrorHint(chatErr); msg != "" {
		return ClassifyHUDErrorStatus(0, "", msg), msg
	}
	if hadRetry && !hasFinalOutput {
		hint := extractCascadeErrorHint(retryErr)
		if hint != "" {
			kind := ClassifyHUDErrorStatus(0, "", hint)
			if kind != "error" {
				return kind, hint
			}
		}
		return "retrying", hint
	}
	return "ok", ""
}

// ClassifyHUDErrorStatus 对网关活动日志及宿主 RPC 错误做 8 分类语义识别，
// 显式排除 "context deadline exceeded" 以避免把网络超时误判为上下文超限。
func ClassifyHUDErrorStatus(statusCode int, errorSource, errorMsg string) string {
	switch statusCode {
	case http.StatusTooManyRequests:
		return "rate_limited"
	case http.StatusRequestEntityTooLarge:
		return "context_overflow"
	case http.StatusUnauthorized, http.StatusForbidden:
		return "auth_error"
	case http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return "service_unavailable"
	case 499:
		return "canceled"
	}

	lower := strings.ToLower(strings.TrimSpace(errorSource + " " + errorMsg))
	if lower == "" {
		return "error"
	}
	if containsAnySubstring(lower, "canceled", "cancelled", "user aborted", "request was aborted", "client closed request", " 499", "(499)") {
		return "canceled"
	}
	if containsAnySubstring(lower, "429", "rate_limit", "rate limit", "too many requests", "resource_exhausted", "quota limit") {
		return "rate_limited"
	}
	if !strings.Contains(lower, "context deadline exceeded") && containsAnySubstring(lower,
		"prompt is too long",
		"input is too long",
		"maximum context length",
		"context length exceeded",
		"context_length_exceeded",
		"exceeds the maximum",
		"too many tokens",
		"token limit",
		"context window exceeded",
		"request payload size exceeds",
		"payload too large",
	) {
		return "context_overflow"
	}
	if containsAnySubstring(lower, "insufficient_quota", "insufficient quota", "quota_exhausted", "quota exhausted", "quota has been exhausted", "billing", "credit balance", "out of quota", "quota") {
		return "quota_exhausted"
	}
	if containsAnySubstring(lower, "unauthorized", "unauthenticated", "invalid api key", "invalid_api_key", "invalid_grant", "permission denied", "oauth") {
		return "auth_error"
	}
	if containsAnySubstring(lower, "service unavailable", "overloaded", "bad gateway", "gateway timeout", "502", "503", "504") {
		return "service_unavailable"
	}
	if containsAnySubstring(lower,
		"context deadline exceeded",
		"deadline exceeded",
		"timeout",
		"timed out",
		"connection reset",
		"connection refused",
		"dial tcp",
		"unexpected eof",
		"socket hang up",
		"broken pipe",
		"network error",
		"failed to fetch",
		"econnreset",
		"econnrefused",
	) {
		return "network_error"
	}
	return "error"
}

func containsAnySubstring(text string, needles ...string) bool {
	for _, needle := range needles {
		if strings.Contains(text, needle) {
			return true
		}
	}
	return false
}

func extractCascadeErrorHint(raw json.RawMessage) string {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" || trimmed == "{}" {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return truncateErrorHint(s)
	}
	var obj struct {
		ShortError       string `json:"shortError"`
		UserErrorMessage string `json:"userErrorMessage"`
		Message          string `json:"message"`
		ErrorCode        string `json:"errorCode"`
	}
	if json.Unmarshal(raw, &obj) == nil {
		for _, candidate := range []string{obj.ShortError, obj.UserErrorMessage, obj.Message, obj.ErrorCode} {
			if msg := truncateErrorHint(candidate); msg != "" {
				return msg
			}
		}
	}
	return ""
}

func truncateErrorHint(s string) string {
	s = strings.Join(strings.Fields(strings.TrimSpace(s)), " ")
	if s == "" {
		return ""
	}
	runes := []rune(s)
	if len(runes) > 80 {
		return string(runes[:79]) + "…"
	}
	return s
}
