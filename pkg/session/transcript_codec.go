package session

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
)

// ForEachTranscriptJSONLine 流式遍历 JSONL 中以 '{' 开头且未超长的有效行：
// 1-based lineNum 与物理行保持一致，并自动剥离首行 UTF-8 BOM。
func ForEachTranscriptJSONLine(ctx context.Context, r io.Reader, fn func(lineNum int, trimmedJSON []byte) error) error {
	if ctx == nil {
		ctx = context.Background()
	}
	reader := bufio.NewReaderSize(r, transcriptReaderBufSize)
	for lineIdx := 0; ; lineIdx++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		rawLine, oversized, readErr := ReadJSONLLine(reader, MaxTranscriptLineBytes)
		if readErr != nil && !errors.Is(readErr, io.EOF) {
			return fmt.Errorf("流式读取会话转录第 %d 行失败: %w", lineIdx+1, readErr)
		}
		if !oversized && len(rawLine) > 0 {
			trimmed := bytes.TrimSpace(rawLine)
			if lineIdx == 0 {
				trimmed = bytes.TrimSpace(bytes.TrimPrefix(trimmed, []byte("\xef\xbb\xbf")))
			}
			if len(trimmed) > 0 && trimmed[0] == '{' {
				if err := fn(lineIdx+1, trimmed); err != nil {
					return err
				}
			}
		}
		if errors.Is(readErr, io.EOF) {
			break
		}
	}
	return nil
}

// TranscriptUsageContext 只在当前 JSONL 行的回调内有效，不持有跨行的原文副本。
type TranscriptUsageContext struct {
	Usage     jsonwire.Object
	Container jsonwire.Object
	Metadata  jsonwire.Object
	Root      jsonwire.Object
}

// ExtractTranscriptUsageContexts 按 metadata、根对象和 chat_model 的顺序定位用量，
// 再独立计入工具调用。跳过正文、图片和工具实参的反序列化。
func ExtractTranscriptUsageContexts(line []byte) []TranscriptUsageContext {
	root := jsonwire.ParseObject(line)
	if root == nil {
		// 旧版 Decoder.Decode 只要求行首为完整对象，允许其后还有内容。
		end := jsonwire.ValueEnd(line, 0)
		if end <= 0 || end >= len(line) {
			return nil
		}
		root = jsonwire.ParseObject(line[:end])
	}
	if len(root) == 0 {
		return nil
	}
	metadata := root.Object("metadata")
	var contexts []TranscriptUsageContext
	add := func(event, meta jsonwire.Object) {
		usage, container := findTranscriptUsage(event, meta)
		if usage != nil {
			contexts = append(contexts, TranscriptUsageContext{Usage: usage, Container: container, Metadata: metadata, Root: root})
		}
	}
	add(root, metadata)
	for _, key := range []string{"tool_calls", "toolCalls"} {
		jsonwire.ScanArray(root[key], 0, func(_, _ int, raw []byte) {
			if tool := jsonwire.ViewObject(raw); tool != nil {
				add(tool, tool.Object("metadata"))
			}
		})
	}
	return contexts
}

func findTranscriptUsage(event, metadata jsonwire.Object) (jsonwire.Object, jsonwire.Object) {
	find := func(container jsonwire.Object) jsonwire.Object {
		for _, key := range []string{"usage", "model_usage", "modelUsage", "usage_metadata", "usageMetadata"} {
			if usage := container.Object(key); usage != nil {
				return usage
			}
		}
		return nil
	}
	for _, container := range []jsonwire.Object{metadata, event} {
		if usage := find(container); usage != nil {
			return usage, container
		}
	}
	for _, key := range []string{"chat_model", "chatModel"} {
		container := event.Object(key)
		if usage := find(container); usage != nil {
			return usage, container
		}
	}
	return nil, nil
}

// TranscriptUsageCounts 表示从 transcript usage 对象提取并完成重叠口径扣除后的纯格式计数。
type TranscriptUsageCounts struct {
	Input       int64
	Output      int64
	CacheRead   int64
	CacheWrite  int64
	Reasoning   int64
	TotalTokens int64
	Incomplete  bool
	HasInput    bool
	HasOutput   bool
}

type transcriptTokenField struct {
	value int64
	known bool
}

func readTranscriptTokenField(m jsonwire.Object, keys ...string) transcriptTokenField {
	for _, k := range keys {
		if number, ok := m.Number(k); ok {
			if i, err := number.Int64(); err == nil && i >= 0 {
				return transcriptTokenField{value: i, known: true}
			}
			if f, err := number.Float64(); err == nil && f >= 0 && f <= math.MaxInt64 {
				return transcriptTokenField{value: int64(f), known: true}
			}
		} else if text, ok := m.String(k); ok {
			if i, err := strconv.ParseInt(strings.TrimSpace(text), 10, 64); err == nil && i >= 0 {
				return transcriptTokenField{value: i, known: true}
			}
		}
	}
	return transcriptTokenField{}
}

func readNestedTranscriptTokenField(m jsonwire.Object, parentKeys []string, childKeys []string) transcriptTokenField {
	for _, pk := range parentKeys {
		if child := m.Object(pk); child != nil {
			if f := readTranscriptTokenField(child, childKeys...); f.known {
				return f
			}
		}
	}
	return transcriptTokenField{}
}

func firstKnownTranscriptField(fields ...transcriptTokenField) transcriptTokenField {
	for _, f := range fields {
		if f.known {
			return f
		}
	}
	return transcriptTokenField{}
}

// ParseTranscriptUsageCounts 提取并归一化输入（含 cache 扣除）、输出（含 reasoning 扣除）等用量计数。
func ParseTranscriptUsageCounts(usage jsonwire.Object) (TranscriptUsageCounts, bool) {
	reportedInput := readTranscriptTokenField(usage,
		"input_tokens", "inputTokens", "prompt_tokens", "promptTokens", "prompt_token_count", "promptTokenCount", "input")
	aggregateOutput := readTranscriptTokenField(usage,
		"output_tokens", "outputTokens", "completion_tokens", "completionTokens", "output")
	responseOutput := readTranscriptTokenField(usage,
		"response_output_tokens", "responseOutputTokens", "candidates_token_count", "candidatesTokenCount")
	flatCacheRead := readTranscriptTokenField(usage,
		"cache_read_tokens", "cacheReadTokens", "cache_read_input_tokens", "cacheReadInputTokens", "cache_read")
	detailedCacheRead := readNestedTranscriptTokenField(usage,
		[]string{"input_tokens_details", "inputTokensDetails", "prompt_tokens_details", "promptTokensDetails"},
		[]string{"cached_tokens", "cachedTokens"})
	geminiCacheRead := readTranscriptTokenField(usage, "cached_content_token_count", "cachedContentTokenCount")
	rawCacheRead := firstKnownTranscriptField(flatCacheRead, detailedCacheRead, geminiCacheRead)
	rawCacheWrite := readTranscriptTokenField(usage,
		"cache_write_tokens", "cacheWriteTokens", "cache_creation_input_tokens", "cacheCreationInputTokens", "cache_write")
	flatReasoning := readTranscriptTokenField(usage,
		"thinking_output_tokens", "thinkingOutputTokens", "reasoning_tokens", "reasoningTokens",
		"thoughts_token_count", "thoughtsTokenCount", "thinking")
	detailedReasoning := readNestedTranscriptTokenField(usage,
		[]string{"completion_tokens_details", "completionTokensDetails", "output_tokens_details", "outputTokensDetails"},
		[]string{"reasoning_tokens", "reasoningTokens"})
	rawReasoning := firstKnownTranscriptField(flatReasoning, detailedReasoning)
	reportedTotal := readTranscriptTokenField(usage,
		"total_tokens", "totalTokens", "total_token_count", "totalTokenCount")

	anyKnown := reportedInput.known || aggregateOutput.known || responseOutput.known ||
		rawCacheRead.known || rawCacheWrite.known || rawReasoning.known || reportedTotal.known
	if !anyKnown {
		return TranscriptUsageCounts{}, false
	}

	rawOutput := firstKnownTranscriptField(responseOutput, aggregateOutput)
	inputIncludesCache := !flatCacheRead.known && !rawCacheWrite.known && (detailedCacheRead.known || geminiCacheRead.known)
	inputValue := reportedInput.value
	if inputIncludesCache {
		if inputValue >= rawCacheRead.value {
			inputValue -= rawCacheRead.value
		} else {
			inputValue = 0
		}
	}

	outputIncludesReasoning := !responseOutput.known && aggregateOutput.known && rawReasoning.known &&
		(!reportedTotal.known ||
			reportedTotal.value == inputValue+rawCacheRead.value+rawCacheWrite.value+aggregateOutput.value ||
			reportedTotal.value == reportedInput.value+aggregateOutput.value)
	outputValue := rawOutput.value
	if outputIncludesReasoning {
		if outputValue >= rawReasoning.value {
			outputValue -= rawReasoning.value
		} else {
			outputValue = 0
		}
	}

	inconsistentOutput := (responseOutput.known && aggregateOutput.known &&
		(responseOutput.value > aggregateOutput.value || rawReasoning.value != aggregateOutput.value-responseOutput.value)) ||
		(outputIncludesReasoning && rawOutput.value < rawReasoning.value)

	return TranscriptUsageCounts{
		Input:       inputValue,
		Output:      outputValue,
		CacheRead:   rawCacheRead.value,
		CacheWrite:  rawCacheWrite.value,
		Reasoning:   rawReasoning.value,
		TotalTokens: reportedTotal.value,
		Incomplete:  !reportedInput.known || !rawOutput.known || inconsistentOutput,
		HasInput:    reportedInput.known,
		HasOutput:   rawOutput.known,
	}, true
}

// ReadTranscriptString 按优先级从多个对象 map 中读取首个非空字符串或数字字符串字段。
func ReadTranscriptString(maps []jsonwire.Object, keys ...string) string {
	for _, m := range maps {
		if m == nil {
			continue
		}
		for _, k := range keys {
			if value, ok := m.String(k); ok && strings.TrimSpace(value) != "" {
				return strings.TrimSpace(value)
			}
			if number, ok := m.Number(k); ok {
				return number.String()
			}
		}
	}
	return ""
}

// ParseTranscriptTimestamp 按优先级从多个对象 map 中提取并归一化毫秒时间戳及 RFC3339Nano 字符串。
func ParseTranscriptTimestamp(maps []jsonwire.Object) (int64, string) {
	keys := []string{"created_at", "createdAt", "timestamp"}
	for _, m := range maps {
		if m == nil {
			continue
		}
		for _, k := range keys {
			if v, ok := m.String(k); ok {
				s := strings.TrimSpace(v)
				if s == "" {
					continue
				}
				if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
					return t.UnixMilli(), t.UTC().Format(time.RFC3339Nano)
				}
				if n, err := strconv.ParseInt(s, 10, 64); err == nil && n > 0 {
					return normalizeTranscriptEpoch(n)
				}
			} else if v, ok := m.Number(k); ok {
				if n, err := v.Int64(); err == nil && n > 0 {
					return normalizeTranscriptEpoch(n)
				}
				if f, err := v.Float64(); err == nil && f > 0 {
					return normalizeTranscriptEpoch(int64(f))
				}
			}
		}
	}
	return 0, ""
}

func normalizeTranscriptEpoch(n int64) (int64, string) {
	if n < 10_000_000_000 {
		n *= 1000
	}
	return n, time.UnixMilli(n).UTC().Format(time.RFC3339Nano)
}
