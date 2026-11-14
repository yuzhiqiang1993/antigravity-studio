package host

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
)

const (
	cascadeMetadataMethod   = "GetCascadeTrajectoryGeneratorMetadata"
	maxCascadeMetadataPages = 20
	maxCascadeMetadataRows  = 2000
)

// CascadeGeneratorTurn 单轮语言服务生成元数据快照。
type CascadeGeneratorTurn struct {
	ModelID          string
	InputTokens      int64
	OutputTokens     int64
	CacheReadTokens  int64
	CacheWriteTokens int64
	ReasoningTokens  int64
	FirstTokenMs     *int64
	DurationMs       *int64
	TokensPerSecond  *float64
	ContextTokens    int64
}

// CascadeGeneratorSnapshot 从宿主语言服务读取的会话实时上下文与生成快照。
type CascadeGeneratorSnapshot struct {
	CascadeID           string
	Turns               []CascadeGeneratorTurn
	StepCount           int
	LatestModelID       string
	LatestContextTokens int64
	MaxContextTokens    int64
	EstimatedTokensUsed int64
	LatestInputTokens   int64
	LatestOutputTokens  int64
	LatestCacheRead     int64
	LatestCacheWrite    int64
	LatestReasoning     int64
	LatestFirstTokenMs     *int64
	LatestDurationMs       *int64
	LatestTPS              *float64
	AvgFirstTokenMs        *int64
	AvgDurationMs          *int64
	AvgTPS                 *float64
	FirstTokenFallbackUsed bool
	DurationFallbackUsed   bool
	TpsFallbackUsed        bool
	TotalTokens            int64
	Status              string
	ErrorHint           string
}

type flexInt64 int64

func (f *flexInt64) UnmarshalJSON(data []byte) error {
	raw := strings.TrimSpace(string(data))
	if raw == "" || raw == "null" {
		*f = 0
		return nil
	}
	if strings.HasPrefix(raw, "\"") && strings.HasSuffix(raw, "\"") {
		var s string
		if err := json.Unmarshal(data, &s); err != nil {
			return err
		}
		s = strings.TrimSpace(s)
		if s == "" {
			*f = 0
			return nil
		}
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return err
		}
		*f = flexInt64(n)
		return nil
	}
	var n int64
	if err := json.Unmarshal(data, &n); err == nil {
		*f = flexInt64(n)
		return nil
	}
	var fl float64
	if err := json.Unmarshal(data, &fl); err != nil {
		return err
	}
	if math.IsNaN(fl) || math.IsInf(fl, 0) {
		return errors.New("invalid numeric token value")
	}
	*f = flexInt64(int64(fl))
	return nil
}

type rawCascadeUsage struct {
	InputTokens          flexInt64 `json:"inputTokens"`
	CacheReadTokens      flexInt64 `json:"cacheReadTokens"`
	CacheWriteTokens     flexInt64 `json:"cacheWriteTokens"`
	OutputTokens         flexInt64 `json:"outputTokens"`
	ThinkingOutputTokens flexInt64 `json:"thinkingOutputTokens"`
	ResponseOutputTokens flexInt64 `json:"responseOutputTokens"`
}

type rawCascadeContextWindowMeta struct {
	EstimatedTokensUsed flexInt64 `json:"estimatedTokensUsed"`
	MaxContextTokens    flexInt64 `json:"maxContextTokens"`
}

type rawCascadeChatStartMeta struct {
	ContextWindowMetadata *rawCascadeContextWindowMeta `json:"contextWindowMetadata"`
}

type rawCascadeRetryInfo struct {
	Error json.RawMessage  `json:"error"`
	Usage *rawCascadeUsage `json:"usage"`
}

type rawCascadeChatModel struct {
	Model             string                   `json:"model"`
	ResponseModel     string                   `json:"responseModel"`
	ModelDisplayName  string                   `json:"modelDisplayName"`
	Usage             *rawCascadeUsage         `json:"usage"`
	Error             json.RawMessage          `json:"error"`
	RetryInfos        []rawCascadeRetryInfo    `json:"retryInfos"`
	ChatStartMetadata *rawCascadeChatStartMeta `json:"chatStartMetadata"`
	TimeToFirstToken  json.RawMessage          `json:"timeToFirstToken"`
	StreamingDuration json.RawMessage          `json:"streamingDuration"`
}

type rawCascadeGeneratorEntry struct {
	ChatModel *rawCascadeChatModel `json:"chatModel"`
}

type rawCascadeGeneratorResponse struct {
	GeneratorMetadata []rawCascadeGeneratorEntry `json:"generatorMetadata"`
}

// QueryCascadeGeneratorMetadata 向本地宿主语言服务只读查询指定会话的生成与上下文元数据，
// 当请求未经过 Studio 网关或网关尚无记录时作为次高可信数据源。
func (c *ConnectRPCHandler) QueryCascadeGeneratorMetadata(ctx context.Context, hostType model.HostType, cascadeID string) (*CascadeGeneratorSnapshot, error) {
	if c == nil {
		return nil, errors.New("connect rpc handler unavailable")
	}
	id := strings.TrimSpace(cascadeID)
	if !session.IsValidSessionID(id) {
		return nil, errors.New("invalid cascade session id")
	}

	candidates, err := c.sessionWorkspaceCandidates(ctx)
	if err != nil {
		return nil, err
	}
	if len(candidates) == 0 {
		return nil, errors.New("no running host language server")
	}

	preferred, ok := NormalizeCDPHostType(hostType)
	if !ok {
		preferred = ""
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		iMatch := preferred != "" && candidates[i].HostType == preferred
		jMatch := preferred != "" && candidates[j].HostType == preferred
		if iMatch != jMatch {
			return iMatch
		}
		if candidates[i].IsGlobal != candidates[j].IsGlobal {
			return !candidates[i].IsGlobal
		}
		return candidates[i].PID < candidates[j].PID
	})

	var lastErr error
	for _, cand := range candidates {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		endpoint, err := c.resolveCandidateEndpoint(ctx, cand)
		if err != nil {
			lastErr = err
			continue
		}
		snap, err := c.queryCascadeGeneratorMetadataFromEndpoint(ctx, endpoint, id)
		if err != nil {
			lastErr = err
			continue
		}
		if snap != nil && (len(snap.Turns) > 0 || snap.MaxContextTokens > 0 || snap.Status != "") {
			return snap, nil
		}
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, nil
}

func (c *ConnectRPCHandler) queryCascadeGeneratorMetadataFromEndpoint(ctx context.Context, endpoint *ActiveLSEndpoint, cascadeID string) (*CascadeGeneratorSnapshot, error) {
	if endpoint == nil {
		return nil, errors.New("missing active language server endpoint")
	}

	var allEntries []rawCascadeGeneratorEntry
	var prevDigest [32]byte
	offset := 0
	for page := 0; page < maxCascadeMetadataPages; page++ {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		var resp rawCascadeGeneratorResponse
		err := c.readSessionWorkspaceRPC(ctx, endpoint, cascadeMetadataMethod, map[string]any{
			"cascadeId":               cascadeID,
			"generatorMetadataOffset": offset,
			"includeMessages":         false,
		}, &resp)
		if err != nil {
			if page == 0 {
				return nil, err
			}
			break
		}
		n := len(resp.GeneratorMetadata)
		if n == 0 {
			break
		}
		digest := digestRawGeneratorEntries(resp.GeneratorMetadata)
		if page > 0 && digest == prevDigest {
			break
		}
		prevDigest = digest
		remaining := maxCascadeMetadataRows - len(allEntries)
		if remaining <= 0 {
			break
		}
		if n > remaining {
			n = remaining
		}
		allEntries = append(allEntries, resp.GeneratorMetadata[:n]...)
		offset += n
		if len(allEntries) >= maxCascadeMetadataRows {
			break
		}
	}

	return buildCascadeGeneratorSnapshot(cascadeID, allEntries), nil
}

func digestRawGeneratorEntries(entries []rawCascadeGeneratorEntry) [32]byte {
	b, _ := json.Marshal(entries)
	return sha256.Sum256(b)
}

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
		tpsSum        float64
		tpsCount      int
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
		if modelID != "" {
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
		if ctxTokens == 0 && snap.EstimatedTokensUsed > 0 {
			ctxTokens = snap.EstimatedTokensUsed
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

		if extractCascadeErrorHint(cm.Error) == "" {
			if ttftMsPtr != nil && *ttftMsPtr > 0 {
				ttftSum += *ttftMsPtr
				ttftCount++
			}
			if durMsPtr != nil && *durMsPtr > 0 && outTokens > 0 {
				durSum += *durMsPtr
				durCount++
			}
			if tpsPtr != nil && *tpsPtr > 0 {
				tpsSum += *tpsPtr
				tpsCount++
			}
		}

		turn := CascadeGeneratorTurn{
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
		snap.Turns = append(snap.Turns, turn)

		turnTotal := safeSumInt64(inTokens, cacheRead, cacheWrite, outTokens)
		if turnTotal > 0 && turnTotal <= math.MaxInt64-snap.TotalTokens {
			snap.TotalTokens += turnTotal
		}
		if ctxTokens > 0 {
			snap.LatestContextTokens = ctxTokens
		}
		snap.LatestInputTokens = inTokens
		snap.LatestOutputTokens = outTokens
		snap.LatestCacheRead = cacheRead
		snap.LatestCacheWrite = cacheWrite
		snap.LatestReasoning = reasoning
		snap.LatestFirstTokenMs = ttftMsPtr
		snap.LatestDurationMs = durMsPtr
		snap.LatestTPS = tpsPtr
		snap.FirstTokenFallbackUsed = false
		snap.DurationFallbackUsed = false
		snap.TpsFallbackUsed = false
	}

	if snap.LatestContextTokens == 0 && snap.EstimatedTokensUsed > 0 {
		snap.LatestContextTokens = snap.EstimatedTokensUsed
	}
	if ttftCount > 0 {
		avg := int64(math.Round(float64(ttftSum) / float64(ttftCount)))
		snap.AvgFirstTokenMs = &avg
	}
	if durCount > 0 {
		avg := int64(math.Round(float64(durSum) / float64(durCount)))
		snap.AvgDurationMs = &avg
	}
	if tpsCount > 0 {
		avg := math.Round((tpsSum/float64(tpsCount))*10) / 10
		snap.AvgTPS = &avg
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

	snap.Status, snap.ErrorHint = classifyCascadeErrorStatus(latestChatErr, hadRetry, latestRetry, snap.LatestOutputTokens > 0)
	return snap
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
