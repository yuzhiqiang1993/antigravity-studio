// Package catalog — 官方目录注入改写器。
//
// 1:1 对齐 Kotlin 原版 `proxy/src/main/kotlin/com/yuzhiqiang/antigravity/proxy/server/CatalogInjector.kt`
// 的 `prepare_model_catalog_response` 最终注入报文生成链路。
package catalog

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// officialHosts 需要在注入报文里被重写为本地代理端口的官方地址。
var officialHosts = []string{
	"https://daily-cloudcode-pa.googleapis.com",
	"https://cloudcode-pa.googleapis.com",
}

// BuildModifiedCatalog 生成经本地注入处理后的官方目录 JSON 报文。
//
// 处理链路（1:1 对齐 Kotlin `getFormattedModifiedJson`）：
//  1. 剔除用户已禁用的官方模型（`config.disabledOfficialCatalogModelIds`）；
//  2. 注入官方模型压缩策略（`config.compressionPolicyAssignments`）；
//  3. 注入自定义虚拟模型与上游（`config.providerModelBindings`）；
//  4. 把官方 URL 重写为本地代理端口；
//  5. 格式化输出（2 空格缩进）。
func BuildModifiedCatalog(rawBody string, cfg *model.AppConfig, proxyPort int, extraOfficialOccupiedOpt ...map[string]bool) (string, error) {
	rawBody = strings.TrimSpace(rawBody)
	if rawBody == "" {
		return "", fmt.Errorf("原始官方目录报文为空")
	}

	var root map[string]any
	if err := json.Unmarshal([]byte(rawBody), &root); err != nil {
		return "", fmt.Errorf("解析官方目录报文失败: %w", err)
	}

	// 去掉 error 字段（1:1 对齐 Kotlin `JsonObject(parsedRoot - "error")`）
	delete(root, "error")

	if cfg == nil {
		return marshalIndent(root)
	}

	// 在剔除已禁用官方模型前提取全部官方运行期槽位，确保启停官方模型时 BYOK 槽位稳定不冲突
	officialOccupied := mergeRuntimeIDMaps(
		append([]map[string]bool{CollectOfficialRuntimeModelIDs(root)}, extraOfficialOccupiedOpt...)...,
	)

	// 1. 剔除已禁用官方模型
	removeDisabledOfficialModels(root, cfg.DisabledOfficialCatalogModelIDs)

	// 2. 注入官方模型压缩策略
	applyCompressionPolicies(root, cfg.CompressionPolicyAssignments)

	// 3. 注入自定义虚拟模型与上游（实时避让官方运行期槽位）
	InjectCustomModels(root, cfg, officialOccupied)

	// 4. 在 JSON 树上把官方 URL 重写为本地代理端口，再一次性格式化输出
	proxyTarget := fmt.Sprintf("http://127.0.0.1:%d", proxyPort)
	return marshalIndent(rewriteOfficialHosts(root, proxyTarget))
}

// rewriteOfficialHosts 递归替换字符串值与键中的官方地址，避免整份目录序列化后再解析一遍。
func rewriteOfficialHosts(v any, target string) any {
	switch node := v.(type) {
	case string:
		for _, host := range officialHosts {
			node = strings.ReplaceAll(node, host, target)
		}
		return node
	case map[string]any:
		for key, child := range node {
			newKey := rewriteOfficialHosts(key, target).(string)
			if newKey != key {
				delete(node, key)
			}
			node[newKey] = rewriteOfficialHosts(child, target)
		}
		return node
	case []any:
		for i, child := range node {
			node[i] = rewriteOfficialHosts(child, target)
		}
		return node
	default:
		return v
	}
}

// CollectOfficialRuntimeModelIDs 提取目录根对象中所有官方模型占用的运行期 ID（"model" 字段）。
func CollectOfficialRuntimeModelIDs(root map[string]any, excludedCatalogIDs ...string) map[string]bool {
	if len(root) == 0 {
		return nil
	}
	excluded := make(map[string]bool, len(excludedCatalogIDs))
	for _, id := range excludedCatalogIDs {
		if norm := model.NormalizeModelID(id); norm != "" {
			excluded[norm] = true
		}
	}

	response := responseRoot(root)
	out := make(map[string]bool)
	recordItem := func(catalogID string, item map[string]any) {
		if catalogID != "" && excluded[model.NormalizeModelID(catalogID)] {
			return
		}
		rawRuntime, _ := item["model"].(string)
		if strings.TrimSpace(rawRuntime) == "" {
			rawRuntime, _ = item["runtimeModelId"].(string)
		}
		if norm := model.NormalizeModelID(rawRuntime); norm != "" {
			out[norm] = true
		}
	}

	switch models := response["models"].(type) {
	case map[string]any:
		for rawID, rawVal := range models {
			if item, ok := rawVal.(map[string]any); ok {
				recordItem(rawID, item)
			}
		}
	case []any:
		for _, rawVal := range models {
			if item, ok := rawVal.(map[string]any); ok {
				id, _ := item["id"].(string)
				recordItem(id, item)
			}
		}
	}
	return out
}

// CollectOfficialRuntimeModelIDsFromRaw 从原始官方目录 JSON 文本提取官方占用的运行期 ID。
func CollectOfficialRuntimeModelIDsFromRaw(rawBody string, excludedCatalogIDs ...string) map[string]bool {
	rawBody = strings.TrimSpace(rawBody)
	if rawBody == "" {
		return nil
	}
	var root map[string]any
	if err := json.Unmarshal([]byte(rawBody), &root); err != nil {
		return nil
	}
	return CollectOfficialRuntimeModelIDs(root, excludedCatalogIDs...)
}

func mergeRuntimeIDMaps(sets ...map[string]bool) map[string]bool {
	out := make(map[string]bool)
	for _, s := range sets {
		for k, v := range s {
			if !v {
				continue
			}
			if norm := model.NormalizeModelID(k); norm != "" {
				out[norm] = true
			}
		}
	}
	return out
}

// removeDisabledOfficialModels 从目录报文中剔除用户已禁用的官方模型。
//
// 1:1 对齐 Kotlin `CatalogInjector.removeDisabledOfficialModels(root, disabledIds)`。
func removeDisabledOfficialModels(root map[string]any, disabledIDs []string) {
	if len(disabledIDs) == 0 {
		return
	}
	disabled := make(map[string]struct{}, len(disabledIDs))
	for _, id := range disabledIDs {
		disabled[model.NormalizeModelID(id)] = struct{}{}
	}

	response := responseRoot(root)
	models, ok := response["models"].(map[string]any)
	if !ok {
		return
	}
	for id := range models {
		if _, isDisabled := disabled[model.NormalizeModelID(id)]; isDisabled {
			delete(models, id)
		}
	}
}

// applyCompressionPolicies 把用户配置的压缩策略注入到对应官方模型条目。
//
// 1:1 对齐 Kotlin `CatalogInjector.applyOfficialCompressionPolicies(root, assignments)`：
// 精确 ID 优先，同模型族（ModelFamilyBase）变体共享分组指派，并将有效策略写入
// `modelExperiments.experiments.CASCADE_USE_EXPERIMENT_CHECKPOINTER`。
func applyCompressionPolicies(root map[string]any, assignments []model.ModelCompressionPolicyAssignment) {
	if len(assignments) == 0 {
		return
	}
	response := responseRoot(root)
	models, ok := response["models"].(map[string]any)
	if !ok {
		return
	}

	exactPolicies := make(map[string]model.ModelCompressionPolicy, len(assignments))
	familyPolicies := make(map[string]model.ModelCompressionPolicy, len(assignments))
	for _, assignment := range assignments {
		if assignment.TargetType != model.CompressionTargetOfficialCatalog {
			continue
		}
		normID := model.NormalizeModelID(assignment.TargetID)
		if normID == "" {
			continue
		}
		exactPolicies[normID] = assignment.Policy
		if family := model.ModelFamilyBase(normID); family != "" {
			familyPolicies[family] = assignment.Policy
		}
	}
	if len(exactPolicies) == 0 {
		return
	}

	for id, value := range models {
		item, ok := value.(map[string]any)
		if !ok {
			continue
		}
		normID := model.NormalizeModelID(id)
		policy, matched := exactPolicies[normID]
		if !matched {
			if family := model.ModelFamilyBase(normID); family != "" {
				policy, matched = familyPolicies[family]
			}
		}
		if !matched {
			continue
		}

		maxTokens := itemInt64(item, "maxTokens")
		contextWindow := maxOf(
			itemInt64(item, "maxContextWindow", "max_context_window", "contextWindow", "context_window"),
			maxTokens,
		)
		capacity := maxOf(
			itemInt64(item, "maxInputTokens", "max_input_tokens", "inputTokenLimit", "input_token_limit"),
			contextWindow,
			maxTokens,
		)
		outputLimit := itemInt64(item, "outputTokenLimit", "output_token_limit", "maxOutputTokens")

		effective := &policy
		if policy.Enabled {
			if resolved := model.ResolveEffectiveCompressionPolicy(&policy, capacity, outputLimit); resolved != nil {
				effective = resolved
			}
		}

		item["compressionPolicy"] = *effective
		mergeCheckpointExperiment(item, effective)
		models[id] = item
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
		payload["enabled"] = policy.Enabled
		payload["token_threshold"] = fmt.Sprintf("%d", policy.TokenThreshold)
		payload["max_token_limit"] = fmt.Sprintf("%d", policy.MaxTokenLimit)
		payload["max_output_tokens"] = fmt.Sprintf("%d", policy.MaxOutputTokens)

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
			if strings.TrimSpace(policy.MovingWindowSize) != "" {
				payload["moving_window_size"] = policy.MovingWindowSize
			}
			if policy.UseModelReportedTokenCount {
				payload["use_model_reported_token_count"] = true
			}
			if policy.SessionSummaryPromptOverride != "" {
				payload["session_summary_prompt_override"] = policy.SessionSummaryPromptOverride
			}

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
				payload["retry_config"] = map[string]any{
					"max_retries":               policy.RetryConfig.MaxRetries,
					"initial_sleep_duration_ms": policy.RetryConfig.InitialSleepDurationMs,
					"exponential_multiplier":    policy.RetryConfig.ExponentialMultiplier,
					"include_error_feedback":    policy.RetryConfig.IncludeErrorFeedback,
				}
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
func responseRoot(root map[string]any) map[string]any {
	if nested, ok := root["response"].(map[string]any); ok {
		return nested
	}
	return root
}

func marshalIndent(v any) (string, error) {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return "", err
	}
	return string(b), nil
}
