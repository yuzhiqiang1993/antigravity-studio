package session

import (
	"bufio"
	"encoding/json"
	"maps"
	"net/url"
	"os"
	"strings"
	"sync"
)

type cliHistoryCacheEntry struct {
	mtimeNano int64
	size      int64
	items     map[string]CliConversation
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

	fallbackTs := fi.ModTime().UnixMilli()
	file, err := os.Open(historyFile)
	if err != nil {
		return result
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
		updated := max(existing.TimestampMillis, ts)
		result[cid] = CliConversation{
			ID:              cid,
			Title:           title,
			WorkspacePath:   ws,
			StepCount:       steps,
			TimestampMillis: updated,
		}
	}

	for id, conv := range result {
		if conv.TimestampMillis == 0 {
			conv.TimestampMillis = fallbackTs
			result[id] = conv
		}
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
	path := strings.TrimSpace(SanitizeUTF8(raw))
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
