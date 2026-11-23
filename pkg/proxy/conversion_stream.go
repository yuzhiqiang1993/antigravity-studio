package proxy

import (
	"bufio"
	"fmt"
	"io"
	"net/http"
	"sync/atomic"
	"time"
)

var sseKeepAliveIntervalNs atomic.Int64

func init() {
	sseKeepAliveIntervalNs.Store(int64(15 * time.Second))
}

// SetSSEKeepAliveIntervalForTest 覆写 SSE 保活帧发送间隔，供测试使用。
func SetSSEKeepAliveIntervalForTest(d time.Duration) func() {
	prev := sseKeepAliveIntervalNs.Swap(int64(d))
	return func() {
		sseKeepAliveIntervalNs.Store(prev)
	}
}

func currentSSEKeepAliveInterval() time.Duration {
	ns := sseKeepAliveIntervalNs.Load()
	if ns <= 0 {
		return 15 * time.Second
	}
	return time.Duration(ns)
}

type sseEventReadResult struct {
	payload          string
	event            string
	done             bool
	completeBoundary bool
	err              error
}

// ConvertStream 把上游 SSE 流转换为下游协议 SSE 流。
//
// onChunk 与既有字节直通保持一致的回调语义：tokens 为本次增量估算 Token 数，
// isFirst 标记首个可交付分片（用于 TTFT 打点）。
func ConvertStream(
	w http.ResponseWriter,
	body io.Reader,
	providerProtocol string,
	downstream DownstreamProtocol,
	cloudCode bool,
	modelID string,
	onChunk func(tokens int, isFirst bool),
	onModel ...func(string),
) (*SSEMetrics, error) {
	return ConvertStreamWithStart(w, body, providerProtocol, downstream, cloudCode, modelID, time.Time{}, onChunk, onModel...)
}

// ConvertStreamHooks 描述协议转换流期间的可选回调，允许上层复用单次 SSE 拆帧做实时观测，避免 TeeReader 二次解析。
type ConvertStreamHooks struct {
	OnChunk         func(tokens int, isFirst bool)
	OnPayloadBytes  func(payload []byte)
	OnDoneMarker    func()
	OnTruncatedTail func()
	OnModel         []func(string)
}

// ConvertStreamWithStart 使用请求进入 handler 时的起点统计流式指标。
func ConvertStreamWithStart(
	w http.ResponseWriter,
	body io.Reader,
	providerProtocol string,
	downstream DownstreamProtocol,
	cloudCode bool,
	modelID string,
	start time.Time,
	onChunk func(tokens int, isFirst bool),
	onModel ...func(string),
) (*SSEMetrics, error) {
	return ConvertStreamWithHooks(w, body, providerProtocol, downstream, cloudCode, modelID, start, ConvertStreamHooks{
		OnChunk: onChunk,
		OnModel: onModel,
	})
}

// ConvertStreamWithHooks 把上游 SSE 流转换为下游协议 SSE 流，并复用单次 SSE 拆帧向观测器投喂载荷。
func ConvertStreamWithHooks(
	w http.ResponseWriter,
	body io.Reader,
	providerProtocol string,
	downstream DownstreamProtocol,
	cloudCode bool,
	modelID string,
	start time.Time,
	hooks ConvertStreamHooks,
) (*SSEMetrics, error) {
	adapter, ok := protocolAdapters[providerProtocol]
	if !ok {
		return nil, &conversionFailure{source: "UPSTREAM_PROTOCOL", err: fmt.Errorf("暂不支持的 Provider 协议: %s", providerProtocol)}
	}
	if !supportsDownstream(downstream) {
		return nil, &conversionFailure{source: "STUDIO_ADAPTER", err: fmt.Errorf("暂不支持的下游协议: %s", downstream)}
	}
	flusher, _ := w.(http.Flusher)
	setSSEHeaders(w)
	if start.IsZero() {
		start = time.Now()
	}
	c := conversionStream{
		w: w, flusher: flusher, body: body,
		providerProtocol: providerProtocol, downstream: downstream, start: start, hooks: hooks,
		adapter: adapter, encoder: NewDownstreamEncoder(downstream, cloudCode, modelID), decoder: adapter.newDecoder(),
		metrics: &SSEMetrics{SpeedMetricsVersion: 5}, replayObserver: newHistoryReplayObserver(),
	}
	reader := bufio.NewReaderSize(body, 16*1024)

	pumpErr := pumpWithKeepAlive[sseEventReadResult](
		currentSSEKeepAliveInterval(),
		func(emit func(sseEventReadResult, bool) bool) {
			for {
				payload, event, done, completeBoundary, err := readSSEEventBounded(reader)
				hasNext := err == nil && completeBoundary && !done
				if !emit(sseEventReadResult{payload: payload, event: event, done: done, completeBoundary: completeBoundary, err: err}, hasNext) || !hasNext {
					return
				}
			}
		},
		c.keepAlive, c.consume,
		nil,
	)
	if pumpErr != nil {
		return c.metrics, pumpErr
	}
	return c.finish()
}
