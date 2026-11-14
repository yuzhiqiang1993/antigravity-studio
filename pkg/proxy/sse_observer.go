package proxy

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

const (
	maxSSELineBytes  = 8 << 20
	maxSSEEventBytes = 16 << 20
)

// StreamObserver 字节流观测器接口
type StreamObserver interface {
	FeedBytes(chunk []byte) error
	Finalize(durationMs int64, statusCode int) *model.StreamMetrics
}

// SSEMetrics 兼容既有调用方的流式性能指标结构体
type SSEMetrics struct {
	historyReplay               *historyReplayReceipt
	ResponseError               bool
	ResponseID                  string
	UsageComplete               bool
	FirstTokenMs                int64
	FirstTextMs                 int64
	LastTokenMs                 int64
	TotalTokens                 int
	TokensPerSecond             float64
	GenerationDurationMs        int64
	TimePerOutputTokenMs        *float64
	PerformanceOutputTokens     int
	FirstChunkPerformanceTokens int
	SpeedMetricsVersion         int
	SpeedUnmeasurableReason     *string
	MaxChunkGapMs               int64
	StallCount                  int
	StallDurationMs             int64
	InputTokens                 int
	OutputTokens                int
	CacheReadTokens             int
	CacheWriteTokens            int
	ReasoningTokens             int
	ToolCallName                string
	ToolCalls                   []model.ActivityToolCall
	ThoughtSignatures           []string
	OutputText                  string
}

// DefaultStreamObserver 遵循 RFC 双换行状态机的 SSE 字节流观测器
type DefaultStreamObserver struct {
	requestStartTime   time.Time
	eventBuffer        bytes.Buffer
	eventOverflow      bool
	previousByte       byte
	beforePreviousByte byte
	thirdPreviousByte  byte

	firstTokenMs         *int64
	firstTextMs          *int64
	lastTokenMs          *int64
	firstChunkTokens     int
	performanceTokens    int
	meaningfulChunkCount int
	maxChunkGapMs        int64
	stallCount           int
	stallDurationMs      int64
	lastChunkTime        time.Time

	// 上游汇报的真实 Usage
	inputTokens              int
	outputTokens             int
	cacheReadTokens          int
	reasoningTokens          int
	totalTokens              int
	hasUpstreamUsage         bool
	toolCallName             string
	toolCalls                []model.ActivityToolCall
	thoughtSignatures        []string
	responseModelID          string
	responseError            bool
	responseID               string
	usage                    *NeutralUsage
	usageProtocol            string
	usageInvalid             bool
	usageInconsistent        bool
	streamCompleted          bool
	finalUsageObserved       bool
	responseStatusIncomplete bool
	cacheWriteTokens         int
	outputText               strings.Builder
	lastActivityKey          string

	onChunk    func(tokens int, isFirst bool)
	onContext  func(contextTokens int64)
	onActivity func(kind, toolName, target string)
	onModel    []func(string)
}

// SetActivityCallback 注册流式实时动作状态变更回调（thinking / tool_call / responding）。
func (o *DefaultStreamObserver) SetActivityCallback(fn func(kind, toolName, target string)) {
	if o == nil {
		return
	}
	o.onActivity = fn
}

func (o *DefaultStreamObserver) notifyActivity(kind, toolName, target string) {
	if o == nil || o.onActivity == nil || kind == "" {
		return
	}
	key := kind + "\x00" + toolName + "\x00" + target
	if key == o.lastActivityKey {
		return
	}
	o.lastActivityKey = key
	o.onActivity(kind, toolName, target)
}

// NewStreamObserver 创建 SSE 字节流观测器实例
func NewStreamObserver(onChunk func(tokens int, isFirst bool), onModel ...func(string)) *DefaultStreamObserver {
	return NewStreamObserverWithStartTime(time.Time{}, onChunk, onModel...)
}

// NewStreamObserverWithStartTime 创建带指定请求起始时间的 SSE 字节流观测器实例
func NewStreamObserverWithStartTime(startTime time.Time, onChunk func(tokens int, isFirst bool), onModel ...func(string)) *DefaultStreamObserver {
	now := time.Now()
	reqStart := now
	if !startTime.IsZero() {
		reqStart = startTime
	}
	return &DefaultStreamObserver{
		requestStartTime: reqStart,
		lastChunkTime:    now,
		onChunk:          onChunk,
		onModel:          onModel,
	}
}

// FeedBytes 喂入上游返回的 TCP 原始字节分片（支持跨 Chunk 双换行与多字节 UTF-8 切帧）
func (o *DefaultStreamObserver) FeedBytes(chunk []byte) error {
	chunkLen := len(chunk)
	if chunkLen == 0 {
		return nil
	}

	now := time.Now()
	var chunkStart int
	for idx := 0; idx < chunkLen; idx++ {
		val := chunk[idx]
		// 检测 \n\n (10, 10) 或 \r\n\r\n (13, 10, 13, 10)
		boundary := val == 10 && (o.previousByte == 10 ||
			(o.previousByte == 13 && o.beforePreviousByte == 10 && o.thirdPreviousByte == 13))

		o.thirdPreviousByte = o.beforePreviousByte
		o.beforePreviousByte = o.previousByte
		o.previousByte = val

		if boundary {
			writeLen := idx - chunkStart + 1
			o.appendEventBytes(chunk[chunkStart : chunkStart+writeLen])
			chunkStart = idx + 1
			if o.eventOverflow {
				o.dropEvent()
			} else {
				o.processEvent(now)
			}
		}
	}

	if chunkStart < chunkLen {
		o.appendEventBytes(chunk[chunkStart:])
	}
	return nil
}

func (o *DefaultStreamObserver) appendEventBytes(data []byte) {
	if o.eventOverflow {
		return
	}
	if len(data) > maxSSEEventBytes-o.eventBuffer.Len() {
		o.eventBuffer = bytes.Buffer{}
		o.eventOverflow = true
		o.usageInvalid = true
		return
	}
	_, _ = o.eventBuffer.Write(data)
}

func (o *DefaultStreamObserver) dropEvent() {
	o.eventBuffer = bytes.Buffer{}
	o.eventOverflow = false
	o.previousByte = 0
	o.beforePreviousByte = 0
	o.thirdPreviousByte = 0
}

var sseBufferPool = sync.Pool{
	New: func() any {
		b := make([]byte, 4096)
		return &b
	},
}

func (o *DefaultStreamObserver) processEvent(now time.Time) {
	raw := o.eventBuffer.Bytes()
	o.previousByte = 0
	o.beforePreviousByte = 0
	o.thirdPreviousByte = 0

	raw = bytes.TrimSpace(raw)
	if bytes.Equal(raw, []byte("data: [DONE]")) || bytes.Equal(raw, []byte("[DONE]")) {
		o.observeDoneMarker()
	}
	if len(raw) == 0 || bytes.Equal(raw, []byte("data: [DONE]")) || bytes.Equal(raw, []byte("[DONE]")) {
		o.eventBuffer.Reset()
		return
	}

	// 零拷贝直接提取 data: 载荷，单行直接切片复用，避免任何字符串分配与 Join 开销
	var payload []byte
	multiLine := false

	for len(raw) > 0 {
		var line []byte
		idx := bytes.IndexByte(raw, '\n')
		if idx >= 0 {
			line = raw[:idx]
			raw = raw[idx+1:]
		} else {
			line = raw
			raw = nil
		}
		line = bytes.TrimSpace(line)
		if bytes.HasPrefix(line, []byte("data:")) {
			data := bytes.TrimSpace(bytes.TrimPrefix(line, []byte("data:")))
			if len(data) > 0 {
				if payload == nil {
					payload = data
				} else {
					if !multiLine {
						newPayload := make([]byte, 0, len(payload)+1+len(data))
						newPayload = append(newPayload, payload...)
						newPayload = append(newPayload, '\n')
						newPayload = append(newPayload, data...)
						payload = newPayload
						multiLine = true
					} else {
						payload = append(payload, '\n')
						payload = append(payload, data...)
					}
				}
			}
		}
	}

	// 提取完数据后，重置 eventBuffer 供下一个 SSE 帧复用底层切片
	o.eventBuffer.Reset()

	if bytes.Equal(payload, []byte("[DONE]")) {
		o.observeDoneMarker()
		return
	}
	if len(payload) == 0 {
		return
	}

	o.parsePayloadBytes(payload, now)
}

func (o *DefaultStreamObserver) parsePayloadBytes(payload []byte, now time.Time) {
	var anyVal any
	if err := json.Unmarshal(payload, &anyVal); err != nil {
		o.usageInvalid = true
		return
	}
	o.parsePayloadValue(anyVal, now)
}

// parsePayloadValue 观测已解码的 SSE 载荷；数组载荷逐元素递归，不再重新编解码。
func (o *DefaultStreamObserver) parsePayloadValue(anyVal any, now time.Time) {
	var root map[string]any
	switch v := anyVal.(type) {
	case map[string]any:
		root = v
	case []any:
		for _, item := range v {
			o.parsePayloadValue(item, now)
		}
		return
	}
	if root == nil {
		o.usageInvalid = true
		return
	}

	// 1:1 对齐 CMP OfficialPassthroughUsage.kt:
	// Google Cloud Code 官方通常包装在 {"response": {...}} 结构中
	effectiveRoot := root
	if respObj, ok := root["response"].(map[string]any); ok && respObj != nil {
		effectiveRoot = respObj
	}

	// 元数据帧可能早于首个文本分片，不能依赖 onChunk 发布模型身份。
	if o.responseModelID == "" {
		o.responseModelID = rawResponseModelID(anyVal)
		notifyResponseModel(o.responseModelID, o.onModel)
	}

	o.responseError = o.responseError || rawResponseFailed(anyVal)

	o.observeUsage(root, effectiveRoot)

	// 3. 提取文本内容与计算该 Chunk 的增量 Token
	chunkTokens := 0
	hasText := false
	// deliversText 只认正文文本（不含思考、工具参数），用于 first_text_ms。
	deliversText := false
	hasThinking := false
	frameToolName := ""
	frameToolTarget := ""

	// OpenAI 格式 choices
	choicesList, okChoices := effectiveRoot["choices"].([]any)
	if !okChoices {
		choicesList, okChoices = root["choices"].([]any)
	}
	if okChoices && len(choicesList) > 0 {
		if firstChoice, ok := choicesList[0].(map[string]any); ok {
			if delta, ok := firstChoice["delta"].(map[string]any); ok {
				if content, ok := delta["content"].(string); ok && len(content) > 0 {
					chunkTokens += max(1, len(content)/3)
					hasText = true
					deliversText = true
					o.appendOutputText(content)
				}
				if reasoning, ok := delta["reasoning_content"].(string); ok && len(reasoning) > 0 {
					chunkTokens += max(1, len(reasoning)/3)
					hasText = true
					hasThinking = true
				}
				if toolCalls, ok := delta["tool_calls"].([]any); ok && len(toolCalls) > 0 {
					for _, item := range toolCalls {
						if tc, ok := item.(map[string]any); ok {
							if fn, ok := tc["function"].(map[string]any); ok {
								if name, ok := fn["name"].(string); ok && name != "" {
									o.toolCallName = name
									chunkTokens += max(1, len(name)/3)
									hasText = true
									var callArgs map[string]any
									if argsStr, ok := fn["arguments"].(string); ok && argsStr != "" {
										_ = json.Unmarshal([]byte(argsStr), &callArgs)
									}
									digest := ExtractToolDigest(name, callArgs)
									if id, ok := tc["id"].(string); ok {
										digest.ID = id
									}
									frameToolName = name
									frameToolTarget = digest.Target
									o.recordToolCall(digest)
								}
								if args, ok := fn["arguments"].(string); ok && len(args) > 0 {
									chunkTokens += max(1, len(args)/3)
									hasText = true
								}
							}
						}
					}
				}
			}
		}
	}

	// Anthropic 格式 content_block_start / content_block_delta
	if stringValue(effectiveRoot, "type") == "content_block_start" {
		if block, ok := effectiveRoot["content_block"].(map[string]any); ok {
			blockType := stringValue(block, "type")
			if blockType == "tool_use" {
				name := stringValue(block, "name")
				if name != "" {
					o.toolCallName = name
					frameToolName = name
					frameToolTarget = ""
					digest := model.ActivityToolCall{
						ID:   stringValue(block, "id"),
						Name: name,
					}
					o.recordToolCall(digest)
				}
			} else if blockType == "thinking" {
				hasThinking = true
			}
			if text := stringValue(block, "text"); text != "" {
				chunkTokens += max(1, len(text)/3)
				hasText = true
				deliversText = true
				o.appendOutputText(text)
			}
		}
	}
	if stringValue(effectiveRoot, "type") == "content_block_delta" {
		if delta, ok := effectiveRoot["delta"].(map[string]any); ok {
			if text, ok := delta["text"].(string); ok && len(text) > 0 {
				chunkTokens += max(1, len(text)/3)
				hasText = true
				deliversText = true
				o.appendOutputText(text)
			}
			if thinking, ok := delta["thinking"].(string); ok && len(thinking) > 0 {
				chunkTokens += max(1, len(thinking)/3)
				hasText = true
				hasThinking = true
			}
			if partialJSON, ok := delta["partial_json"].(string); ok && len(partialJSON) > 0 {
				chunkTokens += max(1, len(partialJSON)/3)
				hasText = true
			}
		}
	}

	// Gemini 格式 candidates
	candidatesList, okCandidates := effectiveRoot["candidates"].([]any)
	if !okCandidates {
		candidatesList, okCandidates = root["candidates"].([]any)
	}
	if okCandidates && len(candidatesList) > 0 {
		if firstCand, ok := candidatesList[0].(map[string]any); ok {
			if content, ok := firstCand["content"].(map[string]any); ok {
				if parts, ok := content["parts"].([]any); ok {
					chars := 0
					for _, p := range parts {
						if partMap, ok := p.(map[string]any); ok {
							if sig := firstStringValue([]string{"thoughtSignature", "thought_signature"}, partMap); sig != "" {
								o.recordThoughtSignature(sig)
							}
							thoughtBool, _ := partMap["thought"].(bool)
							if text, ok := partMap["text"].(string); ok && text != "" {
								chars += len(text)
								if thoughtBool {
									hasThinking = true
								} else {
									deliversText = true
									o.appendOutputText(text)
								}
							}
							if thoughtStr, ok := partMap["thought"].(string); ok && thoughtStr != "" {
								chars += len(thoughtStr)
								hasThinking = true
							}
							if fc, ok := partMap["functionCall"].(map[string]any); ok {
								if name, ok := fc["name"].(string); ok && name != "" {
									o.toolCallName = name
									chars += len(name)
									var callArgs map[string]any
									if args, ok := fc["args"].(map[string]any); ok {
										callArgs = args
									}
									digest := ExtractToolDigest(name, callArgs)
									if id, ok := fc["id"].(string); ok {
										digest.ID = id
									}
									frameToolName = name
									frameToolTarget = digest.Target
									o.recordToolCall(digest)
								}
								if args, ok := fc["args"]; ok && args != nil {
									if argsBytes, err := json.Marshal(args); err == nil {
										chars += len(argsBytes)
									}
								}
							}
						}
					}
					if chars > 0 {
						chunkTokens += max(1, chars/3)
						hasText = true
					}
				}
			}
		}
	}

	// OpenAI Responses 流事件：此前完全未解析，导致该协议的 TTFT/TPS 缺失。
	switch stringValue(root, "type") {
	case "response.output_text.delta":
		if delta := stringValue(root, "delta"); delta != "" {
			chunkTokens += max(1, len(delta)/3)
			hasText = true
			deliversText = true
			o.appendOutputText(delta)
		}
	case "response.reasoning_text.delta", "response.reasoning_summary_text.delta":
		if delta := stringValue(root, "delta"); delta != "" {
			chunkTokens += max(1, len(delta)/3)
			hasText = true
			hasThinking = true
		}
	case "response.function_call_arguments.delta":
		if delta := stringValue(root, "delta"); delta != "" {
			chunkTokens += max(1, len(delta)/3)
			hasText = true
		}
	case "response.output_item.added":
		if item, ok := mapValue(root, "item"); ok && stringValue(item, "type") == "function_call" {
			if name := stringValue(item, "name"); name != "" {
				o.toolCallName = name
				frameToolName = name
				frameToolTarget = ""
			}
		}
	case "response.output_item.done":
		// 工具调用的可读身份只在 item 收尾事件上完整；增量事件只有参数片段。
		if item, ok := mapValue(root, "item"); ok && stringValue(item, "type") == "function_call" {
			if name := stringValue(item, "name"); name != "" {
				o.toolCallName = name
				digest := model.ActivityToolCall{ID: firstStringValue([]string{"call_id", "id"}, item), Name: name}
				if args := stringValue(item, "arguments"); args != "" {
					var callArgs map[string]any
					_ = json.Unmarshal([]byte(args), &callArgs)
					parsed := ExtractToolDigest(name, callArgs)
					if parsed.ID == "" {
						parsed.ID = digest.ID
					}
					digest = parsed
				}
				frameToolName = name
				frameToolTarget = digest.Target
				o.recordToolCall(digest)
			}
		}
	}

	if frameToolName != "" {
		o.notifyActivity("tool_call", frameToolName, frameToolTarget)
	} else if deliversText {
		o.notifyActivity("responding", "", "")
	} else if hasThinking {
		o.notifyActivity("thinking", "", "")
	}

	if !hasText && chunkTokens == 0 {
		return
	}

	elapsed := now.Sub(o.requestStartTime).Milliseconds()
	isFirst := o.firstTokenMs == nil

	if isFirst {
		ttft := elapsed
		if ttft <= 0 {
			ttft = 1
		}
		o.firstTokenMs = &ttft
		o.firstChunkTokens = chunkTokens
	} else {
		gap := now.Sub(o.lastChunkTime).Milliseconds()
		if gap > o.maxChunkGapMs {
			o.maxChunkGapMs = gap
		}
		if gap >= StreamStallThresholdMs {
			o.stallCount++
			o.stallDurationMs += gap
		}
	}

	if deliversText && o.firstTextMs == nil {
		firstText := elapsed
		if firstText <= 0 {
			firstText = 1
		}
		o.firstTextMs = &firstText
	}

	o.meaningfulChunkCount++
	o.lastTokenMs = &elapsed
	o.performanceTokens += chunkTokens
	o.lastChunkTime = now

	if o.onChunk != nil {
		o.onChunk(chunkTokens, isFirst)
	}
}

func (o *DefaultStreamObserver) recordToolCall(tc model.ActivityToolCall) {
	if tc.Name == "" {
		return
	}
	for i, existing := range o.toolCalls {
		if existing.Name == tc.Name && (existing.ID == tc.ID || tc.ID == "") {
			if tc.Target != "" {
				o.toolCalls[i].Target = tc.Target
			}
			if tc.Summary != "" {
				o.toolCalls[i].Summary = tc.Summary
			}
			return
		}
	}
	o.toolCalls = append(o.toolCalls, tc)
}

func (o *DefaultStreamObserver) recordThoughtSignature(sig string) {
	sig = strings.TrimSpace(sig)
	if sig == "" || len(o.thoughtSignatures) >= 64 {
		return
	}
	for _, existing := range o.thoughtSignatures {
		if existing == sig {
			return
		}
	}
	o.thoughtSignatures = append(o.thoughtSignatures, sig)
}

// Finalize 最终计算流式指标，生成 model.StreamMetrics
func (o *DefaultStreamObserver) Finalize(durationMs int64, statusCode int) *model.StreamMetrics {
	if o.eventOverflow {
		o.dropEvent()
	} else if o.eventBuffer.Len() > 0 {
		// A payload without its SSE event boundary may be truncated, even if valid JSON.
		if len(bytes.TrimSpace(o.eventBuffer.Bytes())) > 0 {
			o.usageInvalid = true
		}
		o.processEvent(time.Now())
	}

	// 真实流式生成量包含同一时间窗内吐出的 reasoningTokens（thinking 与可见内容共用 firstTokenMs..lastTokenMs）；
	// 仅在上游终态 usage 可用时采用，避免 Anthropic message_start 的占位 1 token 覆盖实测分片累计。
	realTotalGenerated := 0
	if o.hasUpstreamUsage && !o.usageInvalid && !o.usageInconsistent &&
		(o.finalUsageObserved || (o.usageProtocol != "anthropic" && o.usageProtocol != "responses")) {
		realTotalGenerated = o.outputTokens + o.reasoningTokens
	}
	outTokens := o.performanceTokens
	if realTotalGenerated > 0 {
		outTokens = realTotalGenerated
	}
	firstChunkTokens := o.firstChunkTokens
	// 上游真实 Token 数与本地按字节粗估存在量纲差异（如中文/思考工具混合）；
	// 对确认为多分片（>=2）的流按比例将首块份额折算到同一上游口径，避免首块估算反超总输出触发 single_chunk 误杀。
	if realTotalGenerated > 0 && o.meaningfulChunkCount >= 2 &&
		firstChunkTokens > 0 && o.performanceTokens > firstChunkTokens {
		calibrated := int(math.Round(float64(outTokens) * float64(firstChunkTokens) / float64(o.performanceTokens)))
		if calibrated < 1 {
			calibrated = 1
		}
		if outTokens > 1 && calibrated >= outTokens {
			calibrated = outTokens - 1
		}
		firstChunkTokens = calibrated
	}

	metrics := CalculateSpeedMetrics(
		outTokens,
		firstChunkTokens,
		o.firstTokenMs,
		o.lastTokenMs,
		durationMs,
		true,
		o.meaningfulChunkCount,
	)

	total := o.totalTokens
	if total == 0 {
		total = o.inputTokens + o.outputTokens + o.cacheReadTokens + o.cacheWriteTokens + o.reasoningTokens
	}

	firstMs := int64(0)
	if o.firstTokenMs != nil {
		firstMs = *o.firstTokenMs
	}
	firstTextMs := int64(0)
	if o.firstTextMs != nil {
		firstTextMs = *o.firstTextMs
	}
	lastMs := int64(0)
	if o.lastTokenMs != nil {
		lastMs = *o.lastTokenMs
	}
	genDuration := int64(0)
	if metrics.GenerationDurationMs != nil {
		genDuration = *metrics.GenerationDurationMs
	}

	return &model.StreamMetrics{
		FirstTokenMs:                firstMs,
		FirstTextMs:                 firstTextMs,
		LastTokenMs:                 lastMs,
		GenerationDurationMs:        genDuration,
		TokensPerSecond:             metrics.TokensPerSecond,
		TimePerOutputTokenMs:        metrics.TimePerOutputTokenMs,
		PerformanceOutputTokens:     outTokens,
		FirstChunkPerformanceTokens: firstChunkTokens,
		SpeedMetricsVersion:         metrics.SpeedMetricsVersion,
		SpeedUnmeasurableReason:     metrics.UnmeasurableReason,
		MaxChunkGapMs:               o.maxChunkGapMs,
		StallCount:                  o.stallCount,
		StallDurationMs:             o.stallDurationMs,
		InputTokens:                 o.inputTokens,
		OutputTokens:                o.outputTokens,
		TotalTokens:                 total,
	}
}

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
