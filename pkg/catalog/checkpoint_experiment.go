package catalog

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const checkpointExperiment = "CASCADE_USE_EXPERIMENT_CHECKPOINTER"

// checkpointPayloadMap 生成检查点配置的核心 JSON 载荷映射。
func checkpointPayloadMap(policy *model.ModelCompressionPolicy) jsonwire.Object {
	payload := jsonwire.Object{

		"checkpoint_model":               jsonwire.Scalar(policy.CheckpointModel),
		"strategy":                       jsonwire.Scalar(policy.Strategy),
		"max_overhead_ratio":             jsonwire.Scalar(policy.MaxOverheadRatio),
		"use_last_planner_model":         jsonwire.Scalar(policy.UseLastPlannerModel),
		"is_sync":                        jsonwire.Scalar(policy.IsSync),
		"max_user_requests":              jsonwire.Scalar(policy.MaxUserRequests),
		"include_last_user_message":      jsonwire.Scalar(policy.IncludeLastUserMessage),
		"include_conversation_log":       jsonwire.Scalar(policy.IncludeConversationLog),
		"include_running_task_snapshots": jsonwire.Scalar(policy.IncludeRunningTaskSnapshots),
		"include_subagent_snapshots":     jsonwire.Scalar(policy.IncludeSubagentSnapshots),
		"include_artifact_snapshots":     jsonwire.Scalar(policy.IncludeArtifactSnapshots),
		"retry_config":                   catalogJSON(checkpointRetryConfig(policy.RetryConfig)),
	}
	applyCheckpointBounds(payload, policy)
	applyCheckpointOptions(payload, policy)
	return payload
}

// checkpointExperiments 生成压缩策略的 modelExperiments 载荷。
func checkpointExperiments(policy *model.ModelCompressionPolicy) jsonwire.Object {
	entry := map[string]string{"stringValue": string(catalogJSON(checkpointPayloadMap(policy)))}
	return jsonwire.Object{"experiments": catalogJSON(jsonwire.Object{checkpointExperiment: catalogJSON(entry)})}
}

func mergeCheckpointExperiment(item jsonwire.Object, policy *model.ModelCompressionPolicy) {
	if item == nil || policy == nil {
		return
	}
	modelExps := objectOrEmpty(item["modelExperiments"])
	exps := objectOrEmpty(modelExps["experiments"])
	exps[checkpointExperiment] = patchCheckpointExperimentEntry(exps[checkpointExperiment], policy, false)
	// 同族实验只覆写边界，保留各变体原有的选项、提示词及其他实验字段。
	for key, entry := range exps {
		if strings.HasPrefix(key, checkpointExperiment+"/") {
			exps[key] = patchCheckpointExperimentEntry(entry, policy, true)
		}
	}
	modelExps["experiments"] = catalogJSON(exps)
	item["modelExperiments"] = catalogJSON(modelExps)
}

func patchCheckpointExperimentEntry(raw json.RawMessage, policy *model.ModelCompressionPolicy, limitBoundsOnly bool) json.RawMessage {
	entry := objectOrEmpty(raw)
	var payload jsonwire.Object
	if text := entry.Text("stringValue"); strings.TrimSpace(text) != "" {
		if normalized, err := jsonwire.NormalizeDocument(text); err == nil {
			payload = jsonwire.ViewObject(normalized)
		}
	}
	if payload == nil {
		payload = checkpointPayloadMap(policy)
	} else {
		applyCheckpointBounds(payload, policy)
		if !limitBoundsOnly {
			mergeCheckpointOptions(payload, policy)
		}
	}
	entry["stringValue"] = jsonwire.Scalar(string(catalogJSON(payload)))
	return catalogJSON(entry)
}

func mergeCheckpointOptions(payload jsonwire.Object, policy *model.ModelCompressionPolicy) {
	if strings.TrimSpace(policy.CheckpointModel) != "" {
		payload["checkpoint_model"] = jsonwire.Scalar(policy.CheckpointModel)
	}
	if strings.TrimSpace(policy.Strategy) != "" {
		payload["strategy"] = jsonwire.Scalar(policy.Strategy)
	}
	if strings.TrimSpace(policy.MaxOverheadRatio) != "" {
		payload["max_overhead_ratio"] = jsonwire.Scalar(policy.MaxOverheadRatio)
	}
	applyCheckpointOptions(payload, policy)
	hasRichConfig := policy.MaxUserRequests > 0 || policy.UseModelReportedTokenCount ||
		policy.SessionSummaryPromptOverride != "" || (strings.TrimSpace(policy.MaxOverheadRatio) != "" && policy.MaxOverheadRatio != "0.0") ||
		policy.RetryConfig.MaxRetries > 0 || policy.RetryConfig.InitialSleepDurationMs > 0
	defaults := checkpointPayloadMap(policy)
	for _, key := range []string{"use_last_planner_model", "is_sync", "include_last_user_message", "include_conversation_log", "include_running_task_snapshots", "include_subagent_snapshots", "include_artifact_snapshots"} {
		if _, exists := payload[key]; !exists || hasRichConfig {
			payload[key] = defaults[key]
		}
	}
	if _, exists := payload["max_user_requests"]; !exists || policy.MaxUserRequests > 0 {
		payload["max_user_requests"] = defaults["max_user_requests"]
	}
	retry := policy.RetryConfig
	hasRetry := retry.MaxRetries > 0 || retry.InitialSleepDurationMs > 0 || retry.ExponentialMultiplier > 1 || retry.IncludeErrorFeedback
	if _, exists := payload["retry_config"]; !exists || hasRetry {
		payload["retry_config"] = defaults["retry_config"]
	}
}

func applyCheckpointOptions(payload jsonwire.Object, policy *model.ModelCompressionPolicy) {
	if strings.TrimSpace(policy.MovingWindowSize) != "" {
		payload["moving_window_size"] = jsonwire.Scalar(policy.MovingWindowSize)
	}
	if policy.UseModelReportedTokenCount {
		payload["use_model_reported_token_count"] = jsonwire.Scalar(true)
	}
	if policy.SessionSummaryPromptOverride != "" {
		payload["session_summary_prompt_override"] = jsonwire.Scalar(policy.SessionSummaryPromptOverride)
	}
}

func applyCheckpointBounds(payload jsonwire.Object, policy *model.ModelCompressionPolicy) {
	payload["enabled"] = jsonwire.Scalar(policy.Enabled)
	payload["token_threshold"] = jsonwire.Scalar(fmt.Sprintf("%d", policy.TokenThreshold))
	payload["max_token_limit"] = jsonwire.Scalar(fmt.Sprintf("%d", policy.MaxTokenLimit))
	payload["max_output_tokens"] = jsonwire.Scalar(fmt.Sprintf("%d", policy.MaxOutputTokens))
}

func checkpointRetryConfig(retry model.CustomModelCheckpointRetryConfig) jsonwire.Object {
	return jsonwire.Object{
		"max_retries":               jsonwire.Scalar(retry.MaxRetries),
		"initial_sleep_duration_ms": jsonwire.Scalar(retry.InitialSleepDurationMs),
		"exponential_multiplier":    jsonwire.Scalar(retry.ExponentialMultiplier),
		"include_error_feedback":    jsonwire.Scalar(retry.IncludeErrorFeedback),
	}
}
