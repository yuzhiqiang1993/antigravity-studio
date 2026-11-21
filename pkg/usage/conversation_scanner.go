package usage

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
	"log"
	"maps"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
)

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

func (r *UsageRepository) resolveScanRoots() ([]conversationScanRoot, bool, error) {
	if r.conversationRoots != nil {
		return r.conversationRoots, false, nil
	}
	// AppData 沙箱不会重定向宿主目录；测试必须显式注入根目录才允许扫描。
	if flag.Lookup("test.v") != nil {
		return nil, true, nil
	}
	userHome, err := os.UserHomeDir()
	if err != nil {
		return nil, false, err
	}
	return []conversationScanRoot{
		{filepath.Join(userHome, ".gemini", "antigravity", "conversations"), "standalone"},
		{filepath.Join(userHome, ".gemini", "antigravity-ide", "conversations"), "ide"},
		{filepath.Join(userHome, ".gemini", "antigravity-cli", "conversations"), "cli"},
	}, false, nil
}

func discoverScanTargets(roots []conversationScanRoot) usageScanDiscovery {
	d := usageScanDiscovery{
		currentKeys:     make(map[string]bool),
		currentPaths:    make(map[string]bool),
		completeSources: make(map[string]bool),
		completeDirs:    make(map[string]bool),
	}
	for _, root := range roots {
		source := usageScanSource(root.appSource)
		if _, exists := d.completeSources[source]; !exists {
			d.completeSources[source] = true
		}
		seenDBIDs, convDirMissing := discoverConversationDBTargets(&d, root, source)
		if strings.EqualFold(filepath.Base(root.dir), "conversations") {
			discoverBrainTranscriptTargets(&d, root, source, seenDBIDs, convDirMissing)
		} else if convDirMissing {
			d.completeSources[source] = false
		}
	}
	return d
}

func discoverConversationDBTargets(d *usageScanDiscovery, root conversationScanRoot, source string) (map[string]bool, bool) {
	seenDBIDs := make(map[string]bool)
	entries, err := os.ReadDir(root.dir)
	if err != nil {
		if os.IsNotExist(err) {
			return seenDBIDs, true
		}
		d.completeSources[source] = false
		d.errors = append(d.errors, fmt.Errorf("discover conversations %q: %w", root.dir, err))
		log.Printf("[UsageScanner] 根目录发现不完整，保留旧会话: %s: %v", root.dir, err)
		return seenDBIDs, false
	}

	d.completeDirs[root.dir] = true
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		id, ok := strings.CutSuffix(entry.Name(), ".db")
		if !ok {
			continue
		}
		seenDBIDs[id] = true
		path := filepath.Join(root.dir, entry.Name())
		d.currentKeys[usageScanKey(source, id)] = true
		d.currentPaths[path] = true
		dbInfo, err := entry.Info()
		if err != nil {
			d.errors = append(d.errors, fmt.Errorf("stat conversation %q: %w", path, err))
			d.completeSources[source] = false
			d.completeDirs[root.dir] = false
			continue
		}
		// 零字节目标保留到读取阶段，再结合旧用量和 WAL 判断是否为新占位。
		d.targets = append(d.targets, usageScanTarget{
			path:      path,
			convoID:   id,
			appSource: root.appSource,
			modTime:   conversationChangeSignatureWithInfo(path, dbInfo),
		})
	}
	return seenDBIDs, false
}

// discoverBrainTranscriptTargets 同步扫描同级 brain/<id>/.system_generated/logs/transcript.jsonl，
// 覆盖仅生成 .pb + transcript.jsonl 的 IDE / VS Code / App 会话。
func discoverBrainTranscriptTargets(d *usageScanDiscovery, root conversationScanRoot, source string, seenDBIDs map[string]bool, convDirMissing bool) {
	parentDir := filepath.Dir(root.dir)
	brainRoot := filepath.Join(parentDir, "brain")
	brainEntries, brainErr := os.ReadDir(brainRoot)
	if brainErr != nil {
		if os.IsNotExist(brainErr) {
			if convDirMissing {
				d.completeSources[source] = false
			}
			return
		}
		d.completeSources[source] = false
		d.errors = append(d.errors, fmt.Errorf("discover brain conversations %q: %w", brainRoot, brainErr))
		log.Printf("[UsageScanner] brain 目录发现不完整，保留旧会话: %s: %v", brainRoot, brainErr)
		return
	}

	d.completeDirs[brainRoot] = true
	deletedIDs := loadUsageDeletedSessionIDs(parentDir)
	for _, entry := range brainEntries {
		if !entry.IsDir() {
			continue
		}
		id := entry.Name()
		if !isUsageUUID(id) || seenDBIDs[id] || deletedIDs[id] {
			continue
		}
		brainConvoDir := filepath.Join(brainRoot, id)
		transcriptPath, transcriptInfo, ok := resolveBrainTranscriptPath(brainConvoDir)
		if !ok || transcriptInfo == nil {
			continue
		}
		effectiveSource := resolveEffectiveBrainAppSource(brainConvoDir, root.appSource)
		d.currentKeys[usageScanKey(effectiveSource, id)] = true
		d.currentPaths[transcriptPath] = true
		d.completeDirs[filepath.Dir(transcriptPath)] = true
		d.targets = append(d.targets, usageScanTarget{
			path:         transcriptPath,
			convoID:      id,
			appSource:    effectiveSource,
			modTime:      transcriptChangeSignature(brainConvoDir, transcriptInfo),
			isTranscript: true,
		})
	}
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
	sem := make(chan struct{}, 8)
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
			entries, title, skip, err := readScanTarget(target, len(previous[key]) > 0)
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

func readScanTarget(target usageScanTarget, hasPrevious bool) ([]ParsedEntry, string, bool, error) {
	if target.isTranscript {
		entries, title, err := ReadTranscriptEntries(target.path, target.convoID, target.appSource)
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
	entries, title, err := ReadConversationEntries(target.path, target.convoID, target.appSource)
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
	r.diskCacheFileModTime = fi.ModTime()
	r.diskCacheFileSize = fi.Size()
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

// Only a readable, regular, empty database with no nonempty WAL is a safe
// placeholder. A nonempty WAL may hold committed data even when the DB is empty;
// leave that case to the reader's error path rather than assume it has no usage.
func isUninitializedUsageConversation(databasePath string) (bool, error) {
	session.ConversationFilesMu.RLock()
	defer session.ConversationFilesMu.RUnlock()

	for i, path := range []string{databasePath, databasePath + "-wal"} {
		info, err := os.Stat(path)
		if err != nil {
			if i == 1 && os.IsNotExist(err) {
				return true, nil
			}
			return false, err
		}
		if !info.Mode().IsRegular() || info.Size() != 0 {
			return false, nil
		}
		// Stat alone does not establish readability. Do not hide permission
		// failures behind the placeholder exception, or checkpoint these files.
		file, err := os.Open(path)
		if err != nil {
			return false, err
		}
		info, statErr := file.Stat()
		if err := errors.Join(statErr, file.Close()); err != nil {
			return false, err
		}
		if !info.Mode().IsRegular() || info.Size() != 0 {
			return false, nil
		}
	}
	return true, nil
}

func conversationChangeSignatureWithInfo(databasePath string, dbInfo os.FileInfo) int64 {
	id := strings.TrimSuffix(filepath.Base(databasePath), filepath.Ext(databasePath))
	brainDir := filepath.Join(filepath.Dir(filepath.Dir(databasePath)), "brain", id, ".system_generated", "logs")
	transcript0 := filepath.Join(brainDir, "transcript.jsonl")
	transcript1 := filepath.Join(brainDir, "transcript_full.jsonl")

	var transcriptInfo os.FileInfo
	hasTranscript := false
	info0, err0 := os.Stat(transcript0)
	if err0 == nil && info0.Size() > 0 {
		transcriptInfo = info0
		hasTranscript = true
	} else {
		if info1, err1 := os.Stat(transcript1); err1 == nil {
			transcriptInfo = info1
			hasTranscript = true
		} else if err0 == nil {
			transcriptInfo = info0
			hasTranscript = true
		}
	}

	signature := int64(17)
	addInfo := func(info os.FileInfo, err error) {
		modified, length := int64(0), int64(0)
		if err == nil && info != nil {
			modified = info.ModTime().UnixMilli()
			if info.Mode().IsRegular() {
				length = info.Size()
			}
		}
		signature = (signature*31+modified)*31 + length
	}

	if dbInfo != nil {
		addInfo(dbInfo, nil)
	} else {
		info, err := os.Stat(databasePath)
		addInfo(info, err)
	}
	walInfo, walErr := os.Stat(databasePath + "-wal")
	addInfo(walInfo, walErr)
	shmInfo, shmErr := os.Stat(databasePath + "-shm")
	addInfo(shmInfo, shmErr)
	if hasTranscript {
		addInfo(transcriptInfo, nil)
	}
	return signature
}

func transcriptChangeSignature(brainConvoDir string, transcriptInfo os.FileInfo) int64 {
	signature := int64(17)
	addInfo := func(info os.FileInfo, err error) {
		modified, length := int64(0), int64(0)
		if err == nil && info != nil {
			modified = info.ModTime().UnixMilli()
			if info.Mode().IsRegular() {
				length = info.Size()
			}
		}
		signature = (signature*31+modified)*31 + length
	}
	addInfo(transcriptInfo, nil)
	dirInfo, dirErr := os.Stat(brainConvoDir)
	addInfo(dirInfo, dirErr)
	metaInfo, metaErr := os.Stat(filepath.Join(brainConvoDir, "custom-meta.json"))
	addInfo(metaInfo, metaErr)
	return signature
}

func isScannedPathDirComplete(path string, completeDirs map[string]bool) bool {
	dir := filepath.Dir(path)
	if completeDirs[dir] {
		return true
	}
	sysDir := filepath.Dir(dir)
	if strings.EqualFold(filepath.Base(dir), "logs") && strings.EqualFold(filepath.Base(sysDir), ".system_generated") {
		brainRoot := filepath.Dir(filepath.Dir(sysDir))
		return completeDirs[brainRoot]
	}
	return false
}

func isUsageUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := 0; i < 36; i++ {
		c := s[i]
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if c != '-' {
				return false
			}
			continue
		}
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

func loadUsageDeletedSessionIDs(parentDir string) map[string]bool {
	data, err := os.ReadFile(filepath.Join(parentDir, ".deleted_sessions"))
	if err != nil || len(data) == 0 {
		return nil
	}
	var ids []string
	if json.Unmarshal(data, &ids) != nil || len(ids) == 0 {
		return nil
	}
	res := make(map[string]bool, len(ids))
	for _, id := range ids {
		if trimmed := strings.TrimSpace(id); trimmed != "" {
			res[trimmed] = true
		}
	}
	return res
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
