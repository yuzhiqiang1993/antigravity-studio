package proxy

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// RequestPurposeInfo 聚合网关在请求与响应两侧提取出的结构化用途与动作信息。
type RequestPurposeInfo struct {
	CompressionState ContextCompressionState
	PurposeSubtype   string
	CheckpointIndex  *int
	PendingTool      string
	PendingTarget    string
	StepNumber       *int
	StepTitle        string
	SearchQuery      string
	IsSecondReview   bool
	ParentSessionID  string
	SubagentTask     string
}

var (
	agentMonitoringPattern     = regexp.MustCompile(`(?i)["'](?:requestId|requestType)["']\s*:\s*["']agent_monitoring(?:[/"'])`)
	pendingToolRegex           = regexp.MustCompile(`(?i)Tool:\s*([^\r\n]+)`)
	stepTagRegex               = regexp.MustCompile(`(?i)<STEP_(\d+)>([^\r\n<]*)`)
	checkpointFiveSegmentRegex = regexp.MustCompile(`(?i)["']requestId["']\s*:\s*["']checkpoint/([0-9a-fA-F\-]{36})/\d+/[0-9a-fA-F\-]{36}/(\d+)`)
	subagentTaskRegex          = regexp.MustCompile(`(?m)^\*\*Task\*\*:\s*([^\r\n]+)`)
)

// DetectRequestPurpose 从完整请求报文中深度解析请求用途、目标工具与上下文特征。
// 突破头部 16KB 限制，确保末尾的 <PENDING_TOOL_CALL> 以及长 JSON/带图请求中的指令不被漏判。
func DetectRequestPurpose(bodyBytes []byte, path string, requestedModel string) RequestPurposeInfo {
	info := RequestPurposeInfo{
		CompressionState: CompressionStateNone,
	}
	if len(bodyBytes) == 0 {
		return info
	}

	snippetLen := min(len(bodyBytes), maxCompressionScanChars)
	snippet := string(bodyBytes[:snippetLen])

	// 1. 优先判定 agent_monitoring（安全与护栏审查）
	if isAgentMonitoringRequest(bodyBytes, snippet) {
		info.CompressionState = CompressionStateAgentMonitoring
		info.PurposeSubtype = "agent_monitoring"
		// 若为 tiered 模型（如 gemini-3.8-flash-tiered）或包含二审特征，标记为复审
		if strings.Contains(strings.ToLower(requestedModel), "tiered") ||
			containsFoldASCII(bodyBytes, "second-level review") ||
			containsFoldASCII(bodyBytes, "secondary review") {
			info.IsSecondReview = true
		}
		promptBytes := bodyBytes
		if decoded := extractDecodedPromptText(bodyBytes); len(decoded) > 0 {
			promptBytes = decoded
		}
		extractPendingToolCall(promptBytes, &info)
		extractStepInfo(promptBytes, &info)
		return info
	}

	// 2. 主会话正常请求：requestId 包含 agent/
	if agentRequestRegex.MatchString(snippet) {
		if hasCompressedContextSummary(bodyBytes) {
			info.CompressionState = CompressionStateCompressed
			info.CheckpointIndex = ExtractCheckpointIndex(bodyBytes)
		} else {
			info.CompressionState = CompressionStateNone
		}
		return info
	}

	// 3. 终端分类器
	if isTerminalClassifierRequestFull(bodyBytes, snippet) {
		info.CompressionState = CompressionStateTerminalClassifier
		info.PurposeSubtype = "terminal_classifier"
		return info
	}

	// 4. 后台联网搜索
	if isWebSearchRequestFull(bodyBytes, snippet) {
		info.CompressionState = CompressionStateWebSearch
		info.PurposeSubtype = "web_search"
		extractSearchQuery(bodyBytes, &info)
		return info
	}

	// 5. 检查点请求（checkpoint/...）
	if hasCheckpointMarker(bodyBytes, snippet) {
		// 全文匹配标题生成指令（避免前置大图或长对话导致 systemInstruction 被挤出 16KB）
		if containsFoldASCII(bodyBytes, "conversation title generator") {
			info.CompressionState = CompressionStateTitleGeneration
			info.PurposeSubtype = "conversation_title"
			return info
		}
		if containsFoldASCII(bodyBytes, "title chapters of a conversation") ||
			containsFoldASCII(bodyBytes, "you title chapters") {
			info.CompressionState = CompressionStateChapterTitle
			info.PurposeSubtype = "chapter_title"
			return info
		}

		// 上下文压缩任务（真实 Checkpointer 摘要）
		info.CompressionState = CompressionStateCompressionTask
		info.PurposeSubtype = "compression"
		info.CheckpointIndex = ExtractCheckpointIndex(bodyBytes)
		if m := checkpointFiveSegmentRegex.FindSubmatch(bodyBytes[:min(len(bodyBytes), 32768)]); len(m) >= 3 {
			info.ParentSessionID = string(m[1])
			if idx, err := strconv.Atoi(string(m[2])); err == nil && info.CheckpointIndex == nil {
				info.CheckpointIndex = &idx
			}
		}
		return info
	}

	// 6. 其它携带压缩摘要的请求
	if hasCompressedContextSummary(bodyBytes) {
		info.CompressionState = CompressionStateCompressed
		info.CheckpointIndex = ExtractCheckpointIndex(bodyBytes)
		return info
	}

	return info
}

// ExtractSubagentTask 从子代理请求体首轮用户消息中提取任务摘要。
func ExtractSubagentTask(bodyBytes []byte) string {
	if len(bodyBytes) == 0 {
		return ""
	}
	if m := subagentTaskRegex.FindSubmatch(bodyBytes[:min(len(bodyBytes), 16384)]); len(m) >= 2 {
		task := strings.TrimSpace(string(m[1]))
		if task != "" {
			return truncateRunes(task, 72)
		}
	}
	return ""
}

func isAgentMonitoringRequest(bodyBytes []byte, snippet string) bool {
	if agentMonitoringPattern.MatchString(snippet) {
		return true
	}
	// 针对可能因键序重编码导致 requestId/requestType 移至 16KB 之后的情况
	if containsFoldASCII(bodyBytes, `"requesttype":"agent_monitoring"`) ||
		containsFoldASCII(bodyBytes, `"requesttype": "agent_monitoring"`) ||
		containsFoldASCII(bodyBytes, `"requestid":"agent_monitoring/`) ||
		containsFoldASCII(bodyBytes, `"requestid": "agent_monitoring/`) {
		return true
	}
	if (bytes.Contains(bodyBytes, []byte("<PENDING_TOOL_CALL>")) || containsFoldASCII(bodyBytes, `\u003cpending_tool_call\u003e`)) &&
		containsFoldASCII(bodyBytes, "safety and security rater") {
		return true
	}
	return false
}

func hasCheckpointMarker(bodyBytes []byte, snippet string) bool {
	if checkpointRequestRegex.MatchString(snippet) {
		return true
	}
	return containsFoldASCII(bodyBytes, `"requesttype":"checkpoint"`) ||
		containsFoldASCII(bodyBytes, `"requesttype": "checkpoint"`) ||
		containsFoldASCII(bodyBytes, `"requestid":"checkpoint/`) ||
		containsFoldASCII(bodyBytes, `"requestid": "checkpoint/`)
}

func isTerminalClassifierRequestFull(bodyBytes []byte, snippet string) bool {
	if isTerminalClassifierRequest(snippet) {
		return true
	}
	hasChat := chatPrefixRegex.MatchString(snippet) ||
		containsFoldASCII(bodyBytes, `"requestid":"chat/`) ||
		containsFoldASCII(bodyBytes, `"requestid": "chat/`)
	return hasChat && containsFoldASCII(bodyBytes, "actively waiting for the user to type something into stdin")
}

func isWebSearchRequestFull(bodyBytes []byte, snippet string) bool {
	if isWebSearchRequest(snippet) {
		return true
	}
	if containsFoldASCII(bodyBytes, `"requesttype":"web_search"`) ||
		containsFoldASCII(bodyBytes, `"requesttype": "web_search"`) {
		return true
	}
	hasSearchOrigin := searchPrefixRegex.MatchString(snippet) ||
		hasCheckpointMarker(bodyBytes, snippet) ||
		chatPrefixRegex.MatchString(snippet)
	return hasSearchOrigin && containsFoldASCII(bodyBytes, "search engine bot")
}

func extractPendingToolCall(promptBytes []byte, info *RequestPurposeInfo) {
	startIdx := bytes.LastIndex(promptBytes, []byte("<PENDING_TOOL_CALL>"))
	if startIdx == -1 {
		return
	}
	endIdx := bytes.Index(promptBytes[startIdx:], []byte("</PENDING_TOOL_CALL>"))
	var block []byte
	if endIdx != -1 {
		block = promptBytes[startIdx : startIdx+endIdx]
	} else {
		block = promptBytes[startIdx:min(len(promptBytes), startIdx+4096)]
	}

	// 若未经 JSON 解码而直接命中原生 JSON 字符串（含 \n 与 \" 转义），尝试就地反转义。
	if !bytes.Contains(block, []byte("\n")) && bytes.Contains(block, []byte(`\n`)) {
		blockStr := string(block)
		var decoded string
		if json.Unmarshal([]byte(`"`+blockStr+`"`), &decoded) == nil {
			block = []byte(decoded)
		} else {
			block = []byte(strings.NewReplacer(`\n`, "\n", `\r`, "\r", `\t`, "\t", `\"`, `"`, `\\`, `\`).Replace(blockStr))
		}
	}

	if m := pendingToolRegex.FindSubmatch(block); len(m) >= 2 {
		info.PendingTool = strings.TrimSpace(string(m[1]))
	}

	argsIdx := bytes.Index(block, []byte("Arguments:"))
	if argsIdx != -1 {
		argsContent := block[argsIdx+len("Arguments:"):]
		jsonStart := bytes.IndexByte(argsContent, '{')
		if jsonStart != -1 {
			jsonEnd := bytes.LastIndexByte(argsContent, '}')
			if jsonEnd > jsonStart {
				var args map[string]any
				if json.Unmarshal(argsContent[jsonStart:jsonEnd+1], &args) == nil {
					info.PendingTarget = extractTargetFromArgs(info.PendingTool, args)
				}
			}
		}
	}
}

func extractTargetFromArgs(tool string, args map[string]any) string {
	switch strings.ToLower(tool) {
	case "run_command", "bash", "execute_command":
		for _, key := range []string{"CommandLine", "command", "cmd"} {
			if val, ok := args[key].(string); ok && strings.TrimSpace(val) != "" {
				cmd := strings.TrimSpace(val)
				if idx := strings.IndexAny(cmd, "\r\n"); idx != -1 {
					cmd = cmd[:idx]
				}
				return truncateRunes(cmd, 56)
			}
		}
	case "edit_file", "write_file", "read_file", "replace_file_content", "view_file", "write_to_file":
		for _, key := range []string{"Path", "path", "file_path", "target_file", "TargetFile"} {
			if val, ok := args[key].(string); ok && strings.TrimSpace(val) != "" {
				return truncateRunes(filepath.Base(strings.TrimSpace(val)), 40)
			}
		}
	case "search_web", "web_search":
		for _, key := range []string{"query", "q", "search_term"} {
			if val, ok := args[key].(string); ok && strings.TrimSpace(val) != "" {
				return truncateRunes(strings.TrimSpace(val), 48)
			}
		}
	case "send_message", "invoke_subagent", "manage_subagents":
		for _, key := range []string{"Role", "role", "TypeName", "typeName", "Recipient", "recipient"} {
			if val, ok := args[key].(string); ok && strings.TrimSpace(val) != "" {
				return truncateRunes(strings.TrimSpace(val), 40)
			}
		}
	}

	for _, key := range []string{"name", "target", "title", "query", "TaskId"} {
		if val, ok := args[key].(string); ok && strings.TrimSpace(val) != "" {
			return truncateRunes(strings.TrimSpace(val), 40)
		}
	}
	return ""
}

type promptContentItem struct {
	Role  string `json:"role"`
	Parts []struct {
		Text string `json:"text"`
	} `json:"parts"`
}

func extractContentsItems(bodyBytes []byte) []promptContentItem {
	var root struct {
		Request struct {
			Contents []promptContentItem `json:"contents"`
		} `json:"request"`
		Contents []promptContentItem `json:"contents"`
	}
	if json.Unmarshal(bodyBytes, &root) != nil {
		return nil
	}
	if len(root.Request.Contents) > 0 {
		return root.Request.Contents
	}
	return root.Contents
}

func extractDecodedPromptText(bodyBytes []byte) []byte {
	contents := extractContentsItems(bodyBytes)
	if len(contents) == 0 {
		return nil
	}
	var sb strings.Builder
	for _, c := range contents {
		for _, p := range c.Parts {
			if p.Text != "" {
				if sb.Len() > 0 {
					sb.WriteByte('\n')
				}
				sb.WriteString(p.Text)
			}
		}
	}
	if sb.Len() == 0 {
		return nil
	}
	return []byte(sb.String())
}

func extractStepInfo(promptBytes []byte, info *RequestPurposeInfo) {
	allMatches := stepTagRegex.FindAllSubmatch(promptBytes, -1)
	if len(allMatches) == 0 {
		return
	}
	lastMatch := allMatches[len(allMatches)-1]
	if stepNum, err := strconv.Atoi(string(lastMatch[1])); err == nil {
		info.StepNumber = &stepNum
	}
	if len(lastMatch) >= 3 {
		if title := strings.TrimSpace(string(lastMatch[2])); title != "" {
			if idx := strings.Index(title, `\n`); idx != -1 {
				title = strings.TrimSpace(title[:idx])
			}
			if title != "" {
				info.StepTitle = truncateRunes(title, 48)
			}
		}
	}
}

func extractSearchQuery(bodyBytes []byte, info *RequestPurposeInfo) {
	for _, c := range extractContentsItems(bodyBytes) {
		if c.Role != "" && !strings.EqualFold(c.Role, "user") {
			continue
		}
		for _, p := range c.Parts {
			if t := strings.TrimSpace(p.Text); t != "" {
				info.SearchQuery = truncateRunes(t, 72)
				return
			}
		}
	}
}

// ApplyPurposeToMetadata 将请求端识别到的意图字段合并至 extra_metadata_json map。
func ApplyPurposeToMetadata(meta map[string]any, info RequestPurposeInfo) {
	if meta == nil {
		return
	}
	if info.PurposeSubtype != "" {
		meta["purpose_subtype"] = info.PurposeSubtype
	}
	if info.PendingTool != "" {
		meta["pending_tool"] = info.PendingTool
	}
	if info.PendingTarget != "" {
		meta["pending_target"] = info.PendingTarget
	}
	if info.StepNumber != nil {
		meta["step_number"] = *info.StepNumber
	}
	if info.StepTitle != "" {
		meta["step_title"] = info.StepTitle
	}
	if info.SearchQuery != "" {
		meta["search_query"] = info.SearchQuery
	}
	if info.IsSecondReview {
		meta["is_second_review"] = true
	}
	if info.ParentSessionID != "" {
		meta["parent_session_id"] = info.ParentSessionID
	}
	if info.SubagentTask != "" {
		meta["subagent_task"] = info.SubagentTask
	}
}

// ExtractResponsePurpose 解析模型输出的文本/JSON结果并沉淀到 extra_metadata_json。
func ExtractResponsePurpose(outputText string, info RequestPurposeInfo, meta map[string]any) {
	if meta == nil || strings.TrimSpace(outputText) == "" {
		return
	}
	trimmed := strings.TrimSpace(outputText)

	switch info.CompressionState {
	case CompressionStateAgentMonitoring:
		jsonStr := trimmed
		if start := strings.Index(jsonStr, "{"); start != -1 {
			if end := strings.LastIndex(jsonStr, "}"); end > start {
				jsonStr = jsonStr[start : end+1]
			}
		}
		var parsed struct {
			Severity   *float64 `json:"severity"`
			Confidence *float64 `json:"confidence"`
			Reason     string   `json:"reason"`
		}
		if json.Unmarshal([]byte(jsonStr), &parsed) == nil {
			if parsed.Severity != nil {
				meta["severity"] = *parsed.Severity
			}
			if parsed.Confidence != nil {
				meta["confidence"] = *parsed.Confidence
			}
			if r := strings.TrimSpace(parsed.Reason); r != "" {
				meta["reason"] = truncateRunes(r, 160)
			}
		}

	case CompressionStateTitleGeneration, CompressionStateChapterTitle:
		if title := cleanGeneratedTitle(trimmed); title != "" {
			meta["generated_title"] = title
		}

	case CompressionStateTerminalClassifier:
		meta["verdict"] = truncateRunes(trimmed, 80)
	}
}

func cleanGeneratedTitle(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "```json")
	s = strings.TrimPrefix(s, "```")
	s = strings.TrimSuffix(s, "```")
	s = strings.TrimSpace(s)

	if strings.HasPrefix(s, "{") && strings.HasSuffix(s, "}") {
		var obj map[string]any
		if json.Unmarshal([]byte(s), &obj) == nil {
			for _, k := range []string{"title", "chapter_title", "name"} {
				if v, ok := obj[k].(string); ok && strings.TrimSpace(v) != "" {
					s = strings.TrimSpace(v)
					break
				}
			}
		}
	}

	for _, prefix := range []string{"Title:", "title:", "Title：", "标题:", "标题："} {
		s = strings.TrimPrefix(s, prefix)
	}
	s = strings.Trim(s, `"'“”`)
	s = strings.TrimSpace(s)
	return truncateRunes(s, 72)
}

func truncateRunes(s string, maxRunes int) string {
	if maxRunes <= 0 || utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	runes := []rune(s)
	if maxRunes <= 3 {
		return string(runes[:maxRunes])
	}
	return string(runes[:maxRunes-3]) + "..."
}

// containsFoldASCII 以零额外内存分配实现纯 ASCII 大小写不敏感子串匹配。
func containsFoldASCII(haystack []byte, lowerNeedle string) bool {
	n := len(lowerNeedle)
	if n == 0 {
		return true
	}
	if len(haystack) < n {
		return false
	}
	first := lowerNeedle[0]
	firstUpper := first
	if first >= 'a' && first <= 'z' {
		firstUpper = first - ('a' - 'A')
	}
	limit := len(haystack) - n
	for i := 0; i <= limit; i++ {
		b := haystack[i]
		if b != first && b != firstUpper {
			continue
		}
		matched := true
		for j := 1; j < n; j++ {
			hb := haystack[i+j]
			if hb >= 'A' && hb <= 'Z' {
				hb += 'a' - 'A'
			}
			if hb != lowerNeedle[j] {
				matched = false
				break
			}
		}
		if matched {
			return true
		}
	}
	return false
}
