package sse

import (
	"bytes"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/codec"
)

// 接收端只验证递增写入与 flush，不缓存整段输出。
type benchmarkStreamWriter struct {
	header           http.Header
	written, flushes int
}

func (w *benchmarkStreamWriter) Header() http.Header         { return w.header }
func (w *benchmarkStreamWriter) WriteHeader(int)             {}
func (w *benchmarkStreamWriter) Write(p []byte) (int, error) { w.written += len(p); return len(p), nil }
func (w *benchmarkStreamWriter) Flush()                      { w.flushes++ }

type benchmarkFrameReader struct {
	frames [][]byte
}

func (r *benchmarkFrameReader) Read(p []byte) (int, error) {
	if len(r.frames) == 0 {
		return 0, io.EOF
	}
	n := copy(p, r.frames[0])
	if n != len(r.frames[0]) {
		return n, io.ErrShortBuffer
	}
	r.frames = r.frames[1:]
	return n, nil
}

func BenchmarkGatewaySSE(b *testing.B) {
	frame := []byte("data: " + `{"response":{"modelVersion":"gemini-test","candidates":[{"index":0,"content":{"role":"model","parts":[{"text":"A short streaming reply. "}]}}]}}` + "\n\n")
	frames := make([][]byte, 96, 97)
	for i := range frames {
		frames[i] = frame
	}
	tail := []byte("data: " + `{"responseId":"r1","response":{"candidates":[{"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":2048,"candidatesTokenCount":480,"cachedContentTokenCount":1024,"totalTokenCount":2528}}}` + "\n\n")
	size := len(frames)*len(frame) + len(tail)
	frames = append(frames, tail)
	b.SetBytes(int64(size))
	b.ReportAllocs()
	for b.Loop() {
		w := &benchmarkStreamWriter{header: make(http.Header)}
		m, err := StreamSSEThroughWithHooks(w, &benchmarkFrameReader{frames: frames}, time.Time{}, StreamSSEHooks{})
		if err != nil || m.TotalTokens != 2528 || !m.UsageComplete || w.written != size || w.flushes != len(frames) {
			b.Fatalf("forwarding: %d bytes %d flushes err=%v", w.written, w.flushes, err)
		}
	}
}

func BenchmarkChatToGeminiStream(b *testing.B) {
	delta := "data: " + `{"id":"c1","model":"chat-test","object":"chat.completion.chunk","choices":[{"index":0,"delta":{"content":"one reply segment "},"finish_reason":null}]}` + "\n\n"
	end := "data: " + `{"id":"c1","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}` + "\n\n" +
		"data: " + `{"id":"c1","choices":[],"usage":{"prompt_tokens":2048,"completion_tokens":384,"total_tokens":2432}}` + "\n\ndata: [DONE]\n\n"
	wire := []byte(strings.Repeat(delta, 96) + end)
	b.SetBytes(int64(len(wire)))
	b.ReportAllocs()
	for b.Loop() {
		w := &benchmarkStreamWriter{header: make(http.Header)}
		m, err := ConvertStream(w, bytes.NewReader(wire), model.ProtocolOpenAIChatCompletions, codec.DownstreamGemini, true, "chat-test", nil)
		if err != nil || w.written == 0 || w.flushes < 96 || m.TotalTokens != 2432 {
			b.Fatalf("conversion: %d bytes %d flushes err=%v", w.written, w.flushes, err)
		}
	}
}

func BenchmarkNormalizeUpstreamEvent(b *testing.B) {
	const event = "response.output_text.delta"
	for name, payload := range map[string][]byte{
		"typed":   []byte(`{"type":"response.output_text.delta","output_index":0,"delta":"one reply segment"}`),
		"missing": []byte(`{"output_index":0,"delta":"one reply segment"}`),
	} {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if out := NormalizeUpstreamEvent(model.ProtocolOpenAIResponses, event, payload); !bytes.Contains(out, []byte(event)) {
					b.Fatal("事件类型丢失")
				}
			}
		})
	}
}

func BenchmarkObserverToolCalls(b *testing.B) {
	calls := make([]model.ActivityToolCall, maxGuardCalls)
	for i := range calls {
		calls[i] = model.ActivityToolCall{Name: "read_file", ID: strconv.Itoa(i)}
	}
	b.ReportAllocs()
	for b.Loop() {
		var observer DefaultStreamObserver
		for _, call := range calls {
			observer.recordToolCall(call)
		}
		if len(observer.toolCalls) != len(calls) {
			b.Fatal("工具记录丢失")
		}
	}
}
