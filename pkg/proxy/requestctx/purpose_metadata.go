package requestctx

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

var (
	pendingToolRegex          = regexp.MustCompile(`(?i)Tool:\s*([^\r\n]+)`)
	stepTagRegex              = regexp.MustCompile(`(?i)<STEP_(\d+)>([^\r\n<]*)`)
	requestIdStepRegex        = regexp.MustCompile(`(?i)["']requestId["']\s*:\s*["'](?:agent|checkpoint)(?:/|\\/)[^"']*(?:/|\\/)(\d+)["']`)
	jsonBlockUnescapeReplacer = strings.NewReplacer(`\n`, "\n", `\r`, "\r", `\t`, "\t", `\"`, `"`, `\\`, `\`)
)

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
	if info.SubagentTypeName != "" {
		meta["subagent_type_name"] = info.SubagentTypeName
	}
	if info.SubagentRole != "" {
		meta["subagent_role"] = info.SubagentRole
	}
	if info.SubagentRoleBucket != "" {
		meta["subagent_role_bucket"] = info.SubagentRoleBucket
	}
	if info.SubagentPolicyMatch != "" {
		meta["subagent_policy_match"] = info.SubagentPolicyMatch
	}
	if info.ImageMode != "" {
		meta["image_mode"] = info.ImageMode
	}
	if info.ImageAspectRatio != "" {
		meta["image_aspect_ratio"] = info.ImageAspectRatio
	}
	if info.PolicyGuardianFallback {
		meta["policy_guardian_fallback"] = true
		if info.PolicyGuardianFallbackFrom != "" {
			meta["policy_guardian_fallback_from"] = info.PolicyGuardianFallbackFrom
		}
		if info.PolicyGuardianFallbackReason != "" {
			meta["policy_guardian_fallback_reason"] = truncateRunes(info.PolicyGuardianFallbackReason, 160)
		}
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
			if ContainsFoldASCII(bodyBytes, "requestid") {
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
