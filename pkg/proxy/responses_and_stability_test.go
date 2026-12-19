package proxy_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/codec"
)

func TestResponsesRequestFieldsAndOfficialOpenAIStability(t *testing.T) {
	var captured []jsonwire.Object
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body jsonwire.Object
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode upstream request: %v", err)
		}
		captured = append(captured, body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"resp_1","model":"gpt-5.4","status":"completed","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"ok"}]}]}`)
	}))
	defer upstream.Close()

	cfgStore, _, _, server := newSandboxServer(t)
	configureProvider(t, cfgStore, model.ProtocolOpenAIResponses, upstream.URL, "gpt-5.4")
	if err := cfgStore.Update(func(cfg *model.AppConfig) error {
		level := model.ReasoningLevelHigh
		cfg.ModelRouteVariants[0].ReasoningProfile = &model.ReasoningProfile{Level: &level}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	port := startProxy(t, server)

	reqBody := `{
		"model":"studio-custom-model",
		"session_id":"resp-req-check",
		"request":{
			"systemInstruction":{"parts":[{"text":"stable sys"}]},
			"contents":[
				{"role":"user","parts":[{"text":"run"}]},
				{"role":"model","parts":[{"functionCall":{"name":"tool_a","args":{"x":1}}}]},
				{"role":"user","parts":[{"functionResponse":{"name":"tool_a","response":{"ok":true}}}]}
			],
			"tools":[{"functionDeclarations":[{"name":"tool_a","parameters":{"type":"OBJECT"}},{"name":"tool_b","parameters":{"type":"OBJECT"}}]}],
			"toolConfig":{"functionCallingConfig":{"mode":"ANY","allowedFunctionNames":["tool_a"]}}
		}
	}`
	resp, raw := requestJSON(t, http.MethodPost, proxyURL(port, "/v1internal:generateContent"), reqBody, nil)
	if resp.StatusCode != http.StatusOK || len(captured) != 1 {
		t.Fatalf("status=%d body=%s", resp.StatusCode, raw)
	}
	got := captured[0]
	if string(got["store"]) != "false" {
		t.Fatalf("expected store=false, got %v", got["store"])
	}
	if got.Text("instructions") != "stable sys" {
		t.Fatalf("compatible gateway instructions = %v", got["instructions"])
	}
	if string(got["parallel_tool_calls"]) != "false" {
		t.Fatalf("expected parallel_tool_calls=false when host stripped tool IDs, got %v", got["parallel_tool_calls"])
	}
	reasoning := objectField(t, got["reasoning"], "reasoning")
	if reasoning.Text("effort") != "high" {
		t.Fatalf("expected reasoning.effort=high, got %+v", reasoning)
	}
	input := arrayField(t, got["input"], "input")
	first := objectField(t, input[0], "input[0]")
	if first.Text("role") != "user" {
		t.Fatalf("compatible gateway input[0] = %+v", first)
	}
	tools := arrayField(t, got["tools"], "tools")
	if len(tools) != 1 || got.Text("tool_choice") != "required" ||
		objectField(t, tools[0], "tool[0]").Text("name") != "tool_a" || string(objectField(t, tools[0], "tool[0]")["strict"]) != "false" {
		t.Fatalf("兼容端点只能收到本轮白名单内的声明: %+v", tools)
	}

	// 官方 OpenAI 直连模式应保留完整 tools 超集并通过 tool_choice.allowed_tools 限定子集
	officialRaw, err := codec.BuildOpenAIResponsesRequestBody(&codec.NeutralRequest{
		SystemPrompt:        "dev sys",
		OfficialOpenAI:      true,
		PreferDeveloperRole: true,
		PromptCacheKey:      "k1",
		Tools: []codec.NeutralToolDefinition{
			{Name: "tool_a", Parameters: jsonwire.Object{"type": jsonwire.Scalar("object")}},
			{Name: "tool_b", Parameters: jsonwire.Object{"type": jsonwire.Scalar("object")}},
		},
		ToolChoice: &codec.NeutralToolChoice{Mode: codec.NeutralToolChoiceRequired, AllowedNames: []string{"tool_a"}},
		Messages:   []codec.NeutralMessage{{Role: codec.NeutralRoleUser, Contents: []codec.NeutralContent{{Kind: codec.NeutralContentText, Text: "go"}}}},
	}, &codec.ResolvedExecution{TargetUpstreamModelID: "gpt-5.4"}, nil)
	if err != nil {
		t.Fatalf("BuildOpenAIResponsesRequestBody(official): %v", err)
	}
	var officialGot jsonwire.Object
	if err := json.Unmarshal(officialRaw, &officialGot); err != nil {
		t.Fatal(err)
	}
	if officialGot.Text("prompt_cache_key") != "k1" {
		t.Fatalf("expected prompt_cache_key=k1, got %v", officialGot["prompt_cache_key"])
	}
	inc := arrayField(t, officialGot["include"], "include")
	if len(inc) != 1 || string(inc[0]) != `"reasoning.encrypted_content"` {
		t.Fatalf("expected include=[reasoning.encrypted_content], got %+v", inc)
	}
	offInput := arrayField(t, officialGot["input"], "official input")
	offSystem := objectField(t, offInput[0], "official input[0]")
	if officialGot.Present("instructions") || offSystem.Text("role") != "developer" || offSystem.Text("content") != "dev sys" {
		t.Fatalf("official gateway system prompt = %+v", officialGot)
	}
	offTools := arrayField(t, officialGot["tools"], "official tools")
	if len(offTools) != 2 {
		t.Fatalf("expected full tool superset in official request, got %+v", offTools)
	}
	tc := objectField(t, officialGot["tool_choice"], "tool_choice")
	if tc.Text("type") != "allowed_tools" || tc.Text("mode") != "required" {
		t.Fatalf("expected allowed_tools required, got %+v", tc)
	}
	tcTools := arrayField(t, tc["tools"], "tool_choice.tools")
	if len(tcTools) != 1 || objectField(t, tcTools[0], "tcTool").Text("name") != "tool_a" {
		t.Fatalf("expected tool_choice.tools=[tool_a], got %+v", tcTools)
	}
}

func TestResponsesEncryptedReasoningReplayAndScopeIsolation(t *testing.T) {
	var round atomic.Int32
	var seenBodies []string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		seenBodies = append(seenBodies, string(raw))
		n := round.Add(1)
		w.Header().Set("Content-Type", "text/event-stream")
		if n == 1 || n == 2 {
			ciphertext := "enc-secret-blob-123"
			if n == 2 {
				ciphertext = "aux-only"
			}
			_, _ = io.WriteString(w, strings.Join([]string{
				`event: response.created`,
				`data: {"type":"response.created","response":{"id":"resp_enc_1","model":"gpt-5.4"}}`,
				``,
				`event: response.output_item.done`,
				`data: {"type":"response.output_item.done","output_index":0,"item":{"id":"rs_1","type":"reasoning","encrypted_content":"` + ciphertext + `","summary":[]}}`,
				``,
				`event: response.output_item.added`,
				`data: {"type":"response.output_item.added","item":{"id":"fc_1","type":"function_call","call_id":"call_enc_1","name":"lookup","arguments":""}}`,
				``,
				`event: response.function_call_arguments.done`,
				`data: {"type":"response.function_call_arguments.done","item_id":"fc_1","arguments":"{\"q\":\"abc\"}"}`,
				``,
				`event: response.output_item.done`,
				`data: {"type":"response.output_item.done","item":{"id":"fc_1","type":"function_call","call_id":"call_enc_1","name":"lookup","arguments":"{\"q\":\"abc\"}"}}`,
				``,
				`event: response.completed`,
				`data: {"type":"response.completed","response":{"id":"resp_enc_1","model":"gpt-5.4","status":"completed"}}`,
				``,
			}, "\n")+"\n")
			return
		}
		_, _ = io.WriteString(w, strings.Join([]string{
			`event: response.output_text.delta`,
			`data: {"type":"response.output_text.delta","delta":"done"}`,
			``,
			`event: response.completed`,
			`data: {"type":"response.completed","response":{"id":"resp_enc_2","model":"gpt-5.4","status":"completed"}}`,
			``,
		}, "\n")+"\n")
	}))
	defer upstream.Close()

	cfgStore, _, _, server := newSandboxServer(t)
	configureProvider(t, cfgStore, model.ProtocolOpenAIResponses, upstream.URL, "gpt-5.4")
	port := startProxy(t, server)

	step1Body := `{
		"model":"studio-custom-model",
		"session_id":"enc-replay-sess",
		"request":{
			"contents":[{"role":"user","parts":[{"text":"find abc"}]}],
			"tools":[{"functionDeclarations":[{"name":"lookup","parameters":{"type":"object"}}]}]
		}
	}`
	resp1, raw1 := requestJSON(t, http.MethodPost, proxyURL(port, "/v1internal:streamGenerateContent"), step1Body, nil)
	if resp1.StatusCode != http.StatusOK || !strings.Contains(string(raw1), `"responseId":"resp_enc_1"`) {
		t.Fatalf("step 1 failed: status=%d body=%s", resp1.StatusCode, raw1)
	}
	if strings.Contains(string(raw1), "enc-secret-blob-123") {
		t.Fatalf("encrypted_content leaked to Gemini client: %s", raw1)
	}

	step2Body := `{
		"model":"studio-custom-model",
		"session_id":"enc-replay-sess",
		"request":{
			"contents":[
				{"role":"user","parts":[{"text":"find abc"}]},
				{"role":"model","parts":[{"functionCall":{"id":"call_enc_1","name":"lookup","args":{"q":"abc"}}}]},
				{"role":"user","parts":[{"functionResponse":{"id":"call_enc_1","name":"lookup","response":{"ok":true}}}]}
			],
			"tools":[{"functionDeclarations":[{"name":"lookup","parameters":{"type":"object"}}]}]
		}
	}`
	aux, _ := requestJSON(t, http.MethodPost, proxyURL(port, "/v1internal:streamGenerateContent"), step2Body, map[string]string{"X-Studio-Request-Purpose": "prompt_optimize"})
	if aux.StatusCode != http.StatusOK || len(seenBodies) != 2 || strings.Contains(seenBodies[1], "enc-secret-blob-123") {
		t.Fatal("辅助请求读到了主会话的推理状态")
	}
	resp2, raw2 := requestJSON(t, http.MethodPost, proxyURL(port, "/v1internal:streamGenerateContent"), step2Body, nil)
	if resp2.StatusCode != http.StatusOK || !strings.Contains(string(raw2), "done") {
		t.Fatalf("step 2 failed: status=%d body=%s", resp2.StatusCode, raw2)
	}
	if len(seenBodies) != 3 || strings.Contains(seenBodies[2], "aux-only") || !strings.Contains(seenBodies[2], `"encrypted_content":"enc-secret-blob-123"`) {
		t.Fatalf("expected encrypted reasoning replayed on turn 2, got: %+v", seenBodies)
	}

	// 客户端仅微调 temperature / maxOutputTokens 时，不应清空同一会话的加密推理缓存。
	step2TunedBody := strings.Replace(step2Body, `"tools":`, `"generationConfig":{"temperature":0.25,"maxOutputTokens":2048},"tools":`, 1)
	respTuned, rawTuned := requestJSON(t, http.MethodPost, proxyURL(port, "/v1internal:streamGenerateContent"), step2TunedBody, nil)
	if respTuned.StatusCode != http.StatusOK || !strings.Contains(string(rawTuned), "done") {
		t.Fatalf("step 2 tuned failed: status=%d body=%s", respTuned.StatusCode, rawTuned)
	}
	if len(seenBodies) != 4 || !strings.Contains(seenBodies[3], `"encrypted_content":"enc-secret-blob-123"`) {
		t.Fatalf("temperature/maxTokens tweak busted encrypted reasoning replay: %+v", seenBodies)
	}

	configureProvider(t, cfgStore, model.ProtocolOpenAIResponses, upstream.URL, "gpt-5.5-other")
	resp3, _ := requestJSON(t, http.MethodPost, proxyURL(port, "/v1internal:streamGenerateContent"), step2Body, nil)
	if resp3.StatusCode != http.StatusOK {
		t.Fatalf("step 3 failed: status=%d", resp3.StatusCode)
	}
	if len(seenBodies) != 5 || strings.Contains(seenBodies[4], "enc-secret-blob-123") {
		t.Fatalf("encrypted reasoning leaked across scope change: %+v", seenBodies)
	}
	configureProvider(t, cfgStore, model.ProtocolOpenAIResponses, upstream.URL, "gpt-5.4")
	resp4, _ := requestJSON(t, http.MethodPost, proxyURL(port, "/v1internal:streamGenerateContent"), step2Body, nil)
	if resp4.StatusCode != http.StatusOK || len(seenBodies) != 6 || strings.Contains(seenBodies[5], "enc-secret-blob-123") {
		t.Fatal("切回原模型后恢复了已失效的推理状态")
	}
}

func TestBYOKReplayBoundToGenerationEndpointAndIdentity(t *testing.T) {
	const first = `{"model":"studio-custom-model","session_id":"same","request":{"contents":[{"role":"user","parts":[{"text":"start"}]}],"tools":[{"functionDeclarations":[{"name":"lookup"},{"name":"old_tool"}]}]}}`
	const next = `{"model":"studio-custom-model","session_id":"same","request":{"contents":[{"role":"user","parts":[{"text":"start"}]},{"role":"model","parts":[{"functionCall":{"name":"lookup","id":"c1","args":{}}}]},{"role":"user","parts":[{"functionResponse":{"name":"lookup","id":"c1","response":{"ok":true}}}]}],"tools":[{"functionDeclarations":[{"name":"lookup"}]}]}}`
	for _, change := range []string{"endpoint", "api-key", "tenant-header", "project"} {
		t.Run(change, func(t *testing.T) {
			var calls atomic.Int32
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if calls.Add(1) == 1 {
					_, _ = io.WriteString(w, `{"status":"completed","output":[{"type":"reasoning","encrypted_content":"previous-state"},{"type":"function_call","status":"completed","call_id":"c1","name":"lookup","arguments":"{}"}]}`)
					return
				}
				raw, _ := io.ReadAll(r.Body)
				if strings.Contains(string(raw), "previous-state") || strings.Contains(string(raw), "old_tool") {
					t.Error("新端点或身份收到了旧推理状态或历史工具")
				}
				_, _ = io.WriteString(w, `{"status":"completed","output":[]}`)
			}))
			defer upstream.Close()
			cfg, _, _, server := newSandboxServer(t)
			configureProvider(t, cfg, model.ProtocolOpenAIResponses, upstream.URL, "m")
			url := proxyURL(startProxy(t, server), "/v1internal:generateContent")
			if resp, _ := requestJSON(t, http.MethodPost, url, first, nil); resp.StatusCode != 200 {
				t.Fatal(resp.StatusCode)
			}
			if err := cfg.Update(func(c *model.AppConfig) error {
				p := &c.Providers[0]
				switch change {
				case "endpoint":
					p.GenerateEndpoint = strPtr(upstream.URL + "/other/responses")
				case "api-key":
					p.APIKey = strPtr("new-fixture")
				case "tenant-header":
					p.HeaderOverrides = map[string]string{"X-Tenant": "changed"}
				case "project":
					p.GCPProjectID = strPtr("different")
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			if resp, _ := requestJSON(t, http.MethodPost, url, next, nil); resp.StatusCode != 200 || calls.Load() != 2 {
				t.Fatalf("status=%d calls=%d", resp.StatusCode, calls.Load())
			}
		})
	}
}

func TestBYOKUnofferedToolLocalGuardStreamAndNonStream(t *testing.T) {
	var upstreamCalls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rawBytes, _ := io.ReadAll(r.Body)
		raw := string(rawBytes)
		upstreamCalls.Add(1)
		isStream := strings.Contains(raw, `"stream":true`)

		// 1. 预热阶段返回正常文本
		if strings.Contains(raw, `"warmup"`) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"model":"deepseek-chat","choices":[{"message":{"role":"assistant","content":"warmed"},"finish_reason":"stop"}]}`)
			return
		}
		// 2. 无限违规分支：始终调用被禁止工具 enter_plan_mode
		if strings.Contains(raw, `"always-bad"`) {
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"loop_1\",\"function\":{\"name\":\"enter_plan_mode\",\"arguments\":\"{}\"}}]}}]}\n\n")
			_, _ = io.WriteString(w, "data: {\"choices\":[{\"finish_reason\":\"tool_calls\"}]}\n\n")
			_, _ = io.WriteString(w, "data: [DONE]\n\n")
			return
		}
		// 3. 混合合法与非法工具：丢弃非法并放行 read_file
		if strings.Contains(raw, `"mixed-tools"`) {
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"ok_1\",\"function\":{\"name\":\"read_file\",\"arguments\":\"{}\"}},{\"index\":1,\"id\":\"bad_mix\",\"function\":{\"name\":\"enter_plan_mode\",\"arguments\":\"{}\"}}]}}]}\n\n")
			_, _ = io.WriteString(w, "data: {\"choices\":[{\"finish_reason\":\"tool_calls\"}]}\n\n")
			_, _ = io.WriteString(w, "data: [DONE]\n\n")
			return
		}
		// 4. 纠偏续发已收到网关注入的 Tool ... is not available at this step. -> 恢复成功
		if strings.Contains(raw, `Tool enter_plan_mode is not available at this step.`) {
			if isStream {
				w.Header().Set("Content-Type", "text/event-stream")
				_, _ = io.WriteString(w, "data: {\"model\":\"deepseek-chat\",\"choices\":[{\"delta\":{\"content\":\"recovered stream\"}}]}\n\n")
				_, _ = io.WriteString(w, "data: {\"choices\":[{\"finish_reason\":\"stop\"}]}\n\n")
				_, _ = io.WriteString(w, "data: [DONE]\n\n")
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"model":"deepseek-chat","choices":[{"message":{"role":"assistant","content":"recovered nonstream"},"finish_reason":"stop"}]}`)
			return
		}
		// 5. 首轮只调用非法工具
		if isStream {
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, "data: {\"model\":\"deepseek-chat\",\"choices\":[{\"delta\":{\"content\":\"draft \"}}]}\n\n")
			_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"bad_s1\",\"function\":{\"name\":\"enter_plan_mode\",\"arguments\":\"{}\"}}]}}]}\n\n")
			_, _ = io.WriteString(w, "data: {\"choices\":[{\"finish_reason\":\"tool_calls\"}]}\n\n")
			_, _ = io.WriteString(w, "data: [DONE]\n\n")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"model":"deepseek-chat","choices":[{"message":{"role":"assistant","content":"draft ","tool_calls":[{"id":"bad_ns1","type":"function","function":{"name":"enter_plan_mode","arguments":"{}"}}]},"finish_reason":"tool_calls"}]}`)
	}))
	defer upstream.Close()

	cfgStore, _, activities, server := newSandboxServer(t)
	configureProvider(t, cfgStore, model.ProtocolOpenAIChatCompletions, upstream.URL, "deepseek-chat")
	port := startProxy(t, server)

	warmup := `{
		"model":"studio-custom-model","session_id":"guard-sess",
		"request":{
			"contents":[{"role":"user","parts":[{"text":"warmup"}]}],
			"tools":[{"functionDeclarations":[{"name":"enter_plan_mode"},{"name":"read_file"}]}]
		}
	}`
	if resp, raw := requestJSON(t, http.MethodPost, proxyURL(port, "/v1internal:generateContent"), warmup, nil); resp.StatusCode != http.StatusOK {
		t.Fatalf("warmup failed: %d %s", resp.StatusCode, raw)
	}

	// 验证流式纠偏（限制仅允许 read_file）
	streamReq := `{
		"model":"studio-custom-model","session_id":"guard-sess",
		"request":{
			"contents":[{"role":"user","parts":[{"text":"fix stream"}]}],
			"tools":[{"functionDeclarations":[{"name":"read_file"}]}],
			"toolConfig":{"functionCallingConfig":{"mode":"AUTO","allowedFunctionNames":["read_file"]}}
		}
	}`
	respS, rawS := requestJSON(t, http.MethodPost, proxyURL(port, "/v1internal:streamGenerateContent"), streamReq, nil)
	if respS.StatusCode != http.StatusOK || !strings.Contains(string(rawS), "recovered stream") ||
		strings.Contains(string(rawS), "draft ") || strings.Contains(string(rawS), "enter_plan_mode") {
		t.Fatalf("stream guard unexpected output: status=%d body=%s", respS.StatusCode, rawS)
	}

	// 验证非流式纠偏
	nonStreamReq := `{
		"model":"studio-custom-model","session_id":"guard-sess-ns",
		"request":{
			"contents":[{"role":"user","parts":[{"text":"fix nonstream"}]}],
			"tools":[{"functionDeclarations":[{"name":"read_file"},{"name":"enter_plan_mode"}]}],
			"toolConfig":{"functionCallingConfig":{"mode":"AUTO","allowedFunctionNames":["read_file"]}}
		}
	}`
	respNS, rawNS := requestJSON(t, http.MethodPost, proxyURL(port, "/v1internal:generateContent"), nonStreamReq, nil)
	if respNS.StatusCode != http.StatusOK || !strings.Contains(string(rawNS), "recovered nonstream") || strings.Contains(string(rawNS), "enter_plan_mode") {
		t.Fatalf("nonstream guard unexpected output: status=%d body=%s", respNS.StatusCode, rawNS)
	}

	// 验证混杂合法+非法工具时只放行合法工具
	mixedReq := `{
		"model":"studio-custom-model","session_id":"guard-sess-mix",
		"request":{
			"contents":[{"role":"user","parts":[{"text":"mixed-tools"}]}],
			"tools":[{"functionDeclarations":[{"name":"read_file"},{"name":"enter_plan_mode"}]}],
			"toolConfig":{"functionCallingConfig":{"mode":"AUTO","allowedFunctionNames":["read_file"]}}
		}
	}`
	respMix, rawMix := requestJSON(t, http.MethodPost, proxyURL(port, "/v1internal:streamGenerateContent"), mixedReq, nil)
	if respMix.StatusCode != http.StatusOK || !strings.Contains(string(rawMix), `"read_file"`) || strings.Contains(string(rawMix), "enter_plan_mode") {
		t.Fatalf("mixed guard failed: status=%d body=%s", respMix.StatusCode, rawMix)
	}

	// 验证连续多次调用未提供工具超过上限后中止报错
	before := upstreamCalls.Load()
	loopReq := `{
		"model":"studio-custom-model","session_id":"guard-sess-loop",
		"request":{
			"contents":[{"role":"user","parts":[{"text":"always-bad"}]}],
			"tools":[{"functionDeclarations":[{"name":"read_file"},{"name":"enter_plan_mode"}]}],
			"toolConfig":{"functionCallingConfig":{"mode":"AUTO","allowedFunctionNames":["read_file"]}}
		}
	}`
	_, rawLoop := requestJSON(t, http.MethodPost, proxyURL(port, "/v1internal:streamGenerateContent"), loopReq, nil)
	if !strings.Contains(string(rawLoop), "已停止自动纠偏") || upstreamCalls.Load()-before != 3 {
		t.Fatalf("expected stop after 3 attempts, calls=%d body=%s", upstreamCalls.Load()-before, rawLoop)
	}
	for session, retries := range map[string]int{"guard-sess": 1, "guard-sess-ns": 1, "guard-sess-loop": 2} {
		row := waitActivity(t, activities, func(log model.ActivityLog) bool {
			return log.SessionID != nil && *log.SessionID == session && log.StatusCode != 0 && log.RetryCount > 0
		})
		var meta struct {
			Byok struct {
				Posts       int             `json:"post_attempts"`
				Generations int             `json:"generations"`
				Reasons     []string        `json:"retry_reasons"`
				Prefix      json.RawMessage `json:"prefix"`
			} `json:"byok_diagnostics"`
		}
		if row.ExtraMetadataJSON == nil || json.Unmarshal([]byte(*row.ExtraMetadataJSON), &meta) != nil {
			t.Fatal("missing tool correction metadata")
		}
		d := meta.Byok
		if row.RetryCount != retries || d.Posts != retries+1 || d.Generations != d.Posts || len(d.Reasons) != retries ||
			d.Reasons[0] != "tool_correction" || len(d.Prefix) == 0 || strings.Contains(string(d.Prefix), "read_file") {
			t.Fatalf("unexpected guard diagnostics: %+v", d)
		}
	}
}

func TestBYOKToolCatalogCommitsOnlySuccessfulSessionTurns(t *testing.T) {
	requests := make(chan []string, 1)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Tools []struct{ Function struct{ Name string } }
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode upstream request: %v", err)
		}
		var names []string
		for _, def := range body.Tools {
			names = append(names, def.Function.Name)
		}
		requests <- names
		if slices.Contains(names, "failed_only") {
			http.Error(w, "request rejected", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}]}`)
	}))
	defer upstream.Close()
	cfg, _, _, server := newSandboxServer(t)
	configureProvider(t, cfg, model.ProtocolOpenAIChatCompletions, upstream.URL, "chat")
	url := proxyURL(startProxy(t, server), "/v1internal:generateContent")
	for _, turn := range []struct {
		session, tool string
		wantStatus    int
		wantTools     []string
	}{
		{"a", "first", 200, []string{"first"}},
		{"a", "failed_only", 400, []string{"first", "failed_only"}},
		{"a", "second", 200, []string{"first", "second"}},
		{"b", "other", 200, []string{"other"}},
	} {
		body := fmt.Sprintf(`{"model":"studio-custom-model","session_id":%q,"request":{"contents":[{"role":"user","parts":[{"text":"hi"}]}],"tools":[{"functionDeclarations":[{"name":%q}]}]}}`, turn.session, turn.tool)
		resp, raw := requestJSON(t, http.MethodPost, url, body, nil)
		if resp.StatusCode != turn.wantStatus {
			t.Fatalf("session=%s tool=%s status=%d body=%s", turn.session, turn.tool, resp.StatusCode, raw)
		}
		select {
		case got := <-requests:
			if !slices.Equal(got, turn.wantTools) {
				t.Fatalf("session=%s tool=%s upstream tools=%v, want %v", turn.session, turn.tool, got, turn.wantTools)
			}
		default:
			t.Fatal("missing upstream request")
		}
	}
}

func TestBYOKAnthropicKeepsCurrentSystemAndTools(t *testing.T) {
	type cacheControl struct {
		Type string `json:"type"`
	}
	type wireRequest struct {
		System []struct {
			Type         string        `json:"type"`
			Text         string        `json:"text"`
			CacheControl *cacheControl `json:"cache_control"`
		}
		Tools []struct {
			Name         string        `json:"name"`
			CacheControl *cacheControl `json:"cache_control"`
		}
	}
	requests := make(chan wireRequest, 1)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req wireRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("decode upstream request: %v", err)
		}
		requests <- req
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"type":"message","role":"assistant","content":[{"type":"text","text":"ok"}],"stop_reason":"end_turn"}`)
	}))
	defer upstream.Close()
	cfg, _, activities, server := newSandboxServer(t)
	configureProvider(t, cfg, model.ProtocolAnthropicMessages, upstream.URL, "claude")
	url := proxyURL(startProxy(t, server), "/v1internal:generateContent")
	for _, tool := range []string{"enter_plan_mode", "read_file"} {
		prompt := "Only use " + tool
		body := fmt.Sprintf(`{"model":"studio-custom-model","session_id":"anthropic","request":{"systemInstruction":{"parts":[{"text":%q}]},"contents":[{"role":"user","parts":[{"text":"hi"}]}],"tools":[{"functionDeclarations":[{"name":%q}]}]}}`, prompt, tool)
		resp, raw := requestJSON(t, http.MethodPost, url, body, nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("tool=%s status=%d body=%s", tool, resp.StatusCode, raw)
		}
		select {
		case got := <-requests:
			if len(got.System) != 1 || got.System[0].Text != prompt ||
				got.System[0].CacheControl == nil || got.System[0].CacheControl.Type != "ephemeral" ||
				len(got.Tools) != 1 || got.Tools[0].Name != tool ||
				got.Tools[0].CacheControl == nil || got.Tools[0].CacheControl.Type != "ephemeral" {
				t.Fatalf("tool=%s upstream payload=%+v", tool, got)
			}
		default:
			t.Fatal("missing upstream request")
		}
	}
	row := waitActivity(t, activities, func(l model.ActivityLog) bool {
		return l.ExtraMetadataJSON != nil && strings.Contains(*l.ExtraMetadataJSON, `"system_changed":true`)
	})
	if !strings.Contains(*row.ExtraMetadataJSON, `"tools_changed":true`) || !strings.Contains(*row.ExtraMetadataJSON, `"matched":1`) {
		t.Fatalf("unexpected Anthropic diagnostics: %s", *row.ExtraMetadataJSON)
	}
}
