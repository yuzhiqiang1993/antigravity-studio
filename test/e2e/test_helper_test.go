package e2e

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/service"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

// ProjectRoot 获取 Go 目标项目根目录
func ProjectRoot() string {
	return "/Users/fixture/workspace/personal/antigravity-studio-core-go"
}

// ReferenceRoot 获取 Kotlin/CMP 参考项目根目录
func ReferenceRoot() string {
	return "/Users/fixture/workspace/personal/antigravity-studio-core"
}

// setupTestSandbox 创建完全隔离的测试沙箱环境，隔离配置与 SQLite 数据库
func setupTestSandbox(t *testing.T) (string, func()) {
	t.Helper()
	tmpDir, err := os.MkdirTemp("", "agy_e2e_sandbox_*")
	if err != nil {
		t.Fatalf("无法创建测试临时沙箱: %v", err)
	}

	// 改变 HOME 环境变量，重定向 GetAppDataDir 与 GetLegacyActivityDBPath
	origHome := os.Getenv("HOME")
	t.Setenv("HOME", tmpDir)

	// 系统级环境变量读写会调用 launchctl / setx，CI 与沙箱环境无权限时必然失败。
	// 这里统一替换为内存实现，覆盖全部走宿主注入链路的用例。
	host.SetSystemEnvHooksForTest(
		func() string { return "" },
		func(string) error { return nil },
		func() error { return nil },
	)
	t.Cleanup(func() { host.SetSystemEnvHooksForTest(nil, nil, nil) })

	appDataDir := filepath.Join(tmpDir, "Library", "Application Support", "Antigravity Studio")
	if err := os.MkdirAll(appDataDir, 0755); err != nil {
		t.Fatalf("无法创建沙箱 AppDataDir: %v", err)
	}

	// 收据仓储是进程级单例，首次调用即绑定当时的 AppDataDir。
	// 每个用例都必须重新绑定到自己的沙箱，否则收据会串到上一个用例的目录。
	host.SetDefaultOwnershipStoreForTest(host.NewHostOwnershipStore(appDataDir))

	geminiDir := filepath.Join(tmpDir, ".gemini", "antigravity")
	if err := os.MkdirAll(geminiDir, 0755); err != nil {
		t.Fatalf("无法创建沙箱 GeminiDir: %v", err)
	}

	cleanup := func() {
		_ = os.Setenv("HOME", origHome)
		_ = os.RemoveAll(tmpDir)
	}
	return tmpDir, cleanup
}

// createSampleAccounts 创建一批测试账号数据
func createSampleAccounts(count int) []model.AccountInfo {
	accounts := make([]model.AccountInfo, count)
	for i := 0; i < count; i++ {
		email := fmt.Sprintf("dev_tester_%02d@example.com", i+1)
		accID := fmt.Sprintf("acc_%04d", i+1)
		tier := "PRO"
		if i%3 == 1 {
			tier = "FREE"
		} else if i%3 == 2 {
			tier = "ULTRA"
		}

		accounts[i] = model.AccountInfo{
			ID: accID,
			Profile: model.AccountProfile{
				Email:     email,
				Name:      fmt.Sprintf("Tester %d", i+1),
				AvatarURL: "https://example.com/avatar.png",
				Tier:      tier,
			},
			Tokens: model.OAuthTokens{
				AccessToken:     fmt.Sprintf("access_token_%04d", i+1),
				RefreshToken:    fmt.Sprintf("refresh_token_%04d", i+1),
				ExpiryTimestamp: time.Now().Add(24 * time.Hour).UnixMilli(),
				TokenType:       "Bearer",
			},
			IsActive:        i == 0, // 默认第一个为主账号
			IsPinned:        i == 0,
			SortOrder:       i,
			Status:          "ACTIVE",
			AddedAt:         time.Now().UnixMilli(),
			LastRefreshedAt: time.Now().UnixMilli(),
			GeminiStatus:    "AVAILABLE",
			ClaudeStatus:    "AVAILABLE",
		}
	}
	return accounts
}

// createSampleQuotas 为测试账号生成配额快照
func createSampleQuotas(accounts []model.AccountInfo) map[string]model.AccountQuotaSnapshot {
	quotas := make(map[string]model.AccountQuotaSnapshot)
	for _, acc := range accounts {
		quotas[acc.ID] = model.AccountQuotaSnapshot{
			AccountID: acc.ID,
			Email:     acc.Profile.Email,
			FetchedAt: time.Now().UnixMilli(),
			Tier:      acc.Profile.Tier,
			IsPro:     acc.Profile.Tier == "PRO",
			Models: []model.ModelQuotaInfo{
				{
					ID:                "gemini-2.5-pro",
					DisplayName:       "Gemini 2.5 Pro",
					Window:            "5h",
					RemainingFraction: 0.85,
					Percentage:        85,
					IsExhausted:       false,
				},
				{
					ID:                "claude-3-7-sonnet",
					DisplayName:       "Claude 3.7 Sonnet",
					Window:            "weekly",
					RemainingFraction: 0.45,
					Percentage:        45,
					IsExhausted:       false,
				},
			},
		}
	}
	return quotas
}

// findFreePort 动态寻找一个未被占用的本地空闲端口
func findFreePort(t *testing.T) int {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("寻找空闲端口失败: %v", err)
	}
	defer listener.Close()
	return listener.Addr().(*net.TCPAddr).Port
}

// setupTestEnvironment 快速搭建完整的全套核心组件实例
func setupTestEnvironment(t *testing.T) (
	*store.ConfigStore,
	*store.AccountStore,
	*store.ActivityStore,
	*pool.AccountPool,
	*proxy.Server,
	*service.StudioService,
	func(),
) {
	t.Helper()
	tmpDir, cleanupSandbox := setupTestSandbox(t)

	cfgStore, err := store.NewConfigStore()
	if err != nil {
		cleanupSandbox()
		t.Fatalf("初始化 ConfigStore 失败: %v", err)
	}

	accStore, err := store.NewAccountStore()
	if err != nil {
		cleanupSandbox()
		t.Fatalf("初始化 AccountStore 失败: %v", err)
	}

	// 注入基础账号
	sampleAccs := createSampleAccounts(5)
	if err := accStore.SaveAccounts(sampleAccs); err != nil {
		cleanupSandbox()
		t.Fatalf("保存初始账号失败: %v", err)
	}

	// 写入初始配额快照
	sampleQuotas := createSampleQuotas(sampleAccs)
	qData := model.QuotasData{
		Version:   1,
		Snapshots: sampleQuotas,
	}
	qBytes, _ := json.MarshalIndent(qData, "", "    ")
	_ = os.WriteFile(filepath.Join(tmpDir, "Library", "Application Support", "Antigravity Studio", "quotas.v1.json"), qBytes, 0644)
	_ = accStore.ReloadQuotas()

	actStore, err := store.NewActivityStore()
	if err != nil {
		cleanupSandbox()
		t.Fatalf("初始化 ActivityStore 失败: %v", err)
	}

	// 启动隔离的 mock 上游供代理转发、流式打点以及配额同步
	mockUpstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "loadCodeAssist") {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"cloudaicompanionProject":"test-project","tier":"TIER_PRO"}`)
			return
		}
		if strings.Contains(r.URL.Path, "retrieveUserQuotaSummary") {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"userQuotaSummary":{"quotaGroups":[]}}`)
			return
		}
		if strings.Contains(r.URL.Path, "fetchAvailableModels") {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"models":[]}`)
			return
		}

		body, _ := io.ReadAll(r.Body)
		isStream := strings.Contains(string(body), `"stream":true`) || strings.Contains(string(body), `"stream": true`)
		if isStream {
			w.Header().Set("Content-Type", "text/event-stream")
			w.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(w, "data: {\"model\":\"gemini-2.5-pro\",\"choices\":[{\"delta\":{\"content\":\"mock chunk\"}}]}\n\n")
			_, _ = io.WriteString(w, "data: {\"usage\":{\"prompt_tokens\":10,\"completion_tokens\":5,\"total_tokens\":15}}\n\n")
			_, _ = io.WriteString(w, "data: [DONE]\n\n")
		} else {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(w, `{"id":"chatcmpl-test","choices":[{"message":{"role":"assistant","content":"mock reply"}}],"usage":{"prompt_tokens":10,"completion_tokens":5,"total_tokens":15}}`)
		}
	}))
	t.Setenv("ANTIGRAVITY_CLOUD_CODE_URL", mockUpstream.URL)

	bindId := "mock-global-binding"
	cfg := cfgStore.Get()
	cfg.Providers = []model.Provider{
		{
			ID:       "mock-prov-global",
			Name:     "Mock Provider",
			BaseURL:  mockUpstream.URL,
			Protocol: model.ProtocolOpenAIChatCompletions,
			Enabled:  true,
		},
	}
	cfg.ProviderModelBindings = []model.ProviderModelBinding{
		{
			BindingID:        bindId,
			ProviderConfigID: "mock-prov-global",
			ProviderModelID:  "gemini-2.5-pro",
			ProviderVendor:   "mock",
			DisplayName:      "Gemini 2.5 Pro",
			Enabled:          true,
		},
	}
	cfg.ModelRouteVariants = []model.ModelRouteVariant{
		{
			VariantID:      "gemini-2.5-pro",
			BindingID:      &bindId,
			CatalogModelID: "gemini-2.5-pro",
			RuntimeModelID: "gemini-2.5-pro",
			DisplayName:    "Gemini 2.5 Pro",
			Kind:           model.ModelVariantDirect,
			Enabled:        true,
		},
	}
	_ = cfgStore.Save(cfg)

	accPool := pool.NewAccountPool(accStore)
	proxySrv := proxy.NewServer(cfgStore, accStore, actStore, accPool, nil)
	studioSvc := service.NewStudioService(cfgStore, accStore, actStore, accPool, proxySrv)

	cleanup := func() {
		mockUpstream.Close()
		studioSvc.Close()
		_ = proxySrv.Stop()
		_ = actStore.Close()
		cleanupSandbox()
	}

	return cfgStore, accStore, actStore, accPool, proxySrv, studioSvc, cleanup
}

// waitForPortReady 等待本地端口开放
func waitForPortReady(port int, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 50*time.Millisecond)
		if err == nil {
			conn.Close()
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}
	return false
}

// readProjectFile 读取目标项目内的文本文件
func readProjectFile(t *testing.T, relPath string) string {
	t.Helper()
	absPath := filepath.Join(ProjectRoot(), relPath)
	data, err := os.ReadFile(absPath)
	if err != nil {
		t.Fatalf("读取文件失败 [%s]: %v", relPath, err)
	}
	return string(data)
}

// containsQuotedToken 判定源码中是否存在该字面量，兼容单引号与双引号两种写法。
//
// 前端经 Prettier 格式化后引号风格可能变化（'x' <-> "x"），
// 契约断言应只关心标识符本身，避免因格式化产生假失败。
func containsQuotedToken(content, token string) bool {
	return strings.Contains(content, "'"+token+"'") || strings.Contains(content, "\""+token+"\"")
}
