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
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

// ===========================================================================
// 协议转换层：中立模型 / 入站解析 / OpenAI Chat 适配 / Gemini 编码
// ===========================================================================

// 验证 Gemini 原生请求（含 /v1internal 信封、系统指令、工具与图片）被正确归一。
func TestParseGeminiRequestToNeutral(t *testing.T) {
	body := []byte(`{
		"model": "models/studio-custom-model",
		"stream": true,
		"request": {
			"systemInstruction": {"parts": [{"text": "你是助手"}]},
			"contents": [
				{"role": "user", "parts": [{"text": "看看这张图"}, {"inlineData": {"mimeType": "image/png", "data": "QUJD"}}]},
				{"role": "model", "parts": [{"functionCall": {"name": "read_file", "args": {"path": "/tmp/a"}}}]},
				{"role": "user", "parts": [{"functionResponse": {"name": "read_file", "response": {"ok": true}}}]}
			],
			"tools": [{"functionDeclarations": [{"name": "read_file", "description": "读取文件", "parameters": {"type": "object", "properties": {"path": {"type": "string"}}}}]}],
			"generationConfig": {"temperature": 0.3, "maxOutputTokens": 512, "topP": 0.9}
		}
	}`)

	req, err := proxy.ParseInboundRequest(body, false)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if req.OriginalModelID != "studio-custom-model" {
		t.Errorf("model = %q", req.OriginalModelID)
	}
	if !req.Stream {
		t.Errorf("stream 应为 true")
	}
	if req.SystemPrompt != "你是助手" {
		t.Errorf("systemPrompt = %q", req.SystemPrompt)
	}
	if len(req.Messages) != 3 {
		t.Fatalf("messages = %d, want 3", len(req.Messages))
	}
	if req.Messages[0].Role != proxy.NeutralRoleUser || len(req.Messages[0].Contents) != 2 {
		t.Errorf("首条消息解析错误: %+v", req.Messages[0])
	}
	if req.Messages[0].Contents[1].Kind != proxy.NeutralContentImage {
		t.Errorf("图片块未解析: %+v", req.Messages[0].Contents[1])
	}
	if req.Messages[1].Contents[0].Kind != proxy.NeutralContentToolCall {
		t.Errorf("工具调用未解析: %+v", req.Messages[1].Contents[0])
	}
	if req.Messages[2].Role != proxy.NeutralRoleTool {
		t.Errorf("工具结果角色错误: %v", req.Messages[2].Role)
	}
	if len(req.Tools) != 1 || req.Tools[0].Name != "read_file" {
		t.Errorf("工具定义解析错误: %+v", req.Tools)
	}
	if req.Temperature == nil || *req.Temperature != 0.3 {
		t.Errorf("temperature 解析错误")
	}
	if req.MaxTokens == nil || *req.MaxTokens != 512 {
		t.Errorf("maxTokens 解析错误")
	}
}

// 验证 OpenAI Chat 入站请求（含 tool_calls 与 tool 结果）被正确归一。
func TestParseOpenAIChatRequestToNeutral(t *testing.T) {
	body := []byte(`{
		"model": "studio-custom-model",
		"stream": true,
		"temperature": 0.2,
		"max_tokens": 256,
		"messages": [
			{"role": "system", "content": "be brief"},
			{"role": "user", "content": "hi"},
			{"role": "assistant", "content": null, "tool_calls": [{"id": "call_1", "type": "function", "function": {"name": "ping", "arguments": "{\"host\":\"a\"}"}}]},
			{"role": "tool", "tool_call_id": "call_1", "content": "{\"ok\":true}"}
		],
		"tools": [{"type": "function", "function": {"name": "ping", "parameters": {"type": "object"}}}]
	}`)

	req, err := proxy.ParseInboundRequest(body, false)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if len(req.Messages) != 4 {
		t.Fatalf("messages = %d, want 4", len(req.Messages))
	}
	if req.Messages[1].Contents[0].Text != "hi" {
		t.Errorf("user 文本解析错误")
	}
	if req.Messages[2].Contents[0].Kind != proxy.NeutralContentToolCall {
		t.Errorf("assistant tool_calls 未解析")
	}
	if req.Messages[3].ToolCallID != "call_1" {
		t.Errorf("tool 结果 ID = %q", req.Messages[3].ToolCallID)
	}
	if req.Temperature == nil || *req.Temperature != 0.2 {
		t.Errorf("temperature 解析错误")
	}
}

// 验证中立请求被重新编码为 OpenAI Chat 上游报文。
func TestBuildOpenAIChatRequestBody(t *testing.T) {
	body := []byte(`{
		"model": "studio-custom-model",
		"stream": true,
		"systemInstruction": {"parts": [{"text": "sys"}]},
		"contents": [
			{"role": "user", "parts": [{"text": "hello"}]},
			{"role": "model", "parts": [{"functionCall": {"name": "read_file", "args": {"path": "/a"}}}]},
			{"role": "user", "parts": [{"functionResponse": {"name": "read_file", "response": {"ok": true}}}]}
		],
		"tools": [{"functionDeclarations": [{"name": "read_file", "parameters": {"type": "object"}}]}]
	}`)

	neutral, err := proxy.ParseInboundRequest(body, true)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	neutral.TargetModelID = "provider-model-1"

	raw, err := proxy.BuildOpenAIChatRequestBody(neutral, nil, nil)
	if err != nil {
		t.Fatalf("构造请求体失败: %v", err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("请求体不是合法 JSON: %v", err)
	}
	if out["model"] != "provider-model-1" {
		t.Errorf("model = %v", out["model"])
	}
	if out["stream"] != true {
		t.Errorf("stream 未开启")
	}
	opts, _ := out["stream_options"].(map[string]any)
	if opts == nil || opts["include_usage"] != true {
		t.Errorf("缺少 stream_options.include_usage")
	}
	messages, _ := out["messages"].([]any)
	if len(messages) != 4 {
		t.Fatalf("messages = %d, want 4（system + user + assistant + tool）", len(messages))
	}
	first, _ := messages[0].(map[string]any)
	if first["role"] != "system" || first["content"] != "sys" {
		t.Errorf("system 消息错误: %+v", first)
	}
	assistant, _ := messages[2].(map[string]any)
	calls, _ := assistant["tool_calls"].([]any)
	if len(calls) != 1 {
		t.Errorf("tool_calls 未下发: %+v", assistant)
	}
	toolMsg, _ := messages[3].(map[string]any)
	if toolMsg["role"] != "tool" || toolMsg["tool_call_id"] == "" {
		t.Errorf("tool 消息错误: %+v", toolMsg)
	}
	tools, _ := out["tools"].([]any)
	if len(tools) != 1 {
		t.Errorf("tools 未下发")
	}
}

// 验证 OpenAI 上游分片解码（文本 / 工具增量 / 终止与用量）。
func TestDecodeOpenAIChatChunk(t *testing.T) {
	chunks, err := proxy.DecodeOpenAIChatChunk([]byte(`{"model":"m","choices":[{"index":0,"delta":{"content":"你"}}]}`))
	if err != nil {
		t.Fatalf("解码失败: %v", err)
	}
	if len(chunks) != 2 || chunks[0].Kind != proxy.NeutralChunkMetadata || chunks[1].Kind != proxy.NeutralChunkText {
		t.Fatalf("分片解码错误: %+v", chunks)
	}

	chunks, _ = proxy.DecodeOpenAIChatChunk([]byte(`{"choices":[{"index":0,"delta":{"tool_calls":[{"index":2,"id":"call_9","function":{"name":"ping","arguments":"{\"a\":1}"}}]}}]}`))
	if len(chunks) != 1 || chunks[0].Kind != proxy.NeutralChunkToolCall || chunks[0].ToolIndex != 2 {
		t.Fatalf("工具增量解码错误: %+v", chunks)
	}

	chunks, _ = proxy.DecodeOpenAIChatChunk([]byte(`{"choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":5,"completion_tokens":3,"total_tokens":8}}`))
	if len(chunks) != 1 || chunks[0].Kind != proxy.NeutralChunkCompleted {
		t.Fatalf("终止分片解码错误: %+v", chunks)
	}
	if chunks[0].Usage == nil || *chunks[0].Usage.TotalTokens != 8 {
		t.Errorf("usage 未解析")
	}
}

// 验证 Gemini 编码器：文本帧、Cloud Code 信封、终止帧与 usageMetadata。
func TestGeminiEncoderStreamAndEnvelope(t *testing.T) {
	enc := proxy.NewGeminiStreamEncoder(true)
	frames := enc.Encode(proxy.NeutralChunk{Kind: proxy.NeutralChunkMetadata, ModelID: "provider-model-1"})
	if len(frames) != 0 {
		t.Errorf("元数据不应产生帧")
	}
	frames = enc.Encode(proxy.NeutralChunk{Kind: proxy.NeutralChunkText, Text: "你好"})
	if len(frames) != 1 {
		t.Fatalf("文本帧数量 = %d", len(frames))
	}
	if !strings.Contains(frames[0], `"response"`) || !strings.Contains(frames[0], `"你好"`) {
		t.Errorf("Cloud Code 信封缺失: %s", frames[0])
	}

	finish := "stop"
	total := int64(18)
	frames = enc.Encode(proxy.NeutralChunk{Kind: proxy.NeutralChunkCompleted, FinishReason: &finish, Usage: &proxy.NeutralUsage{TotalTokens: &total, OutputTokens: &total}})
	if len(frames) != 0 {
		t.Errorf("Completed 不应立即成帧（需等待 Finish）")
	}
	frames = enc.Finish()
	joined := strings.Join(frames, "")
	if !strings.Contains(joined, `"finishReason":"STOP"`) {
		t.Errorf("缺少 finishReason: %s", joined)
	}
	if !strings.Contains(joined, `"usageMetadata"`) || !strings.Contains(joined, `"totalTokenCount":18`) {
		t.Errorf("缺少 usageMetadata: %s", joined)
	}
	if strings.Contains(joined, "[DONE]") {
		t.Errorf("Cloud Code 信封模式不应下发 [DONE]")
	}
}

// 验证工具调用参数在本地聚合后以 functionCall.args 对象下发。
func TestGeminiEncoderToolCallAggregation(t *testing.T) {
	enc := proxy.NewGeminiStreamEncoder(false)
	enc.Encode(proxy.NeutralChunk{Kind: proxy.NeutralChunkToolCall, ToolIndex: 0, ToolID: "call_1", ToolName: "read_file", ArgsText: `{"path":`})
	frames := enc.Encode(proxy.NeutralChunk{Kind: proxy.NeutralChunkToolCall, ToolIndex: 0, ArgsText: `"/a"}`})
	if len(frames) != 0 {
		t.Errorf("参数未闭合前不应成帧")
	}
	finish := "tool_calls"
	frames = enc.Encode(proxy.NeutralChunk{Kind: proxy.NeutralChunkCompleted, FinishReason: &finish})
	joined := strings.Join(frames, "")
	if !strings.Contains(joined, `"functionCall"`) || !strings.Contains(joined, `"read_file"`) {
		t.Fatalf("工具帧缺失: %s", joined)
	}
	if !strings.Contains(joined, `"path":"/a"`) {
		t.Errorf("参数未正确聚合为对象: %s", joined)
	}
	final := strings.Join(enc.Finish(), "")
	if !strings.Contains(final, `"finishReason":"TOOL_CALL"`) {
		t.Errorf("工具调用终止原因错误: %s", final)
	}
	if !strings.Contains(final, "data: [DONE]") {
		t.Errorf("非信封模式应下发 [DONE]")
	}
}

// ===========================================================================
// 端到端：Antigravity 客户端（Gemini 协议） → OpenAI Chat 上游
// ===========================================================================

func TestEndToEndGeminiClientToOpenAIProviderStream(t *testing.T) {
	var upstreamBody map[string]any
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&upstreamBody)
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "data: {\"model\":\"provider-model-1\",\"choices\":[{\"index\":0,\"delta\":{\"content\":\"你好\"}}]}\n\n")
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"，世界\"}}]}\n\n")
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"stop\"}],\"usage\":{\"prompt_tokens\":11,\"completion_tokens\":7,\"total_tokens\":18}}\n\n")
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer upstream.Close()

	cfgStore, _, _, srv := newSandboxServer(t)
	cfg := cfgStore.Get()
	cfg.Providers = []model.Provider{{
		ID: "prov-1", Name: "OpenAI Compatible",
		Protocol: model.ProtocolOpenAIChatCompletions,
		BaseURL:  upstream.URL,
		APIKey:   strPtr("sk-test"),
		Enabled:  true,
	}}
	cfg.ProviderModelBindings = []model.ProviderModelBinding{{
		BindingID: "bind-1", ProviderConfigID: "prov-1",
		ProviderModelID: "provider-model-1", DisplayName: "Provider Model", Enabled: true,
	}}
	cfg.ModelRouteVariants = []model.ModelRouteVariant{{
		VariantID: "studio-custom-model", BindingID: strPtr("bind-1"),
		CatalogModelID: "studio-custom-model", RuntimeModelID: "studio-custom-model",
		DisplayName: "Studio Custom Model", Kind: model.ModelVariantDirect, Enabled: true,
	}}
	if err := cfgStore.Save(cfg); err != nil {
		t.Fatalf("save config: %v", err)
	}

	port, err := srv.Start(8411)
	if err != nil {
		t.Fatalf("start proxy: %v", err)
	}
	defer srv.Stop()

	clientBody := `{
		"model": "studio-custom-model",
		"stream": true,
		"request": {
			"contents": [{"role": "user", "parts": [{"text": "你好"}]}],
			"generationConfig": {"temperature": 0.4}
		}
	}`
	resp, err := http.Post(
		fmt.Sprintf("http://127.0.0.1:%d/v1internal/abc123:streamGenerateContent", port),
		"application/json",
		strings.NewReader(clientBody),
	)
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, string(raw))
	}

	// 上游必须收到 OpenAI Chat 报文，而不是原始 Gemini 体
	if upstreamBody["model"] != "provider-model-1" {
		t.Errorf("上游 model = %v，应为 Provider 模型名", upstreamBody["model"])
	}
	if upstreamBody["stream"] != true {
		t.Errorf("上游 stream 未开启")
	}
	messages, _ := upstreamBody["messages"].([]any)
	if len(messages) != 1 {
		t.Fatalf("上游 messages = %d, want 1", len(messages))
	}
	msg, _ := messages[0].(map[string]any)
	if msg["role"] != "user" || msg["content"] != "你好" {
		t.Errorf("上游消息内容错误: %+v", msg)
	}
	if temp, ok := upstreamBody["temperature"].(float64); !ok || temp != 0.4 {
		t.Errorf("上游 temperature = %v, want 0.4", upstreamBody["temperature"])
	}

	// 客户端必须收到 Gemini 协议 SSE（Cloud Code 信封）
	text := string(raw)
	if !strings.Contains(text, `"candidates"`) || !strings.Contains(text, `"你好"`) {
		t.Fatalf("下游未收到 Gemini 候选帧: %s", text)
	}
	if !strings.Contains(text, `"response"`) {
		t.Errorf("缺少 Cloud Code 信封: %s", text)
	}
	if !strings.Contains(text, `"finishReason":"STOP"`) {
		t.Errorf("缺少 finishReason: %s", text)
	}
	if !strings.Contains(text, `"totalTokenCount":18`) {
		t.Errorf("缺少真实 usage: %s", text)
	}
	if strings.Contains(text, `"delta"`) {
		t.Errorf("下游不应出现 OpenAI delta 结构: %s", text)
	}
}

func TestEndToEndGeminiClientToOpenAIProviderNonStream(t *testing.T) {
	var upstreamBody map[string]any
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&upstreamBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"model":"provider-model-1","choices":[{"index":0,"message":{"role":"assistant","content":"非流式回答"},"finish_reason":"stop"}],"usage":{"prompt_tokens":4,"completion_tokens":6,"total_tokens":10}}`)
	}))
	defer upstream.Close()

	cfgStore, _, _, srv := newSandboxServer(t)
	cfg := cfgStore.Get()
	cfg.Providers = []model.Provider{{
		ID: "prov-1", Name: "OpenAI Compatible",
		Protocol: model.ProtocolOpenAIChatCompletions,
		BaseURL:  upstream.URL,
		APIKey:   strPtr("sk-test"),
		Enabled:  true,
	}}
	cfg.ProviderModelBindings = []model.ProviderModelBinding{{
		BindingID: "bind-1", ProviderConfigID: "prov-1",
		ProviderModelID: "provider-model-1", Enabled: true,
	}}
	cfg.ModelRouteVariants = []model.ModelRouteVariant{{
		VariantID: "studio-custom-model", BindingID: strPtr("bind-1"),
		CatalogModelID: "studio-custom-model", RuntimeModelID: "studio-custom-model",
		Kind: model.ModelVariantDirect, Enabled: true,
	}}
	if err := cfgStore.Save(cfg); err != nil {
		t.Fatalf("save config: %v", err)
	}

	port, err := srv.Start(8412)
	if err != nil {
		t.Fatalf("start proxy: %v", err)
	}
	defer srv.Stop()

	clientBody := `{"model":"studio-custom-model","stream":false,"request":{"contents":[{"role":"user","parts":[{"text":"hi"}]}]}}`
	resp, err := http.Post(
		fmt.Sprintf("http://127.0.0.1:%d/v1internal/abc123:generateContent", port),
		"application/json",
		strings.NewReader(clientBody),
	)
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, string(raw))
	}
	if upstreamBody["stream"] != false {
		t.Errorf("上游 stream 应为 false")
	}
	text := string(raw)
	if !strings.Contains(text, `"非流式回答"`) {
		t.Fatalf("下游缺少正文: %s", text)
	}
	if !strings.Contains(text, `"candidates"`) || !strings.Contains(text, `"finishReason":"STOP"`) {
		t.Errorf("下游不是 Gemini 非流式结构: %s", text)
	}
	if !strings.Contains(text, `"totalTokenCount":10`) {
		t.Errorf("下游缺少 usage: %s", text)
	}
}

// ===========================================================================
// Anthropic / Gemini 上游适配与 Anthropic 下游编码
// ===========================================================================

// configureProvider 把沙箱配置指向指定协议的上游。
func configureProvider(t *testing.T, cfgStore *store.ConfigStore, protocol, baseURL, providerModel string) {
	t.Helper()
	cfg := cfgStore.Get()
	cfg.Providers = []model.Provider{{
		ID: "prov-1", Name: "Test Provider", Protocol: protocol,
		BaseURL: baseURL, APIKey: strPtr("sk-test"), Enabled: true,
	}}
	cfg.ProviderModelBindings = []model.ProviderModelBinding{{
		BindingID: "bind-1", ProviderConfigID: "prov-1",
		ProviderModelID: providerModel, DisplayName: "Provider Model", Enabled: true,
	}}
	cfg.ModelRouteVariants = []model.ModelRouteVariant{{
		VariantID: "studio-custom-model", BindingID: strPtr("bind-1"),
		CatalogModelID: "studio-custom-model", RuntimeModelID: "studio-custom-model",
		Kind: model.ModelVariantDirect, Enabled: true,
	}}
	if err := cfgStore.Save(cfg); err != nil {
		t.Fatalf("save config: %v", err)
	}
}

// 验证中立请求被编码为 Anthropic Messages 报文（system 顶层、tool_use 块、max_tokens 必填）。
func TestBuildAnthropicRequestBody(t *testing.T) {
	body := []byte(`{
		"model": "studio-custom-model",
		"stream": true,
		"systemInstruction": {"parts": [{"text": "sys"}]},
		"contents": [
			{"role": "user", "parts": [{"text": "hello"}]},
			{"role": "model", "parts": [{"functionCall": {"name": "read_file", "args": {"path": "/a"}}}]},
			{"role": "user", "parts": [{"functionResponse": {"name": "read_file", "response": {"ok": true}}}]}
		],
		"tools": [{"functionDeclarations": [{"name": "read_file", "parameters": {"type": "object"}}]}],
		"generationConfig": {"temperature": 0.5, "maxOutputTokens": 128}
	}`)
	neutral, err := proxy.ParseInboundRequest(body, true)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	neutral.TargetModelID = "claude-x"

	raw, err := proxy.BuildAnthropicRequestBody(neutral, nil, nil)
	if err != nil {
		t.Fatalf("构造失败: %v", err)
	}
	var out map[string]any
	_ = json.Unmarshal(raw, &out)

	if out["model"] != "claude-x" || out["system"] != "sys" {
		t.Errorf("model/system 错误: %+v", out)
	}
	if out["max_tokens"].(float64) != 128 {
		t.Errorf("max_tokens = %v", out["max_tokens"])
	}
	messages, _ := out["messages"].([]any)
	if len(messages) != 3 {
		t.Fatalf("messages = %d, want 3", len(messages))
	}
	assistant, _ := messages[1].(map[string]any)
	blocks, _ := assistant["content"].([]any)
	if len(blocks) != 1 {
		t.Fatalf("assistant blocks = %d", len(blocks))
	}
	block, _ := blocks[0].(map[string]any)
	if block["type"] != "tool_use" || block["name"] != "read_file" {
		t.Errorf("tool_use 块错误: %+v", block)
	}
	input, _ := block["input"].(map[string]any)
	if input["path"] != "/a" {
		t.Errorf("tool input 未解析为对象: %+v", input)
	}
	toolResult, _ := messages[2].(map[string]any)
	resultBlocks, _ := toolResult["content"].([]any)
	rb, _ := resultBlocks[0].(map[string]any)
	if rb["type"] != "tool_result" || rb["tool_use_id"] == "" {
		t.Errorf("tool_result 块错误: %+v", rb)
	}
}

// 验证 Anthropic SSE 事件被正确解码（文本、工具参数、终止与 usage）。
func TestDecodeAnthropicStream(t *testing.T) {
	decoder := proxy.NewAnthropicStreamDecoder()

	chunks, err := decoder.Decode([]byte(`{"type":"message_start","message":{"model":"claude-x","usage":{"input_tokens":12}}}`))
	if err != nil || len(chunks) == 0 || chunks[0].Kind != proxy.NeutralChunkMetadata {
		t.Fatalf("message_start 解码错误: %+v %v", chunks, err)
	}

	chunks, _ = decoder.Decode([]byte(`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"你好"}}`))
	if len(chunks) != 1 || chunks[0].Kind != proxy.NeutralChunkText || chunks[0].Text != "你好" {
		t.Fatalf("text_delta 解码错误: %+v", chunks)
	}

	chunks, _ = decoder.Decode([]byte(`{"type":"content_block_start","index":1,"content_block":{"type":"tool_use","id":"toolu_1","name":"ping"}}`))
	if len(chunks) != 1 || chunks[0].Kind != proxy.NeutralChunkToolCall || chunks[0].ToolName != "ping" {
		t.Fatalf("tool_use 起始解码错误: %+v", chunks)
	}
	chunks, _ = decoder.Decode([]byte(`{"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":"{\"a\":1}"}}`))
	if len(chunks) != 1 || chunks[0].ArgsText != `{"a":1}` {
		t.Fatalf("input_json_delta 解码错误: %+v", chunks)
	}
	chunks, _ = decoder.Decode([]byte(`{"type":"content_block_stop","index":1}`))
	if len(chunks) != 1 || !chunks[0].IsComplete {
		t.Fatalf("content_block_stop 未标记完成: %+v", chunks)
	}

	chunks, _ = decoder.Decode([]byte(`{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":9}}`))
	found := false
	for _, chunk := range chunks {
		if chunk.Kind == proxy.NeutralChunkCompleted && chunk.FinishReason != nil && *chunk.FinishReason == "end_turn" {
			found = true
		}
	}
	if !found {
		t.Fatalf("message_delta 终止原因丢失: %+v", chunks)
	}
}

// 端到端：Antigravity 客户端（Gemini） → Anthropic 上游。
func TestEndToEndGeminiClientToAnthropicProvider(t *testing.T) {
	var upstreamBody map[string]any
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&upstreamBody)
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"model\":\"claude-x\",\"usage\":{\"input_tokens\":9}}}\n\n")
		_, _ = io.WriteString(w, "event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"来自 Claude\"}}\n\n")
		_, _ = io.WriteString(w, "event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"},\"usage\":{\"output_tokens\":4}}\n\n")
		_, _ = io.WriteString(w, "event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n")
	}))
	defer upstream.Close()

	cfgStore, _, _, srv := newSandboxServer(t)
	configureProvider(t, cfgStore, model.ProtocolAnthropicMessages, upstream.URL, "claude-x")

	port, err := srv.Start(8413)
	if err != nil {
		t.Fatalf("start proxy: %v", err)
	}
	defer srv.Stop()

	resp, err := http.Post(
		fmt.Sprintf("http://127.0.0.1:%d/v1internal/abc:streamGenerateContent", port),
		"application/json",
		strings.NewReader(`{"model":"studio-custom-model","stream":true,"request":{"contents":[{"role":"user","parts":[{"text":"hi"}]}]}}`),
	)
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, string(raw))
	}
	// 上游必须是 Anthropic 报文
	if upstreamBody["model"] != "claude-x" {
		t.Errorf("上游 model = %v", upstreamBody["model"])
	}
	if upstreamBody["system"] != nil {
		t.Errorf("无 system 指令时不应下发 system 字段")
	}
	if _, ok := upstreamBody["max_tokens"]; !ok {
		t.Errorf("Anthropic 必须携带 max_tokens")
	}
	// 下游必须是 Gemini 帧
	text := string(raw)
	if !strings.Contains(text, `"candidates"`) || !strings.Contains(text, "来自 Claude") {
		t.Fatalf("下游未收到 Gemini 帧: %s", text)
	}
	if !strings.Contains(text, `"finishReason":"STOP"`) {
		t.Errorf("缺少 finishReason: %s", text)
	}
}

// 端到端：OpenAI 客户端 → Gemini 上游。
func TestEndToEndOpenAIClientToGeminiProvider(t *testing.T) {
	var upstreamBody map[string]any
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&upstreamBody)
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "data: {\"modelVersion\":\"gemini-x\",\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"来自 Gemini\"}]}}]}\n\n")
		_, _ = io.WriteString(w, "data: {\"candidates\":[{\"finishReason\":\"STOP\"}],\"usageMetadata\":{\"promptTokenCount\":3,\"candidatesTokenCount\":5,\"totalTokenCount\":8}}\n\n")
	}))
	defer upstream.Close()

	cfgStore, _, _, srv := newSandboxServer(t)
	configureProvider(t, cfgStore, model.ProtocolGeminiGenerateContent, upstream.URL, "gemini-x")

	port, err := srv.Start(8414)
	if err != nil {
		t.Fatalf("start proxy: %v", err)
	}
	defer srv.Stop()

	resp, err := http.Post(
		fmt.Sprintf("http://127.0.0.1:%d/v1/chat/completions", port),
		"application/json",
		strings.NewReader(`{"model":"studio-custom-model","stream":true,"messages":[{"role":"user","content":"hi"}]}`),
	)
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, string(raw))
	}
	if upstreamBody["contents"] == nil {
		t.Errorf("上游未收到 Gemini contents: %+v", upstreamBody)
	}
	if _, ok := upstreamBody["messages"]; ok {
		t.Errorf("上游不应收到 OpenAI messages")
	}
	text := string(raw)
	if !strings.Contains(text, `"chat.completion.chunk"`) || !strings.Contains(text, "来自 Gemini") {
		t.Fatalf("下游未收到 OpenAI 分片: %s", text)
	}
	if !strings.Contains(text, `"total_tokens":8`) {
		t.Errorf("下游缺少 usage: %s", text)
	}
}

// 端到端：Anthropic 客户端（/v1/messages） → OpenAI 上游。
func TestEndToEndAnthropicClientToOpenAIProvider(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "data: {\"model\":\"provider-model-1\",\"choices\":[{\"index\":0,\"delta\":{\"content\":\"hello\"}}]}\n\n")
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"stop\"}],\"usage\":{\"prompt_tokens\":2,\"completion_tokens\":3,\"total_tokens\":5}}\n\n")
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer upstream.Close()

	cfgStore, _, _, srv := newSandboxServer(t)
	configureProvider(t, cfgStore, model.ProtocolOpenAIChatCompletions, upstream.URL, "provider-model-1")

	port, err := srv.Start(8415)
	if err != nil {
		t.Fatalf("start proxy: %v", err)
	}
	defer srv.Stop()

	resp, err := http.Post(
		fmt.Sprintf("http://127.0.0.1:%d/v1/messages", port),
		"application/json",
		strings.NewReader(`{"model":"studio-custom-model","stream":true,"max_tokens":64,"messages":[{"role":"user","content":"hi"}]}`),
	)
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, string(raw))
	}
	text := string(raw)
	for _, marker := range []string{"event: message_start", "content_block_delta", "text_delta", "event: message_stop"} {
		if !strings.Contains(text, marker) {
			t.Errorf("下游缺少 Anthropic 事件 %q: %s", marker, text)
		}
	}
	if strings.Contains(text, `"delta":{"content"`) {
		t.Errorf("下游不应出现 OpenAI delta 结构: %s", text)
	}
}

// 端到端：Gemini 客户端 → OpenAI Responses 上游。
func TestEndToEndGeminiClientToResponsesProvider(t *testing.T) {
	var upstreamBody map[string]any
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&upstreamBody)
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "event: response.created\ndata: {\"type\":\"response.created\",\"response\":{\"model\":\"resp-model\"}}\n\n")
		_, _ = io.WriteString(w, "event: response.output_text.delta\ndata: {\"type\":\"response.output_text.delta\",\"delta\":\"来自 Responses\"}\n\n")
		_, _ = io.WriteString(w, "event: response.completed\ndata: {\"type\":\"response.completed\",\"response\":{\"usage\":{\"input_tokens\":5,\"output_tokens\":6,\"total_tokens\":11}}}\n\n")
	}))
	defer upstream.Close()

	cfgStore, _, _, srv := newSandboxServer(t)
	configureProvider(t, cfgStore, model.ProtocolOpenAIResponses, upstream.URL, "resp-model")

	port, err := srv.Start(8416)
	if err != nil {
		t.Fatalf("start proxy: %v", err)
	}
	defer srv.Stop()

	resp, err := http.Post(
		fmt.Sprintf("http://127.0.0.1:%d/v1internal/abc:streamGenerateContent", port),
		"application/json",
		strings.NewReader(`{"model":"studio-custom-model","stream":true,"request":{"contents":[{"role":"user","parts":[{"text":"hi"}]}]}}`),
	)
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, string(raw))
	}
	if upstreamBody["input"] == nil {
		t.Errorf("上游未收到 Responses input: %+v", upstreamBody)
	}
	if _, ok := upstreamBody["messages"]; ok {
		t.Errorf("上游不应收到 OpenAI messages")
	}
	text := string(raw)
	if !strings.Contains(text, "来自 Responses") || !strings.Contains(text, `"candidates"`) {
		t.Fatalf("下游未收到 Gemini 帧: %s", text)
	}
	if !strings.Contains(text, `"totalTokenCount":11`) {
		t.Errorf("下游缺少 usage: %s", text)
	}
}

// 端到端：Responses 客户端（/v1/responses） → OpenAI Chat 上游。
func TestEndToEndResponsesClientToOpenAIProvider(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "data: {\"model\":\"provider-model-1\",\"choices\":[{\"index\":0,\"delta\":{\"content\":\"hi there\"}}]}\n\n")
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"stop\"}],\"usage\":{\"prompt_tokens\":2,\"completion_tokens\":2,\"total_tokens\":4}}\n\n")
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer upstream.Close()

	cfgStore, _, _, srv := newSandboxServer(t)
	configureProvider(t, cfgStore, model.ProtocolOpenAIChatCompletions, upstream.URL, "provider-model-1")

	port, err := srv.Start(8417)
	if err != nil {
		t.Fatalf("start proxy: %v", err)
	}
	defer srv.Stop()

	resp, err := http.Post(
		fmt.Sprintf("http://127.0.0.1:%d/v1/responses", port),
		"application/json",
		strings.NewReader(`{"model":"studio-custom-model","stream":true,"input":[{"role":"user","content":[{"type":"input_text","text":"hi"}]}]}`),
	)
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, string(raw))
	}
	text := string(raw)
	for _, marker := range []string{"response.output_item.added", "response.output_text.delta", "response.completed", "hi there"} {
		if !strings.Contains(text, marker) {
			t.Errorf("下游缺少 Responses 事件 %q: %s", marker, text)
		}
	}
	if strings.Contains(text, "chat.completion.chunk") {
		t.Errorf("下游不应出现 OpenAI Chat 分片: %s", text)
	}
}

// 端到端：Gemini 客户端请求生图 → OpenAI /images/generations。
func TestEndToEndGeminiClientImageGeneration(t *testing.T) {
	var gotPath string
	var upstreamBody map[string]any
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&upstreamBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"data":[{"b64_json":"QUJD"}]}`)
	}))
	defer upstream.Close()

	cfgStore, _, _, srv := newSandboxServer(t)
	configureProvider(t, cfgStore, model.ProtocolOpenAIChatCompletions, upstream.URL, "dall-e-3")

	port, err := srv.Start(8418)
	if err != nil {
		t.Fatalf("start proxy: %v", err)
	}
	defer srv.Stop()

	body := `{"model":"studio-custom-model","stream":false,"request":{
		"contents":[{"role":"user","parts":[{"text":"一只猫"}]}],
		"generationConfig":{"responseModalities":["IMAGE"]}}}`
	resp, err := http.Post(
		fmt.Sprintf("http://127.0.0.1:%d/v1internal/abc:generateContent", port),
		"application/json",
		strings.NewReader(body),
	)
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, string(raw))
	}
	if gotPath != "/images/generations" {
		t.Errorf("上游路径 = %q, want /images/generations", gotPath)
	}
	if upstreamBody["prompt"] != "一只猫" {
		t.Errorf("上游 prompt = %v", upstreamBody["prompt"])
	}
	if upstreamBody["model"] != "dall-e-3" {
		t.Errorf("上游 model = %v", upstreamBody["model"])
	}
	text := string(raw)
	if !strings.Contains(text, `"inlineData"`) || !strings.Contains(text, `"data":"QUJD"`) {
		t.Fatalf("下游未收到内联图片: %s", text)
	}
}
