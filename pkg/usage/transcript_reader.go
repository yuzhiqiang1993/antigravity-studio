package usage

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

// ReadTranscriptEntries 从 brain/<id>/.system_generated/logs/transcript.jsonl (或 transcript_full.jsonl)
// 流式提取会话用量条目。
func ReadTranscriptEntries(transcriptPath string, conversationID string, appSource string) ([]ParsedEntry, string, error) {
	fi, err := os.Stat(transcriptPath)
	if err != nil {
		return nil, "", err
	}
	if !fi.Mode().IsRegular() {
		return nil, "", fmt.Errorf("transcript is not a regular file: %s", transcriptPath)
	}

	brainDir := resolveBrainDirFromTranscriptPath(transcriptPath, conversationID)
	title, resolvedSource := resolveBrainTitleAndSourceFromBrainDir(brainDir, conversationID, appSource)

	file, err := os.Open(transcriptPath)
	if err != nil {
		return nil, title, err
	}
	defer file.Close()
	if fi.Size() == 0 {
		return nil, title, nil
	}

	fallbackTs := fi.ModTime().UnixMilli()
	reader := bufio.NewReaderSize(file, 64*1024)
	var rawEntries []ParsedEntry
	lineNum := 0
	for {
		rawLine, oversized, readErr := session.ReadJSONLLine(reader, session.MaxTranscriptLineBytes)
		if readErr != nil && !errors.Is(readErr, io.EOF) {
			return nil, title, readErr
		}
		if len(rawLine) > 0 || oversized {
			lineNum++
		}
		if !oversized && len(rawLine) > 0 {
			trimmedBytes := bytes.TrimSpace(rawLine)
			if lineNum == 1 {
				trimmedBytes = bytes.TrimSpace(bytes.TrimPrefix(trimmedBytes, []byte("\xef\xbb\xbf")))
			}
			if len(trimmedBytes) > 0 && trimmedBytes[0] == '{' {
				trimmed := string(trimmedBytes)
				if containsTranscriptUsageKeyword(trimmed) {
					extracted := parseTranscriptUsageLine(trimmed, conversationID, resolvedSource, fallbackTs, lineNum)
					rawEntries = append(rawEntries, extracted...)
				}
			}
		}
		if errors.Is(readErr, io.EOF) {
			break
		}
	}
	if len(rawEntries) == 0 {
		return nil, title, nil
	}
	return mergeConversationUsage(rawEntries, nil), title, nil
}

func resolveBrainDirFromTranscriptPath(transcriptPath, conversationID string) string {
	logsDir := filepath.Dir(transcriptPath)
	sysDir := filepath.Dir(logsDir)
	if strings.EqualFold(filepath.Base(logsDir), "logs") && strings.EqualFold(filepath.Base(sysDir), ".system_generated") {
		return filepath.Dir(sysDir)
	}
	return filepath.Join(filepath.Dir(logsDir), "brain", conversationID)
}

func containsTranscriptUsageKeyword(s string) bool {
	lower := strings.ToLower(s)
	return strings.Contains(lower, "usage") ||
		strings.Contains(lower, "tokens") ||
		strings.Contains(lower, "tool_calls") ||
		strings.Contains(lower, "toolcalls")
}

type transcriptUsageContext struct {
	usage     map[string]any
	container map[string]any
}

func findTranscriptUsageContext(obj map[string]any) *transcriptUsageContext {
	usageKeys := []string{"usage", "model_usage", "modelUsage", "usage_metadata", "usageMetadata"}
	if meta, ok := obj["metadata"].(map[string]any); ok {
		for _, k := range usageKeys {
			if u, ok := meta[k].(map[string]any); ok {
				return &transcriptUsageContext{usage: u, container: meta}
			}
		}
	}
	for _, k := range usageKeys {
		if u, ok := obj[k].(map[string]any); ok {
			return &transcriptUsageContext{usage: u, container: obj}
		}
	}
	for _, ck := range []string{"chat_model", "chatModel"} {
		if chat, ok := obj[ck].(map[string]any); ok {
			for _, k := range usageKeys {
				if u, ok := chat[k].(map[string]any); ok {
					return &transcriptUsageContext{usage: u, container: chat}
				}
			}
		}
	}
	return nil
}

func parseTranscriptUsageLine(line, conversationID, appSource string, fallbackTs int64, lineNum int) []ParsedEntry {
	dec := json.NewDecoder(strings.NewReader(line))
	dec.UseNumber()
	var obj map[string]any
	if err := dec.Decode(&obj); err != nil || len(obj) == 0 {
		return nil
	}

	var contexts []transcriptUsageContext
	if primary := findTranscriptUsageContext(obj); primary != nil {
		contexts = append(contexts, *primary)
	}
	for _, tk := range []string{"tool_calls", "toolCalls"} {
		if arr, ok := obj[tk].([]any); ok {
			for _, item := range arr {
				if tcObj, ok := item.(map[string]any); ok {
					if ctx := findTranscriptUsageContext(tcObj); ctx != nil {
						contexts = append(contexts, *ctx)
					}
				}
			}
		}
	}
	if len(contexts) == 0 {
		return nil
	}

	var results []ParsedEntry
	for idx, ctx := range contexts {
		entry, ok := buildTranscriptParsedEntry(ctx.usage, ctx.container, obj, conversationID, appSource, fallbackTs, lineNum, idx)
		if ok {
			results = append(results, entry)
		}
	}
	return results
}

type transcriptTokenField struct {
	value int64
	known bool
}

func readTranscriptTokenField(m map[string]any, keys ...string) transcriptTokenField {
	for _, k := range keys {
		raw, exists := m[k]
		if !exists || raw == nil {
			continue
		}
		switch v := raw.(type) {
		case json.Number:
			if i, err := v.Int64(); err == nil && i >= 0 {
				return transcriptTokenField{value: i, known: true}
			}
			if f, err := v.Float64(); err == nil && f >= 0 && f <= math.MaxInt64 {
				return transcriptTokenField{value: int64(f), known: true}
			}
		case float64:
			if v >= 0 && v <= math.MaxInt64 {
				return transcriptTokenField{value: int64(v), known: true}
			}
		case string:
			if i, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64); err == nil && i >= 0 {
				return transcriptTokenField{value: i, known: true}
			}
		}
	}
	return transcriptTokenField{}
}

func readNestedTranscriptTokenField(m map[string]any, parentKeys []string, childKeys []string) transcriptTokenField {
	for _, pk := range parentKeys {
		if child, ok := m[pk].(map[string]any); ok {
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

func readTranscriptString(maps []*map[string]any, keys ...string) string {
	for _, mp := range maps {
		if mp == nil || *mp == nil {
			continue
		}
		m := *mp
		for _, k := range keys {
			raw, exists := m[k]
			if !exists || raw == nil {
				continue
			}
			switch v := raw.(type) {
			case string:
				if s := strings.TrimSpace(v); s != "" {
					return s
				}
			case json.Number:
				if s := strings.TrimSpace(v.String()); s != "" {
					return s
				}
			}
		}
	}
	return ""
}

func buildTranscriptParsedEntry(usage, container, root map[string]any, conversationID, appSource string, fallbackTs int64, lineNum, callIdx int) (ParsedEntry, bool) {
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
		return ParsedEntry{}, false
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

	var entry ParsedEntry
	entry.Input = inputValue
	entry.Output = outputValue
	entry.CacheRead = rawCacheRead.value
	entry.CacheWrite = rawCacheWrite.value
	entry.Reasoning = rawReasoning.value
	entry.TotalTokens = reportedTotal.value
	entry.UsageIncomplete = !reportedInput.known || !rawOutput.known || inconsistentOutput
	normalizeUsageCounts(&entry)
	if entry.TotalTokens <= 0 && !reportedInput.known && !rawOutput.known {
		return ParsedEntry{}, false
	}

	var metaMap map[string]any
	if m, ok := root["metadata"].(map[string]any); ok {
		metaMap = m
	}
	searchMaps := []*map[string]any{&usage, &container, &metaMap, &root}

	respID := readTranscriptString(searchMaps[:2], "response_id", "responseId", "message_id", "messageId", "id")
	if respID == "" {
		respID = fmt.Sprintf("transcript-%d-%d", lineNum, callIdx)
		entry.UsageIncomplete = true
	}
	entry.ResponseID = respID
	entry.RecordID = fmt.Sprintf("%s:%s:transcript:%d:%d", appSource, conversationID, lineNum, callIdx)
	entry.ConversationID = conversationID
	entry.AppSource = appSource

	rawModelID := readTranscriptString(searchMaps,
		"response_model", "responseModel", "provider_model_id", "providerModelId",
		"model", "model_id", "modelId", "runtime_model_id", "runtimeModelId",
		"model_enum", "modelEnum", "requested_model_id", "requestedModelId")
	if n, err := strconv.ParseInt(rawModelID, 10, 64); err == nil && n >= 1000 && n <= math.MaxInt32 {
		rawModelID = fmt.Sprintf("MODEL_PLACEHOLDER_M%d", n-1000)
	}
	rawDisplayName := readTranscriptString(searchMaps, "display_name", "displayName", "model_display_name", "modelDisplayName")
	entry.RawModelID = rawModelID
	entry.RawDisplayName = rawDisplayName
	entry.ModelID, entry.DisplayName = store.ResolveModelIdentity(rawModelID, rawDisplayName)
	entry.IdentityUncertain = store.UsageIdentityUncertain(rawModelID)

	epochMillis, iso := parseTranscriptTimestamp(searchMaps)
	entry.TimeEstimated = epochMillis <= 0
	if entry.TimeEstimated {
		epochMillis = fallbackTs
	}
	if iso == "" {
		iso = time.UnixMilli(epochMillis).UTC().Format(time.RFC3339Nano)
	}
	entry.EpochMillis = epochMillis
	entry.Timestamp = iso
	return entry, true
}

func parseTranscriptTimestamp(maps []*map[string]any) (int64, string) {
	keys := []string{"created_at", "createdAt", "timestamp"}
	for _, mp := range maps {
		if mp == nil || *mp == nil {
			continue
		}
		m := *mp
		for _, k := range keys {
			raw, exists := m[k]
			if !exists || raw == nil {
				continue
			}
			switch v := raw.(type) {
			case string:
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
			case json.Number:
				if n, err := v.Int64(); err == nil && n > 0 {
					return normalizeTranscriptEpoch(n)
				}
				if f, err := v.Float64(); err == nil && f > 0 {
					return normalizeTranscriptEpoch(int64(f))
				}
			case float64:
				if v > 0 {
					return normalizeTranscriptEpoch(int64(v))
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
