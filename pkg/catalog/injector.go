package catalog

import (
	"fmt"
	"slices"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
)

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
		for _, host := range network.DefaultCloudCodeHosts() {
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

	raw, err := jsonwire.NormalizeDocument(rawBody)
	if err != nil {
		return "", fmt.Errorf("解析官方目录报文失败: %w", err)
	}
	doc, err := openCatalog(raw)
	if err != nil {
		return "", fmt.Errorf("解析官方目录报文失败: %w", err)
	}
	delete(doc.root, "error")
	if cfg == nil || doc.response == nil {
		return doc.render("")
	}
	// 禁用、压缩和注入之前记录完整官方槽位，防止启停模型导致 BYOK 重分配。
	occupied := model.NormalizeModelIDSet(append([]map[string]bool{doc.runtimeIDs()}, extraOfficialOccupiedOpt...)...)
	doc.removeDisabledOfficialModels(cfg.DisabledOfficialCatalogModelIDs)
	applyCompressionPolicies(doc.models, cfg.CompressionPolicyAssignments)
	doc.injectCustomModels(cfg, false, occupied)
	return doc.render(model.LoopbackHTTPURL(proxyPort))
}

// CollectOfficialRuntimeModelIDsFromRaw 从原始官方目录中提取官方占用的运行期 ID。
func CollectOfficialRuntimeModelIDsFromRaw(rawBody string, excludedCatalogIDs ...string) map[string]bool {
	doc, err := openCatalog([]byte(strings.TrimSpace(rawBody)))
	if err != nil {
		return nil
	}
	return doc.runtimeIDs(excludedCatalogIDs...)
}

// removeDisabledOfficialModels 从目录报文中剔除用户已禁用的官方模型。
func (doc catalogDocument) removeDisabledOfficialModels(disabledIDs []string) {
	if len(disabledIDs) == 0 || doc.models == nil {
		return
	}
	disabled := make(map[string]struct{}, len(disabledIDs))
	for _, id := range disabledIDs {
		disabled[model.NormalizeModelID(id)] = struct{}{}
	}

	models := doc.models
	for id := range models {
		if _, isDisabled := disabled[model.NormalizeModelID(id)]; isDisabled {
			delete(models, id)
		}
	}
	pruneDisabledGroupedModels(doc.response, models, disabled)
	editSortGroups(doc.response, func(group jsonwire.Object) {
		ids := toStringList(group["modelIds"])
		if len(ids) == 0 {
			return
		}
		kept := slices.DeleteFunc(ids, func(id string) bool { _, skip := disabled[model.NormalizeModelID(id)]; return skip })
		group["modelIds"] = catalogJSON(kept)
	})
}

func pruneDisabledGroupedModels(response, models jsonwire.Object, disabled map[string]struct{}) {
	grouped, ok := response.LookupObject("groupedModels")
	if !ok || len(grouped) == 0 {
		return
	}
	activeModels := make(map[string]struct{}, len(models))
	for id := range models {
		activeModels[model.NormalizeModelID(id)] = struct{}{}
	}
	for groupKey, rawGroup := range grouped {
		groupObj, ok := jsonwire.AsObject(rawGroup)
		if !ok {
			continue
		}
		rawLevels := groupObj.Array("supportedThinkingLevels")
		if len(rawLevels) == 0 {
			continue
		}
		kept := rawLevels[:0]
		keptSuffixes := make(map[string]bool, len(rawLevels))
		for _, rawLevel := range rawLevels {
			lvObj, ok := jsonwire.AsObject(rawLevel)
			if !ok {
				continue
			}
			suffix := lvObj.FirstString("thinkingSuffix", "thinking_suffix")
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
		groupObj["supportedThinkingLevels"] = catalogJSON(kept)
		if defSuffix := groupObj.FirstString("defaultThinkingSuffix", "default_thinking_suffix"); defSuffix != "" && !keptSuffixes[defSuffix] {
			delete(groupObj, "defaultThinkingSuffix")
			delete(groupObj, "default_thinking_suffix")
		}
		grouped[groupKey] = catalogJSON(groupObj)
	}
	response["groupedModels"] = catalogJSON(grouped)
}

// applyCompressionPolicies 把用户配置的压缩策略注入到对应官方模型条目。
//
// 精确 ID 优先，同模型族（ModelFamilyBase）变体共享分组指派，并将有效策略写入
// `modelExperiments.experiments.CASCADE_USE_EXPERIMENT_CHECKPOINTER`。
func applyCompressionPolicies(models jsonwire.Object, assignments []model.ModelCompressionPolicyAssignment) {
	if len(assignments) == 0 {
		return
	}
	if len(models) == 0 {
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
		item, ok := jsonwire.AsObject(value)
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

		_, _, capacity, outputLimit := catalogTokenLimits(item)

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

		item["compressionPolicy"] = catalogJSON(effective)
		mergeCheckpointExperiment(item, effective)
		models[id] = catalogJSON(item)
	}
}
