package sse

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/codec"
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
	if err := observe(codec.NeutralChunk{Kind: codec.NeutralChunkText, Text: strings.Repeat("x", maxGuardTextBytes)}); err != nil || gate.emittedText.Len() != maxGuardTextBytes {
		t.Fatal("text limit should be inclusive")
	}
	for range 2 {
		if err := observe(codec.NeutralChunk{Kind: codec.NeutralChunkText, Text: "more"}); err != nil || gate.emittedText.Len() != 0 || !gate.textOverflow {
			t.Fatal("long ordinary text must stream without retaining correction history")
		}
	}
	const name = "forbidden"
	if err := observe(codec.NeutralChunk{Kind: codec.NeutralChunkToolCall, ToolName: name, ArgsText: strings.Repeat("x", maxGuardToolBytes-len(name))}); err != nil {
		t.Fatal(err)
	}
	if err := observe(codec.NeutralChunk{Kind: codec.NeutralChunkToolCall, ToolIndex: 1, ToolName: "b", ArgsText: "x"}); err == nil {
		t.Fatal("tool byte budget must cover all calls")
	}
	recorder := httptest.NewRecorder()
	c := conversionStream{w: recorder, completed: true, metrics: &SSEMetrics{}, screener: gate, encoder: codec.NewDownstreamEncoder(codec.DownstreamGemini, false, "model"), hooks: ConvertStreamHooks{DeferFinish: true}}
	if _, err := c.finish(); err == nil || !strings.Contains(recorder.Body.String(), "工具纠偏需要的文本超过") {
		t.Fatalf("oversized correction must produce an error frame: %v", err)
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
		if kept[0].chunk.ToolName != "read_file" || kept[0].chunk.ToolIndex != 0 || kept[0].chunk.ArgsText != `{"a":1}` {
			t.Fatalf("kept[0] = %+v", kept[0].chunk)
		}
		if kept[1].chunk.ToolName != "write_file" || kept[1].chunk.ToolIndex != 1 {
			t.Fatalf("kept[1] = %+v", kept[1].chunk)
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
			metrics.ResponsesReasoning[0].CallID != "call_1" || len(metrics.ResponsesReasoning[0].PrefixItems) != 1 || metrics.ResponsesReasoning[0].PrefixItems[0]["encrypted_content"] != "enc-1" ||
			metrics.ResponsesReasoning[1].CallID != "call_2" || len(metrics.ResponsesReasoning[1].PrefixItems) != 1 || metrics.ResponsesReasoning[1].PrefixItems[0]["encrypted_content"] != "enc-2" {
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
