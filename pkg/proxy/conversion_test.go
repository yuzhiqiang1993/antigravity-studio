package proxy_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/codec"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/sse"
)

type capturedUpstreamRequest struct {
	path   string
	header http.Header
	body   jsonwire.Object
	err    error
}

func objectField(t *testing.T, value json.RawMessage, name string) jsonwire.Object {
	t.Helper()
	var obj jsonwire.Object
	if err := json.Unmarshal(value, &obj); err != nil || obj == nil {
		t.Fatalf("%s is not an object: %s", name, value)
	}
	return obj
}

func arrayField(t *testing.T, value json.RawMessage, name string) []json.RawMessage {
	t.Helper()
	var items []json.RawMessage
	if err := json.Unmarshal(value, &items); err != nil || items == nil {
		t.Fatalf("%s is not an array: %s", name, value)
	}
	return items
}

func numberField(t *testing.T, obj jsonwire.Object, name string) float64 {
	t.Helper()
	value, ok := obj.Float(name)
	if !ok {
		t.Fatalf("%s is not a number: %s", name, obj[name])
	}
	return value
}

func TestProtocolConversionMatrix(t *testing.T) {
	cases := protocolConversionCases
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			captured := make(chan capturedUpstreamRequest, 1)
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body jsonwire.Object
				err := json.NewDecoder(r.Body).Decode(&body)
				captured <- capturedUpstreamRequest{path: r.URL.Path, header: r.Header.Clone(), body: body, err: err}
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, tc.upstreamResponse)
			}))
			defer upstream.Close()

			cfgStore, _, _, server := newSandboxServer(t)
			configureProvider(t, cfgStore, tc.providerProtocol, upstream.URL, tc.providerModel)
			port := startProxy(t, server)
			resp, raw := requestJSON(t, http.MethodPost, proxyURL(port, tc.path), tc.requestBody, nil)
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("response = %d %s", resp.StatusCode, raw)
			}
			got := <-captured
			if got.err != nil {
				t.Fatalf("decode upstream request: %v", got.err)
			}
			tc.assertUpstream(t, got)
			for _, marker := range tc.wantOutput {
				if !strings.Contains(string(raw), marker) {
					t.Errorf("downstream response missing %q: %s", marker, raw)
				}
			}
		})
	}
}

var protocolConversionCases = []struct {
	name             string
	path             string
	requestBody      string
	providerProtocol model.ProviderProtocol
	providerModel    string
	upstreamResponse string
	wantOutput       []string
	assertUpstream   func(*testing.T, capturedUpstreamRequest)
}{
	{
		name: "Gemini to OpenAI Chat",
		path: "/v1internal/project:generateContent",
		requestBody: `{
				"model":"studio-custom-model",
				"request":{
					"systemInstruction":{"parts":[{"text":"be concise"}]},
					"contents":[
						{"role":"user","parts":[{"text":"look up zed"}]},
						{"role":"model","parts":[{"functionCall":{"name":"lookup","args":{"q":"zed"}}}]},
						{"role":"user","parts":[{"functionResponse":{"name":"lookup","response":{"ok":true}}}]}
					],
					"tools":[{"functionDeclarations":[{"name":"lookup","parameters":{"type":"object"}}]}],
					"generationConfig":{"temperature":0.3,"maxOutputTokens":128,"topP":0.8,"thinkingConfig":{"thinkingLevel":"high"}}
				}
			}`,
		providerProtocol: model.ProtocolOpenAIChatCompletions,
		providerModel:    "openai-upstream",
		upstreamResponse: `{"model":"openai-upstream","choices":[{"message":{"role":"assistant","content":"openai ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":4,"completion_tokens":2,"total_tokens":6}}`,
		wantOutput:       []string{`"response"`, `"candidates"`, "openai ok"},
		assertUpstream:   assertGeminiToChat,
	},
	{
		name: "OpenAI Chat to Gemini",
		path: "/v1/chat/completions",
		requestBody: `{
				"model":"studio-custom-model","temperature":0.4,"max_tokens":64,"top_p":0.7,
				"messages":[{"role":"system","content":"be concise"},{"role":"user","content":"hello"}],
				"tools":[{"type":"function","function":{"name":"lookup","parameters":{"type":"object"}}}]
			}`,
		providerProtocol: model.ProtocolGeminiGenerateContent,
		providerModel:    "gemini-3-pro",
		upstreamResponse: `{"modelVersion":"gemini-3-pro","candidates":[{"content":{"role":"model","parts":[{"text":"gemini ok"}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":3,"candidatesTokenCount":2,"totalTokenCount":5}}`,
		wantOutput:       []string{`"object":"chat.completion"`, "gemini ok", `"total_tokens":5`},
		assertUpstream:   assertChatToGemini,
	},
	{
		name:             "OpenAI Chat to OpenAI Responses",
		path:             "/v1/chat/completions",
		requestBody:      `{"model":"studio-custom-model","messages":[{"role":"user","content":"hello"}]}`,
		providerProtocol: model.ProtocolOpenAIResponses,
		providerModel:    "responses-upstream",
		upstreamResponse: `{"id":"resp_1","object":"response","model":"responses-upstream","status":"completed","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"responses as chat"}]}],"usage":{"input_tokens":2,"output_tokens":3,"total_tokens":5}}`,
		wantOutput:       []string{`"object":"chat.completion"`, "responses as chat", `"total_tokens":5`},
		assertUpstream:   assertChatToResponses,
	},
	{
		name: "Anthropic to OpenAI Responses",
		path: "/v1/messages",
		requestBody: `{
				"model":"studio-custom-model","max_tokens":96,"temperature":0.2,
				"messages":[{"role":"user","content":"hello"}]
			}`,
		providerProtocol: model.ProtocolOpenAIResponses,
		providerModel:    "responses-upstream",
		upstreamResponse: `{"id":"resp_1","object":"response","model":"responses-upstream","status":"completed","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"responses ok"}]}],"usage":{"input_tokens":2,"output_tokens":3,"total_tokens":5}}`,
		wantOutput:       []string{`"type":"message"`, `"type":"text"`, "responses ok"},
		assertUpstream:   assertAnthropicToResponses,
	},
	{
		name: "OpenAI Responses to Anthropic",
		path: "/v1/responses",
		requestBody: `{
				"model":"studio-custom-model","instructions":"be concise","max_output_tokens":12000,"temperature":0.1,"top_p":0.6,
				"reasoning":{"effort":"high"},
				"input":[{"role":"user","content":[{"type":"input_text","text":"hello"}]}],
				"tools":[{"type":"function","name":"lookup","parameters":{"type":"object"}}]
			}`,
		providerProtocol: model.ProtocolAnthropicMessages,
		providerModel:    "claude-upstream",
		upstreamResponse: `{"id":"msg_1","type":"message","role":"assistant","model":"claude-upstream","content":[{"type":"text","text":"anthropic ok"}],"stop_reason":"end_turn","usage":{"input_tokens":2,"output_tokens":3}}`,
		wantOutput:       []string{`"status":"completed"`, `"type":"output_text"`, "anthropic ok"},
		assertUpstream:   assertResponsesToAnthropic,
	},
}

func assertGeminiToChat(t *testing.T, got capturedUpstreamRequest) {
	t.Helper()
	if got.path != "/chat/completions" || got.header.Get("Authorization") != "Bearer test-key" {
		t.Fatalf("route/auth = %s %q", got.path, got.header.Get("Authorization"))
	}
	if got.body.Text("model") != "openai-upstream" ||
		numberField(t, got.body, "temperature") != 0.3 ||
		numberField(t, got.body, "max_tokens") != 128 ||
		numberField(t, got.body, "top_p") != 0.8 || got.body.Text("reasoning_effort") != "high" {
		t.Fatalf("core parameters = %+v", got.body)
	}
	messages := arrayField(t, got.body["messages"], "messages")
	if len(messages) != 4 {
		t.Fatalf("messages = %d, want system + user + assistant tool call + tool result", len(messages))
	}
	assistant := objectField(t, messages[2], "assistant message")
	calls := arrayField(t, assistant["tool_calls"], "tool_calls")
	function := objectField(t, objectField(t, calls[0], "tool call")["function"], "function")
	if function.Text("name") != "lookup" || !strings.Contains(function.Text("arguments"), "zed") {
		t.Fatalf("tool call = %+v", function)
	}
	if objectField(t, messages[3], "tool result").Text("role") != "tool" || len(arrayField(t, got.body["tools"], "tools")) != 1 {
		t.Fatalf("tool declaration/result missing: %+v", got.body)
	}
}

func assertChatToGemini(t *testing.T, got capturedUpstreamRequest) {
	t.Helper()
	if got.path != "/v1beta/models/gemini-3-pro:generateContent" || got.header.Get("x-goog-api-key") != "test-key" {
		t.Fatalf("route/auth = %s %q", got.path, got.header.Get("x-goog-api-key"))
	}
	if len(arrayField(t, got.body["contents"], "contents")) < 1 || len(arrayField(t, got.body["tools"], "tools")) != 1 {
		t.Fatalf("Gemini messages/tools missing: %+v", got.body)
	}
	generation := objectField(t, got.body["generationConfig"], "generationConfig")
	if numberField(t, generation, "temperature") != 0.4 ||
		numberField(t, generation, "maxOutputTokens") != 64 ||
		numberField(t, generation, "topP") != 0.7 {
		t.Fatalf("Gemini parameters = %+v", generation)
	}
}

func assertChatToResponses(t *testing.T, got capturedUpstreamRequest) {
	t.Helper()
	if got.path != "/responses" || got.header.Get("Authorization") != "Bearer test-key" {
		t.Fatalf("route/auth = %s %q", got.path, got.header.Get("Authorization"))
	}
	if got.body.Text("model") != "responses-upstream" || len(arrayField(t, got.body["input"], "input")) == 0 {
		t.Fatalf("Responses request shape = %+v", got.body)
	}
	if _, leaked := got.body["messages"]; leaked {
		t.Fatalf("OpenAI Chat body bypassed Responses adapter: %+v", got.body)
	}
}

func assertAnthropicToResponses(t *testing.T, got capturedUpstreamRequest) {
	t.Helper()
	if got.path != "/responses" || got.header.Get("Authorization") != "Bearer test-key" {
		t.Fatalf("route/auth = %s %q", got.path, got.header.Get("Authorization"))
	}
	if got.body.Text("model") != "responses-upstream" ||
		numberField(t, got.body, "max_output_tokens") != 96 ||
		numberField(t, got.body, "temperature") != 0.2 {
		t.Fatalf("Responses parameters = %+v", got.body)
	}
	if len(arrayField(t, got.body["input"], "input")) == 0 {
		t.Fatalf("Responses request shape = %+v", got.body)
	}
}

func assertResponsesToAnthropic(t *testing.T, got capturedUpstreamRequest) {
	t.Helper()
	if got.path != "/messages" || got.header.Get("x-api-key") != "test-key" || got.header.Get("anthropic-version") == "" {
		t.Fatalf("route/auth = %s %q version=%q", got.path, got.header.Get("x-api-key"), got.header.Get("anthropic-version"))
	}
	sysBlocks := arrayField(t, got.body["system"], "system")
	if len(sysBlocks) != 1 {
		t.Fatalf("Anthropic system blocks = %+v", sysBlocks)
	}
	sysBlock := objectField(t, sysBlocks[0], "system[0]")
	sysCC := objectField(t, sysBlock["cache_control"], "system[0].cache_control")
	if got.body.Text("model") != "claude-upstream" || sysBlock.Text("type") != "text" || sysBlock.Text("text") != "be concise" || sysCC.Text("type") != "ephemeral" ||
		numberField(t, got.body, "max_tokens") != 12000 {
		t.Fatalf("Anthropic request = %+v", got.body)
	}
	thinking := objectField(t, got.body["thinking"], "thinking")
	if thinking.Text("type") != "enabled" ||
		numberField(t, thinking, "budget_tokens") != 8192 {
		t.Fatalf("Anthropic thinking = %+v", thinking)
	}
	if _, exists := got.body["temperature"]; exists {
		t.Fatalf("temperature must be stripped while thinking: %+v", got.body)
	}
	tools := arrayField(t, got.body["tools"], "tools")
	messages := arrayField(t, got.body["messages"], "messages")
	if _, exists := got.body["top_p"]; exists || len(messages) == 0 || len(tools) != 1 {
		t.Fatalf("Anthropic messages/tools = %+v", got.body)
	}
	toolCC := objectField(t, objectField(t, tools[0], "tools[0]")["cache_control"], "tools[0].cache_control")
	msgContent := arrayField(t, objectField(t, messages[0], "messages[0]")["content"], "messages[0].content")
	msgCC := objectField(t, objectField(t, msgContent[0], "messages[0].content[0]")["cache_control"], "messages[0].content[0].cache_control")
	if toolCC.Text("type") != "ephemeral" || msgCC.Text("type") != "ephemeral" {
		t.Fatalf("Anthropic cache_control missing: tools=%+v messages=%+v", tools, messages)
	}
}

func TestFailedResponsesNeverCompleteConversion(t *testing.T) {
	for _, tc := range []struct{ status, reason string }{
		{"failed", "max_output_tokens"}, // 失败状态优先于受限原因。
		{"incomplete", "unknown_reason"},
	} {
		t.Run(tc.status, func(t *testing.T) {
			input := fmt.Sprintf(`{"status":%q,"incomplete_details":{"reason":%q},"output":[{"type":"message","content":[{"type":"output_text","text":"partial"}]}]}`, tc.status, tc.reason)
			if output, _, err := sse.ConvertNonStream([]byte(input), model.ProtocolOpenAIResponses, codec.DownstreamOpenAIChat, false, "client-model"); err == nil {
				t.Errorf("%s converted into successful Chat response: %s", tc.status, output)
			}
			w := httptest.NewRecorder()
			stream := "data: {\"type\":\"response.output_text.delta\",\"delta\":\"partial\"}\n\ndata: " +
				fmt.Sprintf(`{"type":"response.%s","response":%s}`, tc.status, input) + "\n\n"
			_, err := sse.ConvertStream(w, strings.NewReader(stream), model.ProtocolOpenAIResponses, codec.DownstreamOpenAIResponses, false, "client-model", nil)
			var errorsSeen int
			for _, event := range conversionEvents(t, w.Body.String()) {
				if event.Text("type") == "response.completed" {
					t.Errorf("%s stream synthesized completed: %+v", tc.status, event)
				}
				if event.Text("type") == "error" {
					errorsSeen++
				}
			}
			if err == nil || errorsSeen != 1 {
				t.Errorf("%s stream should report one error, err=%v count=%d: %s", tc.status, err, errorsSeen, w.Body.String())
			}
		})
	}
}

func TestFailedResponsesUpstreamReturnsGatewayError(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"status":"failed","error":{"message":"upstream failed"},"output":[]}`)
	}))
	defer upstream.Close()
	cfgStore, _, _, server := newSandboxServer(t)
	configureProvider(t, cfgStore, model.ProtocolOpenAIResponses, upstream.URL, "responses-upstream")
	port := startProxy(t, server)
	response, body := requestJSON(t, http.MethodPost, proxyURL(port, "/v1/chat/completions"), `{"model":"studio-custom-model","messages":[{"role":"user","content":"hello"}]}`, nil)
	if response.StatusCode != http.StatusBadGateway || strings.Contains(string(body), `"status":"failed"`) {
		t.Fatalf("failed upstream Responses must not be sent as successful Chat response: status=%d body=%s", response.StatusCode, body)
	}
}

func TestInclusiveChatCacheUsageToGemini(t *testing.T) {
	output := convertTestNonStream(t, model.ProtocolOpenAIChatCompletions, codec.DownstreamGemini,
		`{"choices":[{"message":{"content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":100,"prompt_tokens_details":{"cached_tokens":40},"completion_tokens":20,"completion_tokens_details":{"reasoning_tokens":5},"total_tokens":120}}`)
	usage := objectField(t, output["usageMetadata"], "usageMetadata")
	if numberField(t, usage, "promptTokenCount") != 100 ||
		numberField(t, usage, "cachedContentTokenCount") != 40 ||
		numberField(t, usage, "candidatesTokenCount") != 15 ||
		numberField(t, usage, "thoughtsTokenCount") != 5 ||
		numberField(t, usage, "totalTokenCount") != 120 {
		t.Errorf("inclusive Chat usage converted with duplicated cache or reasoning tokens: %+v", usage)
	}
}

func TestUnknownProviderProtocolIsNotTreatedAsOpenAI(t *testing.T) {
	const unknown = "unknown_protocol"
	if codec.CanConvert(codec.DownstreamAnthropic, unknown) {
		t.Fatal("unknown protocol must not be convertible")
	}
	if codec.NeedsConversion(codec.DownstreamAnthropic, unknown) {
		t.Fatal("unknown protocol must not claim a conversion path")
	}
	_, _, err := sse.ConvertNonStream(
		[]byte(`{"choices":[{"message":{"content":"must not decode"},"finish_reason":"stop"}]}`),
		unknown,
		codec.DownstreamAnthropic,
		false,
		"client-model",
	)
	if err == nil || !strings.Contains(err.Error(), "暂不支持的 Provider 协议") {
		t.Fatalf("unknown protocol error = %v", err)
	}
}

func TestGeminiStreamToolArguments(t *testing.T) {
	for _, cloudCode := range []bool{false, true} {
		for _, flush := range []string{"tool", "completed", "finish"} {
			t.Run(fmt.Sprintf("cloudCode=%t/%s", cloudCode, flush), func(t *testing.T) {
				encoder := codec.NewGeminiStreamEncoder(cloudCode)
				for _, chunk := range []codec.NeutralChunk{
					{Kind: codec.NeutralChunkToolCall, ToolIndex: 2, ToolID: "call_2", ToolName: "empty"},
					{Kind: codec.NeutralChunkToolCall, ToolIndex: 0, ToolID: "call_0", ToolName: "lookup", ArgsText: `{"q":"`},
					{Kind: codec.NeutralChunkToolCall, ToolIndex: 0, ArgsText: `zed"}`},
				} {
					if frames := encoder.Encode(chunk); len(frames) != 0 {
						t.Fatalf("incomplete tool emitted early: %v", frames)
					}
				}
				var frames []string
				switch flush {
				case "tool":
					for _, index := range []int{2, 0} {
						toolFrames := encoder.Encode(codec.NeutralChunk{Kind: codec.NeutralChunkToolCall, ToolIndex: index, IsComplete: true})
						if len(toolFrames) != 1 {
							t.Fatalf("completed tool %d emitted %d frames", index, len(toolFrames))
						}
						frames = append(frames, toolFrames...)
					}
				case "completed":
					reason := "tool_calls"
					frames = encoder.Encode(codec.NeutralChunk{Kind: codec.NeutralChunkCompleted, FinishReason: &reason})
					if len(frames) != 2 {
						t.Fatalf("normal completion emitted %d tool frames", len(frames))
					}
				}
				frames = append(frames, encoder.Finish()...)
				if encoder.Failure() != nil {
					t.Fatalf("unexpected encoder failure: %v", encoder.Failure())
				}
				var calls []string
				for _, event := range conversionEvents(t, strings.Join(frames, "")) {
					if cloudCode {
						event = objectField(t, event["response"], "response")
					}
					for _, candidate := range arrayField(t, event["candidates"], "candidates") {
						content := objectField(t, objectField(t, candidate, "candidate")["content"], "content")
						for _, part := range arrayField(t, content["parts"], "parts") {
							if call, ok := objectField(t, part, "part")["functionCall"]; ok {
								calls = append(calls, jsonwire.CompactValue(call))
							}
						}
					}
				}
				want := []string{
					`{"args":{"q":"zed"},"id":"call_0","name":"lookup"}`,
					`{"args":{},"id":"call_2","name":"empty"}`,
				}
				if flush == "tool" {
					want = []string{want[1], want[0]}
				}
				if strings.Join(calls, "\n") != strings.Join(want, "\n") {
					t.Fatalf("tool calls = %v, want %v", calls, want)
				}
				if len(encoder.Finish()) != 0 || len(encoder.Encode(codec.NeutralChunk{Kind: codec.NeutralChunkToolCall, ToolIndex: 0, IsComplete: true})) != 0 {
					t.Fatal("finished encoder emitted more frames")
				}
			})
		}
		for _, badArgs := range []string{`{"bad":`, `[]`} {
			t.Run(fmt.Sprintf("cloudCode=%t/reject_%s", cloudCode, badArgs), func(t *testing.T) {
				encoder := codec.NewGeminiStreamEncoder(cloudCode)
				encoder.Encode(codec.NeutralChunk{Kind: codec.NeutralChunkToolCall, ToolIndex: 0, ToolID: "call_bad", ToolName: "raw", ArgsText: badArgs})
				reason := "tool_calls"
				frames := encoder.Encode(codec.NeutralChunk{Kind: codec.NeutralChunkCompleted, FinishReason: &reason})
				frames = append(frames, encoder.Finish()...)
				wire := strings.Join(frames, "")
				if encoder.Failure() == nil || strings.Contains(wire, `"_raw"`) || strings.Contains(wire, `"functionCall"`) {
					t.Fatalf("expected invalid tool args rejected without _raw, err=%v wire=%s", encoder.Failure(), wire)
				}
			})
		}
	}
}

func BenchmarkGeminiStreamToolArguments(b *testing.B) {
	arguments := `{"code":"` + strings.Repeat("x", 16<<10) + `"}`
	for _, fragmentBytes := range []int{1024, 64, 16} {
		b.Run(fmt.Sprintf("fragment_%dB", fragmentBytes), func(b *testing.B) {
			var chunks []codec.NeutralChunk
			for offset := 0; offset < len(arguments); offset += fragmentBytes {
				chunks = append(chunks, codec.NeutralChunk{
					Kind: codec.NeutralChunkToolCall, ArgsText: arguments[offset:min(offset+fragmentBytes, len(arguments))],
				})
			}
			chunks[0].ToolID, chunks[0].ToolName = "call_0", "write_file"
			chunks[len(chunks)-1].IsComplete = true
			b.ReportAllocs()
			b.SetBytes(int64(len(arguments)))
			b.ResetTimer()
			for range b.N {
				encoder := codec.NewGeminiStreamEncoder(false)
				for _, chunk := range chunks {
					encoder.Encode(chunk)
				}
				encoder.Finish()
			}
		})
	}
}

func TestToolCallEncodingAcrossProtocols(t *testing.T) {
	finish := "tool_calls"
	inputTokens, outputTokens, totalTokens := int64(3), int64(2), int64(5)
	chunks := []codec.NeutralChunk{
		{Kind: codec.NeutralChunkMetadata, ModelID: "provider-model"},
		{Kind: codec.NeutralChunkToolCall, ToolIndex: 0, ToolID: "call_1", ToolName: "lookup", ArgsText: `{"q":`},
		{Kind: codec.NeutralChunkToolCall, ToolIndex: 0, ToolID: "call_1", ToolName: "lookup", ArgsText: `"zed"}`, IsComplete: true},
		{Kind: codec.NeutralChunkCompleted, FinishReason: &finish, Usage: &codec.NeutralUsage{InputTokens: &inputTokens, OutputTokens: &outputTokens, TotalTokens: &totalTokens}},
	}

	for _, tc := range []struct {
		name   string
		format codec.DownstreamProtocol
		marker string
	}{
		{"Gemini", codec.DownstreamGemini, `"functionCall"`},
		{"OpenAI Chat", codec.DownstreamOpenAIChat, `"tool_calls"`},
		{"Anthropic", codec.DownstreamAnthropic, `"tool_use"`},
		{"OpenAI Responses", codec.DownstreamOpenAIResponses, `"function_call"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw, metrics, err := sse.EncodeNeutralNonStream(chunks, tc.format, false, "client-model")
			if err != nil {
				t.Fatalf("encode: %v", err)
			}
			if !json.Valid(raw) || !strings.Contains(string(raw), tc.marker) || !strings.Contains(string(raw), "lookup") || !strings.Contains(string(raw), "zed") {
				t.Fatalf("tool payload = %s", raw)
			}
			if metrics.TotalTokens != 5 {
				t.Fatalf("total tokens = %d, want 5", metrics.TotalTokens)
			}
		})
	}
}

func TestNormalizeJSONSchemaForStrictUpstreams(t *testing.T) {
	rawSchema := `{
		"type": "OBJECT",
		"$defs": {
			"Tag": {
				"type": "STRING",
				"minLength": "2"
			},
			"Node": {
				"type": "object",
				"properties": {
					"name": {"type": "string"},
					"children": {
						"type": "array",
						"items": {"$ref": "#/$defs/Node"}
					}
				}
			}
		},
		"properties": {
			"bareArray": {
				"type": "ARRAY"
			},
			"homogeneousPrefix": {
				"type": "array",
				"prefixItems": [
					{"type": "STRING"},
					{"type": "string"}
				]
			},
			"heterogeneousTuple": {
				"type": "array",
				"items": [
					{"type": "string"},
					{"type": "number"}
				]
			},
			"tagRef": {
				"$ref": "#/$defs/Tag",
				"description": "override desc"
			},
			"tree": {
				"$ref": "#/$defs/Node"
			}
		}
	}`
	req, err := codec.ParseInboundRequest([]byte(`{"messages":[],"tools":[{"type":"function","function":{"name":"read","parameters":`+rawSchema+`}}]}`), false)
	if err != nil {
		t.Fatal(err)
	}
	body, err := codec.BuildOpenAIChatRequestBody(req, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	tools := jsonwire.ParseObject(body).Array("tools")
	if len(tools) != 1 {
		t.Fatalf("tools = %s", tools)
	}
	normalized := jsonwire.ViewObject(tools[0]).Object("function").Object("parameters")
	props := normalized.Object("properties")

	bareArray := props.Object("bareArray")
	if bareArray.Text("type") != "array" {
		t.Fatalf("bareArray.type = %v, want array", bareArray.Text("type"))
	}
	if items := bareArray.Object("items"); items == nil || len(items) != 0 {
		t.Fatalf("bareArray.items = %+v, want empty object", items)
	}

	homogeneous := props.Object("homogeneousPrefix")
	if _, hasPrefix := homogeneous["prefixItems"]; hasPrefix {
		t.Fatalf("prefixItems should be removed after normalization: %+v", homogeneous)
	}
	if itemType := homogeneous.Object("items").Text("type"); itemType != "string" {
		t.Fatalf("homogeneous.items.type = %v, want string", itemType)
	}

	heterogeneous := props.Object("heterogeneousTuple")
	if items := heterogeneous.Object("items"); items == nil || len(items) != 0 {
		t.Fatalf("heterogeneous tuple items should collapse to empty object, got %+v", items)
	}

	tagRef := props.Object("tagRef")
	if tagRef.Text("type") != "string" || string(tagRef["minLength"]) != "2" || tagRef.Text("description") != "override desc" {
		t.Fatalf("tagRef inline resolution failed: %+v", tagRef)
	}
	if _, hasRef := tagRef["$ref"]; hasRef {
		t.Fatalf("tagRef should not retain $ref: %+v", tagRef)
	}

	tree := props.Object("tree")
	treeProps := tree.Object("properties")
	children := treeProps.Object("children")
	if children.Text("type") != "array" {
		t.Fatalf("tree.children.type = %v, want array", children.Text("type"))
	}
	if childItems := children.Object("items"); childItems == nil || len(childItems) != 0 {
		t.Fatalf("self-referencing $ref cycle should resolve to empty object {}, got %+v", childItems)
	}
}

func TestResponsesSnapshotAfterAnonymousDeltas(t *testing.T) {
	w := httptest.NewRecorder()
	ssePayload := strings.Join([]string{
		`event: response.output_text.delta`,
		`data: {"type":"response.output_text.delta","delta":"hello"}`,
		``,
		`data: {"type":"response.output_text.delta","delta":" world"}`,
		``,
		`event: response.completed`,
		`data: {"type":"response.completed","response":{"id":"resp_tail","model":"gpt-5.4","status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"hello world"},{"type":"refusal","refusal":"extra"}]},{"type":"message","content":[{"type":"output_text","text":"more"}]}]}}`,
	}, "\n") + "\n"
	_, err := sse.ConvertStream(w, strings.NewReader(ssePayload), model.ProtocolOpenAIResponses, codec.DownstreamGemini, false, "test-model", nil)
	if err != nil {
		t.Fatalf("ConvertStream failed: %v", err)
	}
	if body := w.Body.String(); strings.Count(body, "hello") != 1 || strings.Count(body, "world") != 1 || !strings.Contains(body, `"text":"extra"`) || !strings.Contains(body, `"text":"more"`) {
		t.Fatalf("unexpected converted stream output: %s", w.Body.String())
	}
}
