package sse

import (
	"bytes"
	"cmp"
	"encoding/json"
	"log"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const (
	MaxSSELineBytes  = 8 << 20
	MaxSSEEventBytes = 16 << 20
)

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
	sawThinkingChunk     bool
	sawBatchedToolChunk  bool
	maxChunkGapMs        int64
	stallCount           int
	stallDurationMs      int64
	lastChunkTime        time.Time

	turnUsage
	previousTurns *SSEMetrics
	observedTools
	thoughtSignatures      []string
	responseModelID        string
	responseError          bool
	outputText             strings.Builder
	generatedImageCount    int
	generatedImageMimeType string
	lastActivityKey        [3]string
	rootScratch            jsonwire.Object
	responseScratch        jsonwire.Object
	messageScratch         jsonwire.Object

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

// SetContextCallback 注册流式上下文 Token 水位变更回调。
func (o *DefaultStreamObserver) SetContextCallback(fn func(contextTokens int64)) {
	if o == nil {
		return
	}
	o.onContext = fn
}

func (o *DefaultStreamObserver) notifyActivity(kind, toolName, target string) {
	if o == nil || o.onActivity == nil || kind == "" {
		return
	}
	key := [3]string{kind, toolName, target}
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
	if len(chunk) == 0 {
		return nil
	}

	now := time.Now()
	eventStart := 0
	for pos := 0; pos < len(chunk); {
		idx := bytes.IndexByte(chunk[pos:], '\n')
		if idx < 0 {
			o.rememberEventTail(chunk[pos:])
			break
		}
		idx += pos
		o.rememberEventTail(chunk[pos:idx])
		pos = idx + 1

		// 只识别 LF LF 或 CRLF CRLF，分隔符可以跨多个读缓冲区。
		boundary := o.previousByte == '\n' ||
			(o.previousByte == '\r' && o.beforePreviousByte == '\n' && o.thirdPreviousByte == '\r')
		if !boundary {
			o.rememberEventTail(chunk[idx:pos])
			continue
		}
		o.appendEventBytes(chunk[eventStart:pos])
		eventStart = pos
		if o.eventOverflow {
			o.dropEvent()
		} else {
			o.processEvent(now)
		}
	}
	if eventStart < len(chunk) {
		o.appendEventBytes(chunk[eventStart:])
	}
	return nil
}

// 下一次遇到 LF 时，边界判断最多需要其前面的三个字节。
func (o *DefaultStreamObserver) rememberEventTail(data []byte) {
	for _, b := range data[max(0, len(data)-3):] {
		o.thirdPreviousByte, o.beforePreviousByte, o.previousByte = o.beforePreviousByte, o.previousByte, b
	}
}

func (o *DefaultStreamObserver) appendEventBytes(data []byte) {
	if o.eventOverflow {
		return
	}
	if len(data) > MaxSSEEventBytes-o.eventBuffer.Len() {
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

func (o *DefaultStreamObserver) processEvent(now time.Time) {
	raw := bytes.TrimSpace(o.eventBuffer.Bytes())
	o.previousByte = 0
	o.beforePreviousByte = 0
	o.thirdPreviousByte = 0

	var payload []byte
	if bytes.Equal(raw, []byte("[DONE]")) {
		payload = raw
	} else {
		for len(raw) > 0 {
			line, rest, _ := bytes.Cut(raw, []byte("\n"))
			raw = rest
			data, ok := bytes.CutPrefix(bytes.TrimSpace(line), []byte("data:"))
			if !ok {
				continue
			}
			data = bytes.TrimSpace(data)
			if len(data) == 0 {
				continue
			}
			if payload == nil {
				payload = data
				continue
			}
			// eventBuffer 是观测器的私有副本；去掉 data: 前缀后可向前合并，不会覆盖尚未读取的行。
			payload = append(payload, '\n')
			payload = append(payload, data...)
		}
	}
	o.eventBuffer.Reset()
	if bytes.Equal(payload, []byte("[DONE]")) {
		o.observeDoneMarker()
	} else if len(payload) > 0 {
		o.parsePayloadBytes(payload, now, false)
	}
}

// FeedPayloadBytes 直接投喂单帧已提取的 JSON 载荷（供协议转换流复用单次 SSE 拆帧，消除 TeeReader 双重拆帧）。
func (o *DefaultStreamObserver) FeedPayloadBytes(payload []byte) {
	if len(payload) == 0 {
		return
	}
	o.parsePayloadBytes(payload, time.Now(), false)
}

// FeedVerifiedPayloadBytes 投喂已通过解码器 json.Valid + CheckFloatRange 校验的单帧 JSON 载荷，跳过重复校验。
func (o *DefaultStreamObserver) FeedVerifiedPayloadBytes(payload []byte) {
	if len(payload) == 0 {
		return
	}
	o.parsePayloadBytes(payload, time.Now(), true)
}

// SetProtocolHint 预设已知上游协议，使首帧起即精准分发协议观测器而非盲扫 4 个协议。
func (o *DefaultStreamObserver) SetProtocolHint(providerProtocol string) {
	if o == nil {
		return
	}
	switch providerProtocol {
	case model.ProtocolOpenAIChatCompletions:
		o.usageProtocol = "openai"
	case model.ProtocolAnthropicMessages:
		o.usageProtocol = "anthropic"
	case model.ProtocolGeminiGenerateContent:
		o.usageProtocol = "gemini"
	case model.ProtocolOpenAIResponses:
		o.usageProtocol = "responses"
	}
}

// ObserveDoneMarker 标记协议转换流已收到 SSE [DONE] 终止帧。
func (o *DefaultStreamObserver) ObserveDoneMarker() {
	o.observeDoneMarker()
}

// MarkTruncatedTail 标记上游 SSE 在尾帧缺少空行事件边界时提前断流。
func (o *DefaultStreamObserver) MarkTruncatedTail() {
	o.usageInvalid = true
}

func (o *DefaultStreamObserver) parsePayloadBytes(payload []byte, now time.Time, preVerified bool) {
	if !preVerified && (!json.Valid(payload) || jsonwire.CheckFloatRange(payload) != nil) {
		o.usageInvalid = true
		return
	}
	if len(payload) > 32*1024 && (bytes.Contains(payload, []byte(`"inlineData"`)) || bytes.Contains(payload, []byte(`"inline_data"`))) {
		if slim := stripLargeInlineDataFields(payload); len(slim) > 0 {
			payload = slim
		}
	}
	visitResponseValues(bytes.TrimSpace(payload), func(raw []byte) { o.observeFrame(raw, now) })
}

type sseFrameObservation struct {
	chunkTokens     int
	hasText         bool
	deliversText    bool // 只认正文文本（不含思考、工具参数），用于 first_text_ms。
	startsText      bool // 协议声明正文块开始（如 Anthropic text content_block_start），提前切换 responding 但不计首字时间。
	hasThinking     bool
	hasBatchedTool  bool
	frameToolName   string
	frameToolTarget string
}

func reuseJSONView(scratch *jsonwire.Object, raw []byte) jsonwire.Object {
	if len(raw) == 0 {
		return nil
	}
	if *scratch == nil {
		*scratch = make(jsonwire.Object, 16)
	} else {
		clear(*scratch)
	}
	if !(*scratch).ReadView(raw) {
		return nil
	}
	return *scratch
}

func (o *DefaultStreamObserver) dispatchProtocolFrame(root, effectiveRoot jsonwire.Object, obs *sseFrameObservation) {
	switch o.usageProtocol {
	case "openai":
		o.observeOpenAIChatFrame(root, effectiveRoot, obs)
	case "anthropic":
		o.observeAnthropicFrame(effectiveRoot, obs)
	case "gemini":
		o.observeGeminiFrame(root, effectiveRoot, obs)
	case "responses":
		o.observeResponsesFrame(root, obs)
	default:
		o.observeOpenAIChatFrame(root, effectiveRoot, obs)
		o.observeAnthropicFrame(effectiveRoot, obs)
		o.observeGeminiFrame(root, effectiveRoot, obs)
		o.observeResponsesFrame(root, obs)
	}
}

func (o *DefaultStreamObserver) observeFrame(raw []byte, now time.Time) {
	root := reuseJSONView(&o.rootScratch, raw)
	if root == nil {
		o.usageInvalid = true
		return
	}
	frame := responseFields{
		root:     root,
		response: reuseJSONView(&o.responseScratch, root["response"]),
		message:  reuseJSONView(&o.messageScratch, root["message"]),
	}
	effectiveRoot := frame.response
	if effectiveRoot == nil {
		effectiveRoot = root
	}
	if o.responseModelID == "" {
		o.responseModelID = frame.modelID()
		NotifyResponseModel(o.responseModelID, o.onModel)
	}
	o.responseError = o.responseError || frame.failed()
	o.observeUsage(frame, effectiveRoot)

	var obs sseFrameObservation
	o.dispatchProtocolFrame(root, effectiveRoot, &obs)

	if obs.frameToolName != "" {
		o.notifyActivity("tool_call", obs.frameToolName, obs.frameToolTarget)
	} else if obs.deliversText || obs.startsText {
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
	o.sawThinkingChunk = o.sawThinkingChunk || obs.hasThinking
	o.sawBatchedToolChunk = o.sawBatchedToolChunk || obs.hasBatchedTool
	o.lastTokenMs = &elapsed
	o.performanceTokens += chunkTokens
	o.lastChunkTime = now

	if o.onChunk != nil {
		o.onChunk(chunkTokens, isFirst)
	}
}

// observedTools 仅保存本轮活动摘要。超限不影响原始流、结束原因和用量。
type observedTools struct {
	toolCallName, activeToolTarget string
	toolCalls                      []model.ActivityToolCall
	index                          map[string]int // 名称或 ID 首次出现的位置，命中后仍须核对两者
	bytes                          int
	truncated                      bool
}

func (t *observedTools) warnTruncated() {
	if !t.truncated {
		t.truncated = true
		log.Printf("[ProxyServer] 单轮工具摘要超过 %d 条或 %d 字节上限，部分摘要已省略", maxGuardCalls, maxGuardToolBytes)
	}
}

func (t *observedTools) setActiveTool(obs *sseFrameObservation, name, target string) {
	if len(name)+len(target) > maxGuardToolBytes {
		t.warnTruncated()
		name, target = "", ""
	}
	t.toolCallName, t.activeToolTarget = name, target
	obs.frameToolName, obs.frameToolTarget = name, target
}

func (t *observedTools) indexTool(i int, tc model.ActivityToolCall) {
	for _, key := range [...]string{tc.Name, tc.ID} {
		if _, exists := t.index[key]; key != "" && !exists {
			t.index[key] = i
		}
	}
}

func (t *observedTools) findTool(name, id string) (int, bool) {
	// 普通短调用不建表。无 ID 的增量补给第一条同名调用。
	const indexThreshold = 16
	if len(t.toolCalls) >= indexThreshold {
		if t.index == nil {
			t.index = make(map[string]int, len(t.toolCalls))
			for i, old := range t.toolCalls {
				t.indexTool(i, old)
			}
		}
		i, ok := t.index[cmp.Or(id, name)]
		if !ok {
			return 0, false
		}
		if old := t.toolCalls[i]; old.Name == name && (id == "" || old.ID == id) {
			return i, true
		}
		// 不同工具复用 ID，或名称恰好和另一个 ID 一样时，按原顺序核对。
	}
	for i, old := range t.toolCalls {
		if old.Name == name && (id == "" || old.ID == id) {
			return i, true
		}
	}
	return 0, false
}

func (t *observedTools) recordToolCall(tc model.ActivityToolCall) {
	if tc.Name == "" {
		return
	}
	i, found := t.findTool(tc.Name, tc.ID)
	delta := len(tc.ID) + len(tc.Name) + len(tc.Target) + len(tc.Summary)
	if found {
		old := t.toolCalls[i]
		tc.Name, tc.ID = old.Name, old.ID
		tc.Target, tc.Summary = cmp.Or(tc.Target, old.Target), cmp.Or(tc.Summary, old.Summary)
		delta = len(tc.Target) + len(tc.Summary) - len(old.Target) - len(old.Summary)
	}
	if (!found && len(t.toolCalls) >= maxGuardCalls) || delta > maxGuardToolBytes-t.bytes {
		t.warnTruncated()
		return
	}
	t.bytes += delta
	if found {
		t.toolCalls[i] = tc
		return
	}
	if t.index != nil {
		t.indexTool(len(t.toolCalls), tc)
	}
	t.toolCalls = append(t.toolCalls, tc)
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
