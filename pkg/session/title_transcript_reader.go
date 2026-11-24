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
	if ctx != nil && ctx.Err() != nil {
		return
	}
	file, err := os.Open(path)
	if err != nil {
		return
	}
	defer file.Close()

	reader := bufio.NewReaderSize(file, transcriptReaderBufSize)
	for {
		if ctx != nil && ctx.Err() != nil {
			return
		}
		rawLine, oversized, readErr := ReadJSONLLine(reader, MaxTranscriptLineBytes)
		if !oversized && len(rawLine) > 0 {
			trimmed := bytes.TrimSpace(bytes.TrimPrefix(rawLine, []byte("\xef\xbb\xbf")))
			if len(trimmed) > 0 {
				parseTranscriptTitleLine(string(trimmed), onUserInput, onAssistant, onTouchedFile, onGitCommit, truncatedSteps)
			}
		}
		if readErr != nil {
			break
		}
	}
}

func parseTranscriptTitleLine(
	line string,
	onUserInput func(string),
	onAssistant func(string),
	onTouchedFile func(string),
	onGitCommit func(string),
	truncatedSteps *[]truncatedStep,
) {
	switch {
	case strings.Contains(line, `"USER_INPUT"`):
		var entry struct {
			Content         string   `json:"content"`
			StepIndex       any      `json:"step_index"`
			TruncatedFields []string `json:"truncated_fields"`
		}
		if json.Unmarshal([]byte(line), &entry) != nil {
			return
		}
		if slices.Contains(entry.TruncatedFields, "content") {
			if idx := titleStepIndexRe.FindStringSubmatch(line); len(idx) == 2 {
				*truncatedSteps = append(*truncatedSteps, truncatedStep{Index: idx[1], Content: entry.Content})
			}
			return
		}
		onUserInput(entry.Content)

	case strings.Contains(line, `"PLANNER_RESPONSE"`) || strings.Contains(line, `"MODEL"`):
		var entry struct {
			Content   string `json:"content"`
			ToolCalls []struct {
				Args map[string]any `json:"args"`
			} `json:"tool_calls"`
		}
		if json.Unmarshal([]byte(line), &entry) != nil {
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
				if value, ok := call.Args[key].(string); ok && strings.TrimSpace(value) != "" {
					onTouchedFile(value)
					break
				}
			}
			if command, ok := call.Args["CommandLine"].(string); ok && command != "" {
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
	file, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer file.Close()

	result := make(map[string]string, len(wanted))
	reader := bufio.NewReaderSize(file, transcriptReaderBufSize)
	for {
		if ctx != nil && ctx.Err() != nil {
			return result
		}
		rawLine, oversized, readErr := ReadJSONLLine(reader, MaxTranscriptLineBytes)
		if !oversized && len(rawLine) > 0 {
			line := strings.TrimSpace(string(bytes.TrimPrefix(rawLine, []byte("\xef\xbb\xbf"))))
			if line != "" && strings.Contains(line, `"USER_INPUT"`) {
				if match := titleStepIndexRe.FindStringSubmatch(line); len(match) == 2 && wanted[match[1]] {
					var entry struct {
						Content string `json:"content"`
					}
					if json.Unmarshal([]byte(line), &entry) == nil && entry.Content != "" {
						result[match[1]] = entry.Content
						if len(result) == len(wanted) {
							return result
						}
					}
				}
			}
		}
		if readErr != nil {
			break
		}
	}
	return result
}

// readCLIHistoryForTitle 读取 CLI 历史中属于本会话的用户输入。
func readCLIHistoryForTitle(ctx context.Context, path, sessionID string, onUserInput func(string)) {
	if path == "" || sessionID == "" || (ctx != nil && ctx.Err() != nil) {
		return
	}
	file, err := os.Open(path)
	if err != nil {
		return
	}
	defer file.Close()

	reader := bufio.NewReaderSize(file, transcriptReaderBufSize)
	for {
		if ctx != nil && ctx.Err() != nil {
			return
		}
		rawLine, oversized, readErr := ReadJSONLLine(reader, MaxTranscriptLineBytes)
		if !oversized && len(rawLine) > 0 {
			var entry struct {
				ConversationID string `json:"conversationId"`
				SessionID      string `json:"sessionId"`
				Display        string `json:"display"`
			}
			if DecodeCLIHistoryLine(string(rawLine), &entry) {
				id := entry.ConversationID
				if id == "" {
					id = entry.SessionID
				}
				if id == sessionID {
					onUserInput(entry.Display)
				}
			}
		}
		if readErr != nil {
			break
		}
	}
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
