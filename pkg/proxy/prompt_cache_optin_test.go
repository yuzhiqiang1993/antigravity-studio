package proxy_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestBYOKPromptCacheKeyOptIn(t *testing.T) {
	for _, protocol := range []string{model.ProtocolOpenAIChatCompletions, model.ProtocolOpenAIResponses} {
		for _, enabled := range []bool{false, true} {
			for _, converted := range []bool{false, true} {
				name := protocol
				if enabled {
					name += "/enabled"
				} else {
					name += "/default"
				}
				if converted {
					name += "/converted"
				} else {
					name += "/passthrough"
				}
				t.Run(name, func(t *testing.T) {
					seen := make(chan jsonwire.Object, 4)
					upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
						var data jsonwire.Object
						if err := json.NewDecoder(r.Body).Decode(&data); err != nil {
							t.Error(err)
						}
						seen <- data
						w.Header().Set("Content-Type", "application/json")
						if protocol == model.ProtocolOpenAIResponses {
							io.WriteString(w, `{"status":"completed","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"ok"}]}]}`)
						} else {
							io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`)
						}
					}))
					defer upstream.Close()
					cfg, _, _, server := newSandboxServer(t)
					configureProvider(t, cfg, protocol, upstream.URL, "upstream-model")
					if err := cfg.Update(func(c *model.AppConfig) error { c.Providers[0].SendPromptCacheKey = enabled; return nil }); err != nil {
						t.Fatal(err)
					}
					port := startProxy(t, server)
					path, payload := "/v1/chat/completions", `{"model":"studio-custom-model","messages":[{"role":"system","content":"stable system"},{"role":"user","content":"hi"}],"max_tokens":42}`
					if protocol == model.ProtocolOpenAIResponses {
						path = "/v1/responses"
						payload = `{"model":"studio-custom-model","instructions":"stable system","input":"hi","max_output_tokens":42}`
					}
					if converted {
						path = "/v1internal:generateContent"
						payload = `{"model":"studio-custom-model","request":{"systemInstruction":{"parts":[{"text":"stable system"}]},"contents":[{"role":"user","parts":[{"text":"hi"}]}],"generationConfig":{"maxOutputTokens":42},"tools":[{"functionDeclarations":[{"name":"allowed","parameters":{"type":"OBJECT"}},{"name":"hidden","parameters":{"type":"OBJECT"}}]}],"toolConfig":{"functionCallingConfig":{"mode":"ANY","allowedFunctionNames":["allowed"]}}}}`
					}
					var keys []string
					for _, session := range []string{"private-session-a", "private-session-a", "private-session-b"} {
						resp, body := requestJSON(t, http.MethodPost, proxyURL(port, path), payload, map[string]string{"X-Antigravity-Session-Id": session})
						if resp.StatusCode != http.StatusOK {
							t.Fatalf("status=%d body=%s", resp.StatusCode, body)
						}
						data := <-seen
						key := data.Text("prompt_cache_key")
						if (key != "") != enabled || strings.Contains(key, session) {
							t.Fatalf("enabled=%t key=%q", enabled, key)
						}
						keys = append(keys, key)
						if data.Present("include") || data.Present("max_completion_tokens") {
							t.Fatal("cache-key opt-in changed other capabilities")
						}
						if protocol == model.ProtocolOpenAIChatCompletions && !data.Present("max_tokens") {
							t.Fatal("chat lost max_tokens")
						}
						if converted {
							var tools []jsonwire.Object
							if err := json.Unmarshal(data["tools"], &tools); err != nil || len(tools) != 1 {
								t.Fatalf("tools=%s, err=%v", data["tools"], err)
							}
							if protocol == model.ProtocolOpenAIResponses && data.Text("instructions") != "stable system" {
								t.Fatal("system prompt role changed")
							}
							if protocol == model.ProtocolOpenAIResponses && data.Text("tool_choice") != "required" {
								t.Fatal("tool restriction changed")
							}
						}
					}
					if enabled && (keys[0] != keys[1] || keys[0] == keys[2]) {
						t.Fatalf("unstable session keys: %v", keys)
					}
					if !converted {
						payload = strings.TrimSuffix(payload, "}") + `,"prompt_cache_key":"caller-key"}`
						resp, body := requestJSON(t, http.MethodPost, proxyURL(port, path), payload, map[string]string{"X-Antigravity-Session-Id": "session"})
						if resp.StatusCode != http.StatusOK {
							t.Fatalf("status=%d body=%s", resp.StatusCode, body)
						}
						if data := <-seen; data.Text("prompt_cache_key") != "caller-key" {
							t.Fatal("caller cache key replaced")
						}
					}
				})
			}
		}
	}
}

func TestBYOKPromptCacheKeyUnsupportedFallback(t *testing.T) {
	var calls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var data jsonwire.Object
		if err := json.NewDecoder(r.Body).Decode(&data); err != nil {
			t.Error(err)
		}
		w.Header().Set("Content-Type", "application/json")
		if data.Present("prompt_cache_key") {
			w.WriteHeader(http.StatusBadRequest)
			io.WriteString(w, `{"error":{"code":"unsupported_parameter","param":"prompt_cache_key","message":"Unknown parameter: prompt_cache_key"}}`)
			return
		}
		io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}]}`)
	}))
	defer upstream.Close()
	cfg, _, logs, server := newSandboxServer(t)
	configureProvider(t, cfg, model.ProtocolOpenAIChatCompletions, upstream.URL, "upstream-model")
	if err := cfg.Update(func(c *model.AppConfig) error { c.Providers[0].SendPromptCacheKey = true; return nil }); err != nil {
		t.Fatal(err)
	}
	port := startProxy(t, server)
	for i := range 2 {
		resp, body := requestJSON(t, http.MethodPost, proxyURL(port, "/v1/chat/completions"), `{"model":"studio-custom-model","messages":[{"role":"user","content":"hi"}]}`, map[string]string{"X-Antigravity-Session-Id": "private-session"})
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("status=%d body=%s", resp.StatusCode, body)
		}
		if got := calls.Load(); got != int32(i+2) {
			t.Fatalf("upstream calls=%d, want=%d", got, i+2)
		}
	}

	entry := waitActivity(t, logs, func(l model.ActivityLog) bool { return l.RetryCount == 1 && l.StatusCode == http.StatusOK })
	var meta struct {
		Trace model.ActivityTrace `json:"request_trace"`
	}
	if entry.ExtraMetadataJSON == nil || json.Unmarshal([]byte(*entry.ExtraMetadataJSON), &meta) != nil || len(meta.Trace.Attempts) != 2 {
		t.Fatalf("missing retry trace: %+v", meta.Trace)
	}
	steps := meta.Trace.Attempts
	if steps[0].Status != 400 || steps[0].Retry != "" || steps[1].Status != 200 || steps[1].Retry != "unsupported_parameters" || meta.Trace.SelectionMs != nil {
		t.Fatalf("wrong BYOK sequence: %+v", steps)
	}
	raw, _ := json.Marshal(meta.Trace)
	for _, private := range []string{"test-key", upstream.URL, "private-session", "prompt_cache_key"} {
		if strings.Contains(string(raw), private) {
			t.Fatal("private information in trace")
		}
	}
}
