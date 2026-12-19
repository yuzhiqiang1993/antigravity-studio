package proxy_test

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/codec"
)

func TestHistoryPrivateStateLossPolicy(t *testing.T) {
	for _, body := range []string{
		`{"messages":[{"role":"assistant","content":[{"type":"thinking","thinking":"private","signature":"opaque"},{"type":"text","text":"answer"}]}]}`,
		`{"messages":[{"role":"assistant","content":[{"type":"redacted_thinking","data":"opaque"},{"type":"text","text":"answer"}]}]}`,
		`{"input":[{"type":"reasoning","encrypted_content":"opaque"},{"role":"user","content":"continue"}]}`,
		`{"input":[{"type":"reasoning","summary":[{"type":"summary_text","text":"private"}]},{"role":"user","content":"continue"}]}`,
	} {
		diag := model.NewDiagnosticCollector()
		if _, err := codec.ParseInboundRequestWithDiagnostics([]byte(body), false, diag); err != nil {
			t.Fatal(err)
		}
		if err := diag.CheckLossPolicy(model.ToolLossPolicySafe); err != nil {
			t.Fatalf("safe must allow portable history: %v", err)
		}
		if err := diag.CheckLossPolicy(model.ToolLossPolicyStrict); err == nil {
			t.Fatalf("strict must report private state removal: %s", body)
		}
	}
}

func TestHistoryParseSkipsOpaqueReasoning(t *testing.T) {
	const anthropicHistory = `{"messages":[
		{"role":"user","content":"run"},
		{"role":"assistant","content":[%s]},
		{"role":"assistant","content":[%s,{"type":"text","text":"answer"},{"type":"tool_use","id":"A","name":"lookup","input":{}}]},
		{"role":"user","content":[{"type":"tool_result","tool_use_id":"A","content":"ok"}]}
	]}`
	const responsesHistory = `{"input":[
		{"role":"user","content":"run"},%s,
		{"role":"assistant","content":[{"type":"output_text","text":"answer"}]},
		{"type":"function_call","call_id":"A","name":"lookup","arguments":"{}"},
		{"type":"function_call_output","call_id":"A","output":"ok"}
	]}`
	for _, tc := range []struct {
		name     string
		protocol codec.DownstreamProtocol
		state    string
	}{
		{"Anthropic signed", codec.DownstreamAnthropic, `{"type":"thinking","thinking":"private","signature":"opaque"}`},
		{"Anthropic redacted", codec.DownstreamAnthropic, `{"type":"redacted_thinking","data":"opaque"}`},
		{"Responses encrypted", codec.DownstreamOpenAIResponses, `{"type":"reasoning","encrypted_content":"opaque","content":[{"type":"reasoning_text","text":"private"}]}`},
		{"Responses summary", codec.DownstreamOpenAIResponses, `{"type":"reasoning","summary":[{"type":"summary_text","text":"private"}]}`},
		{"Responses summary with empty content", codec.DownstreamOpenAIResponses, `{"type":"reasoning","summary":[{"type":"summary_text","text":"private"}],"content":[]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := fmt.Sprintf(responsesHistory, tc.state)
			if tc.protocol == codec.DownstreamAnthropic {
				body = fmt.Sprintf(anthropicHistory, tc.state, tc.state)
			}
			req, err := codec.ParseInboundRequestWithDiagnostics([]byte(body), false, nil, tc.protocol)
			if err != nil {
				t.Fatal(err)
			}
			var contents []codec.NeutralContent
			for _, message := range req.Messages {
				if len(message.Contents) == 0 {
					t.Fatalf("opaque-only history left an empty message: %+v", req.Messages)
				}
				contents = append(contents, message.Contents...)
			}
			want := []codec.NeutralContent{
				{Kind: codec.NeutralContentText, Text: "run"},
				{Kind: codec.NeutralContentText, Text: "answer"},
				{Kind: codec.NeutralContentToolCall, ToolCallID: "A", ToolName: "lookup", Arguments: "{}"},
				{Kind: codec.NeutralContentToolResult, ToolCallID: "A", ToolName: "lookup", Text: "ok"},
			}
			if !reflect.DeepEqual(contents, want) {
				t.Fatalf("portable history = %+v, want %+v", contents, want)
			}
		})
	}
}

func TestHistoryParseKeepsVisibleThinking(t *testing.T) {
	for _, body := range []string{
		`{"messages":[{"role":"assistant","content":[{"type":"thinking","thinking":"visible"}]}]}`,
		`{"input":[{"type":"reasoning","summary":[{"type":"summary_text","text":"summary"}],"content":[{"type":"reasoning_text","text":"visible"}]}]}`,
	} {
		req, err := codec.ParseInboundRequest([]byte(body), false)
		if err != nil {
			t.Fatal(err)
		}
		if len(req.Messages) != 1 || len(req.Messages[0].Contents) != 1 {
			t.Fatalf("visible thinking messages = %+v", req.Messages)
		}
		block := req.Messages[0].Contents[0]
		if block.Kind != codec.NeutralContentThinking || block.Text != "visible" || block.Signature != nil {
			t.Fatalf("visible thinking = %+v", block)
		}
	}
}

func TestHistoryParseGeminiResultsBeforeUserText(t *testing.T) {
	for _, parts := range []string{
		`{"text":"continue"},{"functionResponse":{"id":"B","name":"lookup","response":{"ok":true}}},{"functionResponse":{"id":"A","name":"lookup","response":{"ok":true}}}`,
		`{"functionResponse":{"id":"B","name":"lookup","response":{"ok":true}}},{"functionResponse":{"id":"A","name":"lookup","response":{"ok":true}}},{"text":"continue"}`,
	} {
		body := `{"contents":[{"role":"model","parts":[{"functionCall":{"id":"A","name":"lookup","args":{}}},{"functionCall":{"id":"B","name":"lookup","args":{}}}]},{"role":"user","parts":[` + parts + `]}]}`
		req, err := codec.ParseInboundRequest([]byte(body), false)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := codec.BuildOpenAIChatRequestBody(req, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		var output jsonwire.Object
		if err := json.Unmarshal(raw, &output); err != nil {
			t.Fatal(err)
		}
		messages := arrayField(t, output["messages"], "messages")
		if len(messages) != 4 {
			t.Fatalf("Chat history = %s", raw)
		}
		for i, role := range []string{"assistant", "tool", "tool", "user"} {
			if objectField(t, messages[i], "message").Text("role") != role {
				t.Fatalf("Chat history order = %s", raw)
			}
		}
		if objectField(t, messages[1], "result B").Text("tool_call_id") != "B" || objectField(t, messages[2], "result A").Text("tool_call_id") != "A" || objectField(t, messages[3], "user").Text("content") != "continue" {
			t.Fatalf("Chat history contents = %s", raw)
		}
	}
}

func TestHistoryParseExplicitToolResultDequeuesByID(t *testing.T) {
	for _, tc := range []struct {
		name     string
		first    string
		implicit int
		want     []string
	}{
		{"out of order", `"id":"B","name":"lookup"`, 2, []string{"B", "A", "C", "X"}},
		{"missing name", `"id":"B"`, 2, []string{"B", "A", "C", "X"}},
		{"unknown ID preserves queue", `"id":"unknown","name":"lookup"`, 3, []string{"unknown", "A", "B", "C", "X"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			results := `{"functionResponse":{` + tc.first + `,"response":{}}}`
			for i := 0; i < tc.implicit; i++ {
				results += `,{"functionResponse":{"name":"lookup","response":{}}}`
			}
			results += `,{"functionResponse":{"name":"other","response":{}}}`
			body := `{"contents":[{"role":"model","parts":[
				{"functionCall":{"id":"A","name":"lookup","args":{}}},
				{"functionCall":{"id":"B","name":"lookup","args":{}}},
				{"functionCall":{"id":"C","name":"lookup","args":{}}},
				{"functionCall":{"id":"X","name":"other","args":{}}}
			]},{"role":"user","parts":[` + results + `]}]}`
			req, err := codec.ParseInboundRequest([]byte(body), false)
			if err != nil {
				t.Fatal(err)
			}
			var ids []string
			for _, message := range req.Messages {
				if message.Role == codec.NeutralRoleTool {
					ids = append(ids, message.ToolCallID)
				}
			}
			if !reflect.DeepEqual(ids, tc.want) {
				t.Fatalf("result IDs = %v, want %v", ids, tc.want)
			}
		})
	}
}

func TestHistoryParseResponsesRequiresSelfContainedHistory(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
		key  string
	}{
		{"previous response", `{"previous_response_id":"resp_A","input":"continue"}`, "previous_response_id"},
		{"conversation ID", `{"conversation":"conv_A","input":"continue"}`, "conversation"},
		{"conversation object", `{"conversation":{"id":"conv_A"},"input":"continue"}`, "conversation"},
		{"history shaped input is not proof", `{"previous_response_id":"resp_A","input":[{"role":"user","content":"hi"},{"role":"assistant","content":"hello"},{"role":"user","content":"continue"}]}`, "previous_response_id"},
		{"envelope root dependency", `{"conversation":"conv_A","request":{"conversation":null,"input":"continue"}}`, "conversation"},
		{"envelope payload dependency", `{"request":{"previous_response_id":"resp_A","input":"continue"}}`, "previous_response_id"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := codec.ParseInboundRequestWithDiagnostics([]byte(tc.body), false, nil, codec.DownstreamOpenAIResponses)
			if err == nil || !strings.Contains(err.Error(), tc.key) || !strings.Contains(err.Error(), "完整历史") {
				t.Fatalf("dependency error = %v", err)
			}
		})
	}
	for _, body := range []string{
		`{"input":"self-contained"}`,
		`{"previous_response_id":null,"conversation":null,"input":"self-contained"}`,
		`{"previous_response_id":"","conversation":"","input":"self-contained"}`,
	} {
		if _, err := codec.ParseInboundRequestWithDiagnostics([]byte(body), false, nil, codec.DownstreamOpenAIResponses); err != nil {
			t.Fatalf("self-contained input rejected: %v", err)
		}
	}
}
