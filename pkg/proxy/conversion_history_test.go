package proxy_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/codec"
)

func TestAnthropicMessageHistoryAcrossUpstreams(t *testing.T) {
	const inbound = `{"model":"client","system":[{"type":"text","text":"use tools carefully"}],"messages":[{"role":"assistant","content":[{"type":"thinking","thinking":"look it up"},{"type":"text","text":"searching"},{"type":"tool_use","id":"call_1","name":"lookup","input":{"q":"zed"}}]},{"role":"user","content":[{"type":"tool_result","tool_use_id":"call_1","content":[{"type":"text","text":"found"}]}]}],"tools":[{"name":"lookup","input_schema":{"type":"object","properties":{"q":{"type":"string"}}}}]}`
	req, err := codec.ParseInboundRequest([]byte(inbound), false)
	if err != nil {
		t.Fatalf("parse Anthropic history: %v", err)
	}
	if req.SystemPrompt != "use tools carefully" || len(req.Messages) != 2 || len(req.Tools) != 1 || req.Tools[0].Parameters["type"] != "object" {
		t.Fatalf("Anthropic system/messages/input_schema = %+v", req)
	}
	thinking, text, call := req.Messages[0].Contents[0], req.Messages[0].Contents[1], req.Messages[0].Contents[2]
	result := req.Messages[1].Contents[0]
	if thinking.Kind != codec.NeutralContentThinking || thinking.Text != "look it up" || text.Text != "searching" || call.Kind != codec.NeutralContentToolCall || call.ToolCallID != "call_1" || call.ToolName != "lookup" || result.Kind != codec.NeutralContentToolResult || result.ToolCallID != "call_1" || result.ToolName != "lookup" || result.Text != "found" {
		t.Fatalf("Anthropic history blocks: %+v; result: %+v", req.Messages[0].Contents, result)
	}
	req.TargetModelID = "upstream"
	for _, protocol := range []model.ProviderProtocol{model.ProtocolOpenAIChatCompletions, model.ProtocolGeminiGenerateContent} {
		t.Run(string(protocol), func(t *testing.T) {
			raw, err := codec.BuildUpstreamBody(protocol, req, nil, nil)
			if err != nil {
				t.Fatalf("encode history: %v", err)
			}
			var output map[string]any
			if err := json.Unmarshal(raw, &output); err != nil {
				t.Fatal(err)
			}
			if protocol == model.ProtocolOpenAIChatCompletions {
				messages := arrayField(t, output["messages"], "messages")
				assistant := objectField(t, messages[1], "assistant")
				fn := objectField(t, objectField(t, arrayField(t, assistant["tool_calls"], "tool_calls")[0], "tool call")["function"], "function")
				if objectField(t, messages[0], "system")["content"] != "use tools carefully" || assistant["reasoning_content"] != nil || assistant["content"] != "searching" || fn["name"] != "lookup" || objectField(t, messages[2], "result")["tool_call_id"] != "call_1" {
					t.Errorf("Anthropic history -> Chat: %+v", messages)
				}
			} else {
				system := objectField(t, output["systemInstruction"], "systemInstruction")
				messages := arrayField(t, output["contents"], "contents")
				parts := arrayField(t, objectField(t, messages[0], "model")["parts"], "parts")
				response := objectField(t, arrayField(t, objectField(t, messages[1], "user")["parts"], "parts")[0], "result")
				if objectField(t, arrayField(t, system["parts"], "system parts")[0], "system text")["text"] != "use tools carefully" || len(parts) != 2 || objectField(t, parts[0], "answer")["text"] != "searching" || objectField(t, parts[1], "call")["functionCall"] == nil || objectField(t, response["functionResponse"], "functionResponse")["name"] != "lookup" {
					t.Errorf("Anthropic history -> Gemini: %+v", output)
				}
			}
		})
	}
	responsesRaw, err := codec.BuildUpstreamBody(model.ProtocolOpenAIResponses, req, nil, nil)
	if err != nil {
		t.Fatalf("encode Responses history with thinking: %v", err)
	}
	var responsesBody map[string]any
	if err := json.Unmarshal(responsesRaw, &responsesBody); err != nil {
		t.Fatal(err)
	}
	responsesItems := arrayField(t, responsesBody["input"], "input")
	if len(responsesItems) != 3 || objectField(t, responsesItems[0], "answer")["role"] != "assistant" || strings.Contains(string(responsesRaw), `"type":"reasoning"`) {
		t.Fatalf("Responses input must preserve answer/tools without foreign reasoning: %+v", responsesItems)
	}
	withoutThinking := strings.Replace(inbound, `{"type":"thinking","thinking":"look it up"},`, "", 1)
	req, err = codec.ParseInboundRequest([]byte(withoutThinking), false)
	if err != nil {
		t.Fatalf("parse tool-only history: %v", err)
	}
	req.TargetModelID = "upstream"
	raw, err := codec.BuildUpstreamBody(model.ProtocolOpenAIResponses, req, nil, nil)
	if err != nil {
		t.Fatalf("encode tool-only history: %v", err)
	}
	var output map[string]any
	if err := json.Unmarshal(raw, &output); err != nil {
		t.Fatal(err)
	}
	items := arrayField(t, output["input"], "input")
	if output["instructions"] != "use tools carefully" || len(items) != 3 || objectField(t, items[1], "call")["call_id"] != "call_1" || objectField(t, items[2], "result")["call_id"] != "call_1" || objectField(t, items[2], "result")["output"] != "found" {
		t.Errorf("Anthropic tool round trip -> Responses = %+v", output)
	}
	signed, err := codec.ParseInboundRequest([]byte(strings.Replace(inbound, `"thinking":"look it up"`, `"thinking":"look it up","signature":"opaque"`, 1)), false)
	if err != nil || len(signed.Messages) != 2 || len(signed.Messages[0].Contents) != 2 {
		t.Fatalf("signed private thinking must not block portable history: req=%+v err=%v", signed, err)
	}
}

func TestGeminiSignedHistoryAcrossUpstreams(t *testing.T) {
	const inbound = `{"model":"client","contents":[
		{"role":"user","parts":[{"text":"run it"}]},
		{"role":"model","parts":[
			{"text":"think","thought":true,"thoughtSignature":"sig-thought"},
			{"text":"done","thoughtSignature":"sig-text"},
			{"functionCall":{"id":"call_1","name":"run","args":{"cmd":"ls"}},"thoughtSignature":"sig-call"}
		]},
		{"role":"user","parts":[{"functionResponse":{"id":"call_1","name":"run","response":{"output":"ok"}}}]}
	]}`
	req, err := codec.ParseInboundRequest([]byte(inbound), false)
	if err != nil {
		t.Fatalf("parse signed Gemini history: %v", err)
	}
	assistant := req.Messages[1]
	if len(assistant.Contents) != 3 {
		t.Fatalf("assistant contents = %+v", assistant.Contents)
	}
	if assistant.Contents[0].Kind != codec.NeutralContentThinking || assistant.Contents[0].Text != "think" {
		t.Errorf("signed thought = %+v", assistant.Contents[0])
	}
	if assistant.Contents[1].Kind != codec.NeutralContentText || assistant.Contents[1].Text != "done" {
		t.Errorf("signed text must stay text: %+v", assistant.Contents[1])
	}
	if assistant.Contents[2].Kind != codec.NeutralContentToolCall || assistant.Contents[2].ToolCallID != "call_1" {
		t.Errorf("signed function call = %+v", assistant.Contents[2])
	}

	req.TargetModelID = "upstream"
	raw, err := codec.BuildUpstreamBody(model.ProtocolOpenAIResponses, req, nil, nil)
	if err != nil {
		t.Fatalf("encode signed Gemini history -> Responses: %v", err)
	}
	var output map[string]any
	if err := json.Unmarshal(raw, &output); err != nil {
		t.Fatal(err)
	}
	items := arrayField(t, output["input"], "input")
	// user message, assistant message, function_call, function_call_output
	if len(items) != 4 {
		t.Fatalf("Responses input = %+v", items)
	}
	if strings.Contains(string(raw), `"type":"reasoning"`) || strings.Contains(string(raw), "sig-") {
		t.Fatalf("foreign reasoning state leaked to Responses: %s", raw)
	}
	message := objectField(t, items[1], "assistant message")
	parts := arrayField(t, message["content"], "assistant content")
	if message["role"] != "assistant" || objectField(t, parts[0], "text part")["text"] != "done" {
		t.Errorf("assistant message = %+v", message)
	}
	if call := objectField(t, items[2], "function call"); call["type"] != "function_call" || call["call_id"] != "call_1" {
		t.Errorf("function call = %+v", call)
	}
}

func TestResponsesToolHistoryAcrossUpstreams(t *testing.T) {
	req, err := codec.ParseInboundRequestWithDiagnostics([]byte(`{"model":"client","input":[{"type":"function_call","call_id":"call_1","name":"lookup","arguments":"{\"q\":\"zed\"}"},{"type":"function_call_output","call_id":"call_1","output":"found"}]}`), false, nil, codec.DownstreamOpenAIResponses)
	if err != nil {
		t.Fatal(err)
	}
	req.TargetModelID = "upstream"
	for _, protocol := range []model.ProviderProtocol{model.ProtocolAnthropicMessages, model.ProtocolGeminiGenerateContent} {
		body, err := codec.BuildUpstreamBody(protocol, req, nil, nil)
		if err != nil {
			t.Fatalf("Responses tool history -> %s: %v", protocol, err)
		}
		if protocol == model.ProtocolAnthropicMessages && (!strings.Contains(string(body), `"tool_use_id":"call_1"`) || !strings.Contains(string(body), `"name":"lookup"`)) {
			t.Fatalf("Responses tool history -> Anthropic = %s", body)
		}
		if protocol == model.ProtocolGeminiGenerateContent && (!strings.Contains(string(body), `"functionResponse"`) || !strings.Contains(string(body), `"name":"lookup"`)) {
			t.Fatalf("Responses tool history -> Gemini = %s", body)
		}
	}
}

func TestInboundProtocolUsesEndpointNotOnlyBodyShape(t *testing.T) {
	body := []byte(`{"model":"client","messages":[{"role":"user","content":[{"type":"input_text","text":"Chat-only block"}]}]}`)
	if _, err := codec.ParseInboundRequestWithDiagnostics(body, false, nil, codec.DownstreamAnthropic); err == nil {
		t.Fatal("Messages endpoint must reject a Chat-only input_text block")
	}
	if _, err := codec.ParseInboundRequestWithDiagnostics(body, false, nil, codec.DownstreamOpenAIChat); err != nil {
		t.Fatalf("Chat endpoint should accept input_text: %v", err)
	}
}

func TestChatToolResultWithoutOptionalNameToGemini(t *testing.T) {
	body := `{"model":"client","messages":[{"role":"assistant","tool_calls":[{"id":"call_1","type":"function","function":{"name":"lookup","arguments":"{\"q\":1}"}}]},{"role":"tool","tool_call_id":"call_1","content":"found"}]}`
	req, err := codec.ParseInboundRequestWithDiagnostics([]byte(body), false, nil, codec.DownstreamOpenAIChat)
	if err != nil {
		t.Fatal(err)
	}
	req.TargetModelID = "upstream"
	output, err := codec.BuildUpstreamBody(model.ProtocolGeminiGenerateContent, req, nil, nil)
	if err != nil {
		t.Fatalf("encode tool result: %v", err)
	}
	var encoded map[string]any
	if err := json.Unmarshal(output, &encoded); err != nil {
		t.Fatal(err)
	}
	contents := arrayField(t, encoded["contents"], "contents")
	parts := arrayField(t, objectField(t, contents[1], "tool message")["parts"], "parts")
	result := objectField(t, objectField(t, parts[0], "result part")["functionResponse"], "functionResponse")
	if result["name"] != "lookup" || result["id"] != "call_1" {
		t.Fatalf("tool result lost function name or ID: %s", output)
	}
}

func TestGeminiUnsupportedPartDoesNotDisappear(t *testing.T) {
	for _, part := range []string{`{"fileData":{"mimeType":"application/pdf","fileUri":"gs://file"}}`, `{"text":123}`} {
		body := `{"model":"client","contents":[{"role":"user","parts":[` + part + `]}]}`
		if req, err := codec.ParseInboundRequestWithDiagnostics([]byte(body), false, nil, codec.DownstreamGemini); err == nil {
			t.Fatalf("unsupported Gemini part was silently accepted: %s -> %+v", part, req)
		}
	}
}

func TestUnsupportedCrossProtocolInputReportsDiagnostic(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Error("unsupported Anthropic content must be rejected before calling upstream")
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer upstream.Close()
	cfgStore, _, _, server := newSandboxServer(t)
	configureProvider(t, cfgStore, model.ProtocolOpenAIResponses, upstream.URL, "responses-upstream")
	port := startProxy(t, server)
	response, _ := requestJSON(t, http.MethodPost, proxyURL(port, "/v1/messages"), `{"model":"studio-custom-model","messages":[{"role":"user","content":[{"type":"document","source":{"type":"text","data":"secret"}}]}]}`, nil)
	if response.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(response.Header.Get("X-Antigravity-Diagnostics"), model.DiagnosticUnsupportedInputContent) {
		t.Fatalf("unsupported content status=%d diagnostics=%q", response.StatusCode, response.Header.Get("X-Antigravity-Diagnostics"))
	}
}

func TestChatSystemToAnthropicAndGemini(t *testing.T) {
	req, err := codec.ParseInboundRequest([]byte(`{"model":"client","messages":[{"role":"system","content":"first"},{"role":"developer","content":"second"},{"role":"user","content":"hello"}]}`), false)
	if err != nil {
		t.Fatal(err)
	}
	req.TargetModelID = "upstream"
	for _, protocol := range []model.ProviderProtocol{model.ProtocolAnthropicMessages, model.ProtocolGeminiGenerateContent} {
		raw, err := codec.BuildUpstreamBody(protocol, req, nil, nil)
		if err != nil {
			t.Fatalf("%s: %v", protocol, err)
		}
		var output map[string]any
		if err := json.Unmarshal(raw, &output); err != nil {
			t.Fatal(err)
		}
		if protocol == model.ProtocolAnthropicMessages {
			if output["system"] != "first\nsecond" || len(arrayField(t, output["messages"], "messages")) != 1 {
				t.Errorf("Chat system -> Anthropic: %+v", output)
			}
		} else {
			parts := arrayField(t, objectField(t, output["systemInstruction"], "systemInstruction")["parts"], "parts")
			if objectField(t, parts[0], "system text")["text"] != "first\nsecond" || len(arrayField(t, output["contents"], "contents")) != 1 {
				t.Errorf("Chat system -> Gemini: %+v", output)
			}
		}
	}
}
