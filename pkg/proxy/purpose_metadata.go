package proxy

import (
	"encoding/json"
	"strings"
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
