package sse

import (
	"bytes"
	"encoding/json"
	"io"
	"math"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/codec"
)

func (o *DefaultStreamObserver) observeUsage(root, effective map[string]any) {
	if o.responseID == "" {
		o.responseID = rawResponseID(root)
	}
	eventType := codec.StringValue(root, "type")
	switch eventType {
	case "message_start", "message_delta", "message_stop":
		o.usageProtocol = "anthropic"
	case "response.created", "response.in_progress", "response.completed", "response.done", "response.incomplete", "response.failed":
		o.usageProtocol = "responses"
	}
	statusVal := codec.StringValue(effective, "status")
	_, hasStatus := effective["status"]
	statusNonCompleted := hasStatus && statusVal != "completed"
	knownIncomplete := codec.ResponsesIncompleteFinishReason(root) != ""
	responsesTerminal := ((eventType == "response.completed" || eventType == "response.done") && (!statusNonCompleted || knownIncomplete)) ||
		(eventType == "response.incomplete" && knownIncomplete)
	// Responses 只采信最终事件或非流式回包，忽略 created 中的预设档位。
	if responsesTerminal || (eventType == "" && (!statusNonCompleted || knownIncomplete)) {
		switch tier := codec.StringValue(effective, "service_tier"); tier {
		case "priority", "fast", "default":
			o.serviceTier = tier
		}
	}
	if eventType == "message_stop" || responsesTerminal {
		o.streamCompleted = true
		o.responseStatusIncomplete = false
	}
	if hasStatus {
		o.responseStatusIncomplete = !knownIncomplete && statusVal != "completed"
	}
	if message, ok := codec.MapValue(root, "message"); ok && eventType == "message_start" {
		effective = message
	}
	if codec.StringValue(effective, "type") == "message" {
		o.usageProtocol = "anthropic"
	}
	// Chat Completions permits a finish_reason followed by EOF; keep that contract.
	for _, item := range codec.ArrayValue(effective, "choices") {
		if choice, ok := item.(map[string]any); ok && codec.StringValue(choice, "finish_reason") != "" {
			o.streamCompleted = true
		}
	}
	for _, item := range codec.ArrayValue(effective, "candidates") {
		if candidate, ok := item.(map[string]any); ok && codec.StringValue(candidate, "finishReason") != "" {
			o.streamCompleted = true
		}
	}

	next := o.extractUsageSnapshot(root, effective)
	if next == nil {
		return
	}
	for _, container := range []map[string]any{root, effective} {
		for _, key := range []string{"usage", "usageMetadata"} {
			if usage, ok := codec.MapValue(container, key); ok && !validUsageNumbers(usage) {
				o.usageInvalid = true
				return
			}
		}
	}
	o.hasUpstreamUsage = true
	if (eventType == "message_delta" && next.OutputTokens != nil) ||
		(responsesTerminal && next.InputTokens != nil && next.OutputTokens != nil) {
		o.finalUsageObserved = true
	}
	o.mergeUsageSnapshot(next)
}

func (o *DefaultStreamObserver) extractUsageSnapshot(root, effective map[string]any) *codec.NeutralUsage {
	if _, ok := codec.MapValue(effective, "usageMetadata"); ok {
		o.usageProtocol = "gemini"
		return codec.GeminiUsageFromRoot(effective)
	}
	if _, ok := codec.MapValue(root, "usageMetadata"); ok {
		o.usageProtocol = "gemini"
		return codec.GeminiUsageFromRoot(root)
	}
	if usage, ok := codec.MapValue(effective, "usage"); ok {
		if _, present := usage["cache_read_input_tokens"]; present {
			o.usageProtocol = "anthropic"
		}
		if _, present := usage["cache_creation_input_tokens"]; present {
			o.usageProtocol = "anthropic"
		}
		if o.usageProtocol == "anthropic" {
			return codec.AnthropicUsage(usage)
		}
		if o.usageProtocol != "responses" {
			o.usageProtocol = "openai"
		}
		return codec.ParseOpenAIUsage(effective)
	}
	return nil
}

func (o *DefaultStreamObserver) mergeUsageSnapshot(next *codec.NeutralUsage) {
	if o.usage == nil {
		o.usage = &codec.NeutralUsage{}
	}
	merge := func(dst **int64, src *int64) {
		if src != nil {
			v := *src
			if v < 0 {
				o.usageInvalid = true
				v = 0
			}
			*dst = &v
		}
	}
	merge(&o.usage.InputTokens, next.InputTokens)
	merge(&o.usage.OutputTokens, next.OutputTokens)
	merge(&o.usage.CacheReadTokens, next.CacheReadTokens)
	merge(&o.usage.CacheWriteTokens, next.CacheWriteTokens)
	merge(&o.usage.ReasoningTokens, next.ReasoningTokens)
	merge(&o.usage.TotalTokens, next.TotalTokens)
	o.usage.InputExcludesCache = next.InputExcludesCache
	o.usage.OutputExcludesReasoning = next.OutputExcludesReasoning
	value := func(p *int64) int {
		if p == nil {
			return 0
		}
		return int(*p)
	}
	previousComponents := o.inputTokens + o.outputTokens + o.cacheReadTokens + o.cacheWriteTokens + o.reasoningTokens
	o.inputTokens = value(o.usage.InputTokens)
	o.outputTokens = value(o.usage.OutputTokens)
	o.cacheReadTokens = value(o.usage.CacheReadTokens)
	o.cacheWriteTokens = value(o.usage.CacheWriteTokens)
	o.reasoningTokens = value(o.usage.ReasoningTokens)
	o.usageInconsistent = false
	if o.usageProtocol != "anthropic" {
		if o.cacheReadTokens > o.inputTokens {
			o.usageInconsistent = true
		}
		o.inputTokens = max(0, o.inputTokens-o.cacheReadTokens)
	}
	if o.usageProtocol == "openai" || o.usageProtocol == "responses" {
		if o.reasoningTokens > o.outputTokens {
			o.usageInconsistent = true
		}
		o.outputTokens = max(0, o.outputTokens-o.reasoningTokens)
	}
	o.totalTokens = o.inputTokens + o.outputTokens + o.cacheReadTokens + o.cacheWriteTokens + o.reasoningTokens
	if next.TotalTokens == nil && o.usage.TotalTokens != nil && !o.usageInconsistent &&
		o.totalTokens > previousComponents && o.totalTokens > value(o.usage.TotalTokens) {
		o.usage.TotalTokens = nil
	}
	if o.usage.TotalTokens != nil {
		if value(o.usage.TotalTokens) != o.totalTokens {
			o.usageInconsistent = true
		}
		o.totalTokens = value(o.usage.TotalTokens)
	}
	if o.onContext != nil && !o.usageInvalid {
		ctxTokens := int64(o.inputTokens) + int64(o.cacheReadTokens) + int64(o.cacheWriteTokens)
		if ctxTokens > 0 {
			o.onContext(ctxTokens)
		}
	}
}

func validUsageNumbers(usage map[string]any) bool {
	for key, value := range usage {
		switch key {
		case "prompt_tokens", "input_tokens", "completion_tokens", "output_tokens", "total_tokens",
			"cached_tokens", "cache_read_tokens", "cache_read_input_tokens", "cache_creation_input_tokens", "reasoning_tokens",
			"prompt_cache_hit_tokens", "prompt_cache_miss_tokens",
			"promptTokenCount", "candidatesTokenCount", "cachedContentTokenCount", "thoughtsTokenCount", "totalTokenCount",
			"prompt_token_count", "candidates_token_count", "cached_content_token_count", "thoughts_token_count", "total_token_count":
			n, ok := value.(float64)
			if !ok || n < 0 || n >= 1<<53 || math.Trunc(n) != n {
				return false
			}
		case "prompt_tokens_details", "input_tokens_details", "completion_tokens_details", "output_tokens_details":
			if value != nil {
				details, ok := value.(map[string]any)
				if !ok || !validUsageNumbers(details) {
					return false
				}
			}
		}
	}
	return true
}

func (o *DefaultStreamObserver) usageComplete() bool {
	return o.usage != nil && o.usage.InputTokens != nil && o.usage.OutputTokens != nil &&
		o.streamCompleted && !o.usageInvalid && !o.usageInconsistent && !o.responseError && !o.responseStatusIncomplete &&
		(o.finalUsageObserved || (o.usageProtocol != "anthropic" && o.usageProtocol != "responses"))
}

// BeginContinuation 封存上一轮的实际用量，保留整条下游流的时间线。
func (o *DefaultStreamObserver) BeginContinuation() {
	o.previousTurns = o.ApplyUsage(nil, true)
	o.turnUsage = turnUsage{}
	o.responseModelID = ""
	o.toolCalls = nil
	o.toolCallName = ""
	o.outputText.Reset()
	o.lastActivityKey = ""
	o.lastChunkTime = time.Now()
}

// AccumulatedUsage 返回当前下游响应中所有上游请求的协议用量。
func (o *DefaultStreamObserver) AccumulatedUsage() *codec.NeutralUsage {
	if o.previousTurns == nil {
		return o.usage
	}
	return o.ApplyUsage(nil, true).UpstreamUsage
}

func (m *SSEMetrics) generation() model.GenerationUsage {
	return model.GenerationUsage{
		ModelID: m.ResponseModelID, ServiceTier: m.ServiceTier,
		Input: int64(m.InputTokens), Output: int64(m.OutputTokens), Reasoning: int64(m.ReasoningTokens),
		CacheRead: int64(m.CacheReadTokens), CacheWrite: int64(m.CacheWriteTokens),
		CacheReported: m.UpstreamUsage != nil && m.UpstreamUsage.CacheReadTokens != nil && m.UpstreamUsage.InputTokens != nil,
		Reported:      m.UsageReports > 0, Complete: m.UsageComplete,
	}
}

// AddPreviousUsage 只对独立上游请求相加，同一请求内的事件使用累计快照。
func (m *SSEMetrics) AddPreviousUsage(previous *SSEMetrics) {
	if previous == nil {
		return
	}
	current := m.ContextTokens()
	turns := previous.Generations
	if len(turns) == 0 {
		turns = []model.GenerationUsage{previous.generation()}
	}
	m.Generations = append(turns[:len(turns):len(turns)], m.generation())
	m.lastTurnContext = &current
	m.InputTokens += previous.InputTokens
	m.OutputTokens += previous.OutputTokens
	m.CacheReadTokens += previous.CacheReadTokens
	m.CacheWriteTokens += previous.CacheWriteTokens
	m.ReasoningTokens += previous.ReasoningTokens
	m.TotalTokens += previous.TotalTokens
	m.UsageReports += previous.UsageReports
	if m.ServiceTier != previous.ServiceTier {
		switch {
		case m.ServiceTier == "" || previous.ServiceTier == "":
			m.ServiceTier = ""
		case m.ServiceTier == "default" || previous.ServiceTier == "default" || previous.ServiceTier == "mixed":
			m.ServiceTier = "mixed"
		}
	}
	m.UpstreamUsage = sumTurnUsage(previous.UpstreamUsage, m.UpstreamUsage, int64(m.TotalTokens))
	m.UsageComplete = m.UsageComplete && previous.UsageComplete
}

// ContextTokens 返回最新一轮的输入水位，计费字段仍累加所有纠偏轮次。
func (m *SSEMetrics) ContextTokens() int64 {
	if m.lastTurnContext != nil {
		return *m.lastTurnContext
	}
	return int64(m.InputTokens) + int64(m.CacheReadTokens) + int64(m.CacheWriteTokens)
}

func sumTurnUsage(a, b *codec.NeutralUsage, total int64) *codec.NeutralUsage {
	if a == nil && b == nil {
		return nil
	}
	if a == nil {
		a = &codec.NeutralUsage{}
	}
	if b == nil {
		b = &codec.NeutralUsage{}
	}
	add := func(x, y *int64) *int64 {
		if x == nil {
			return y
		}
		if y == nil {
			return x
		}
		n := *x + *y
		return &n
	}
	return &codec.NeutralUsage{
		InputTokens:             add(a.InputTokens, b.InputTokens),
		OutputTokens:            add(a.OutputTokens, b.OutputTokens),
		CacheReadTokens:         add(a.CacheReadTokens, b.CacheReadTokens),
		CacheWriteTokens:        add(a.CacheWriteTokens, b.CacheWriteTokens),
		ReasoningTokens:         add(a.ReasoningTokens, b.ReasoningTokens),
		TotalTokens:             &total,
		InputExcludesCache:      a.InputExcludesCache || b.InputExcludesCache,
		OutputExcludesReasoning: a.OutputExcludesReasoning || b.OutputExcludesReasoning,
	}
}

func (o *DefaultStreamObserver) usageReportCount() int {
	if u := o.usage; u != nil && (u.InputTokens != nil || u.OutputTokens != nil || u.TotalTokens != nil) {
		return 1
	}
	return 0
}

// ApplyUsage 将流观测器的累计用量回填至 SSEMetrics。
func (o *DefaultStreamObserver) ApplyUsage(metrics *SSEMetrics, complete bool) *SSEMetrics {
	return o.ApplyUsageWithSpeed(metrics, nil, complete)
}

// ApplyUsageWithSpeed 将流观测器用量与速率指标回填至 SSEMetrics。
func (o *DefaultStreamObserver) ApplyUsageWithSpeed(metrics *SSEMetrics, speed *model.StreamMetrics, complete bool) *SSEMetrics {
	if metrics == nil {
		metrics = &SSEMetrics{}
	}
	metrics.UpstreamUsage = o.usage
	metrics.UsageReports = o.usageReportCount()
	metrics.ResponseID = o.responseID
	metrics.ServiceTier = o.serviceTier
	metrics.ResponseModelID = o.responseModelID
	metrics.Generations = nil
	metrics.ResponseError = metrics.ResponseError || o.responseError
	metrics.UsageComplete = complete && o.usageComplete() && !metrics.ResponseError
	metrics.InputTokens, metrics.OutputTokens = o.inputTokens, o.outputTokens
	metrics.CacheReadTokens, metrics.CacheWriteTokens = o.cacheReadTokens, o.cacheWriteTokens
	metrics.ReasoningTokens, metrics.TotalTokens = o.reasoningTokens, o.totalTokens
	metrics.AddPreviousUsage(o.previousTurns)
	metrics.ToolCallName = o.toolCallName
	metrics.ToolCalls = o.toolCalls
	metrics.ThoughtSignatures = o.thoughtSignatures
	metrics.OutputText = o.outputText.String()
	if speed != nil && (speed.FirstTokenMs > 0 || speed.PerformanceOutputTokens > 0) {
		if speed.FirstTokenMs > 0 {
			metrics.FirstTokenMs = speed.FirstTokenMs
		}
		if speed.FirstTextMs > 0 {
			metrics.FirstTextMs = speed.FirstTextMs
		}
		if speed.LastTokenMs > 0 {
			metrics.LastTokenMs = speed.LastTokenMs
		}
		metrics.GenerationDurationMs = speed.GenerationDurationMs
		if speed.TokensPerSecond != nil {
			metrics.TokensPerSecond = *speed.TokensPerSecond
		} else {
			metrics.TokensPerSecond = 0
		}
		metrics.TimePerOutputTokenMs = speed.TimePerOutputTokenMs
		metrics.PerformanceOutputTokens = speed.PerformanceOutputTokens
		metrics.FirstChunkPerformanceTokens = speed.FirstChunkPerformanceTokens
		metrics.SpeedMetricsVersion = speed.SpeedMetricsVersion
		metrics.SpeedPrecision = speed.SpeedPrecision
		metrics.SpeedUnmeasurableReason = speed.SpeedUnmeasurableReason
		metrics.MaxChunkGapMs = speed.MaxChunkGapMs
		metrics.StallCount = speed.StallCount
		metrics.StallDurationMs = speed.StallDurationMs
	}
	return metrics
}

const maxObservedOutputTextBytes = 4096

func (o *DefaultStreamObserver) appendOutputText(text string) {
	if text == "" || o.outputText.Len() >= maxObservedOutputTextBytes {
		return
	}
	rem := maxObservedOutputTextBytes - o.outputText.Len()
	if len(text) > rem {
		for rem > 0 && (text[rem]&0xC0) == 0x80 {
			rem--
		}
		if rem <= 0 {
			return
		}
		text = text[:rem]
	}
	o.outputText.WriteString(text)
}

// ObserveResponseUsage 从已捕获的有界 JSON、JSON 数组或 SSE body 提取上游原始用量。
func ObserveResponseUsage(body []byte) (*codec.NeutralUsage, bool) {
	o := NewStreamObserver(nil)
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) > 0 && (trimmed[0] == '{' || trimmed[0] == '[') {
		o.parsePayloadBytes(trimmed, time.Now())
		o.streamCompleted = true
		o.finalUsageObserved = true
	} else {
		_ = o.FeedBytes(body)
		o.finishEvents()
	}
	return o.usage, o.usageComplete()
}

// ObserveNonStreamUsage 从非流式 JSON 响应中提取用量并写入 SSEMetrics。
func ObserveNonStreamUsage(body []byte, metrics *SSEMetrics, onModel ...func(string)) *SSEMetrics {
	o := NewStreamObserver(nil, onModel...)
	o.parsePayloadBytes(body, time.Now())
	o.streamCompleted = true
	o.finalUsageObserved = true
	metrics = o.ApplyUsage(metrics, true)
	reason := ReasonNonStreaming
	metrics.SpeedUnmeasurableReason = &reason
	return metrics
}

const maxUpstreamResponseIDBytes = 256

// SafeResponseID 校验上游响应 ID 的长度与字符安全性。
func SafeResponseID(id string) string {
	if id == "" || len(id) > maxUpstreamResponseIDBytes || !utf8.ValidString(id) ||
		strings.IndexFunc(id, func(r rune) bool { return unicode.IsControl(r) || unicode.IsSpace(r) }) >= 0 {
		return ""
	}
	return id
}

func rawResponseID(root map[string]any) string {
	if id := SafeResponseID(codec.StringValue(root, "responseId")); id != "" {
		return id
	}
	for _, key := range []string{"response", "message"} {
		if nested, ok := codec.MapValue(root, key); ok {
			if id := SafeResponseID(codec.FirstStringValue([]string{"responseId", "id"}, nested)); id != "" {
				return id
			}
		}
	}
	if root["choices"] != nil || root["output"] != nil || root["object"] == "response" ||
		root["object"] == "chat.completion" || root["object"] == "chat.completion.chunk" || root["type"] == "message" {
		return SafeResponseID(codec.StringValue(root, "id"))
	}
	return ""
}

func rawResponseModelID(value any) string {
	switch root := value.(type) {
	case map[string]any:
		for _, key := range []string{"response", "message"} {
			if nested, ok := root[key].(map[string]any); ok {
				if modelID := rawResponseModelID(nested); modelID != "" {
					return modelID
				}
			}
		}
		for _, key := range []string{"model", "modelVersion"} {
			if modelID, ok := root[key].(string); ok && strings.TrimSpace(modelID) != "" {
				return modelID
			}
		}
	case []any:
		for _, item := range root {
			if modelID := rawResponseModelID(item); modelID != "" {
				return modelID
			}
		}
	}
	return ""
}

func rawResponseFailed(value any) bool {
	switch root := value.(type) {
	case map[string]any:
		if feedback, ok := codec.MapValue(root, "promptFeedback"); ok && codec.StringValue(feedback, "blockReason") != "" {
			return true
		}
		if codec.ResponsesIncompleteFinishReason(root) != "" {
			return false
		}
		if root["error"] != nil || root["incomplete_details"] != nil || root["type"] == "error" ||
			root["type"] == "response.failed" || root["type"] == "response.incomplete" || root["status"] == "failed" || root["status"] == "incomplete" {
			return true
		}
		for _, key := range []string{"response", "message"} {
			if nested, ok := root[key].(map[string]any); ok && rawResponseFailed(nested) {
				return true
			}
		}
	case []any:
		for _, item := range root {
			if rawResponseFailed(item) {
				return true
			}
		}
	}
	return false
}

// NotifyResponseModel 发布解析得到的上游响应模型 ID。
func NotifyResponseModel(modelID string, callbacks []func(string)) {
	if modelID == "" {
		return
	}
	for _, callback := range callbacks {
		if callback != nil {
			callback(modelID)
		}
	}
}

const MaxResponseIdentityBytes = 64 * 1024

// ObserveResponseModel 从有界非流式响应中探测真实模型 ID 与错误状态。
func ObserveResponseModel(body []byte, callbacks ...func(string)) bool {
	if len(body) > MaxResponseIdentityBytes {
		return false
	}
	var value any
	if json.Unmarshal(body, &value) == nil {
		NotifyResponseModel(rawResponseModelID(value), callbacks)
		return rawResponseFailed(value)
	}
	return false
}

type responseIdentityCapture struct {
	bytes.Buffer
	overflow bool
}

func (c *responseIdentityCapture) Write(p []byte) (int, error) {
	n := len(p)
	remaining := MaxResponseIdentityBytes - c.Len()
	if n > remaining {
		c.overflow = true
		p = p[:remaining]
	}
	_, _ = c.Buffer.Write(p)
	return n, nil
}

// CopyResponseWithUsageObservation 流式拷贝非流式响应并在缓冲上限内观测用量与模型 ID。
func CopyResponseWithUsageObservation(w io.Writer, body io.Reader, onModel func(string)) (*SSEMetrics, error) {
	capture := &responseIdentityCapture{}
	_, err := io.Copy(w, io.TeeReader(body, capture))
	if !capture.overflow {
		metrics := ObserveNonStreamUsage(capture.Bytes(), nil, onModel)
		metrics.UsageComplete = metrics.UsageComplete && err == nil
		return metrics, err
	}
	return &SSEMetrics{}, err
}
