package session

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
)

// truncatedStep transcript 中被截断的用户步骤。
type truncatedStep struct {
	Index   string
	Content string
}

// readTranscriptForTitle 流式读取 transcript 并回调各类素材，支持 ctx 取消并跳过超长单行。
func readTranscriptForTitle(
	ctx context.Context,
	path string,
	onUserInput func(string),
	onAssistant func(string),
	onTouchedFile func(string),
	onGitCommit func(string),
	truncatedSteps *[]truncatedStep,
) {
	forEachTranscriptLine(ctx, path, func(rawLine []byte) bool {
		trimmed := bytes.TrimSpace(bytes.TrimPrefix(rawLine, []byte("\xef\xbb\xbf")))
		if len(trimmed) > 0 {
			parseTranscriptTitleLine(trimmed, onUserInput, onAssistant, onTouchedFile, onGitCommit, truncatedSteps)
		}
		return false
	})
}

func parseTranscriptTitleLine(
	line []byte,
	onUserInput func(string),
	onAssistant func(string),
	onTouchedFile func(string),
	onGitCommit func(string),
	truncatedSteps *[]truncatedStep,
) {
	switch {
	case bytes.Contains(line, []byte(`"USER_INPUT"`)):
		var entry struct {
			Content         string   `json:"content"`
			TruncatedFields []string `json:"truncated_fields"`
		}
		if json.Unmarshal(line, &entry) != nil {
			return
		}
		if slices.Contains(entry.TruncatedFields, "content") {
			if idx := titleStepIndexRe.FindSubmatch(line); len(idx) == 2 {
				*truncatedSteps = append(*truncatedSteps, truncatedStep{Index: string(idx[1]), Content: entry.Content})
			}
			return
		}
		onUserInput(entry.Content)

	case bytes.Contains(line, []byte(`"PLANNER_RESPONSE"`)) || bytes.Contains(line, []byte(`"MODEL"`)):
		var entry struct {
			Content   string `json:"content"`
			ToolCalls []struct {
				Args jsonwire.Object `json:"args"`
			} `json:"tool_calls"`
		}
		if json.Unmarshal(line, &entry) != nil {
			return
		}
		if strings.TrimSpace(entry.Content) != "" && !strings.HasPrefix(strings.TrimSpace(entry.Content), "<") {
			onAssistant(entry.Content)
		}
		for _, call := range entry.ToolCalls {
			if call.Args == nil {
				continue
			}
			for _, key := range []string{"TargetFile", "AbsolutePath", "targetFile", "file", "path"} {
				if value, ok := call.Args.String(key); ok && strings.TrimSpace(value) != "" {
					onTouchedFile(value)
					break
				}
			}
			if command, ok := call.Args.String("CommandLine"); ok && command != "" {
				unescaped := strings.ReplaceAll(command, `\`, "")
				if match := titleGitCommitRegex.FindStringSubmatch(unescaped); len(match) == 2 {
					onGitCommit(strings.TrimSpace(match[1]))
				}
				for _, match := range titleCodeFileRegex.FindAllStringSubmatch(unescaped, 5) {
					onTouchedFile(match[1])
				}
			}
		}
	}
}

// readFullUserInputs 从 transcript_full 补读被截断的用户输入。
func readFullUserInputs(ctx context.Context, path string, wanted map[string]bool) map[string]string {
	if path == "" || len(wanted) == 0 || (ctx != nil && ctx.Err() != nil) {
		return nil
	}
	result := make(map[string]string, len(wanted))
	if !forEachTranscriptLine(ctx, path, func(rawLine []byte) bool {
		line := strings.TrimSpace(string(bytes.TrimPrefix(rawLine, []byte("\xef\xbb\xbf"))))
		if line != "" && strings.Contains(line, `"USER_INPUT"`) {
			if match := titleStepIndexRe.FindStringSubmatch(line); len(match) == 2 && wanted[match[1]] {
				var entry struct {
					Content string `json:"content"`
				}
				if json.Unmarshal([]byte(line), &entry) == nil && entry.Content != "" {
					result[match[1]] = entry.Content
					return len(result) == len(wanted)
				}
			}
		}
		return false
	}) {
		return nil
	}
	return result
}

// readCLIHistoryForTitle 读取 CLI 历史中属于本会话的用户输入。
func readCLIHistoryForTitle(ctx context.Context, path, sessionID string, onUserInput func(string)) {
	if path == "" || sessionID == "" || (ctx != nil && ctx.Err() != nil) {
		return
	}
	forEachTranscriptLine(ctx, path, func(rawLine []byte) bool {
		var entry struct {
			ConversationID string `json:"conversationId"`
			SessionID      string `json:"sessionId"`
			Display        string `json:"display"`
		}
		if json.Unmarshal(trimHistoryLine(rawLine), &entry) == nil {
			id := entry.ConversationID
			if id == "" {
				id = entry.SessionID
			}
			if id == sessionID {
				onUserInput(entry.Display)
			}
		}
		return false
	})
}

func forEachTranscriptLine(ctx context.Context, path string, handle func(rawLine []byte) bool) bool {
	if ctx != nil && ctx.Err() != nil {
		return false
	}
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer file.Close()

	reader := bufio.NewReaderSize(file, transcriptReaderBufSize)
	for {
		if ctx != nil && ctx.Err() != nil {
			return true
		}
		rawLine, oversized, readErr := ReadJSONLLine(reader, MaxTranscriptLineBytes)
		if !oversized && len(rawLine) > 0 && handle(rawLine) {
			return true
		}
		if readErr != nil {
			break
		}
	}
	return true
}

// firstMarkdownTitle 流式读取 Markdown 文档的首个标题行，避免整份读入内存。
func firstMarkdownTitle(path string) string {
	return FirstMarkdownTitleWithLimit(path, 80, false)
}

// FirstMarkdownTitleWithLimit 流式提取 Markdown 首行标题（fallbackFirstNonEmpty 为 true 时兼容无 # 前缀的非空首行）。
func FirstMarkdownTitleWithLimit(path string, maxRunes int, fallbackFirstNonEmpty bool) string {
	if path == "" || maxRunes <= 0 {
		return ""
	}
	file, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer file.Close()

	reader := bufio.NewReaderSize(file, 8*1024)
	for lineCount := 0; lineCount < 200; lineCount++ {
		rawLine, oversized, readErr := ReadJSONLLine(reader, 64*1024)
		if !oversized && len(rawLine) > 0 {
			line := strings.TrimSpace(string(bytes.TrimPrefix(rawLine, []byte("\xef\xbb\xbf"))))
			if strings.HasPrefix(line, "#") {
				if title := strings.TrimSpace(strings.TrimLeft(line, "#")); title != "" {
					return TruncateRunes(title, maxRunes)
				}
			} else if fallbackFirstNonEmpty && line != "" {
				return TruncateRunes(line, maxRunes)
			}
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				break
			}
			return ""
		}
	}
	return ""
}
