package session

import (
	"bufio"
	"encoding/json"
	"os"
	"strings"
	"sync"
	"time"
)

// TranscriptMeta transcript.jsonl 提炼出的会话元数据。
//
// 步数以 `USER_INPUT` 行计数，标题取首条用户输入，Token 取 usage 汇总。
type TranscriptMeta struct {
	Title               string
	StepCount           int
	LastTimestampMillis int64
	TotalTokens         int64
	ContextTokens       int64
}

type transcriptMetaCacheEntry struct {
	mtimeNano int64
	size      int64
	meta      TranscriptMeta
}

var (
	transcriptMetaCacheMu sync.Mutex
	transcriptMetaCache   = make(map[string]transcriptMetaCacheEntry)
)

const (
	transcriptHeadProbeLines   = 100
	transcriptFullScanLimit    = 5 * 1024 * 1024
	transcriptEstimateDivisor  = 8 * 1024
	maxTranscriptMetaCacheSize = 1024
)

// ReadTranscriptMeta 流式解析 transcript 日志；文件缺失或损坏时返回 nil。
func ReadTranscriptMeta(path string) *TranscriptMeta {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil
	}
	fi, err := os.Stat(path)
	if err != nil || fi.IsDir() || fi.Size() <= 0 {
		return nil
	}
	mtimeNano := fi.ModTime().UnixNano()
	fileSize := fi.Size()

	transcriptMetaCacheMu.Lock()
	if cached, ok := transcriptMetaCache[path]; ok && cached.mtimeNano == mtimeNano && cached.size == fileSize {
		cp := cached.meta
		transcriptMetaCacheMu.Unlock()
		return &cp
	}
	transcriptMetaCacheMu.Unlock()

	file, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer file.Close()

	meta := &TranscriptMeta{}

	if fileSize <= transcriptFullScanLimit {
		// 小/中文件：单遍顺序扫描，精准统计步数、标题、Token 与最后时间。
		scanner := newTranscriptScanner(file)
		for scanner.Scan() {
			line := strings.TrimSpace(strings.TrimPrefix(scanner.Text(), "\ufeff"))
			if line == "" {
				continue
			}
			isUserInput := strings.Contains(line, `"USER_INPUT"`)
			hasTokens := strings.Contains(line, "tokens") || strings.Contains(line, "usage")
			hasTimestamp := strings.Contains(line, "created_at") || strings.Contains(line, "timestamp")
			if !isUserInput && !hasTokens && !hasTimestamp {
				continue
			}
			var obj map[string]any
			if json.Unmarshal([]byte(line), &obj) != nil {
				continue
			}
			if isUserInput {
				meta.StepCount++
				if meta.Title == "" {
					meta.Title = extractTranscriptTitle(obj)
				}
			}
			if hasTimestamp {
				if ts := extractTranscriptTimestamp(obj); ts > meta.LastTimestampMillis {
					meta.LastTimestampMillis = ts
				}
			}
			if hasTokens {
				tokens, ctx := extractTranscriptTokens(obj)
				meta.TotalTokens += tokens
				if ctx > 0 {
					meta.ContextTokens = ctx
				}
			}
		}
		storeTranscriptMetaCache(path, mtimeNano, fileSize, *meta)
		return meta
	}

	// 超大文件：只探测头部 100 行，步数按体积估算。
	scanner := newTranscriptScanner(file)
	scanned := 0
	for scanned < transcriptHeadProbeLines && scanner.Scan() {
		line := strings.TrimSpace(strings.TrimPrefix(scanner.Text(), "\ufeff"))
		scanned++
		if line == "" {
			continue
		}
		if !strings.Contains(line, `"USER_INPUT"`) &&
			!strings.Contains(line, "created_at") &&
			!strings.Contains(line, "timestamp") {
			continue
		}
		var obj map[string]any
		if json.Unmarshal([]byte(line), &obj) != nil {
			continue
		}
		if strings.Contains(line, `"USER_INPUT"`) {
			meta.StepCount++
			if meta.Title == "" {
				meta.Title = extractTranscriptTitle(obj)
			}
		}
		if ts := extractTranscriptTimestamp(obj); ts > meta.LastTimestampMillis {
			meta.LastTimestampMillis = ts
		}
	}
	if modMs := fi.ModTime().UnixMilli(); modMs > meta.LastTimestampMillis {
		meta.LastTimestampMillis = modMs
	}
	if estimate := int(fileSize / transcriptEstimateDivisor); estimate > meta.StepCount {
		meta.StepCount = estimate
	}
	storeTranscriptMetaCache(path, mtimeNano, fileSize, *meta)
	return meta
}

func storeTranscriptMetaCache(path string, mtimeNano, size int64, meta TranscriptMeta) {
	transcriptMetaCacheMu.Lock()
	defer transcriptMetaCacheMu.Unlock()
	if _, exists := transcriptMetaCache[path]; !exists && len(transcriptMetaCache) >= maxTranscriptMetaCacheSize {
		clear(transcriptMetaCache)
	}
	transcriptMetaCache[path] = transcriptMetaCacheEntry{
		mtimeNano: mtimeNano,
		size:      size,
		meta:      meta,
	}
}

func newTranscriptScanner(file *os.File) *bufio.Scanner {
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
	return scanner
}

func extractTranscriptTitle(obj map[string]any) string {
	content := stringValueOf(obj["content"])
	cleaned := CleanRawPrompt(content)
	if cleaned == "" {
		cleaned = strings.TrimSpace(strings.NewReplacer("<USER_REQUEST>", "", "</USER_REQUEST>", "").Replace(content))
	}
	for _, line := range strings.Split(cleaned, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		return TruncateRunes(line, 50)
	}
	return ""
}

// TruncateRunes 按字符（而非字节）截断，避免把多字节字符切坏成非法 UTF-8。
func TruncateRunes(value string, max int) string {
	if max <= 0 {
		return ""
	}
	runes := []rune(value)
	if len(runes) <= max {
		return value
	}
	return string(runes[:max])
}

func extractTranscriptTimestamp(obj map[string]any) int64 {
	raw := stringValueOf(obj["created_at"])
	if raw == "" {
		raw = stringValueOf(obj["timestamp"])
	}
	if raw == "" {
		return int64ValueOf(obj["timestamp"])
	}
	if ts, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return ts.UnixMilli()
	}
	return int64ValueOf(raw)
}

func extractTranscriptTokens(obj map[string]any) (int64, int64) {
	usage, ok := obj["usage"].(map[string]any)
	if !ok {
		usage, ok = obj["modelUsage"].(map[string]any)
	}
	if !ok {
		return 0, 0
	}
	input := int64ValueOf(usage["input_tokens"])
	if input == 0 {
		input = int64ValueOf(usage["prompt_tokens"])
	}
	if input == 0 {
		input = int64ValueOf(usage["promptTokenCount"])
	}
	cacheRead := int64ValueOf(usage["cache_read_input_tokens"])
	if cacheRead == 0 {
		cacheRead = int64ValueOf(usage["cache_read_tokens"])
	}
	cacheWrite := int64ValueOf(usage["cache_creation_input_tokens"])
	if cacheWrite == 0 {
		cacheWrite = int64ValueOf(usage["cache_write_tokens"])
	}
	output := int64ValueOf(usage["output_tokens"])
	if output == 0 {
		output = int64ValueOf(usage["completion_tokens"])
	}
	if output == 0 {
		output = int64ValueOf(usage["candidatesTokenCount"])
	}
	total := input + cacheRead + cacheWrite + output
	return total, total
}

// cleanRawPrompt 清洗用户原始输入。
func CleanRawPrompt(raw string) string {
	text := strings.TrimSpace(raw)
	if text == "" {
		return ""
	}
	text = stripXMLTags(text)
	text = strings.TrimSpace(text)
	lines := strings.Split(text, "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		return line
	}
	return ""
}

func stripXMLTags(text string) string {
	var builder strings.Builder
	depth := 0
	for _, ch := range text {
		switch {
		case ch == '<':
			depth++
		case ch == '>':
			if depth > 0 {
				depth--
			}
		default:
			if depth == 0 {
				builder.WriteRune(ch)
			}
		}
	}
	return strings.TrimSpace(builder.String())
}
