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
	if _, _, err := r.commitUsageSnapshot(next, mtimes, true, 2, time.Now()); err != nil {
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
	_, reloaded, _, err := r.readUsageCache(bytes.NewReader(got), int64(len(got)))
	if err != nil || r.cachedIdentityVersion != r.identities.IdentityRevision() || !reflect.DeepEqual(r.cachedEntries, reloaded) {
		t.Fatalf("模型目录变化后的内存结果与重新读盘不一致：%v", err)
	}
}

func TestUsageCacheDecodeClearsReusedFields(t *testing.T) {
	r, _, _, _, _ := usageQueryTestRepository(t)
	const raw = `{"conversations":[{"conversationId":"a","entries":[{"recordId":"a1","input":10,"modelObservation":{"response_model_id":"m"}}]},{"conversationId":"b","entries":[{"recordId":"b1"}]}],"version":12}`
	_, rows, n, err := r.readUsageCache(strings.NewReader(raw), int64(len(raw)))
	if err != nil || n != 2 || len(rows) != 2 || rows[1].Input != 0 || rows[1].RawModelID != "" || !rows[0].UsageIncomplete || !rows[1].UsageIncomplete {
		t.Fatalf("旧版标记或跨会话字段隔离错误：%v", err)
	}
	for _, damaged := range []string{raw + "{}", raw[:len(raw)-1], `{"conversations":{}}`} {
		if _, rows, _, err := r.readUsageCache(strings.NewReader(damaged), int64(len(damaged))); err == nil || rows != nil {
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
	before, _, _ := r.loadDiskCacheEntries()
	if len(before) != 2 || !before[0].IdentityUncertain {
		t.Fatal("未识别的占位模型缺少不确定标记")
	}
	r.identities.LearnFromCatalogModels([]model.OfficialCatalogModel{{CatalogModelID: "MODEL_PLACEHOLDER_M500", RuntimeModelID: "MODEL_PLACEHOLDER_M500", CanonicalModelID: "gemini-5-new-high", DisplayName: "Gemini 5 New (High)"}})
	got, _, _ := r.loadDiskCacheEntries()
	_, want, _, err := r.readUsageCache(strings.NewReader(raw), int64(len(raw)))
	if err != nil || !reflect.DeepEqual(got, want) || got[0].IdentityUncertain || !got[1].IdentityUncertain {
		t.Fatalf("模型映射更新结果与重新读取不同：%v", err)
	}
}
