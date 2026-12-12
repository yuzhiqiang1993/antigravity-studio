package codec

import (
	"strconv"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func TestResponsesStreamRecoversMessageTextFromSnapshots(t *testing.T) {
	const message = `{"type":"message","id":"msg_1","content":[{"type":"output_text","text":"你好 world"},{"type":"refusal","refusal":"refused"}]}`
	const finalMessage = `{"type":"message","id":"msg_1","content":[{"type":"output_text","text":"你好 world!"},{"type":"refusal","refusal":"refused"}]}`
	decoder := NewResponsesStreamDecoder()
	for _, tc := range []struct {
		event string
		text  string
	}{
		{`{"type":"response.output_text.delta","output_index":0,"content_index":0,"delta":"你好"}`, "你好"},
		{`{"type":"response.refusal.done","item_id":"msg_1","content_index":1,"refusal":"refused"}`, "refused"},
		{`{"type":"response.output_item.done","output_index":0,"item":` + message + `}`, " world"},
		{`{"type":"response.output_item.done","output_index":0,"item":` + message + `}`, ""},
		{`{"type":"response.output_item.done","output_index":1,"item":{"type":"message","id":"msg_2","content":[{"type":"output_text","text":"你好"}]}}`, "你好"},
		{`{"type":"response.completed","response":{"status":"completed","output":[` + finalMessage + `,{"type":"message","id":"msg_2","content":[{"type":"output_text","text":"你好"}]}]}}`, "!"},
	} {
		chunks, err := decoder.Decode([]byte(tc.event))
		if err != nil {
			t.Fatal(err)
		}
		var text strings.Builder
		for _, chunk := range chunks {
			if chunk.Kind == NeutralChunkText {
				text.WriteString(chunk.Text)
			}
		}
		if got := text.String(); got != tc.text {
			t.Fatalf("Decode(%s): text = %q, want %q", tc.event, got, tc.text)
		}
	}
}

func TestResponsesTerminalRejectsExcessTextParts(t *testing.T) {
	parts := strings.Repeat(`{"type":"output_text","text":"a"},`, 2050)
	event := `{"type":"response.completed","response":{"output":[{"type":"message","content":[` + strings.TrimSuffix(parts, ",") + `]}]}}`
	if chunks, err := NewResponsesStreamDecoder().Decode([]byte(event)); err == nil || len(chunks) != 0 {
		t.Fatal("终帧超过分段限制应报错，不能将部分正文标记为完整响应")
	}
}

func TestResponsesIncompleteConvertsAsGeminiFinish(t *testing.T) {
	for _, tc := range []struct{ reason, finish string }{
		{"max_output_tokens", "MAX_TOKENS"},
		{"content_filter", "SAFETY"},
		{"unknown_reason", ""},
	} {
		t.Run(tc.reason, func(t *testing.T) {
			response := `{"id":"resp_1","status":"incomplete","incomplete_details":{"reason":` + strconv.Quote(tc.reason) + `},
				"output":[{"type":"message","content":[{"type":"output_text","text":"partial answer"}]},
				{"type":"function_call","id":"fc_1","call_id":"call_1","name":"lookup","status":"incomplete","arguments":"{\"q\":"}],
				"usage":{"input_tokens":12,"output_tokens":3,"total_tokens":15}}`
			result, err := ConvertNonStreamRaw([]byte(response), model.ProtocolOpenAIResponses, DownstreamGemini, false, "test-model")
			if tc.finish == "" {
				if err == nil || ConversionFailureSource(err) != "UPSTREAM_PROTOCOL" {
					t.Fatalf("non-stream error = %v", err)
				}
			} else if err != nil || !strings.Contains(string(result.Payload), `"finishReason":"`+tc.finish+`"`) ||
				!strings.Contains(string(result.Payload), "partial answer") || strings.Contains(string(result.Payload), "functionCall") ||
				result.Usage == nil || result.Usage.TotalTokens == nil || *result.Usage.TotalTokens != 15 {
				t.Fatalf("non-stream result = %+v, error = %v", result, err)
			}

			decoder := NewResponsesStreamDecoder()
			for _, event := range []string{
				`{"type":"response.output_item.added","output_index":1,"item":{"type":"function_call","id":"fc_1","call_id":"call_1","name":"lookup"}}`,
				`{"type":"response.function_call_arguments.delta","item_id":"fc_1","delta":"{\"q\":"}`,
				`{"type":"response.function_call_arguments.done","item_id":"fc_1","arguments":"{\"q\":"}`,
				`{"type":"response.output_item.done","output_index":1,"item":{"type":"function_call","id":"fc_1","status":"incomplete","arguments":"{\"q\":"}}`,
			} {
				if chunks, err := decoder.Decode([]byte(event)); err != nil || len(chunks) != 0 {
					t.Fatalf("Decode(%s): chunks = %+v, error = %v", event, chunks, err)
				}
			}
			chunks, err := decoder.Decode([]byte(`{"type":"response.incomplete","response":` + response + `}`))
			if tc.finish == "" {
				if err != nil || len(chunks) != 1 || chunks[0].Kind != NeutralChunkError {
					t.Fatalf("unknown stream termination: chunks = %+v, error = %v", chunks, err)
				}
				return
			}
			if err != nil || len(chunks) != 3 || chunks[1].Kind != NeutralChunkText || chunks[1].Text != "partial answer" ||
				chunks[2].Kind != NeutralChunkCompleted || NeutralFinishReason(chunks[2].FinishReason) != tc.finish ||
				chunks[2].Usage == nil || chunks[2].Usage.TotalTokens == nil || *chunks[2].Usage.TotalTokens != 15 {
				t.Fatalf("successful stream termination: chunks = %+v, error = %v", chunks, err)
			}
		})
	}
}

func TestDecodeResponsesResponseAlignment(t *testing.T) {
	// 协议错配（Chat choices）必须拒绝。
	if _, err := DecodeResponsesResponse([]byte(`{"choices":[{"message":{"content":"hi"}}]}`)); err == nil {
		t.Fatal("expected error for Chat Completions choices payload")
	}

	// 正常结束含 function_call：空 arguments 补 {}，finish 必须为 tool_calls，OpenAI 编码输出 finish_reason=tool_calls。
	raw := `{"id":"resp_ok","model":"gpt-5.4","status":"completed","output":[
		{"type":"function_call","call_id":"call_1","name":"ping","arguments":""},
		{"type":"function_call","id":"fc_2","name":"lookup","arguments":"{\"q\":\"go\"}"}
	]}`
	chunks, err := DecodeResponsesResponse([]byte(raw))
	if err != nil {
		t.Fatalf("DecodeResponsesResponse: %v", err)
	}
	var calls []NeutralChunk
	var finish string
	for _, c := range chunks {
		if c.Kind == NeutralChunkToolCall {
			calls = append(calls, c)
		}
		if c.Kind == NeutralChunkCompleted && c.FinishReason != nil {
			finish = *c.FinishReason
		}
	}
	if len(calls) != 2 || calls[0].ArgsText != "{}" || calls[1].ToolID != "fc_2" || finish != "tool_calls" {
		t.Fatalf("unexpected decoded chunks: calls=%+v finish=%q", calls, finish)
	}
	converted, err := ConvertNonStreamRaw([]byte(raw), model.ProtocolOpenAIResponses, DownstreamOpenAIChat, false, "gpt-5.4")
	if err != nil || !strings.Contains(string(converted.Payload), `"finish_reason":"tool_calls"`) {
		t.Fatalf("OpenAI non-stream conversion = %+v, err=%v", converted, err)
	}

	// 非法 function_call 必须报错。
	for _, bad := range []string{
		`{"status":"completed","output":[{"type":"function_call","name":"lookup","arguments":"{}"}]}`,
		`{"status":"completed","output":[{"type":"function_call","call_id":"c1","arguments":"{}"}]}`,
		`{"status":"completed","output":[{"type":"function_call","call_id":"c1","name":"lookup","arguments":123}]}`,
		`{"status":"completed","output":[{"type":"function_call","call_id":"c1","name":"lookup","arguments":"[]"}]}`,
		`{"status":"completed","output":[{"type":"function_call","call_id":"c1","name":"lookup","arguments":"{\"q\":"}]}`,
	} {
		if _, err := DecodeResponsesResponse([]byte(bad)); err == nil {
			t.Fatalf("expected error for malformed non-stream tool call: %s", bad)
		}
	}

	// 受限结束（MAX_TOKENS）：保留 status=completed 工具，跳过 status=incomplete 工具，finish 保持 MAX_TOKENS。
	partial := `{"id":"resp_inc","status":"incomplete","incomplete_details":{"reason":"max_output_tokens"},"output":[
		{"type":"function_call","call_id":"call_done","name":"read","status":"completed","arguments":"{\"p\":\"a\"}"},
		{"type":"function_call","call_id":"call_cut","name":"write","status":"incomplete","arguments":"{\"p\":"}
	]}`
	chunks, err = DecodeResponsesResponse([]byte(partial))
	if err != nil {
		t.Fatalf("DecodeResponsesResponse(partial): %v", err)
	}
	calls, finish = nil, ""
	for _, c := range chunks {
		if c.Kind == NeutralChunkToolCall {
			calls = append(calls, c)
		}
		if c.Kind == NeutralChunkCompleted && c.FinishReason != nil {
			finish = *c.FinishReason
		}
	}
	if len(calls) != 1 || calls[0].ToolID != "call_done" || finish != "MAX_TOKENS" {
		t.Fatalf("partial decoded calls=%+v finish=%q", calls, finish)
	}
}

func TestResponsesStreamDedupAcrossAlternatingIDsAndTerminalReasoning(t *testing.T) {
	// 1. 先收仅带 output_index 的 delta，再收仅带 item_id 的 done，以及省略 part.type 的 message 快照。
	decoder := NewResponsesStreamDecoder()
	var text strings.Builder
	for _, event := range []string{
		`{"type":"response.output_text.delta","output_index":0,"content_index":0,"delta":"你好"}`,
		`{"type":"response.output_text.done","item_id":"msg_1","content_index":0,"text":"你好 world"}`,
		`{"type":"response.output_item.done","output_index":0,"item":{"type":"message","id":"msg_1","content":[{"text":"你好 world!"}]}}`,
	} {
		chunks, err := decoder.Decode([]byte(event))
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range chunks {
			if c.Kind == NeutralChunkText {
				text.WriteString(c.Text)
			}
		}
	}
	if text.String() != "你好 world!" {
		t.Fatalf("alternating output_index->item_id text = %q, want %q", text.String(), "你好 world!")
	}

	// 2. 先收仅带 item_id 的 delta，再收仅带 output_index 的 done。
	decoder = NewResponsesStreamDecoder()
	text.Reset()
	for _, event := range []string{
		`{"type":"response.output_text.delta","item_id":"msg_2","content_index":0,"delta":"alpha"}`,
		`{"type":"response.output_text.done","output_index":0,"content_index":0,"text":"alpha beta"}`,
	} {
		chunks, err := decoder.Decode([]byte(event))
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range chunks {
			if c.Kind == NeutralChunkText {
				text.WriteString(c.Text)
			}
		}
	}
	if text.String() != "alpha beta" {
		t.Fatalf("alternating item_id->output_index text = %q, want %q", text.String(), "alpha beta")
	}

	// 3. reasoning delta 仅带 item_id，output_item.done 带 output_index（不带 item.id），以及终帧补发未发过的 reasoning。
	decoder = NewResponsesStreamDecoder()
	var reasons []string
	for _, event := range []string{
		`{"type":"response.reasoning_summary_text.delta","item_id":"rs_1","summary_index":0,"delta":"step1"}`,
		`{"type":"response.output_item.done","output_index":0,"item":{"type":"reasoning","summary":[{"type":"summary_text","text":"step1"}]}}`,
		`{"type":"response.completed","response":{"status":"completed","output":[
			{"type":"reasoning","id":"rs_1","summary":[{"type":"summary_text","text":"step1"}]},
			{"type":"reasoning","id":"rs_2","summary":[{"type":"summary_text","text":"step2"}]}
		]}}`,
	} {
		chunks, err := decoder.Decode([]byte(event))
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range chunks {
			if c.Kind == NeutralChunkReasoning {
				reasons = append(reasons, c.Text)
			}
		}
	}
	if got := strings.Join(reasons, "|"); got != "step1|step2" {
		t.Fatalf("reasoning chunks = %q, want %q", got, "step1|step2")
	}
}
