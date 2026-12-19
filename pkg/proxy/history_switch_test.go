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
)

func TestHistorySwitchAndToolContinuation(t *testing.T) {
	for _, stream := range []bool{false, true} {
		t.Run(fmt.Sprintf("stream=%t", stream), func(t *testing.T) {
			captured := make(chan []byte, 1)
			replies := make(chan string, 1)
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(r.Body)
				select {
				case captured <- body:
				default:
					http.Error(w, "unexpected extra upstream request", http.StatusBadRequest)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				if stream {
					w.Header().Set("Content-Type", "text/event-stream")
				}
				_, _ = io.WriteString(w, <-replies)
			}))
			defer upstream.Close()
			cfgStore, _, _, server := newSandboxServer(t)
			port := startProxy(t, server)
			type turn struct {
				Role  string            `json:"role"`
				Parts []json.RawMessage `json:"parts"`
			}
			contents := []turn{
				{"user", []json.RawMessage{json.RawMessage(`{"text":"initial question"}`)}},
				{"model", []json.RawMessage{
					json.RawMessage(`{"text":"old private thought","thought":true,"thoughtSignature":"old-signature"}`),
					json.RawMessage(`{"text":"old answer"}`),
				}},
				{"user", []json.RawMessage{json.RawMessage(`{"text":"run lookup"}`)}},
			}
			steps := []struct {
				protocol, response, sse string
				ownReasoning            bool
			}{
				{model.ProtocolOpenAIChatCompletions,
					`{"choices":[{"message":{"reasoning_content":"own tool thought","tool_calls":[{"id":"A","type":"function","function":{"name":"lookup","arguments":"{}"}}]},"finish_reason":"tool_calls"}]}`,
					"data: {\"choices\":[{\"delta\":{\"reasoning_content\":\"own tool thought\",\"tool_calls\":[{\"index\":0,\"id\":\"A\",\"function\":{\"name\":\"lookup\",\"arguments\":\"{}\"}}]}}]}\n\ndata: {\"choices\":[{\"finish_reason\":\"tool_calls\"}]}\n\ndata: [DONE]\n\n", false},
				{model.ProtocolOpenAIChatCompletions, `{"choices":[{"message":{"reasoning_content":"own second thought","tool_calls":[{"id":"B","type":"function","function":{"name":"lookup","arguments":"{}"}}]},"finish_reason":"tool_calls"}]}`, "data: {\"choices\":[{\"delta\":{\"reasoning_content\":\"own second thought\",\"tool_calls\":[{\"index\":0,\"id\":\"B\",\"function\":{\"name\":\"lookup\",\"arguments\":\"{}\"}}]},\"finish_reason\":\"tool_calls\"}]}\n\ndata: [DONE]\n\n", true},
				{model.ProtocolOpenAIChatCompletions, `{"choices":[{"message":{"content":"answer"},"finish_reason":"stop"}]}`, "data: {\"choices\":[{\"delta\":{\"content\":\"answer\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n", true},
				{model.ProtocolOpenAIResponses, `{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"answer"}]}]}`, "event: response.output_text.delta\ndata: {\"delta\":\"answer\"}\n\nevent: response.completed\ndata: {\"response\":{\"status\":\"completed\"}}\n\n", false},
				{model.ProtocolAnthropicMessages, `{"content":[{"type":"text","text":"answer"}],"stop_reason":"end_turn"}`, "event: content_block_delta\ndata: {\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"answer\"}}\n\nevent: message_stop\ndata: {}\n\n", false},
			}
			for i, step := range steps {
				configureProvider(t, cfgStore, step.protocol, upstream.URL, "target-"+step.protocol)
				reply := step.response
				path := "/v1internal:generateContent"
				if stream {
					reply, path = step.sse, "/v1internal:streamGenerateContent"
				}
				replies <- reply
				history, err := json.Marshal(contents)
				if err != nil {
					t.Fatal(err)
				}
				body := fmt.Sprintf(`{
					"model":"studio-custom-model","session_id":"switch-session","stream":%t,
					"request":{"contents":%s,"tools":[{"functionDeclarations":[{"name":"lookup"}]}]}
				}`, stream, history)
				resp, raw := requestJSON(t, http.MethodPost, proxyURL(port, path), body, nil)
				if resp.StatusCode != http.StatusOK || strings.Contains(string(raw), `"error"`) {
					t.Fatalf("step %d: status=%d body=%s", i, resp.StatusCode, raw)
				}
				outgoing := string(<-captured)
				if strings.Contains(outgoing, "old private thought") || strings.Contains(outgoing, "old-signature") || !strings.Contains(outgoing, "old answer") {
					t.Fatalf("step %d: old state leaked or answer lost: %s", i, outgoing)
				}
				if strings.Contains(outgoing, "own tool thought") != step.ownReasoning {
					t.Fatalf("step %d: current-tool reasoning scope incorrect: %s", i, outgoing)
				}
				if i == 2 && !strings.Contains(outgoing, "own second thought") {
					t.Fatalf("second tool step lost reasoning: %s", outgoing)
				}
				var events []jsonwire.Object
				if stream {
					events = conversionEvents(t, string(raw))
				} else {
					var event jsonwire.Object
					if err := json.Unmarshal(raw, &event); err != nil {
						t.Fatal(err)
					}
					events = append(events, event)
				}
				var parts []json.RawMessage
				for _, event := range events {
					response := objectField(t, event["response"], "Cloud Code response")
					for _, value := range arrayField(t, response["candidates"], "candidates") {
						candidate := objectField(t, value, "candidate")
						content := objectField(t, candidate["content"], "content")
						parts = append(parts, arrayField(t, content["parts"], "parts")...)
					}
				}
				if len(parts) == 0 {
					t.Fatalf("step %d: no reply parts: %s", i, raw)
				}
				userPart := json.RawMessage(`{"text":"continue"}`)
				if i < 2 {
					id := []string{"A", "B"}[i]
					userPart = fmt.Appendf(nil, `{"functionResponse":{"id":%q,"name":"lookup","response":{"ok":true}}}`, id)
				}
				contents = append(contents, turn{"model", parts}, turn{"user", []json.RawMessage{userPart}})
			}
		})
	}
}
