package store

import (
	"encoding/json"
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
func (r *UsageRepository) ScanHostConversations() (int, int64, error) {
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
		entries, err := os.ReadDir(root.dir)
		if err != nil {
			completeSources[source] = false
			if !os.IsNotExist(err) {
				log.Printf("[UsageScanner] 根目录发现不完整，保留旧会话: %s: %v", root.dir, err)
			}
			continue
		}
		completeDirs[root.dir] = true
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".db") {
				continue
			}
			id := strings.TrimSuffix(entry.Name(), ".db")
			path := filepath.Join(root.dir, entry.Name())
			currentKeys[usageScanKey(source, id)] = true
			currentPaths[path] = true
			if _, err := entry.Info(); err != nil {
				completeSources[source] = false
				completeDirs[root.dir] = false
				continue
			}
			// 零字节目标也是读取失败，不是已经删除的会话。
			targets = append(targets, targetItem{path, id, root.appSource, conversationChangeSignature(path)})
		}
	}

	previousEntries, _, _ := r.loadDiskCacheEntries()
	r.mu.RLock()
	if previousEntries == nil {
		previousEntries = r.cachedEntries
	}
	cachedCount := r.cachedConvoCount
	r.mu.RUnlock()
	allUnchanged := previousEntries != nil && r.scannedMtimes != nil && len(r.scannedMtimes) == len(targets)
	for _, target := range targets {
		mtime, exists := r.scannedMtimes[target.path]
		if !exists || mtime != target.modTime {
			allUnchanged = false
			break
		}
	}
	// 冷加载后失败目标可能尚无 mtime，但其旧条目仍需在完整发现确认删除时移除。
	for _, entry := range previousEntries {
		if completeSources[usageScanSource(entry.AppSource)] && !currentKeys[usageScanKey(entry.AppSource, entry.ConversationID)] {
			allUnchanged = false
			break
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
		if currentPaths[path] || !completeDirs[filepath.Dir(path)] {
			nextMtimes[path] = mtime
		}
	}
	changed := len(next) != len(previous) || len(nextMtimes) != len(r.scannedMtimes)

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
			entries, title, err := ReadConversationEntries(target.path, target.convoID, target.appSource)
			if err != nil {
				// 真正的读取失败不记检查点，下次扫描重试。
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
				entries[i].ModelID, entries[i].DisplayName = ResolveModelIdentity(entries[i].ModelID, entries[i].DisplayName)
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
	allEntries := make([]ParsedEntry, 0)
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
	diskCache := UsageDiskCacheFile{Version: 11, UpdatedAt: time.Now().UnixMilli(), Conversations: rawConvos}
	data, err := json.Marshal(diskCache)
	if err != nil {
		return 0, 0, fmt.Errorf("encode usage cache: %w", err)
	}
	cachePath := r.paths.DeepStatsCacheFile()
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
	r.diskCacheFileModTime = fi.ModTime()
	r.mu.Unlock()
	r.scannedMtimes = nextMtimes
	log.Printf("[UsageScanner] 会话快照已保存: 目标=%d, 保留会话=%d, Token=%d, 耗时=%v", len(targets), len(rawConvos), totalTokens, time.Since(start))
	return len(rawConvos), totalTokens, nil
}

func conversationChangeSignature(databasePath string) int64 {
	paths := []string{databasePath, databasePath + "-wal", databasePath + "-shm"}
	id := strings.TrimSuffix(filepath.Base(databasePath), filepath.Ext(databasePath))
	brainDir := filepath.Join(filepath.Dir(filepath.Dir(databasePath)), "brain", id, ".system_generated", "logs")
	transcripts := []string{
		filepath.Join(brainDir, "transcript.jsonl"),
		filepath.Join(brainDir, "transcript_full.jsonl"),
	}
	for _, path := range transcripts {
		if info, err := os.Stat(path); err == nil {
			if info.Size() > 0 {
				paths = append(paths, path)
				break
			}
			if path == transcripts[1] {
				paths = append(paths, path)
			}
		} else if path == transcripts[1] {
			if _, firstErr := os.Stat(transcripts[0]); firstErr == nil {
				paths = append(paths, transcripts[0])
			}
		}
	}

	signature := int64(17)
	for _, path := range paths {
		modified, length := int64(0), int64(0)
		if info, err := os.Stat(path); err == nil {
			modified = info.ModTime().UnixMilli()
			if info.Mode().IsRegular() {
				length = info.Size()
			}
		}
		signature = (signature*31+modified)*31 + length
	}
	return signature
}

func usageScanRawConversation(entries []ParsedEntry) RawConversation {
	first := entries[0]
	conversation := RawConversation{ConversationID: first.ConversationID, Title: first.conversationTitle, AppSource: first.AppSource}
	for _, entry := range entries {
		modelID, displayName := entry.ModelID, entry.DisplayName
		conversation.Entries = append(conversation.Entries, RawEntry{
			ResponseID: entry.ResponseID, Input: entry.Input, Output: entry.Output,
			CacheRead: entry.CacheRead, CacheWrite: entry.CacheWrite, Reasoning: entry.Reasoning,
			Unattributed: entry.Unattributed, Timestamp: entry.Timestamp, EpochMillis: entry.EpochMillis,
			AppSource:        entry.AppSource,
			ModelObservation: &RawObservation{CanonicalModelID: &modelID, DisplayName: &displayName},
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
