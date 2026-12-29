package proxy

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/byok"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func TestBYOKStripProtectsStoreIncludeAndWordBoundaries(t *testing.T) {
	t.Run("never strips store or include", func(t *testing.T) {
		body := []byte(`{"model":"gpt-5.4","store":false,"include":["reasoning.encrypted_content"],"input":"hi"}`)
		for _, errMsg := range []string{
			`{"error":{"message":"Unsupported parameter: cannot restore store state","type":"invalid_request_error"}}`,
			`{"error":{"message":"Unknown parameter: store","type":"invalid_request_error"}}`,
			`{"error":{"message":"Unsupported field: request must include include","type":"invalid_request_error"}}`,
		} {
			rewritten, stripped, _ := tryStripUnsupportedBYOKParams(body, []byte(errMsg))
			if len(stripped) != 0 || rewritten != nil {
				t.Fatalf("err=%s unexpectedly stripped %v", errMsg, stripped)
			}
		}
	})

	t.Run("ignores generic invalid_request_error without unsupported param hint", func(t *testing.T) {
		body := []byte(`{"model":"m1","temperature":3.5,"top_p":0.9,"messages":[]}`)
		errSnippet := []byte(`{"error":{"message":"temperature must be between 0 and 2","type":"invalid_request_error"}}`)
		rewritten, stripped, _ := tryStripUnsupportedBYOKParams(body, errSnippet)
		if len(stripped) != 0 || rewritten != nil {
			t.Fatalf("generic invalid_request_error should not strip params, got %v", stripped)
		}
	})

	t.Run("enforces identifier boundaries", func(t *testing.T) {
		body := []byte(`{"model":"m1","reasoning":{"effort":"high"},"reasoning_effort":"high","top_p":0.9}`)

		// reasoning_tokens 不能误伤 reasoning 或 reasoning_effort
		if rewritten, stripped, _ := tryStripUnsupportedBYOKParams(body,
			[]byte(`{"error":{"message":"Unsupported parameter: reasoning_tokens"}}`)); len(stripped) != 0 || rewritten != nil {
			t.Fatalf("reasoning_tokens should not match reasoning/reasoning_effort, got %v", stripped)
		}

		// reasoning_effort 精确命中 reasoning_effort，不误伤 reasoning
		rewritten, stripped, _ := tryStripUnsupportedBYOKParams(body,
			[]byte(`{"error":{"message":"Unrecognized request argument supplied: reasoning_effort"}}`))
		if len(stripped) != 1 || stripped[0] != "reasoning_effort" {
			t.Fatalf("stripped = %v, want [reasoning_effort]", stripped)
		}
		var doc jsonwire.Object
		if err := json.Unmarshal(rewritten, &doc); err != nil {
			t.Fatal(err)
		}
		if _, hasEffort := doc["reasoning_effort"]; hasEffort {
			t.Fatalf("reasoning_effort not stripped: %s", rewritten)
		}
		if _, hasReasoning := doc["reasoning"]; !hasReasoning {
			t.Fatalf("reasoning unexpectedly stripped: %s", rewritten)
		}

		// 前段为非独立词 reasoning_tokens、后段为独立词 reasoning.effort（点号为合法边界）时可命中 reasoning
		rewritten2, stripped2, _ := tryStripUnsupportedBYOKParams(body,
			[]byte(`{"error":{"message":"reasoning_tokens limit; additional properties not allowed: reasoning.effort and top_p"}}`))
		if len(stripped2) != 2 || !strings.Contains(strings.Join(stripped2, ","), "reasoning") || !strings.Contains(strings.Join(stripped2, ","), "top_p") {
			t.Fatalf("stripped2 = %v, want [reasoning top_p]", stripped2)
		}
		if strings.Contains(string(rewritten2), `"reasoning":`) || strings.Contains(string(rewritten2), `"top_p"`) {
			t.Fatalf("unexpected remaining params: %s", rewritten2)
		}
		if !strings.Contains(string(rewritten2), `"reasoning_effort"`) {
			t.Fatalf("reasoning_effort should remain untouched: %s", rewritten2)
		}
	})
}

func TestBYOKStripReasoningNoneDoesNotPoisonHigherEfforts(t *testing.T) {
	provider := model.Provider{ID: "p1"}
	t.Run("reasoning_effort none scoped cache preserves high effort", func(t *testing.T) {
		s := &Server{}
		noneBody := []byte(`{"model":"gpt-5","reasoning_effort":"none","messages":[]}`)
		errSnippet := []byte(`{"error":{"message":"Unsupported value: 'none' is not supported for reasoning_effort"}}`)

		rewritten, stripped, rules := tryStripUnsupportedBYOKParams(noneBody, errSnippet)
		if len(stripped) != 1 || stripped[0] != "reasoning_effort" {
			t.Fatalf("stripped = %v, want [reasoning_effort]", stripped)
		}
		if strings.Contains(string(rewritten), "reasoning_effort") {
			t.Fatalf("none body still contains reasoning_effort: %s", rewritten)
		}

		// 模拟重试成功后，下一次 none 才会命中。
		s.cacheUnsupportedBYOKParams(provider, "gpt-5", rules)
		cachedNone := s.stripCachedUnsupportedBYOKParams(provider, "gpt-5", noneBody)
		if strings.Contains(string(cachedNone), "reasoning_effort") {
			t.Fatalf("cached none should be pre-stripped: %s", cachedNone)
		}

		// 切回 low / medium / high 时不得被污染剥离
		for _, level := range []string{"low", "medium", "high"} {
			body := []byte(`{"model":"gpt-5","reasoning_effort":"` + level + `","messages":[]}`)
			after := s.stripCachedUnsupportedBYOKParams(provider, "gpt-5", body)
			if !strings.Contains(string(after), `"reasoning_effort":"`+level+`"`) {
				t.Fatalf("level=%s was poisoned by :none cache: %s", level, after)
			}
		}

		highBody := []byte(`{"model":"gpt-5","reasoning_effort":"high","messages":[]}`)
		_, _, highRules := tryStripUnsupportedBYOKParams(highBody, []byte(`{"error":{"code":"unsupported_value","param":"reasoning_effort"}}`))
		s.cacheUnsupportedBYOKParams(provider, "gpt-5", highRules)
		for _, body := range [][]byte{noneBody, highBody} {
			if after := s.stripCachedUnsupportedBYOKParams(provider, "gpt-5", body); strings.Contains(string(after), "reasoning_effort") {
				t.Fatalf("cache missed rejected effort: %s", body)
			}
		}
		mediumBody := []byte(`{"reasoning_effort":"medium"}`)
		if after := s.stripCachedUnsupportedBYOKParams(provider, "gpt-5", mediumBody); !bytes.Equal(after, mediumBody) {
			t.Fatalf("multiple rejected values disabled the field: %s", after)
		}

		// 只有明确的未知字段错误，才能对所有档位生效。
		_, strippedHigh, rules := tryStripUnsupportedBYOKParams(highBody,
			[]byte(`{"error":{"message":"Unknown parameter: reasoning_effort"}}`))
		if len(strippedHigh) != 1 || strippedHigh[0] != "reasoning_effort" {
			t.Fatalf("strippedHigh = %v, want [reasoning_effort]", strippedHigh)
		}
		s.cacheUnsupportedBYOKParams(provider, "gpt-5", rules)
		for _, body := range [][]byte{highBody, mediumBody} {
			if after := s.stripCachedUnsupportedBYOKParams(provider, "gpt-5", body); strings.Contains(string(after), "reasoning_effort") {
				t.Fatalf("unconditional cache should pre-strip %s: %s", body, after)
			}
		}
	})

	t.Run("responses reasoning object effort none preserves high effort", func(t *testing.T) {
		s := &Server{}
		noneBody := []byte(`{"model":"gpt-5","reasoning":{"effort":"none","summary":"auto"},"input":"hi"}`)
		errSnippet := []byte(`{"error":{"message":"Unsupported value: 'none' is not supported for reasoning.effort"}}`)

		rewritten, stripped, rules := tryStripUnsupportedBYOKParams(noneBody, errSnippet)
		if len(stripped) != 1 || stripped[0] != "reasoning.effort" || !strings.Contains(string(rewritten), `"reasoning":{"summary":"auto"}`) {
			t.Fatalf("unexpected strip result: stripped=%v body=%s", stripped, rewritten)
		}

		// 重试成功，下一次 effort=none 时预剥离。
		s.cacheUnsupportedBYOKParams(provider, "gpt-5", rules)
		if afterNone := s.stripCachedUnsupportedBYOKParams(provider, "gpt-5", noneBody); !bytes.Equal(afterNone, rewritten) {
			t.Fatalf("cached reasoning:none should pre-strip none: %s", afterNone)
		}

		// 切回 effort=high 时保留 reasoning
		highBody := []byte(`{"model":"gpt-5","reasoning":{"effort":"high","summary":"auto"},"input":"hi"}`)
		if afterHigh := s.stripCachedUnsupportedBYOKParams(provider, "gpt-5", highBody); !strings.Contains(string(afterHigh), `"effort":"high"`) {
			t.Fatalf("reasoning high was poisoned by :none cache: %s", afterHigh)
		}
	})
}

func TestBYOKStripOnlyExplicitlyRejectedParams(t *testing.T) {
	body := []byte(`{"temperature":0.5,"top_p":0.9,"reasoning_effort":"high","reasoning":{"effort":"high"},"store":false,"include":["reasoning.encrypted_content"]}`)
	for _, tc := range []struct{ snippet, want string }{
		{`{"error":{"param":"temperature","code":"unsupported_parameter","message":"Use top_p instead of temperature"}}`, "temperature"},
		{`{"error":{"message":"Unknown parameter: 'top_p'. Try temperature instead."},"input":{"reasoning_effort":"high"}}`, "top_p"},
		{`{"detail":[{"type":"extra_forbidden","loc":["body","temperature"],"input":{"top_p":1}}]}`, "temperature"},
		{"`reasoning_effort` is not supported by this model. Use reasoning instead", "reasoning_effort"},
		{`{"error":{"message":"Unsupported parameter: 'temperature' is not supported for this model. Try top_p."}}`, "temperature"},
		{`{"error":{"message":"This model does not support the parameter 'top_p'. Use temperature instead."}}`, "top_p"},
		{`{"error":{"message":"temperature is not supported when top_p is specified"}}`, ""},
		{`{"error":{"message":"Unknown parameter: reasoning[0].effort"}}`, ""},
		{`{"error":{"message":"Unknown parameter: top_p","param":"temperature"}}`, ""},
		{`{"error":{"message":"Unsupported parameter","param":"temperature"}}`, "temperature"},
		{`{"error":{"message":"Unsupported value: 'top_p'"}}`, ""},
		{`{"error":{"message":"Unsupported value: 'temperature' is not supported with this model"}}`, ""},
		{`{"error":{"message":"Additional properties are not allowed ('temperature' was unexpected)"}}`, "temperature"},
		{`{"error":{"message":"This model does not support temperature with top_p"}}`, ""},
		{`{"error":{"message":"Unsupported parameter: temperature is not supported when top_p is specified"}}`, ""},
		{`{"error":{"code":"unknown_parameter","param":"store","message":"Unknown parameter: top_p"}}`, ""},
		{`{"error":{"code":"unsupported_value","param":"include","message":"reasoning is not supported"}}`, ""},
		{`{"error":{"code":"unsupported_parameter","param":"reasoning.summary","message":"reasoning is not supported"}}`, ""},
		{`{"error":{"message":"Unknown model. Sent temperature and top_p"}}`, ""},
		{`{"error":{"param":"temperature","message":"Unsupported request with temperature and top_p"}}`, ""},
		{`{"error":{"message":"Unknown parameter: temperature",`, ""},
	} {
		got, keys, rules := tryStripUnsupportedBYOKParams(body, []byte(tc.snippet))
		if tc.want == "" {
			if got != nil || len(keys) != 0 || len(rules) != 0 {
				t.Errorf("%s unexpectedly stripped %v", tc.snippet, keys)
			}
			continue
		}
		var expected map[string]json.RawMessage
		if err := json.Unmarshal(body, &expected); err != nil {
			t.Fatal(err)
		}
		delete(expected, tc.want)
		want, _ := json.Marshal(expected)
		if !bytes.Equal(got, want) || len(keys) != 1 || keys[0] != tc.want {
			t.Errorf("%s stripped %v, got %s, want %s", tc.snippet, keys, got, want)
		}
	}
}

func TestBYOKStripValueDoesNotDisableField(t *testing.T) {
	provider := model.Provider{ID: "p"}
	for _, tc := range []struct{ snippet, rejected, valid string }{
		{`{"error":{"code":"unsupported_value","param":"reasoning_effort"}}`, `{"reasoning_effort":"high"}`, `{"reasoning_effort":"medium"}`},
		{`{"error":{"type":"unsupported_value","param":"reasoning_effort"}}`, `{"reasoning_effort":"xhigh"}`, `{"reasoning_effort":"low"}`},
		{`{"error":{"code":"unsupported_parameter","param":"reasoning_effort","message":"Unsupported value: 'high'"}}`, `{"reasoning_effort":"high"}`, `{"reasoning_effort":"low"}`},
		{`{"error":{"param":"reasoning_effort","message":"Unsupported value: 'xhigh'"}}`, `{"reasoning_effort":"xhigh"}`, `{"reasoning_effort":"high"}`},
		{`Unsupported value: 'temperature' does not support 0.5 with this model`, `{"temperature":0.5}`, `{"temperature":1}`},
	} {
		s := &Server{}
		got, _, rules := tryStripUnsupportedBYOKParams([]byte(tc.rejected), []byte(tc.snippet))
		if string(got) != "{}" {
			t.Fatalf("%s did not strip %s", tc.snippet, tc.rejected)
		}
		s.cacheUnsupportedBYOKParams(provider, "m", rules)
		if after := s.stripCachedUnsupportedBYOKParams(provider, "m", []byte(tc.rejected)); string(after) != "{}" {
			t.Fatalf("cache missed %s", tc.rejected)
		}
		if after := s.stripCachedUnsupportedBYOKParams(provider, "m", []byte(tc.valid)); string(after) != tc.valid {
			t.Fatalf("cache affected %s", tc.valid)
		}
	}
}

func TestBYOKStripCacheAfterRetry(t *testing.T) {
	const rejection = `{"error":{"code":"unsupported_value","param":"reasoning.effort","message":"Unsupported value for reasoning.effort: xhigh. Try low or change temperature"}}`
	body := []byte(`{"reasoning":{"effort":"xhigh"},"temperature":0.7,"store":false}`)
	provider := model.Provider{ID: "p", Protocol: model.ProtocolOpenAIResponses, BaseURL: "https://example.invalid/v1"}
	cfg, err := store.NewConfigStore(store.NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	setProvider := func(p model.Provider) {
		t.Helper()
		if err := cfg.Update(func(c *model.AppConfig) error { c.Providers = []model.Provider{p}; return nil }); err != nil {
			t.Fatal(err)
		}
	}
	setProvider(provider)
	s := &Server{configStore: cfg}
	checkUnchanged := func(p model.Provider, in []byte) {
		t.Helper()
		if got := s.stripCachedUnsupportedBYOKParams(p, "m", in); !bytes.Equal(got, in) {
			t.Fatalf("unexpected cached strip: %s -> %s", in, got)
		}
	}
	for _, status := range []int{0, 400, 429, 500, 200} {
		original := &http.Response{StatusCode: 400, Body: io.NopCloser(strings.NewReader(rejection))}
		calls := 0
		resp, _ := s.executeBYOKWithRetries(httptest.NewRequest(http.MethodPost, "/", nil), original, body, &byok.BYOKRoute{Provider: provider}, "m", "", "", func(next []byte, _ string) (*http.Response, *byokSendError) {
			calls++
			checkUnchanged(provider, body)
			if string(next) != `{"store":false,"temperature":0.7}` {
				t.Fatalf("unexpected retry body: %s", next)
			}
			if status == 0 {
				return nil, &byokSendError{kind: upstreamErrTransport, err: io.ErrUnexpectedEOF}
			}
			return &http.Response{StatusCode: status, Body: http.NoBody}, nil
		})
		resp.Body.Close()
		if calls != 1 {
			t.Fatalf("status=%d, retries=%d", status, calls)
		}
		if status != 200 {
			checkUnchanged(provider, body)
		}
	}
	if got := s.stripCachedUnsupportedBYOKParams(provider, "m", body); string(got) != `{"store":false,"temperature":0.7}` {
		t.Fatalf("missing xhigh cache: %s", got)
	}
	checkUnchanged(provider, bytes.Replace(body, []byte("xhigh"), []byte("low"), 1))
	checkUnchanged(provider, []byte(`{"reasoning":{"summary":"auto"}}`))
	for _, changed := range []model.Provider{
		{ID: "p", Protocol: provider.Protocol, BaseURL: "https://example.invalid/v2"},
		{ID: "p", Protocol: provider.Protocol, BaseURL: provider.BaseURL, GenerateEndpoint: new("https://example.invalid/other")},
		{ID: "p", Protocol: model.ProtocolOpenAIChatCompletions, BaseURL: provider.BaseURL},
	} {
		setProvider(changed)
		checkUnchanged(changed, body)
		if got := s.stripCachedUnsupportedBYOKParams(provider, "m", body); string(got) != `{"store":false,"temperature":0.7}` {
			t.Fatalf("在途请求丢失原端点的规则: %s", got)
		}
	}

	// 切换后旧端点的重试才完成，不能覆盖新端点已确认的规则。
	current := cfg.ReadOnlySnapshot().Providers[0]
	s.cacheUnsupportedBYOKParams(current, "m", []byokParamRule{{path: "temperature"}})
	s.cacheUnsupportedBYOKParams(provider, "m", []byokParamRule{{path: "reasoning"}})
	checkUnchanged(provider, body)
	if got := s.stripCachedUnsupportedBYOKParams(current, "m", body); string(got) != `{"reasoning":{"effort":"xhigh"},"store":false}` {
		t.Fatalf("late retry replaced current endpoint cache: %s", got)
	}
}

func TestStripAnthropicCacheControlOnRejectAndCache(t *testing.T) {
	body := []byte(`{"model":"claude","system":[{"type":"text","text":"be concise","cache_control":{"type":"ephemeral"}}],"tools":[{"name":"noop","input_schema":{"type":"object"},"cache_control":{"type":"ephemeral"}}],"messages":[{"role":"user","content":[{"type":"text","text":"hi","cache_control":{"type":"ephemeral"}}]}]}`)

	for _, tc := range []struct {
		name    string
		snippet string
	}{
		{
			name:    "nested anthropic extra inputs error",
			snippet: `{"error":{"type":"invalid_request_error","message":"system.0.cache_control: Extra inputs are not permitted"}}`,
		},
		{
			name:    "pydantic detail with numeric index",
			snippet: `{"detail":[{"type":"extra_forbidden","loc":["body","messages",0,"content",0,"cache_control"]}]}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := store.NewConfigStore(store.NewAppDataPaths(t.TempDir()))
			if err != nil {
				t.Fatal(err)
			}
			provider := model.Provider{ID: "p-anth", Protocol: model.ProtocolAnthropicMessages, BaseURL: "https://example.invalid/v1"}
			if err := cfg.Update(func(c *model.AppConfig) error { c.Providers = []model.Provider{provider}; return nil }); err != nil {
				t.Fatal(err)
			}
			s := &Server{configStore: cfg}

			original := &http.Response{StatusCode: 400, Body: io.NopCloser(strings.NewReader(tc.snippet))}
			var retriedBody []byte
			resp, _ := s.executeBYOKWithRetries(httptest.NewRequest(http.MethodPost, "/", nil), original, body, &byok.BYOKRoute{Provider: provider}, "claude", "", "", func(next []byte, _ string) (*http.Response, *byokSendError) {
				retriedBody = next
				return &http.Response{StatusCode: 200, Body: http.NoBody}, nil
			})
			resp.Body.Close()

			if len(retriedBody) == 0 || strings.Contains(string(retriedBody), "cache_control") || !strings.Contains(string(retriedBody), `"system":"be concise"`) {
				t.Fatalf("retry body did not strip cache_control cleanly: %s", retriedBody)
			}
			cached := s.stripCachedUnsupportedBYOKParams(provider, "claude", body)
			if strings.Contains(string(cached), "cache_control") || !strings.Contains(string(cached), `"system":"be concise"`) {
				t.Fatalf("cached strip did not apply to subsequent request: %s", cached)
			}
		})
	}
}

func BenchmarkBYOKTransform(b *testing.B) {
	media := strings.Repeat("x", 64<<10)
	chat := []byte(`{"model":"old","messages":[{"role":"user","content":"` + media + `"}]}`)
	gemini := []byte(`{"model":"old","request":{"contents":[{"parts":[{"inlineData":{"data":"` + media + `"}}]}]}}`)
	b.Run("model", func(b *testing.B) {
		for b.Loop() {
			if !bytes.Contains(rewritePassthroughFields(chat, "new", ""), []byte(`"new"`)) {
				b.Fatal("模型未改写")
			}
		}
	})
	b.Run("unwrap", func(b *testing.B) {
		for b.Loop() {
			if !bytes.HasPrefix(unwrapGeminiRequestBody(gemini), []byte(`{"contents":`)) {
				b.Fatal("请求未解包")
			}
		}
	})
	b.Run("stream", func(b *testing.B) {
		wire := strings.Repeat(`data: {"candidates":[{"content":{"parts":[{"text":"one reply segment"}]}}]}`+"\n\n", 96) + "data: [DONE]\n\n"
		for b.Loop() {
			r := newCloudCodeSSEWrapReader(strings.NewReader(wire))
			if n, err := io.Copy(io.Discard, r); err != nil || n <= int64(len(wire)) || !r.SawDoneMarker() {
				b.Fatalf("SSE 包装失败: %d %v", n, err)
			}
		}
	})
}

func TestBYOKTransformsPreserveJSONFieldsAndSSEBoundaries(t *testing.T) {
	const input = `{"model":"old","m\u006fdel":null,"tools":[1],"contents":[2],"request":{"tools":null,"id":9007199254740993}}`
	body := []byte(input)
	modelBody := rewritePassthroughFields(body, "new", "")
	if bytes.Count(modelBody, []byte(`"model"`)) != 1 || !bytes.Contains(modelBody, []byte(`"model":"new"`)) {
		t.Fatalf("重名或转义的模型字段未正确替换: %s", modelBody)
	}
	if out := unwrapGeminiRequestBody(body); string(out) != `{"contents":[2],"id":9007199254740993,"tools":null}` || string(body) != input {
		t.Fatalf("内层 null、大整数或原请求被覆盖: %s", out)
	}
	for _, raw := range []string{`{"model":"m"}extra`, `[]`, `null`} {
		if string(rewritePassthroughFields([]byte(raw), "x", "")) != raw || string(unwrapGeminiRequestBody([]byte(raw))) != raw {
			t.Fatal("非对象或无效 JSON 被改写")
		}
	}
	const wrapped = `data: {"response":{"x":1},"traceId":"","metadata":{}}`
	for _, tc := range []struct {
		input, output string
		done          bool
	}{
		{"event: item\r\ndata: {\r\ndata: \"x\":1}\r\n\r\ndata: [DONE]", "event: item\n" + wrapped + "\n\n", true},
		{"data: \n\nevent: item\ndata: {\"x\":1}\n", "event: item\n" + wrapped, false},
		{"data: [DONE]\n\ndata: {\"error\":null}\n\n", "data: {\"error\":null}\n\n", true},
		{"event: error\ndata: {\"response\":null}", "event: error\ndata: {\"response\":null}", false},
	} {
		r := newCloudCodeSSEWrapReader(iotest.OneByteReader(strings.NewReader(tc.input)))
		out, err := io.ReadAll(r)
		if err != nil || string(out) != tc.output || r.SawDoneMarker() != tc.done {
			t.Fatalf("SSE 边界或结束标记错误: %v %q", err, out)
		}
	}
	r := newCloudCodeSSEWrapReader(io.MultiReader(strings.NewReader("data: {\"x\":1}\n\n"), iotest.ErrReader(io.ErrUnexpectedEOF)))
	if out, err := io.ReadAll(r); err != io.ErrUnexpectedEOF || string(out) != wrapped+"\n\n" {
		t.Fatalf("已完成帧或读取错误丢失: %q %v", out, err)
	}
}
