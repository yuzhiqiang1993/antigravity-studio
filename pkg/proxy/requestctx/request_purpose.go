package requestctx

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
)

// RequestPurposeInfo 聚合网关在请求与响应两侧提取出的结构化用途与动作信息。
type RequestPurposeInfo struct {
	CompressionState             ContextCompressionState
	PurposeSubtype               string
	OperationID                  string
	CheckpointIndex              *int
	PendingTool                  string
	PendingTarget                string
	StepNumber                   *int
	StepTitle                    string
	SearchQuery                  string
	IsSecondReview               bool
	ParentSessionID              string
	SubagentTask                 string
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
	imageAspectRatioRegex      = regexp.MustCompile(`(?i)["'](?:aspectRatio|aspect_ratio)["']\s*:\s*["']([0-9]+:[0-9]+)["']`)
	checkpointFiveSegmentRegex = regexp.MustCompile(`(?i)^checkpoint/([0-9a-fA-F\-]{36})/\d+/[0-9a-fA-F\-]{36}/(\d+)`)
	subagentTaskRegex          = regexp.MustCompile(`(?m)^\*\*Task\*\*:\s*([^\r\n]+)`)
)

// DetectRequestPurpose 从完整请求报文中深度解析请求用途、目标工具与上下文特征。
// 突破头部 16KB 限制，确保末尾的 <PENDING_TOOL_CALL> 以及长 JSON/带图请求中的指令不被漏判。
func DetectRequestPurpose(bodyBytes []byte, path string, requestedModel string) RequestPurposeInfo {
	if len(bodyBytes) == 0 {
		return RequestPurposeInfo{CompressionState: CompressionStateNone}
	}

	snippet := bodyBytes[:min(len(bodyBytes), maxCompressionScanChars)]
	var tailSnippet []byte
	if len(bodyBytes) > maxCompressionScanChars {
		tailSnippet = bodyBytes[max(maxCompressionScanChars, len(bodyBytes)-maxCompressionScanChars):]
	}

	head := scanRequestMarkers(snippet)
	tail := scanRequestMarkers(tailSnippet)
	long := len(bodyBytes) > len(snippet)

	// 优先判定显式 agent_monitoring（安全与护栏审查）
	if head.monitoring || long && hasExplicitRequestMarker(bodyBytes, "agent_monitoring") {
		return populateAgentMonitoringInfo(bodyBytes, requestedModel)
	}

	// 五段式 checkpoint/<session>/<ts>/<subID>/<step> 优先于历史正文中的标题和搜索指令。
	if m := matchFiveSegmentCheckpoint(bodyBytes, snippet, head.checkpoint); m != nil {
		return populateCompressionTaskInfo(bodyBytes, m)
	}

	// 图像生成还会识别尾部片段，存在未覆盖的中间区段时再查完整正文。
	if head.image || tail.image ||
		len(bodyBytes) > len(snippet)+len(tailSnippet) && hasExplicitRequestMarker(bodyBytes, "image_gen") {
		return populateImageGenerationInfo(bodyBytes, snippet, tailSnippet)
	}

	// PolicyGuardian 也使用 agent/ 前缀，须先核对 tools 和 systemInstruction。
	if pgInfo, ok := detectPolicyGuardianInfo(bodyBytes); ok {
		return pgInfo
	}

	// 主会话正常请求（requestId 包含 agent/）：不受历史消息正文关键词干扰
	if head.agent || tail.agent || long && hasJSONStringFieldPrefix(bodyBytes, "requestid", "agent/") {
		return conversationPurpose(bodyBytes)
	}

	if background, ok := detectBackgroundPurpose(bodyBytes, head); ok {
		return background
	}

	// 无明确 requestId 前缀时的安全审查文本特征兜底
	if (bytes.Contains(bodyBytes, []byte("<PENDING_TOOL_CALL>")) || jsonwire.ContainsFoldASCII(bodyBytes, `\u003cpending_tool_call\u003e`)) &&
		jsonwire.ContainsFoldASCII(bodyBytes, "safety and security rater") {
		return populateAgentMonitoringInfo(bodyBytes, requestedModel)
	}

	// 原生 Gemini 生图配置兜底（携带 generationConfig.imageConfig 且非 agent/ 主对话）
	if hasImageConfigMarker(snippet, tailSnippet) {
		return populateImageGenerationInfo(bodyBytes, snippet, tailSnippet)
	}

	return conversationPurpose(bodyBytes)
}

// 只有终端分类、搜索与检查点任务需要解析系统指令，避免普通对话解码整段历史。
func detectBackgroundPurpose(bodyBytes []byte, head requestMarkers) (RequestPurposeInfo, bool) {
	var info RequestPurposeInfo
	long := len(bodyBytes) > maxCompressionScanChars
	chat := head.chat || long && hasJSONStringFieldPrefix(bodyBytes, "requestid", "chat/")
	checkpoint := head.checkpoint || long && hasExplicitRequestMarker(bodyBytes, "checkpoint")
	searchOrigin := head.search || head.chat || checkpoint
	var sysInstruction string
	var hasJSONSys bool
	if chat || searchOrigin {
		sysInstruction, hasJSONSys = extractPurposeSystemInstruction(bodyBytes)
	}

	// 终端分类器
	if chat && matchesSystemInstructionKeyword(bodyBytes, sysInstruction, hasJSONSys, "actively waiting for the user to type something into stdin") {
		info.CompressionState = CompressionStateTerminalClassifier
		info.PurposeSubtype = "terminal_classifier"
		return info, true
	}

	// 后台联网搜索
	if hasJSONStringFieldExact(bodyBytes, "requesttype", "web_search") ||
		searchOrigin && matchesSystemInstructionKeyword(bodyBytes, sysInstruction, hasJSONSys, "search engine bot") {
		info.CompressionState = CompressionStateWebSearch
		info.PurposeSubtype = "web_search"
		extractSearchQuery(bodyBytes, &info)
		return info, true
	}

	// 检查点请求（2 段式 checkpoint/<uuid> 等）：仅在 systemInstruction 中识别标题/章节指令
	if checkpoint {
		if matchesSystemInstructionKeyword(bodyBytes, sysInstruction, hasJSONSys, "conversation title generator") {
			info.CompressionState = CompressionStateTitleGeneration
			info.PurposeSubtype = "conversation_title"
			return info, true
		}
		if matchesSystemInstructionKeyword(bodyBytes, sysInstruction, hasJSONSys, "title chapters of a conversation", "you title chapters") {
			info.CompressionState = CompressionStateChapterTitle
			info.PurposeSubtype = "chapter_title"
			return info, true
		}

		// 上下文压缩任务（真实 Checkpointer 摘要）
		return populateCompressionTaskInfo(bodyBytes, nil), true
	}

	return info, false
}

// conversationPurpose 同时处理带显式 agent 路径及依据正文识别的普通对话。
func conversationPurpose(bodyBytes []byte) RequestPurposeInfo {
	info := RequestPurposeInfo{CompressionState: CompressionStateNone}
	if hasCompressedContextSummary(bodyBytes) {
		info.CompressionState = CompressionStateCompressed
		info.CheckpointIndex = ExtractCheckpointIndex(bodyBytes)
	}
	extractStepInfoFromRequest(bodyBytes, &info)
	return info
}

func populateAgentMonitoringInfo(bodyBytes []byte, requestedModel string) RequestPurposeInfo {
	info := RequestPurposeInfo{
		CompressionState: CompressionStateAgentMonitoring,
		PurposeSubtype:   "agent_monitoring",
	}
	// 若为 tiered 模型（如 gemini-3.8-flash-tiered）或包含二审特征，标记为复审
	if strings.Contains(strings.ToLower(requestedModel), "tiered") ||
		jsonwire.ContainsFoldASCII(bodyBytes, "second-level review") ||
		jsonwire.ContainsFoldASCII(bodyBytes, "secondary review") {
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
		fiveSegMatch = matchRequestID(bodyBytes[:min(len(bodyBytes), 2*maxCompressionScanChars)], checkpointFiveSegmentRegex)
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
	extractStepInfoFromRequest(bodyBytes, &info)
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
	return jsonwire.ContainsFoldASCII(bodyBytes, `"`+fieldLower+`":"`+valLower+`"`) ||
		jsonwire.ContainsFoldASCII(bodyBytes, `"`+fieldLower+`": "`+valLower+`"`)
}

func hasJSONStringFieldPrefix(bodyBytes []byte, fieldLower, prefixLower string) bool {
	return jsonwire.ContainsFoldASCII(bodyBytes, `"`+fieldLower+`":"`+prefixLower) ||
		jsonwire.ContainsFoldASCII(bodyBytes, `"`+fieldLower+`": "`+prefixLower)
}

// 长正文沿用紧凑 JSON 的匹配规则，不放宽首尾片段以外的识别范围。
func hasExplicitRequestMarker(body []byte, kind string) bool {
	return jsonwire.ContainsFoldASCII(body, kind) &&
		(hasJSONStringFieldExact(body, "requesttype", kind) || hasJSONStringFieldPrefix(body, "requestid", kind+"/"))
}

func hasImageConfigMarker(snippet, tailSnippet []byte) bool {
	for _, region := range [][]byte{tailSnippet, snippet} {
		if len(region) == 0 {
			continue
		}
		if jsonwire.ContainsFoldASCII(region, `"imageconfig"`) || jsonwire.ContainsFoldASCII(region, `"image_config"`) {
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
	if jsonwire.ContainsFoldASCII(bodyBytes, `"inlinedata"`) || jsonwire.ContainsFoldASCII(bodyBytes, `"inline_data"`) {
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

func matchFiveSegmentCheckpoint(bodyBytes, snippet []byte, inHead bool) [][]byte {
	if inHead {
		if m := matchRequestID(snippet, checkpointFiveSegmentRegex); m != nil {
			return m
		}
	}
	if len(bodyBytes) > len(snippet) && jsonwire.ContainsFoldASCII(bodyBytes, "checkpoint/") {
		return matchRequestID(bodyBytes, checkpointFiveSegmentRegex)
	}
	return nil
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
			if jsonwire.ContainsFoldASCII(sysBytes, kw) {
				return true
			}
		}
		return false
	}
	for _, kw := range keywords {
		if jsonwire.ContainsFoldASCII(bodyBytes, kw) {
			return true
		}
	}
	return false
}
