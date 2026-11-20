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
	OperationID      string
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
	requestIdStepRegex         = regexp.MustCompile(`(?i)["']requestId["']\s*:\s*["'](?:agent|checkpoint)(?:/|\\/)[^"']*(?:/|\\/)(\d+)["']`)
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

	// 1. 优先判定显式 agent_monitoring（安全与护栏审查）
	if hasExplicitAgentMonitoringMarker(bodyBytes, snippet) {
		return populateAgentMonitoringInfo(bodyBytes, requestedModel)
	}

	// 2. 明确 Checkpointer 5 段式上下文压缩任务（checkpoint/<session>/<ts>/<subID>/<step>）：
	//    优先级高于对话正文文本检测，避免长对话历史中引用护栏/标题/搜索关键词时误判。
	if m := matchFiveSegmentCheckpoint(bodyBytes, snippet); len(m) >= 3 {
		return populateCompressionTaskInfo(bodyBytes, m)
	}

	// 3. 主会话正常请求（requestId 包含 agent/）：不受历史消息正文关键词干扰
	if agentRequestRegex.MatchString(snippet) || hasJSONStringFieldPrefix(bodyBytes, "requestid", "agent/") {
		if hasCompressedContextSummary(bodyBytes) {
			info.CompressionState = CompressionStateCompressed
			info.CheckpointIndex = ExtractCheckpointIndex(bodyBytes)
		} else {
			info.CompressionState = CompressionStateNone
		}
		extractStepInfoFromRequest(bodyBytes, snippet, &info)
		return info
	}

	sysInstruction, hasJSONSys := extractPurposeSystemInstruction(bodyBytes)

	// 4. 终端分类器
	if isTerminalClassifierRequestFull(bodyBytes, snippet, sysInstruction, hasJSONSys) {
		info.CompressionState = CompressionStateTerminalClassifier
		info.PurposeSubtype = "terminal_classifier"
		return info
	}

	// 5. 后台联网搜索
	if isWebSearchRequestFull(bodyBytes, snippet, sysInstruction, hasJSONSys) {
		info.CompressionState = CompressionStateWebSearch
		info.PurposeSubtype = "web_search"
		extractSearchQuery(bodyBytes, &info)
		return info
	}

	// 6. 检查点请求（2 段式 checkpoint/<uuid> 等）：仅在 systemInstruction 中识别标题/章节指令
	if hasCheckpointMarker(bodyBytes, snippet) {
		if matchesSystemInstructionKeyword(bodyBytes, sysInstruction, hasJSONSys, "conversation title generator") {
			info.CompressionState = CompressionStateTitleGeneration
			info.PurposeSubtype = "conversation_title"
			return info
		}
		if matchesSystemInstructionKeyword(bodyBytes, sysInstruction, hasJSONSys, "title chapters of a conversation", "you title chapters") {
			info.CompressionState = CompressionStateChapterTitle
			info.PurposeSubtype = "chapter_title"
			return info
		}

		// 上下文压缩任务（真实 Checkpointer 摘要）
		return populateCompressionTaskInfo(bodyBytes, nil)
	}

	// 7. 无明确 requestId 前缀时的安全审查文本特征兜底
	if (bytes.Contains(bodyBytes, []byte("<PENDING_TOOL_CALL>")) || containsFoldASCII(bodyBytes, `\u003cpending_tool_call\u003e`)) &&
		containsFoldASCII(bodyBytes, "safety and security rater") {
		return populateAgentMonitoringInfo(bodyBytes, requestedModel)
	}

	// 8. 其它携带压缩摘要的请求
	if hasCompressedContextSummary(bodyBytes) {
		info.CompressionState = CompressionStateCompressed
		info.CheckpointIndex = ExtractCheckpointIndex(bodyBytes)
		extractStepInfoFromRequest(bodyBytes, snippet, &info)
		return info
	}

	extractStepInfoFromRequest(bodyBytes, snippet, &info)
	return info
}

func populateAgentMonitoringInfo(bodyBytes []byte, requestedModel string) RequestPurposeInfo {
	info := RequestPurposeInfo{
		CompressionState: CompressionStateAgentMonitoring,
		PurposeSubtype:   "agent_monitoring",
	}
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

func populateCompressionTaskInfo(bodyBytes []byte, fiveSegMatch [][]byte) RequestPurposeInfo {
	info := RequestPurposeInfo{
		CompressionState: CompressionStateCompressionTask,
		PurposeSubtype:   "compression",
		CheckpointIndex:  ExtractCheckpointIndex(bodyBytes),
	}
	if len(fiveSegMatch) < 3 {
		fiveSegMatch = checkpointFiveSegmentRegex.FindSubmatch(bodyBytes[:min(len(bodyBytes), 32768)])
	}
	if len(fiveSegMatch) >= 3 {
		info.ParentSessionID = string(fiveSegMatch[1])
		if idx, err := strconv.Atoi(string(fiveSegMatch[2])); err == nil {
			info.StepNumber = &idx
			if info.CheckpointIndex == nil {
				info.CheckpointIndex = &idx
			}
		}
	}
	extractStepInfoFromRequest(bodyBytes, "", &info)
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

func hasJSONStringFieldExact(bodyBytes []byte, fieldLower, valLower string) bool {
	return containsFoldASCII(bodyBytes, `"`+fieldLower+`":"`+valLower+`"`) ||
		containsFoldASCII(bodyBytes, `"`+fieldLower+`": "`+valLower+`"`)
}

func hasJSONStringFieldPrefix(bodyBytes []byte, fieldLower, prefixLower string) bool {
	return containsFoldASCII(bodyBytes, `"`+fieldLower+`":"`+prefixLower) ||
		containsFoldASCII(bodyBytes, `"`+fieldLower+`": "`+prefixLower)
}

func hasExplicitAgentMonitoringMarker(bodyBytes []byte, snippet string) bool {
	if agentMonitoringPattern.MatchString(snippet) {
		return true
	}
	return hasJSONStringFieldExact(bodyBytes, "requesttype", "agent_monitoring") ||
		hasJSONStringFieldPrefix(bodyBytes, "requestid", "agent_monitoring/")
}

func matchFiveSegmentCheckpoint(bodyBytes []byte, snippet string) [][]byte {
	if m := checkpointFiveSegmentRegex.FindSubmatch([]byte(snippet)); len(m) >= 3 {
		return m
	}
	if containsFoldASCII(bodyBytes, "checkpoint/") {
		return checkpointFiveSegmentRegex.FindSubmatch(bodyBytes)
	}
	return nil
}

func hasCheckpointMarker(bodyBytes []byte, snippet string) bool {
	if checkpointRequestRegex.MatchString(snippet) {
		return true
	}
	return hasJSONStringFieldExact(bodyBytes, "requesttype", "checkpoint") ||
		hasJSONStringFieldPrefix(bodyBytes, "requestid", "checkpoint/")
}

type rawSystemInstruction struct {
	Parts []struct {
		Text string `json:"text"`
	} `json:"parts"`
	Text string `json:"text"`
}

func parseSystemInstructionRaw(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var direct string
	if json.Unmarshal(raw, &direct) == nil && direct != "" {
		return direct
	}
	var obj rawSystemInstruction
	if json.Unmarshal(raw, &obj) != nil {
		return ""
	}
	var sb strings.Builder
	if obj.Text != "" {
		sb.WriteString(obj.Text)
	}
	for _, p := range obj.Parts {
		if p.Text != "" {
			if sb.Len() > 0 {
				sb.WriteByte('\n')
			}
			sb.WriteString(p.Text)
		}
	}
	return sb.String()
}

// extractPurposeSystemInstruction 从标准 Gemini / Cloud Code 请求 JSON 中精准抽取系统指令文本，
// 避免长对话 history 中出现关键词时把正常对话或 Checkpointer 压缩误分类为系统后台任务。
func extractPurposeSystemInstruction(bodyBytes []byte) (string, bool) {
	var root struct {
		Request struct {
			SystemInstruction      json.RawMessage `json:"systemInstruction"`
			SystemInstructionSnake json.RawMessage `json:"system_instruction"`
		} `json:"request"`
		SystemInstruction      json.RawMessage `json:"systemInstruction"`
		SystemInstructionSnake json.RawMessage `json:"system_instruction"`
	}
	if json.Unmarshal(bodyBytes, &root) != nil {
		return "", false
	}
	for _, raw := range []json.RawMessage{
		root.Request.SystemInstruction,
		root.Request.SystemInstructionSnake,
		root.SystemInstruction,
		root.SystemInstructionSnake,
	} {
		if text := parseSystemInstructionRaw(raw); text != "" {
			return text, true
		}
	}
	return "", true
}

func matchesSystemInstructionKeyword(bodyBytes []byte, sysInstruction string, hasJSONSys bool, keywords ...string) bool {
	if hasJSONSys {
		if sysInstruction == "" {
			return false
		}
		sysBytes := []byte(sysInstruction)
		for _, kw := range keywords {
			if containsFoldASCII(sysBytes, kw) {
				return true
			}
		}
		return false
	}
	for _, kw := range keywords {
		if containsFoldASCII(bodyBytes, kw) {
			return true
		}
	}
	return false
}

func isTerminalClassifierRequestFull(bodyBytes []byte, snippet, sysInstruction string, hasJSONSys bool) bool {
	hasChat := chatPrefixRegex.MatchString(snippet) ||
		hasJSONStringFieldPrefix(bodyBytes, "requestid", "chat/")
	if !hasChat {
		return false
	}
	return matchesSystemInstructionKeyword(bodyBytes, sysInstruction, hasJSONSys, "actively waiting for the user to type something into stdin")
}

func isWebSearchRequestFull(bodyBytes []byte, snippet, sysInstruction string, hasJSONSys bool) bool {
	if hasJSONStringFieldExact(bodyBytes, "requesttype", "web_search") {
		return true
	}
	hasSearchOrigin := searchPrefixRegex.MatchString(snippet) ||
		hasCheckpointMarker(bodyBytes, snippet) ||
		chatPrefixRegex.MatchString(snippet)
	if !hasSearchOrigin {
		return false
	}
	return matchesSystemInstructionKeyword(bodyBytes, sysInstruction, hasJSONSys, "search engine bot")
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

func matchRequestIDStep(bodyBytes []byte, snippet string) []byte {
	if snippet != "" {
		if m := requestIdStepRegex.FindSubmatch([]byte(snippet)); len(m) >= 2 {
			return m[1]
		}
	}
	if len(bodyBytes) > 0 {
		head := bodyBytes[:min(len(bodyBytes), 32768)]
		if m := requestIdStepRegex.FindSubmatch(head); len(m) >= 2 {
			return m[1]
		}
		if len(bodyBytes) > 32768 {
			tail := bodyBytes[max(0, len(bodyBytes)-16384):]
			if m := requestIdStepRegex.FindSubmatch(tail); len(m) >= 2 {
				return m[1]
			}
			if containsFoldASCII(bodyBytes, "requestid") {
				if m := requestIdStepRegex.FindSubmatch(bodyBytes); len(m) >= 2 {
					return m[1]
				}
			}
		}
	}
	return nil
}

func extractStepInfoFromRequest(bodyBytes []byte, snippet string, info *RequestPurposeInfo) {
	if info == nil || info.StepNumber != nil {
		return
	}
	if stepBytes := matchRequestIDStep(bodyBytes, snippet); len(stepBytes) > 0 {
		if stepNum, err := strconv.Atoi(string(stepBytes)); err == nil {
			info.StepNumber = &stepNum
		}
	}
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
	if info.CompressionState == CompressionStatePromptOptimize && info.OperationID != "" {
		meta["prompt_optimize_operation_id"] = info.OperationID
	}
	if info.CompressionState == CompressionStateTitleGeneration && info.OperationID != "" {
		meta["title_generation_operation_id"] = info.OperationID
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
			matched := false
			for _, k := range []string{"title", "chapter_title", "name"} {
				if v, ok := obj[k].(string); ok && strings.TrimSpace(v) != "" {
					s = strings.TrimSpace(v)
					matched = true
					break
				}
			}
			if !matched {
				if arr, ok := obj["titles"].([]any); ok {
					for _, item := range arr {
						if v, ok := item.(string); ok && strings.TrimSpace(v) != "" {
							s = strings.TrimSpace(v)
							break
						}
					}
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
