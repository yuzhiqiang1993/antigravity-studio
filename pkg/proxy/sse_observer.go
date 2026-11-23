package proxy

import (
	"bytes"
	"encoding/json"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

const (
	maxSSELineBytes  = 8 << 20
	maxSSEEventBytes = 16 << 20
)

// SSEMetrics 流式性能指标结构体
type SSEMetrics struct {
	upstreamUsage               *NeutralUsage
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
		if data, ok := bytes.CutPrefix(line, []byte("data:")); ok {
			data = bytes.TrimSpace(data)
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

// FeedPayloadBytes 直接投喂单帧已提取的 JSON 载荷（供协议转换流复用单次 SSE 拆帧，消除 TeeReader 双重拆帧）。
func (o *DefaultStreamObserver) FeedPayloadBytes(payload []byte) {
	if len(payload) == 0 {
		return
	}
	o.parsePayloadBytes(payload, time.Now())
}

// ObserveDoneMarker 标记协议转换流已收到 SSE [DONE] 终止帧。
func (o *DefaultStreamObserver) ObserveDoneMarker() {
	o.observeDoneMarker()
}

// MarkTruncatedTail 标记上游 SSE 在尾帧缺少空行事件边界时提前断流。
func (o *DefaultStreamObserver) MarkTruncatedTail() {
	o.usageInvalid = true
}

func (o *DefaultStreamObserver) parsePayloadBytes(payload []byte, now time.Time) {
	if len(payload) > 32*1024 && (bytes.Contains(payload, []byte(`"inlineData"`)) || bytes.Contains(payload, []byte(`"inline_data"`))) {
		if slim := stripLargeInlineDataFields(payload); len(slim) > 0 {
			payload = slim
		}
	}
	var anyVal any
	if err := json.Unmarshal(payload, &anyVal); err != nil {
		o.usageInvalid = true
		return
	}
	o.parsePayloadValue(anyVal, now)
}

// stripLargeInlineDataFields 在观测超大生图 SSE 帧前将 inlineData.data 置空，避免在观测分支重复分配数 MB Base64 字符串。
func stripLargeInlineDataFields(payload []byte) []byte {
	const dataKey = `"data"`
	idx := bytes.Index(payload, []byte(dataKey))
	if idx < 0 || !json.Valid(payload) {
		return nil
	}
	var out bytes.Buffer
	out.Grow(min(len(payload), 16*1024))
	cursor := 0
	for cursor < len(payload) {
		rel := bytes.Index(payload[cursor:], []byte(dataKey))
		if rel < 0 {
			out.Write(payload[cursor:])
			break
		}
		pos := cursor + rel
		valStart := skipJSONSpaces(payload, pos+len(dataKey))
		if valStart >= len(payload) || payload[valStart] != ':' {
			out.Write(payload[cursor : pos+len(dataKey)])
			cursor = pos + len(dataKey)
			continue
		}
		strStart := skipJSONSpaces(payload, valStart+1)
		if strStart < len(payload) && payload[strStart] == '"' {
			if strEnd := skipJSONString(payload, strStart); strEnd > 0 && strEnd-strStart > 4096 {
				out.Write(payload[cursor:strStart])
				out.WriteString(`""`)
				cursor = strEnd
				continue
			}
		}
		out.Write(payload[cursor : pos+len(dataKey)])
		cursor = pos + len(dataKey)
	}
	if !json.Valid(out.Bytes()) {
		return nil
	}
	return out.Bytes()
}

type sseFrameObservation struct {
	chunkTokens     int
	hasText         bool
	deliversText    bool // 只认正文文本（不含思考、工具参数），用于 first_text_ms。
	hasThinking     bool
	frameToolName   string
	frameToolTarget string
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

	var obs sseFrameObservation
	o.observeOpenAIChatFrame(root, effectiveRoot, &obs)
	o.observeAnthropicFrame(effectiveRoot, &obs)
	o.observeGeminiFrame(root, effectiveRoot, &obs)
	o.observeResponsesFrame(root, &obs)

	if obs.frameToolName != "" {
		o.notifyActivity("tool_call", obs.frameToolName, obs.frameToolTarget)
	} else if obs.deliversText {
		o.notifyActivity("responding", "", "")
	} else if obs.hasThinking {
		o.notifyActivity("thinking", "", "")
	}

	if !obs.hasText && obs.chunkTokens == 0 {
		return
	}
	chunkTokens := obs.chunkTokens
	deliversText := obs.deliversText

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
func (o *DefaultStreamObserver) finishEvents() {
	if o.eventOverflow {
		o.dropEvent()
	} else if o.eventBuffer.Len() > 0 {
		// A payload without its SSE event boundary may be truncated, even if valid JSON.
		if len(bytes.TrimSpace(o.eventBuffer.Bytes())) > 0 {
			o.usageInvalid = true
		}
		o.processEvent(time.Now())
	}

}

func (o *DefaultStreamObserver) Finalize(durationMs int64, statusCode int) *model.StreamMetrics {
	o.finishEvents()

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
		calibrated := max(int(math.Round(float64(outTokens)*float64(firstChunkTokens)/float64(o.performanceTokens))), 1)
		if outTokens > 1 {
			calibrated = min(calibrated, outTokens-1)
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
