package service

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func setupTestStudioService(t *testing.T) (*StudioService, *store.AppDataPaths, func()) {
	t.Helper()

	tmpDir, err := os.MkdirTemp("", "studio_service_full_test")
	if err != nil {
		t.Fatal(err)
	}

	paths := store.NewAppDataPaths(tmpDir)

	configStore, err := store.NewConfigStore(paths)
	if err != nil {
		os.RemoveAll(tmpDir)
		t.Fatal(err)
	}

	accountStore, err := store.NewAccountStore(paths)
	if err != nil {
		os.RemoveAll(tmpDir)
		t.Fatal(err)
	}

	activityStore, err := store.NewActivityStore(paths)
	if err != nil {
		os.RemoveAll(tmpDir)
		t.Fatal(err)
	}

	accountPool := pool.NewAccountPool(accountStore)
	accountPool.SetConfigStore(configStore)

	proxyServer := proxy.NewServer(configStore, accountStore, activityStore, accountPool, nil)

	svc := NewStudioService(configStore, accountStore, activityStore, accountPool, proxyServer, paths)

	cleanup := func() {
		_ = proxyServer.Stop()
		_ = activityStore.Close()
		_ = os.RemoveAll(tmpDir)
	}

	return svc, paths, cleanup
}

func TestStudioService_AppInfoAndGC(t *testing.T) {
	svc, _, cleanup := setupTestStudioService(t)
	defer cleanup()

	// 1. 测试 GetAppInfo
	info := svc.GetAppInfo()
	if info.Name != "Antigravity Studio" {
		t.Errorf("expected App Name 'Antigravity Studio', got %s", info.Name)
	}
	if info.AppID != "com.yuzhiqiang.antigravity.studio" {
		t.Errorf("expected App ID 'com.yuzhiqiang.antigravity.studio', got %s", info.AppID)
	}

	// 2. 测试 TriggerGC
	stats := svc.TriggerGC()
	if stats.SysBytes == 0 {
		t.Errorf("expected SysBytes > 0")
	}
}

func TestStudioService_AccountCompactExportImportAndTags(t *testing.T) {
	svc, _, cleanup := setupTestStudioService(t)
	defer cleanup()

	note := "old"
	acc := model.AccountInfo{
		ID:         "acc_export",
		Profile:    model.AccountProfile{Email: "export@example.com", Name: "Export"},
		Tokens:     model.OAuthTokens{AccessToken: "at", RefreshToken: "rt"},
		Status:     model.AccountStatusActive,
		CustomNote: &note,
	}
	if err := svc.SaveAccount(acc); err != nil {
		t.Fatal(err)
	}
	exported, err := svc.ExportAccounts()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(exported, "access_token") || !strings.Contains(exported, "refreshToken") {
		t.Fatalf("unexpected compact export: %s", exported)
	}
	if err := svc.DeleteAccount(acc.ID); err != nil {
		t.Fatal(err)
	}
	imported, err := svc.ImportAccounts(exported)
	if err != nil {
		t.Fatal(err)
	}
	if imported != 1 {
		t.Fatalf("expected one imported account, got %d", imported)
	}
	if err := svc.UpdateAccountTags(importedAccountID(svc, acc.Profile.Email), []string{" work ", "work", "prod"}, ""); err != nil {
		t.Fatal(err)
	}
	got := svc.GetAccounts()[0]
	if len(got.Tags) != 2 || got.CustomNote != nil {
		t.Errorf("unexpected tags/note: %+v", got)
	}
	if tags := svc.accountStore.GetCustomTags(); len(tags) != 2 {
		t.Errorf("global tags = %v", tags)
	}
}

func importedAccountID(svc *StudioService, email string) string {
	for _, account := range svc.GetAccounts() {
		if strings.EqualFold(account.Profile.Email, email) {
			return account.ID
		}
	}
	return ""
}

func TestStudioService_ConfigAndPreferences(t *testing.T) {
	svc, _, cleanup := setupTestStudioService(t)
	defer cleanup()

	// 1. 获取配置
	cfg := svc.GetConfig()
	if cfg.ProxyPort <= 0 {
		t.Errorf("expected valid proxy port, got %d", cfg.ProxyPort)
	}

	// 2. 更新语言与主题
	if err := svc.UpdateLanguage("en-US"); err != nil {
		t.Fatalf("UpdateLanguage failed: %v", err)
	}
	if svc.GetConfig().Language != "en-US" {
		t.Errorf("expected language 'en-US', got %s", svc.GetConfig().Language)
	}

	if err := svc.UpdateTheme("dark", "amber"); err != nil {
		t.Fatalf("UpdateTheme failed: %v", err)
	}
	afterTheme := svc.GetConfig()
	if afterTheme.ThemeMode != "dark" || afterTheme.ThemePalette != "amber" {
		t.Errorf("expected theme dark/amber, got %s/%s", afterTheme.ThemeMode, afterTheme.ThemePalette)
	}

	// 3. 更新号池中继策略
	relayCfg := model.AccountPoolRelayConfig{
		Enabled:                  true,
		Strategy:                 model.StrategyResetFirst,
		RateLimitCooldownSeconds: 45,
	}
	if err := svc.SetRelayConfig(relayCfg); err != nil {
		t.Fatalf("SetRelayConfig failed: %v", err)
	}
	if svc.GetConfig().AccountPoolRelayConfig.Strategy != model.StrategyResetFirst {
		t.Errorf("expected StrategyResetFirst")
	}
}

func TestStudioService_AccountCRUDAndTags(t *testing.T) {
	svc, _, cleanup := setupTestStudioService(t)
	defer cleanup()

	testAcc := model.AccountInfo{
		ID: "acc_service_001",
		Profile: model.AccountProfile{
			Email: "demo005@lab.test",
			Tier:  "PRO",
		},
		Tokens:   model.OAuthTokens{AccessToken: "test-at", RefreshToken: "test-rt"},
		Status:   "ACTIVE",
		IsActive: false,
		Tags:     []string{"生产", "主力"},
	}

	// 1. SaveAccount / UpdateAccount
	if err := svc.SaveAccount(testAcc); err != nil {
		t.Fatalf("SaveAccount failed: %v", err)
	}
	accs := svc.GetAccounts()
	if len(accs) != 1 {
		t.Fatalf("expected 1 account, got %d", len(accs))
	}

	// 2. SetPrimaryAccount
	if err := svc.SetPrimaryAccount("acc_service_001"); err != nil {
		t.Fatalf("SetPrimaryAccount failed: %v", err)
	}
	if !svc.GetAccounts()[0].IsActive {
		t.Errorf("expected account to be active")
	}

	// 3. UpdateAccountTags
	if err := svc.UpdateAccountTags("acc_service_001", []string{"测试"}, "测试备注"); err != nil {
		t.Fatalf("UpdateAccountTags failed: %v", err)
	}
	updated := svc.GetAccounts()[0]
	if len(updated.Tags) != 1 || updated.Tags[0] != "测试" {
		t.Errorf("expected updated tags ['测试'], got %v", updated.Tags)
	}
	if updated.CustomNote == nil || *updated.CustomNote != "测试备注" {
		t.Errorf("expected custom note '测试备注'")
	}

	// 4. DeleteAccount
	if err := svc.DeleteAccount("acc_service_001"); err != nil {
		t.Fatalf("DeleteAccount failed: %v", err)
	}
	if len(svc.GetAccounts()) != 0 {
		t.Errorf("expected 0 accounts after delete")
	}
}

func TestStudioService_ModelsAndPresets(t *testing.T) {
	svc, _, cleanup := setupTestStudioService(t)
	defer cleanup()

	// 1. GetModels 在未拉取过官方目录时必须返回空列表（绝不伪造假卡片）
	models, err := svc.GetModels()
	if err != nil {
		t.Fatalf("GetModels failed: %v", err)
	}
	if len(models) != 0 {
		t.Errorf("未拉取官方目录时应返回空列表，实际 %d 个（疑似仍有假数据兜底）", len(models))
	}

	// 2. 注入一份真实结构的官方目录后，GetModels 应正确映射
	seedErr := svc.SeedOfficialCatalogForTest(`{
	  "response": {
	    "endpoint": "https://daily-cloudcode-pa.googleapis.com/v1internal",
	    "models": {
	      "gemini-3.1-pro": {
	        "displayName": "Gemini 3.1 Pro",
	        "modelProvider": "Google DeepMind",
	        "maxContextWindow": 2097152,
	        "supportsImages": true,
	        "supportsTools": true,
	        "supportsThinking": true,
	        "thinkingLevel": "high"
	      },
	      "gemini-3.8-flash": {
	        "displayName": "Gemini 3.8 Flash",
	        "maxContextWindow": 1048576,
	        "supportsImages": true,
	        "supportsTools": true,
	        "supportsThinking": true
	      },
	      "claude-sonnet-4.6": {
	        "displayName": "Claude Sonnet 4.6",
	        "maxContextWindow": 200000,
	        "supportsImages": true,
	        "supportsTools": true
	      },
	      "gpt-5.2": {
	        "displayName": "GPT-5.2",
	        "maxContextWindow": 400000,
	        "supportsImages": true,
	        "supportsTools": true
	      },
	      "deepseek-v4": {
	        "displayName": "DeepSeek V4",
	        "maxContextWindow": 131072,
	        "supportsImages": false,
	        "supportsTools": true
	      }
	    }
	  }
	}`)
	if seedErr != nil {
		t.Fatalf("注入官方目录失败: %v", seedErr)
	}

	models, err = svc.GetModels()
	if err != nil {
		t.Fatalf("GetModels failed: %v", err)
	}
	if len(models) < 5 {
		t.Fatalf("注入 5 个官方模型后应至少返回 5 个，实际 %d 个", len(models))
	}

	foundPro := false
	for _, m := range models {
		if m.ID == "gemini-3.1-pro" {
			foundPro = true
			if !m.SupportsVision || !m.SupportsTools || !m.SupportsReasoning {
				t.Errorf("gemini-3.1-pro 应支持 vision/tools/reasoning，实际 vision=%v tools=%v reasoning=%v",
					m.SupportsVision, m.SupportsTools, m.SupportsReasoning)
			}
			if m.ContextWindow != 2097152 {
				t.Errorf("gemini-3.1-pro ContextWindow = %d，期望 2097152", m.ContextWindow)
			}
			if m.Source != "official" {
				t.Errorf("gemini-3.1-pro Source = %q，期望 official", m.Source)
			}
		}
	}
	if !foundPro {
		t.Errorf("gemini-3.1-pro model not found")
	}

	// 3. 验证原始/修改后 JSON 两个 RPC 真实可用
	raw := svc.GetOfficialCatalogRaw()
	if raw == "" {
		t.Error("GetOfficialCatalogRaw 应返回非空的原始报文")
	}
	modified := svc.GetOfficialCatalogModified()
	if modified == "" {
		t.Error("GetOfficialCatalogModified 应返回非空的注入后报文")
	}
	if !strings.Contains(modified, "127.0.0.1:") {
		t.Errorf("GetOfficialCatalogModified 应把官方 URL 重写为本地代理端口，实际:\n%s", modified)
	}

	// 2. GetModelPresets
	presets := svc.GetModelPresets()
	if len(presets) < 4 {
		t.Errorf("expected at least 4 presets, got %d", len(presets))
	}

	// 3. TestModelConnection
	res, err := svc.TestModelConnection(model.TestModelRequest{BindingID: "gemini-2.5-pro"})
	if err != nil {
		t.Fatalf("TestModelConnection failed: %v", err)
	}
	if res == nil {
		t.Fatalf("expected non-nil test model result")
	}
}

func TestStudioService_TestModelConnectionUsesRequestedAccount(t *testing.T) {
	primary := model.AccountInfo{
		ID:       "primary",
		Profile:  model.AccountProfile{Email: "primary@example.com"},
		Tokens:   model.OAuthTokens{AccessToken: "primary-at", RefreshToken: "primary-rt"},
		Status:   model.AccountStatusActive,
		IsActive: true,
	}
	target := model.AccountInfo{
		ID:      "target",
		Profile: model.AccountProfile{Email: "target@example.com"},
		Tokens:  model.OAuthTokens{AccessToken: "target-at", RefreshToken: "target-rt"},
		Status:  model.AccountStatusStandby,
	}
	accounts := []model.AccountInfo{primary, target}

	resolved, missing := resolveOfficialTestAccount(accounts, "missing-account")
	if resolved != nil || !missing {
		t.Fatalf("expected missing account, got resolved=%+v missing=%v", resolved, missing)
	}

	resolved, missing = resolveOfficialTestAccount(accounts, target.ID)
	if missing || resolved == nil || resolved.ID != target.ID {
		t.Fatalf("expected requested target account, got resolved=%+v missing=%v", resolved, missing)
	}

	resolved, missing = resolveOfficialTestAccount(accounts, "")
	if missing || resolved == nil || resolved.ID != primary.ID {
		t.Fatalf("expected active primary account, got resolved=%+v missing=%v", resolved, missing)
	}

	resolved, missing = resolveOfficialTestAccount(nil, "")
	if resolved != nil || missing {
		t.Fatalf("expected no account without error, got resolved=%+v missing=%v", resolved, missing)
	}
}

func TestStudioService_DisabledOfficialModelsStayVisibleInCatalog(t *testing.T) {
	svc, _, cleanup := setupTestStudioService(t)
	defer cleanup()

	// 1. 注入两个官方模型
	if err := svc.SeedOfficialCatalogForTest(`{
	  "response": {
	    "models": {
	      "gemini-3.8-flash": {"displayName": "Gemini 3.8 Flash"},
	      "claude-opus-4-6": {"displayName": "Claude Opus 4.6"}
	    }
	  }
	}`); err != nil {
		t.Fatalf("注入官方目录失败: %v", err)
	}

	// 2. 用户手动禁用其中一个模型
	if err := svc.ToggleOfficialModelGroup([]string{"claude-opus-4-6"}, false); err != nil {
		t.Fatalf("禁用官方模型失败: %v", err)
	}

	// 3. 目录快照仍应包含被禁用模型（模型管理页需要展示它，仅样式不同）
	snapshot := svc.GetOfficialCatalog()
	ids := make(map[string]bool, len(snapshot.Models))
	for _, m := range snapshot.Models {
		ids[m.CatalogModelID] = true
	}
	if !ids["claude-opus-4-6"] {
		t.Fatalf("已禁用的官方模型必须仍保留在目录中供 UI 展示，实际模型: %v", ids)
	}

	// 4. 下发 IDE 的报文仍应剔除已禁用模型
	modified := svc.GetOfficialCatalogModified()
	if strings.Contains(modified, "claude-opus-4-6") {
		t.Errorf("下发 IDE 的修改后报文应剔除已禁用模型，实际:\n%s", modified)
	}
}

// TestStudioService_ColdStartKeepsDisabledModelsVisible 验证冷启动从磁盘缓存恢复目录时，
// 用户禁用的官方模型仍然保留在目录中（仅在给 IDE 的下发报文里剔除）。
func TestStudioService_ColdStartKeepsDisabledModelsVisible(t *testing.T) {
	tmpDir := t.TempDir()
	paths := store.NewAppDataPaths(tmpDir)

	configStore, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	cfg := configStore.Get()
	cfg.DisabledOfficialCatalogModelIDs = []string{"claude-sonnet-4-6"}
	if err := configStore.Save(cfg); err != nil {
		t.Fatalf("保存禁用名单失败: %v", err)
	}

	// 模拟上一次运行落盘的目录缓存
	cache := `{"response":{"models":{
		"gemini-3.8-flash":{"displayName":"Gemini 3.8 Flash"},
		"claude-sonnet-4-6":{"displayName":"Claude Sonnet 4.6 (Thinking)"}
	}}}`
	if err := os.WriteFile(paths.OfficialCatalogCacheFile(), []byte(cache), 0o644); err != nil {
		t.Fatalf("写入目录缓存失败: %v", err)
	}

	accountStore, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	activityStore, err := store.NewActivityStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	accountPool := pool.NewAccountPool(accountStore)
	accountPool.SetConfigStore(configStore)
	proxyServer := proxy.NewServer(configStore, accountStore, activityStore, accountPool, nil)

	svc := NewStudioService(configStore, accountStore, activityStore, accountPool, proxyServer, paths)
	defer func() {
		_ = proxyServer.Stop()
		_ = activityStore.Close()
	}()

	ids := make(map[string]bool)
	for _, m := range svc.GetOfficialCatalog().Models {
		ids[m.CatalogModelID] = true
	}
	if !ids["claude-sonnet-4-6"] {
		t.Fatalf("冷启动加载缓存时，已禁用的官方模型必须保留在目录中，实际: %v", ids)
	}
	if !ids["gemini-3.8-flash"] {
		t.Fatalf("冷启动加载缓存时，未禁用的官方模型必须保留，实际: %v", ids)
	}
}

func TestStudioService_StartClaudeScreeningReturnsGuardError(t *testing.T) {
	svc, _, cleanup := setupTestStudioService(t)
	defer cleanup()

	err := svc.StartClaudeScreening([]string{"claude-not-present"}, 1, 1)
	if err == nil || !strings.Contains(err.Error(), "官方 Claude 族模型") {
		t.Fatalf("expected synchronous guard error, got %v", err)
	}
}

func TestStudioService_UsageAndActivityLogs(t *testing.T) {
	svc, _, cleanup := setupTestStudioService(t)
	defer cleanup()

	// 写入测试日志
	testLog := &model.ActivityLog{
		ID:         "log_test_001",
		Timestamp:  time.Now().UnixMilli(),
		Method:     "POST",
		Path:       "/v1/chat/completions",
		StatusCode: 200,
		DurationMs: 120,
	}
	totalTok := 450
	inTok := 300
	outTok := 150
	testLog.TotalTokens = &totalTok
	testLog.InputTokens = &inTok
	testLog.OutputTokens = &outTok
	mID := "gemini-2.5-pro"
	testLog.ModelID = &mID

	svc.activityStore.Enqueue(testLog, &model.ActivityPayload{
		LogID:       "log_test_001",
		RequestBody: func() *string { s := `{"prompt":"hello"}`; return &s }(),
	})

	// 等待批处理刷盘
	time.Sleep(700 * time.Millisecond)

	// 1. GetRecentLogs
	recent, err := svc.GetRecentLogs(10)
	if err != nil {
		t.Fatalf("GetRecentLogs failed: %v", err)
	}
	if len(recent) != 1 {
		t.Fatalf("expected 1 recent log, got %d", len(recent))
	}

	// 2. GetActivityLogs 分页查询
	page, err := svc.GetActivityLogs(&model.ActivityQuery{Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("GetActivityLogs failed: %v", err)
	}
	if page.Total != 1 {
		t.Errorf("expected total 1, got %d", page.Total)
	}

	// 3. GetLogPayload
	payload, err := svc.GetLogPayload("log_test_001")
	if err != nil {
		t.Fatalf("GetLogPayload failed: %v", err)
	}
	if payload == nil || payload.RequestBody == nil || *payload.RequestBody != `{"prompt":"hello"}` {
		t.Errorf("payload mismatch")
	}

	// 4. GetUsageStats
	usage, err := svc.GetUsageStats("7d", nil, nil)
	if err != nil {
		t.Fatalf("GetUsageStats failed: %v", err)
	}
	if usage.TotalTokens != 450 {
		t.Errorf("expected 450 total tokens, got %d", usage.TotalTokens)
	}
	if usage.TotalCalls != 1 {
		t.Errorf("expected 1 total calls, got %d", usage.TotalCalls)
	}

	// 5. ClearLogs
	if err := svc.ClearLogs(); err != nil {
		t.Fatalf("ClearLogs failed: %v", err)
	}
	cleared, _ := svc.GetRecentLogs(10)
	if len(cleared) != 0 {
		t.Errorf("expected 0 logs after clear, got %d", len(cleared))
	}
}

func TestStudioService_SessionsAndAI(t *testing.T) {
	svc, _, cleanup := setupTestStudioService(t)
	defer cleanup()

	// 1. GetSessions（当无历史数据库时安全返回空切片或不报错）
	sessions, err := svc.GetSessions(model.SessionFilter{SortOrder: model.SessionSortOrderRecent})
	if err != nil {
		t.Fatalf("GetSessions failed: %v", err)
	}
	if sessions == nil {
		t.Errorf("expected non-nil sessions slice")
	}

	// 2. GenerateSessionTitles：会话不存在时应报错，而不是编一批假标题
	if _, err := svc.GenerateSessionTitles("test_session_id_123", nil); err == nil {
		t.Errorf("expected error for unknown session, got nil")
	}

	// 3. 会话存在但没有可用账号时，兜底标题必须来自真实内容
	base := t.TempDir()
	svc.sessionRootsOverride = []sessionRoot{{sourceType: "standalone_app", rootDir: filepath.Join(base, "antigravity")}}
	appDir := filepath.Join(base, "antigravity")
	sessionID := "11111111-2222-3333-4444-555555555555"
	writeTranscript(t, appDir, sessionID, 1, `{"type":"USER_INPUT","content":"修复会话列表切换时的卡顿问题"}`+"\n")

	titles, err := svc.GenerateSessionTitles(sessionID, nil)
	if err != nil {
		t.Fatalf("GenerateSessionTitles failed: %v", err)
	}
	if len(titles) == 0 {
		t.Errorf("expected at least 1 candidate title")
	}
	for _, title := range titles {
		if strings.Contains(title, "开发任务备选") {
			t.Errorf("fallback title should derive from real content, got %q", title)
		}
	}
}

func TestStudioService_OverviewAndHosts(t *testing.T) {
	svc, _, cleanup := setupTestStudioService(t)
	defer cleanup()

	// 1. GetHosts
	hosts := svc.GetHosts()
	if len(hosts) == 0 {
		t.Errorf("expected at least 1 host detected")
	}

	// 2. GetOverviewData
	overview, err := svc.GetOverviewData()
	if err != nil {
		t.Fatalf("GetOverviewData failed: %v", err)
	}
	if overview == nil {
		t.Fatalf("expected overview not nil")
	}
	if overview.RoutingStrategyName == "" {
		t.Errorf("expected non-empty routing strategy name")
	}

	// 3. GetSummary
	summary := svc.GetSummary()
	if summary == nil {
		t.Errorf("expected summary not nil")
	}
}

func TestStudioService_EventBusEmissions(t *testing.T) {
	svc, _, cleanup := setupTestStudioService(t)
	defer cleanup()

	eb := svc.GetEventBus()
	if eb == nil {
		t.Fatalf("expected non-nil event bus")
	}

	// 验证在没有 GUI App 绑定时，调用全部 Emit 方法无 panic 并能正常降级
	eb.EmitTopologyEvent(model.TopologyEvent{Type: "test"})
	eb.EmitQuotaUpdated(model.QuotaUpdateEvent{AccountID: "acc_1"})
	eb.EmitProxyStatusChanged(model.ProxyStatusEvent{IsRunning: true, Port: 8321})
	eb.EmitHostStatusChanged(model.HostStatusEvent{HostType: "ide", IsRunning: true})
	eb.EmitActivityLogRecorded(model.ActivityLog{ID: "log_1"})
	eb.EmitUpdateAvailable(model.UpdateInfo{HasUpdate: false})
}
