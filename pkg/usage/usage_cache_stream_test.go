package usage

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/session"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func usageScanRawConversation(entries []ParsedEntry) RawConversation {
	var conversation RawConversation
	conversation.setEntries(entries)
	return conversation
}

func TestUsageSnapshotStreamCompatibility(t *testing.T) {
	r, _, _, _, at := usageQueryTestRepository(t)
	rows := []ParsedEntry{
		{ConversationID: "a", AppSource: "ide", RecordID: "a1", RawModelID: "m", ModelID: "m", EpochMillis: at, Input: 10, TotalTokens: 10, conversationTitle: "<&>会话"},
		{ConversationID: "b", AppSource: "cli", RecordID: "b", IdentityConflict: true},
		{ConversationID: "a", AppSource: "ide", RecordID: "a2", UsageConflict: true},
	}
	before := append([]ParsedEntry(nil), rows...)
	next := groupUsageEntries(rows)
	a, b := next["ide:a"], next["cli:b"]
	if len(a) != 2 || len(b) != 1 || a[1].RecordID != "a2" || !reflect.DeepEqual(rows, before) {
		t.Fatal("非连续会话合并丢失记录或覆盖了原快照")
	}
	// 模拟预热扫描期间模型目录变化。
	r.cachedIdentityVersion++
	mtimes := map[string]int64{"a": 42, "b": 77}
	if _, _, err := r.commitUsageSnapshot(usageWork{ctx: t.Context()}, next, mtimes, true, 2, time.Now()); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(r.paths.DeepStatsCacheFile())
	if err != nil {
		t.Fatal(err)
	}
	want, err := json.Marshal(UsageDiskCacheFile{
		Version: usageDiskCacheVersion, UpdatedAt: r.diskCacheUpdatedAt, ScannedMtimes: mtimes,
		Conversations: []RawConversation{usageScanRawConversation(b), usageScanRawConversation(a)},
	})
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("流式写入与原缓存格式不一致：%v", err)
	}
	_, reloaded, _, err := r.readUsageCache(usageWork{ctx: t.Context()}, bytes.NewReader(got), int64(len(got)))
	if err != nil || r.cachedIdentityVersion != r.identities.IdentityRevision() || !reflect.DeepEqual(r.cachedEntries, reloaded) {
		t.Fatalf("模型目录变化后的内存结果与重新读盘不一致：%v", err)
	}
}

func TestUsageCacheDecodeClearsReusedFields(t *testing.T) {
	r, _, _, _, _ := usageQueryTestRepository(t)
	const raw = `{"conversations":[{"conversationId":"a","entries":[{"recordId":"a1","input":10,"modelObservation":{"response_model_id":"m"}}]},{"conversationId":"b","entries":[{"recordId":"b1"}]}],"version":12}`
	_, rows, n, err := r.readUsageCache(usageWork{ctx: t.Context()}, strings.NewReader(raw), int64(len(raw)))
	if err != nil || n != 2 || len(rows) != 2 || rows[1].Input != 0 || rows[1].RawModelID != "" || !rows[0].UsageIncomplete || !rows[1].UsageIncomplete {
		t.Fatalf("旧版标记或跨会话字段隔离错误：%v", err)
	}
	for _, damaged := range []string{raw + "{}", raw[:len(raw)-1], `{"conversations":{}}`} {
		if _, rows, _, err := r.readUsageCache(usageWork{ctx: t.Context()}, strings.NewReader(damaged), int64(len(damaged))); err == nil || rows != nil {
			t.Fatal("损坏的缓存不应返回部分明细")
		}
	}
}

func TestUsageIdentityRefreshMatchesFreshDecode(t *testing.T) {
	r, _, _, _, _ := usageQueryTestRepository(t)
	r.identities = registerOfficialIdentityForTest(t)
	const raw = `{"version":13,"conversations":[{"conversationId":"test","entries":[{"recordId":"a","rawModelId":"MODEL_PLACEHOLDER_M500"},{"recordId":"b","rawModelId":"MODEL_PLACEHOLDER_M500","identityConflict":true}]}]}`
	if err := os.WriteFile(r.paths.DeepStatsCacheFile(), []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	before, err := r.loadDiskCacheEntries(usageWork{ctx: t.Context()})
	if err != nil {
		t.Fatal(err)
	}
	if len(before) != 2 || !before[0].IdentityUncertain {
		t.Fatal("未识别的占位模型缺少不确定标记")
	}
	r.identities.LearnFromCatalogModels([]model.OfficialCatalogModel{{CatalogModelID: "MODEL_PLACEHOLDER_M500", RuntimeModelID: "MODEL_PLACEHOLDER_M500", CanonicalModelID: "gemini-5-new-high", DisplayName: "Gemini 5 New (High)"}})
	got, err := r.loadDiskCacheEntries(usageWork{ctx: t.Context()})
	if err != nil {
		t.Fatal(err)
	}
	_, want, _, err := r.readUsageCache(usageWork{ctx: t.Context()}, strings.NewReader(raw), int64(len(raw)))
	if err != nil || !reflect.DeepEqual(got, want) || got[0].IdentityUncertain || !got[1].IdentityUncertain {
		t.Fatalf("模型映射更新结果与重新读取不同：%v", err)
	}
}

func TestUsageQueryCachePreservesHistoricalOnLiveActivityWrite(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	activity, err := store.NewActivityStore(paths, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = activity.Close() })
	pricing := store.NewPricingCatalogFromJSON([]byte(`{}`)).Snapshot()
	r := NewUsageRepository(session.NewReader(), paths, pricing, nil)
	r.conversationRoots = []conversationScanRoot{{dir: paths.RootDir() + "/no-host", appSource: "cli"}}
	r.SetActivityStore(activity)
	t.Cleanup(func() { _ = r.Close() })

	now := time.Now()
	yesterdayStart := time.Date(now.Year(), now.Month(), now.Day()-2, 0, 0, 0, 0, now.Location())
	yesterdayEnd := time.Date(now.Year(), now.Month(), now.Day()-1, 0, 0, 0, 0, now.Location()).Add(-time.Second)
	histRange := &model.CustomDateRange{
		StartDate: yesterdayStart.Format(time.RFC3339),
		EndDate:   yesterdayEnd.Format(time.RFC3339),
	}

	if _, err := r.QueryUsageStatsWithPricing("custom", histRange, nil, pricing, false); err != nil {
		t.Fatal(err)
	}
	if _, err := r.QueryUsageStatsWithPricing("7d", nil, nil, pricing, false); err != nil {
		t.Fatal(err)
	}
	r.queryMu.Lock()
	if len(r.query.entries) != 2 {
		r.queryMu.Unlock()
		t.Fatalf("expected 2 cached query entries, got %d", len(r.query.entries))
	}
	r.queryMu.Unlock()

	// 常规实时对话写入：仅失效动态窗口，保留历史窗口缓存
	inTok := 120
	modelID := "gemini-test"
	activity.Enqueue(&model.ActivityLog{
		ID:          "live-1",
		Timestamp:   now.UnixMilli(),
		Method:      "POST",
		Path:        "/v1/messages",
		StatusCode:  200,
		ModelID:     &modelID,
		InputTokens: &inTok,
	}, nil)
	activity.Flush(t.Context())

	if _, err := r.QueryUsageStatsWithPricing("custom", histRange, nil, pricing, false); err != nil {
		t.Fatal(err)
	}
	r.queryMu.Lock()
	if len(r.query.entries) != 1 || !r.query.entries[0].historical {
		r.queryMu.Unlock()
		t.Fatalf("expected historical entry preserved and dynamic entry cleared, got %+v", r.query.entries)
	}
	r.queryMu.Unlock()

	// 清空历史日志：PurgeEpoch 变化应清空所有缓存（含历史窗口）
	if err := activity.ClearLogs(); err != nil {
		t.Fatal(err)
	}
	if _, err := r.QueryUsageStatsWithPricing("7d", nil, nil, pricing, false); err != nil {
		t.Fatal(err)
	}
	r.queryMu.Lock()
	for _, entry := range r.query.entries {
		if entry.historical {
			r.queryMu.Unlock()
			t.Fatal("historical entry should be cleared after ClearLogs")
		}
	}
	r.queryMu.Unlock()
}

func TestPruneStaleUsageCacheBackupsKeepsLatestMigrationBackup(t *testing.T) {
	dir := t.TempDir()
	cachePath := dir + "/.deep_stats_cache.json"
	for _, name := range []string{".v10.bak", ".v11.bak", ".v12.bak", ".notes.bak"} {
		if err := os.WriteFile(cachePath+name, []byte("backup"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	pruneStaleUsageCacheBackups(cachePath, usageDiskCacheVersion-1)
	for _, removed := range []string{".v10.bak", ".v11.bak"} {
		if _, err := os.Stat(cachePath + removed); !os.IsNotExist(err) {
			t.Fatalf("stale backup %s should be removed", removed)
		}
	}
	for _, kept := range []string{".v12.bak", ".notes.bak"} {
		if _, err := os.Stat(cachePath + kept); err != nil {
			t.Fatalf("expected %s to remain, got err=%v", kept, err)
		}
	}
}
