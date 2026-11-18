package proxy

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

var errIncompleteSSE = errors.New("上游 SSE 在协议终止事件前结束")

// StreamSSEThrough 增量直通传输，兼顾实时打字机与 Version 5 Token / TPS 统计
func StreamSSEThrough(
	w http.ResponseWriter,
	r io.Reader,
	onChunk func(tokens int, isFirst bool),
	onModel ...func(string),
) (*SSEMetrics, error) {
	return StreamSSEThroughWithStart(w, r, time.Time{}, onChunk, onModel...)
}

// StreamSSEThroughWithStart 增量直通传输（支持注入全局请求起始时间，确保 TTFT 涵盖上游建连与首字前置耗时）
func StreamSSEThroughWithStart(
	w http.ResponseWriter,
	r io.Reader,
	startTime time.Time,
	onChunk func(tokens int, isFirst bool),
	onModel ...func(string),
) (*SSEMetrics, error) {
	return StreamSSEThroughWithContext(w, r, startTime, onChunk, nil, onModel...)
}

// StreamSSEHooks 定义流式直通观测期间的可选实时回调。
type StreamSSEHooks struct {
	OnChunk    func(tokens int, isFirst bool)
	OnContext  func(contextTokens int64)
	OnActivity func(kind, toolName, target string)
	OnModel    []func(string)
}

// StreamSSEThroughWithContext 增量直通传输并实时回调上下文 Token 水位（Input + CacheRead + CacheWrite）
func StreamSSEThroughWithContext(
	w http.ResponseWriter,
	r io.Reader,
	startTime time.Time,
	onChunk func(tokens int, isFirst bool),
	onContext func(contextTokens int64),
	onModel ...func(string),
) (*SSEMetrics, error) {
	return StreamSSEThroughWithHooks(w, r, startTime, StreamSSEHooks{
		OnChunk:   onChunk,
		OnContext: onContext,
		OnModel:   onModel,
	})
}

// StreamSSEThroughWithHooks 增量直通传输并挂载实时分块、上下文与动作观测回调。
func StreamSSEThroughWithHooks(
	w http.ResponseWriter,
	r io.Reader,
	startTime time.Time,
	hooks StreamSSEHooks,
) (*SSEMetrics, error) {
	flusher, _ := w.(http.Flusher)

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	start := time.Now()
	if !startTime.IsZero() {
		start = startTime
	}
	observer := NewStreamObserverWithStartTime(start, hooks.OnChunk, hooks.OnModel...)
	observer.onContext = hooks.OnContext
	observer.onActivity = hooks.OnActivity

	type rawReadResult struct {
		chunk []byte
		err   error
	}
	readCh := make(chan rawReadResult)
	nextRead := make(chan struct{})
	stopRead := make(chan struct{})
	defer close(stopRead)
	go func() {
		defer close(readCh)
		bufPtr := sseBufferPool.Get().(*[]byte)
		defer sseBufferPool.Put(bufPtr)
		buf := *bufPtr
		for {
			n, err := r.Read(buf)
			if err != nil {
				// 归还 bufPtr 前退出：若携带尾片则独立拷贝，避免主循环读写已归还池中的缓冲区产生数据竞争。
				var tail []byte
				if n > 0 {
					tail = append([]byte(nil), buf[:n]...)
				}
				select {
				case readCh <- rawReadResult{chunk: tail, err: err}:
				case <-stopRead:
				}
				return
			}
			// 零拷贝交付：读协程在收到 nextRead 前不会复用 buf，消费方（FeedBytes 内部拷贝、
			// io.Writer 不得保留 p）用完 chunk 后才发 nextRead，退出时也不再访问 chunk。
			select {
			case readCh <- rawReadResult{chunk: buf[:n], err: nil}:
			case <-stopRead:
				return
			}
			select {
			case <-nextRead:
			case <-stopRead:
				return
			}
		}
	}()

	keepAliveInterval := currentSSEKeepAliveInterval()
	keepAliveTimer := time.NewTimer(keepAliveInterval)
	defer keepAliveTimer.Stop()

	var streamErr error
readLoop:
	for {
		var res rawReadResult
		var ok bool
		select {
		case res, ok = <-readCh:
			if !keepAliveTimer.Stop() {
				select {
				case <-keepAliveTimer.C:
				default:
				}
			}
			keepAliveTimer.Reset(keepAliveInterval)
			if !ok {
				res.err = io.EOF
			}
		case <-keepAliveTimer.C:
			if _, writeErr := io.WriteString(w, ": keepalive\n\n"); writeErr != nil {
				streamErr = writeErr
				if closer, ok := r.(io.Closer); ok {
					_ = closer.Close()
				}
				break readLoop
			}
			if flusher != nil {
				flusher.Flush()
			}
			keepAliveTimer.Reset(keepAliveInterval)
			continue
		}

		if len(res.chunk) > 0 {
			chunk := res.chunk
			// Publish upstream metadata before a slow downstream write can block it.
			_ = observer.FeedBytes(chunk)
			_, writeErr := w.Write(chunk)
			if writeErr != nil {
				streamErr = writeErr
				if closer, ok := r.(io.Closer); ok {
					_ = closer.Close()
				}
				break readLoop
			}
			if flusher != nil {
				flusher.Flush()
			}
		}
		if res.err != nil {
			if errors.Is(res.err, io.EOF) {
				break
			}
			streamErr = res.err
			break
		}
		select {
		case nextRead <- struct{}{}:
		case <-stopRead:
		}
	}

	duration := time.Since(start).Milliseconds()
	m := observer.Finalize(duration, http.StatusOK)
	if streamErr == nil && !observer.streamCompleted && !observer.responseError {
		streamErr = errIncompleteSSE
	}

	tps := 0.0
	if m.TokensPerSecond != nil {
		tps = *m.TokensPerSecond
	}

	return &SSEMetrics{
		upstreamUsage:               observer.usage,
		ResponseError:               observer.responseError,
		ResponseID:                  observer.responseID,
		UsageComplete:               observer.usageComplete() && streamErr == nil,
		FirstTokenMs:                m.FirstTokenMs,
		FirstTextMs:                 m.FirstTextMs,
		LastTokenMs:                 m.LastTokenMs,
		TotalTokens:                 m.TotalTokens,
		TokensPerSecond:             tps,
		GenerationDurationMs:        m.GenerationDurationMs,
		TimePerOutputTokenMs:        m.TimePerOutputTokenMs,
		PerformanceOutputTokens:     m.PerformanceOutputTokens,
		FirstChunkPerformanceTokens: m.FirstChunkPerformanceTokens,
		SpeedMetricsVersion:         m.SpeedMetricsVersion,
		SpeedUnmeasurableReason:     m.SpeedUnmeasurableReason,
		MaxChunkGapMs:               m.MaxChunkGapMs,
		StallCount:                  m.StallCount,
		StallDurationMs:             m.StallDurationMs,
		InputTokens:                 m.InputTokens,
		OutputTokens:                m.OutputTokens,
		CacheReadTokens:             observer.cacheReadTokens,
		CacheWriteTokens:            observer.cacheWriteTokens,
		ReasoningTokens:             observer.reasoningTokens,
		ToolCallName:                observer.toolCallName,
		ToolCalls:                   observer.toolCalls,
		ThoughtSignatures:           observer.thoughtSignatures,
		OutputText:                  observer.outputText.String(),
	}, streamErr
}

// Write lets conversion observe the upstream bytes, never its locally encoded IDs/usage.
func (o *DefaultStreamObserver) Write(p []byte) (int, error) {
	_ = o.FeedBytes(p)
	return len(p), nil
}

func (o *DefaultStreamObserver) observeUsage(root, effective map[string]any) {
	if o.responseID == "" {
		o.responseID = rawResponseID(root)
	}
	eventType := stringValue(root, "type")
	switch eventType {
	case "message_start", "message_delta", "message_stop":
		o.usageProtocol = "anthropic"
	case "response.created", "response.in_progress", "response.completed", "response.done", "response.incomplete", "response.failed":
		o.usageProtocol = "responses"
	}
	if eventType == "message_stop" || eventType == "response.completed" || eventType == "response.done" {
		o.streamCompleted = true
		o.responseStatusIncomplete = false
	}
	if _, present := effective["status"]; present {
		o.responseStatusIncomplete = stringValue(effective, "status") != "completed"
	}
	if message, ok := mapValue(root, "message"); ok && eventType == "message_start" {
		effective = message
	}
	if stringValue(effective, "type") == "message" {
		o.usageProtocol = "anthropic"
	}
	// Chat Completions permits a finish_reason followed by EOF; keep that contract.
	for _, item := range arrayValue(effective, "choices") {
		if choice, ok := item.(map[string]any); ok && stringValue(choice, "finish_reason") != "" {
			o.streamCompleted = true
		}
	}
	for _, item := range arrayValue(effective, "candidates") {
		if candidate, ok := item.(map[string]any); ok && stringValue(candidate, "finishReason") != "" {
			o.streamCompleted = true
		}
	}

	var next *NeutralUsage
	if _, ok := mapValue(effective, "usageMetadata"); ok {
		o.usageProtocol = "gemini"
		next = geminiUsageFromRoot(effective)
	} else if _, ok := mapValue(root, "usageMetadata"); ok {
		o.usageProtocol = "gemini"
		next = geminiUsageFromRoot(root)
	} else if usage, ok := mapValue(effective, "usage"); ok {
		if _, present := usage["cache_read_input_tokens"]; present {
			o.usageProtocol = "anthropic"
		}
		if _, present := usage["cache_creation_input_tokens"]; present {
			o.usageProtocol = "anthropic"
		}
		if o.usageProtocol == "anthropic" {
			next = anthropicUsage(usage)
		} else {
			if o.usageProtocol != "responses" {
				o.usageProtocol = "openai"
			}
			next = parseOpenAIUsage(effective)
		}
	}
	if next == nil {
		return
	}
	for _, container := range []map[string]any{root, effective} {
		for _, key := range []string{"usage", "usageMetadata"} {
			if usage, ok := mapValue(container, key); ok && !validUsageNumbers(usage) {
				o.usageInvalid = true
				return
			}
		}
	}
	o.hasUpstreamUsage = true
	if (eventType == "message_delta" && next.OutputTokens != nil) ||
		((eventType == "response.completed" || eventType == "response.done") && next.InputTokens != nil && next.OutputTokens != nil) {
		o.finalUsageObserved = true
	}
	if o.usage == nil {
		o.usage = &NeutralUsage{}
	}
	// Usage frames are cumulative snapshots. Explicit zero replaces an older value;
	// absent fields preserve message_start input and later message_delta output.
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
	// Recheck the merged snapshot: later fields can resolve partial-frame conflicts.
	// Malformed or lost data remains sticky in usageInvalid.
	o.usageInconsistent = false
	// Only the accounting view is exclusive. NeutralUsage and downstream wire
	// retain the original protocol's inclusive/exclusive definitions.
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
	// A missing total cannot erase an unexplained gap. Retire the old explicit
	// total only when valid cumulative components advance beyond it; otherwise
	// keep it until the components reconcile or a new explicit total replaces it.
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

func (o *DefaultStreamObserver) observeDoneMarker() {
	if o.usageProtocol != "anthropic" && o.usageProtocol != "responses" {
		o.streamCompleted = true
	}
}

func validUsageNumbers(usage map[string]any) bool {
	for key, value := range usage {
		switch key {
		case "prompt_tokens", "input_tokens", "completion_tokens", "output_tokens", "total_tokens",
			"cached_tokens", "cache_read_tokens", "cache_read_input_tokens", "cache_creation_input_tokens", "reasoning_tokens",
			"promptTokenCount", "candidatesTokenCount", "cachedContentTokenCount", "thoughtsTokenCount", "totalTokenCount",
			"prompt_token_count", "candidates_token_count", "cached_content_token_count", "thoughts_token_count", "total_token_count":
			n, ok := value.(float64)
			// JSON numbers must be nonnegative, exact integers representable by the decoder.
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

func (o *DefaultStreamObserver) applyUsage(metrics *SSEMetrics, complete bool) *SSEMetrics {
	if metrics == nil {
		metrics = &SSEMetrics{}
	}
	metrics.upstreamUsage = o.usage
	metrics.ResponseID = o.responseID
	metrics.ResponseError = metrics.ResponseError || o.responseError
	metrics.UsageComplete = complete && o.usageComplete() && !metrics.ResponseError
	metrics.InputTokens, metrics.OutputTokens = o.inputTokens, o.outputTokens
	metrics.CacheReadTokens, metrics.CacheWriteTokens = o.cacheReadTokens, o.cacheWriteTokens
	metrics.ReasoningTokens, metrics.TotalTokens = o.reasoningTokens, o.totalTokens
	metrics.ToolCallName = o.toolCallName
	metrics.ToolCalls = o.toolCalls
	metrics.ThoughtSignatures = o.thoughtSignatures
	metrics.OutputText = o.outputText.String()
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
// 缺失字段保持 nil，不估算或补零；输入/输出保留协议原始的包含缓存/推理语义。
// complete 仅表示 body 内用量与协议终态完整，调用方仍需结合请求/读取错误判断。
// 不返回或计算缓冲响应的 TTFT/TPS。
func ObserveResponseUsage(body []byte) (*NeutralUsage, bool) {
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

func observeNonStreamUsage(body []byte, metrics *SSEMetrics, onModel ...func(string)) *SSEMetrics {
	o := NewStreamObserver(nil, onModel...)
	o.parsePayloadBytes(body, time.Now())
	o.streamCompleted = true // Complete JSON body; explicit non-completed statuses still veto completeness.
	o.finalUsageObserved = true
	metrics = o.applyUsage(metrics, true)
	reason := ReasonNonStreaming
	metrics.SpeedUnmeasurableReason = &reason
	return metrics
}

const maxUpstreamResponseIDBytes = 256

func safeResponseID(id string) string {
	if id == "" || len(id) > maxUpstreamResponseIDBytes || !utf8.ValidString(id) ||
		strings.IndexFunc(id, func(r rune) bool { return unicode.IsControl(r) || unicode.IsSpace(r) }) >= 0 {
		return ""
	}
	return id
}

func rawResponseID(root map[string]any) string {
	// Do not recurse through content/tool items: their IDs are not response IDs.
	if id := safeResponseID(stringValue(root, "responseId")); id != "" {
		return id
	}
	for _, key := range []string{"response", "message"} {
		if nested, ok := mapValue(root, key); ok {
			if id := safeResponseID(firstStringValue([]string{"responseId", "id"}, nested)); id != "" {
				return id
			}
		}
	}
	if root["choices"] != nil || root["output"] != nil || root["object"] == "response" ||
		root["object"] == "chat.completion" || root["object"] == "chat.completion.chunk" || root["type"] == "message" {
		return safeResponseID(stringValue(root, "id"))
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
		// Match the Gemini neutral decoder: policy refusal can end without candidates.
		if feedback, ok := mapValue(root, "promptFeedback"); ok && stringValue(feedback, "blockReason") != "" {
			return true
		}
		if root["error"] != nil || root["type"] == "error" || root["type"] == "response.failed" || root["type"] == "response.incomplete" || root["status"] == "failed" || root["status"] == "incomplete" {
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

func notifyResponseModel(modelID string, callbacks []func(string)) {
	if modelID == "" {
		return
	}
	for _, callback := range callbacks {
		if callback != nil {
			callback(modelID)
		}
	}
}

const maxResponseIdentityBytes = 64 * 1024

func observeResponseModel(body []byte, callbacks ...func(string)) bool {
	if len(body) > maxResponseIdentityBytes {
		return false
	}
	var value any
	if json.Unmarshal(body, &value) == nil {
		notifyResponseModel(rawResponseModelID(value), callbacks)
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
	remaining := maxResponseIdentityBytes - c.Len()
	if n > remaining {
		c.overflow = true
		p = p[:remaining]
	}
	_, _ = c.Buffer.Write(p)
	return n, nil
}

func copyResponseWithUsageObservation(w io.Writer, body io.Reader, onModel func(string)) (*SSEMetrics, error) {
	capture := &responseIdentityCapture{}
	_, err := io.Copy(w, io.TeeReader(body, capture))
	if !capture.overflow {
		metrics := observeNonStreamUsage(capture.Bytes(), nil, onModel)
		metrics.UsageComplete = metrics.UsageComplete && err == nil
		return metrics, err
	}
	return &SSEMetrics{}, err
}
