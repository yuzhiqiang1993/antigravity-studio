package requestctx

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
)

var (
	pendingToolRegex          = regexp.MustCompile(`(?i)Tool:\s*([^\r\n]+)`)
	stepTagRegex              = regexp.MustCompile(`(?i)<STEP_(\d+)>([^\r\n<]*)`)
	requestIdStepRegex        = regexp.MustCompile(`(?i)["']requestId["']\s*:\s*["'](?:agent|checkpoint)(?:/|\\/)[^"']*(?:/|\\/)(\d+)["']`)
	jsonBlockUnescapeReplacer = strings.NewReplacer(`\n`, "\n", `\r`, "\r", `\t`, "\t", `\"`, `"`, `\\`, `\`)
)

// PurposeMetadata 只输出请求意图对应的日志字段，保留显式的第 0 步和零分。
type PurposeMetadata struct {
	PurposeSubtype               string   `json:"purpose_subtype,omitempty"`
	PromptOptimizeOperationID    string   `json:"prompt_optimize_operation_id,omitempty"`
	PromptPredictionOperationID  string   `json:"prompt_prediction_operation_id,omitempty"`
	TitleGenerationOperationID   string   `json:"title_generation_operation_id,omitempty"`
	PendingTool                  string   `json:"pending_tool,omitempty"`
	PendingTarget                string   `json:"pending_target,omitempty"`
	StepNumber                   *int     `json:"step_number,omitempty"`
	StepTitle                    string   `json:"step_title,omitempty"`
	SearchQuery                  string   `json:"search_query,omitempty"`
	IsSecondReview               bool     `json:"is_second_review,omitempty"`
	ParentSessionID              string   `json:"parent_session_id,omitempty"`
	SubagentTask                 string   `json:"subagent_task,omitempty"`
	SubagentTypeName             string   `json:"subagent_type_name,omitempty"`
	SubagentRole                 string   `json:"subagent_role,omitempty"`
	SubagentRoleBucket           string   `json:"subagent_role_bucket,omitempty"`
	SubagentPolicyMatch          string   `json:"subagent_policy_match,omitempty"`
	ImageMode                    string   `json:"image_mode,omitempty"`
	ImageAspectRatio             string   `json:"image_aspect_ratio,omitempty"`
	PolicyGuardianFallback       bool     `json:"policy_guardian_fallback,omitempty"`
	PolicyGuardianFallbackFrom   string   `json:"policy_guardian_fallback_from,omitempty"`
	PolicyGuardianFallbackReason string   `json:"policy_guardian_fallback_reason,omitempty"`
	Severity                     *float64 `json:"severity,omitempty"`
	Confidence                   *float64 `json:"confidence,omitempty"`
	Reason                       string   `json:"reason,omitempty"`
	GeneratedTitle               string   `json:"generated_title,omitempty"`
	Verdict                      string   `json:"verdict,omitempty"`
}

func (info RequestPurposeInfo) Metadata() PurposeMetadata {
	meta := PurposeMetadata{
		PurposeSubtype:      info.PurposeSubtype,
		PendingTool:         info.PendingTool,
		PendingTarget:       info.PendingTarget,
		StepNumber:          info.StepNumber,
		StepTitle:           info.StepTitle,
		SearchQuery:         info.SearchQuery,
		IsSecondReview:      info.IsSecondReview,
		ParentSessionID:     info.ParentSessionID,
		SubagentTask:        info.SubagentTask,
		SubagentTypeName:    info.SubagentTypeName,
		SubagentRole:        info.SubagentRole,
		SubagentRoleBucket:  info.SubagentRoleBucket,
		SubagentPolicyMatch: info.SubagentPolicyMatch,
		ImageMode:           info.ImageMode,
		ImageAspectRatio:    info.ImageAspectRatio,
	}
	switch info.CompressionState {
	case CompressionStatePromptOptimize:
		meta.PromptOptimizeOperationID = info.OperationID
	case CompressionStatePromptPrediction:
		meta.PromptPredictionOperationID = info.OperationID
	case CompressionStateTitleGeneration:
		meta.TitleGenerationOperationID = info.OperationID
	}
	if info.PolicyGuardianFallback {
		meta.PolicyGuardianFallback = true
		meta.PolicyGuardianFallbackFrom = info.PolicyGuardianFallbackFrom
		meta.PolicyGuardianFallbackReason = truncateRunes(info.PolicyGuardianFallbackReason, 160)
	}
	return meta
}

// ExtractResponsePurpose 解析模型输出的文本/JSON结果并沉淀到 extra_metadata_json。
func (meta *PurposeMetadata) ExtractResponsePurpose(outputText string, info RequestPurposeInfo) {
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
			meta.Severity, meta.Confidence = parsed.Severity, parsed.Confidence
			if r := strings.TrimSpace(parsed.Reason); r != "" {
				meta.Reason = truncateRunes(r, 160)
			}
		}

	case CompressionStateTitleGeneration, CompressionStateChapterTitle:
		if title := cleanGeneratedTitle(trimmed); title != "" {
			meta.GeneratedTitle = title
		}

	case CompressionStateTerminalClassifier:
		meta.Verdict = truncateRunes(trimmed, 80)
	}
}

func cleanGeneratedTitle(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "```json")
	s = strings.TrimPrefix(s, "```")
	s = strings.TrimSuffix(s, "```")
	s = strings.TrimSpace(s)

	if strings.HasPrefix(s, "{") && strings.HasSuffix(s, "}") {
		obj := jsonwire.ParseObject([]byte(s))
		if title := obj.FirstString("title", "chapter_title", "name"); title != "" {
			s = title
		} else {
			for _, item := range obj.Array("titles") {
				var title string
				if json.Unmarshal(item, &title) == nil && strings.TrimSpace(title) != "" {
					s = strings.TrimSpace(title)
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
			block = []byte(jsonBlockUnescapeReplacer.Replace(blockStr))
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
				var args jsonwire.Object
				if json.Unmarshal(argsContent[jsonStart:jsonEnd+1], &args) == nil {
					info.PendingTarget = extractTargetFromArgs(info.PendingTool, args)
				}
			}
		}
	}
}

func extractTargetFromArgs(tool string, args jsonwire.Object) string {
	switch strings.ToLower(tool) {
	case "run_command", "bash", "execute_command":
		if cmd := args.FirstString("CommandLine", "command", "cmd"); cmd != "" {
			if idx := strings.IndexAny(cmd, "\r\n"); idx != -1 {
				cmd = cmd[:idx]
			}
			return truncateRunes(cmd, 56)
		}
	case "edit_file", "write_file", "read_file", "replace_file_content", "view_file", "write_to_file":
		if name := args.FirstString("Path", "path", "file_path", "target_file", "TargetFile"); name != "" {
			return truncateRunes(filepath.Base(name), 40)
		}
	case "search_web", "web_search":
		if query := args.FirstString("query", "q", "search_term"); query != "" {
			return truncateRunes(query, 48)
		}
	case "send_message", "invoke_subagent", "manage_subagents":
		if role := args.FirstString("Role", "role", "TypeName", "typeName", "Recipient", "recipient"); role != "" {
			return truncateRunes(role, 40)
		}
	}
	return truncateRunes(args.FirstString("name", "target", "title", "query", "TaskId"), 40)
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

func matchRequestIDStep(bodyBytes, snippet []byte) []byte {
	if len(snippet) > 0 {
		if m := requestIdStepRegex.FindSubmatch(snippet); len(m) >= 2 {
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
			if jsonwire.ContainsFoldASCII(bodyBytes, "requestid") {
				if m := requestIdStepRegex.FindSubmatch(bodyBytes); len(m) >= 2 {
					return m[1]
				}
			}
		}
	}
	return nil
}

func extractStepInfoFromRequest(bodyBytes, snippet []byte, info *RequestPurposeInfo) {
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
