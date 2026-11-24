package usage

import (
	"context"
	"fmt"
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
	var rawEntries []ParsedEntry
	err = session.ForEachTranscriptJSONLine(context.Background(), file, func(lineNum int, trimmedBytes []byte) error {
		if containsTranscriptUsageKeyword(string(trimmedBytes)) {
			rawEntries = append(rawEntries, parseTranscriptUsageLine(trimmedBytes, conversationID, resolvedSource, fallbackTs, lineNum)...)
		}
		return nil
	})
	if err != nil {
		return nil, title, err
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

func parseTranscriptUsageLine(rawLine []byte, conversationID, appSource string, fallbackTs int64, lineNum int) []ParsedEntry {
	obj, ok := session.DecodeTranscriptObject(rawLine)
	if !ok {
		return nil
	}
	contexts := session.ExtractTranscriptUsageContexts(obj)
	if len(contexts) == 0 {
		return nil
	}

	var results []ParsedEntry
	for idx, ctx := range contexts {
		entry, ok := buildTranscriptParsedEntry(ctx.Usage, ctx.Container, obj, conversationID, appSource, fallbackTs, lineNum, idx)
		if ok {
			results = append(results, entry)
		}
	}
	return results
}

func buildTranscriptParsedEntry(usage, container, root map[string]any, conversationID, appSource string, fallbackTs int64, lineNum, callIdx int) (ParsedEntry, bool) {
	counts, ok := session.ParseTranscriptUsageCounts(usage)
	if !ok {
		return ParsedEntry{}, false
	}

	entry := ParsedEntry{
		Input:           counts.Input,
		Output:          counts.Output,
		CacheRead:       counts.CacheRead,
		CacheWrite:      counts.CacheWrite,
		Reasoning:       counts.Reasoning,
		TotalTokens:     counts.TotalTokens,
		UsageIncomplete: counts.Incomplete,
	}
	normalizeUsageCounts(&entry)
	if entry.TotalTokens <= 0 && !counts.HasInput && !counts.HasOutput {
		return ParsedEntry{}, false
	}

	var metaMap map[string]any
	if m, ok := root["metadata"].(map[string]any); ok {
		metaMap = m
	}
	searchMaps := []map[string]any{usage, container, metaMap, root}

	respID := session.ReadTranscriptString(searchMaps[:2], "response_id", "responseId", "message_id", "messageId", "id")
	if respID == "" {
		respID = fmt.Sprintf("transcript-%d-%d", lineNum, callIdx)
		entry.UsageIncomplete = true
	}
	entry.ResponseID = respID
	entry.RecordID = fmt.Sprintf("%s:%s:transcript:%d:%d", appSource, conversationID, lineNum, callIdx)
	entry.ConversationID = conversationID
	entry.AppSource = appSource

	rawModelID := session.ReadTranscriptString(searchMaps,
		"response_model", "responseModel", "provider_model_id", "providerModelId",
		"model", "model_id", "modelId", "runtime_model_id", "runtimeModelId",
		"model_enum", "modelEnum", "requested_model_id", "requestedModelId")
	if n, err := strconv.ParseInt(rawModelID, 10, 64); err == nil && n >= 1000 && n <= math.MaxInt32 {
		rawModelID = fmt.Sprintf("MODEL_PLACEHOLDER_M%d", n-1000)
	}
	rawDisplayName := session.ReadTranscriptString(searchMaps, "display_name", "displayName", "model_display_name", "modelDisplayName")
	entry.RawModelID = rawModelID
	entry.RawDisplayName = rawDisplayName
	entry.ModelID, entry.DisplayName = store.ResolveModelIdentity(rawModelID, rawDisplayName)
	entry.IdentityUncertain = store.UsageIdentityUncertain(rawModelID)

	epochMillis, iso := session.ParseTranscriptTimestamp(searchMaps)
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
