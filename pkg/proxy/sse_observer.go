package proxy

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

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
	ResponseError               bool
	FirstTokenMs                int64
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
	ReasoningTokens             int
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
	lastTokenMs          *int64
	firstChunkTokens     int
	performanceTokens    int
	meaningfulChunkCount int
	maxChunkGapMs        int64
	stallCount           int
	stallDurationMs      int64
	lastChunkTime        time.Time

	// 上游汇报的真实 Usage
	inputTokens      int
	outputTokens     int
	cacheReadTokens  int
	reasoningTokens  int
	totalTokens      int
	hasUpstreamUsage bool
	toolCallName     string
	responseModelID  string
	responseError    bool

	onChunk func(tokens int, isFirst bool)
	onModel []func(string)
}

// NewStreamObserver 创建 SSE 字节流观测器实例
func NewStreamObserver(onChunk func(tokens int, isFirst bool), onModel ...func(string)) *DefaultStreamObserver {
	now := time.Now()
	return &DefaultStreamObserver{
		requestStartTime: now,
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

	if len(payload) == 0 || bytes.Equal(payload, []byte("[DONE]")) {
		return
	}

	o.parsePayloadBytes(payload, now)
}

func (o *DefaultStreamObserver) parsePayloadBytes(payload []byte, now time.Time) {
	var anyVal any
	if err := json.Unmarshal(payload, &anyVal); err != nil {
		return
	}

	var root map[string]any
	switch v := anyVal.(type) {
	case map[string]any:
		root = v
	case []any:
		if len(v) > 0 {
			if last, ok := v[len(v)-1].(map[string]any); ok {
				root = last
			}
		}
	}
	if root == nil {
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

	// 2. 检查 Google Cloud Code 的 usageMetadata（支持 effectiveRoot 与 root）
	var um map[string]any
	if u, ok := effectiveRoot["usageMetadata"].(map[string]any); ok {
		um = u
	} else if u, ok := root["usageMetadata"].(map[string]any); ok {
		um = u
	}

	if um != nil {
		o.hasUpstreamUsage = true
		// 1:1 对齐 CMP OfficialPassthroughUsage.parseGeminiUsage:
		// Google 的 promptTokenCount 包含 cachedContentTokenCount，纯输入需扣减缓存
		prompt := 0
		cached := 0
		if p, ok := um["promptTokenCount"].(float64); ok {
			prompt = int(p)
		} else if p, ok := um["prompt_token_count"].(float64); ok {
			prompt = int(p)
		}
		if cr, ok := um["cachedContentTokenCount"].(float64); ok {
			cached = int(cr)
		} else if cr, ok := um["cached_content_token_count"].(float64); ok {
			cached = int(cr)
		}

		if cached > 0 && prompt >= cached {
			o.inputTokens = prompt - cached
			o.cacheReadTokens = cached
		} else {
			o.inputTokens = prompt
			o.cacheReadTokens = cached
		}

		if c, ok := um["candidatesTokenCount"].(float64); ok {
			o.outputTokens = int(c)
		} else if c, ok := um["candidates_token_count"].(float64); ok {
			o.outputTokens = int(c)
		}
		if th, ok := um["thoughtsTokenCount"].(float64); ok {
			o.reasoningTokens = int(th)
		} else if th, ok := um["thoughts_token_count"].(float64); ok {
			o.reasoningTokens = int(th)
		}
		if tt, ok := um["totalTokenCount"].(float64); ok {
			o.totalTokens = int(tt)
		} else if tt, ok := um["total_token_count"].(float64); ok {
			o.totalTokens = int(tt)
		} else {
			o.totalTokens = prompt + o.outputTokens + o.reasoningTokens
		}
	} else {
		// OpenAI 格式 usage
		var usage map[string]any
		if u, ok := effectiveRoot["usage"].(map[string]any); ok {
			usage = u
		} else if u, ok := root["usage"].(map[string]any); ok {
			usage = u
		}
		if usage != nil {
			o.hasUpstreamUsage = true
			if pt, ok := usage["prompt_tokens"].(float64); ok {
				o.inputTokens = int(pt)
			}
			if ct, ok := usage["completion_tokens"].(float64); ok {
				o.outputTokens = int(ct)
			}
			if tt, ok := usage["total_tokens"].(float64); ok {
				o.totalTokens = int(tt)
			}
		}
	}

	// 3. 提取文本内容与计算该 Chunk 的增量 Token
	chunkTokens := 0
	hasText := false

	// OpenAI 格式 choices
	choicesList, okChoices := effectiveRoot["choices"].([]any)
	if !okChoices {
		choicesList, okChoices = root["choices"].([]any)
	}
	if okChoices && len(choicesList) > 0 {
		if firstChoice, ok := choicesList[0].(map[string]any); ok {
			if delta, ok := firstChoice["delta"].(map[string]any); ok {
				if content, ok := delta["content"].(string); ok && len(content) > 0 {
					chunkTokens = max(1, len(content)/3)
					hasText = true
				}
				if toolCalls, ok := delta["tool_calls"].([]any); ok && len(toolCalls) > 0 {
					if tc, ok := toolCalls[0].(map[string]any); ok {
						if fn, ok := tc["function"].(map[string]any); ok {
							if name, ok := fn["name"].(string); ok && name != "" {
								o.toolCallName = name
							}
						}
					}
				}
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
							if text, ok := partMap["text"].(string); ok {
								chars += len(text)
							}
							if fc, ok := partMap["functionCall"].(map[string]any); ok {
								if name, ok := fc["name"].(string); ok && name != "" {
									o.toolCallName = name
								}
							}
						}
					}
					if chars > 0 {
						chunkTokens = max(1, chars/3)
						hasText = true
					}
				}
			}
		}
	}

	if !hasText && chunkTokens == 0 {
		return
	}

	elapsed := now.Sub(o.requestStartTime).Milliseconds()
	isFirst := o.firstTokenMs == nil

	if isFirst {
		o.firstTokenMs = &elapsed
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

	o.meaningfulChunkCount++
	o.lastTokenMs = &elapsed
	o.performanceTokens += chunkTokens
	o.lastChunkTime = now

	if o.onChunk != nil {
		o.onChunk(chunkTokens, isFirst)
	}
}

// Finalize 最终计算流式指标，生成 model.StreamMetrics
func (o *DefaultStreamObserver) Finalize(durationMs int64, statusCode int) *model.StreamMetrics {
	if o.eventOverflow {
		o.dropEvent()
	} else if o.eventBuffer.Len() > 0 {
		o.processEvent(time.Now())
	}

	outTokens := o.performanceTokens
	if o.hasUpstreamUsage && o.outputTokens > 0 {
		outTokens = o.outputTokens
	}

	metrics := CalculateSpeedMetrics(
		outTokens,
		o.firstChunkTokens,
		o.firstTokenMs,
		o.lastTokenMs,
		durationMs,
		true,
		o.meaningfulChunkCount,
	)

	total := o.totalTokens
	if total == 0 {
		total = o.inputTokens + outTokens
	}

	firstMs := int64(0)
	if o.firstTokenMs != nil {
		firstMs = *o.firstTokenMs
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
		LastTokenMs:                 lastMs,
		GenerationDurationMs:        genDuration,
		TokensPerSecond:             metrics.TokensPerSecond,
		TimePerOutputTokenMs:        metrics.TimePerOutputTokenMs,
		PerformanceOutputTokens:     outTokens,
		FirstChunkPerformanceTokens: o.firstChunkTokens,
		SpeedMetricsVersion:         metrics.SpeedMetricsVersion,
		SpeedUnmeasurableReason:     metrics.UnmeasurableReason,
		MaxChunkGapMs:               o.maxChunkGapMs,
		StallCount:                  o.stallCount,
		StallDurationMs:             o.stallDurationMs,
		InputTokens:                 o.inputTokens,
		OutputTokens:                outTokens,
		TotalTokens:                 total,
	}
}

// StreamSSEThrough 零内存拷贝流式直通传输，兼顾实时打字机与 Version 5 Token / TPS 统计
func StreamSSEThrough(
	w http.ResponseWriter,
	r io.Reader,
	onChunk func(tokens int, isFirst bool),
	onModel ...func(string),
) (*SSEMetrics, error) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		_, err := io.Copy(w, r)
		return nil, err
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	start := time.Now()
	observer := NewStreamObserver(onChunk, onModel...)
	bufPtr := sseBufferPool.Get().(*[]byte)
	defer sseBufferPool.Put(bufPtr)
	buf := *bufPtr

	for {
		n, err := r.Read(buf)
		if n > 0 {
			chunk := buf[:n]
			// Publish upstream metadata before a slow downstream write can block it.
			_ = observer.FeedBytes(chunk)
			_, writeErr := w.Write(chunk)
			if writeErr != nil {
				return nil, writeErr
			}
			flusher.Flush()
		}
		if err != nil {
			if err == io.EOF {
				break
			}
			return nil, err
		}
	}

	duration := time.Since(start).Milliseconds()
	m := observer.Finalize(duration, http.StatusOK)

	tps := 0.0
	if m.TokensPerSecond != nil {
		tps = *m.TokensPerSecond
	}

	return &SSEMetrics{
		ResponseError:               observer.responseError,
		FirstTokenMs:                m.FirstTokenMs,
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
		ReasoningTokens:             observer.reasoningTokens,
	}, nil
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
		if root["error"] != nil || root["type"] == "error" || root["type"] == "response.failed" {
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

// copyResponseWithModelObservation 不预读、不改变响应字节，只旁路保留至多 64 KiB。
// 超限、复制失败或非 JSON 的响应不推断模型身份。
func copyResponseWithModelObservation(w io.Writer, body io.Reader, onModel func(string)) (bool, error) {
	capture := &responseIdentityCapture{}
	_, err := io.Copy(w, io.TeeReader(body, capture))
	if err == nil && !capture.overflow {
		return observeResponseModel(capture.Bytes(), onModel), nil
	}
	return false, err
}
