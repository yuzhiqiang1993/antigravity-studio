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
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
)

// transcriptUserTurn 记录按出现顺序提取的单条用户输入（保留原始序号用于原地还原截断内容）。
type transcriptUserTurn struct {
	stepIndex string
	content   string
	truncated bool
}

type transcriptTitleCollector struct {
	userTurns        []transcriptUserTurn
	assistantSummary func(string)
	editedFile       func(string)
	readFile         func(string)
	gitCommit        func(string)
	stepTitle        func(string)
	focusLabel       func(string)
}

// readTranscriptForTitle 流式读取 transcript 并按原始时序收集用户输入、助手结论、核心变更与提交。
func readTranscriptForTitle(
	ctx context.Context,
	path string,
	collector *transcriptTitleCollector,
) {
	forEachTranscriptLine(ctx, path, func(rawLine []byte) bool {
		trimmed := bytes.TrimSpace(bytes.TrimPrefix(rawLine, []byte("\xef\xbb\xbf")))
		if len(trimmed) > 0 {
			parseTranscriptTitleLine(trimmed, collector)
		}
		return false
	})
}

func parseTranscriptTitleLine(line []byte, c *transcriptTitleCollector) {
	switch {
	case bytes.Contains(line, []byte(`"USER_INPUT"`)):
		parseTranscriptUserLine(line, c)
	case bytes.Contains(line, []byte(`"PLANNER_RESPONSE"`)) || bytes.Contains(line, []byte(`"MODEL"`)):
		parseTranscriptAssistantLine(line, c)
	}
}

func parseTranscriptUserLine(line []byte, c *transcriptTitleCollector) {
	var entry struct {
		Content         string   `json:"content"`
		TruncatedFields []string `json:"truncated_fields"`
	}
	if json.Unmarshal(line, &entry) != nil {
		return
	}
	turn := transcriptUserTurn{content: entry.Content}
	if slices.Contains(entry.TruncatedFields, "content") {
		if idx := titleStepIndexRe.FindSubmatch(line); len(idx) == 2 {
			turn.stepIndex = string(idx[1])
			turn.truncated = true
		}
	}
	c.userTurns = append(c.userTurns, turn)
}

func parseTranscriptAssistantLine(line []byte, c *transcriptTitleCollector) {
	var entry struct {
		Content   string `json:"content"`
		ToolCalls []struct {
			Name string          `json:"name"`
			Args jsonwire.Object `json:"args"`
		} `json:"tool_calls"`
	}
	if json.Unmarshal(line, &entry) != nil {
		return
	}
	trimmed := strings.TrimSpace(entry.Content)
	if trimmed != "" && !strings.HasPrefix(trimmed, "<") {
		c.assistantSummary(trimmed)
	}
	for _, call := range entry.ToolCalls {
		if call.Args == nil {
			continue
		}
		collectToolCallTitleSignals(strings.ToLower(strings.TrimSpace(call.Name)), call.Args, c)
	}
}

func collectToolCallTitleSignals(name string, args jsonwire.Object, c *transcriptTitleCollector) {
	switch name {
	case "update_steps":
		collectUpdateStepTitles(args, c.stepTitle)
		return
	case "update_focus":
		if focus := readToolArgString(args, "focus"); focus != "" {
			c.focusLabel(focus)
		}
		return
	}

	isWrite := isWriteToolName(name)
	for _, key := range []string{"Path", "TargetFile", "AbsolutePath", "targetFile", "file", "path"} {
		if value := readToolArgString(args, key); value != "" {
			if isWrite {
				c.editedFile(value)
			} else {
				c.readFile(value)
			}
			break
		}
	}
	if command := readToolArgString(args, "CommandLine"); command != "" {
		collectCommandTitleSignals(command, c)
	}
}

func isWriteToolName(name string) bool {
	switch name {
	case "edit_file", "write_file", "write_to_file", "replace_file_content", "multi_replace_file_content", "apply_patch":
		return true
	default:
		return false
	}
}

// readToolArgString 兼容 Antigravity transcript 中对字符串参数二次 JSON 编码的形态（如 `"\"/path/file\""`）。
func readToolArgString(args jsonwire.Object, key string) string {
	val, ok := args.String(key)
	if !ok {
		return ""
	}
	return unwrapEncodedJSONString(val)
}

func unwrapEncodedJSONString(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) >= 2 && trimmed[0] == '"' && trimmed[len(trimmed)-1] == '"' {
		var inner string
		if json.Unmarshal([]byte(trimmed), &inner) == nil {
			return strings.TrimSpace(inner)
		}
	}
	return trimmed
}

func collectUpdateStepTitles(args jsonwire.Object, onStep func(string)) {
	raw, exists := args["steps"]
	if !exists || len(raw) == 0 {
		return
	}
	payload := raw
	if encoded, ok := args.String("steps"); ok {
		payload = []byte(encoded)
	}
	var steps []struct {
		Title string `json:"title"`
	}
	if json.Unmarshal(payload, &steps) != nil {
		return
	}
	for _, st := range steps {
		if title := strings.TrimSpace(st.Title); title != "" {
			onStep(title)
		}
	}
}

func collectCommandTitleSignals(command string, c *transcriptTitleCollector) {
	// 同时兼容原始命令与被截断/反斜杠转义后的命令行
	candidates := []string{command}
	if strings.Contains(command, `\"`) {
		candidates = append(candidates, strings.ReplaceAll(command, `\"`, `"`))
	}
	for _, candidate := range candidates {
		if matches := titleGitCommitRegex.FindAllStringSubmatch(candidate, 8); len(matches) > 0 {
			for _, m := range matches {
				if msg := firstNonEmptySubmatch(m[1:]); msg != "" {
					c.gitCommit(msg)
				}
			}
			break
		}
	}
	for _, match := range titleCodeFileRegex.FindAllStringSubmatch(command, 5) {
		c.readFile(match[1])
	}
}

func firstNonEmptySubmatch(groups []string) string {
	for _, g := range groups {
		if trimmed := strings.TrimSpace(g); trimmed != "" {
			return trimmed
		}
	}
	return ""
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
			if match := titleStepIndexRe.FindSubmatch([]byte(line)); len(match) == 2 && wanted[string(match[1])] {
				var entry struct {
					Content string `json:"content"`
				}
				if json.Unmarshal([]byte(line), &entry) == nil && entry.Content != "" {
					result[string(match[1])] = entry.Content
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

// selectRequests 按预算从最新往回挑选诉求。
func selectRequests(inputs []string, budget int) []string {
	selected := make([]string, 0, 4)
	remaining := budget
	for i := len(inputs) - 1; i >= 0; i-- {
		if remaining < 100 && len(selected) > 0 {
			break
		}
		excerpt := summarizeRequest(inputs[i], remaining)
		selected = append(selected, excerpt)
		remaining -= utf8.RuneCountInString(excerpt) + 5
		if remaining <= 0 {
			break
		}
	}
	for i, j := 0, len(selected)-1; i < j; i, j = i+1, j-1 {
		selected[i], selected[j] = selected[j], selected[i]
	}
	return selected
}

// summarizeRequest 超长诉求按句子挑选，优先保留带明确动作意图的分句。
func summarizeRequest(input string, budget int) string {
	if utf8.RuneCountInString(input) <= budget {
		return input
	}
	clauses := titleClauseRegex.Split(input, -1)
	type clause struct {
		index int
		text  string
	}
	var candidates []clause
	for index, raw := range clauses {
		text := strings.TrimSpace(raw)
		if text != "" {
			candidates = append(candidates, clause{index: index, text: text})
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		leftIntent := titleIntentRegex.MatchString(candidates[i].text)
		rightIntent := titleIntentRegex.MatchString(candidates[j].text)
		if leftIntent != rightIntent {
			return leftIntent
		}
		return candidates[i].index < candidates[j].index
	})

	remaining := budget
	chosen := make(map[int]string)
	for _, candidate := range candidates {
		length := utf8.RuneCountInString(candidate.text)
		if length <= remaining {
			chosen[candidate.index] = candidate.text
			remaining -= length + 1
		}
	}
	if len(chosen) == 0 {
		return TruncateRunes(input, budget)
	}
	indices := make([]int, 0, len(chosen))
	for index := range chosen {
		indices = append(indices, index)
	}
	slices.Sort(indices)
	parts := make([]string, 0, len(indices))
	for _, index := range indices {
		parts = append(parts, chosen[index])
	}
	return strings.Join(parts, "\n")
}
