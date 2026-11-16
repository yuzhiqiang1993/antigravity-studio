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

// conversionEvents decodes data frames so assertions check protocol payloads, not JSON escaping.
func conversionEvents(t *testing.T, raw string) []map[string]any {
	t.Helper()
	var events []map[string]any
	for _, line := range strings.Split(raw, "\n") {
		if !strings.HasPrefix(line, "data: ") || line == "data: [DONE]" {
			continue
		}
		var event map[string]any
		if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &event); err != nil {
			t.Fatalf("invalid SSE data %q: %v", line, err)
		}
		events = append(events, event)
	}
	return events
}

func convertTestStream(t *testing.T, protocol model.ProviderProtocol, downstream proxy.DownstreamProtocol, payloads ...string) []map[string]any {
	t.Helper()
	var input strings.Builder
	for _, payload := range payloads {
		input.WriteString("data: ")
		input.WriteString(payload)
		input.WriteString("\n\n")
	}
	w := httptest.NewRecorder()
	if _, err := proxy.ConvertStream(w, strings.NewReader(input.String()), protocol, downstream, false, "client-model", nil); err != nil {
		t.Fatalf("convert stream: %v; downstream: %s", err, w.Body.String())
	}
	return conversionEvents(t, w.Body.String())
}

func convertTestNonStream(t *testing.T, protocol model.ProviderProtocol, downstream proxy.DownstreamProtocol, input string) map[string]any {
	t.Helper()
	raw, _, err := proxy.ConvertNonStream([]byte(input), protocol, downstream, false, "client-model")
	if err != nil {
		t.Fatalf("convert response: %v", err)
	}
	var result map[string]any
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatalf("invalid output %s: %v", raw, err)
	}
	return result
}

func TestReasoningResponseConversions(t *testing.T) {
	responses := `{"status":"completed","model":"reasoner","output":[{"type":"reasoning","summary":[{"type":"summary_text","text":"plan"}]},{"type":"message","role":"assistant","content":[{"type":"output_text","text":"answer"}]}]}`
	chat := convertTestNonStream(t, model.ProtocolOpenAIResponses, proxy.DownstreamOpenAIChat, responses)
	message := objectField(t, arrayField(t, chat["choices"], "choices")[0], "choice")
	assistant := objectField(t, message["message"], "message")
	if assistant["reasoning_content"] != "plan" || assistant["content"] != "answer" {
		t.Errorf("Responses reasoning/text -> Chat = %+v", assistant)
	}

	chatResponse := `{"model":"reasoner","choices":[{"message":{"role":"assistant","reasoning_content":"think","content":"answer","tool_calls":[{"id":"call_1","type":"function","function":{"name":"lookup","arguments":"{\"q\":1}"}}]},"finish_reason":"tool_calls"}]}`
	for _, downstream := range []proxy.DownstreamProtocol{proxy.DownstreamGemini, proxy.DownstreamOpenAIChat} {
		t.Run(string(downstream), func(t *testing.T) {
			output := convertTestNonStream(t, model.ProtocolOpenAIChatCompletions, downstream, chatResponse)
			if downstream == proxy.DownstreamOpenAIChat {
				choice := objectField(t, arrayField(t, output["choices"], "choices")[0], "choice")
				msg := objectField(t, choice["message"], "message")
				if msg["reasoning_content"] != "think" || msg["content"] != "answer" || len(arrayField(t, msg["tool_calls"], "tool_calls")) != 1 {
					t.Errorf("Chat reasoning + text + tool = %+v", msg)
				}
				return
			}
			candidate := objectField(t, arrayField(t, output["candidates"], "candidates")[0], "candidate")
			parts := arrayField(t, objectField(t, candidate["content"], "content")["parts"], "parts")
			var thoughts, texts, tools int
			for _, value := range parts {
				part := objectField(t, value, "part")
				if part["thought"] == true && part["text"] == "think" {
					thoughts++
				}
				if part["text"] == "answer" {
					texts++
				}
				if call, ok := part["functionCall"]; ok {
					if objectField(t, call, "functionCall")["name"] == "lookup" {
						tools++
					}
				}
			}
			if thoughts != 1 || texts != 1 || tools != 1 {
				t.Errorf("Chat reasoning + text + tool -> Gemini parts = %+v", parts)
			}
		})
	}
}

func TestResponsesStreamReasoningAcrossDownstreams(t *testing.T) {
	for _, kind := range []struct{ event, field, part string }{
		{"reasoning_text", "content", "reasoning_text"},
		{"reasoning_summary_text", "summary", "summary_text"},
	} {
		payloads := []string{
			`{"type":"response.created","response":{"model":"reasoner"}}`,
			fmt.Sprintf(`{"type":"response.%s.delta","output_index":0,"item_id":"rs_1","delta":"plan"}`, kind.event),
			fmt.Sprintf(`{"type":"response.%s.done","output_index":0,"item_id":"rs_1","text":"plan"}`, kind.event),
			fmt.Sprintf(`{"type":"response.output_item.done","output_index":0,"item":{"id":"rs_1","type":"reasoning",%q:[{"type":%q,"text":"plan"}]}}`, kind.field, kind.part),
			`{"type":"response.output_text.delta","delta":"answer"}`,
			`{"type":"response.completed","response":{"status":"completed"}}`,
		}
		for _, downstream := range []proxy.DownstreamProtocol{proxy.DownstreamGemini, proxy.DownstreamOpenAIChat} {
			t.Run(kind.event+"/"+string(downstream), func(t *testing.T) {
				events := convertTestStream(t, model.ProtocolOpenAIResponses, downstream, payloads...)
				var thoughts, texts int
				for _, event := range events {
					if downstream == proxy.DownstreamOpenAIChat {
						for _, value := range arrayField(t, event["choices"], "choices") {
							delta := objectField(t, objectField(t, value, "choice")["delta"], "delta")
							if delta["reasoning_content"] == "plan" {
								thoughts++
							}
							if delta["content"] == "answer" {
								texts++
							}
						}
					} else if candidates, ok := event["candidates"]; ok {
						for _, candidate := range arrayField(t, candidates, "candidates") {
							for _, value := range arrayField(t, objectField(t, objectField(t, candidate, "candidate")["content"], "content")["parts"], "parts") {
								part := objectField(t, value, "part")
								if part["thought"] == true && part["text"] == "plan" {
									thoughts++
								}
								if part["text"] == "answer" {
									texts++
								}
							}
						}
					}
				}
				if thoughts != 1 || texts != 1 {
					t.Errorf("Responses delta/done/item.done -> %s: thought=%d text=%d events=%+v", downstream, thoughts, texts, events)
				}
			})
		}
	}
}

func TestCrossVendorReasoningSignaturesAreNotForged(t *testing.T) {
	anthropic := `{"content":[{"type":"thinking","thinking":"plan","signature":"anthropic-only"},{"type":"text","text":"answer"}],"stop_reason":"end_turn"}`
	gemini := convertTestNonStream(t, model.ProtocolAnthropicMessages, proxy.DownstreamGemini, anthropic)
	candidate := objectField(t, arrayField(t, gemini["candidates"], "candidates")[0], "candidate")
	content := objectField(t, candidate["content"], "content")
	parts := arrayField(t, content["parts"], "parts")
	if thought := objectField(t, parts[0], "thought"); thought["text"] != "plan" || thought["thoughtSignature"] != nil {
		t.Errorf("Anthropic signature leaked as Gemini thoughtSignature: %+v", thought)
	}
	output := convertTestNonStream(t, model.ProtocolOpenAIChatCompletions, proxy.DownstreamAnthropic,
		`{"choices":[{"message":{"reasoning_content":"plan","content":"answer","tool_calls":[{"id":"A","type":"function","function":{"name":"lookup","arguments":"{}"}}]},"finish_reason":"tool_calls"}]}`)
	blocks := arrayField(t, output["content"], "content")
	if len(blocks) != 2 || objectField(t, blocks[0], "answer")["text"] != "answer" || objectField(t, blocks[1], "tool")["id"] != "A" {
		t.Fatalf("unsigned reasoning must not block answer/tools: %+v", output)
	}
	stream := "data: " + `{"choices":[{"delta":{"reasoning_content":"plan"}}]}` + "\n\ndata: " + `{"choices":[{"delta":{"content":"answer"}}]}` + "\n\ndata: " + `{"choices":[{"finish_reason":"stop"}]}` + "\n\ndata: [DONE]\n\n"
	w := httptest.NewRecorder()
	if _, err := proxy.ConvertStream(w, strings.NewReader(stream), model.ProtocolOpenAIChatCompletions, proxy.DownstreamAnthropic, false, "client-model", nil); err != nil || !strings.Contains(w.Body.String(), `"type":"message_stop"`) || !strings.Contains(w.Body.String(), "answer") || strings.Contains(w.Body.String(), "thinking") {
		t.Fatalf("unsigned reasoning must be omitted without blocking the stream: err=%v body=%s", err, w.Body.String())
	}
}

func TestAnthropicStreamReasoningToResponses(t *testing.T) {
	events := convertTestStream(t, model.ProtocolAnthropicMessages, proxy.DownstreamOpenAIResponses,
		`{"type":"message_start","message":{"model":"claude"}}`,
		`{"type":"content_block_start","index":0,"content_block":{"type":"thinking","thinking":""}}`,
		`{"type":"content_block_delta","index":0,"delta":{"type":"thinking_delta","thinking":"plan"}}`,
		`{"type":"content_block_stop","index":0}`,
		`{"type":"content_block_start","index":1,"content_block":{"type":"text","text":""}}`,
		`{"type":"content_block_delta","index":1,"delta":{"type":"text_delta","text":"answer"}}`,
		`{"type":"message_delta","delta":{"stop_reason":"end_turn"}}`,
		`{"type":"message_stop"}`,
	)
	var delta, done, completed int
	for _, event := range events {
		switch event["type"] {
		case "response.reasoning_summary_text.delta":
			if event["delta"] == "plan" {
				delta++
			}
		case "response.output_item.done":
			if objectField(t, event["item"], "item")["type"] == "reasoning" {
				done++
			}
		case "response.completed":
			for _, value := range arrayField(t, objectField(t, event["response"], "response")["output"], "output") {
				item := objectField(t, value, "output item")
				if item["type"] == "reasoning" {
					if objectField(t, arrayField(t, item["summary"], "summary")[0], "summary text")["text"] != "plan" {
						t.Errorf("reasoning item = %+v", item)
					}
				}
			}
			completed++
		}
	}
	if delta != 1 || done != 1 || completed != 1 {
		t.Errorf("Anthropic thinking -> Responses: delta=%d item.done=%d completed=%d events=%+v", delta, done, completed, events)
	}
}

func TestResponsesReasoningSegmentsAreNotDropped(t *testing.T) {
	events := convertTestStream(t, model.ProtocolOpenAIResponses, proxy.DownstreamOpenAIChat,
		`{"type":"response.reasoning_summary_text.delta","output_index":0,"summary_index":0,"delta":"first"}`,
		`{"type":"response.reasoning_summary_text.done","output_index":0,"summary_index":0,"text":"first"}`,
		`{"type":"response.reasoning_summary_text.done","output_index":0,"summary_index":1,"text":"second"}`,
		`{"type":"response.output_item.done","output_index":0,"item":{"type":"reasoning","summary":[{"type":"summary_text","text":"first"},{"type":"summary_text","text":"second"}]}}`,
		`{"type":"response.completed","response":{"status":"completed"}}`,
	)
	var reasoning strings.Builder
	for _, event := range events {
		for _, value := range arrayField(t, event["choices"], "choices") {
			if delta := objectField(t, objectField(t, value, "choice")["delta"], "delta"); delta["reasoning_content"] != nil {
				reasoning.WriteString(delta["reasoning_content"].(string))
			}
		}
	}
	if got := reasoning.String(); got != "firstsecond" {
		t.Fatalf("reasoning segments = %q, want firstsecond", got)
	}
}

func TestChatToolStreamToResponsesCompletesOnlyValidArguments(t *testing.T) {
	for _, tc := range []struct {
		name, arguments, finish string
		wantCompleted           bool
	}{
		{"normal", `{"q":1}`, "tool_calls", true},
		{"truncated", `{"q":`, "length", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := fmt.Sprintf("data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"call_1\",\"function\":{\"name\":\"lookup\",\"arguments\":%q}}]}}]}\n\ndata: {\"choices\":[{\"finish_reason\":%q}]}\n\ndata: [DONE]\n\n", tc.arguments, tc.finish)
			w := httptest.NewRecorder()
			_, err := proxy.ConvertStream(w, strings.NewReader(input), model.ProtocolOpenAIChatCompletions, proxy.DownstreamOpenAIResponses, false, "client-model", nil)
			if err != nil {
				t.Fatal(err)
			}
			var completed, incomplete, toolDone int
			for _, event := range conversionEvents(t, w.Body.String()) {
				switch event["type"] {
				case "response.completed":
					completed++
				case "response.incomplete":
					incomplete++
				case "response.function_call_arguments.done":
					toolDone++
				}
			}
			if tc.wantCompleted && (completed != 1 || toolDone != 1) || !tc.wantCompleted && (incomplete != 1 || toolDone != 0 || completed != 0) {
				t.Fatalf("response completed=%d incomplete=%d tool.done=%d: %s", completed, incomplete, toolDone, w.Body.String())
			}
		})
	}
}

func TestResponsesFunctionArgumentsNotDuplicated(t *testing.T) {
	events := convertTestStream(t, model.ProtocolOpenAIResponses, proxy.DownstreamGemini,
		`{"type":"response.output_item.added","item":{"id":"fc_1","type":"function_call","call_id":"call_1","name":"lookup","arguments":""}}`,
		`{"type":"response.function_call_arguments.delta","item_id":"fc_1","delta":"{\"q\":"}`,
		`{"type":"response.function_call_arguments.delta","item_id":"fc_1","delta":"\"zed\"}"}`,
		`{"type":"response.function_call_arguments.done","item_id":"fc_1","arguments":"{\"q\":\"zed\"}"}`,
		`{"type":"response.output_item.done","item":{"id":"fc_1","type":"function_call","call_id":"call_1","name":"lookup","arguments":"{\"q\":\"zed\"}"}}`,
		`{"type":"response.completed","response":{"status":"completed"}}`,
	)
	var calls int
	for _, event := range events {
		for _, value := range arrayField(t, event["candidates"], "candidates") {
			for _, partValue := range arrayField(t, objectField(t, objectField(t, value, "candidate")["content"], "content")["parts"], "parts") {
				part := objectField(t, partValue, "part")
				if raw, ok := part["functionCall"]; ok {
					call := objectField(t, raw, "functionCall")
					if call["id"] != "call_1" || call["name"] != "lookup" || objectField(t, call["args"], "args")["q"] != "zed" {
						t.Errorf("functionCall = %+v", call)
					}
					calls++
				}
			}
		}
	}
	if calls != 1 {
		t.Errorf("functionCall emitted %d times, want once; events=%+v", calls, events)
	}
}

func TestAnthropicMessageHistoryAcrossUpstreams(t *testing.T) {
	const inbound = `{"model":"client","system":[{"type":"text","text":"use tools carefully"}],"messages":[{"role":"assistant","content":[{"type":"thinking","thinking":"look it up"},{"type":"text","text":"searching"},{"type":"tool_use","id":"call_1","name":"lookup","input":{"q":"zed"}}]},{"role":"user","content":[{"type":"tool_result","tool_use_id":"call_1","content":[{"type":"text","text":"found"}]}]}],"tools":[{"name":"lookup","input_schema":{"type":"object","properties":{"q":{"type":"string"}}}}]}`
	req, err := proxy.ParseInboundRequest([]byte(inbound), false)
	if err != nil {
		t.Fatalf("parse Anthropic history: %v", err)
	}
	if req.SystemPrompt != "use tools carefully" || len(req.Messages) != 2 || len(req.Tools) != 1 || req.Tools[0].Parameters["type"] != "object" {
		t.Fatalf("Anthropic system/messages/input_schema = %+v", req)
	}
	thinking, text, call := req.Messages[0].Contents[0], req.Messages[0].Contents[1], req.Messages[0].Contents[2]
	result := req.Messages[1].Contents[0]
	if thinking.Kind != proxy.NeutralContentThinking || thinking.Text != "look it up" || text.Text != "searching" || call.Kind != proxy.NeutralContentToolCall || call.ToolCallID != "call_1" || call.ToolName != "lookup" || result.Kind != proxy.NeutralContentToolResult || result.ToolCallID != "call_1" || result.ToolName != "lookup" || result.Text != "found" {
		t.Fatalf("Anthropic history blocks: %+v; result: %+v", req.Messages[0].Contents, result)
	}
	req.TargetModelID = "upstream"
	for _, protocol := range []model.ProviderProtocol{model.ProtocolOpenAIChatCompletions, model.ProtocolGeminiGenerateContent} {
		t.Run(string(protocol), func(t *testing.T) {
			raw, err := proxy.BuildUpstreamBody(protocol, req, nil, nil)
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
	responsesRaw, err := proxy.BuildUpstreamBody(model.ProtocolOpenAIResponses, req, nil, nil)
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
	req, err = proxy.ParseInboundRequest([]byte(withoutThinking), false)
	if err != nil {
		t.Fatalf("parse tool-only history: %v", err)
	}
	req.TargetModelID = "upstream"
	raw, err := proxy.BuildUpstreamBody(model.ProtocolOpenAIResponses, req, nil, nil)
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
	signed, err := proxy.ParseInboundRequest([]byte(strings.Replace(inbound, `"thinking":"look it up"`, `"thinking":"look it up","signature":"opaque"`, 1)), false)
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
	req, err := proxy.ParseInboundRequest([]byte(inbound), false)
	if err != nil {
		t.Fatalf("parse signed Gemini history: %v", err)
	}
	assistant := req.Messages[1]
	if len(assistant.Contents) != 3 {
		t.Fatalf("assistant contents = %+v", assistant.Contents)
	}
	if assistant.Contents[0].Kind != proxy.NeutralContentThinking || assistant.Contents[0].Text != "think" {
		t.Errorf("signed thought = %+v", assistant.Contents[0])
	}
	if assistant.Contents[1].Kind != proxy.NeutralContentText || assistant.Contents[1].Text != "done" {
		t.Errorf("signed text must stay text: %+v", assistant.Contents[1])
	}
	if assistant.Contents[2].Kind != proxy.NeutralContentToolCall || assistant.Contents[2].ToolCallID != "call_1" {
		t.Errorf("signed function call = %+v", assistant.Contents[2])
	}

	req.TargetModelID = "upstream"
	raw, err := proxy.BuildUpstreamBody(model.ProtocolOpenAIResponses, req, nil, nil)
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
	req, err := proxy.ParseInboundRequestWithDiagnostics([]byte(`{"model":"client","input":[{"type":"function_call","call_id":"call_1","name":"lookup","arguments":"{\"q\":\"zed\"}"},{"type":"function_call_output","call_id":"call_1","output":"found"}]}`), false, nil, proxy.DownstreamOpenAIResponses)
	if err != nil {
		t.Fatal(err)
	}
	req.TargetModelID = "upstream"
	for _, protocol := range []model.ProviderProtocol{model.ProtocolAnthropicMessages, model.ProtocolGeminiGenerateContent} {
		body, err := proxy.BuildUpstreamBody(protocol, req, nil, nil)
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
	if _, err := proxy.ParseInboundRequestWithDiagnostics(body, false, nil, proxy.DownstreamAnthropic); err == nil {
		t.Fatal("Messages endpoint must reject a Chat-only input_text block")
	}
	if _, err := proxy.ParseInboundRequestWithDiagnostics(body, false, nil, proxy.DownstreamOpenAIChat); err != nil {
		t.Fatalf("Chat endpoint should accept input_text: %v", err)
	}
}

func TestChatToolResultWithoutOptionalNameToGemini(t *testing.T) {
	body := `{"model":"client","messages":[{"role":"assistant","tool_calls":[{"id":"call_1","type":"function","function":{"name":"lookup","arguments":"{\"q\":1}"}}]},{"role":"tool","tool_call_id":"call_1","content":"found"}]}`
	req, err := proxy.ParseInboundRequestWithDiagnostics([]byte(body), false, nil, proxy.DownstreamOpenAIChat)
	if err != nil {
		t.Fatal(err)
	}
	req.TargetModelID = "upstream"
	output, err := proxy.BuildUpstreamBody(model.ProtocolGeminiGenerateContent, req, nil, nil)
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
		if req, err := proxy.ParseInboundRequestWithDiagnostics([]byte(body), false, nil, proxy.DownstreamGemini); err == nil {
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
	req, err := proxy.ParseInboundRequest([]byte(`{"model":"client","messages":[{"role":"system","content":"first"},{"role":"developer","content":"second"},{"role":"user","content":"hello"}]}`), false)
	if err != nil {
		t.Fatal(err)
	}
	req.TargetModelID = "upstream"
	for _, protocol := range []model.ProviderProtocol{model.ProtocolAnthropicMessages, model.ProtocolGeminiGenerateContent} {
		raw, err := proxy.BuildUpstreamBody(protocol, req, nil, nil)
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

func TestFailedResponsesNeverCompleteConversion(t *testing.T) {
	for _, status := range []string{"failed", "incomplete"} {
		t.Run(status, func(t *testing.T) {
			input := fmt.Sprintf(`{"status":%q,"incomplete_details":{"reason":"max_output_tokens"},"output":[{"type":"message","content":[{"type":"output_text","text":"partial"}]}]}`, status)
			if output, _, err := proxy.ConvertNonStream([]byte(input), model.ProtocolOpenAIResponses, proxy.DownstreamOpenAIChat, false, "client-model"); err == nil {
				t.Errorf("%s converted into successful Chat response: %s", status, output)
			}
			w := httptest.NewRecorder()
			stream := fmt.Sprintf("data: {\"type\":\"response.output_text.delta\",\"delta\":\"partial\"}\n\ndata: {\"type\":\"response.%s\",\"response\":{\"status\":%q}}\n\n", status, status)
			_, err := proxy.ConvertStream(w, strings.NewReader(stream), model.ProtocolOpenAIResponses, proxy.DownstreamOpenAIResponses, false, "client-model", nil)
			var errorsSeen int
			for _, event := range conversionEvents(t, w.Body.String()) {
				if event["type"] == "response.completed" {
					t.Errorf("%s stream synthesized completed: %+v", status, event)
				}
				if event["type"] == "error" {
					errorsSeen++
				}
			}
			if err == nil && errorsSeen != 1 {
				t.Errorf("%s stream should report one error, got %d: %s", status, errorsSeen, w.Body.String())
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
	output := convertTestNonStream(t, model.ProtocolOpenAIChatCompletions, proxy.DownstreamGemini,
		`{"choices":[{"message":{"content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":100,"prompt_tokens_details":{"cached_tokens":40},"completion_tokens":20,"completion_tokens_details":{"reasoning_tokens":5},"total_tokens":120}}`)
	usage := objectField(t, output["usageMetadata"], "usageMetadata")
	if usage["promptTokenCount"] != float64(100) || usage["cachedContentTokenCount"] != float64(40) || usage["candidatesTokenCount"] != float64(15) || usage["thoughtsTokenCount"] != float64(5) || usage["totalTokenCount"] != float64(120) {
		t.Errorf("inclusive Chat usage converted with duplicated cache or reasoning tokens: %+v", usage)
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

func TestGeminiStreamToolArguments(t *testing.T) {
	for _, cloudCode := range []bool{false, true} {
		for _, flush := range []string{"tool", "completed", "finish"} {
			t.Run(fmt.Sprintf("cloudCode=%t/%s", cloudCode, flush), func(t *testing.T) {
				encoder := proxy.NewGeminiStreamEncoder(cloudCode)
				for _, chunk := range []proxy.NeutralChunk{
					{Kind: proxy.NeutralChunkToolCall, ToolIndex: 2, ToolID: "call_2", ToolName: "empty"},
					{Kind: proxy.NeutralChunkToolCall, ToolIndex: 0, ToolID: "call_0", ToolName: "lookup", ArgsText: `{"q":"`},
					{Kind: proxy.NeutralChunkToolCall, ToolIndex: 1, ToolID: "call_1", ToolName: "raw", ArgsText: `{"bad":`},
					{Kind: proxy.NeutralChunkToolCall, ToolIndex: 0, ArgsText: `zed"}`},
				} {
					if frames := encoder.Encode(chunk); len(frames) != 0 {
						t.Fatalf("incomplete tool emitted early: %v", frames)
					}
				}
				var frames []string
				switch flush {
				case "tool":
					for _, index := range []int{2, 0, 1} {
						toolFrames := encoder.Encode(proxy.NeutralChunk{Kind: proxy.NeutralChunkToolCall, ToolIndex: index, IsComplete: true})
						if len(toolFrames) != 1 {
							t.Fatalf("completed tool %d emitted %d frames", index, len(toolFrames))
						}
						frames = append(frames, toolFrames...)
					}
				case "completed":
					reason := "tool_calls"
					frames = encoder.Encode(proxy.NeutralChunk{Kind: proxy.NeutralChunkCompleted, FinishReason: &reason})
					if len(frames) != 3 {
						t.Fatalf("normal completion emitted %d tool frames", len(frames))
					}
				}
				frames = append(frames, encoder.Finish()...)
				var calls []string
				for _, event := range conversionEvents(t, strings.Join(frames, "")) {
					if cloudCode {
						event = objectField(t, event["response"], "response")
					}
					for _, candidate := range arrayField(t, event["candidates"], "candidates") {
						content := objectField(t, objectField(t, candidate, "candidate")["content"], "content")
						for _, part := range arrayField(t, content["parts"], "parts") {
							if call, ok := objectField(t, part, "part")["functionCall"]; ok {
								raw, _ := json.Marshal(call)
								calls = append(calls, string(raw))
							}
						}
					}
				}
				want := []string{
					`{"args":{"q":"zed"},"id":"call_0","name":"lookup"}`,
					`{"args":{"_raw":"{\"bad\":"},"id":"call_1","name":"raw"}`,
					`{"args":{},"id":"call_2","name":"empty"}`,
				}
				if flush == "tool" {
					want = []string{want[2], want[0], want[1]}
				}
				if strings.Join(calls, "\n") != strings.Join(want, "\n") {
					t.Fatalf("tool calls = %v, want %v", calls, want)
				}
				if len(encoder.Finish()) != 0 || len(encoder.Encode(proxy.NeutralChunk{Kind: proxy.NeutralChunkToolCall, ToolIndex: 0, IsComplete: true})) != 0 {
					t.Fatal("finished encoder emitted more frames")
				}
			})
		}
	}
}

func BenchmarkGeminiStreamToolArguments(b *testing.B) {
	arguments := `{"code":"` + strings.Repeat("x", 16<<10) + `"}`
	for _, fragmentBytes := range []int{1024, 64, 16} {
		b.Run(fmt.Sprintf("fragment_%dB", fragmentBytes), func(b *testing.B) {
			var chunks []proxy.NeutralChunk
			for offset := 0; offset < len(arguments); offset += fragmentBytes {
				chunks = append(chunks, proxy.NeutralChunk{
					Kind: proxy.NeutralChunkToolCall, ArgsText: arguments[offset:min(offset+fragmentBytes, len(arguments))],
				})
			}
			chunks[0].ToolID, chunks[0].ToolName = "call_0", "write_file"
			chunks[len(chunks)-1].IsComplete = true
			b.ReportAllocs()
			b.SetBytes(int64(len(arguments)))
			b.ResetTimer()
			for range b.N {
				encoder := proxy.NewGeminiStreamEncoder(false)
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
	var input map[string]any
	if err := json.Unmarshal([]byte(rawSchema), &input); err != nil {
		t.Fatalf("unmarshal input schema: %v", err)
	}
	normalized := objectField(t, proxy.NormalizeJSONSchema(input), "normalized root")
	props := objectField(t, normalized["properties"], "properties")

	bareArray := objectField(t, props["bareArray"], "bareArray")
	if bareArray["type"] != "array" {
		t.Fatalf("bareArray.type = %v, want array", bareArray["type"])
	}
	if items := objectField(t, bareArray["items"], "bareArray.items"); len(items) != 0 {
		t.Fatalf("bareArray.items = %+v, want empty object", items)
	}

	homogeneous := objectField(t, props["homogeneousPrefix"], "homogeneousPrefix")
	if _, hasPrefix := homogeneous["prefixItems"]; hasPrefix {
		t.Fatalf("prefixItems should be removed after normalization: %+v", homogeneous)
	}
	if itemType := objectField(t, homogeneous["items"], "homogeneous.items")["type"]; itemType != "string" {
		t.Fatalf("homogeneous.items.type = %v, want string", itemType)
	}

	heterogeneous := objectField(t, props["heterogeneousTuple"], "heterogeneousTuple")
	if items := objectField(t, heterogeneous["items"], "heterogeneous.items"); len(items) != 0 {
		t.Fatalf("heterogeneous tuple items should collapse to empty object, got %+v", items)
	}

	tagRef := objectField(t, props["tagRef"], "tagRef")
	if tagRef["type"] != "string" || tagRef["minLength"] != float64(2) || tagRef["description"] != "override desc" {
		t.Fatalf("tagRef inline resolution failed: %+v", tagRef)
	}
	if _, hasRef := tagRef["$ref"]; hasRef {
		t.Fatalf("tagRef should not retain $ref: %+v", tagRef)
	}

	tree := objectField(t, props["tree"], "tree")
	treeProps := objectField(t, tree["properties"], "tree.properties")
	children := objectField(t, treeProps["children"], "tree.children")
	if children["type"] != "array" {
		t.Fatalf("tree.children.type = %v, want array", children["type"])
	}
	if childItems := objectField(t, children["items"], "tree.children.items"); len(childItems) != 0 {
		t.Fatalf("self-referencing $ref cycle should resolve to empty object {}, got %+v", childItems)
	}
}
