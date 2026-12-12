package codec

import (
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestResponsesStreamCompletedSnapshotTools(t *testing.T) {
	decoder := NewResponsesStreamDecoder()
	var tools []NeutralChunk
	for _, event := range []string{
		`{"type":"response.created","response":{"id":"resp_1"}}`,
		`{"type":"response.output_item.added","item":{"type":"function_call","id":"fc_0","call_id":"call_0","name":"lookup"}}`,
		`{"type":"response.function_call_arguments.done","item_id":"fc_0","arguments":"{}"}`,
		`{"type":"response.output_item.done","item":{"type":"function_call","id":"fc_0","call_id":"call_0","name":"lookup","arguments":"{}"}}`,
		`{"type":"response.output_item.added","output_index":1,"item":{"type":"function_call","id":"fc_1","call_id":"call_1","name":"lookup"}}`,
		`{"type":"response.function_call_arguments.delta","output_index":1,"delta":"{\"q\":"}`,
		`{"type":"response.completed","response":{"id":"resp_1","status":"completed","output":[
			{"type":"function_call","call_id":"call_0","name":"lookup","arguments":"{ }"},
			{"type":"function_call","id":"fc_1","call_id":"call_1","name":"lookup","arguments":"{\"q\":\"北京\"}"},
			{"type":"function_call","id":"fc_2","call_id":"call_2","name":"read","arguments":"{\"path\":\"docs\"}"},
			{"type":"function_call","id":"fc_3","call_id":"call_3","name":"read","arguments":"{\"path\":\"docs\"}"},
			{"type":"function_call","id":"fc_4","call_id":"call_4","name":"refresh","arguments":""},
			{"type":"function_call","id":"fc_5","call_id":"call_5","name":"refresh"}
		]}}`,
	} {
		chunks, err := decoder.Decode([]byte(event))
		if err != nil {
			t.Fatalf("Decode(%s): %v", event, err)
		}
		for _, chunk := range chunks {
			if chunk.Kind == NeutralChunkToolCall {
				tools = append(tools, chunk)
			}
		}
	}
	want := []NeutralChunk{
		{Kind: NeutralChunkToolCall, ToolIndex: 0, ToolID: "call_0", ToolName: "lookup", ArgsText: `{}`, IsComplete: true},
		{Kind: NeutralChunkToolCall, ToolIndex: 1, ToolID: "call_1", ToolName: "lookup", ArgsText: `{"q":"北京"}`, IsComplete: true},
		{Kind: NeutralChunkToolCall, ToolIndex: 2, ToolID: "call_2", ToolName: "read", ArgsText: `{"path":"docs"}`, IsComplete: true},
		{Kind: NeutralChunkToolCall, ToolIndex: 3, ToolID: "call_3", ToolName: "read", ArgsText: `{"path":"docs"}`, IsComplete: true},
		{Kind: NeutralChunkToolCall, ToolIndex: 4, ToolID: "call_4", ToolName: "refresh", ArgsText: `{}`, IsComplete: true},
		{Kind: NeutralChunkToolCall, ToolIndex: 5, ToolID: "call_5", ToolName: "refresh", ArgsText: `{}`, IsComplete: true},
	}
	if !slices.EqualFunc(tools, want, func(a, b NeutralChunk) bool {
		return a.ToolIndex == b.ToolIndex && a.ToolID == b.ToolID && a.ToolName == b.ToolName && a.ArgsText == b.ArgsText && a.IsComplete == b.IsComplete
	}) {
		t.Fatalf("tool chunks = %+v, want %+v", tools, want)
	}
}

func TestResponsesStreamRejectsMalformedToolSnapshot(t *testing.T) {
	for _, tc := range []struct {
		name     string
		response string
	}{
		{"wrong response ID", `{"id":"resp_2","output":[{"type":"function_call","id":"fc_1","call_id":"call_1","name":"lookup","arguments":"{\"q\":1}"}]}`},
		{"wrong call ID", `{"output":[{"type":"function_call","id":"fc_1","call_id":"call_2","name":"lookup","arguments":"{\"q\":1}"}]}`},
		{"wrong item ID", `{"output":[{"type":"function_call","id":"fc_2","call_id":"call_1","name":"lookup","arguments":"{\"q\":1}"}]}`},
		{"argument conflict", `{"output":[{"type":"function_call","id":"fc_1","call_id":"call_1","name":"lookup","arguments":"{\"i\":1}"}]}`},
		{"argument truncated", `{"output":[{"type":"function_call","id":"fc_1","call_id":"call_1","name":"lookup","arguments":"{\"q\":1"}]}`},
		{"argument malformed", `{"output":[{"type":"function_call","id":"fc_1","call_id":"call_1","name":"lookup","arguments":[]}]}`},
		{"item incomplete", `{"output":[{"type":"function_call","id":"fc_1","call_id":"call_1","name":"lookup","status":"in_progress","arguments":"{\"q\":1}"}]}`},
		{"missing tool", `{"output":[{"type":"function_call","id":"fc_2","call_id":"call_2","name":"read","arguments":"{}"}]}`},
		{"response incomplete", `{"status":"incomplete","output":[{"type":"function_call","id":"fc_1","call_id":"call_1","name":"lookup","arguments":"{\"q\":1}"}]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			decoder := NewResponsesStreamDecoder()
			for _, event := range []string{
				`{"type":"response.created","response":{"id":"resp_1"}}`,
				`{"type":"response.output_item.added","item":{"type":"function_call","id":"fc_1","call_id":"call_1","name":"lookup"}}`,
				`{"type":"response.function_call_arguments.delta","item_id":"fc_1","delta":"{\"q\":"}`,
			} {
				if _, err := decoder.Decode([]byte(event)); err != nil {
					t.Fatal(err)
				}
			}
			chunks, err := decoder.Decode([]byte(`{"type":"response.completed","response":` + tc.response + `}`))
			if err == nil && (len(chunks) != 1 || chunks[0].Kind != NeutralChunkError) {
				t.Fatalf("invalid terminal delivered chunks %+v", chunks)
			}
		})
	}
}

func TestResponsesStreamToolBytesBoundedAcrossDeltas(t *testing.T) {
	decoder := NewResponsesStreamDecoder()
	payload := `{"type":"response.function_call_arguments.delta","item_id":"tool","delta":"` + strings.Repeat("x", maxResponsesStreamToolBytes/2) + `"}`
	if _, err := decoder.Decode([]byte(payload)); err != nil {
		t.Fatal(err)
	}
	if _, err := decoder.Decode([]byte(payload)); err == nil {
		t.Fatal("expected cumulative tool byte limit error")
	}
}

func TestResponsesStreamToolCompletedWithoutSnapshotOutput(t *testing.T) {
	for _, tc := range []struct {
		name  string
		delta string
		valid bool
	}{
		{"complete arguments", `{"path":"docs"}`, true},
		{"truncated arguments", `{"path":"docs"`, false},
		{"missing arguments", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			decoder := NewResponsesStreamDecoder()
			for _, event := range []string{
				`{"type":"response.output_item.added","item":{"type":"function_call","id":"fc_1","call_id":"call_1","name":"read"}}`,
				`{"type":"response.function_call_arguments.delta","item_id":"fc_1","delta":` + strconv.Quote(tc.delta) + `}`,
			} {
				if _, err := decoder.Decode([]byte(event)); err != nil {
					t.Fatal(err)
				}
			}
			chunks, err := decoder.Decode([]byte(`{"type":"response.completed","response":{"status":"completed"}}`))
			if !tc.valid {
				if err == nil || len(chunks) != 0 {
					t.Fatalf("unfinished call returned chunks %+v, error %v", chunks, err)
				}
				return
			}
			if err != nil || len(chunks) != 2 || !chunks[0].IsComplete || chunks[0].ToolIndex != 0 || chunks[0].ArgsText != tc.delta || NeutralFinishReason(chunks[1].FinishReason) != "TOOL_CALL" {
				t.Fatalf("finished call returned chunks %+v, error %v", chunks, err)
			}
		})
	}
}

func TestResponsesStreamToolEdgeCases(t *testing.T) {
	// 1. 终帧省略前置 reasoning 导致 function_call 的 outIdx 偏移，以及 arguments.done JSON 空白等价、已完成空对象终帧 arguments=""。
	decoder := NewResponsesStreamDecoder()
	var tools []NeutralChunk
	for _, event := range []string{
		`{"type":"response.output_item.added","output_index":1,"item":{"type":"function_call","id":"fc_1","call_id":"call_1","name":"lookup"}}`,
		`{"type":"response.function_call_arguments.delta","output_index":1,"delta":"{ \"q\": \"a\" }"}`,
		`{"type":"response.function_call_arguments.done","output_index":1,"arguments":"{\"q\":\"a\"}"}`,
		`{"type":"response.output_item.added","output_index":2,"item":{"type":"function_call","id":"fc_2","call_id":"call_2","name":"ping"}}`,
		`{"type":"response.function_call_arguments.done","output_index":2,"arguments":"{}"}`,
		`{"type":"response.output_item.done","output_index":2,"item":{"type":"function_call","id":"fc_2","call_id":"call_2","name":"ping","arguments":"{}"}}`,
		`{"type":"response.completed","response":{"status":"completed","output":[
			{"type":"function_call","id":"fc_1","call_id":"call_1","name":"lookup","arguments":"{\"q\":\"a\"}"},
			{"type":"function_call","id":"fc_2","call_id":"call_2","name":"ping","arguments":""}
		]}}`,
	} {
		chunks, err := decoder.Decode([]byte(event))
		if err != nil {
			t.Fatalf("Decode(%s): %v", event, err)
		}
		for _, c := range chunks {
			if c.Kind == NeutralChunkToolCall {
				tools = append(tools, c)
			}
		}
	}
	if len(tools) != 2 || tools[0].ToolID != "call_1" || tools[1].ToolID != "call_2" || tools[1].ArgsText != "{}" {
		t.Fatalf("unexpected tools = %+v", tools)
	}

	// 2. 收到 arguments.done（空字符串）的无参工具，在省略 output 的终帧中应正常完成为 {}。
	decoder = NewResponsesStreamDecoder()
	for _, event := range []string{
		`{"type":"response.output_item.added","item":{"type":"function_call","id":"fc_empty","call_id":"call_empty","name":"ping"}}`,
		`{"type":"response.function_call_arguments.done","item_id":"fc_empty","arguments":""}`,
	} {
		if _, err := decoder.Decode([]byte(event)); err != nil {
			t.Fatal(err)
		}
	}
	chunks, err := decoder.Decode([]byte(`{"type":"response.completed","response":{"status":"completed"}}`))
	if err != nil || len(chunks) != 2 || chunks[0].Kind != NeutralChunkToolCall || chunks[0].ArgsText != "{}" {
		t.Fatalf("empty-arg tool without output: chunks=%+v err=%v", chunks, err)
	}

	// 3. 受限结束（MAX_TOKENS）终帧保留 status=completed 工具、跳过 status=incomplete 工具。
	decoder = NewResponsesStreamDecoder()
	chunks, err = decoder.Decode([]byte(`{"type":"response.incomplete","response":{"status":"incomplete","incomplete_details":{"reason":"max_output_tokens"},"output":[
		{"type":"function_call","id":"fc_done","call_id":"call_done","name":"read","status":"completed","arguments":"{\"p\":\"x\"}"},
		{"type":"function_call","id":"fc_inc","call_id":"call_inc","name":"write","status":"incomplete","arguments":"{\"p\":"}
	]}}`))
	if err != nil || len(chunks) != 2 || chunks[0].Kind != NeutralChunkToolCall || chunks[0].ToolID != "call_done" || NeutralFinishReason(chunks[1].FinishReason) != "MAX_TOKENS" {
		t.Fatalf("incomplete with completed tool: chunks=%+v err=%v", chunks, err)
	}
}
