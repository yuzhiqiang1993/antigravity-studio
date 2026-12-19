package proxy_test

import (
	"encoding/json"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/codec"
)

func assertHistoryTurns(t *testing.T, req *codec.NeutralRequest, anthropic, gemini string) {
	t.Helper()
	for _, tc := range []struct {
		protocol string
		field    string
		want     string
	}{
		{model.ProtocolAnthropicMessages, "messages", anthropic},
		{model.ProtocolGeminiGenerateContent, "contents", gemini},
	} {
		t.Run(tc.protocol, func(t *testing.T) {
			raw, err := codec.BuildUpstreamBody(tc.protocol, req, nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			var body jsonwire.Object
			if err := json.Unmarshal(raw, &body); err != nil {
				t.Fatal(err)
			}
			got, err := jsonwire.Canonical(body[tc.field])
			if err != nil {
				t.Fatal(err)
			}
			want, err := jsonwire.Canonical([]byte(tc.want))
			if err != nil {
				t.Fatal(err)
			}
			if got != want {
				t.Fatalf("history = %s\nwant %s", raw, tc.want)
			}
		})
	}
}

func TestHistoryTurnsParallelTools(t *testing.T) {
	for _, tc := range []struct {
		name     string
		protocol codec.DownstreamProtocol
		body     string
	}{
		{"Chat", codec.DownstreamOpenAIChat, `{"messages":[
			{"role":"user","content":"run"},
			{"role":"assistant","content":"plan","tool_calls":[
				{"id":"A","type":"function","function":{"name":"lookup","arguments":"{\"q\":\"a\"}"}},
				{"id":"B","type":"function","function":{"name":"lookup","arguments":"{\"q\":\"b\"}"}}
			]},
			{"role":"tool","tool_call_id":"B","content":"{\"ok\":\"b\"}"},
			{"role":"tool","tool_call_id":"A","content":"{\"ok\":\"a\"}"},
			{"role":"user","content":"continue"},
			{"role":"assistant","content":"done"}
		]}`},
		{"Responses", codec.DownstreamOpenAIResponses, `{"input":[
			{"role":"user","content":"run"},
			{"role":"assistant","content":[{"type":"output_text","text":"plan"}]},
			{"type":"function_call","call_id":"A","name":"lookup","arguments":"{\"q\":\"a\"}"},
			{"type":"function_call","call_id":"B","name":"lookup","arguments":"{\"q\":\"b\"}"},
			{"type":"function_call_output","call_id":"B","output":"{\"ok\":\"b\"}"},
			{"type":"function_call_output","call_id":"A","output":"{\"ok\":\"a\"}"},
			{"role":"user","content":"continue"},
			{"role":"assistant","content":[{"type":"output_text","text":"done"}]}
		]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req, err := codec.ParseInboundRequestWithDiagnostics([]byte(tc.body), false, nil, tc.protocol)
			if err != nil {
				t.Fatal(err)
			}
			assertHistoryTurns(t, req, `[
				{"role":"user","content":[{"type":"text","text":"run"}]},
				{"role":"assistant","content":[{"type":"text","text":"plan"},
					{"type":"tool_use","id":"A","name":"lookup","input":{"q":"a"}},
					{"type":"tool_use","id":"B","name":"lookup","input":{"q":"b"}}]},
				{"role":"user","content":[
					{"type":"tool_result","tool_use_id":"B","content":"{\"ok\":\"b\"}"},
					{"type":"tool_result","tool_use_id":"A","content":"{\"ok\":\"a\"}"},
					{"type":"text","text":"continue"}]},
				{"role":"assistant","content":[{"type":"text","text":"done"}]}
			]`, `[
				{"role":"user","parts":[{"text":"run"}]},
				{"role":"model","parts":[{"text":"plan"},
					{"functionCall":{"id":"A","name":"lookup","args":{"q":"a"}}},
					{"functionCall":{"id":"B","name":"lookup","args":{"q":"b"}}}]},
				{"role":"user","parts":[
					{"functionResponse":{"id":"B","name":"lookup","response":{"ok":"b"}}},
					{"functionResponse":{"id":"A","name":"lookup","response":{"ok":"a"}}},
					{"text":"continue"}]},
				{"role":"model","parts":[{"text":"done"}]}
			]`)
		})
	}
}

func TestHistoryTurnsPreserveBlocksAndSkipEmpty(t *testing.T) {
	empty := func(role codec.NeutralRole) codec.NeutralMessage {
		return codec.NeutralMessage{Role: role, Contents: []codec.NeutralContent{{Kind: codec.NeutralContentText}}}
	}
	req := &codec.NeutralRequest{Messages: []codec.NeutralMessage{
		empty(codec.NeutralRoleAssistant),
		{Role: codec.NeutralRoleUser, Contents: []codec.NeutralContent{{Kind: codec.NeutralContentText, Text: "first"}}},
		empty(codec.NeutralRoleAssistant),
		{Role: codec.NeutralRoleUser, Contents: []codec.NeutralContent{
			{Kind: codec.NeutralContentImage, MimeType: "image/png", Data: "aW1hZ2U="},
			{Kind: codec.NeutralContentText, Text: "second"},
		}},
		{Role: codec.NeutralRoleAssistant, Contents: []codec.NeutralContent{
			{Kind: codec.NeutralContentToolCall, ToolCallID: "A", ToolName: "lookup"},
			{Kind: codec.NeutralContentToolCall, ToolCallID: "B", ToolName: "lookup"},
		}},
		empty(codec.NeutralRoleUser),
		{Role: codec.NeutralRoleTool, Contents: []codec.NeutralContent{
			{Kind: codec.NeutralContentToolResult, ToolCallID: "A", ToolName: "lookup"},
			{Kind: codec.NeutralContentText, Text: "between"},
			{Kind: codec.NeutralContentToolResult, ToolCallID: "B", ToolName: "lookup", Text: "plain result"},
		}},
		empty(codec.NeutralRoleAssistant),
		{Role: codec.NeutralRoleUser, Contents: []codec.NeutralContent{{Kind: codec.NeutralContentText, Text: "continue"}}},
		{Role: codec.NeutralRoleAssistant, Contents: []codec.NeutralContent{{Kind: codec.NeutralContentText, Text: "done"}}},
		empty(codec.NeutralRoleUser),
		{Role: codec.NeutralRoleTool},
	}}
	assertHistoryTurns(t, req, `[
		{"role":"user","content":[{"type":"text","text":"first"},
			{"type":"image","source":{"type":"base64","media_type":"image/png","data":"aW1hZ2U="}},
			{"type":"text","text":"second"}]},
		{"role":"assistant","content":[
			{"type":"tool_use","id":"A","name":"lookup","input":{}},
			{"type":"tool_use","id":"B","name":"lookup","input":{}}]},
		{"role":"user","content":[
			{"type":"tool_result","tool_use_id":"A","content":""},
			{"type":"text","text":"between"},
			{"type":"tool_result","tool_use_id":"B","content":"plain result"},
			{"type":"text","text":"continue"}]},
		{"role":"assistant","content":[{"type":"text","text":"done"}]}
	]`, `[
		{"role":"user","parts":[{"text":"first"},
			{"inlineData":{"mimeType":"image/png","data":"aW1hZ2U="}},
			{"text":"second"}]},
		{"role":"model","parts":[
			{"functionCall":{"id":"A","name":"lookup","args":{}}},
			{"functionCall":{"id":"B","name":"lookup","args":{}}}]},
		{"role":"user","parts":[
			{"functionResponse":{"id":"A","name":"lookup","response":{}}},
			{"text":"between"},
			{"functionResponse":{"id":"B","name":"lookup","response":{"result":"plain result"}}},
			{"text":"continue"}]},
		{"role":"model","parts":[{"text":"done"}]}
	]`)
	t.Run("all empty", func(t *testing.T) {
		assertHistoryTurns(t, &codec.NeutralRequest{Messages: []codec.NeutralMessage{
			empty(codec.NeutralRoleUser), empty(codec.NeutralRoleAssistant), {Role: codec.NeutralRoleTool},
		}}, `[]`, `[]`)
	})
}
