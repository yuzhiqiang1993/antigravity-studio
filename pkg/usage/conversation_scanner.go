package usage

import (
	"context"
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

const (
	usageScanWorkerConcurrency = 2
	usageScanBatch             = 16
	usageScanTimeSlice         = 16 * time.Millisecond
)

type conversationScanRoot struct {
	dir       string
	appSource string
}

// VS Code 的会话随 standalone 根发现；发现不完整时必须一并保护。
func usageScanSource(source string) string {
	source = normalizeSource(source)
	if source == "vscode" {
		return "standalone"
	}
	return source
}

func usageScanKey(source, id string) string {
	return usageScanSource(source) + ":" + id
}

// ScanHostConversations 扫描本地宿主会话，原子保存快照后才发布内存与 mtime 检查点。
// 部分读取失败仍提交成功目标、保留失败目标旧值，但返回错误且不标记整轮刷新成功。
func (r *UsageRepository) ScanHostConversations() (int, int64, error) {
	r.queryMu.Lock()
	defer r.queryMu.Unlock()
	if r.query.closed {
		return 0, 0, errUsageRepositoryClosed
	}
	defer r.scheduleUsageCleanupLocked()
	count, tokens, err := r.scanHostConversationsLocked(usageWork{ctx: context.Background()})
	if err == nil {
		err = r.checkUsageCacheFileLocked()
	}
	return count, tokens, err
}

type usageScanTarget struct {
	path, convoID, appSource string
	modTime                  int64
	isTranscript             bool
}

type usageScanDiscovery struct {
	targets         []usageScanTarget
	currentKeys     map[string]bool
	currentPaths    map[string]bool
	completeSources map[string]bool
	completeDirs    map[string]bool
	errors          []error
}

func (r *UsageRepository) scanHostConversationsLocked(work usageWork) (count int, tokens int64, err error) {
	r.query.lastScan = time.Time{}
	var scanErrors []error
	defer func() {
		// Report partial failures only after successful targets have been
		// persisted AND published, including their checkpoints.
		if partial := errors.Join(scanErrors...); partial != nil {
			err = errors.Join(err, fmt.Errorf("incomplete host usage scan: %w", partial))
		}
		r.touchUsageRawLocked()
		if err == nil {
			r.query.lastScan = time.Now()
		} else {
			r.clearUsageQueriesLocked()
		}
	}()

	roots, skip, err := r.resolveScanRoots()
	if err != nil || skip {
		return 0, 0, err
	}

	r.sessions.UsageScan.Lock()
	defer r.sessions.UsageScan.Unlock()

	discovery, err := discoverScanTargets(work, roots)
	if err != nil {
		return 0, 0, err
	}
	scanErrors = append(scanErrors, discovery.errors...)

	_, cacheStatErr := os.Stat(r.paths.DeepStatsCacheFile())
	cacheMissing := os.IsNotExist(cacheStatErr)
	previousEntries, err := r.loadDiskCacheEntries(work)
	if err != nil {
		return 0, 0, err
	}
	r.mu.RLock()
	cachedCount := r.cachedConvoCount
	diskVersion := r.diskCacheVersion
	diskMtimes := r.diskCacheMtimes
	rebuildCache := cacheMissing && (previousEntries != nil || r.diskCacheFileInfo != nil)
	r.mu.RUnlock()

	if previousEntries == nil {
		// A removed cache cannot back the old checkpoints after idle eviction.
		r.scannedMtimes = nil
	} else if !rebuildCache && r.scannedMtimes == nil && diskVersion == usageDiskCacheVersion && len(diskMtimes) > 0 {
		r.scannedMtimes = maps.Clone(diskMtimes)
	}

	unchanged, err := r.isScanUnchanged(work, discovery, previousEntries, cachedCount, rebuildCache)
	if err != nil {
		return 0, 0, err
	}
	if unchanged {
		return cachedCount, 0, nil
	}

	start := time.Now()
	next, nextMtimes, readErrors, changed := r.loadIncrementalTargets(work, discovery, previousEntries, rebuildCache)
	if err := work.ctx.Err(); err != nil {
		return 0, 0, err
	}
	scanErrors = append(scanErrors, readErrors...)
	if !changed {
		return cachedCount, 0, nil
	}

	return r.commitUsageSnapshot(work, next, nextMtimes, cacheMissing, len(discovery.targets), start)
}

func (r *UsageRepository) isScanUnchanged(work usageWork, d usageScanDiscovery, previousEntries []ParsedEntry, cachedCount int, rebuildCache bool) (bool, error) {
	if rebuildCache || previousEntries == nil || r.scannedMtimes == nil {
		return false, nil
	}
	var uncheckpointedTargets []usageScanTarget
	matchedCheckpoints := 0
	for i, target := range d.targets {
		if err := work.checkpoint(i, usageAggregationBatch); err != nil {
			return false, err
		}
		mtime, exists := r.scannedMtimes[target.path]
		if exists && mtime == target.modTime {
			matchedCheckpoints++
			continue
		}
		if exists {
			return false, nil
		}
		uncheckpointedTargets = append(uncheckpointedTargets, target)
	}
	if matchedCheckpoints != len(r.scannedMtimes) {
		return false, nil
	}

	var previousKeys map[string]bool
	if len(uncheckpointedTargets) > 0 {
		previousKeys = make(map[string]bool, cachedCount)
	}
	// 冷加载后失败目标可能尚无 mtime，但其旧条目仍需在完整发现确认删除时移除。
	for i, entry := range previousEntries {
		if err := work.checkpoint(i, usageAggregationBatch); err != nil {
			return false, err
		}
		key := usageScanKey(entry.AppSource, entry.ConversationID)
		if previousKeys != nil {
			previousKeys[key] = true
		}
		if d.completeSources[usageScanSource(entry.AppSource)] && !d.currentKeys[key] {
			return false, nil
		}
	}
	for i, target := range uncheckpointedTargets {
		if err := work.checkpoint(i, 64); err != nil {
			return false, err
		}
		if target.isTranscript || previousKeys[usageScanKey(target.appSource, target.convoID)] {
			return false, nil
		}
		uninitialized, err := r.isUninitializedUsageConversation(target.path)
		if err != nil || !uninitialized || hasFallbackTranscript(target.path, target.convoID) {
			return false, nil
		}
	}
	return true, nil
}

func (r *UsageRepository) loadIncrementalTargets(
	work usageWork,
	d usageScanDiscovery,
	previousEntries []ParsedEntry,
	rebuildCache bool,
) (map[string][]ParsedEntry, map[string]int64, []error, bool) {
	previous := groupUsageEntries(previousEntries)
	next := make(map[string][]ParsedEntry)
	for key, entries := range previous {
		if d.currentKeys[key] || !d.completeSources[usageScanSource(entries[0].AppSource)] {
			next[key] = entries
		}
	}
	nextMtimes := make(map[string]int64)
	for path, mtime := range r.scannedMtimes {
		if d.currentPaths[path] || !isScannedPathDirComplete(path, d.completeDirs) {
			nextMtimes[path] = mtime
		}
	}
	changed := rebuildCache || len(next) != len(previous) || len(nextMtimes) != len(r.scannedMtimes)

	var (
		mu         sync.Mutex
		wg         sync.WaitGroup
		readErrors []error
	)
	sem := make(chan struct{}, usageScanWorkerConcurrency)
	batchStart, n := time.Now(), 0
	for _, target := range d.targets {
		key := usageScanKey(target.appSource, target.convoID)
		if mtime, exists := r.scannedMtimes[target.path]; exists && mtime == target.modTime {
			continue
		}
		// 仅把变更的文件计入预算。先等本批读者关库、释放宿主文件锁，再让出时间。
		if n >= usageScanBatch || n > 0 && time.Since(batchStart) >= usageScanTimeSlice {
			wg.Wait()
			if err := work.pause(); err != nil {
				return nil, nil, []error{err}, false
			}
			batchStart, n = time.Now(), 0
		}
		if work.ctx.Err() != nil {
			break
		}
		select {
		case sem <- struct{}{}:
		case <-work.ctx.Done():
			wg.Wait()
			return nil, nil, nil, false
		}
		wg.Add(1)
		n++
		go func(target usageScanTarget, key string) {
			defer wg.Done()
			defer func() { <-sem }()
			entries, title, skip, err := r.readScanTarget(work.ctx, target, len(previous[key]) > 0)
			if skip || work.ctx.Err() != nil {
				return
			}
			if err != nil {
				// 真正的读取失败不记检查点，下次扫描重试。
				mu.Lock()
				readErrors = append(readErrors, fmt.Errorf("read conversation %q: %w", target.path, err))
				mu.Unlock()
				log.Printf("[UsageScanner] 会话读取失败，保留旧值并重试: %s: %v", target.path, err)
				return
			}
			if len(entries) == 0 {
				// 文件可读但没有可用条目（空会话、只有系统消息等），仍需记下检查点避免重复打开 SQLite。
				mu.Lock()
				nextMtimes[target.path] = target.modTime
				changed = true
				mu.Unlock()
				return
			}
			for i := range entries {
				entries[i].conversationTitle = title
			}
			mu.Lock()
			next[key] = entries
			nextMtimes[target.path] = target.modTime
			changed = true
			mu.Unlock()
		}(target, key)
	}
	wg.Wait()
	return next, nextMtimes, readErrors, changed
}

// 磁盘快照中同一会话通常连续。限定切片容量，兼容旧快照中分散的同名会话，
// 拼接时不会覆盖下一段，也不会在落盘前修改上一份快照。
func groupUsageEntries(entries []ParsedEntry) map[string][]ParsedEntry {
	groups := make(map[string][]ParsedEntry)
	for len(entries) > 0 {
		first := &entries[0]
		n := 1
		for n < len(entries) && entries[n].AppSource == first.AppSource && entries[n].ConversationID == first.ConversationID {
			n++
		}
		key := usageScanKey(first.AppSource, first.ConversationID)
		if prev := groups[key]; prev != nil {
			groups[key] = append(prev, entries[:n]...)
		} else {
			groups[key] = entries[:n:n]
		}
		entries = entries[n:]
	}
	return groups
}

func (r *UsageRepository) readScanTarget(ctx context.Context, target usageScanTarget, hasPrevious bool) ([]ParsedEntry, string, bool, error) {
	if target.isTranscript {
		entries, title, err := r.readTranscriptEntries(ctx, target.path, target.convoID, target.appSource)
		return entries, title, false, err
	}
	if !hasPrevious {
		uninitialized, err := r.isUninitializedUsageConversation(target.path)
		if err != nil {
			return nil, "", false, err
		}
		if uninitialized && !hasFallbackTranscript(target.path, target.convoID) {
			return nil, "", true, nil // No checkpoint: a subsequent scan must retry initialization.
		}
	}
	entries, title, err := r.readConversationEntries(ctx, target.path, target.convoID, target.appSource)
	return entries, title, false, err
}

func (r *UsageRepository) commitUsageSnapshot(
	work usageWork,
	next map[string][]ParsedEntry,
	nextMtimes map[string]int64,
	cacheMissing bool,
	targetCount int,
	start time.Time,
) (int, int64, error) {
	keys := make([]string, 0, len(next))
	var count int
	for key, entries := range next {
		keys = append(keys, key)
		count += len(entries)
	}
	slices.Sort(keys)
	diskCache := UsageDiskCacheFile{
		Version:       usageDiskCacheVersion,
		UpdatedAt:     time.Now().UnixMilli(),
		ScannedMtimes: nextMtimes,
	}
	cachePath := r.paths.DeepStatsCacheFile()
	r.mu.RLock()
	oldVersion := r.diskCacheVersion
	oldIdentity := r.cachedIdentityVersion
	r.mu.RUnlock()
	if err := backupLegacyUsageCache(cachePath, cacheMissing, oldVersion); err != nil {
		return 0, 0, err
	}
	// 逐个会话转成磁盘结构，避免同时保留整张明细表、编码缓冲和最终 JSON 副本。
	var raw RawConversation
	conversations := jsonv2.MarshalToFunc(func(out *jsontext.Encoder, _ []RawConversation) error {
		if err := out.WriteToken(jsontext.BeginArray); err != nil {
			return err
		}
		for i, key := range keys {
			if err := work.checkpoint(i, 64); err != nil {
				return err
			}
			raw.setEntries(next[key])
			if err := jsonv2.MarshalEncode(out, &raw); err != nil {
				return err
			}
		}
		return out.WriteToken(jsontext.EndArray)
	})
	if err := store.WriteStreamAtomically(cachePath, true, func(w io.Writer) error {
		if err := jsonv2.MarshalWrite(w, diskCache, json.DefaultOptionsV1(), jsonv2.WithMarshalers(conversations)); err != nil {
			return err
		}
		return work.ctx.Err()
	}); err != nil {
		return 0, 0, fmt.Errorf("persist usage cache: %w", err)
	}
	fi, err := os.Stat(cachePath)
	if err != nil {
		return 0, 0, fmt.Errorf("stat persisted usage cache: %w", err)
	}

	// 只有持久化成功后才一起提交新状态；失败目标没有获得新的 mtime。
	identity := r.identities.IdentityRevision()
	allEntries := make([]ParsedEntry, 0, count)
	var totalTokens int64
	for _, key := range keys {
		entries := next[key]
		if identity != oldIdentity {
			// 启动时模型目录可能在扫描中更新。按刚写入的格式重新解析，
			// 避免紧接着的汇总为同一份快照再读一遍磁盘。
			raw.setEntries(entries)
			allEntries = r.appendUsageEntries(allEntries, raw)
		} else {
			allEntries = append(allEntries, entries...)
		}
		for i := range entries {
			totalTokens += entries[i].TotalTokens
		}
	}
	r.mu.Lock()
	r.cachedEntries = allEntries
	r.cachedIdentityVersion = identity
	r.decodedSnapshot = identity != oldIdentity
	r.cachedConvoCount = len(keys)
	r.diskCacheUpdatedAt = diskCache.UpdatedAt
	r.diskCacheVersion = usageDiskCacheVersion
	if len(nextMtimes) > 0 {
		r.diskCacheMtimes = maps.Clone(nextMtimes)
	} else {
		r.diskCacheMtimes = nil
	}
	r.diskCacheFileInfo = fi
	r.mu.Unlock()
	r.scannedMtimes = nextMtimes
	pruneStaleUsageCacheBackups(cachePath, usageDiskCacheVersion-1)
	log.Printf("[UsageScanner] 会话快照已保存: 目标=%d, 保留会话=%d, Token=%d, 耗时=%v", targetCount, len(keys), totalTokens, time.Since(start))
	return len(keys), totalTokens, nil
}

func backupLegacyUsageCache(cachePath string, cacheMissing bool, oldVersion int) error {
	if cacheMissing || oldVersion <= 0 || oldVersion >= usageDiskCacheVersion {
		return nil
	}
	backupPath := fmt.Sprintf("%s.v%d.bak", cachePath, oldVersion)
	info, err := os.Lstat(backupPath)
	if os.IsNotExist(err) {
		previous, readErr := os.ReadFile(cachePath)
		if readErr != nil {
			return fmt.Errorf("read usage migration backup: %w", readErr)
		}
		if err := store.WriteFileAtomically(backupPath, previous, true); err != nil {
			return fmt.Errorf("backup usage cache: %w", err)
		}
		return nil
	}
	if err != nil {
		return fmt.Errorf("inspect usage backup: %w", err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("usage backup is not a regular file")
	}
	return nil
}

// pruneStaleUsageCacheBackups 清理比 minKeepVersion 更早的历史迁移备份（.v<N>.bak），
// 仅保留最近一次跨版本升级备份以防磁盘长期堆积。
func pruneStaleUsageCacheBackups(cachePath string, minKeepVersion int) {
	if minKeepVersion <= 1 {
		return
	}
	dir := filepath.Dir(cachePath)
	prefix := filepath.Base(cachePath) + ".v"
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, prefix) || !strings.HasSuffix(name, ".bak") {
			continue
		}
		verText := strings.TrimSuffix(strings.TrimPrefix(name, prefix), ".bak")
		ver, err := strconv.Atoi(verText)
		if err != nil || ver <= 0 || ver >= minKeepVersion {
			continue
		}
		fullPath := filepath.Join(dir, name)
		if info, statErr := os.Lstat(fullPath); statErr == nil && info.Mode().IsRegular() {
			_ = os.Remove(fullPath)
		}
	}
}

// 只读引用输入字段，当前会话编码完成后再复用缓冲。
func (c *RawConversation) setEntries(entries []ParsedEntry) {
	first := &entries[0]
	c.ConversationID, c.Title, c.AppSource = first.ConversationID, first.conversationTitle, first.AppSource
	if cap(c.Entries) < len(entries) {
		c.Entries = make([]RawEntry, len(entries))
	}
	c.Entries = c.Entries[:len(entries)]
	for i := range entries {
		entry := &entries[i]
		obs := c.Entries[i].ModelObservation
		if obs == nil {
			obs = &RawObservation{}
		}
		*obs = RawObservation{ResponseModelID: &entry.RawModelID, CanonicalModelID: &entry.ModelID, DisplayName: &entry.DisplayName}
		c.Entries[i] = RawEntry{
			ResponseID: entry.ResponseID, Input: entry.Input, Output: entry.Output,
			CacheRead: entry.CacheRead, CacheWrite: entry.CacheWrite, Reasoning: entry.Reasoning,
			Unattributed: entry.Unattributed, Timestamp: entry.Timestamp, EpochMillis: entry.EpochMillis,
			AppSource: entry.AppSource, TotalTokens: entry.TotalTokens,
			FirstTokenMs: entry.FirstTokenMs, StreamDurationMs: entry.StreamDurationMs,
			RawModelID: entry.RawModelID, RawDisplayName: entry.RawDisplayName, RecordID: entry.RecordID,
			IdentityUncertain: entry.IdentityUncertain, UsageIncomplete: entry.UsageIncomplete, TimeEstimated: entry.TimeEstimated,
			UsageConflict: entry.UsageConflict, IdentityConflict: entry.IdentityConflict, ObservedModelID: entry.ObservedModelID,
			ModelObservation: obs,
		}
	}
}
