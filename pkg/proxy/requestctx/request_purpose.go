package requestctx

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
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
	IsSecondReview      bool
	ParentSessionID     string
	SubagentTask        string
	SubagentTypeName             string
	SubagentRole                 string
	SubagentRoleBucket           string
	SubagentPolicyMatch          string
	GuardianCascadeID            string
	PolicyGuardianFallback       bool
	PolicyGuardianFallbackFrom   string
	PolicyGuardianFallbackReason string
	ImageMode                    string
	ImageAspectRatio             string
}

var (
	agentMonitoringPattern     = regexp.MustCompile(`(?i)["'](?:requestId|requestType)["']\s*:\s*["']agent_monitoring(?:[/"'])`)
	imageGenPattern            = regexp.MustCompile(`(?i)["'](?:requestId|requestType)["']\s*:\s*["']image_gen(?:[/"'])`)
	imageAspectRatioRegex      = regexp.MustCompile(`(?i)["'](?:aspectRatio|aspect_ratio)["']\s*:\s*["']([0-9]+:[0-9]+)["']`)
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

	snippet := bodyBytes[:min(len(bodyBytes), maxCompressionScanChars)]
	var tailSnippet []byte
	if len(bodyBytes) > maxCompressionScanChars {
		tailSnippet = bodyBytes[max(maxCompressionScanChars, len(bodyBytes)-maxCompressionScanChars):]
	}

	// 1. 优先判定显式 agent_monitoring（安全与护栏审查）
	if hasExplicitAgentMonitoringMarker(bodyBytes, snippet) {
		return populateAgentMonitoringInfo(bodyBytes, requestedModel)
	}

	// 2. 明确 Checkpointer 5 段式上下文压缩任务（checkpoint/<session>/<ts>/<subID>/<step>）：
	//    优先级高于对话正文文本检测，避免长对话历史中引用护栏/标题/搜索关键词时误判。
	if m := matchFiveSegmentCheckpoint(bodyBytes, snippet); len(m) >= 3 {
		return populateCompressionTaskInfo(bodyBytes, m)
	}

	// 2.5 显式图像生成请求（requestType: "image_gen" 或 requestId: "image_gen/..."）
	if hasExplicitImageGenMarker(bodyBytes, snippet, tailSnippet) {
		return populateImageGenerationInfo(bodyBytes, snippet, tailSnippet)
	}

	// 2.5 新版 PolicyGuardian 工具调用安全审查：虽然复用 agent/<主会话ID>/... 请求前缀，
	//     但结构化 tools/systemInstruction 明确声明 submit_verdict 裁决器，须优先于普通 agent 路径识别。
	if pgInfo, ok := detectPolicyGuardianInfo(bodyBytes, snippet); ok {
		return pgInfo
	}

	// 3. 主会话正常请求（requestId 包含 agent/）：不受历史消息正文关键词干扰
	if agentRequestRegex.Match(snippet) ||
		(len(tailSnippet) > 0 && agentRequestRegex.Match(tailSnippet)) ||
		(len(bodyBytes) > len(snippet) && hasJSONStringFieldPrefix(bodyBytes, "requestid", "agent/")) {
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
	if (bytes.Contains(bodyBytes, []byte("<PENDING_TOOL_CALL>")) || ContainsFoldASCII(bodyBytes, `\u003cpending_tool_call\u003e`)) &&
		ContainsFoldASCII(bodyBytes, "safety and security rater") {
		return populateAgentMonitoringInfo(bodyBytes, requestedModel)
	}

	// 8. 原生 Gemini 生图配置兜底（携带 generationConfig.imageConfig 且非 agent/ 主对话）
	if hasImageConfigMarker(snippet, tailSnippet) {
		return populateImageGenerationInfo(bodyBytes, snippet, tailSnippet)
	}

	// 9. 其它携带压缩摘要的请求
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
		ContainsFoldASCII(bodyBytes, "second-level review") ||
		ContainsFoldASCII(bodyBytes, "secondary review") {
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
	extractStepInfoFromRequest(bodyBytes, nil, &info)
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
	return ContainsFoldASCII(bodyBytes, `"`+fieldLower+`":"`+valLower+`"`) ||
		ContainsFoldASCII(bodyBytes, `"`+fieldLower+`": "`+valLower+`"`)
}

func hasJSONStringFieldPrefix(bodyBytes []byte, fieldLower, prefixLower string) bool {
	return ContainsFoldASCII(bodyBytes, `"`+fieldLower+`":"`+prefixLower) ||
		ContainsFoldASCII(bodyBytes, `"`+fieldLower+`": "`+prefixLower)
}

func hasExplicitAgentMonitoringMarker(bodyBytes, snippet []byte) bool {
	if agentMonitoringPattern.Match(snippet) {
		return true
	}
	if len(bodyBytes) <= len(snippet) || !ContainsFoldASCII(bodyBytes, "agent_monitoring") {
		return false
	}
	return hasJSONStringFieldExact(bodyBytes, "requesttype", "agent_monitoring") ||
		hasJSONStringFieldPrefix(bodyBytes, "requestid", "agent_monitoring/")
}

func hasExplicitImageGenMarker(bodyBytes, snippet, tailSnippet []byte) bool {
	if imageGenPattern.Match(snippet) || (len(tailSnippet) > 0 && imageGenPattern.Match(tailSnippet)) {
		return true
	}
	if len(bodyBytes) <= len(snippet)+len(tailSnippet) || !ContainsFoldASCII(bodyBytes, "image_gen") {
		return false
	}
	return hasJSONStringFieldExact(bodyBytes, "requesttype", "image_gen") ||
		hasJSONStringFieldPrefix(bodyBytes, "requestid", "image_gen/")
}

func hasImageConfigMarker(snippet, tailSnippet []byte) bool {
	for _, region := range [][]byte{tailSnippet, snippet} {
		if len(region) == 0 {
			continue
		}
		if ContainsFoldASCII(region, `"imageconfig"`) || ContainsFoldASCII(region, `"image_config"`) {
			return true
		}
	}
	return false
}

func populateImageGenerationInfo(bodyBytes, snippet, tailSnippet []byte) RequestPurposeInfo {
	info := RequestPurposeInfo{
		CompressionState: CompressionStateImageGeneration,
		PurposeSubtype:   "image_gen",
		ImageMode:        "text2img",
	}
	// 图生图/改图在 contents[].parts[] 中携带参考图 inlineData；零分配扫描避免大请求体反序列化。
	if ContainsFoldASCII(bodyBytes, `"inlinedata"`) || ContainsFoldASCII(bodyBytes, `"inline_data"`) {
		info.ImageMode = "img2img"
	}
	for _, region := range [][]byte{tailSnippet, snippet} {
		if len(region) == 0 {
			continue
		}
		if m := imageAspectRatioRegex.FindSubmatch(region); len(m) >= 2 {
			info.ImageAspectRatio = string(m[1])
			break
		}
	}
	return info
}

func matchFiveSegmentCheckpoint(bodyBytes, snippet []byte) [][]byte {
	if m := checkpointFiveSegmentRegex.FindSubmatch(snippet); len(m) >= 3 {
		return m
	}
	if len(bodyBytes) > len(snippet) && ContainsFoldASCII(bodyBytes, "checkpoint/") {
		return checkpointFiveSegmentRegex.FindSubmatch(bodyBytes)
	}
	return nil
}

func hasCheckpointMarker(bodyBytes, snippet []byte) bool {
	if checkpointRequestRegex.Match(snippet) {
		return true
	}
	if len(bodyBytes) <= len(snippet) || !ContainsFoldASCII(bodyBytes, "checkpoint") {
		return false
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
	if !bytes.Contains(bodyBytes, []byte("systemInstruction")) &&
		!bytes.Contains(bodyBytes, []byte("system_instruction")) {
		var probe struct{}
		if json.Unmarshal(bodyBytes, &probe) != nil {
			return "", false
		}
		return "", true
	}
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
			if ContainsFoldASCII(sysBytes, kw) {
				return true
			}
		}
		return false
	}
	for _, kw := range keywords {
		if ContainsFoldASCII(bodyBytes, kw) {
			return true
		}
	}
	return false
}

func isTerminalClassifierRequestFull(bodyBytes, snippet []byte, sysInstruction string, hasJSONSys bool) bool {
	hasChat := chatPrefixRegex.Match(snippet) ||
		hasJSONStringFieldPrefix(bodyBytes, "requestid", "chat/")
	if !hasChat {
		return false
	}
	return matchesSystemInstructionKeyword(bodyBytes, sysInstruction, hasJSONSys, "actively waiting for the user to type something into stdin")
}

func isWebSearchRequestFull(bodyBytes, snippet []byte, sysInstruction string, hasJSONSys bool) bool {
	if hasJSONStringFieldExact(bodyBytes, "requesttype", "web_search") {
		return true
	}
	hasSearchOrigin := searchPrefixRegex.Match(snippet) ||
		hasCheckpointMarker(bodyBytes, snippet) ||
		chatPrefixRegex.Match(snippet)
	if !hasSearchOrigin {
		return false
	}
	return matchesSystemInstructionKeyword(bodyBytes, sysInstruction, hasJSONSys, "search engine bot")
}

// ContainsFoldASCII 以零额外内存分配实现纯 ASCII 大小写不敏感子串匹配。
func ContainsFoldASCII(haystack []byte, lowerNeedle string) bool {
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
