package store

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func newUsageRefreshRepo(t *testing.T, root string) *UsageRepository {
	t.Helper()
	repo := NewUsageRepository(NewAppDataPaths(t.TempDir()), NewPricingCatalogFromJSON([]byte(`{}`)))
	repo.conversationRoots = []conversationScanRoot{{dir: root, appSource: "standalone"}}
	return repo
}

func writeUsageRefreshConversation(t *testing.T, root, id string, input int64, mtime time.Time) {
	t.Helper()
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, id+".db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS steps (idx INTEGER PRIMARY KEY, metadata BLOB);
		CREATE TABLE IF NOT EXISTS gen_metadata (idx INTEGER PRIMARY KEY, data BLOB);`); err != nil {
		t.Fatal(err)
	}
	meta := appendLengthDelim(nil, 1, encodeTimestampMsg(time.Now().Unix(), 0))
	meta = appendLengthDelim(meta, 9, encodeUsageMsg(input, 0, 0, 0, 0, "response-"+id))
	if _, err := db.Exec("INSERT OR REPLACE INTO steps (idx, metadata) VALUES (1, ?)", meta); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	// Explicit millisecond-distinct mtimes avoid sleeps and filesystem clock resolution assumptions.
	if err := os.Chtimes(path, mtime, mtime); err != nil {
		t.Fatal(err)
	}
}

func requireUsageRefreshTokens(t *testing.T, repo *UsageRepository, wantTokens, wantCalls int64) {
	t.Helper()
	stats, err := repo.GetUsageStats("7d", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if stats.TotalTokens != wantTokens || stats.TotalCalls != wantCalls {
		t.Fatalf("tokens/calls = %d/%d, want %d/%d", stats.TotalTokens, stats.TotalCalls, wantTokens, wantCalls)
	}
}

func TestUsageRefreshNonEmptyCacheFindsHostChanges(t *testing.T) {
	root := filepath.Join(t.TempDir(), "conversations")
	repo := newUsageRefreshRepo(t, root)
	mtime := time.Now().Add(-time.Hour).Truncate(time.Second)
	writeUsageRefreshConversation(t, root, "first", 100, mtime)
	requireUsageRefreshTokens(t, repo, 100, 1)

	writeUsageRefreshConversation(t, root, "second", 200, mtime.Add(time.Second))
	requireUsageRefreshTokens(t, repo, 300, 2)

	writeUsageRefreshConversation(t, root, "first", 400, mtime.Add(2*time.Second))
	requireUsageRefreshTokens(t, repo, 600, 2)
}

func TestUsageRefreshUnchangedMtimeSkipsScan(t *testing.T) {
	root := filepath.Join(t.TempDir(), "conversations")
	repo := newUsageRefreshRepo(t, root)
	mtime := time.Now().Add(-time.Hour).Truncate(time.Second)
	writeUsageRefreshConversation(t, root, "first", 100, mtime)
	requireUsageRefreshTokens(t, repo, 100, 1)
	cachePath := repo.paths.DeepStatsCacheFile()
	before, err := os.ReadFile(cachePath)
	if err != nil {
		t.Fatal(err)
	}
	beforeInfo, err := os.Stat(cachePath)
	if err != nil {
		t.Fatal(err)
	}

	// Changed contents with the same mtime must not be parsed or republished.
	writeUsageRefreshConversation(t, root, "first", 900, mtime)
	requireUsageRefreshTokens(t, repo, 100, 1)
	after, err := os.ReadFile(cachePath)
	if err != nil {
		t.Fatal(err)
	}
	afterInfo, err := os.Stat(cachePath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) || !beforeInfo.ModTime().Equal(afterInfo.ModTime()) {
		t.Fatal("unchanged mtimes must not rewrite the disk cache")
	}
	if err := os.Chtimes(filepath.Join(root, "first.db"), mtime, mtime.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	requireUsageRefreshTokens(t, repo, 900, 1)

	persisted, err := os.ReadFile(cachePath)
	if err != nil {
		t.Fatal(err)
	}
	var cache UsageDiskCacheFile
	if err := json.Unmarshal(persisted, &cache); err != nil {
		t.Fatal(err)
	}
	_, _, checkpoint := repo.loadDiskCacheEntries()
	if checkpoint != cache.UpdatedAt {
		t.Fatalf("memory checkpoint = %d, persisted checkpoint = %d", checkpoint, cache.UpdatedAt)
	}
	// A summary at the real checkpoint remains reusable on subsequent unchanged scans.
	writeUsageRefreshSummary(t, repo, checkpoint, 123)
	requireUsageRefreshToday(t, repo, 123, 1)
	requireUsageRefreshToday(t, repo, 123, 1)
}

func TestUsageRefreshMtimeCheckpointsArePerRepository(t *testing.T) {
	root := filepath.Join(t.TempDir(), "conversations")
	first := newUsageRefreshRepo(t, root)
	second := newUsageRefreshRepo(t, root)
	mtime := time.Now().Add(-time.Hour).Truncate(time.Second)
	writeUsageRefreshConversation(t, root, "shared", 100, mtime)
	requireUsageRefreshTokens(t, first, 100, 1)
	requireUsageRefreshTokens(t, second, 100, 1)

	writeUsageRefreshConversation(t, root, "shared", 200, mtime.Add(time.Second))
	requireUsageRefreshTokens(t, first, 200, 1)
	// The first repository's scan must not mark the second repository's stale cache as fresh.
	requireUsageRefreshTokens(t, second, 200, 1)
}

func writeUsageRefreshSummary(t *testing.T, repo *UsageRepository, updatedAt, tokens int64) {
	t.Helper()
	summary := UsageSummaryCacheFile{
		Version: 1, UpdatedAt: updatedAt,
		Stats: UsageSummaryStats{TodayDate: time.Now().Format("2006-01-02"), TodayInput: tokens, TodayCalls: 1},
	}
	data, err := json.Marshal(summary)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(repo.paths.DeepStatsSummaryFile(), data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func requireUsageRefreshToday(t *testing.T, repo *UsageRepository, tokens, calls int64) {
	t.Helper()
	stats, err := repo.GetUsageStats("today", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if stats.TotalTokens != tokens || stats.TotalCalls != calls {
		t.Fatalf("today tokens/calls = %d/%d, want %d/%d", stats.TotalTokens, stats.TotalCalls, tokens, calls)
	}
}

func TestUsageRefreshTodaySummaryFindsHostChanges(t *testing.T) {
	for _, warm := range []bool{false, true} {
		name := "cold"
		if warm {
			name = "warm"
		}
		t.Run(name, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), "conversations")
			repo := newUsageRefreshRepo(t, root)
			mtime := time.Now().Add(-time.Hour).Truncate(time.Second)
			writeUsageRefreshConversation(t, root, "first", 100, mtime)
			if warm {
				requireUsageRefreshTokens(t, repo, 100, 1)
			}
			writeUsageRefreshSummary(t, repo, mtime.UnixMilli(), 123)
			requireUsageRefreshToday(t, repo, 100, 1)
			writeUsageRefreshConversation(t, root, "second", 200, mtime.Add(time.Second))
			requireUsageRefreshToday(t, repo, 300, 2)
			writeUsageRefreshConversation(t, root, "first", 400, mtime.Add(2*time.Second))
			requireUsageRefreshToday(t, repo, 600, 2)

			// An unchanged scan must neither revive the old summary nor rewrite the cache.
			cachePath := repo.paths.DeepStatsCacheFile()
			before, err := os.Stat(cachePath)
			if err != nil {
				t.Fatal(err)
			}
			requireUsageRefreshToday(t, repo, 600, 2)
			after, err := os.Stat(cachePath)
			if err != nil {
				t.Fatal(err)
			}
			if !before.ModTime().Equal(after.ModTime()) {
				t.Fatal("unchanged today refresh rewrote the disk cache")
			}
		})
	}
}

func TestUsageRefreshSummaryUsesActualCacheCheckpoint(t *testing.T) {
	for _, storage := range []string{"disk", "memory"} {
		for _, age := range []string{"older", "equal", "newer"} {
			t.Run(storage+"/"+age, func(t *testing.T) {
				repo := newUsageRefreshRepo(t, filepath.Join(t.TempDir(), "no-host-targets"))
				now := time.Now()
				checkpoint := now.Add(-time.Hour).UnixMilli()
				if storage == "memory" {
					repo.cachedEntries = []ParsedEntry{{ConversationID: "cached", AppSource: "standalone",
						EpochMillis: now.UnixMilli(), Input: 100, TotalTokens: 100}}
					repo.cachedConvoCount = 1
					repo.diskCacheUpdatedAt = checkpoint
				} else {
					cache := UsageDiskCacheFile{Version: 11, UpdatedAt: checkpoint,
						Conversations: []RawConversation{{ConversationID: "cached", AppSource: "standalone",
							Entries: []RawEntry{{EpochMillis: now.UnixMilli(), Input: 100}}}}}
					data, err := json.Marshal(cache)
					if err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(repo.paths.DeepStatsCacheFile(), data, 0o600); err != nil {
						t.Fatal(err)
					}
					// File mtime is not the data checkpoint and must not govern summary reuse.
					future := now.Add(time.Hour)
					if err := os.Chtimes(repo.paths.DeepStatsCacheFile(), future, future); err != nil {
						t.Fatal(err)
					}
				}
				updatedAt, wantTokens := checkpoint, int64(123)
				if age == "older" {
					updatedAt--
					wantTokens = 100
				} else if age == "newer" {
					updatedAt++
				}
				writeUsageRefreshSummary(t, repo, updatedAt, 123)
				requireUsageRefreshToday(t, repo, wantTokens, 1)
			})
		}
	}
}

func TestUsageRefreshSummaryWithoutHostTargets(t *testing.T) {
	repo := newUsageRefreshRepo(t, filepath.Join(t.TempDir(), "no-host-targets"))
	writeUsageRefreshSummary(t, repo, time.Now().Add(-time.Hour).UnixMilli(), 123)
	requireUsageRefreshToday(t, repo, 123, 1)
	if _, err := os.Stat(repo.paths.DeepStatsCacheFile()); !os.IsNotExist(err) {
		t.Fatalf("summary-only refresh unexpectedly created a host cache: %v", err)
	}
}

func TestUsageRefreshDefaultRootsDisabledInTests(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	root := filepath.Join(home, ".gemini", "antigravity", "conversations")
	writeUsageRefreshConversation(t, root, "must-not-scan", 999, time.Now().Add(-time.Hour))
	repo := NewUsageRepository(NewAppDataPaths(t.TempDir()), NewPricingCatalogFromJSON([]byte(`{}`)))
	count, tokens, err := repo.ScanHostConversations()
	if err != nil || count != 0 || tokens != 0 {
		t.Fatalf("unconfigured test scan = %d/%d, err=%v", count, tokens, err)
	}
	requireUsageRefreshTokens(t, repo, 0, 0)
	if _, err := os.Stat(repo.paths.DeepStatsCacheFile()); !os.IsNotExist(err) {
		t.Fatalf("unconfigured test scan unexpectedly wrote a cache: %v", err)
	}
}

func TestUsageRefreshWriteFailurePreservesState(t *testing.T) {
	root := filepath.Join(t.TempDir(), "conversations")
	repo := newUsageRefreshRepo(t, root)
	mtime := time.Now().Add(-time.Hour).Truncate(time.Second)
	writeUsageRefreshConversation(t, root, "first", 100, mtime)
	requireUsageRefreshTokens(t, repo, 100, 1)
	cachePath := repo.paths.DeepStatsCacheFile()
	before, err := os.ReadFile(cachePath)
	if err != nil {
		t.Fatal(err)
	}
	checkpoint := repo.diskCacheUpdatedAt
	firstPath := filepath.Join(root, "first.db")
	oldMtime := repo.scannedMtimes[firstPath]
	backup := cachePath + ".saved"
	if err := os.Rename(cachePath, backup); err != nil {
		t.Fatal(err)
	}
	// Atomic writes must reject symlinks, preserving both the old file and published state.
	if err := os.Symlink(backup, cachePath); err != nil {
		t.Fatal(err)
	}
	writeUsageRefreshConversation(t, root, "first", 500, mtime.Add(time.Second))
	if _, _, err := repo.ScanHostConversations(); err == nil {
		t.Fatal("expected a persistence error")
	}
	if repo.diskCacheUpdatedAt != checkpoint || repo.scannedMtimes[firstPath] != oldMtime || repo.cachedEntries[0].TotalTokens != 100 {
		t.Fatal("failed persistence advanced published state")
	}
	if _, err := repo.GetUsageStats("today", nil, nil); err == nil {
		t.Fatal("GetUsageStats swallowed the persistence error")
	}
	after, err := os.ReadFile(backup)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("failed persistence modified the previous disk cache")
	}
	if err := os.Remove(cachePath); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(backup, cachePath); err != nil {
		t.Fatal(err)
	}
	requireUsageRefreshTokens(t, repo, 500, 1)
}

func TestUsageRefreshFailedReadRetainsAndRetries(t *testing.T) {
	for _, cold := range []bool{false, true} {
		name := "warm"
		if cold {
			name = "cold"
		}
		t.Run(name, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), "conversations")
			repo := newUsageRefreshRepo(t, root)
			mtime := time.Now().Add(-time.Hour).Truncate(time.Second)
			writeUsageRefreshConversation(t, root, "failed", 100, mtime)
			writeUsageRefreshConversation(t, root, "healthy", 200, mtime)
			writeUsageRefreshConversation(t, root, "deleted", 300, mtime)
			requireUsageRefreshTokens(t, repo, 600, 3)
			if cold {
				paths := repo.paths
				repo = NewUsageRepository(paths, NewPricingCatalogFromJSON([]byte(`{}`)))
				repo.conversationRoots = []conversationScanRoot{{dir: root, appSource: "standalone"}}
			}
			failedPath := filepath.Join(root, "failed.db")
			if err := os.WriteFile(failedPath, []byte("not a sqlite database"), 0o600); err != nil {
				t.Fatal(err)
			}
			changedMtime := mtime.Add(time.Second)
			if err := os.Chtimes(failedPath, changedMtime, changedMtime); err != nil {
				t.Fatal(err)
			}
			writeUsageRefreshConversation(t, root, "healthy", 400, changedMtime)
			if err := os.Remove(filepath.Join(root, "deleted.db")); err != nil {
				t.Fatal(err)
			}
			requireUsageRefreshTokens(t, repo, 500, 2)
			failedSignature := conversationChangeSignature(failedPath)
			if repo.scannedMtimes[failedPath] == failedSignature {
				t.Fatal("failed read published the new target mtime")
			}
			checkpoint := repo.diskCacheUpdatedAt
			requireUsageRefreshTokens(t, repo, 500, 2)
			if repo.diskCacheUpdatedAt != checkpoint {
				t.Fatal("repeated read failure advanced the snapshot checkpoint")
			}
			// Recover at exactly the failed mtime: a successful retry must not depend on another change.
			if err := os.Remove(failedPath); err != nil {
				t.Fatal(err)
			}
			writeUsageRefreshConversation(t, root, "failed", 700, changedMtime)
			requireUsageRefreshTokens(t, repo, 1100, 2)
			if repo.scannedMtimes[failedPath] != conversationChangeSignature(failedPath) {
				t.Fatal("successful retry did not publish its mtime")
			}
		})
	}
}

func TestUsageRefreshDeletePreviouslyFailedTarget(t *testing.T) {
	root := filepath.Join(t.TempDir(), "conversations")
	repo := newUsageRefreshRepo(t, root)
	mtime := time.Now().Add(-time.Hour)
	writeUsageRefreshConversation(t, root, "failed", 100, mtime)
	writeUsageRefreshConversation(t, root, "healthy", 200, mtime)
	requireUsageRefreshTokens(t, repo, 300, 2)
	paths := repo.paths
	repo = NewUsageRepository(paths, NewPricingCatalogFromJSON([]byte(`{}`)))
	repo.conversationRoots = []conversationScanRoot{{dir: root, appSource: "standalone"}}
	path := filepath.Join(root, "failed.db")
	if err := os.WriteFile(path, []byte("not sqlite"), 0o600); err != nil {
		t.Fatal(err)
	}
	requireUsageRefreshTokens(t, repo, 300, 2)
	if _, exists := repo.scannedMtimes[path]; exists {
		t.Fatal("cold failed read should not create a checkpoint")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	requireUsageRefreshTokens(t, repo, 200, 1)
}

func TestUsageRefreshLastTargetDeletion(t *testing.T) {
	for _, cold := range []bool{false, true} {
		name := "warm"
		if cold {
			name = "cold"
		}
		t.Run(name, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), "conversations")
			repo := newUsageRefreshRepo(t, root)
			mtime := time.Now().Add(-time.Hour)
			writeUsageRefreshConversation(t, root, "last", 100, mtime)
			requireUsageRefreshToday(t, repo, 100, 1)
			writeUsageRefreshSummary(t, repo, mtime.UnixMilli(), 123)
			if cold {
				paths := repo.paths
				repo = NewUsageRepository(paths, NewPricingCatalogFromJSON([]byte(`{}`)))
				repo.conversationRoots = []conversationScanRoot{{dir: root, appSource: "standalone"}}
			}
			if err := os.Remove(filepath.Join(root, "last.db")); err != nil {
				t.Fatal(err)
			}
			requireUsageRefreshToday(t, repo, 0, 0)
			data, err := os.ReadFile(repo.paths.DeepStatsCacheFile())
			if err != nil {
				t.Fatal(err)
			}
			var cache UsageDiskCacheFile
			if err := json.Unmarshal(data, &cache); err != nil {
				t.Fatal(err)
			}
			if len(cache.Conversations) != 0 || len(repo.scannedMtimes) != 0 {
				t.Fatal("last deletion left cached conversations or mtimes")
			}
			checkpoint := repo.diskCacheUpdatedAt
			requireUsageRefreshToday(t, repo, 0, 0)
			if repo.diskCacheUpdatedAt != checkpoint {
				t.Fatal("unchanged empty snapshot was republished")
			}
			// A fresh repository must also recognize the persisted empty checkpoint.
			paths := repo.paths
			repo = NewUsageRepository(paths, NewPricingCatalogFromJSON([]byte(`{}`)))
			repo.conversationRoots = []conversationScanRoot{{dir: root, appSource: "standalone"}}
			requireUsageRefreshToday(t, repo, 0, 0)
			if repo.diskCacheUpdatedAt != checkpoint {
				t.Fatal("cold load lost the empty snapshot checkpoint")
			}
		})
	}
}

func TestUsageRefreshIncompleteRootPreservesSource(t *testing.T) {
	for _, unreadable := range []bool{false, true} {
		name := "missing"
		if unreadable {
			name = "not-a-directory"
		}
		t.Run(name, func(t *testing.T) {
			base := t.TempDir()
			root, ide := filepath.Join(base, "app"), filepath.Join(base, "ide")
			repo := newUsageRefreshRepo(t, root)
			repo.conversationRoots = append(repo.conversationRoots, conversationScanRoot{dir: ide, appSource: "ide"})
			mtime := time.Now().Add(-time.Hour)
			writeUsageRefreshConversation(t, root, "app", 100, mtime)
			writeUsageRefreshConversation(t, ide, "ide", 200, mtime)
			requireUsageRefreshTokens(t, repo, 300, 2)
			ideDatabase := filepath.Join(ide, "ide.db")
			checkpoint := repo.scannedMtimes[ideDatabase]
			if err := os.Rename(ide, ide+".saved"); err != nil {
				t.Fatal(err)
			}
			if unreadable {
				if err := os.WriteFile(ide, []byte("not a directory"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			writeUsageRefreshConversation(t, root, "app", 400, mtime.Add(time.Second))
			requireUsageRefreshTokens(t, repo, 600, 2)
			if repo.scannedMtimes[ideDatabase] != checkpoint {
				t.Fatal("incomplete discovery dropped the protected source checkpoint")
			}
		})
	}
}

func TestUsageRefreshConcurrentScansAndQueries(t *testing.T) {
	root := filepath.Join(t.TempDir(), "conversations")
	repo := newUsageRefreshRepo(t, root)
	writeUsageRefreshConversation(t, root, "host", 100, time.Now().Add(-time.Hour))
	writeUsageRefreshSummary(t, repo, time.Now().Add(-time.Hour).UnixMilli(), 123)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 5; j++ {
				if _, _, err := repo.ScanHostConversations(); err != nil {
					t.Error(err)
					return
				}
				stats, err := repo.GetUsageStats("today", nil, nil)
				if err != nil {
					t.Error(err)
					return
				}
				if stats.TotalTokens != 100 || stats.TotalCalls != 1 {
					t.Errorf("concurrent tokens/calls = %d/%d, want 100/1", stats.TotalTokens, stats.TotalCalls)
				}
			}
		}()
	}
	wg.Wait()
}

// writeEmptyUsageRefreshConversation 创建一个结构完整但没有任何条目的会话库。
// 真实环境里 cid-cli.db、空会话等就是这种形态：读取不报错，但没有可统计的条目。
func writeEmptyUsageRefreshConversation(t *testing.T, root, id string, mtime time.Time) string {
	t.Helper()
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, id+".db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS steps (idx INTEGER PRIMARY KEY, metadata BLOB);
		CREATE TABLE IF NOT EXISTS gen_metadata (idx INTEGER PRIMARY KEY, data BLOB);`); err != nil {
		db.Close()
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, mtime, mtime); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestUsageRefreshEmptyConversationCheckpointed 断言空会话只解析一次。
// 回归点：旧实现把「读到 0 条」当成失败、不记 mtime，导致每次用量查询
// 都重新打开同一批空 SQLite（实测启动时 15 个文件被反复读取）。
func TestUsageRefreshEmptyConversationCheckpointed(t *testing.T) {
	root := filepath.Join(t.TempDir(), "conversations")
	repo := newUsageRefreshRepo(t, root)
	mtime := time.Now().Add(-time.Hour).Truncate(time.Second)
	emptyPath := writeEmptyUsageRefreshConversation(t, root, "empty", mtime)

	requireUsageRefreshTokens(t, repo, 0, 0)

	// 空会话也必须写入检查点，否则下一轮会重复解析。
	if got, ok := repo.scannedMtimes[emptyPath]; !ok || got == 0 {
		t.Fatalf("空会话未记录检查点: %v", repo.scannedMtimes)
	}

	cachePath := repo.paths.DeepStatsCacheFile()
	before, err := os.ReadFile(cachePath)
	if err != nil {
		t.Fatal(err)
	}
	beforeInfo, err := os.Stat(cachePath)
	if err != nil {
		t.Fatal(err)
	}

	// 第二次查询：文件未变化，不应重写缓存。
	requireUsageRefreshTokens(t, repo, 0, 0)
	after, err := os.ReadFile(cachePath)
	if err != nil {
		t.Fatal(err)
	}
	afterInfo, err := os.Stat(cachePath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) || !beforeInfo.ModTime().Equal(afterInfo.ModTime()) {
		t.Fatal("空会话在文件未变化时不应触发重新扫描")
	}

	// 空库后续写入数据后，签名变化必须能重新解析。
	writeUsageRefreshConversation(t, root, "empty", 300, mtime.Add(time.Minute))
	requireUsageRefreshTokens(t, repo, 300, 1)
}
