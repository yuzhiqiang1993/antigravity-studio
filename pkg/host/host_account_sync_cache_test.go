package host

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestShouldCheckLegacyCredentialRepairThrottled 断言历史凭据自愈不再跟随 5s 同步节奏。
// 回归点：每 5 秒打开一次 state.vscdb 检查旧数据，而该修复修好即永久生效。
func TestShouldCheckLegacyCredentialRepairThrottled(t *testing.T) {
	legacyCredentialRepairMu.Lock()
	legacyCredentialRepairAt = time.Time{}
	legacyCredentialRepairMu.Unlock()

	if !shouldCheckLegacyCredentialRepair() {
		t.Fatal("首次同步应执行一次历史凭据检查")
	}
	if shouldCheckLegacyCredentialRepair() {
		t.Fatal("10 分钟窗口内不应重复执行历史凭据检查")
	}
}

// TestReadAppCliCredentialProfileCachesByStamp 断言凭据文件未变化时复用缓存，
// 文件戳变化后立即重新解析。回归点：5s 同步反复读取并解析同一份凭据 JSON。
func TestReadAppCliCredentialProfileCachesByStamp(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "antigravity.json")

	valid := []byte(`{"email":"cached@example.com","name":"Cached"}`)
	if err := os.WriteFile(path, valid, 0o600); err != nil {
		t.Fatalf("write credential: %v", err)
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat credential: %v", err)
	}
	mtime := fi.ModTime()

	first := readAppCliCredentialProfileFromPath(path)
	if first == nil || first.Email != "cached@example.com" {
		t.Fatalf("首次读取失败: %+v", first)
	}

	// 用等长垃圾内容覆盖并还原 mtime/size，模拟"文件没变"：
	// 若缓存生效，第二次读取仍应返回旧结果而不是解析失败返回 nil。
	garbage := make([]byte, len(valid))
	for i := range garbage {
		garbage[i] = ' '
	}
	if err := os.WriteFile(path, garbage, 0o600); err != nil {
		t.Fatalf("overwrite credential: %v", err)
	}
	if err := os.Chtimes(path, mtime, mtime); err != nil {
		t.Fatalf("restore mtime: %v", err)
	}

	cached := readAppCliCredentialProfileFromPath(path)
	if cached == nil || cached.Email != "cached@example.com" {
		t.Fatalf("文件戳未变时应命中缓存，实际: %+v", cached)
	}
	if cached == first {
		t.Fatal("缓存命中应返回副本，不能把同一实例交给调用方")
	}

	// 推进 mtime 后必须重新解析，垃圾内容解析失败返回 nil。
	later := mtime.Add(2 * time.Second)
	if err := os.Chtimes(path, later, later); err != nil {
		t.Fatalf("bump mtime: %v", err)
	}
	if got := readAppCliCredentialProfileFromPath(path); got != nil {
		t.Fatalf("文件变化后应重新解析并失败，实际: %+v", got)
	}
}
