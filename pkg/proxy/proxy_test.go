package proxy_test

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

// 1. 测试端口顺延容灾与 /health 端点契约 (含 product 标识与 HEAD 请求)
func TestPortFailoverAndHealthDetection(t *testing.T) {
	// 占用测试起始端口
	occupiedListener, err := net.Listen("tcp", "127.0.0.1:8350")
	if err != nil {
		t.Fatalf("Failed to occupy test port: %v", err)
	}
	defer occupiedListener.Close()

	cfgStore, _ := store.NewConfigStore()
	accStore, _ := store.NewAccountStore()
	actStore, _ := store.NewActivityStore()
	defer actStore.Close()
	accPool := pool.NewAccountPool(accStore)

	server := proxy.NewServer(cfgStore, accStore, actStore, accPool, nil)

	// 启动期望端口 8350，验证自动顺延至 8351
	boundPort, err := server.Start(8350)
	if err != nil {
		t.Fatalf("Start proxy failed: %v", err)
	}
	defer server.Stop()

	if boundPort != 8351 {
		t.Errorf("Expected bound port to failover to 8351, got %d", boundPort)
	}

	// 探测 /health 端点
	healthURL := fmt.Sprintf("http://127.0.0.1:%d/health", boundPort)
	resp, err := http.Get(healthURL)
	if err != nil {
		t.Fatalf("GET /health failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("Expected 200 OK, got %d", resp.StatusCode)
	}

	var data map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		t.Fatalf("Decode health JSON failed: %v", err)
	}

	if data["product"] != "antigravity-studio" {
		t.Errorf("Expected product 'antigravity-studio', got %v", data["product"])
	}
	if data["status"] != "ok" {
		t.Errorf("Expected status 'ok', got %v", data["status"])
	}
	if data["version"] != model.AppVersion {
		t.Errorf("Expected version %q, got %v", model.AppVersion, data["version"])
	}

	// 探测 HEAD /health
	headResp, err := http.Head(healthURL)
	if err != nil {
		t.Fatalf("HEAD /health failed: %v", err)
	}
	defer headResp.Body.Close()
	if headResp.StatusCode != http.StatusOK {
		t.Errorf("Expected HEAD 200 OK, got %d", headResp.StatusCode)
	}
	body, _ := io.ReadAll(headResp.Body)
	if len(body) != 0 {
		t.Errorf("Expected empty body for HEAD, got %d bytes", len(body))
	}

	// 探测 IsStudioProxyServing 探针
	if !proxy.IsStudioProxyServing(boundPort) {
		t.Errorf("IsStudioProxyServing returned false for running studio proxy on port %d", boundPort)
	}
	if proxy.IsStudioProxyServing(8350) {
		t.Errorf("IsStudioProxyServing returned true for non-studio listener on 8350")
	}
}

// 2. 测试路径规范化清洗与内部哈希剥离
func TestPathNormalization(t *testing.T) {
	cases := []struct {
		input    string
		expected string
	}{
		{"/dummy_path_padding/v1/models", "/v1/models"},
		{"/dummy_path_padding", "/"},
		{"/v1internal/abc-xyz-123/v1/chat/completions", "/v1/chat/completions"},
		{"/v1internal/hash123/generateContent", "/generateContent"},
		{"/v1/chat/completions", "/v1/chat/completions"},
		{"", "/"},
	}

	for _, c := range cases {
		actual := proxy.NormalizeProxyPath(c.input)
		if actual != c.expected {
			t.Errorf("NormalizeProxyPath(%q) = %q, expected %q", c.input, actual, c.expected)
		}
	}
}

// 3. 测试 Speed Metrics Version 5 TPS 计算与不可测原因门槛
func TestSpeedMetricsVersion5Calculation(t *testing.T) {
	firstTokenMs := int64(500)
	lastTokenMs := int64(1500)
	durationMs := int64(1600)

	// 标准流式场景: (100 - 10) * 1000 / (1500 - 500) = 90.0 TPS
	res := proxy.CalculateSpeedMetrics(100, 10, &firstTokenMs, &lastTokenMs, durationMs, true, 5)
	if res.UnmeasurableReason != nil {
		t.Fatalf("Expected measurable, got unmeasurable reason: %s", *res.UnmeasurableReason)
	}
	if res.TokensPerSecond == nil || math.Abs(*res.TokensPerSecond-90.0) > 0.01 {
		t.Errorf("Expected 90.0 TPS, got %v", res.TokensPerSecond)
	}
	if res.GenerationDurationMs == nil || *res.GenerationDurationMs != 1000 {
		t.Errorf("Expected 1000ms gen duration, got %v", res.GenerationDurationMs)
	}

	// 非流式 -> non_streaming
	resNonStream := proxy.CalculateSpeedMetrics(100, 10, &firstTokenMs, &lastTokenMs, durationMs, false, 5)
	if resNonStream.UnmeasurableReason == nil || *resNonStream.UnmeasurableReason != proxy.ReasonNonStreaming {
		t.Errorf("Expected non_streaming reason, got %+v", resNonStream)
	}

	// 跨度过短 (<150ms) -> buffered_burst
	shortLastMs := int64(550) // 50ms 跨度
	resBurst := proxy.CalculateSpeedMetrics(100, 10, &firstTokenMs, &shortLastMs, durationMs, true, 5)
	if resBurst.UnmeasurableReason == nil || *resBurst.UnmeasurableReason != proxy.ReasonBufferedBurst {
		t.Errorf("Expected buffered_burst for short duration, got %+v", resBurst)
	}

	// 速率异常 (>1200 TPS) -> buffered_burst
	highTokens := 2000
	fastLastMs := int64(660) // 160ms 生成 1990 tokens => ~12437 TPS
	resTooFast := proxy.CalculateSpeedMetrics(highTokens, 10, &firstTokenMs, &fastLastMs, durationMs, true, 5)
	if resTooFast.UnmeasurableReason == nil || *resTooFast.UnmeasurableReason != proxy.ReasonBufferedBurst {
		t.Errorf("Expected buffered_burst for >1200 TPS, got %+v", resTooFast)
	}

	// 单 Chunk / 无后续 Token -> single_chunk
	resSingle := proxy.CalculateSpeedMetrics(10, 10, &firstTokenMs, &lastTokenMs, durationMs, true, 1)
	if resSingle.UnmeasurableReason == nil || *resSingle.UnmeasurableReason != proxy.ReasonSingleChunk {
		t.Errorf("Expected single_chunk reason, got %+v", resSingle)
	}

	// 缺失观测数据 -> missing_observation
	resMissing := proxy.CalculateSpeedMetrics(100, 10, nil, &lastTokenMs, durationMs, true, 5)
	if resMissing.UnmeasurableReason == nil || *resMissing.UnmeasurableReason != proxy.ReasonMissingObservation {
		t.Errorf("Expected missing_observation reason, got %+v", resMissing)
	}
}

// 4. 测试 SSE 观测器跨 TCP 分片的 UTF-8 双换行切帧与中文乱码防护
func TestSSEStreamObserverUTF8Boundary(t *testing.T) {
	observer := proxy.NewStreamObserver(nil)

	// 构造中文字符串，"你好世界" 每个汉字 3 字节 UTF-8
	// "你" 编码为: 0xE4, 0xBD, 0xA0
	// 模拟 TCP 读包在 "你" 的第 2 字节处被切断
	chunk1 := []byte("data: {\"choices\":[{\"delta\":{\"content\":\"\xe4\xbd")
	chunk2 := []byte("\xa0好世界\"}}]}\n\ndata: [DONE]\n\n")

	if err := observer.FeedBytes(chunk1); err != nil {
		t.Fatalf("FeedBytes chunk1 failed: %v", err)
	}
	if err := observer.FeedBytes(chunk2); err != nil {
		t.Fatalf("FeedBytes chunk2 failed: %v", err)
	}

	metrics := observer.Finalize(500, http.StatusOK)
	if metrics == nil {
		t.Fatalf("Finalize returned nil metrics")
	}
	if metrics.PerformanceOutputTokens <= 0 {
		t.Errorf("Expected positive performance tokens, got %d", metrics.PerformanceOutputTokens)
	}
}

// 5. 测试客户端来源探测
func TestClientSourceDetection(t *testing.T) {
	reqIDE, _ := http.NewRequest("GET", "/", nil)
	reqIDE.Header.Set("x-codeium-csrf-token", "token123")
	if src := proxy.DetectClientSource(reqIDE); src != "Antigravity IDE" {
		t.Errorf("Expected 'Antigravity IDE', got %s", src)
	}

	reqJB, _ := http.NewRequest("GET", "/", nil)
	reqJB.Header.Set("X-Antigravity-Client", "JetBrains")
	if src := proxy.DetectClientSource(reqJB); src != "JetBrains" {
		t.Errorf("Expected 'JetBrains', got %s", src)
	}

	reqCursor, _ := http.NewRequest("GET", "/", nil)
	reqCursor.Header.Set("User-Agent", "Mozilla/5.0 Cursor/0.45.1")
	if src := proxy.DetectClientSource(reqCursor); src != "Cursor" {
		t.Errorf("Expected 'Cursor', got %s", src)
	}

	reqVSCode, _ := http.NewRequest("GET", "/", nil)
	reqVSCode.Header.Set("User-Agent", "Mozilla/5.0 Code/1.96.2")
	if src := proxy.DetectClientSource(reqVSCode); src != "VS Code" {
		t.Errorf("Expected 'VS Code', got %s", src)
	}

	// 2.0 桌面宿主与 IDE/CLI 必须区分：否则拓扑左列会点亮错误的宿主胶囊
	reqApp, _ := http.NewRequest("GET", "/", nil)
	reqApp.Header.Set("User-Agent", "antigravity/2.24.0")
	if src := proxy.DetectClientSource(reqApp); src != "Antigravity 2.0" {
		t.Errorf("Expected 'Antigravity 2.0', got %s", src)
	}

	reqIdeUA, _ := http.NewRequest("GET", "/", nil)
	reqIdeUA.Header.Set("User-Agent", "antigravity/2.24.0 google-api-nodejs-client/9.15.1")
	if src := proxy.DetectClientSource(reqIdeUA); src != "Antigravity IDE" {
		t.Errorf("Expected 'Antigravity IDE', got %s", src)
	}

	// Antigravity IDE 基于 VS Code 内核，UA 可能同时带 Code/<version>。
	// IDE 专属特征必须优先于 Code/ 宽匹配。
	reqIdeWithCode, _ := http.NewRequest("GET", "/", nil)
	reqIdeWithCode.Header.Set("User-Agent", "Antigravity/1.107.0 (Macintosh; Intel Mac OS X 10_15_7) Code/1.107.0 google-api-nodejs-client/9.15.1")
	if src := proxy.DetectClientSource(reqIdeWithCode); src != "Antigravity IDE" {
		t.Errorf("Expected 'Antigravity IDE' for IDE UA containing Code/, got %s", src)
	}

	reqCLI, _ := http.NewRequest("GET", "/", nil)
	reqCLI.Header.Set("User-Agent", "agy/1.8.2 (darwin/arm64)")
	if src := proxy.DetectClientSource(reqCLI); src != "Antigravity CLI" {
		t.Errorf("Expected 'Antigravity CLI', got %s", src)
	}

	reqPlugin, _ := http.NewRequest("GET", "/", nil)
	reqPlugin.Header.Set("User-Agent", "antigravity/cockpit/1.7.0")
	if src := proxy.DetectClientSource(reqPlugin); src != "Cockpit Plugin" {
		t.Errorf("Expected 'Cockpit Plugin', got %s", src)
	}
}

// 6. 测试反向代理完整生命周期与各端点调用
func TestProxyServerLifecycleAndEndpoints(t *testing.T) {
	// 使用沙箱数据目录，避免读写用户真实配置
	paths := store.NewAppDataPaths(t.TempDir())
	cfgStore, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatalf("Init config store failed: %v", err)
	}

	accStore, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatalf("Init account store failed: %v", err)
	}

	actStore, err := store.NewActivityStore(paths)
	if err != nil {
		t.Fatalf("Init activity store failed: %v", err)
	}
	defer actStore.Close()

	accPool := pool.NewAccountPool(accStore)
	accPool.SetConfigStore(cfgStore)

	var receivedEvents []model.TopologyEvent
	onEvent := func(e model.TopologyEvent) {
		receivedEvents = append(receivedEvents, e)
	}

	server := proxy.NewServer(cfgStore, accStore, actStore, accPool, onEvent)

	// 启动服务（指定测试端口 8399）
	port, err := server.Start(8399)
	if err != nil {
		t.Fatalf("Start proxy server failed: %v", err)
	}
	defer server.Stop()

	t.Logf("✅ 代理服务器启动成功，实际绑定端口: %d", port)

	// 1. 测试 /health 端点
	resp, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/health", port))
	if err != nil {
		t.Fatalf("GET /health failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("Expected status 200, got %d", resp.StatusCode)
	}
	var healthData map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&healthData)
	if healthData["product"] != "antigravity-studio" {
		t.Errorf("Expected product 'antigravity-studio', got %v", healthData["product"])
	}

	// 2. 测试 /v1/models 端点
	modelsResp, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/v1/models", port))
	if err != nil {
		t.Fatalf("GET /v1/models failed: %v", err)
	}
	defer modelsResp.Body.Close()

	if modelsResp.StatusCode != http.StatusOK {
		t.Errorf("Expected status 200, got %d", modelsResp.StatusCode)
	}

	// 3. 未配置 Provider 路由时，BYOK 端点必须明确报 404，而不是伪造成功响应
	chatBody := `{"model":"gemini-2.5-pro","messages":[{"role":"user","content":"hello"}]}`
	chatResp, err := http.Post(fmt.Sprintf("http://127.0.0.1:%d/v1/chat/completions", port), "application/json", strings.NewReader(chatBody))
	if err != nil {
		t.Fatalf("POST /v1/chat/completions failed: %v", err)
	}
	defer chatResp.Body.Close()

	if chatResp.StatusCode != http.StatusNotFound {
		t.Errorf("Expected 404 for unconfigured model route, got %d", chatResp.StatusCode)
	}
	notFoundBody, _ := io.ReadAll(chatResp.Body)
	if !strings.Contains(string(notFoundBody), "Provider") {
		t.Errorf("Expected explicit provider-route error, got %s", string(notFoundBody))
	}

	// 4. 真实转发链路（含流式）由 TestBYOKRealForwardEndToEnd 覆盖，
	//    这里只校验拓扑事件确实由真实请求触发
	time.Sleep(100 * time.Millisecond)
	if len(receivedEvents) == 0 {
		t.Errorf("Expected topology events to be emitted")
	}
}

// 7. 测试 StreamSSEThrough 包装流式直通
func TestStreamSSEThrough_Direct(t *testing.T) {
	rec := httptest.NewRecorder()
	sseInput := "data: {\"choices\":[{\"delta\":{\"content\":\"Chunk 1\"}}]}\n\n" +
		"data: {\"choices\":[{\"delta\":{\"content\":\"Chunk 2\"}}]}\n\n" +
		"data: [DONE]\n\n"

	chunkCount := 0
	metrics, err := proxy.StreamSSEThrough(rec, strings.NewReader(sseInput), func(tokens int, isFirst bool) {
		chunkCount++
	})
	if err != nil {
		t.Fatalf("StreamSSEThrough failed: %v", err)
	}
	if metrics == nil {
		t.Fatalf("Expected non-nil SSEMetrics")
	}
	if chunkCount != 2 {
		t.Errorf("Expected 2 chunk events, got %d", chunkCount)
	}
	if metrics.TotalTokens <= 0 {
		t.Errorf("Expected positive TotalTokens, got %d", metrics.TotalTokens)
	}
}

// 8. 测试 Google Cloud Code usageMetadata 与工具调用解析
func TestSSEObserver_UsageMetadataAndToolCall(t *testing.T) {
	observer := proxy.NewStreamObserver(nil)

	// 第一块包含文本与 functionCall
	chunk1 := []byte("data: {\"model\":\"gemini-2.5-pro\",\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"Calling tool\"},{\"functionCall\":{\"name\":\"search_web\"}}]}}]}\n\n")
	// 第二块包含 usageMetadata
	chunk2 := []byte("data: {\"usageMetadata\":{\"promptTokenCount\":15,\"candidatesTokenCount\":25,\"cachedContentTokenCount\":5,\"thoughtsTokenCount\":10,\"totalTokenCount\":45}}\n\ndata: [DONE]\n\n")

	_ = observer.FeedBytes(chunk1)
	_ = observer.FeedBytes(chunk2)

	metrics := observer.Finalize(300, http.StatusOK)
	if metrics == nil {
		t.Fatalf("Expected non-nil metrics")
	}

	// 对齐 CMP OfficialPassthroughUsage.parseGeminiUsage 规范：
	// promptTokenCount(15) 包含 cachedContentTokenCount(5)，纯输入需扣减缓存：15 - 5 = 10
	if metrics.InputTokens != 10 {
		t.Errorf("Expected 10 input tokens (15 - 5 cached), got %d", metrics.InputTokens)
	}
	if metrics.OutputTokens != 25 {
		t.Errorf("Expected 25 output tokens, got %d", metrics.OutputTokens)
	}
	if metrics.TotalTokens != 45 {
		t.Errorf("Expected 45 total tokens, got %d", metrics.TotalTokens)
	}
}

// 9. 测试非法端口输入时自动重置为 8321
func TestServer_PortValidation(t *testing.T) {
	cfgStore, _ := store.NewConfigStore()
	accStore, _ := store.NewAccountStore()
	actStore, _ := store.NewActivityStore()
	defer actStore.Close()
	accPool := pool.NewAccountPool(accStore)

	server := proxy.NewServer(cfgStore, accStore, actStore, accPool, nil)

	// 传入非法负端口 -1，应自动重置并绑定有效端口
	port, err := server.Start(-1)
	if err != nil {
		t.Fatalf("Start proxy with -1 failed: %v", err)
	}
	defer server.Stop()

	if port < 8321 || port > 8341 {
		t.Errorf("Expected port in range 8321..8341, got %d", port)
	}
}

// /v1/models 必须返回真实拼装的本地目录，而不是硬编码模型清单。
// 1:1 对齐 Kotlin `ProxyRouteRegistry.respondModelCatalog` 链路。
func TestV1ModelsReturnsRealAssembledCatalog(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	cfgStore, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatalf("Init config store failed: %v", err)
	}
	accStore, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatalf("Init account store failed: %v", err)
	}
	actStore, err := store.NewActivityStore(paths)
	if err != nil {
		t.Fatalf("Init activity store failed: %v", err)
	}
	defer actStore.Close()

	accPool := pool.NewAccountPool(accStore)
	accPool.SetConfigStore(cfgStore)

	srv := proxy.NewServer(cfgStore, accStore, actStore, accPool, nil)
	port, err := srv.Start(0)
	if err != nil {
		t.Fatalf("Start proxy failed: %v", err)
	}
	defer srv.Stop()

	// 沙箱内注入一条真实可路由的 BYOK 变体
	bindingID := "bind-real-1"
	cfg := cfgStore.Get()
	cfg.Providers = []model.Provider{{
		ID:       "prov-real",
		Name:     "Magpie",
		Protocol: model.ProtocolGeminiGenerateContent,
		Enabled:  true,
	}}
	cfg.ProviderModelBindings = []model.ProviderModelBinding{{
		BindingID:        bindingID,
		ProviderConfigID: "prov-real",
		ProviderModelID:  "gemini-2.5-pro",
		DisplayName:      "Magpie Gemini",
		Enabled:          true,
		Capabilities: model.ModelCapabilities{
			Roles:           []model.ModelRole{model.ModelRoleAgent},
			InputModalities: []model.ModelModality{model.ModelModalityText},
			Tools:           true,
		},
	}}
	cfg.ModelRouteVariants = []model.ModelRouteVariant{{
		VariantID:      "var-real-1",
		BindingID:      &bindingID,
		CatalogModelID: "models/magpie-gemini",
		RuntimeModelID: "magpie-gemini-rt",
		DisplayName:    "Magpie Gemini",
		Kind:           model.ModelVariantDirect,
		Enabled:        true,
	}}
	if err := cfgStore.Save(cfg); err != nil {
		t.Fatalf("Save config failed: %v", err)
	}

	resp, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/v1/models", port))
	if err != nil {
		t.Fatalf("GET /v1/models failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("期望 200，实际 %d", resp.StatusCode)
	}
	body, _ := io.ReadAll(resp.Body)
	raw := string(body)

	var root map[string]any
	if err := json.Unmarshal(body, &root); err != nil {
		t.Fatalf("响应不是合法 JSON: %v\n%s", err, raw)
	}
	models, ok := root["models"].([]any)
	if !ok {
		t.Fatalf("响应必须含数组形态 models: %s", raw)
	}
	if len(models) != 1 {
		t.Fatalf("应只包含注入的 1 个真实变体，实际 %d: %s", len(models), raw)
	}
	entry, _ := models[0].(map[string]any)
	if entry["catalogKey"] != "magpie-gemini" {
		t.Errorf("catalogKey 应为 magpie-gemini，实际 %v", entry["catalogKey"])
	}
	if entry["runtimeModelId"] != "magpie-gemini-rt" {
		t.Errorf("runtimeModelId 应为 magpie-gemini-rt，实际 %v", entry["runtimeModelId"])
	}
	if entry["providerModelId"] != "gemini-2.5-pro" {
		t.Errorf("providerModelId 应为 gemini-2.5-pro，实际 %v", entry["providerModelId"])
	}
	if entry["modelProvider"] != "MODEL_PROVIDER_GOOGLE" {
		t.Errorf("modelProvider 应为 MODEL_PROVIDER_GOOGLE，实际 %v", entry["modelProvider"])
	}

	// 硬编码遗留不得再出现
	for _, stale := range []string{"deepseek-reasoner", "o3-mini", "gemini-2.5-flash-thinking"} {
		if strings.Contains(raw, stale) {
			t.Errorf("响应不应再包含硬编码模型 %q: %s", stale, raw)
		}
	}
}

// 未配置任何变体时 /v1/models 必须返回空目录（对齐 includeTiered=false 早退分支）。
func TestV1ModelsEmptyCatalogWhenNoVariants(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	cfgStore, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatalf("Init config store failed: %v", err)
	}
	accStore, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatalf("Init account store failed: %v", err)
	}
	actStore, err := store.NewActivityStore(paths)
	if err != nil {
		t.Fatalf("Init activity store failed: %v", err)
	}
	defer actStore.Close()

	accPool := pool.NewAccountPool(accStore)
	accPool.SetConfigStore(cfgStore)

	srv := proxy.NewServer(cfgStore, accStore, actStore, accPool, nil)
	port, err := srv.Start(0)
	if err != nil {
		t.Fatalf("Start proxy failed: %v", err)
	}
	defer srv.Stop()

	resp, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/v1/models", port))
	if err != nil {
		t.Fatalf("GET /v1/models failed: %v", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	var root map[string]any
	if err := json.Unmarshal(body, &root); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	models, ok := root["models"].([]any)
	if !ok || len(models) != 0 {
		t.Fatalf("无变体时应返回空 models 数组，实际 %v", root["models"])
	}
}
