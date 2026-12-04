package catalog

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
)

// officialHosts 需要在注入报文里被重写为本地代理端口的官方地址。
var officialHosts = network.DefaultCloudCodeHosts()

// ShouldBypassCatalogModification 判断官方目录报文是否存在任意实质修改需求。
// 无禁用模型、无官方压缩策略、无 BYOK 注入、无顶层 error 且无需重写官方地址时返回 true，
// 允许代理直接原样透传上游字节流，避免不必要的 JSON 重序列化。
func ShouldBypassCatalogModification(rawBody string, cfg *model.AppConfig, proxyPort int) bool {
	if cfg == nil || strings.TrimSpace(rawBody) == "" {
		return false
	}
	if len(cfg.DisabledOfficialCatalogModelIDs) > 0 {
		return false
	}
	for _, assignment := range cfg.CompressionPolicyAssignments {
		if assignment.TargetType == model.CompressionTargetOfficialCatalog && model.NormalizeModelID(assignment.TargetID) != "" {
			return false
		}
	}
	if HasCustomModels(cfg) {
		return false
	}
	if strings.Contains(rawBody, `"error"`) {
		return false
	}
	if proxyPort > 0 {
		for _, host := range officialHosts {
			if strings.Contains(rawBody, host) {
				return false
			}
		}
	}
	return true
}

// BuildModifiedCatalog 生成经本地注入处理后的官方目录 JSON 报文。
//
// 处理链路：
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

	// 去掉 error 字段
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
// disabledIds)`。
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
	pruneDisabledGroupedModels(response, models, disabled)
	pruneDisabledAgentModelSorts(response, disabled)
}

func pruneDisabledGroupedModels(response, models map[string]any, disabled map[string]struct{}) {
	grouped, ok := response["groupedModels"].(map[string]any)
	if !ok || len(grouped) == 0 {
		return
	}
	activeModels := make(map[string]struct{}, len(models))
	for id := range models {
		activeModels[model.NormalizeModelID(id)] = struct{}{}
	}
	for groupKey, rawGroup := range grouped {
		groupObj, ok := rawGroup.(map[string]any)
		if !ok {
			continue
		}
		rawLevels, ok := groupObj["supportedThinkingLevels"].([]any)
		if !ok || len(rawLevels) == 0 {
			continue
		}
		kept := make([]any, 0, len(rawLevels))
		keptSuffixes := make(map[string]bool, len(rawLevels))
		for _, rawLevel := range rawLevels {
			lvObj, ok := rawLevel.(map[string]any)
			if !ok {
				continue
			}
			suffix := strings.TrimSpace(itemString(lvObj, "thinkingSuffix", "thinking_suffix"))
			if suffix == "" {
				continue
			}
			memberID := model.NormalizeModelID(groupKey + "-" + suffix)
			if _, isDisabled := disabled[memberID]; isDisabled {
				continue
			}
			if _, exists := activeModels[memberID]; !exists {
				continue
			}
			kept = append(kept, rawLevel)
			keptSuffixes[suffix] = true
		}
		if len(kept) == 0 {
			delete(grouped, groupKey)
			continue
		}
		groupObj["supportedThinkingLevels"] = kept
		if defSuffix := strings.TrimSpace(itemString(groupObj, "defaultThinkingSuffix", "default_thinking_suffix")); defSuffix != "" && !keptSuffixes[defSuffix] {
			delete(groupObj, "defaultThinkingSuffix")
			delete(groupObj, "default_thinking_suffix")
		}
		grouped[groupKey] = groupObj
	}
}

func pruneDisabledAgentModelSorts(response map[string]any, disabled map[string]struct{}) {
	sorts, ok := response["agentModelSorts"].([]any)
	if !ok || len(sorts) == 0 {
		return
	}
	for _, rawSort := range sorts {
		sortObj, ok := rawSort.(map[string]any)
		if !ok {
			continue
		}
		groups, ok := sortObj["groups"].([]any)
		if !ok {
			continue
		}
		for _, rawGroup := range groups {
			groupObj, ok := rawGroup.(map[string]any)
			if !ok {
				continue
			}
			ids := toStringList(groupObj["modelIds"])
			if len(ids) == 0 {
				continue
			}
			filtered := make([]string, 0, len(ids))
			for _, id := range ids {
				if _, isDisabled := disabled[model.NormalizeModelID(id)]; !isDisabled {
					filtered = append(filtered, id)
				}
			}
			groupObj["modelIds"] = filtered
		}
	}
}

// applyCompressionPolicies 把用户配置的压缩策略注入到对应官方模型条目。
//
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
			} else if capacity == nil && policy.MaxTokenLimit > 0 {
				cp := policy
				cp.TokenThreshold = min(max(policy.TokenThreshold, 0), policy.MaxTokenLimit)
				effective = &cp
			} else {
				continue
			}
		}

		item["compressionPolicy"] = *effective
		mergeCheckpointExperiment(item, effective)
		models[id] = item
	}
}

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
