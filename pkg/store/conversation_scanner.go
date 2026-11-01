package store

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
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
	roots := r.conversationRoots
	if roots == nil {
		// AppData 沙箱不会重定向宿主目录；测试必须显式注入根目录才允许扫描。
		if flag.Lookup("test.v") != nil {
			return 0, 0, nil
		}
		userHome, err := os.UserHomeDir()
		if err != nil {
			return 0, 0, err
		}
		roots = []conversationScanRoot{
			{filepath.Join(userHome, ".gemini", "antigravity", "conversations"), "standalone"},
			{filepath.Join(userHome, ".gemini", "antigravity-ide", "conversations"), "ide"},
			{filepath.Join(userHome, ".gemini", "antigravity-cli", "conversations"), "cli"},
		}
	}

	scanGlobalMutex.Lock()
	defer scanGlobalMutex.Unlock()

	type targetItem struct {
		path, convoID, appSource string
		modTime                  int64
		isTranscript             bool
	}
	var targets []targetItem
	currentKeys := make(map[string]bool)
	currentPaths := make(map[string]bool)
	completeSources := make(map[string]bool)
	completeDirs := make(map[string]bool)
	for _, root := range roots {
		source := usageScanSource(root.appSource)
		if _, exists := completeSources[source]; !exists {
			completeSources[source] = true
		}
		seenDBIDs := make(map[string]bool)
		convDirMissing := false
		entries, err := os.ReadDir(root.dir)
		if err != nil {
			if os.IsNotExist(err) {
				convDirMissing = true
			} else {
				completeSources[source] = false
				scanErrors = append(scanErrors, fmt.Errorf("discover conversations %q: %w", root.dir, err))
				log.Printf("[UsageScanner] 根目录发现不完整，保留旧会话: %s: %v", root.dir, err)
			}
		} else {
			completeDirs[root.dir] = true
			for _, entry := range entries {
				if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".db") {
					continue
				}
				id := strings.TrimSuffix(entry.Name(), ".db")
				seenDBIDs[id] = true
				path := filepath.Join(root.dir, entry.Name())
				currentKeys[usageScanKey(source, id)] = true
				currentPaths[path] = true
				dbInfo, err := entry.Info()
				if err != nil {
					scanErrors = append(scanErrors, fmt.Errorf("stat conversation %q: %w", path, err))
					completeSources[source] = false
					completeDirs[root.dir] = false
					continue
				}
				// 零字节目标保留到读取阶段，再结合旧用量和 WAL 判断是否为新占位。
				targets = append(targets, targetItem{
					path:      path,
					convoID:   id,
					appSource: root.appSource,
					modTime:   conversationChangeSignatureWithInfo(path, dbInfo),
				})
			}
		}

		// 对标准 conversations 目录，同步扫描同级 brain/<id>/.system_generated/logs/transcript.jsonl，
		// 覆盖仅生成 .pb + transcript.jsonl 的 IDE / VS Code / App 会话（对齐 CMP UsageLogScanner.scanBrainDirectory）。
		if strings.EqualFold(filepath.Base(root.dir), "conversations") {
			parentDir := filepath.Dir(root.dir)
			brainRoot := filepath.Join(parentDir, "brain")
			brainEntries, brainErr := os.ReadDir(brainRoot)
			if brainErr != nil {
				if os.IsNotExist(brainErr) {
					if convDirMissing {
						completeSources[source] = false
					}
				} else {
					completeSources[source] = false
					scanErrors = append(scanErrors, fmt.Errorf("discover brain conversations %q: %w", brainRoot, brainErr))
					log.Printf("[UsageScanner] brain 目录发现不完整，保留旧会话: %s: %v", brainRoot, brainErr)
				}
			} else {
				completeDirs[brainRoot] = true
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
					currentKeys[usageScanKey(effectiveSource, id)] = true
					currentPaths[transcriptPath] = true
					completeDirs[filepath.Dir(transcriptPath)] = true
					targets = append(targets, targetItem{
						path:         transcriptPath,
						convoID:      id,
						appSource:    effectiveSource,
						modTime:      transcriptChangeSignature(brainConvoDir, transcriptInfo),
						isTranscript: true,
					})
				}
			}
		} else if convDirMissing {
			completeSources[source] = false
		}
	}

	_, cacheStatErr := os.Stat(r.paths.DeepStatsCacheFile())
	cacheMissing := os.IsNotExist(cacheStatErr)
	previousEntries, _, _ := r.loadDiskCacheEntries()
	r.mu.RLock()
	if r.cacheLoadErr != nil {
		err := r.cacheLoadErr
		r.mu.RUnlock()
		return 0, 0, err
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
		r.scannedMtimes = cloneUsageMtimes(diskMtimes)
	}
	allUnchanged := !rebuildCache && previousEntries != nil && r.scannedMtimes != nil
	var uncheckpointedTargets []targetItem
	if allUnchanged {
		matchedCheckpoints := 0
		for _, target := range targets {
			mtime, exists := r.scannedMtimes[target.path]
			if exists && mtime == target.modTime {
				matchedCheckpoints++
				continue
			}
			if exists {
				allUnchanged = false
				break
			}
			uncheckpointedTargets = append(uncheckpointedTargets, target)
		}
		if matchedCheckpoints != len(r.scannedMtimes) {
			allUnchanged = false
		}
	}
	var previousKeys map[string]bool
	if allUnchanged && len(uncheckpointedTargets) > 0 {
		previousKeys = make(map[string]bool, cachedCount)
	}
	// 冷加载后失败目标可能尚无 mtime，但其旧条目仍需在完整发现确认删除时移除。
	if allUnchanged {
		for _, entry := range previousEntries {
			key := usageScanKey(entry.AppSource, entry.ConversationID)
			if previousKeys != nil {
				previousKeys[key] = true
			}
			if completeSources[usageScanSource(entry.AppSource)] && !currentKeys[key] {
				allUnchanged = false
				break
			}
		}
	}
	if allUnchanged && len(uncheckpointedTargets) > 0 {
		for _, target := range uncheckpointedTargets {
			if target.isTranscript || previousKeys[usageScanKey(target.appSource, target.convoID)] {
				allUnchanged = false
				break
			}
			uninitialized, err := isUninitializedUsageConversation(target.path)
			if err != nil || !uninitialized || hasFallbackTranscript(target.path, target.convoID) {
				allUnchanged = false
				break
			}
		}
	}
	if allUnchanged {
		return cachedCount, 0, nil
	}

	start := time.Now()
	previous := make(map[string][]ParsedEntry)
	for _, entry := range previousEntries {
		key := usageScanKey(entry.AppSource, entry.ConversationID)
		previous[key] = append(previous[key], entry)
	}
	next := make(map[string][]ParsedEntry)
	for key, entries := range previous {
		if currentKeys[key] || !completeSources[usageScanSource(entries[0].AppSource)] {
			next[key] = entries
		}
	}
	nextMtimes := make(map[string]int64)
	for path, mtime := range r.scannedMtimes {
		if currentPaths[path] || !isScannedPathDirComplete(path, completeDirs) {
			nextMtimes[path] = mtime
		}
	}
	changed := rebuildCache || len(next) != len(previous) || len(nextMtimes) != len(r.scannedMtimes)

	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)
	for _, target := range targets {
		key := usageScanKey(target.appSource, target.convoID)
		if mtime, exists := r.scannedMtimes[target.path]; exists && mtime == target.modTime {
			continue
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(target targetItem, key string) {
			defer wg.Done()
			defer func() { <-sem }()
			var entries []ParsedEntry
			var title string
			var err error
			if target.isTranscript {
				entries, title, err = ReadTranscriptEntries(target.path, target.convoID, target.appSource)
			} else {
				if len(previous[key]) == 0 {
					var uninitialized bool
					uninitialized, err = isUninitializedUsageConversation(target.path)
					if uninitialized && !hasFallbackTranscript(target.path, target.convoID) {
						return // No checkpoint: a subsequent scan must retry initialization.
					}
				}
				if err == nil {
					entries, title, err = ReadConversationEntries(target.path, target.convoID, target.appSource)
				}
			}
			if err != nil {
				// 真正的读取失败不记检查点，下次扫描重试。
				mu.Lock()
				scanErrors = append(scanErrors, fmt.Errorf("read conversation %q: %w", target.path, err))
				mu.Unlock()
				log.Printf("[UsageScanner] 会话读取失败，保留旧值并重试: %s: %v", target.path, err)
				return
			}
			if len(entries) == 0 {
				// 文件可读但没有可用条目（空会话、只有系统消息等）。
				// 这也是一个有效结果，必须记下检查点：否则每次用量查询都会重新打开同一个 SQLite。
				// 文件后续被写入时会改变签名（db/-wal/-shm/transcript），届时自然重新解析。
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
	if !changed {
		return cachedCount, 0, nil
	}

	keys := make([]string, 0, len(next))
	for key := range next {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	allEntries := make([]ParsedEntry, 0, len(previousEntries)+64)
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
	if !cacheMissing && oldVersion > 0 && oldVersion < usageDiskCacheVersion {
		backupPath := fmt.Sprintf("%s.v%d.bak", cachePath, oldVersion)
		if info, err := os.Lstat(backupPath); os.IsNotExist(err) {
			previous, err := os.ReadFile(cachePath)
			if err != nil {
				return 0, 0, fmt.Errorf("read usage migration backup: %w", err)
			}
			if err := WriteFileAtomically(backupPath, previous, true); err != nil {
				return 0, 0, fmt.Errorf("backup usage cache: %w", err)
			}
		} else if err != nil {
			return 0, 0, fmt.Errorf("inspect usage backup: %w", err)
		} else if !info.Mode().IsRegular() {
			return 0, 0, fmt.Errorf("usage backup is not a regular file")
		}
	}
	if err := WriteFileAtomically(cachePath, data, true); err != nil {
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
	r.diskCacheMtimes = cloneUsageMtimes(nextMtimes)
	r.diskCacheFileModTime = fi.ModTime()
	r.diskCacheFileSize = fi.Size()
	r.diskCacheFileInfo = fi
	r.cacheLoadErr = nil
	r.mu.Unlock()
	r.scannedMtimes = nextMtimes
	log.Printf("[UsageScanner] 会话快照已保存: 目标=%d, 保留会话=%d, Token=%d, 耗时=%v", len(targets), len(rawConvos), totalTokens, time.Since(start))
	return len(rawConvos), totalTokens, nil
}

// Only a readable, regular, empty database with no nonempty WAL is a safe
// placeholder. A nonempty WAL may hold committed data even when the DB is empty;
// leave that case to the reader's error path rather than assume it has no usage.
func isUninitializedUsageConversation(databasePath string) (bool, error) {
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

func conversationChangeSignature(databasePath string) int64 {
	return conversationChangeSignatureWithInfo(databasePath, nil)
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
			RawModelID: entry.RawModelID, RawDisplayName: entry.RawDisplayName, RecordID: entry.RecordID,
			IdentityUncertain: entry.IdentityUncertain, UsageIncomplete: entry.UsageIncomplete, TimeEstimated: entry.TimeEstimated,
			UsageConflict: entry.UsageConflict, IdentityConflict: entry.IdentityConflict, ObservedModelID: entry.ObservedModelID,
			ModelObservation: &RawObservation{ResponseModelID: &rawModelID, CanonicalModelID: &modelID, DisplayName: &displayName},
		})
	}
	return conversation
}

// StartBackgroundScan 在后台异步启动一轮会话扫描，并在应用启动 2 秒后执行。
func (r *UsageRepository) StartBackgroundScan() {
	if flag.Lookup("test.v") != nil {
		return
	}
	go func() {
		time.Sleep(2 * time.Second)
		if _, _, err := r.ScanHostConversations(); err != nil {
			log.Printf("[UsageScanner] 后台扫描失败: %v", err)
		}
	}()
}
