package proxy_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/byok"
)

func TestBYOKRouteAvoidsOfficialRuntimeSlotCollision(t *testing.T) {
	const rawCatalog = `{"response":{"models":{
		"claude-sonnet-5-5-low":{"model":"MODEL_PLACEHOLDER_M403","displayName":"Claude Sonnet 5.5 (Low)"}
	}}}`
	officialOccupied := catalog.CollectOfficialRuntimeModelIDsFromRaw(rawCatalog)
	cfg := model.AppConfig{
		Providers: []model.Provider{{ID: "p-ds", Name: "DeepSeek", Protocol: model.ProtocolOpenAIChatCompletions, Enabled: true}},
		ProviderModelBindings: []model.ProviderModelBinding{{
			BindingID: "b-ds", ProviderConfigID: "p-ds", ProviderModelID: "deepseek-v4.1-flash", Enabled: true,
		}},
		ModelRouteVariants: []model.ModelRouteVariant{{
			VariantID: "v-ds-low", BindingID: strPtr("b-ds"),
			CatalogModelID: "byok-deepseek-low", RuntimeModelID: "MODEL_PLACEHOLDER_M403",
			Kind: model.ModelVariantReasoningVariant, Enabled: true,
		}},
	}

	// 官方 M403 请求绝不能被遗留冲突 BYOK 配置劫持
	if route, ok := byok.ResolveBYOKRouteWithIntent(cfg, "MODEL_PLACEHOLDER_M403", false, officialOccupied); ok {
		t.Fatalf("official runtime slot M403 hijacked by BYOK route: %+v", route)
	}

	// 按 catalog_model_id 或目录注入后的新运行期槽位均可精准命中同一 BYOK 变体
	modified, err := catalog.BuildModifiedCatalog(rawCatalog, &cfg, 8321, officialOccupied)
	if err != nil {
		t.Fatalf("BuildModifiedCatalog: %v", err)
	}
	var doc struct {
		Response struct {
			Models map[string]jsonwire.Object `json:"models"`
		} `json:"response"`
	}
	if err := json.Unmarshal([]byte(modified), &doc); err != nil {
		t.Fatalf("decode modified catalog: %v", err)
	}
	injectedSlot := doc.Response.Models["byok-deepseek-low"].Text("model")
	if injectedSlot == "" || injectedSlot == "MODEL_PLACEHOLDER_M403" {
		t.Fatalf("unexpected injected slot: %q", injectedSlot)
	}
	for _, reqID := range []string{"byok-deepseek-low", injectedSlot} {
		route, ok := byok.ResolveBYOKRouteWithIntent(cfg, reqID, false, officialOccupied)
		if !ok || route.VariantID != "v-ds-low" || route.Variant.RuntimeModelID != injectedSlot {
			t.Fatalf("ResolveBYOKRouteWithIntent(%q) = (%+v, %v), want v-ds-low with slot %q", reqID, route, ok, injectedSlot)
		}
	}
}

func TestBYOKAdaptiveStripUnsupportedOptionalParameters(t *testing.T) {
	var upstreamCalls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callNum := upstreamCalls.Add(1)
		var body jsonwire.Object
		_ = json.NewDecoder(r.Body).Decode(&body)
		if _, hasEffort := body["reasoning_effort"]; hasEffort {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":{"message":"Unrecognized request argument supplied: reasoning_effort","type":"invalid_request_error"}}`)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"model":"provider-model","choices":[{"message":{"role":"assistant","content":"ok-call-%d"},"finish_reason":"stop"}],"usage":{"prompt_tokens":5,"completion_tokens":3,"total_tokens":8}}`, callNum)
	}))
	defer upstream.Close()

	cfgStore, _, activities, server := newSandboxServer(t)
	configureProvider(t, cfgStore, model.ProtocolOpenAIChatCompletions, upstream.URL, "provider-model")
	port := startProxy(t, server)

	reqPayload := `{"model":"studio-custom-model","reasoning_effort":"high","messages":[{"role":"user","content":"hi"}]}`
	headers := map[string]string{"X-Antigravity-Session-Id": "direct"}

	// 第 1 次请求：触发上游 400 -> 自动剥离 reasoning_effort 并重试成功（共消耗 2 次上游调用）
	resp1, raw1 := requestJSON(t, http.MethodPost, proxyURL(port, "/v1/chat/completions"), reqPayload, headers)
	if resp1.StatusCode != http.StatusOK || !strings.Contains(string(raw1), "ok-call-2") {
		t.Fatalf("first request status=%d body=%s", resp1.StatusCode, raw1)
	}
	if got := upstreamCalls.Load(); got != 2 {
		t.Fatalf("upstream calls after first request = %d, want 2", got)
	}
	first := waitActivity(t, activities, func(item model.ActivityLog) bool { return item.StatusCode == 200 })
	if first.RetryCount != 1 || first.ExtraMetadataJSON == nil || !strings.Contains(*first.ExtraMetadataJSON, `"retry_reasons":["unsupported_parameters"]`) {
		t.Fatalf("missing BYOK retry: count=%d metadata=%v", first.RetryCount, first.ExtraMetadataJSON)
	}
	if first.CacheReadTokens != nil || first.TotalTokens == nil || *first.TotalTokens != 8 {
		t.Fatalf("unreported cache reads or duplicated usage: %+v", first)
	}

	// 第 2 次请求：命中内存缓存，预先剥离 reasoning_effort，仅消耗 1 次上游调用直接成功
	resp2, raw2 := requestJSON(t, http.MethodPost, proxyURL(port, "/v1/chat/completions"), reqPayload, headers)
	if resp2.StatusCode != http.StatusOK || !strings.Contains(string(raw2), "ok-call-3") {
		t.Fatalf("second request status=%d body=%s", resp2.StatusCode, raw2)
	}
	if got := upstreamCalls.Load(); got != 3 {
		t.Fatalf("upstream calls after second request = %d, want 3", got)
	}
	second := waitActivity(t, activities, func(item model.ActivityLog) bool { return item.StatusCode == 200 && item.ID != first.ID })
	if second.RetryCount != 0 || second.ExtraMetadataJSON == nil || strings.Contains(*second.ExtraMetadataJSON, "retry_reasons") ||
		!strings.Contains(*second.ExtraMetadataJSON, `"matched":1`) {
		t.Fatalf("cached parameter removal should preserve the direct prefix without retry: %+v", second)
	}
}

func TestBYOKReactive413StripsHistoricalInlineMedia(t *testing.T) {
	oldImage := "data:image/png;base64," + strings.Repeat("B", 8192)
	latestImage := "data:image/png;base64," + strings.Repeat("L", 8192)

	var calls atomic.Int32
	var retryRaw string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		b, _ := io.ReadAll(r.Body)
		if n == 1 {
			w.WriteHeader(http.StatusRequestEntityTooLarge)
			_, _ = io.WriteString(w, `{"error":{"message":"Request Entity Too Large"}}`)
			return
		}
		retryRaw = string(b)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"model":"provider-model","choices":[{"message":{"role":"assistant","content":"byok-413-ok"},"finish_reason":"stop"}]}`)
	}))
	defer upstream.Close()

	cfgStore, _, _, server := newSandboxServer(t)
	configureProvider(t, cfgStore, model.ProtocolOpenAIChatCompletions, upstream.URL, "provider-model")
	port := startProxy(t, server)

	reqPayload := fmt.Sprintf(`{
		"model":"studio-custom-model",
		"messages":[
			{"role":"user","content":[{"type":"text","text":"old"},{"type":"image_url","image_url":{"url":%q}}]},
			{"role":"assistant","content":"ack"},
			{"role":"user","content":[{"type":"text","text":"new"},{"type":"image_url","image_url":{"url":%q}}]}
		]
	}`, oldImage, latestImage)

	resp, raw := requestJSON(t, http.MethodPost, proxyURL(port, "/v1/chat/completions"), reqPayload, nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), "byok-413-ok") {
		t.Fatalf("status=%d body=%s", resp.StatusCode, raw)
	}
	if got := calls.Load(); got != 2 {
		t.Fatalf("upstream calls = %d, want 2", got)
	}
	if strings.Contains(retryRaw, oldImage) {
		t.Fatalf("old inline image was not stripped on BYOK 413 retry")
	}
	if !strings.Contains(retryRaw, latestImage) {
		t.Fatalf("latest inline image was unexpectedly stripped on BYOK 413 retry")
	}
}

func TestBYOKGeminiProtocolUnwrapsCloudCodeEnvelopeAndWrapsResponse(t *testing.T) {
	var gotPath string
	var gotAuthHeader string
	var gotAPIKeyHeader string
	var gotBody jsonwire.Object

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuthHeader = r.Header.Get("Authorization")
		gotAPIKeyHeader = r.Header.Get("x-goog-api-key")
		rawReq, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(rawReq, &gotBody); err != nil {
			t.Fatalf("unmarshal upstream body: %v", err)
		}

		// 模拟 Vertex AI / Gemini 标准接口严格校验未知顶层字段
		for _, forbidden := range []string{
			"enabledCreditTypes", "project", "request", "requestId", "requestType", "userAgent", "model",
		} {
			if _, exists := gotBody[forbidden]; exists {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusBadRequest)
				_, _ = fmt.Fprintf(w, `{"error":{"code":400,"message":"Invalid JSON payload received. Unknown name %q: Cannot find field.","status":"INVALID_ARGUMENT"}}`, forbidden)
				return
			}
		}

		if strings.HasSuffix(r.URL.Path, ":streamGenerateContent") {
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, "data: {\"candidates\":[{\"content\":{\"role\":\"model\",\"parts\":[{\"thought\":true,\"text\":\"先思考\",\"thoughtSignature\":\"sig-stream-1\"},{\"text\":\"你好 Vertex\"}]}}],\"usageMetadata\":{\"promptTokenCount\":12,\"candidatesTokenCount\":8,\"totalTokenCount\":20},\"modelVersion\":\"gemini-2.5-pro\"}\n\n")
			_, _ = io.WriteString(w, "data: [DONE]\n\n")
			return
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"candidates":[{"content":{"role":"model","parts":[{"thought":true,"text":"先思考","thoughtSignature":"sig-nonstream-1"},{"text":"你好 Vertex 非流式"}]}}],"usageMetadata":{"promptTokenCount":10,"candidatesTokenCount":6,"totalTokenCount":16},"modelVersion":"gemini-2.5-pro"}`)
	}))
	defer upstream.Close()

	cfgStore, _, _, server := newSandboxServer(t)
	configureProvider(t, cfgStore, model.ProtocolGeminiGenerateContent, upstream.URL, "gemini-2.5-pro[1m]")
	port := startProxy(t, server)

	cloudCodeReq := `{
		"project": "cloudaicompanion-test",
		"model": "studio-custom-model",
		"requestId": "req-123",
		"requestType": "agent",
		"userAgent": "antigravity",
		"enabledCreditTypes": ["GOOGLE_ONE_AI"],
		"request": {
			"systemInstruction": {"parts": [{"text": "You are helpful"}]},
			"contents": [
				{"role": "user", "parts": [{"text": "帮我检查"}]},
				{"role": "model", "parts": [{"thought": true, "text": "旧思考", "thoughtSignature": "sig-history-1"}, {"text": "好的"}]},
				{"role": "user", "parts": [{"text": "继续"}]}
			],
			"generationConfig": {"temperature": 0.4}
		}
	}`
	headers := map[string]string{
		"Authorization": "Bearer ya29.host-cloudcode-oauth-token",
	}

	// 1. 验证 /v1internal:streamGenerateContent 流式请求解包与响应包装
	streamResp, streamRaw := requestJSON(
		t,
		http.MethodPost,
		proxyURL(port, "/v1internal:streamGenerateContent?alt=sse"),
		cloudCodeReq,
		headers,
	)
	if streamResp.StatusCode != http.StatusOK {
		t.Fatalf("stream status = %d, body = %s", streamResp.StatusCode, streamRaw)
	}
	if gotPath != "/v1beta/models/gemini-2.5-pro:streamGenerateContent" {
		t.Fatalf("upstream path = %q, want /v1beta/models/gemini-2.5-pro:streamGenerateContent", gotPath)
	}
	if gotAuthHeader != "" {
		t.Fatalf("host Authorization header leaked to Gemini API key upstream: %q", gotAuthHeader)
	}
	if gotAPIKeyHeader != "test-key" {
		t.Fatalf("x-goog-api-key = %q, want test-key", gotAPIKeyHeader)
	}
	rawBodyBytes, _ := json.Marshal(gotBody)
	if !strings.Contains(string(rawBodyBytes), `"thoughtSignature":"sig-history-1"`) {
		t.Fatalf("upstream request lost thoughtSignature: %s", rawBodyBytes)
	}
	if !strings.Contains(string(rawBodyBytes), `"systemInstruction"`) {
		t.Fatalf("upstream request lost systemInstruction: %s", rawBodyBytes)
	}
	streamText := string(streamRaw)
	if strings.Contains(streamText, "[DONE]") {
		t.Fatalf("/v1internal SSE stream must not emit [DONE]: %s", streamText)
	}
	if !strings.Contains(streamText, `"response":{"candidates"`) || !strings.Contains(streamText, `"thoughtSignature":"sig-stream-1"`) {
		t.Fatalf("/v1internal SSE stream not wrapped in Cloud Code response envelope or lost thoughtSignature: %s", streamText)
	}

	// 2. 验证 /v1internal:generateContent 非流式请求解包与响应包装
	nonStreamResp, nonStreamRaw := requestJSON(
		t,
		http.MethodPost,
		proxyURL(port, "/v1internal:generateContent"),
		cloudCodeReq,
		headers,
	)
	if nonStreamResp.StatusCode != http.StatusOK {
		t.Fatalf("non-stream status = %d, body = %s", nonStreamResp.StatusCode, nonStreamRaw)
	}
	assertWrappedGeminiResponse(t, nonStreamRaw)
}

func TestBYOKGeminiInvalidThoughtSignatureRecoveryAndOwnSignaturePreservation(t *testing.T) {
	var upstreamCalls atomic.Int32
	var lastAcceptedBody string

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamCalls.Add(1)
		rawBytes, _ := io.ReadAll(r.Body)
		rawStr := string(rawBytes)

		// 模拟 Vertex AI gemini-4-carbon 拒绝异源模型 (gemini-3.8-flash) 签发的 thoughtSignature
		if strings.Contains(rawStr, "foreign-flash-sig-1") {
			w.Header().Set("Content-Type", "text/event-stream")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":{"code":400,"message":"Invalid thought signature.","status":"INVALID_ARGUMENT"}}`)
			return
		}
		// 模拟 Gemini 3/4 要求历史 functionCall 必须携带有效签名或官方 skip 哨兵签名
		if strings.Contains(rawStr, `"functionCall"`) && !strings.Contains(rawStr, "c2tpcF90aG91Z2h0X3NpZ25hdHVyZV92YWxpZGF0b3I=") {
			w.Header().Set("Content-Type", "text/event-stream")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":{"code":400,"message":"Function call is missing a thought_signature.","status":"INVALID_ARGUMENT"}}`)
			return
		}

		lastAcceptedBody = rawStr
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: {\"candidates\":[{\"content\":{\"role\":\"model\",\"parts\":[{\"thought\":true,\"text\":\"Carbon 原生思考\"},{\"functionCall\":{\"id\":\"call_c1\",\"name\":\"read_file\",\"args\":{\"Path\":\"go.mod\"}},\"thoughtSignature\":\"carbon-own-sig-2\"}]}}],\"usageMetadata\":{\"promptTokenCount\":15,\"candidatesTokenCount\":9,\"totalTokenCount\":24},\"modelVersion\":\"gemini-4-carbon\"}\n\n")
	}))
	defer upstream.Close()

	cfgStore, _, _, server := newSandboxServer(t)
	configureProvider(t, cfgStore, model.ProtocolGeminiGenerateContent, upstream.URL, "gemini-4-carbon")
	port := startProxy(t, server)

	// 第 1 次请求：切到 gemini-4-carbon，携带旧模型 foreign-flash-sig-1 历史 -> 触发 400 自愈并原地重试成功（共 2 次上游调用）
	turn1Req := `{
		"project": "cloudaicompanion-test",
		"model": "studio-custom-model",
		"session_id": "104f95d5-f086-4235-94f1-6b4f4b257c91",
		"request": {
			"contents": [
				{"role": "user", "parts": [{"text": "之前的问题"}]},
				{"role": "model", "parts": [
					{"thought": true, "text": "Flash 的旧思考", "thoughtSignature": "foreign-flash-sig-1"},
					{"functionCall": {"id": "call_f1", "name": "read_file", "args": {"Path": "main.go"}}}
				]},
				{"role": "user", "parts": [
					{"functionResponse": {"id": "call_f1", "name": "read_file", "response": {"content": "package main"}}},
					{"text": "现在切到 Carbon 继续分析"}
				]}
			]
		}
	}`
	resp1, raw1 := requestJSON(t, http.MethodPost, proxyURL(port, "/v1internal:streamGenerateContent?alt=sse"), turn1Req, nil)
	if resp1.StatusCode != http.StatusOK || !strings.Contains(string(raw1), `"thoughtSignature":"carbon-own-sig-2"`) {
		t.Fatalf("turn 1 status=%d body=%s", resp1.StatusCode, raw1)
	}
	if got := upstreamCalls.Load(); got != 2 {
		t.Fatalf("turn 1 upstream calls = %d, want 2 (1 initial 400 + 1 sanitized retry)", got)
	}
	if strings.Contains(lastAcceptedBody, "Flash 的旧思考") || strings.Contains(lastAcceptedBody, "foreign-flash-sig-1") {
		t.Fatalf("turn 1 retry did not strip foreign thought/signature: %s", lastAcceptedBody)
	}
	if !strings.Contains(lastAcceptedBody, `"thoughtSignature":"c2tpcF90aG91Z2h0X3NpZ25hdHVyZV92YWxpZGF0b3I="`) {
		t.Fatalf("turn 1 retry did not inject skip sentinel signature on historical functionCall: %s", lastAcceptedBody)
	}

	// 第 2 次请求：客户端继续重发完整历史（含旧模型 foreign-flash-sig-1 与刚刚由 Carbon 签发的 carbon-own-sig-2）
	// 应无需重试（仅新增 1 次上游调用），主动清洗旧轮次且 100% 保留 Carbon 自己的思考与签名 carbon-own-sig-2
	turn2Req := `{
		"project": "cloudaicompanion-test",
		"model": "studio-custom-model",
		"session_id": "104f95d5-f086-4235-94f1-6b4f4b257c91",
		"request": {
			"contents": [
				{"role": "user", "parts": [{"text": "之前的问题"}]},
				{"role": "model", "parts": [
					{"thought": true, "text": "Flash 的旧思考", "thoughtSignature": "foreign-flash-sig-1"},
					{"functionCall": {"id": "call_f1", "name": "read_file", "args": {"Path": "main.go"}}}
				]},
				{"role": "user", "parts": [
					{"functionResponse": {"id": "call_f1", "name": "read_file", "response": {"content": "package main"}}},
					{"text": "现在切到 Carbon 继续分析"}
				]},
				{"role": "model", "parts": [
					{"thought": true, "text": "Carbon 原生思考"},
					{"functionCall": {"id": "call_c1", "name": "read_file", "args": {"Path": "go.mod"}}, "thoughtSignature": "carbon-own-sig-2"}
				]},
				{"role": "user", "parts": [
					{"functionResponse": {"id": "call_c1", "name": "read_file", "response": {"content": "module test"}}}
				]}
			]
		}
	}`
	resp2, raw2 := requestJSON(t, http.MethodPost, proxyURL(port, "/v1internal:streamGenerateContent?alt=sse"), turn2Req, nil)
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("turn 2 status=%d body=%s", resp2.StatusCode, raw2)
	}
	if got := upstreamCalls.Load(); got != 3 {
		t.Fatalf("turn 2 upstream calls = %d, want 3 (proactive sanitization without 400 retry)", got)
	}
	if !strings.Contains(lastAcceptedBody, "Carbon 原生思考") || !strings.Contains(lastAcceptedBody, `"thoughtSignature":"carbon-own-sig-2"`) {
		t.Fatalf("turn 2 lost Carbon's own thought or thoughtSignature: %s", lastAcceptedBody)
	}
}

func assertWrappedGeminiResponse(t *testing.T, nonStreamRaw []byte) {
	t.Helper()
	var wrapped jsonwire.Object
	if err := json.Unmarshal(nonStreamRaw, &wrapped); err != nil {
		t.Fatalf("unmarshal non-stream response: %v (raw=%s)", err, nonStreamRaw)
	}
	if _, ok := wrapped.LookupObject("response"); !ok {
		t.Fatalf("non-stream /v1internal response missing top-level response envelope: %s", nonStreamRaw)
	}
	if !strings.Contains(string(nonStreamRaw), `"thoughtSignature":"sig-nonstream-1"`) {
		t.Fatalf("non-stream /v1internal response lost thoughtSignature: %s", nonStreamRaw)
	}

}
