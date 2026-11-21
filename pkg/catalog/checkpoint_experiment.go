package catalog

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// checkpointPayloadMap 生成检查点配置的核心 JSON 载荷映射。
func checkpointPayloadMap(policy *model.ModelCompressionPolicy) map[string]any {
	payload := map[string]any{

		"checkpoint_model":               policy.CheckpointModel,
		"strategy":                       policy.Strategy,
		"max_overhead_ratio":             policy.MaxOverheadRatio,
		"use_last_planner_model":         policy.UseLastPlannerModel,
		"is_sync":                        policy.IsSync,
		"max_user_requests":              policy.MaxUserRequests,
		"include_last_user_message":      policy.IncludeLastUserMessage,
		"include_conversation_log":       policy.IncludeConversationLog,
		"include_running_task_snapshots": policy.IncludeRunningTaskSnapshots,
		"include_subagent_snapshots":     policy.IncludeSubagentSnapshots,
		"include_artifact_snapshots":     policy.IncludeArtifactSnapshots,
		"retry_config":                   checkpointRetryConfig(policy.RetryConfig),
	}
	applyCheckpointBounds(payload, policy)
	applyCheckpointOptions(payload, policy)
	return payload
}

// checkpointExperiments 生成压缩策略的 modelExperiments 载荷。
func checkpointExperiments(policy *model.ModelCompressionPolicy) map[string]any {
	payload := checkpointPayloadMap(policy)
	encoded, _ := json.Marshal(payload)
	return map[string]any{
		"experiments": map[string]any{
			"CASCADE_USE_EXPERIMENT_CHECKPOINTER": map[string]any{
				"stringValue": string(encoded),
			},
		},
	}
}

func mergeCheckpointExperiment(item map[string]any, policy *model.ModelCompressionPolicy) {
	if item == nil || policy == nil {
		return
	}

	var modelExps map[string]any
	if existing, ok := item["modelExperiments"].(map[string]any); ok {
		modelExps = cloneMap(existing)
	} else {
		modelExps = make(map[string]any, 1)
	}
	var exps map[string]any
	if existingExps, ok := modelExps["experiments"].(map[string]any); ok {
		exps = cloneMap(existingExps)
	} else {
		exps = make(map[string]any, 1)
	}

	exps["CASCADE_USE_EXPERIMENT_CHECKPOINTER"] = patchCheckpointExperimentEntry(
		exps["CASCADE_USE_EXPERIMENT_CHECKPOINTER"],
		policy,
		false,
	)

	// 1B 强接管：用户显式配置自定义压缩策略时，同步把上限/阈值/输出预留等边界
	// 增量覆写到同类实验变体键（如 `CASCADE_USE_EXPERIMENT_CHECKPOINTER/claude-1m_840k`），
	// 同时保留每个变体键原本的非冲突实验字段。
	for key, existingVariant := range exps {
		if strings.HasPrefix(key, "CASCADE_USE_EXPERIMENT_CHECKPOINTER/") {
			exps[key] = patchCheckpointExperimentEntry(existingVariant, policy, true)
		}
	}

	modelExps["experiments"] = exps
	item["modelExperiments"] = modelExps
}

func patchCheckpointExperimentEntry(existing any, policy *model.ModelCompressionPolicy, limitBoundsOnly bool) map[string]any {
	existingMap, _ := existing.(map[string]any)
	rawStr, _ := existingMap["stringValue"].(string)

	var payload map[string]any
	if strings.TrimSpace(rawStr) != "" {
		var parsed map[string]any
		if err := json.Unmarshal([]byte(rawStr), &parsed); err == nil && parsed != nil {
			payload = cloneMap(parsed)
		}
	}

	if payload == nil {
		payload = checkpointPayloadMap(policy)
	} else {
		applyCheckpointBounds(payload, policy)

		if !limitBoundsOnly {
			if strings.TrimSpace(policy.CheckpointModel) != "" {
				payload["checkpoint_model"] = policy.CheckpointModel
			}
			if strings.TrimSpace(policy.Strategy) != "" {
				payload["strategy"] = policy.Strategy
			}
			if strings.TrimSpace(policy.MaxOverheadRatio) != "" {
				payload["max_overhead_ratio"] = policy.MaxOverheadRatio
			}
			applyCheckpointOptions(payload, policy)

			hasRichConfig := policy.MaxUserRequests > 0 ||
				policy.UseModelReportedTokenCount ||
				policy.SessionSummaryPromptOverride != "" ||
				(strings.TrimSpace(policy.MaxOverheadRatio) != "" && policy.MaxOverheadRatio != "0.0") ||
				policy.RetryConfig.MaxRetries > 0 ||
				policy.RetryConfig.InitialSleepDurationMs > 0

			applyIfRichOrMissing := func(key string, val any) {
				if _, exists := payload[key]; !exists || hasRichConfig {
					payload[key] = val
				}
			}
			applyIfRichOrMissing("use_last_planner_model", policy.UseLastPlannerModel)
			applyIfRichOrMissing("is_sync", policy.IsSync)
			applyIfRichOrMissing("include_last_user_message", policy.IncludeLastUserMessage)
			applyIfRichOrMissing("include_conversation_log", policy.IncludeConversationLog)
			applyIfRichOrMissing("include_running_task_snapshots", policy.IncludeRunningTaskSnapshots)
			applyIfRichOrMissing("include_subagent_snapshots", policy.IncludeSubagentSnapshots)
			applyIfRichOrMissing("include_artifact_snapshots", policy.IncludeArtifactSnapshots)

			if _, exists := payload["max_user_requests"]; !exists || policy.MaxUserRequests > 0 {
				payload["max_user_requests"] = policy.MaxUserRequests
			}
			hasRetry := policy.RetryConfig.MaxRetries > 0 ||
				policy.RetryConfig.InitialSleepDurationMs > 0 ||
				policy.RetryConfig.ExponentialMultiplier > 1 ||
				policy.RetryConfig.IncludeErrorFeedback
			if _, exists := payload["retry_config"]; !exists || hasRetry {
				payload["retry_config"] = checkpointRetryConfig(policy.RetryConfig)
			}
		}
	}

	encoded, _ := json.Marshal(payload)
	out := make(map[string]any, 1)
	if existingMap != nil {
		out = cloneMap(existingMap)
	}
	out["stringValue"] = string(encoded)
	return out
}

// responseRoot 返回报文的内容根：优先 `response` 子对象，否则根对象本身。

func applyCheckpointOptions(payload map[string]any, policy *model.ModelCompressionPolicy) {
	if strings.TrimSpace(policy.MovingWindowSize) != "" {
		payload["moving_window_size"] = policy.MovingWindowSize
	}
	if policy.UseModelReportedTokenCount {
		payload["use_model_reported_token_count"] = true
	}
	if policy.SessionSummaryPromptOverride != "" {
		payload["session_summary_prompt_override"] = policy.SessionSummaryPromptOverride
	}
}

func applyCheckpointBounds(payload map[string]any, policy *model.ModelCompressionPolicy) {
	payload["enabled"] = policy.Enabled
	payload["token_threshold"] = fmt.Sprintf("%d", policy.TokenThreshold)
	payload["max_token_limit"] = fmt.Sprintf("%d", policy.MaxTokenLimit)
	payload["max_output_tokens"] = fmt.Sprintf("%d", policy.MaxOutputTokens)
}

func checkpointRetryConfig(retry model.CustomModelCheckpointRetryConfig) map[string]any {
	return map[string]any{
		"max_retries":               retry.MaxRetries,
		"initial_sleep_duration_ms": retry.InitialSleepDurationMs,
		"exponential_multiplier":    retry.ExponentialMultiplier,
		"include_error_feedback":    retry.IncludeErrorFeedback,
	}
}
