package session

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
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
	transcriptMetaCacheMu  sync.Mutex
	transcriptMetaCache    = make(map[string]transcriptMetaCacheEntry)
	userRequestTagStripper = strings.NewReplacer("<USER_REQUEST>", "", "</USER_REQUEST>", "")
)

const (
	transcriptHeadProbeLines   = 100
	transcriptFullScanLimit    = 5 * 1024 * 1024
	transcriptEstimateDivisor  = 8 * 1024
	maxTranscriptMetaCacheSize = 16384

	transcriptReaderBufSize = 64 * 1024
	// MaxTranscriptLineBytes 流式 JSONL 单行读取上限；超出该上限的单行会被流式丢弃而不中断后续行。
	MaxTranscriptLineBytes = 64 * 1024 * 1024
)

// ReadJSONLLine 有界流式读取单行 JSONL；单行超过 maxBytes 时丢弃超长内容并标记 oversized=true。
func ReadJSONLLine(r *bufio.Reader, maxBytes int) ([]byte, bool, error) {
	var line []byte
	oversized := false
	for {
		frag, err := r.ReadSlice('\n')
		if !oversized {
			if len(line)+len(frag) > maxBytes {
				oversized = true
				line = nil
			} else if len(line) == 0 && !errors.Is(err, bufio.ErrBufferFull) {
				line = frag
			} else {
				line = append(line, frag...)
			}
		}
		if err == nil {
			return line, oversized, nil
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		if errors.Is(err, io.EOF) {
			if len(line) == 0 && !oversized {
				return nil, false, io.EOF
			}
			return line, oversized, nil
		}
		return nil, oversized, err
	}
}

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

	reader := bufio.NewReaderSize(file, transcriptReaderBufSize)
	// 普通文件单遍统计，超大文件只探测头部并按体积估算步数。
	fullScan := fileSize <= transcriptFullScanLimit
	for scanned := 0; fullScan || scanned < transcriptHeadProbeLines; scanned++ {
		line, oversized, err := ReadJSONLLine(reader, MaxTranscriptLineBytes)
		if !oversized && len(line) > 0 {
			scanTranscriptMetaLine(bytes.TrimSpace(bytes.TrimPrefix(line, []byte("\xef\xbb\xbf"))), meta, fullScan)
		}
		if err != nil {
			break
		}
	}
	if fullScan {
		storeTranscriptMetaCache(path, mtimeNano, fileSize, *meta)
		return meta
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

func scanTranscriptMetaLine(line []byte, meta *TranscriptMeta, includeTokens bool) {
	isUserInput := bytes.Contains(line, []byte(`"USER_INPUT"`))
	hasTokens := includeTokens && (bytes.Contains(line, []byte("tokens")) || bytes.Contains(line, []byte("usage")))
	hasTimestamp := bytes.Contains(line, []byte("created_at")) || bytes.Contains(line, []byte("timestamp"))
	if !isUserInput && !hasTokens && !hasTimestamp {
		return
	}
	obj := jsonwire.ParseObject(line)
	if obj == nil {
		return
	}
	if isUserInput {
		meta.StepCount++
		if meta.Title == "" {
			content, _ := obj.String("content")
			meta.Title = extractTranscriptTitle(content)
		}
	}
	if hasTimestamp {
		if ts := extractTranscriptTimestamp(obj); ts > meta.LastTimestampMillis {
			meta.LastTimestampMillis = ts
		}
	}
	if hasTokens {
		usage := obj.Object("usage")
		if usage == nil {
			usage = obj.Object("modelUsage")
		}
		tokens := transcriptTokenTotal(usage)
		meta.TotalTokens += tokens
		if tokens > 0 {
			meta.ContextTokens = tokens
		}
	}
}

func storeTranscriptMetaCache(path string, mtimeNano, size int64, meta TranscriptMeta) {
	transcriptMetaCacheMu.Lock()
	defer transcriptMetaCacheMu.Unlock()
	if _, exists := transcriptMetaCache[path]; !exists {
		evictCacheFraction(transcriptMetaCache, maxTranscriptMetaCacheSize)
	}
	transcriptMetaCache[path] = transcriptMetaCacheEntry{
		mtimeNano: mtimeNano,
		size:      size,
		meta:      meta,
	}
}

func extractTranscriptTitle(content string) string {
	cleaned := CleanRawPrompt(content)
	if cleaned == "" {
		cleaned = strings.TrimSpace(userRequestTagStripper.Replace(content))
	}
	for _, line := range strings.Split(cleaned, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		// 标题会进入长寿命缓存，短首行也要脱离整段提示词的底层存储。
		return strings.Clone(TruncateRunes(line, 50))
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

func extractTranscriptTimestamp(obj jsonwire.Object) int64 {
	raw, _ := obj.String("created_at")
	if raw == "" {
		raw, _ = obj.String("timestamp")
	}
	if raw == "" {
		return numericInt64(obj, "timestamp")
	}
	if ts, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return ts.UnixMilli()
	}
	return 0
}

// 会话索引沿用旧格式，只接受数值且按别名回退。账单口径另行区分显式零与未知值。
func numericInt64(obj jsonwire.Object, keys ...string) int64 {
	for _, key := range keys {
		if n, ok := obj.Number(key); ok {
			if v, err := n.Float64(); err == nil && int64(v) != 0 {
				return int64(v)
			}
		}
	}
	return 0
}

func transcriptTokenTotal(usage jsonwire.Object) int64 {
	return numericInt64(usage, "input_tokens", "prompt_tokens", "promptTokenCount") +
		numericInt64(usage, "cache_read_input_tokens", "cache_read_tokens") +
		numericInt64(usage, "cache_creation_input_tokens", "cache_write_tokens") +
		numericInt64(usage, "output_tokens", "completion_tokens", "candidatesTokenCount")
}

// CleanRawPrompt 清洗用户原始输入。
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
