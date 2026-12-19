package proxy

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const toolProbeChatStreamCall = `data: {"choices":[{"index":0,"delta":{"reasoning_content":"same-origin ","tool_calls":[{"index":0,"id":"call_one","type":"function","function":{"name":"studio_read_","arguments":"{\"mode\":"}}]}}]}

data: {"choices":[{"index":0,"delta":{"reasoning_content":"reason","tool_calls":[{"index":0,"function":{"name":"sample","arguments":"\"sample\"}"}}]}}]}

data: {"choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"}]}

`

func TestProviderToolProbeStreamRoundTrip(t *testing.T) {
	for _, tc := range []struct {
		protocol, path, first, reply, history, resultID string
		holdOpen                                        bool
	}{
		{
			model.ProtocolOpenAIChatCompletions, "/v1/chat/completions",
			toolProbeChatStreamCall + "data: [DONE]\n\ndata: [DONE]\n\n",
			`data: {"choices":[{"index":0,"delta":{"content":%q}}]}

data: {"choices":[{"index":0,"delta":{"content":%q},"finish_reason":"stop"}]}

`,
			`"reasoning_content":"same-origin reason"`, `"tool_call_id":"call_one"`, false,
		},
		{
			model.ProtocolOpenAIResponses, "/v1/responses",
			`event: response.output_item.done
data: {"output_index":0,"item":{"type":"reasoning","id":"rs_one","encrypted_content":"fixture"}}

event: response.output_item.added
data: {"output_index":1,"item":{"type":"function_call","id":"fc_one","call_id":"call_one","name":"studio_read_sample","arguments":""}}

event: response.function_call_arguments.delta
data: {"item_id":"fc_one","output_index":1,"delta":"{\"mode\":"}

event: response.function_call_arguments.delta
data: {"item_id":"fc_one","output_index":1,"delta":"\"sample\"}"}

event: response.output_item.done
data: {"output_index":1,"item":{"type":"function_call","id":"fc_one","call_id":"call_one","name":"studio_read_sample","arguments":"{\"mode\":\"sample\"}"}}

event: response.completed
data: {"response":{"status":"completed"}}

`,
			`event: response.output_item.done
data: {"output_index":0,"item":{"type":"message","id":"msg_one","content":[{"type":"output_text","text":%q},{"type":"output_text","text":%q}]}}

event: response.completed
data: {"response":{"status":"completed"}}

`,
			`"encrypted_content":"fixture"`, `"call_id":"call_one","output":`, true,
		},
		{
			model.ProtocolAnthropicMessages, "/v1/messages",
			`event: content_block_start
data: {"index":0,"content_block":{"type":"thinking","thinking":""}}

event: content_block_delta
data: {"index":0,"delta":{"type":"thinking_delta","thinking":"fixture"}}

event: content_block_delta
data: {"index":0,"delta":{"type":"signature_delta","signature":"native-signature"}}

event: content_block_stop
data: {"index":0}

event: content_block_start
data: {"index":1,"content_block":{"type":"tool_use","id":"call_one","name":"studio_read_sample","input":{}}}

event: content_block_delta
data: {"index":1,"delta":{"type":"input_json_delta","partial_json":"{\"mode\":"}}

event: content_block_delta
data: {"index":1,"delta":{"type":"input_json_delta","partial_json":"\"sample\"}"}}

event: content_block_stop
data: {"index":1}

event: message_delta
data: {"delta":{"stop_reason":"tool_use"}}

event: message_stop
data: {}

`,
			`event: content_block_start
data: {"index":0,"content_block":{"type":"text","text":%q}}

event: content_block_delta
data: {"index":0,"delta":{"type":"text_delta","text":%q}}

event: content_block_stop
data: {"index":0}

event: message_delta
data: {"delta":{"stop_reason":"end_turn"}}

event: message_stop
data: {}

`,
			`"signature":"native-signature","thinking":"fixture"`, `"tool_use_id":"call_one"`, true,
		},
		{
			model.ProtocolGeminiGenerateContent, "/v1beta/models/probe-model:streamGenerateContent",
			`data: {"candidates":[{"index":0,"content":{"role":"model","parts":[{"functionCall":{"id":"call_one","name":"studio_read_sample","args":{"mode":"sample"}},"thoughtSignature":"native-signature"}]}}]}

data: {"candidates":[{"index":0,"finishReason":"STOP"}]}

data: [DONE]

`,
			`data: {"candidates":[{"index":0,"content":{"parts":[{"text":%q}]}}]}

data: {"candidates":[{"index":0,"content":{"parts":[{"text":%q}]},"finishReason":"STOP"}]}

data: [DONE]

`,
			`"thoughtSignature":"native-signature"`, `"functionResponse":{"id":"call_one"`, true,
		},
	} {
		t.Run(tc.protocol, func(t *testing.T) {
			var calls atomic.Int32
			samplePattern := regexp.MustCompile(`"([a-f0-9]{24})"`)
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost || r.URL.Path != tc.path || r.Header.Get("Accept") != "text/event-stream" {
					t.Errorf("unexpected request %s %s accept %q", r.Method, r.URL, r.Header.Get("Accept"))
				}
				raw, _ := io.ReadAll(r.Body)
				var body struct{ Stream bool }
				_ = json.Unmarshal(raw, &body)
				if tc.protocol == model.ProtocolGeminiGenerateContent {
					if r.URL.Query().Get("alt") != "sse" || r.URL.Query().Get("fixture") != "preserved" {
						t.Errorf("Gemini query = %s", r.URL.RawQuery)
					}
				} else if !body.Stream {
					t.Errorf("missing stream flag in %s", raw)
				}
				w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
				switch calls.Add(1) {
				case 1:
					if samplePattern.Match(raw) {
						t.Errorf("first request already includes sample %s", raw)
					}
					_, _ = io.WriteString(w, tc.first)
				case 2:
					if !strings.Contains(string(raw), tc.history) || !strings.Contains(string(raw), tc.resultID) {
						t.Errorf("unexpected replay %s", raw)
					}
					match := samplePattern.FindSubmatch(raw)
					if len(match) != 2 {
						t.Errorf("missing sample in %s", raw)
						return
					}
					_, _ = fmt.Fprintf(w, tc.reply, match[1][:12], match[1][12:])
				default:
					t.Error("probe sent more than two requests")
				}
				if tc.holdOpen {
					w.(http.Flusher).Flush()
					<-r.Context().Done()
				}
			}))
			defer upstream.Close()
			provider := model.Provider{Protocol: tc.protocol, BaseURL: upstream.URL + "/v1"}
			if tc.protocol == model.ProtocolGeminiGenerateContent {
				endpoint := upstream.URL + "/v1beta/models/{model}:generateContent?fixture=preserved"
				provider.GenerateEndpoint = &endpoint
			}
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			result := TestProviderToolsWithStream(ctx, provider, "probe-model", toolProbeClients(t, upstream.Client()), true)
			if result.Status != "success" || result.StatusCode != 200 || calls.Load() != 2 {
				t.Fatalf("result=%+v calls=%d", result, calls.Load())
			}
		})
	}
}

func TestProviderToolProbeStreamRejectsInvalidFirstTurn(t *testing.T) {
	firstDeltas, _, _ := strings.Cut(toolProbeChatStreamCall, `data: {"choices":[{"index":0,"delta":{}`)
	for _, tc := range []struct {
		name, contentType, body, want string
	}{
		{"JSON in streaming mode", "application/json", `{"choices":[]}`, "text/event-stream"},
		{"stream interrupted", "text/event-stream", firstDeltas, "协议终止事件前结束"},
		{"stream size limit", "text/event-stream", strings.Repeat(": keep-alive\n\n", maxToolProbeResponseBytes/len(": keep-alive\n\n")+1), "1 MiB 上限"},
		{"multiframe candidates", "text/event-stream", toolProbeChatStreamCall + "data: {\"choices\":[{\"index\":1,\"finish_reason\":\"stop\"}]}\n\n", "唯一的生成候选"},
		{"wrong arguments", "text/event-stream", strings.Replace(toolProbeChatStreamCall, `\"sample\"}`, `\"bad\"}`, 1), "参数必须是"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				calls.Add(1)
				w.Header().Set("Content-Type", tc.contentType)
				_, _ = io.WriteString(w, tc.body)
			}))
			defer upstream.Close()
			provider := model.Provider{Protocol: model.ProtocolOpenAIChatCompletions, BaseURL: upstream.URL}
			result := TestProviderToolsWithStream(t.Context(), provider, "probe-model", toolProbeClients(t, upstream.Client()), true)
			if result.Status != "error" || result.StatusCode != 200 || calls.Load() != 1 || !strings.Contains(result.Error, tc.want) || !strings.Contains(result.Error, "第 1 轮") {
				t.Fatalf("result=%+v calls=%d", result, calls.Load())
			}
		})
	}
}

func TestProviderToolProbeStreamReportsFailedSecondTurn(t *testing.T) {
	for _, tc := range []struct {
		name, reply, want string
		skipSample        bool
	}{
		{"interrupted after sample", "", "协议终止事件前结束", false},
		{"too many tokens", "data: {\"choices\":[{\"index\":0,\"finish_reason\":\"length\"}]}\n\n", "正常的生成结束原因", false},
		{"second tool call", toolProbeChatStreamCall, "再次调用了工具", false},
		{"wrong sample", "data: {\"choices\":[{\"index\":0,\"finish_reason\":\"stop\",\"delta\":{\"content\":\"different\"}}]}\n\n", "未完整复述", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/event-stream")
				if calls.Add(1) == 1 {
					_, _ = io.WriteString(w, toolProbeChatStreamCall)
					return
				}
				var body struct {
					Messages []struct {
						Content json.RawMessage
					}
				}
				if json.NewDecoder(r.Body).Decode(&body) != nil || len(body.Messages) != 3 {
					t.Error("missing tool result")
					return
				}
				if !tc.skipSample {
					_, _ = fmt.Fprintf(w, "data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":%s}}]}\n\n", body.Messages[2].Content)
				}
				_, _ = io.WriteString(w, tc.reply)
			}))
			defer upstream.Close()
			provider := model.Provider{Protocol: model.ProtocolOpenAIChatCompletions, BaseURL: upstream.URL}
			result := TestProviderToolsWithStream(t.Context(), provider, "probe-model", toolProbeClients(t, upstream.Client()), true)
			if result.Status != "error" || result.StatusCode != 200 || calls.Load() != 2 || !strings.Contains(result.Error, tc.want) || !strings.Contains(result.Error, "第 2 轮") {
				t.Fatalf("result=%+v calls=%d", result, calls.Load())
			}
		})
	}
}

func TestProviderToolProbeStreamResponsesEmptyOutputArray(t *testing.T) {
	var calls atomic.Int32
	samplePattern := regexp.MustCompile(`"([a-f0-9]{24})"`)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "text/event-stream")
		switch calls.Add(1) {
		case 1:
			_, _ = io.WriteString(w, `event: response.output_item.done
data: {"output_index":0,"item":{"type":"reasoning","id":"rs_one","encrypted_content":"fixture"}}

event: response.output_item.done
data: {"output_index":1,"item":{"type":"function_call","id":"fc_one","call_id":"call_one","name":"studio_read_sample","arguments":"{\"mode\":\"sample\"}"}}

event: response.completed
data: {"response":{"status":"completed","output":[]}}

`)
		case 2:
			if !strings.Contains(string(raw), `"encrypted_content":"fixture"`) || !strings.Contains(string(raw), `"call_id":"call_one"`) {
				t.Errorf("missing replayed output items: %s", raw)
			}
			match := samplePattern.FindSubmatch(raw)
			if len(match) != 2 {
				t.Errorf("missing sample in %s", raw)
				return
			}
			_, _ = fmt.Fprintf(w, `event: response.output_item.done
data: {"output_index":0,"item":{"type":"message","id":"msg_one","content":[{"type":"output_text","text":"value: %s"}]}}

event: response.completed
data: {"response":{"status":"completed","output":[]}}

`, match[1])
		}
	}))
	defer upstream.Close()

	res := TestProviderToolsWithStream(t.Context(), model.Provider{Protocol: model.ProtocolOpenAIResponses, BaseURL: upstream.URL + "/v1"}, "probe-model", toolProbeClients(t, upstream.Client()), true)
	if res.Status != "success" || res.StatusCode != 200 || calls.Load() != 2 {
		t.Fatalf("result=%+v calls=%d", res, calls.Load())
	}
}

func TestProviderToolProbeStreamMissingDoneUsesShortTailWait(t *testing.T) {
	for _, tc := range []struct {
		protocol, first, reply string
	}{
		{
			model.ProtocolOpenAIChatCompletions,
			toolProbeChatStreamCall,
			"data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"`%s`\"},\"finish_reason\":\"stop\"}]}\n\n",
		},
		{
			model.ProtocolGeminiGenerateContent,
			`data: {"candidates":[{"index":0,"content":{"role":"model","parts":[{"functionCall":{"id":"call_one","name":"studio_read_sample","args":{"mode":"sample"}}}]}}]}

data: {"candidates":[{"index":0,"finishReason":"STOP"}]}

`,
			"data: {\"candidates\":[{\"index\":0,\"content\":{\"parts\":[{\"text\":\"%s\"}]},\"finishReason\":\"STOP\"}]}\n\n",
		},
	} {
		t.Run(tc.protocol, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var calls int
				samplePattern := regexp.MustCompile(`"([a-f0-9]{24})"`)
				client := &http.Client{Transport: recoveryRoundTripper(func(r *http.Request) (*http.Response, error) {
					defer r.Body.Close()
					frame := tc.first
					calls++
					if calls > 1 {
						raw, _ := io.ReadAll(r.Body)
						match := samplePattern.FindSubmatch(raw)
						if len(match) != 2 {
							return nil, fmt.Errorf("missing sample in %s", raw)
						}
						frame = fmt.Sprintf(tc.reply, match[1])
					}
					body, upstream := io.Pipe()
					go func() {
						_, _ = io.WriteString(upstream, frame)
						<-r.Context().Done()
						_ = upstream.CloseWithError(r.Context().Err())
					}()
					return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: body}, nil
				})}
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				start := time.Now()
				res := TestProviderToolsWithStream(ctx, model.Provider{Protocol: tc.protocol, BaseURL: "https://upstream.invalid/v1"}, "probe-model", toolProbeClients(t, client), true)
				if res.Status != "success" || res.StatusCode != 200 || calls != 2 {
					t.Fatalf("result=%+v calls=%d", res, calls)
				}
				if elapsed := time.Since(start); elapsed != 2*toolProbeTailWaitTimeout {
					t.Fatalf("missing [DONE] unexpected tail wait: %v", elapsed)
				}
			})
		})
	}
}

func TestProviderToolProbeStreamDoneBeatsReadAheadLimitAndDecompressesGzip(t *testing.T) {
	var calls atomic.Int32
	samplePattern := regexp.MustCompile(`"([a-f0-9]{24})"`)
	trailingPadding := strings.Repeat(": pad\n\n", maxToolProbeResponseBytes/len(": pad\n\n")+16)
	writeGzip := func(w http.ResponseWriter, body string) {
		var buf bytes.Buffer
		gz := gzip.NewWriter(&buf)
		_, _ = io.WriteString(gz, body)
		_ = gz.Close()
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Content-Encoding", "gzip")
		_, _ = w.Write(buf.Bytes())
	}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		if calls.Add(1) == 1 {
			writeGzip(w, toolProbeChatStreamCall+"data: [DONE]\n\n"+trailingPadding)
			return
		}
		match := samplePattern.FindSubmatch(raw)
		if len(match) != 2 {
			t.Errorf("missing sample in %s", raw)
			return
		}
		writeGzip(w, fmt.Sprintf("data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":%q},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n", match[1])+trailingPadding)
	}))
	defer upstream.Close()

	res := TestProviderToolsWithStream(t.Context(), model.Provider{Protocol: model.ProtocolOpenAIChatCompletions, BaseURL: upstream.URL + "/v1"}, "probe-model", toolProbeClients(t, upstream.Client()), true)
	if res.Status != "success" || res.StatusCode != 200 || calls.Load() != 2 {
		t.Fatalf("result=%+v calls=%d", res, calls.Load())
	}
}
