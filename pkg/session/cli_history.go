package session

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
)

type cliHistoryCacheEntry struct {
	mtimeNano int64
	size      int64
	items     map[string]CliConversation
}

// CLIHistoryRefCacheEntry 缓存 history.jsonl 扫描得到的有效会话 ID 列表。
type CLIHistoryRefCacheEntry struct {
	MtimeNano  int64
	Size       int64
	SessionIDs []string
	Invalid    bool
}

// CLIHistoryRefCache 为 CLI history.jsonl 会话引用扫描提供零值可用的线程安全缓存。
type CLIHistoryRefCache struct {
	mu      sync.RWMutex
	entries map[string]CLIHistoryRefCacheEntry
}

func (c *CLIHistoryRefCache) Get(path string) (CLIHistoryRefCacheEntry, bool) {
	if c == nil {
		return CLIHistoryRefCacheEntry{}, false
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.entries == nil {
		return CLIHistoryRefCacheEntry{}, false
	}
	entry, ok := c.entries[path]
	return entry, ok
}

func (c *CLIHistoryRefCache) Put(path string, entry CLIHistoryRefCacheEntry) {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.entries == nil {
		c.entries = make(map[string]CLIHistoryRefCacheEntry)
	}
	if len(c.entries) > 32 {
		clear(c.entries)
	}
	c.entries[path] = entry
	c.mu.Unlock()
}

func (c *CLIHistoryRefCache) Clear() {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.entries != nil {
		clear(c.entries)
	}
	c.mu.Unlock()
}

var (
	cliHistoryCacheMu sync.Mutex
	cliHistoryCache   = make(map[string]cliHistoryCacheEntry)
)

// CLI 会话历史读取。
//
// 读取 `~/.gemini/antigravity-cli/history.jsonl`，按 conversationId 聚合，
// 跳过斜杠命令，标题取最近一次真实输入。

// CliConversation CLI 历史中的单个会话。
type CliConversation struct {
	ID              string
	Title           string
	WorkspacePath   string
	StepCount       int
	TimestampMillis int64
}

// DecodeCLIHistoryLine 统一解析 CLI JSONL 行，并兼容文件首行 UTF-8 BOM。
func DecodeCLIHistoryLine(line string, target any) bool {
	line = strings.TrimSpace(line)
	line = strings.TrimSpace(strings.TrimPrefix(line, "\ufeff"))
	return line != "" && json.Unmarshal([]byte(line), target) == nil
}

// ReadCliHistory 解析 CLI 历史文件；文件不存在或损坏时返回空集合。
func ReadCliHistory(historyFile string) map[string]CliConversation {
	result := make(map[string]CliConversation)
	fi, err := os.Stat(historyFile)
	if err != nil || fi.IsDir() || fi.Size() == 0 {
		return result
	}
	mtimeNano := fi.ModTime().UnixNano()
	fileSize := fi.Size()

	cliHistoryCacheMu.Lock()
	if cached, ok := cliHistoryCache[historyFile]; ok && cached.mtimeNano == mtimeNano && cached.size == fileSize {
		cloned := maps.Clone(cached.items)
		cliHistoryCacheMu.Unlock()
		return cloned
	}
	cliHistoryCacheMu.Unlock()

	result, ok := parseCliHistoryFile(historyFile, fi.ModTime().UnixMilli())
	if !ok {
		return result
	}
	cliHistoryCacheMu.Lock()
	if _, exists := cliHistoryCache[historyFile]; !exists && len(cliHistoryCache) >= 16 {
		clear(cliHistoryCache)
	}
	cliHistoryCache[historyFile] = cliHistoryCacheEntry{
		mtimeNano: mtimeNano,
		size:      fileSize,
		items:     maps.Clone(result),
	}
	cliHistoryCacheMu.Unlock()
	return result
}

func parseCliHistoryFile(historyFile string, fallbackTs int64) (map[string]CliConversation, bool) {
	result := make(map[string]CliConversation)
	file, err := os.Open(historyFile)
	if err != nil {
		return result, false
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		var entry map[string]any
		if !DecodeCLIHistoryLine(scanner.Text(), &entry) {
			continue
		}
		cid := strings.TrimSpace(stringValueOf(entry["conversationId"]))
		if cid == "" || !IsValidSessionID(cid) {
			continue
		}

		display := stringValueOf(entry["display"])
		workspace := SanitizeWorkspacePath(stringValueOf(entry["workspace"]))
		// 缺失时间戳时先记 0，避免文件 mtime 覆盖真实时间；聚合后再回填兜底值
		rawTs := int64ValueOf(entry["timestamp"])
		ts := int64(0)
		switch {
		case rawTs <= 0:
			ts = 0
		case rawTs < 10_000_000_000:
			ts = rawTs * 1000
		default:
			ts = rawTs
		}

		isSlash := strings.HasPrefix(display, "/") || stringValueOf(entry["type"]) == "slash_command"
		existing, exists := result[cid]
		if !exists {
			title := display
			if isSlash || strings.TrimSpace(title) == "" {
				title = "CLI 会话"
			}
			steps := 0
			if !isSlash {
				steps = 1
			}
			result[cid] = CliConversation{
				ID:              cid,
				Title:           title,
				WorkspacePath:   workspace,
				StepCount:       steps,
				TimestampMillis: ts,
			}
			continue
		}

		steps := existing.StepCount
		if !isSlash {
			steps++
		}
		title := existing.Title
		if !isSlash && strings.TrimSpace(display) != "" {
			title = display
		}
		ws := existing.WorkspacePath
		if ws == "" && workspace != "" {
			ws = workspace
		}
		result[cid] = CliConversation{
			ID:              cid,
			Title:           title,
			WorkspacePath:   ws,
			StepCount:       steps,
			TimestampMillis: max(existing.TimestampMillis, ts),
		}
	}

	for id, conv := range result {
		if conv.TimestampMillis == 0 {
			conv.TimestampMillis = fallbackTs
			result[id] = conv
		}
	}
	return result, true
}

// ReadCLIHistoryRefs 读取 CLI history.jsonl 中的合法会话引用 ID（按固定文件快照扫描并支持缓存）。
func ReadCLIHistoryRefs(ctx context.Context, path string, cache *CLIHistoryRefCache) ([]string, error) {
	if ctx != nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("invalid CLI history")
	}
	if cache != nil {
		if cached, ok := cache.Get(path); ok && cached.MtimeNano == info.ModTime().UnixNano() && cached.Size == info.Size() {
			ids := slices.Clone(cached.SessionIDs)
			if cached.Invalid {
				return ids, fmt.Errorf("invalid CLI history")
			}
			return ids, nil
		}
	}

	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	info, err = f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("invalid CLI history")
	}

	captured, invalid, err := scanCLIHistoryRefIDs(ctx, f, info.Size())
	if err != nil {
		return captured, err
	}
	current, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !os.SameFile(info, current) || info.Size() != current.Size() || !info.ModTime().Equal(current.ModTime()) {
		return nil, fmt.Errorf("CLI history changed during scan")
	}
	if cache != nil {
		cache.Put(path, CLIHistoryRefCacheEntry{
			MtimeNano:  info.ModTime().UnixNano(),
			Size:       info.Size(),
			SessionIDs: slices.Clone(captured),
			Invalid:    invalid,
		})
	}
	if invalid {
		return captured, fmt.Errorf("invalid CLI history")
	}
	return captured, nil
}

func scanCLIHistoryRefIDs(ctx context.Context, f *os.File, size int64) ([]string, bool, error) {
	var captured []string
	// Scan a fixed snapshot so an actively appended history cannot keep the read open indefinitely.
	scanner := bufio.NewScanner(io.NewSectionReader(f, 0, size))
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	invalid := false
	for scanner.Scan() {
		if ctx != nil && ctx.Err() != nil {
			return nil, false, ctx.Err()
		}
		if strings.TrimSpace(scanner.Text()) == "" {
			continue
		}
		var raw json.RawMessage
		if !DecodeCLIHistoryLine(scanner.Text(), &raw) {
			invalid = true
			continue
		}
		var entry map[string]json.RawMessage
		if err := json.Unmarshal(raw, &entry); err != nil || entry == nil {
			continue
		}
		var id string
		if value, exists := entry["conversationId"]; exists {
			if err := json.Unmarshal(value, &id); err != nil {
				invalid = true
				continue
			}
		}
		if id == "" {
			if value, exists := entry["sessionId"]; exists {
				if err := json.Unmarshal(value, &id); err != nil {
					invalid = true
					continue
				}
			}
		}
		if trimmed := strings.TrimSpace(id); IsValidSessionID(trimmed) {
			captured = append(captured, trimmed)
		}
	}
	if err := scanner.Err(); err != nil {
		return captured, false, err
	}
	return captured, invalid, nil
}

// IsValidSessionID 过滤明显非法的会话 ID。
func IsValidSessionID(id string) bool {
	if len(id) < 8 || len(id) > 128 {
		return false
	}
	for _, ch := range id {
		if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') ||
			(ch >= '0' && ch <= '9') || ch == '-' || ch == '_' {
			continue
		}
		return false
	}
	return true
}

// SanitizeWorkspacePath 清理工作区路径。
//
// 依次剥离 file:// 前缀与 localhost 主机段、解码百分号转义、统一分隔符并修正 Windows 盘符，
// 避免 `file:///Users/foo%20bar` 这类 URI 在工程胶囊里显示成畸形路径。
func SanitizeWorkspacePath(raw string) string {
	path := strings.TrimSpace(strings.ToValidUTF8(raw, ""))
	if path == "" {
		return ""
	}
	var builder strings.Builder
	for _, ch := range path {
		if ch < ' ' || ch == 127 {
			continue
		}
		builder.WriteRune(ch)
	}
	path = strings.TrimSpace(builder.String())
	if path == "" {
		return ""
	}

	if len(path) >= 7 && strings.EqualFold(path[:7], "file://") {
		path = path[7:]
		if len(path) >= 10 && strings.HasPrefix(path, "localhost/") {
			path = path[len("localhost"):]
		}
	}
	if decoded, err := url.PathUnescape(path); err == nil {
		path = decoded
	}
	path = strings.ReplaceAll(path, "\\", "/")

	// 对齐 Windows 盘符：/C:/foo -> C:/foo
	if len(path) >= 3 && path[0] == '/' && isASCIILetter(path[1]) && path[2] == ':' {
		path = path[1:]
	}

	path = strings.TrimRight(path, "/")
	if path == "/" {
		return ""
	}
	return path
}

func isASCIILetter(ch byte) bool {
	return (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z')
}

func stringValueOf(value any) string {
	if s, ok := value.(string); ok {
		return s
	}
	return ""
}

func int64ValueOf(value any) int64 {
	switch n := value.(type) {
	case float64:
		return int64(n)
	case int64:
		return n
	case int:
		return int64(n)
	}
	return 0
}
