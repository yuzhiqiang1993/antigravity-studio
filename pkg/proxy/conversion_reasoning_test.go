package proxy_test

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/codec"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/sse"
)

// conversionEvents decodes data frames so assertions check protocol payloads, not JSON escaping.
func conversionEvents(t *testing.T, raw string) []jsonwire.Object {
	t.Helper()
	var events []jsonwire.Object
	for _, line := range strings.Split(raw, "\n") {
		if !strings.HasPrefix(line, "data: ") || line == "data: [DONE]" {
			continue
		}
		var event jsonwire.Object
		if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &event); err != nil {
			t.Fatalf("invalid SSE data %q: %v", line, err)
		}
		events = append(events, event)
	}
	return events
}

func convertTestStream(t *testing.T, protocol model.ProviderProtocol, downstream codec.DownstreamProtocol, payloads ...string) []jsonwire.Object {
	t.Helper()
	var input strings.Builder
	for _, payload := range payloads {
		input.WriteString("data: ")
		input.WriteString(payload)
		input.WriteString("\n\n")
	}
	w := httptest.NewRecorder()
	if _, err := sse.ConvertStream(w, strings.NewReader(input.String()), protocol, downstream, false, "client-model", nil); err != nil {
		t.Fatalf("convert stream: %v; downstream: %s", err, w.Body.String())
	}
	return conversionEvents(t, w.Body.String())
}

func convertTestNonStream(t *testing.T, protocol model.ProviderProtocol, downstream codec.DownstreamProtocol, input string) jsonwire.Object {
	t.Helper()
	raw, _, err := sse.ConvertNonStream([]byte(input), protocol, downstream, false, "client-model")
	if err != nil {
		t.Fatalf("convert response: %v", err)
	}
	var result jsonwire.Object
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatalf("invalid output %s: %v", raw, err)
	}
	return result
}

func TestReasoningResponseConversions(t *testing.T) {
	responses := `{"status":"completed","model":"reasoner","output":[{"type":"reasoning","summary":[{"type":"summary_text","text":"plan"}]},{"type":"message","role":"assistant","content":[{"type":"output_text","text":"answer"}]}]}`
	chat := convertTestNonStream(t, model.ProtocolOpenAIResponses, codec.DownstreamOpenAIChat, responses)
	message := objectField(t, arrayField(t, chat["choices"], "choices")[0], "choice")
	assistant := objectField(t, message["message"], "message")
	if assistant.Text("reasoning_content") != "plan" || assistant.Text("content") != "answer" {
		t.Errorf("Responses reasoning/text -> Chat = %+v", assistant)
	}

	chatResponse := `{"model":"reasoner","choices":[{"message":{"role":"assistant","reasoning_content":"think","content":"answer","tool_calls":[{"id":"call_1","type":"function","function":{"name":"lookup","arguments":"{\"q\":1}"}}]},"finish_reason":"tool_calls"}]}`
	for _, downstream := range []codec.DownstreamProtocol{codec.DownstreamGemini, codec.DownstreamOpenAIChat} {
		t.Run(string(downstream), func(t *testing.T) {
			output := convertTestNonStream(t, model.ProtocolOpenAIChatCompletions, downstream, chatResponse)
			if downstream == codec.DownstreamOpenAIChat {
				choice := objectField(t, arrayField(t, output["choices"], "choices")[0], "choice")
				msg := objectField(t, choice["message"], "message")
				if msg.Text("reasoning_content") != "think" || msg.Text("content") != "answer" || len(arrayField(t, msg["tool_calls"], "tool_calls")) != 1 {
					t.Errorf("Chat reasoning + text + tool = %+v", msg)
				}
				return
			}
			candidate := objectField(t, arrayField(t, output["candidates"], "candidates")[0], "candidate")
			parts := arrayField(t, objectField(t, candidate["content"], "content")["parts"], "parts")
			var thoughts, texts, tools int
			for _, value := range parts {
				part := objectField(t, value, "part")
				if string(part["thought"]) == "true" && part.Text("text") == "think" {
					thoughts++
				}
				if part.Text("text") == "answer" {
					texts++
				}
				if call, ok := part["functionCall"]; ok {
					if objectField(t, call, "functionCall").Text("name") == "lookup" {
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
		for _, downstream := range []codec.DownstreamProtocol{codec.DownstreamGemini, codec.DownstreamOpenAIChat} {
			t.Run(kind.event+"/"+string(downstream), func(t *testing.T) {
				events := convertTestStream(t, model.ProtocolOpenAIResponses, downstream, payloads...)
				var thoughts, texts int
				for _, event := range events {
					if downstream == codec.DownstreamOpenAIChat {
						for _, value := range arrayField(t, event["choices"], "choices") {
							delta := objectField(t, objectField(t, value, "choice")["delta"], "delta")
							if delta.Text("reasoning_content") == "plan" {
								thoughts++
							}
							if delta.Text("content") == "answer" {
								texts++
							}
						}
					} else if candidates, ok := event["candidates"]; ok {
						for _, candidate := range arrayField(t, candidates, "candidates") {
							for _, value := range arrayField(t, objectField(t, objectField(t, candidate, "candidate")["content"], "content")["parts"], "parts") {
								part := objectField(t, value, "part")
								if string(part["thought"]) == "true" && part.Text("text") == "plan" {
									thoughts++
								}
								if part.Text("text") == "answer" {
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
	gemini := convertTestNonStream(t, model.ProtocolAnthropicMessages, codec.DownstreamGemini, anthropic)
	candidate := objectField(t, arrayField(t, gemini["candidates"], "candidates")[0], "candidate")
	content := objectField(t, candidate["content"], "content")
	parts := arrayField(t, content["parts"], "parts")
	if thought := objectField(t, parts[0], "thought"); thought.Text("text") != "plan" || thought.Present("thoughtSignature") {
		t.Errorf("Anthropic signature leaked as Gemini thoughtSignature: %+v", thought)
	}
	output := convertTestNonStream(t, model.ProtocolOpenAIChatCompletions, codec.DownstreamAnthropic,
		`{"choices":[{"message":{"reasoning_content":"plan","content":"answer","tool_calls":[{"id":"A","type":"function","function":{"name":"lookup","arguments":"{}"}}]},"finish_reason":"tool_calls"}]}`)
	blocks := arrayField(t, output["content"], "content")
	if len(blocks) != 2 || objectField(t, blocks[0], "answer").Text("text") != "answer" || objectField(t, blocks[1], "tool").Text("id") != "A" {
		t.Fatalf("unsigned reasoning must not block answer/tools: %+v", output)
	}
	stream := "data: " + `{"choices":[{"delta":{"reasoning_content":"plan"}}]}` + "\n\ndata: " + `{"choices":[{"delta":{"content":"answer"}}]}` + "\n\ndata: " + `{"choices":[{"finish_reason":"stop"}]}` + "\n\ndata: [DONE]\n\n"
	w := httptest.NewRecorder()
	if _, err := sse.ConvertStream(w, strings.NewReader(stream), model.ProtocolOpenAIChatCompletions, codec.DownstreamAnthropic, false, "client-model", nil); err != nil || !strings.Contains(w.Body.String(), `"type":"message_stop"`) || !strings.Contains(w.Body.String(), "answer") || strings.Contains(w.Body.String(), "thinking") {
		t.Fatalf("unsigned reasoning must be omitted without blocking the stream: err=%v body=%s", err, w.Body.String())
	}
}

func TestAnthropicStreamReasoningToResponses(t *testing.T) {
	events := convertTestStream(t, model.ProtocolAnthropicMessages, codec.DownstreamOpenAIResponses,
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
		switch event.Text("type") {
		case "response.reasoning_summary_text.delta":
			if event.Text("delta") == "plan" {
				delta++
			}
		case "response.output_item.done":
			if objectField(t, event["item"], "item").Text("type") == "reasoning" {
				done++
			}
		case "response.completed":
			for _, value := range arrayField(t, objectField(t, event["response"], "response")["output"], "output") {
				item := objectField(t, value, "output item")
				if item.Text("type") == "reasoning" {
					if objectField(t, arrayField(t, item["summary"], "summary")[0], "summary text").Text("text") != "plan" {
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
	events := convertTestStream(t, model.ProtocolOpenAIResponses, codec.DownstreamOpenAIChat,
		`{"type":"response.reasoning_summary_text.delta","output_index":0,"summary_index":0,"delta":"first"}`,
		`{"type":"response.reasoning_summary_text.done","output_index":0,"summary_index":0,"text":"first"}`,
		`{"type":"response.reasoning_summary_text.done","output_index":0,"summary_index":1,"text":"second"}`,
		`{"type":"response.output_item.done","output_index":0,"item":{"type":"reasoning","summary":[{"type":"summary_text","text":"first"},{"type":"summary_text","text":"second"}]}}`,
		`{"type":"response.completed","response":{"status":"completed"}}`,
	)
	var reasoning strings.Builder
	for _, event := range events {
		for _, value := range arrayField(t, event["choices"], "choices") {
			if delta := objectField(t, objectField(t, value, "choice")["delta"], "delta"); delta.Present("reasoning_content") {
				text, ok := delta.String("reasoning_content")
				if !ok {
					t.Fatalf("invalid reasoning_content: %s", delta["reasoning_content"])
				}
				reasoning.WriteString(text)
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
			_, err := sse.ConvertStream(w, strings.NewReader(input), model.ProtocolOpenAIChatCompletions, codec.DownstreamOpenAIResponses, false, "client-model", nil)
			if err != nil {
				t.Fatal(err)
			}
			var completed, incomplete, toolDone int
			for _, event := range conversionEvents(t, w.Body.String()) {
				switch event.Text("type") {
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
	events := convertTestStream(t, model.ProtocolOpenAIResponses, codec.DownstreamGemini,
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
					if call.Text("id") != "call_1" || call.Text("name") != "lookup" || objectField(t, call["args"], "args").Text("q") != "zed" {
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

func TestResponsesTerminalOnlyToolAcrossDownstreams(t *testing.T) {
	const snapshot = `data: {"type":"response.completed","response":{"status":"completed","id":"resp_snapshot","model":"upstream-model","output":[{"type":"reasoning","id":"reason_1","encrypted_content":"snapshot-secret"},{"type":"function_call","id":"fc_1","call_id":"call_snapshot","name":"lookup","arguments":"{\"place\":\"Tokyo\"}"}]}}` + "\n\n"
	for _, tc := range []struct {
		downstream codec.DownstreamProtocol
		finish     string
		metadata   string
	}{
		{codec.DownstreamOpenAIChat, `"finish_reason":"tool_calls"`, `"model":"upstream-model"`},
		{codec.DownstreamAnthropic, `"stop_reason":"tool_use"`, ""},
		{codec.DownstreamGemini, `"finishReason":"TOOL_CALL"`, `"responseId":"resp_snapshot"`},
	} {
		t.Run(string(tc.downstream), func(t *testing.T) {
			w := httptest.NewRecorder()
			metrics, err := sse.ConvertStream(w, strings.NewReader(snapshot), model.ProtocolOpenAIResponses, tc.downstream, false, "client-model", nil)
			if err != nil {
				t.Fatalf("ConvertStream: %v", err)
			}
			if bundles := metrics.ResponsesReasoning; len(bundles) != 1 || bundles[0].CallID != "call_snapshot" || bundles[0].CanonicalArgs != `{"place":"Tokyo"}` || len(bundles[0].PrefixItems) != 1 || bundles[0].PrefixItems[0].Text("encrypted_content") != "snapshot-secret" {
				t.Fatalf("terminal reasoning replay bundles = %+v", bundles)
			}
			body := w.Body.String()
			if strings.Count(body, "call_snapshot") != 1 || strings.Count(body, "lookup") != 1 || strings.Count(body, "Tokyo") != 1 || !strings.Contains(body, tc.finish) || !strings.Contains(body, tc.metadata) {
				t.Fatalf("unexpected converted terminal tool: %s", body)
			}
		})
	}
}
