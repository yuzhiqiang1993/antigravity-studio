package proxy_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy"
)

type capturedUpstreamRequest struct {
	path   string
	header http.Header
	body   map[string]any
	err    error
}

func objectField(t *testing.T, value any, name string) map[string]any {
	t.Helper()
	object, ok := value.(map[string]any)
	if !ok {
		t.Fatalf("%s is not an object: %#v", name, value)
	}
	return object
}

func arrayField(t *testing.T, value any, name string) []any {
	t.Helper()
	array, ok := value.([]any)
	if !ok {
		t.Fatalf("%s is not an array: %#v", name, value)
	}
	return array
}

func TestProtocolConversionMatrix(t *testing.T) {
	cases := []struct {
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
			assertUpstream: func(t *testing.T, got capturedUpstreamRequest) {
				if got.path != "/chat/completions" || got.header.Get("Authorization") != "Bearer test-key" {
					t.Fatalf("route/auth = %s %q", got.path, got.header.Get("Authorization"))
				}
				if got.body["model"] != "openai-upstream" || got.body["temperature"] != 0.3 || got.body["max_tokens"] != float64(128) || got.body["top_p"] != 0.8 || got.body["reasoning_effort"] != "high" {
					t.Fatalf("core parameters = %+v", got.body)
				}
				messages := arrayField(t, got.body["messages"], "messages")
				if len(messages) != 4 {
					t.Fatalf("messages = %d, want system + user + assistant tool call + tool result", len(messages))
				}
				assistant := objectField(t, messages[2], "assistant message")
				calls := arrayField(t, assistant["tool_calls"], "tool_calls")
				function := objectField(t, objectField(t, calls[0], "tool call")["function"], "function")
				if function["name"] != "lookup" || !strings.Contains(fmt.Sprint(function["arguments"]), "zed") {
					t.Fatalf("tool call = %+v", function)
				}
				if objectField(t, messages[3], "tool result")["role"] != "tool" || len(arrayField(t, got.body["tools"], "tools")) != 1 {
					t.Fatalf("tool declaration/result missing: %+v", got.body)
				}
			},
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
			assertUpstream: func(t *testing.T, got capturedUpstreamRequest) {
				if got.path != "/v1beta/models/gemini-3-pro:generateContent" || got.header.Get("x-goog-api-key") != "test-key" {
					t.Fatalf("route/auth = %s %q", got.path, got.header.Get("x-goog-api-key"))
				}
				if len(arrayField(t, got.body["contents"], "contents")) < 1 || len(arrayField(t, got.body["tools"], "tools")) != 1 {
					t.Fatalf("Gemini messages/tools missing: %+v", got.body)
				}
				generation := objectField(t, got.body["generationConfig"], "generationConfig")
				if generation["temperature"] != 0.4 || generation["maxOutputTokens"] != float64(64) || generation["topP"] != 0.7 {
					t.Fatalf("Gemini parameters = %+v", generation)
				}
			},
		},
		{
			name:             "OpenAI Chat to OpenAI Responses",
			path:             "/v1/chat/completions",
			requestBody:      `{"model":"studio-custom-model","messages":[{"role":"user","content":"hello"}]}`,
			providerProtocol: model.ProtocolOpenAIResponses,
			providerModel:    "responses-upstream",
			upstreamResponse: `{"id":"resp_1","object":"response","model":"responses-upstream","status":"completed","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"responses as chat"}]}],"usage":{"input_tokens":2,"output_tokens":3,"total_tokens":5}}`,
			wantOutput:       []string{`"object":"chat.completion"`, "responses as chat", `"total_tokens":5`},
			assertUpstream: func(t *testing.T, got capturedUpstreamRequest) {
				if got.path != "/responses" || got.header.Get("Authorization") != "Bearer test-key" {
					t.Fatalf("route/auth = %s %q", got.path, got.header.Get("Authorization"))
				}
				if got.body["model"] != "responses-upstream" || len(arrayField(t, got.body["input"], "input")) == 0 {
					t.Fatalf("Responses request shape = %+v", got.body)
				}
				if _, leaked := got.body["messages"]; leaked {
					t.Fatalf("OpenAI Chat body bypassed Responses adapter: %+v", got.body)
				}
			},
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
			assertUpstream: func(t *testing.T, got capturedUpstreamRequest) {
				if got.path != "/responses" || got.header.Get("Authorization") != "Bearer test-key" {
					t.Fatalf("route/auth = %s %q", got.path, got.header.Get("Authorization"))
				}
				if got.body["model"] != "responses-upstream" || got.body["max_output_tokens"] != float64(96) || got.body["temperature"] != 0.2 {
					t.Fatalf("Responses parameters = %+v", got.body)
				}
				if len(arrayField(t, got.body["input"], "input")) == 0 {
					t.Fatalf("Responses request shape = %+v", got.body)
				}
			},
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
			assertUpstream: func(t *testing.T, got capturedUpstreamRequest) {
				if got.path != "/messages" || got.header.Get("x-api-key") != "test-key" || got.header.Get("anthropic-version") == "" {
					t.Fatalf("route/auth = %s %q version=%q", got.path, got.header.Get("x-api-key"), got.header.Get("anthropic-version"))
				}
				if got.body["model"] != "claude-upstream" || got.body["system"] != "be concise" || got.body["max_tokens"] != float64(12000) {
					t.Fatalf("Anthropic request = %+v", got.body)
				}
				thinking := objectField(t, got.body["thinking"], "thinking")
				if thinking["type"] != "enabled" || thinking["budget_tokens"] != float64(8192) {
					t.Fatalf("Anthropic thinking = %+v", thinking)
				}
				if _, exists := got.body["temperature"]; exists {
					t.Fatalf("temperature must be stripped while thinking: %+v", got.body)
				}
				if _, exists := got.body["top_p"]; exists || len(arrayField(t, got.body["messages"], "messages")) == 0 || len(arrayField(t, got.body["tools"], "tools")) != 1 {
					t.Fatalf("Anthropic messages/tools = %+v", got.body)
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			captured := make(chan capturedUpstreamRequest, 1)
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body map[string]any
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

func TestUnknownProviderProtocolIsNotTreatedAsOpenAI(t *testing.T) {
	const unknown = "unknown_protocol"
	if proxy.CanConvert(proxy.DownstreamAnthropic, unknown) {
		t.Fatal("unknown protocol must not be convertible")
	}
	if proxy.NeedsConversion(proxy.DownstreamAnthropic, unknown) {
		t.Fatal("unknown protocol must not claim a conversion path")
	}
	_, _, err := proxy.ConvertNonStream(
		[]byte(`{"choices":[{"message":{"content":"must not decode"},"finish_reason":"stop"}]}`),
		unknown,
		proxy.DownstreamAnthropic,
		false,
		"client-model",
	)
	if err == nil || !strings.Contains(err.Error(), "暂不支持的 Provider 协议") {
		t.Fatalf("unknown protocol error = %v", err)
	}
}

func TestToolCallEncodingAcrossProtocols(t *testing.T) {
	finish := "tool_calls"
	inputTokens, outputTokens, totalTokens := int64(3), int64(2), int64(5)
	chunks := []proxy.NeutralChunk{
		{Kind: proxy.NeutralChunkMetadata, ModelID: "provider-model"},
		{Kind: proxy.NeutralChunkToolCall, ToolIndex: 0, ToolID: "call_1", ToolName: "lookup", ArgsText: `{"q":`},
		{Kind: proxy.NeutralChunkToolCall, ToolIndex: 0, ToolID: "call_1", ToolName: "lookup", ArgsText: `"zed"}`, IsComplete: true},
		{Kind: proxy.NeutralChunkCompleted, FinishReason: &finish, Usage: &proxy.NeutralUsage{InputTokens: &inputTokens, OutputTokens: &outputTokens, TotalTokens: &totalTokens}},
	}

	for _, tc := range []struct {
		name   string
		format proxy.DownstreamProtocol
		marker string
	}{
		{"Gemini", proxy.DownstreamGemini, `"functionCall"`},
		{"OpenAI Chat", proxy.DownstreamOpenAIChat, `"tool_calls"`},
		{"Anthropic", proxy.DownstreamAnthropic, `"tool_use"`},
		{"OpenAI Responses", proxy.DownstreamOpenAIResponses, `"function_call"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw, metrics, err := proxy.EncodeNeutralNonStream(chunks, tc.format, false, "client-model")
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
