package store_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func TestLegacyDataCompatibility(t *testing.T) {
	// 1. 测试配置读取与原位生产字段继承
	configStore, err := store.NewConfigStore()
	if err != nil {
		t.Fatalf("Failed to init config store: %v", err)
	}
	cfg := configStore.Get()
	if cfg.ProxyPort == 0 {
		t.Errorf("Expected valid proxy port, got 0")
	}
	if cfg.AccountPoolRelayConfig.Strategy != model.StrategyResetFirst {
		t.Logf("Notice: relay strategy is %s", cfg.AccountPoolRelayConfig.Strategy)
	}
	t.Logf("✅ 成功继承现有配置，代理端口: %d, 厂商配置数: %d, 调度策略: %s",
		cfg.ProxyPort, len(cfg.Providers), cfg.AccountPoolRelayConfig.Strategy)

	// 2. 测试账号读取与 activeAccountId / customTags 继承
	accountStore, err := store.NewAccountStore()
	if err != nil {
		t.Fatalf("Failed to init account store: %v", err)
	}
	accounts := accountStore.GetAccounts()
	t.Logf("✅ 成功继承现有账号池，账号数量: %d", len(accounts))
	if len(accounts) == 0 {
		t.Errorf("Expected accounts in real storage, got 0")
	}

	activeID := accountStore.GetActiveAccountID()
	tags := accountStore.GetCustomTags()
	t.Logf("✅ 成功继承当前选中主账号: %s, 自定义标签: %+v", activeID, tags)
	if activeID == "" {
		t.Logf("Warning: activeAccountId is empty in accounts.v1.json")
	}

	// 3. 测试配额读取
	quotas := accountStore.GetQuotas()
	if len(quotas) == 0 {
		t.Errorf("Expected non-empty quota snapshots, got 0")
	}
	t.Logf("✅ 成功继承现有配额快照，快照账号数: %d", len(quotas))

	// 4. 测试独立 QuotaStore
	quotaStore := store.NewQuotaStore()
	qSnapshots, err := quotaStore.GetAllSnapshots(context.Background())
	if err == nil {
		t.Logf("✅ 成功通过独立 QuotaStore 读取快照，数量: %d", len(qSnapshots))
	}

	// 5. 测试活动日志库直连
	activityStore, err := store.NewActivityStore()
	if err != nil {
		t.Fatalf("Failed to init activity store: %v", err)
	}
	defer activityStore.Close()

	reqCount, tokenCount, err := activityStore.GetSummary()
	if err != nil {
		t.Fatalf("Failed to get summary: %v", err)
	}
	t.Logf("✅ 成功直连现有 activity_logs.db，历史总请求数: %d, 总 Token: %d", reqCount, tokenCount)

	recentLogs, err := activityStore.ListRecent(5)
	if err != nil {
		t.Fatalf("Failed to list recent logs: %v", err)
	}
	t.Logf("✅ 成功读取最近 %d 条历史日志", len(recentLogs))
}

func TestAppDataPaths(t *testing.T) {
	// 1. 自定义根目录
	customDir := filepath.Join(os.TempDir(), "custom_app_data_test")
	pCustom := store.NewAppDataPaths(customDir)
	if pCustom.RootDir() != customDir {
		t.Errorf("Expected RootDir %s, got %s", customDir, pCustom.RootDir())
	}
	if pCustom.ConfigFile() != filepath.Join(customDir, store.ConfigFileName) {
		t.Errorf("Expected ConfigFile %s, got %s", filepath.Join(customDir, store.ConfigFileName), pCustom.ConfigFile())
	}

	// 2. 测试 ANTIGRAVITY_STUDIO_CONFIG_PATH 环境变量覆盖
	testCfgPath := filepath.Join(os.TempDir(), "env_test_dir", "my_config.json")
	t.Setenv("ANTIGRAVITY_STUDIO_CONFIG_PATH", testCfgPath)
	pEnv := store.NewAppDataPaths()
	if pEnv.ConfigFile() != testCfgPath {
		t.Errorf("Expected ConfigFile to be overridden to %s, got %s", testCfgPath, pEnv.ConfigFile())
	}
	if pEnv.RootDir() != filepath.Dir(testCfgPath) {
		t.Errorf("Expected RootDir to be %s, got %s", filepath.Dir(testCfgPath), pEnv.RootDir())
	}

	// 3. 测试 ANTIGRAVITY_STUDIO_HOME 环境变量覆盖
	testHome := filepath.Join(os.TempDir(), "env_home_test")
	t.Setenv("ANTIGRAVITY_STUDIO_CONFIG_PATH", "")
	t.Setenv("ANTIGRAVITY_STUDIO_HOME", testHome)
	pHome := store.NewAppDataPaths()
	if pHome.RootDir() != testHome {
		t.Errorf("Expected RootDir %s, got %s", testHome, pHome.RootDir())
	}

	// 4. 测试 ANTIGRAVITY_APP_DATA_DIR 共享运行时目录覆盖
	testGemini := filepath.Join(os.TempDir(), "shared_gemini")
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", testGemini)
	pGemini := store.NewAppDataPaths()
	if pGemini.SharedRuntimeDir() != testGemini {
		t.Errorf("Expected SharedRuntimeDir %s, got %s", testGemini, pGemini.SharedRuntimeDir())
	}
	if pGemini.ActivityDBPath() != filepath.Join(testGemini, store.ActivityDBFileName) {
		t.Errorf("Expected ActivityDBPath %s, got %s", filepath.Join(testGemini, store.ActivityDBFileName), pGemini.ActivityDBPath())
	}
}

func TestWriteFileAtomically(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "atomic_test_*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	targetFile := filepath.Join(tmpDir, "secret.json")
	data := []byte(`{"hello": "world"}`)

	// 1. 原子写入与 0600 权限校验
	if err := store.WriteFileAtomically(targetFile, data, true); err != nil {
		t.Fatalf("Atomic write failed: %v", err)
	}

	readBytes, err := os.ReadFile(targetFile)
	if err != nil {
		t.Fatalf("Failed to read file: %v", err)
	}
	if string(readBytes) != string(data) {
		t.Errorf("Content mismatch: %s vs %s", string(readBytes), string(data))
	}

	fi, err := os.Stat(targetFile)
	if err != nil {
		t.Fatalf("Failed to stat file: %v", err)
	}
	if fi.Mode().Perm() != 0600 {
		t.Errorf("Expected permissions 0600, got %o", fi.Mode().Perm())
	}

	// 2. 软链接拒绝校验
	symlinkPath := filepath.Join(tmpDir, "symlink_file.json")
	if err := os.Symlink(targetFile, symlinkPath); err != nil {
		t.Fatalf("Failed to create symlink: %v", err)
	}

	err = store.WriteFileAtomically(symlinkPath, []byte("injected"), true)
	if err == nil {
		t.Fatalf("Expected atomic write to reject symlink, but succeeded")
	}

	// 3. 高并发写入安全测试
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			f := filepath.Join(tmpDir, fmt.Sprintf("concurrent_%d.json", idx))
			d := []byte(fmt.Sprintf(`{"index": %d}`, idx))
			if err := store.WriteFileAtomically(f, d, true); err != nil {
				t.Errorf("Concurrent atomic write %d failed: %v", idx, err)
			}
		}(i)
	}
	wg.Wait()
}

func TestAccountStore_CorruptedDisasterBackup(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "corrupt_acc_test_*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	paths := store.NewAppDataPaths(tmpDir)
	corruptedContent := []byte(`{ "version": 1, "accounts": [ Corrupted Content !!!`)
	if err := os.WriteFile(paths.AccountsFile(), corruptedContent, 0600); err != nil {
		t.Fatalf("Failed to write corrupted file: %v", err)
	}

	// 初始化应该报错，并生成 .invalid.<UUID> 备份文件
	_, err = store.NewAccountStore(paths)
	if err == nil {
		t.Fatalf("Expected NewAccountStore to fail on corrupted file, but succeeded")
	}

	// 检查备份文件是否存在
	entries, err := os.ReadDir(tmpDir)
	if err != nil {
		t.Fatalf("Failed to read dir: %v", err)
	}

	var foundBackup bool
	for _, e := range entries {
		if filepath.Ext(e.Name()) == ".tmp" {
			continue
		}
		if len(e.Name()) > len(store.AccountsFileName) && e.Name()[:len(store.AccountsFileName)] == store.AccountsFileName {
			if e.Name() != store.AccountsFileName {
				foundBackup = true
				backupData, _ := os.ReadFile(filepath.Join(tmpDir, e.Name()))
				if string(backupData) != string(corruptedContent) {
					t.Errorf("Backup content mismatch: %s", string(backupData))
				}
				fi, _ := e.Info()
				if fi.Mode().Perm() != 0600 {
					t.Errorf("Backup permissions should be 0600, got %o", fi.Mode().Perm())
				}
			}
		}
	}
	if !foundBackup {
		t.Errorf("Expected disaster backup file matching accounts.v1.json.invalid.<UUID>, but none found")
	}
}

func TestAccountStore_ActiveAccountAndCustomTags(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "acc_tags_test_*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	paths := store.NewAppDataPaths(tmpDir)
	as, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatalf("Failed to init AccountStore: %v", err)
	}

	acc1 := model.AccountInfo{
		ID: "acc_001",
		Profile: model.AccountProfile{
			Email: "test1@example.com",
			Name:  "Test 1",
			Tier:  model.TierPro,
		},
		Status:   model.AccountStatusActive,
		IsActive: false,
	}
	acc2 := model.AccountInfo{
		ID: "acc_002",
		Profile: model.AccountProfile{
			Email: "test2@example.com",
			Name:  "Test 2",
			Tier:  model.TierPro,
		},
		Status:   model.AccountStatusActive,
		IsActive: false,
	}

	if err := as.SaveAccounts([]model.AccountInfo{acc1, acc2}); err != nil {
		t.Fatalf("SaveAccounts failed: %v", err)
	}

	if err := as.SetActiveAccountID("acc_001"); err != nil {
		t.Fatalf("SetActiveAccountID failed: %v", err)
	}
	if err := as.SetCustomTags([]string{"TagA", "TagB"}); err != nil {
		t.Fatalf("SetCustomTags failed: %v", err)
	}

	// 重新加载并验证持久化
	asReloaded, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatalf("Reload AccountStore failed: %v", err)
	}

	if asReloaded.GetActiveAccountID() != "acc_001" {
		t.Errorf("Expected activeAccountId acc_001, got %s", asReloaded.GetActiveAccountID())
	}
	tags := asReloaded.GetCustomTags()
	if len(tags) != 2 || tags[0] != "TagA" || tags[1] != "TagB" {
		t.Errorf("CustomTags mismatch: %+v", tags)
	}

	// 测试置为主账号
	if err := asReloaded.SetPrimaryAccount("acc_002"); err != nil {
		t.Fatalf("SetPrimaryAccount failed: %v", err)
	}
	if asReloaded.GetActiveAccountID() != "acc_002" {
		t.Errorf("Expected activeAccountId acc_002, got %s", asReloaded.GetActiveAccountID())
	}
	accs := asReloaded.GetAccounts()
	if accs[0].ID != "acc_002" || !accs[0].IsActive || !accs[0].IsPinned {
		t.Errorf("SetPrimaryAccount did not move account to front with active status: %+v", accs[0])
	}
}

func TestQuotaStore(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "quota_store_test_*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	paths := store.NewAppDataPaths(tmpDir)
	qs := store.NewQuotaStore(paths)

	ctx := context.Background()
	credits := 25.0
	snap := model.AccountQuotaSnapshot{
		AccountID:      "acc_quota_1",
		Email:          "quota@example.com",
		FetchedAt:      time.Now().UnixMilli(),
		Tier:           model.TierPro,
		IsPro:          true,
		ProChannelTier: model.ProChannelCommercialPaid,
		AICredits:      &credits,
		Models: []model.ModelQuotaInfo{
			{
				ID:                "gemini-2.5-pro",
				DisplayName:       "Gemini 2.5 Pro",
				Window:            model.QuotaWindowFiveHour,
				RemainingFraction: 1.0,
				Percentage:        100,
			},
		},
	}

	if err := qs.UpsertSnapshot(ctx, snap); err != nil {
		t.Fatalf("UpsertSnapshot failed: %v", err)
	}

	retrieved, err := qs.GetSnapshot(ctx, "acc_quota_1")
	if err != nil {
		t.Fatalf("GetSnapshot failed: %v", err)
	}
	if retrieved.Email != "quota@example.com" || retrieved.AICredits == nil || *retrieved.AICredits != 25.0 {
		t.Errorf("Retrieved snapshot mismatch: %+v", retrieved)
	}

	// 重新初始化验证从磁盘加载
	qs2 := store.NewQuotaStore(paths)
	if _, err := qs2.Load(ctx); err != nil {
		t.Fatalf("Load quotas failed: %v", err)
	}
	all, err := qs2.GetAllSnapshots(ctx)
	if err != nil || len(all) != 1 {
		t.Errorf("GetAllSnapshots mismatch: len=%d, err=%v", len(all), err)
	}
}

func TestConfigStore_DefaultsAndSave(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "config_store_test_*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	paths := store.NewAppDataPaths(tmpDir)
	cs, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatalf("NewConfigStore failed: %v", err)
	}

	cfg := cs.Get()
	if cfg.SchemaVersion != 2 || cfg.ProxyPort != 8321 {
		t.Errorf("Default config mismatch: schema=%d, port=%d", cfg.SchemaVersion, cfg.ProxyPort)
	}
	if cfg.AccountPoolRelayConfig.Strategy != model.StrategyFailoverRelay {
		t.Errorf("Default relay strategy mismatch: %s", cfg.AccountPoolRelayConfig.Strategy)
	}
	if cfg.ThemePalette != "purple" {
		t.Errorf("Default theme palette = %q, want purple (CMP dawn alias)", cfg.ThemePalette)
	}

	// 修改并保存
	cfg.ProxyPort = 9000
	cfg.ThemePalette = "dawn"
	if err := cs.Save(cfg); err != nil {
		t.Fatalf("Save config failed: %v", err)
	}

	cs2, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatalf("Reload ConfigStore failed: %v", err)
	}
	if cs2.Get().ProxyPort != 9000 || cs2.Get().ThemePalette != "dawn" {
		t.Errorf("Reloaded config mismatch: port=%d, palette=%s", cs2.Get().ProxyPort, cs2.Get().ThemePalette)
	}
}

func TestActivityStore_45ColumnsFullInsertAndQuery(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "activity_store_test_*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	paths := store.NewAppDataPaths(tmpDir)
	actStore, err := store.NewActivityStore(paths)
	if err != nil {
		t.Fatalf("NewActivityStore failed: %v", err)
	}
	defer actStore.Close()

	// 构造包含所有 45 个列的完整 ActivityLog
	firstTokenMs := int64(45)
	lastTokenMs := int64(350)
	genDurationMs := int64(305)
	tps := 68.5
	tpot := 14.59
	perfTokens := 50
	firstChunkTokens := 2
	speedVersion := 5
	speedReason := "measured"
	maxChunkGap := int64(25)
	stallDuration := int64(0)
	inputTokens := 120
	outputTokens := 52
	cacheReadTokens := 10
	cacheWriteTokens := 5
	reasoningTokens := 18
	unattributedTokens := 0
	totalTokens := 172
	modelID := "gemini-3.8-flash-high"
	providerName := "google"
	clientSource := "vscode"
	sessionID := "sess_123"
	hostEmail := "host@example.com"
	routedID := "acc_001"
	routedEmail := "routed@example.com"
	errMsg := ""
	errSource := "none"
	compressionState := "uncompressed"
	checkpointIdx := 1
	toolCallName := "read_file"
	modelIdentityJSON := `{"vendor":"google"}`
	extraMetadataJSON := `{"routing_reason":"sticky"}`
	routingStrategy := "RESET_FIRST"

	fullLog := model.ActivityLog{
		ID:                          "act_full_001",
		Timestamp:                   time.Now().UnixMilli(),
		Method:                      "POST",
		Path:                        "/v1/chat/completions",
		StatusCode:                  200,
		DurationMs:                  360,
		FirstTokenMs:                &firstTokenMs,
		LastTokenMs:                 &lastTokenMs,
		GenerationDurationMs:        &genDurationMs,
		TokensPerSecond:             &tps,
		TimePerOutputTokenMs:        &tpot,
		PerformanceOutputTokens:     &perfTokens,
		FirstChunkPerformanceTokens: &firstChunkTokens,
		SpeedMetricsVersion:         &speedVersion,
		SpeedUnmeasurableReason:     &speedReason,
		MaxChunkGapMs:               &maxChunkGap,
		StallCount:                  1,
		StallDurationMs:             &stallDuration,
		InputTokens:                 &inputTokens,
		OutputTokens:                &outputTokens,
		CacheReadTokens:             &cacheReadTokens,
		CacheWriteTokens:            &cacheWriteTokens,
		ReasoningTokens:             &reasoningTokens,
		UnattributedTokens:          &unattributedTokens,
		TotalTokens:                 &totalTokens,
		ModelID:                     &modelID,
		ProviderName:                &providerName,
		ClientSource:                &clientSource,
		IsOfficialPassthrough:       true,
		RetryCount:                  0,
		SessionID:                   &sessionID,
		HostAccountEmail:            &hostEmail,
		RoutedAccountID:             &routedID,
		RoutedAccountEmail:          &routedEmail,
		IsRelayed:                   true,
		ErrorMessage:                &errMsg,
		ErrorSource:                 &errSource,
		HasPayload:                  true,
		CompressionState:            &compressionState,
		CheckpointIndex:             &checkpointIdx,
		ToolCallName:                &toolCallName,
		ModelIdentityJSON:           &modelIdentityJSON,
		ExtraMetadataJSON:           &extraMetadataJSON,
		RoutingStrategy:             &routingStrategy,
		IsSubagent:                  true,
	}

	reqHeaders := `{"Content-Type":"application/json"}`
	reqBody := `{"messages":[{"role":"user","content":"hi"}]}`
	respHeaders := `{"Content-Type":"text/event-stream"}`
	respBody := `data: {"choices":[]}`
	payload := model.ActivityPayload{
		LogID:               fullLog.ID,
		RequestHeadersJSON:  &reqHeaders,
		RequestBody:         &reqBody,
		ResponseHeadersJSON: &respHeaders,
		ResponseBody:        &respBody,
	}

	actStore.Enqueue(&fullLog, &payload)

	// 等待批量写入落盘
	time.Sleep(700 * time.Millisecond)

	// 1. 测试 ListRecent 45 列字段完整度
	recent, err := actStore.ListRecent(10)
	if err != nil {
		t.Fatalf("ListRecent failed: %v", err)
	}
	if len(recent) == 0 {
		t.Fatalf("Expected at least 1 log in ListRecent")
	}

	l := recent[0]
	if l.ID != fullLog.ID {
		t.Errorf("ID mismatch: %s vs %s", l.ID, fullLog.ID)
	}
	if l.ReasoningTokens == nil || *l.ReasoningTokens != reasoningTokens {
		t.Errorf("ReasoningTokens mismatch: %v vs %d", l.ReasoningTokens, reasoningTokens)
	}
	if l.CacheWriteTokens == nil || *l.CacheWriteTokens != cacheWriteTokens {
		t.Errorf("CacheWriteTokens mismatch: %v vs %d", l.CacheWriteTokens, cacheWriteTokens)
	}
	if l.SpeedMetricsVersion == nil || *l.SpeedMetricsVersion != speedVersion {
		t.Errorf("SpeedMetricsVersion mismatch: %v vs %d", l.SpeedMetricsVersion, speedVersion)
	}
	if l.ToolCallName == nil || *l.ToolCallName != toolCallName {
		t.Errorf("ToolCallName mismatch: %v vs %s", l.ToolCallName, toolCallName)
	}
	if !l.IsSubagent || !l.IsOfficialPassthrough || !l.IsRelayed || !l.HasPayload {
		t.Errorf("Boolean flags mismatch: subagent=%v, official=%v, relayed=%v, payload=%v",
			l.IsSubagent, l.IsOfficialPassthrough, l.IsRelayed, l.HasPayload)
	}
	if l.StallCount != 1 {
		t.Errorf("StallCount mismatch: %d vs 1", l.StallCount)
	}

	// 2. 测试 QueryLogs
	page, err := actStore.QueryLogs(1, 10, "gemini", modelID, 200)
	if err != nil {
		t.Fatalf("QueryLogs failed: %v", err)
	}
	if page.Total != 1 || len(page.Items) != 1 {
		t.Errorf("QueryLogs pagination mismatch: total=%d, items=%d", page.Total, len(page.Items))
	}
}

func TestActivityStore_CascadeDelete(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "activity_cascade_test_*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	paths := store.NewAppDataPaths(tmpDir)
	actStore, err := store.NewActivityStore(paths)
	if err != nil {
		t.Fatalf("NewActivityStore failed: %v", err)
	}
	defer actStore.Close()

	logID := "act_cascade_01"
	l := model.ActivityLog{
		ID:         logID,
		Timestamp:  time.Now().UnixMilli(),
		Method:     "POST",
		Path:       "/test",
		StatusCode: 200,
		DurationMs: 100,
		HasPayload: true,
	}
	body := "payload-body"
	p := model.ActivityPayload{
		LogID:       logID,
		RequestBody: &body,
	}

	actStore.Enqueue(&l, &p)
	time.Sleep(700 * time.Millisecond)

	// 验证已插入
	fetchedP, err := actStore.GetPayload(logID)
	if err != nil || fetchedP == nil {
		t.Fatalf("Expected payload to exist before deletion: %v", err)
	}

	// 清理日志，由于外键启用了 ON DELETE CASCADE，payload 应被级联清除
	if err := actStore.ClearLogs(); err != nil {
		t.Fatalf("ClearLogs failed: %v", err)
	}

	deletedP, err := actStore.GetPayload(logID)
	if err != nil {
		t.Fatalf("GetPayload after clear returned error: %v", err)
	}
	if deletedP != nil {
		t.Errorf("Expected payload to be cascade deleted, but still exists: %+v", deletedP)
	}
}

func TestActivityStore_PruneLogsAndWALCheckpoint(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "activity_prune_test_*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	paths := store.NewAppDataPaths(tmpDir)
	actStore, err := store.NewActivityStore(paths)
	if err != nil {
		t.Fatalf("NewActivityStore failed: %v", err)
	}
	defer actStore.Close()

	// 插入一条 10 天前的过期日志
	oldTimestamp := time.Now().Add(-10 * 24 * time.Hour).UnixMilli()
	oldLog := model.ActivityLog{
		ID:         "act_old",
		Timestamp:  oldTimestamp,
		Method:     "POST",
		Path:       "/old",
		StatusCode: 200,
		DurationMs: 50,
	}
	// 插入一条当前的日志
	newLog := model.ActivityLog{
		ID:         "act_new",
		Timestamp:  time.Now().UnixMilli(),
		Method:     "POST",
		Path:       "/new",
		StatusCode: 200,
		DurationMs: 50,
	}

	actStore.Enqueue(&oldLog, nil)
	actStore.Enqueue(&newLog, nil)
	time.Sleep(700 * time.Millisecond)

	// 保留 7 天，应删除 oldLog
	ctx := context.Background()
	deleted, err := actStore.PruneLogs(ctx, 7)
	if err != nil {
		t.Fatalf("PruneLogs failed: %v", err)
	}
	if deleted != 1 {
		t.Errorf("Expected 1 log pruned, got %d", deleted)
	}

	// 确认 newLog 依然存在
	recent, err := actStore.ListRecent(10)
	if err != nil {
		t.Fatalf("ListRecent failed: %v", err)
	}
	if len(recent) != 1 || recent[0].ID != "act_new" {
		t.Errorf("Expected only act_new to remain, got %+v", recent)
	}

	// 测试主动 WAL 检查点
	if err := actStore.CheckpointWAL(ctx); err != nil {
		t.Errorf("CheckpointWAL failed: %v", err)
	}
}

func TestActivityStore_GracefulDrain(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "activity_drain_test_*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	paths := store.NewAppDataPaths(tmpDir)
	actStore, err := store.NewActivityStore(paths)
	if err != nil {
		t.Fatalf("NewActivityStore failed: %v", err)
	}

	// 连续入队 10 条日志，未达到 50 批次且不等待 500ms ticker
	for i := 0; i < 10; i++ {
		actStore.Enqueue(&model.ActivityLog{
			ID:         fmt.Sprintf("drain_%d", i),
			Timestamp:  time.Now().UnixMilli(),
			Method:     "GET",
			Path:       fmt.Sprintf("/drain/%d", i),
			StatusCode: 200,
			DurationMs: 10,
		}, nil)
	}

	// 立即 Close，触发队列优雅 Drain
	if err := actStore.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}

	// 重新打开数据库，验证所有 10 条日志都被写入
	actStore2, err := store.NewActivityStore(paths)
	if err != nil {
		t.Fatalf("Reopen ActivityStore failed: %v", err)
	}
	defer actStore2.Close()

	totalReqs, _, err := actStore2.GetSummary()
	if err != nil {
		t.Fatalf("GetSummary failed: %v", err)
	}
	if totalReqs != 10 {
		t.Errorf("Expected all 10 logs to be drained to disk, got %d", totalReqs)
	}
}
