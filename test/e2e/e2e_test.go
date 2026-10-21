package e2e

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// TestE2E_CoreProxyAndForwardingPipeline 端到端完整链路冒烟测试：
// 1. 代理服务动态端口启动与 /health 探活
// 2. 自定义 BYOK 路由与协议转换
// 3. 上游 Mock 响应与报文接收
// 4. SQLite activity_logs 本地持久化与 Token 记录
func TestE2E_CoreProxyAndForwardingPipeline(t *testing.T) {
	cfgStore, accStore, actStore, accPool, proxySrv, _, cleanup := setupTestEnvironment(t)
	defer cleanup()

	port := findFreePort(t)
	boundPort, err := proxySrv.Start(port)
	if err != nil {
		t.Fatalf("Proxy start failed: %v", err)
	}
	defer proxySrv.Stop()
	waitForPortReady(boundPort, 2*time.Second)

	// 1. 探活健康检查
	resp, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/health", boundPort))
	if err != nil {
		t.Fatalf("GET /health failed: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Errorf("Expected health check 200, got %d", resp.StatusCode)
	}
	resp.Body.Close()

	// 2. 发起真实聊天补全请求
	reqBody := `{"model":"gemini-2.5-pro","messages":[{"role":"user","content":"hello world"}]}`
	req, _ := http.NewRequest("POST", fmt.Sprintf("http://127.0.0.1:%d/v1/chat/completions", boundPort), strings.NewReader(reqBody))
	req.Header.Set("Content-Type", "application/json")

	chatResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST /v1/chat/completions failed: %v", err)
	}
	defer chatResp.Body.Close()

	if chatResp.StatusCode != http.StatusOK {
		t.Errorf("Expected 200 OK, got %d", chatResp.StatusCode)
	}
	bodyBytes, _ := io.ReadAll(chatResp.Body)
	if !strings.Contains(string(bodyBytes), "mock reply") {
		t.Errorf("Expected mock reply in response, got %s", string(bodyBytes))
	}

	// 3. 校验活动日志是否异步准确落盘至 SQLite
	var logFound bool
	for i := 0; i < 20; i++ {
		page, qErr := actStore.QueryLogs(1, 10, "", "", 200)
		if qErr == nil && page.Total > 0 {
			logFound = true
			if page.Items[0].ModelID == nil || *page.Items[0].ModelID != "gemini-2.5-pro" {
				t.Errorf("Expected log model 'gemini-2.5-pro', got %v", page.Items[0].ModelID)
			}
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !logFound {
		t.Errorf("Expected activity log to be persisted in SQLite")
	}

	_ = cfgStore
	_ = accStore
	_ = accPool
}

// TestE2E_StudioService_Facade 验证 RPC 服务外观各核心功能协同工作
func TestE2E_StudioService_Facade(t *testing.T) {
	_, _, _, _, _, studioSvc, cleanup := setupTestEnvironment(t)
	defer cleanup()

	// 1. GetOverviewData
	overview, err := studioSvc.GetOverviewData()
	if err != nil {
		t.Fatalf("GetOverviewData failed: %v", err)
	}
	if overview == nil || len(overview.Hosts) == 0 {
		t.Errorf("Expected non-empty hosts in overview data")
	}

	// 2. GetHosts
	hosts := studioSvc.GetHosts()
	if len(hosts) != 4 {
		t.Errorf("Expected 4 core hosts, got %d", len(hosts))
	}

	// 3. Config 读写
	cfg := studioSvc.GetConfig()
	if cfg.ProxyPort <= 0 {
		t.Errorf("Expected valid ProxyPort, got %d", cfg.ProxyPort)
	}
	cfg.Language = "zh-CN"
	if err := studioSvc.SaveConfig(cfg); err != nil {
		t.Fatalf("SaveConfig failed: %v", err)
	}
	if studioSvc.GetConfig().Language != "zh-CN" {
		t.Errorf("Expected Language 'zh-CN'")
	}

	// 4. 账号 CRUD
	accs := studioSvc.GetAccounts()
	if len(accs) == 0 {
		t.Errorf("Expected at least 1 account in test environment")
	}
}

// TestE2E_AccountPool_FailoverStrategy 验证 429 故障转移切号接力链路
func TestE2E_AccountPool_FailoverStrategy(t *testing.T) {
	cfgStore, accStore, actStore, accPool, proxySrv, _, cleanup := setupTestEnvironment(t)
	defer cleanup()

	acc1 := model.AccountInfo{
		ID:       "acc_failover_1",
		Profile:  model.AccountProfile{Email: "primary@example.com"},
		Tokens:   model.OAuthTokens{AccessToken: "tok_1"},
		IsActive: true,
		Status:   model.AccountStatusActive,
	}
	acc2 := model.AccountInfo{
		ID:       "acc_failover_2",
		Profile:  model.AccountProfile{Email: "backup@example.com"},
		Tokens:   model.OAuthTokens{AccessToken: "tok_2"},
		IsActive: false,
		Status:   model.AccountStatusActive,
	}
	_ = accStore.SaveAccounts([]model.AccountInfo{acc1, acc2})

	port := findFreePort(t)
	boundPort, err := proxySrv.Start(port)
	if err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	defer proxySrv.Stop()
	waitForPortReady(boundPort, 2*time.Second)

	// Mock 上游：收到 primary 返回 429，收到 backup 返回 200
	mockUpstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		if strings.Contains(auth, "tok_1") {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = io.WriteString(w, `{"error":{"message":"RESOURCE_EXHAUSTED"}}`)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, `{"candidates":[{"content":{"parts":[{"text":"relay success"}]}}]}`)
	}))
	defer mockUpstream.Close()

	t.Setenv("ANTIGRAVITY_CLOUD_CODE_URL", mockUpstream.URL)

	req, _ := http.NewRequest("POST", fmt.Sprintf("http://127.0.0.1:%d/v1internal:generateContent", boundPort), strings.NewReader(`{"contents":[]}`))
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("Request failed: %v", err)
	}
	defer resp.Body.Close()

	// 校验接力成功返回 200
	if resp.StatusCode != http.StatusOK {
		t.Errorf("Expected 200 OK after relay, got %d", resp.StatusCode)
	}

	_ = cfgStore
	_ = actStore
	_ = accPool
}
