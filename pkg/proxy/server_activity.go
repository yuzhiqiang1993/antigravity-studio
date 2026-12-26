package proxy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/byok"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/codec"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/requestctx"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/sse"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func nonEmptyString(value string) *string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func isStudioAuxiliaryHeader(r *http.Request) (string, bool) {
	if r == nil {
		return "", false
	}
	switch p := strings.TrimSpace(r.Header.Get(model.HeaderStudioRequestPurpose)); p {
	case string(requestctx.CompressionStatePromptOptimize), string(requestctx.CompressionStatePromptPrediction), string(requestctx.CompressionStateTitleGeneration):
		return p, true
	default:
		return "", false
	}
}

func isPromptPredictionRequest(r *http.Request) bool {
	purpose, _ := isStudioAuxiliaryHeader(r)
	return purpose == string(requestctx.CompressionStatePromptPrediction)
}

func isPromptPredictionLog(log *model.ActivityLog) bool {
	return log.CompressionState != nil && *log.CompressionState == string(requestctx.CompressionStatePromptPrediction)
}

func isStudioSessionTitleActivityLog(log *model.ActivityLog) bool {
	if log == nil || log.CompressionState == nil || *log.CompressionState != string(requestctx.CompressionStateTitleGeneration) {
		return false
	}
	if strings.EqualFold(strings.TrimSpace(log.Path), "/studio/session-title") {
		return true
	}
	if log.ExtraMetadataJSON != nil && strings.Contains(*log.ExtraMetadataJSON, `"`+requestctx.StudioSessionTitlePurposeSubtype+`"`) {
		return true
	}
	return false
}

// applyActivityMetrics 只映射公共指标；归因、计价、终态和官方 TTFT 回退由调用方保留。
// 普通请求保持历史零值语义；Studio 辅助请求的缺失上游用量保持 nil。
func applyActivityMetrics(log *model.ActivityLog, metrics *sse.SSEMetrics, preserveUnknownOpt ...bool) {
	prediction := isPromptPredictionLog(log)
	preserveUnknown := prediction || (log.CompressionState != nil && *log.CompressionState == string(requestctx.CompressionStatePromptOptimize)) ||
		isStudioSessionTitleActivityLog(log)
	totalTokens := 0
	if !preserveUnknown {
		log.TotalTokens = &totalTokens
	}
	if metrics == nil {
		return
	}
	totalTokens = metrics.TotalTokens
	if metrics.FirstTokenMs > 0 {
		log.FirstTokenMs = &metrics.FirstTokenMs
	}
	if metrics.FirstTextMs > 0 {
		log.FirstTextMs = &metrics.FirstTextMs
	}
	log.LastTokenMs = &metrics.LastTokenMs
	log.TokensPerSecond = &metrics.TokensPerSecond
	log.GenerationDurationMs = &metrics.GenerationDurationMs
	log.InputTokens = &metrics.InputTokens
	log.OutputTokens = &metrics.OutputTokens
	if !prediction && metrics.ToolCallName != "" {
		name := metrics.ToolCallName
		log.ToolCallName = &name
	}
	log.CacheWriteTokens = &metrics.CacheWriteTokens
	cacheRead := metrics.CacheReadTokens
	log.CacheReadTokens = &cacheRead
	reasoning := metrics.ReasoningTokens
	log.ReasoningTokens = &reasoning
	if preserveUnknown {
		usage := metrics.UpstreamUsage
		if usage == nil {
			usage = &codec.NeutralUsage{}
		}
		observed := func(value int, raw *int64) *int {
			if raw == nil {
				return nil
			}
			return &value
		}
		log.TotalTokens = observed(metrics.TotalTokens, usage.TotalTokens)
		log.InputTokens = observed(metrics.InputTokens, usage.InputTokens)
		log.OutputTokens = observed(metrics.OutputTokens, usage.OutputTokens)
		log.CacheReadTokens = observed(metrics.CacheReadTokens, usage.CacheReadTokens)
		log.CacheWriteTokens = observed(metrics.CacheWriteTokens, usage.CacheWriteTokens)
		log.ReasoningTokens = observed(metrics.ReasoningTokens, usage.ReasoningTokens)
	}
	log.TimePerOutputTokenMs = metrics.TimePerOutputTokenMs
	log.PerformanceOutputTokens = &metrics.PerformanceOutputTokens
	log.FirstChunkPerformanceTokens = &metrics.FirstChunkPerformanceTokens
	log.SpeedMetricsVersion = &metrics.SpeedMetricsVersion
	log.SpeedUnmeasurableReason = metrics.SpeedUnmeasurableReason
	log.MaxChunkGapMs = &metrics.MaxChunkGapMs
	log.StallCount = metrics.StallCount
	log.StallDurationMs = &metrics.StallDurationMs
}

// recordPendingActivity 在请求进入转发前即时投递一条半成品日志（status_code=0），
// 让前端列表立刻出现"在途"行；终态由同一 reqID 的 INSERT OR REPLACE 覆盖写回。
func (s *Server) recordPendingActivity(reqID, method, path, sessionID, clientSource, modelID string, ts int64, isSubagent, isOfficial bool, compressionState requestctx.ContextCompressionState, checkpointIndex *int, byokRoute *byok.BYOKRoute, purpose *requestctx.RequestPurposeInfo) {
	if s.activityStore == nil {
		return
	}
	pending := &model.ActivityLog{
		ID:                    reqID,
		Timestamp:             ts,
		Method:                method,
		Path:                  path,
		StatusCode:            0, // 0 = 在途挂起
		IsSubagent:            isSubagent,
		IsOfficialPassthrough: isOfficial,
		CheckpointIndex:       checkpointIndex,
	}
	if modelID != "" {
		m := modelID
		pending.ModelID = &m
	}
	if clientSource != "" {
		c := clientSource
		pending.ClientSource = &c
	}
	if sessionID != "" {
		sid := sessionID
		pending.SessionID = &sid
	}
	if compressionState != "" {
		state := string(compressionState)
		pending.CompressionState = &state
	}
	if byokRoute != nil {
		pending.ProviderName = nonEmptyString(strings.TrimSpace(byokRoute.Provider.Name))
		if byokRoute.Variant != nil && byokRoute.Binding != nil {
			identity, _ := json.Marshal(resolvedBYOKModelIdentity(byokRoute, nil, modelID))
			pending.ModelIdentityJSON = nonEmptyString(string(identity))
		}
	}
	meta := &activityMetadata{ActivityUsage: store.NewActivityUsage(false)}
	if purpose != nil {
		meta.PurposeMetadata = purpose.Metadata()
	}
	metadata, _ := json.Marshal(meta)
	pending.ExtraMetadataJSON = new(string(metadata))
	s.enqueueActivity(pending, nil)
}

// captureActivityPayload 按开发者模式决定是否采集请求/响应原文
// 体积上限为单侧 16KB，超出截断。
func (s *Server) captureActivityPayload(enabled bool, request *http.Request, reqBody []byte, respHeaders map[string]string, respBody []byte) *model.ActivityPayload {
	if !enabled || s.activityStore == nil || isPromptPredictionRequest(request) {
		return nil
	}
	const maxCapture = 16 * 1024
	truncate := func(v []byte) string {
		// 先截断再复制，避免异步日志继续引用完整报文。
		return string(v[:min(len(v), maxCapture)])
	}
	reqHeaders := collectRequestHeaders(request)
	payload := &model.ActivityPayload{}
	if len(reqHeaders) > 0 {
		if b, err := json.Marshal(reqHeaders); err == nil {
			h := string(b)
			payload.RequestHeadersJSON = &h
		}
	}
	if len(reqBody) > 0 {
		b := truncate(reqBody)
		payload.RequestBody = &b
	}
	if len(respHeaders) > 0 {
		if b, err := json.Marshal(respHeaders); err == nil {
			h := string(b)
			payload.ResponseHeadersJSON = &h
		}
	}
	if len(respBody) > 0 {
		b := truncate(respBody)
		payload.ResponseBody = &b
	}
	if payload.RequestHeadersJSON == nil && payload.RequestBody == nil &&
		payload.ResponseHeadersJSON == nil && payload.ResponseBody == nil {
		return nil
	}
	return payload
}

func isSensitiveRequestHeader(lowerKey string) bool {
	switch lowerKey {
	case "authorization", "proxy-authorization", "cookie", "set-cookie",
		model.HeaderXAPIKey, model.HeaderAPIKey, model.HeaderGoogleAPIKey, "x-auth-token":
		return true
	default:
		return false
	}
}

// collectRequestHeaders 提取需要落库的请求头（过滤敏感与噪音头）。
func collectRequestHeaders(r *http.Request) map[string]string {
	headers := make(map[string]string)
	for key, values := range r.Header {
		if len(values) == 0 {
			continue
		}
		if isSensitiveRequestHeader(strings.ToLower(key)) {
			continue
		}
		headers[key] = values[0]
	}
	return headers
}

// developerModeEnabled 读取配置的开发者模式开关，控制请求/响应原文落库。
func (s *Server) developerModeEnabled() bool {
	if s.configStore == nil {
		return false
	}
	snap := s.configStore.ReadOnlySnapshot()
	return snap != nil && snap.DeveloperMode
}

// collectNonChatLogsEnabled 读取非会话接口日志采集开关（零拷贝）。
func (s *Server) collectNonChatLogsEnabled() bool {
	if s.configStore == nil {
		return false
	}
	snap := s.configStore.ReadOnlySnapshot()
	return snap != nil && snap.CollectNonChatLogs
}

// activityPersistenceEnabled 读取配置的活动日志持久化开关。
// 关闭时仅保留内存事件流，不再写入 SQLite。
func (s *Server) activityPersistenceEnabled() bool {
	if s.configStore == nil {
		return true
	}
	snap := s.configStore.ReadOnlySnapshot()
	return snap == nil || snap.ActivityPersistenceEnabled
}

func requestLogError(r *http.Request, err error) string {
	return requestLogValue(r, fmt.Sprint(err))
}

// requestLogValue 不让 Studio 辅助请求的错误正文、URL 或响应片段进入普通进程日志。
// 开发者模式的原文采集仍由有界 payload 单独控制。
func requestLogValue(r *http.Request, value string) string {
	if purpose, ok := isStudioAuxiliaryHeader(r); ok {
		return "[" + purpose + " details omitted]"
	}
	return value
}

// enqueueActivity 统一的日志落库入口：关闭持久化时仍走内存广播管线，不写入 SQLite。
func (s *Server) enqueueActivity(log *model.ActivityLog, payload *model.ActivityPayload) {
	if s.activityStore == nil || log == nil {
		return
	}
	if isPromptPredictionLog(log) {
		log.HasPayload, payload = false, nil
		if log.ErrorMessage != nil {
			log.ErrorMessage = new("Next prompt prediction failed")
		}
	} else if log.ErrorMessage != nil {
		if log.CompressionState != nil && *log.CompressionState == string(requestctx.CompressionStatePromptOptimize) {
			log.ErrorMessage = new("Prompt optimization failed; upstream details omitted")
		} else if isStudioSessionTitleActivityLog(log) {
			log.ErrorMessage = new("Session title generation failed; upstream details omitted")
		}
	}
	if !s.activityPersistenceEnabled() {
		log.HasPayload = false
		s.activityStore.EnqueueTransient(log)
		return
	}
	s.activityStore.Enqueue(log, payload)
}

// activityUsageMetadata prices one observed attempt, never an aggregate across retries.
func (s *Server) activityUsageMetadata(modelID string, identity *model.ActivityModelIdentity, metrics *sse.SSEMetrics, complete, official bool, purpose requestctx.RequestPurposeInfo) *activityMetadata {
	usageComplete := metrics != nil && metrics.UsageComplete && complete
	metadata := &activityMetadata{ActivityUsage: store.NewActivityUsage(usageComplete), PurposeMetadata: purpose.Metadata()}
	if metrics == nil {
		return metadata
	}
	if purpose.CompressionState != requestctx.CompressionStatePromptPrediction && len(metrics.ToolCalls) > 0 {
		metadata.ToolCalls = metrics.ToolCalls
	}
	if metrics.SpeedMetricsVersion == sse.SpeedMetricsVersionGeneration &&
		metrics.SpeedUnmeasurableReason == nil &&
		metrics.TokensPerSecond > 0 &&
		metrics.SpeedPrecision != "" {
		metadata.SpeedPrecision = metrics.SpeedPrecision
	}
	if id := codec.SafeResponseID(metrics.ResponseID); id != "" {
		metadata.ResponseID = id
	}
	if metrics.GeneratedImageCount > 0 {
		metadata.GeneratedImageCount = metrics.GeneratedImageCount
	}
	if metrics.GeneratedImageMimeType != "" {
		metadata.GeneratedImageMimeType = metrics.GeneratedImageMimeType
	}
	if requestctx.IsStudioAuxiliaryPurposeInfo(purpose) {
		usage := metrics.UpstreamUsage
		// 空 usage 或仅有总量不能计价；字段指针非 nil 的显式零仍是已知用量。
		if usage == nil || (usage.InputTokens == nil && usage.OutputTokens == nil &&
			usage.CacheReadTokens == nil && usage.CacheWriteTokens == nil && usage.ReasoningTokens == nil) {
			return metadata
		}
	}
	if catalog := s.GetPricingCatalog(); catalog != nil {
		// All candidate lookups and the recorded revision must use one immutable snapshot.
		snapshot := catalog.Snapshot()
		keys := snapshot.ModelIdentities().UsagePriceKeys(modelID, official, identity)
		if !official && identity.BYOKPriceSuffix() == "" && strings.TrimSpace(modelID) != "" && !slices.Contains(keys, modelID) {
			keys = append(keys, modelID)
		}
		estimate := snapshot.EstimateCostWithKeys(keys, int64(metrics.InputTokens), int64(metrics.OutputTokens),
			int64(metrics.CacheReadTokens), int64(metrics.CacheWriteTokens), int64(metrics.ReasoningTokens))
		metadata.ApplyEstimate(snapshot.Revision(), estimate)
	}
	return metadata
}

// applyTerminalActivityError 不将 HTTP 200 当作响应体成功，也不覆盖已有真实错误。
// 取消优先标识为 REQUEST_CANCELLED，仍保留已捕获的错误原文。
func applyTerminalActivityError(log *model.ActivityLog, requestErr error, source, message string) {
	if errors.Is(requestErr, context.Canceled) {
		source = model.ErrorSourceRequestCancelled
		log.ErrorSource = &source
		if message == "" {
			message = "客户端取消了请求"
		}
	}
	if source != "" && (log.ErrorSource == nil || *log.ErrorSource == "") {
		log.ErrorSource = &source
	}
	if message != "" && (log.ErrorMessage == nil || *log.ErrorMessage == "") {
		log.ErrorMessage = &message
	}
}
