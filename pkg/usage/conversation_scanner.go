package usage

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"maps"
	"os"
	"sort"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

const usageScanWorkerConcurrency = 2

var scanGlobalMutex sync.Mutex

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
	count, tokens, err := r.scanHostConversationsLocked()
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

func (r *UsageRepository) scanHostConversationsLocked() (count int, tokens int64, err error) {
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

	scanGlobalMutex.Lock()
	defer scanGlobalMutex.Unlock()

	discovery := discoverScanTargets(roots)
	scanErrors = append(scanErrors, discovery.errors...)

	_, cacheStatErr := os.Stat(r.paths.DeepStatsCacheFile())
	cacheMissing := os.IsNotExist(cacheStatErr)
	previousEntries, _, _ := r.loadDiskCacheEntries()
	r.mu.RLock()
	if r.cacheLoadErr != nil {
		loadErr := r.cacheLoadErr
		r.mu.RUnlock()
		return 0, 0, loadErr
	}
	if previousEntries == nil {
		previousEntries = r.cachedEntries
	}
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

	if r.isScanUnchanged(discovery, previousEntries, cachedCount, rebuildCache) {
		return cachedCount, 0, nil
	}

	start := time.Now()
	next, nextMtimes, readErrors, changed := r.loadIncrementalTargets(discovery, previousEntries, rebuildCache)
	scanErrors = append(scanErrors, readErrors...)
	if !changed {
		return cachedCount, 0, nil
	}

	return r.commitUsageSnapshot(next, nextMtimes, cacheMissing, len(previousEntries), len(discovery.targets), start)
}

func (r *UsageRepository) isScanUnchanged(d usageScanDiscovery, previousEntries []ParsedEntry, cachedCount int, rebuildCache bool) bool {
	if rebuildCache || previousEntries == nil || r.scannedMtimes == nil {
		return false
	}
	var uncheckpointedTargets []usageScanTarget
	matchedCheckpoints := 0
	for _, target := range d.targets {
		mtime, exists := r.scannedMtimes[target.path]
		if exists && mtime == target.modTime {
			matchedCheckpoints++
			continue
		}
		if exists {
			return false
		}
		uncheckpointedTargets = append(uncheckpointedTargets, target)
	}
	if matchedCheckpoints != len(r.scannedMtimes) {
		return false
	}

	var previousKeys map[string]bool
	if len(uncheckpointedTargets) > 0 {
		previousKeys = make(map[string]bool, cachedCount)
	}
	// 冷加载后失败目标可能尚无 mtime，但其旧条目仍需在完整发现确认删除时移除。
	for _, entry := range previousEntries {
		key := usageScanKey(entry.AppSource, entry.ConversationID)
		if previousKeys != nil {
			previousKeys[key] = true
		}
		if d.completeSources[usageScanSource(entry.AppSource)] && !d.currentKeys[key] {
			return false
		}
	}
	for _, target := range uncheckpointedTargets {
		if target.isTranscript || previousKeys[usageScanKey(target.appSource, target.convoID)] {
			return false
		}
		uninitialized, err := isUninitializedUsageConversation(target.path)
		if err != nil || !uninitialized || hasFallbackTranscript(target.path, target.convoID) {
			return false
		}
	}
	return true
}

func (r *UsageRepository) loadIncrementalTargets(
	d usageScanDiscovery,
	previousEntries []ParsedEntry,
	rebuildCache bool,
) (map[string][]ParsedEntry, map[string]int64, []error, bool) {
	previous := make(map[string][]ParsedEntry)
	for _, entry := range previousEntries {
		key := usageScanKey(entry.AppSource, entry.ConversationID)
		previous[key] = append(previous[key], entry)
	}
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
	for _, target := range d.targets {
		key := usageScanKey(target.appSource, target.convoID)
		if mtime, exists := r.scannedMtimes[target.path]; exists && mtime == target.modTime {
			continue
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(target usageScanTarget, key string) {
			defer wg.Done()
			defer func() { <-sem }()
			entries, title, skip, err := r.readScanTarget(target, len(previous[key]) > 0)
			if skip {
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

func (r *UsageRepository) readScanTarget(target usageScanTarget, hasPrevious bool) ([]ParsedEntry, string, bool, error) {
	if target.isTranscript {
		entries, title, err := r.ReadTranscriptEntries(target.path, target.convoID, target.appSource)
		return entries, title, false, err
	}
	if !hasPrevious {
		uninitialized, err := isUninitializedUsageConversation(target.path)
		if err != nil {
			return nil, "", false, err
		}
		if uninitialized && !hasFallbackTranscript(target.path, target.convoID) {
			return nil, "", true, nil // No checkpoint: a subsequent scan must retry initialization.
		}
	}
	entries, title, err := r.ReadConversationEntries(target.path, target.convoID, target.appSource)
	return entries, title, false, err
}

func (r *UsageRepository) commitUsageSnapshot(
	next map[string][]ParsedEntry,
	nextMtimes map[string]int64,
	cacheMissing bool,
	previousEntryCount int,
	targetCount int,
	start time.Time,
) (int, int64, error) {
	keys := make([]string, 0, len(next))
	for key := range next {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	allEntries := make([]ParsedEntry, 0, previousEntryCount+64)
	rawConvos := make([]RawConversation, 0, len(next))
	var totalTokens int64
	for _, key := range keys {
		entries := next[key]
		allEntries = append(allEntries, entries...)
		rawConvos = append(rawConvos, usageScanRawConversation(entries))
		for _, entry := range entries {
			totalTokens += entry.TotalTokens
		}
	}
	diskCache := UsageDiskCacheFile{
		Version:       usageDiskCacheVersion,
		UpdatedAt:     time.Now().UnixMilli(),
		Conversations: rawConvos,
		ScannedMtimes: nextMtimes,
	}
	data, err := json.Marshal(diskCache)
	if err != nil {
		return 0, 0, fmt.Errorf("encode usage cache: %w", err)
	}
	cachePath := r.paths.DeepStatsCacheFile()
	r.mu.RLock()
	oldVersion := r.diskCacheVersion
	r.mu.RUnlock()
	if err := backupLegacyUsageCache(cachePath, cacheMissing, oldVersion); err != nil {
		return 0, 0, err
	}
	if err := store.WriteFileAtomically(cachePath, data, true); err != nil {
		return 0, 0, fmt.Errorf("persist usage cache: %w", err)
	}
	fi, err := os.Stat(cachePath)
	if err != nil {
		return 0, 0, fmt.Errorf("stat persisted usage cache: %w", err)
	}

	// 只有持久化成功后才一起提交新状态；失败目标没有获得新的 mtime。
	r.mu.Lock()
	r.cachedEntries = allEntries
	r.cachedConvoCount = len(rawConvos)
	r.diskCacheUpdatedAt = diskCache.UpdatedAt
	r.diskCacheVersion = usageDiskCacheVersion
	if len(nextMtimes) > 0 {
		r.diskCacheMtimes = maps.Clone(nextMtimes)
	} else {
		r.diskCacheMtimes = nil
	}
	r.diskCacheFileInfo = fi
	r.cacheLoadErr = nil
	r.mu.Unlock()
	r.scannedMtimes = nextMtimes
	log.Printf("[UsageScanner] 会话快照已保存: 目标=%d, 保留会话=%d, Token=%d, 耗时=%v", targetCount, len(rawConvos), totalTokens, time.Since(start))
	return len(rawConvos), totalTokens, nil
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

func usageScanRawConversation(entries []ParsedEntry) RawConversation {
	first := entries[0]
	conversation := RawConversation{
		ConversationID: first.ConversationID,
		Title:          first.conversationTitle,
		AppSource:      first.AppSource,
		Entries:        make([]RawEntry, 0, len(entries)),
	}
	for _, entry := range entries {
		modelID, displayName := entry.ModelID, entry.DisplayName
		rawModelID := entry.RawModelID
		conversation.Entries = append(conversation.Entries, RawEntry{
			ResponseID: entry.ResponseID, Input: entry.Input, Output: entry.Output,
			CacheRead: entry.CacheRead, CacheWrite: entry.CacheWrite, Reasoning: entry.Reasoning,
			Unattributed: entry.Unattributed, Timestamp: entry.Timestamp, EpochMillis: entry.EpochMillis,
			AppSource: entry.AppSource, TotalTokens: entry.TotalTokens,
			FirstTokenMs: entry.FirstTokenMs, StreamDurationMs: entry.StreamDurationMs,
			RawModelID: entry.RawModelID, RawDisplayName: entry.RawDisplayName, RecordID: entry.RecordID,
			IdentityUncertain: entry.IdentityUncertain, UsageIncomplete: entry.UsageIncomplete, TimeEstimated: entry.TimeEstimated,
			UsageConflict: entry.UsageConflict, IdentityConflict: entry.IdentityConflict, ObservedModelID: entry.ObservedModelID,
			ModelObservation: &RawObservation{ResponseModelID: &rawModelID, CanonicalModelID: &modelID, DisplayName: &displayName},
		})
	}
	return conversation
}
