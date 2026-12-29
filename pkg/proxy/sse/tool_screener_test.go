package sse

import (
	"fmt"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/codec"
)

func TestToolGuardBufferLimits(t *testing.T) {
	if newToolCallScreener(nil) != nil {
		t.Fatal("nil whitelist should disable screening")
	}
	gate := newToolCallScreener(map[string]struct{}{})
	if gate == nil {
		t.Fatal("empty whitelist must reject every call")
	}
	observe := func(c codec.NeutralChunk) error { _, err := gate.ObserveChunk(c); return err }
	const name = "forbidden"
	if err := observe(codec.NeutralChunk{Kind: codec.NeutralChunkToolCall, ToolName: name, ArgsText: strings.Repeat("x", maxGuardToolBytes-len(name))}); err != nil {
		t.Fatal(err)
	}
	if err := observe(codec.NeutralChunk{Kind: codec.NeutralChunkToolCall, ToolIndex: 1, ToolName: "b", ArgsText: "x"}); err == nil {
		t.Fatal("tool byte budget must cover all calls")
	}
	recorder := httptest.NewRecorder()
	c := conversionStream{w: recorder, completed: true, metrics: &SSEMetrics{}, screener: gate, start: time.Now(),
		replayObserver: codec.NewHistoryReplayObserver(), encoder: codec.NewDownstreamEncoder(codec.DownstreamGemini, false, "model"),
		hooks: ConvertStreamHooks{DeferFinish: true, OnScreenOutcome: func(ToolScreenOutcome) { t.Fatal("已输出正文仍发起纠偏") }}}
	if err := c.deliverChunk(codec.NeutralChunk{Kind: codec.NeutralChunkText, Text: strings.Repeat("x", maxGuardTextBytes)}); err != nil || recorder.Body.Len() != 0 {
		t.Fatal("短草稿超出预期窗口")
	}
	if err := c.deliverChunk(codec.NeutralChunk{Kind: codec.NeutralChunkText, Text: "more"}); err != nil || len(c.draft) != 0 || !strings.Contains(recorder.Body.String(), "more") {
		t.Fatal("超过窗口后应恢复增量输出并释放草稿")
	}
	if _, err := c.finish(); err == nil || !strings.Contains(recorder.Body.String(), `"error"`) {
		t.Fatalf("已提交的流应返回错误帧: %v", err)
	}
}

func TestGuardFlushesShortTextWhileUpstreamIsIdle(t *testing.T) {
	reader, writer := io.Pipe()
	defer reader.Close()
	defer writer.Close()
	first := make(chan struct{}, 1)
	result := make(chan error, 1)
	w := httptest.NewRecorder()
	go func() {
		_, err := ConvertStreamWithHooks(w, reader, model.ProtocolOpenAIChatCompletions, codec.DownstreamGemini, false, "m", time.Time{}, ConvertStreamHooks{
			OfferedTools: map[string]struct{}{"ok": {}}, DeferFinish: true,
			OnChunk: func(_ int, initial bool) {
				if initial {
					first <- struct{}{}
				}
			},
		})
		result <- err
	}()
	_, _ = io.WriteString(writer, `data: {"choices":[{"delta":{"content":"hello"}}]}`+"\n\n")
	select {
	case <-first:
	case <-time.After(2 * time.Second):
		t.Fatal("首段正文不应等到下一帧才输出")
	}
	_, _ = io.WriteString(writer, "data: [DONE]\n\n")
	if err := <-result; err != nil || strings.Count(w.Body.String(), "hello") != 1 {
		t.Fatalf("流式输出异常: %v %s", err, w.Body.String())
	}
}

func TestLateResponsesReasoningBindsOnlyToDeliveredTools(t *testing.T) {
	const call = `{"type":"function_call","id":"fc1","call_id":"c1","status":"completed","name":"lookup","arguments":"{}"}`
	input := `data: {"type":"response.output_item.done","output_index":0,"item":{"type":"reasoning","id":"r1"}}` + "\n\n" +
		`data: {"type":"response.output_item.done","output_index":1,"item":` + call + "}\n\n" +
		`data: {"type":"response.completed","response":{"status":"completed","output":[{"type":"reasoning","id":"r1","encrypted_content":"late"},` + call + "]}}\n\n"
	for _, allowed := range []map[string]struct{}{nil, {"lookup": {}}} {
		w := httptest.NewRecorder()
		m, err := ConvertStreamWithHooks(w, strings.NewReader(input), model.ProtocolOpenAIResponses, codec.DownstreamGemini, false, "m", time.Time{}, ConvertStreamHooks{OfferedTools: allowed})
		if err != nil || strings.Count(w.Body.String(), `"functionCall"`) != 1 || strings.Contains(w.Body.String(), "late") ||
			len(m.ResponsesReasoning) != 1 || m.ResponsesReasoning[0].CallID != "c1" || m.ResponsesReasoning[0].PrefixItems[0].Text("encrypted_content") != "late" {
			t.Fatalf("终帧补齐密文不能重复下发工具: %v %s", err, w.Body.String())
		}
	}
}

func TestLateResponsesReasoningMergesWithEarlierItems(t *testing.T) {
	const early = `{"type":"reasoning","id":"r2","encrypted_content":"early"}`
	const late = `{"type":"reasoning","id":"r1","encrypted_content":"late"}`
	const call = `{"type":"function_call","id":"f1","call_id":"c1","name":"lookup","arguments":"{}"}`
	input := `data: {"type":"response.output_item.done","output_index":1,"item":` + early + "}\n\n" +
		`data: {"type":"response.output_item.done","output_index":2,"item":` + call + "}\n\n" +
		`data: {"type":"response.completed","response":{"status":"completed","output":[` + late + "," + early + "," + call + "]}}\n\n"
	w := httptest.NewRecorder()
	m, err := ConvertStreamWithHooks(w, strings.NewReader(input), model.ProtocolOpenAIResponses, codec.DownstreamGemini, false, "m", time.Time{}, ConvertStreamHooks{OfferedTools: map[string]struct{}{"lookup": {}}})
	if err != nil || strings.Count(w.Body.String(), `"functionCall"`) != 1 || len(m.ResponsesReasoning) != 1 {
		t.Fatalf("同一调用只能交付和缓存一次: %v %s", err, w.Body.String())
	}
	items := m.ResponsesReasoning[0].PrefixItems
	if len(items) != 2 || items[0].Text("id") != "r1" || items[1].Text("id") != "r2" {
		t.Fatal("补齐密文后应保留终帧中的原始顺序")
	}
}

func TestRestrictedChoiceKeepsOtherGeminiStreamTools(t *testing.T) {
	input := `data: {"choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"function":{"name":"partial","arguments":"{"}}]}},{"index":1,"delta":{"tool_calls":[{"index":0,"function":{"name":"lookup","arguments":"{}"}}]}}]}` + "\n\n" +
		`data: {"choices":[{"index":0,"finish_reason":"length"},{"index":1,"finish_reason":"tool_calls"}]}` + "\n\ndata: [DONE]\n\n"
	for _, offered := range []map[string]struct{}{nil, {"lookup": {}, "partial": {}}} {
		w := httptest.NewRecorder()
		_, err := ConvertStreamWithHooks(w, strings.NewReader(input), model.ProtocolOpenAIChatCompletions, codec.DownstreamGemini, false, "m", time.Time{}, ConvertStreamHooks{OfferedTools: offered})
		body := w.Body.String()
		if err != nil || strings.Count(body, `"functionCall"`) != 1 || strings.Contains(body, "partial") || !strings.Contains(body, `"name":"lookup"`) ||
			!strings.Contains(body, `"finishReason":"MAX_TOKENS","index":0`) || !strings.Contains(body, `"finishReason":"TOOL_CALL","index":1`) {
			t.Fatalf("候选之间的工具和结束原因相互干扰: %v %s", err, body)
		}
	}
}

func TestGuardBoundsReasoningBeforeToolResolution(t *testing.T) {
	// 每项都在单项限额内，累计超过整轮回放预算时仍需正常交付工具。
	const count = 5
	c := conversionStream{w: httptest.NewRecorder(), completed: true, metrics: &SSEMetrics{}, start: time.Now(),
		replayObserver: codec.NewHistoryReplayObserver(), responsesObserver: codec.NewResponsesReasoningObserver(),
		screener: newToolCallScreener(map[string]struct{}{"lookup": {}}), encoder: codec.NewGeminiStreamEncoder(false)}
	for i := range count {
		if err := c.deliverChunk(codec.NeutralChunk{Kind: codec.NeutralChunkReasoningState, RawItem: jsonwire.Object{"encrypted_content": jsonwire.Scalar(strings.Repeat("x", 220<<10))}}); err != nil {
			t.Fatal(err)
		}
		if err := c.deliverChunk(codec.NeutralChunk{Kind: codec.NeutralChunkToolCall, ToolIndex: i, ToolID: fmt.Sprint(i), ToolName: "lookup", ArgsText: "{}", IsComplete: true}); err != nil {
			t.Fatal(err)
		}
		if i == 0 && len(c.responsesObserver.Bundles()) != 1 {
			t.Fatal("推理必须在工具筛选阶段就纳入预算")
		}
	}
	if len(c.responsesObserver.Bundles()) != 0 {
		t.Fatal("超限后应释放本轮回放")
	}
	metrics, err := c.finish()
	if err != nil || len(metrics.ResponsesReasoning) != 0 || strings.Count(c.w.(*httptest.ResponseRecorder).Body.String(), `"functionCall"`) != count {
		t.Fatalf("超限不应影响工具交付: %v", err)
	}
}

func TestToolScreenerFragmentNameEmptySkipReindexAndReasoningOrder(t *testing.T) {
	t.Run("fragment name empty skip and continuous reindex", func(t *testing.T) {
		gate := newToolCallScreener(map[string]struct{}{"read_file": {}, "write_file": {}})
		for _, chunk := range []codec.NeutralChunk{
			{Kind: codec.NeutralChunkToolCall, ToolIndex: 0, ToolID: "c0", ToolName: "forbidden", ArgsText: `{}`},
			{Kind: codec.NeutralChunkToolCall, ToolIndex: 1, ToolID: "c1", ToolName: "read_", ArgsText: `{"a":`},
			{Kind: codec.NeutralChunkToolCall, ToolIndex: 1, ToolName: "file", ArgsText: `1}`},
			{Kind: codec.NeutralChunkToolCall, ToolIndex: 1, ToolName: "read_file", IsComplete: true},
			{Kind: codec.NeutralChunkToolCall, ToolIndex: 2, ToolID: "c2", ToolName: "   ", ArgsText: `{}`},
			{Kind: codec.NeutralChunkToolCall, ToolIndex: 3, ToolID: "c3", ToolName: "write_file", ArgsText: `{}`, IsComplete: true},
		} {
			if handled, err := gate.ObserveChunk(chunk); !handled || err != nil {
				t.Fatalf("ObserveChunk(%+v) = %v, %v", chunk, handled, err)
			}
		}
		kept, rejected := gate.Resolve()
		if len(rejected) != 0 || len(kept) != 2 {
			t.Fatalf("kept=%+v rejected=%+v", kept, rejected)
		}
		if kept[0].ToolName != "read_file" || kept[0].ToolIndex != 0 || kept[0].ArgsText != `{"a":1}` {
			t.Fatalf("kept[0] = %+v", kept[0])
		}
		if kept[1].ToolName != "write_file" || kept[1].ToolIndex != 1 {
			t.Fatalf("kept[1] = %+v", kept[1])
		}

		// 仅有空名残缺工具时不触发续发。
		emptyGate := newToolCallScreener(map[string]struct{}{"read_file": {}})
		_, _ = emptyGate.ObserveChunk(codec.NeutralChunk{Kind: codec.NeutralChunkToolCall, ToolIndex: 0, ArgsText: `{"partial"`})
		k2, r2 := emptyGate.Resolve()
		if len(k2) != 0 || len(r2) != 0 {
			t.Fatalf("empty-name tool must not trigger continuation: kept=%+v rejected=%+v", k2, r2)
		}
	})

	t.Run("interleaved reasoning preserves binding per tool", func(t *testing.T) {
		stream := strings.Join([]string{
			`event: response.output_item.done`,
			`data: {"type":"response.output_item.done","output_index":0,"item":{"id":"rs_1","type":"reasoning","encrypted_content":"enc-1"}}`,
			``,
			`event: response.output_item.done`,
			`data: {"type":"response.output_item.done","output_index":1,"item":{"id":"fc_1","call_id":"call_1","type":"function_call","name":"read_file","arguments":"{\"p\":\"a\"}"}}`,
			``,
			`event: response.output_item.done`,
			`data: {"type":"response.output_item.done","output_index":2,"item":{"id":"rs_2","type":"reasoning","encrypted_content":"enc-2"}}`,
			``,
			`event: response.output_item.done`,
			`data: {"type":"response.output_item.done","output_index":3,"item":{"id":"fc_2","call_id":"call_2","type":"function_call","name":"write_file","arguments":"{\"p\":\"b\"}"}}`,
			``,
			`event: response.completed`,
			`data: {"type":"response.completed","response":{"id":"resp_1","status":"completed"}}`,
			``,
		}, "\n") + "\n"
		w := httptest.NewRecorder()
		metrics, err := ConvertStreamWithHooks(w, strings.NewReader(stream), model.ProtocolOpenAIResponses, codec.DownstreamGemini, false, "m", time.Time{}, ConvertStreamHooks{
			OfferedTools: map[string]struct{}{"read_file": {}, "write_file": {}},
		})
		if err != nil {
			t.Fatalf("ConvertStreamWithHooks: %v", err)
		}
		if len(metrics.ResponsesReasoning) != 2 ||
			metrics.ResponsesReasoning[0].CallID != "call_1" || len(metrics.ResponsesReasoning[0].PrefixItems) != 1 || metrics.ResponsesReasoning[0].PrefixItems[0].Text("encrypted_content") != "enc-1" ||
			metrics.ResponsesReasoning[1].CallID != "call_2" || len(metrics.ResponsesReasoning[1].PrefixItems) != 1 || metrics.ResponsesReasoning[1].PrefixItems[0].Text("encrypted_content") != "enc-2" {
			t.Fatalf("misbound interleaved reasoning bundles: %+v", metrics.ResponsesReasoning)
		}
	})

	t.Run("all protocols drop truncated tools on max_tokens while keeping completed allowed tools", func(t *testing.T) {
		chatTrunc := "data: {\"choices\":[{\"delta\":{\"content\":\"part\"}}]}\n\n" +
			"data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"t1\",\"function\":{\"name\":\"forbidden\",\"arguments\":\"{\\\"a\\\"\"}}]}}]}\n\n" +
			"data: {\"choices\":[{\"finish_reason\":\"length\"}]}\n\ndata: [DONE]\n\n"
		var outcome *ToolScreenOutcome
		w := httptest.NewRecorder()
		_, err := ConvertStreamWithHooks(w, strings.NewReader(chatTrunc), model.ProtocolOpenAIChatCompletions, codec.DownstreamGemini, false, "m", time.Time{}, ConvertStreamHooks{
			OfferedTools:    map[string]struct{}{"allowed": {}},
			DeferFinish:     true,
			OnScreenOutcome: func(res ToolScreenOutcome) { outcome = &res },
		})
		if err != nil || outcome != nil || !strings.Contains(w.Body.String(), "part") || strings.Contains(w.Body.String(), "forbidden") {
			t.Fatalf("truncated chat tool should be dropped without continuation: err=%v outcome=%+v body=%s", err, outcome, w.Body.String())
		}

		// Responses 此前已完成的合法工具在 max_output_tokens 截断时应保留。
		respTrunc := strings.Join([]string{
			`data: {"type":"response.output_item.done","output_index":0,"item":{"id":"fc_ok","call_id":"call_ok","type":"function_call","name":"allowed","arguments":"{}"}}`,
			``,
			`data: {"type":"response.output_item.done","output_index":1,"item":{"id":"fc_bad","call_id":"call_bad","type":"function_call","name":"forbidden","arguments":"{}"}}`,
			``,
			`event: response.incomplete`,
			`data: {"response":{"status":"incomplete","incomplete_details":{"reason":"max_output_tokens"}}}`,
			``,
		}, "\n") + "\n"
		w2 := httptest.NewRecorder()
		_, err = ConvertStreamWithHooks(w2, strings.NewReader(respTrunc), model.ProtocolOpenAIResponses, codec.DownstreamGemini, false, "m", time.Time{}, ConvertStreamHooks{
			OfferedTools: map[string]struct{}{"allowed": {}},
			DeferFinish:  true,
		})
		if err != nil || !strings.Contains(w2.Body.String(), `"name":"allowed"`) || strings.Contains(w2.Body.String(), "forbidden") {
			t.Fatalf("completed allowed tool should be preserved on max_output_tokens: err=%v body=%s", err, w2.Body.String())
		}
	})

	t.Run("NormalizeUpstreamEvent ignores json null for error and type", func(t *testing.T) {
		out1 := string(NormalizeUpstreamEvent(model.ProtocolOpenAIResponses, "response.completed", []byte(`{"error":null,"response":{"status":"completed"}}`)))
		if !strings.Contains(out1, `"type":"response.completed"`) || strings.Contains(out1, `"type":"error"`) {
			t.Fatalf("null error hijacked event type: %s", out1)
		}
		out2 := string(NormalizeUpstreamEvent(model.ProtocolAnthropicMessages, "message_stop", []byte(`{"type":null}`)))
		if !strings.Contains(out2, `"type":"message_stop"`) {
			t.Fatalf("null type blocked event fill: %s", out2)
		}
	})
}

func TestNormalizeUpstreamEventPreservesTypeAndErrors(t *testing.T) {
	for _, raw := range []string{`{"type":false,"error":{}}`, `{"type":"","error":1}`, `{"type":null,"t\u0079pe":"explicit"}`, `{"error":{}}extra`, `[{"error":{}}]`, `null`} {
		if out := NormalizeUpstreamEvent(model.ProtocolOpenAIResponses, "response.completed", []byte(raw)); string(out) != raw {
			t.Fatalf("显式类型或无效事件被覆盖: %s", out)
		}
	}
	for _, event := range []string{"message", "", "response.completed"} {
		out := NormalizeUpstreamEvent(model.ProtocolOpenAIResponses, event, []byte(`{"type":null,"error":{},"id":9007199254740993}`))
		if string(out) != `{"error":{},"id":9007199254740993,"type":"error"}` {
			t.Fatalf("错误优先级或大整数被改写: %s", out)
		}
	}
}

type failingEncoderStub struct {
	codec.NeutralEncoder
	err error
}

func (f *failingEncoderStub) Encode(_ codec.NeutralChunk) []string { return []string{"data: {}\n\n"} }
func (f *failingEncoderStub) Failure() error                       { return f.err }

type closeTrackingReader struct {
	closed chan struct{}
}

func (r *closeTrackingReader) Read(_ []byte) (int, error) {
	<-r.closed
	return 0, io.EOF
}

func (r *closeTrackingReader) Close() error {
	select {
	case <-r.closed:
	default:
		close(r.closed)
	}
	return nil
}

func TestFlushDraftEncoderFailureClosesUpstreamBodyAndClearsDraftBytes(t *testing.T) {
	upstream := &closeTrackingReader{closed: make(chan struct{})}
	c := conversionStream{
		w:                 httptest.NewRecorder(),
		body:              upstream,
		start:             time.Now(),
		metrics:           &SSEMetrics{},
		encoder:           &failingEncoderStub{err: fmt.Errorf("encoder buffer exceeded")},
		draft:             []codec.NeutralChunk{{Kind: codec.NeutralChunkText, Text: "draft"}},
		draftBytes:        5,
		hooks:             ConvertStreamHooks{DeferErrorFrame: func(int) bool { return true }},
		replayObserver:    codec.NewHistoryReplayObserver(),
		responsesObserver: codec.NewResponsesReasoningObserver(),
	}
	err := c.flushDraft()
	if err == nil {
		t.Fatal("expected flushDraft to fail on encoder failure")
	}
	if c.draftBytes != 0 || len(c.draft) != 0 {
		t.Fatalf("expected draftBytes=0 and draft=nil after flushDraft, got bytes=%d len=%d", c.draftBytes, len(c.draft))
	}
	select {
	case <-upstream.closed:
	default:
		t.Fatal("expected writeEncoded encoder failure to close upstream body")
	}
}
