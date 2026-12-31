package usage

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/session"
)

// ReadTranscriptEntries 从 brain/<id>/.system_generated/logs/transcript.jsonl (或 transcript_full.jsonl)
// 流式提取会话用量条目。
func (r *UsageRepository) ReadTranscriptEntries(transcriptPath string, conversationID string, appSource string) ([]ParsedEntry, string, error) {
	return r.readTranscriptEntries(context.Background(), transcriptPath, conversationID, appSource)
}

func (r *UsageRepository) readTranscriptEntries(ctx context.Context, transcriptPath, conversationID, appSource string) ([]ParsedEntry, string, error) {
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}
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
	err = session.ForEachTranscriptJSONLine(ctx, file, func(lineNum int, trimmedBytes []byte) error {
		if containsTranscriptUsageKeyword(trimmedBytes) {
			rawEntries = append(rawEntries, r.parseTranscriptUsageLine(trimmedBytes, conversationID, resolvedSource, fallbackTs, lineNum)...)
		}
		return nil
	})
	if err != nil {
		return nil, title, err
	}
	if len(rawEntries) == 0 {
		return nil, title, nil
	}
	return mergeConversationUsage(ctx, rawEntries, nil), title, ctx.Err()
}

func resolveBrainDirFromTranscriptPath(transcriptPath, conversationID string) string {
	logsDir := filepath.Dir(transcriptPath)
	sysDir := filepath.Dir(logsDir)
	if strings.EqualFold(filepath.Base(logsDir), "logs") && strings.EqualFold(filepath.Base(sysDir), ".system_generated") {
		return filepath.Dir(sysDir)
	}
	return filepath.Join(filepath.Dir(logsDir), "brain", conversationID)
}

func containsTranscriptUsageKeyword(line []byte) bool {
	return jsonwire.ContainsFoldASCII(line, "usage") || jsonwire.ContainsFoldASCII(line, "tokens") ||
		jsonwire.ContainsFoldASCII(line, "tool_calls") || jsonwire.ContainsFoldASCII(line, "toolcalls")
}

func (r *UsageRepository) parseTranscriptUsageLine(rawLine []byte, conversationID, appSource string, fallbackTs int64, lineNum int) []ParsedEntry {
	contexts := session.ExtractTranscriptUsageContexts(rawLine)
	if len(contexts) == 0 {
		return nil
	}

	results := make([]ParsedEntry, 0, len(contexts))
	for idx, ctx := range contexts {
		entry, ok := r.buildTranscriptParsedEntry(ctx, conversationID, appSource, fallbackTs, lineNum, idx)
		if ok {
			results = append(results, entry)
		}
	}
	return results
}

func (r *UsageRepository) buildTranscriptParsedEntry(event session.TranscriptUsageContext, conversationID, appSource string, fallbackTs int64, lineNum, callIdx int) (ParsedEntry, bool) {
	counts, ok := session.ParseTranscriptUsageCounts(event.Usage)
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

	searchMaps := []jsonwire.Object{event.Usage, event.Container, event.Metadata, event.Root}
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
	info := r.identities.ResolveModelIdentity(rawModelID)
	entry.ModelID, entry.DisplayName, entry.IdentityUncertain = info.CanonicalID, info.DisplayName, info.Uncertain

	epochMillis, iso := session.ParseTranscriptTimestamp(searchMaps)
	epochMillis, iso, entry.TimeEstimated = applyFallbackUsageTime(epochMillis, iso, fallbackTs)
	entry.EpochMillis = epochMillis
	entry.Timestamp = iso
	return entry, true
}
