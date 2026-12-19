package sse

import (
	"errors"
	"io"
	"net/http"
	"sync"
	"time"
)

// ErrIncompleteSSE 表示上游 SSE 流在收到协议终止事件前提前结束。
var ErrIncompleteSSE = errors.New("上游 SSE 在协议终止事件前结束")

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

// ReadBuffers 由网关实例持有，独立流也可以直接分配自己的缓冲。
type ReadBuffers struct{ pool sync.Pool }
type streamBuffer [4096]byte

func (buffers *ReadBuffers) borrow() *streamBuffer {
	if buffers != nil {
		if b, ok := buffers.pool.Get().(*streamBuffer); ok {
			return b
		}
	}
	return new(streamBuffer)
}

// StreamSSEHooks 定义流式直通观测期间的可选实时回调。
type StreamSSEHooks struct {
	Buffers      *ReadBuffers
	OnChunk      func(tokens int, isFirst bool)
	OnContext    func(contextTokens int64)
	OnActivity   func(kind, toolName, target string)
	ExternalDone func() bool
	OnModel      []func(string)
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
	SetSSEHeaders(w)

	start := time.Now()
	if !startTime.IsZero() {
		start = startTime
	}
	observer := NewStreamObserverWithStartTime(start, hooks.OnChunk, hooks.OnModel...)
	observer.onContext = hooks.OnContext
	observer.onActivity = hooks.OnActivity

	// 缓冲区归消费端所有，生产者退出且尾片写完后再归还。
	buffer := hooks.Buffers.borrow()
	if hooks.Buffers != nil {
		defer hooks.Buffers.pool.Put(buffer)
	}
	buf := buffer[:]

	streamErr := pumpWithKeepAlive[rawReadResult](
		sseKeepAliveInterval,
		func(emit func(rawReadResult, bool) bool) {
			for {
				n, err := r.Read(buf)
				if err != nil {
					emit(rawReadResult{chunk: buf[:n], err: err}, false)
					return
				}
				if !emit(rawReadResult{chunk: buf[:n], err: nil}, true) {
					return
				}
			}
		},
		func() error {
			if _, writeErr := io.WriteString(w, ": keepalive\n\n"); writeErr != nil {
				CloseReaderIfCloser(r)
				return writeErr
			}
			if flusher != nil {
				flusher.Flush()
			}
			return nil
		},
		func(res rawReadResult) (bool, error) {
			if len(res.chunk) > 0 {
				// Publish upstream metadata before a slow downstream write can block it.
				_ = observer.FeedBytes(res.chunk)
				if _, writeErr := w.Write(res.chunk); writeErr != nil {
					CloseReaderIfCloser(r)
					return true, writeErr
				}
				if flusher != nil {
					flusher.Flush()
				}
			}
			if res.err != nil {
				if errors.Is(res.err, io.EOF) {
					return true, nil
				}
				return true, res.err
			}
			return false, nil
		},
		nil,
	)

	if hooks.ExternalDone != nil && hooks.ExternalDone() {
		observer.ObserveDoneMarker()
	}
	return observer.finishPassthrough(start, streamErr)
}

func (observer *DefaultStreamObserver) finishPassthrough(start time.Time, streamErr error) (*SSEMetrics, error) {
	duration := time.Since(start).Milliseconds()
	m := observer.Finalize(duration, http.StatusOK)
	if streamErr == nil && !observer.streamCompleted && !observer.responseError {
		streamErr = ErrIncompleteSSE
	}

	tps := 0.0
	if m.TokensPerSecond != nil {
		tps = *m.TokensPerSecond
	}

	return &SSEMetrics{
		UpstreamUsage:               observer.usage,
		UsageReports:                observer.usageReportCount(),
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
		SpeedPrecision:              m.SpeedPrecision,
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

func (o *DefaultStreamObserver) observeDoneMarker() {
	if o.usageProtocol != "anthropic" && o.usageProtocol != "responses" {
		o.streamCompleted = true
	}
}
