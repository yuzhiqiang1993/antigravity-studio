package catalog

import (
	"cmp"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

type catalogParseContext struct {
	deprecated        map[string]string
	agentOrder        map[string]*int64
	roleByModel       map[string][]string
	hasRoleMetadata   bool
	tierGroupsByModel map[string][]string
}

// ParseCatalogSnapshot 解析官方 fetchAvailableModels 原生响应报文。
//
//   - 兼容 `{response:{...}}` 与根级两种报文结构；
//   - 解析 `models` 字典（key 为 catalogModelId，value 为模型元数据），过滤 `disabled` 与 `isInternal` 条目；
//   - 解析 `deprecatedModelIds` 得到替换关系；
//   - 解析 `agentModelSorts` 得到 agentSortOrder；
//   - 解析 `tieredModelIds` 得到 tierGroupIds；
//   - 解析 roles 元数据，缺省时回退为 `["agent"]`；
//
// - 任何解析异常都返回空快照而非 panic。
func ParseCatalogSnapshot(body string) (model.OfficialCatalogSnapshot, error) {
	return parseCatalogSnapshot(body, false), nil
}

// ParseCatalogIdentityModels 解析官方目录中用于身份学习的完整模型条目。
//
// 与 ParseCatalogSnapshot 共用字段解析逻辑，但保留 `isInternal` 与 `disabled` 条目，
// 供上层身份注册表学习内部占位符到标准模型名/展示名的动态映射。
func ParseCatalogIdentityModels(body string) []model.OfficialCatalogModel {
	snapshot := parseCatalogSnapshot(body, true)
	if len(snapshot.Models) == 0 {
		return nil
	}
	return snapshot.Models
}

func parseCatalogSnapshot(body string, includeHidden bool) model.OfficialCatalogSnapshot {
	_, response, modelsObject, ok := extractCatalogRootAndResponse(body)
	if !ok {
		return model.OfficialCatalogSnapshot{}
	}
	return buildCatalogSnapshotFromObjects(response, modelsObject, includeHidden)
}

func parseCatalogBundle(body string, excludedModelIDs ...string) (model.OfficialCatalogSnapshot, []model.OfficialCatalogModel, map[string]bool) {
	root, response, modelsObject, ok := extractCatalogRootAndResponse(body)
	if !ok {
		return model.OfficialCatalogSnapshot{}, nil, nil
	}
	visible := buildCatalogSnapshotFromObjects(response, modelsObject, false)
	full := buildCatalogSnapshotFromObjects(response, modelsObject, true)
	runtimeIDs := CollectOfficialRuntimeModelIDs(root, excludedModelIDs...)
	return visible, full.Models, runtimeIDs
}

func buildCatalogSnapshotFromObjects(response, modelsObject map[string]any, includeHidden bool) model.OfficialCatalogSnapshot {

	var hiddenIDs map[string]bool
	if !includeHidden {
		hiddenIDs = collectHiddenCatalogModelIDs(modelsObject)
	}

	deprecated := parseDeprecatedModelIDs(response)
	agentOrder := parseAgentModelOrder(response)
	for id := range hiddenIDs {
		delete(agentOrder, id)
	}
	roleByModel, hasRoleMetadata := parseOfficialModelRoles(response, agentOrder)
	tierGroups, tierGroupsByModel := parseTierGroups(response["tieredModelIds"])
	for groupID, ids := range tierGroups {
		available := make([]string, 0, len(ids))
		for _, id := range ids {
			if !hiddenIDs[id] {
				available = append(available, id)
			}
		}
		tierGroups[groupID] = available
	}
	defaultAgentModelID := normalizeOptional(model.FirstTrimmedMapString(response, "defaultAgentModelId"))
	if hiddenIDs[defaultAgentModelID] {
		defaultAgentModelID = ""
	}

	replacements := maps.Clone(deprecated)

	ctx := catalogParseContext{
		deprecated:        deprecated,
		agentOrder:        agentOrder,
		roleByModel:       roleByModel,
		hasRoleMetadata:   hasRoleMetadata,
		tierGroupsByModel: tierGroupsByModel,
	}

	models := make([]model.OfficialCatalogModel, 0, len(modelsObject))
	for rawID, rawValue := range modelsObject {
		item, ok := rawValue.(map[string]any)
		if !ok {
			continue
		}

		catalogModelID := model.NormalizeModelID(rawID)
		if catalogModelID == "" || hiddenIDs[catalogModelID] {
			continue
		}

		parsed, replacementID := parseOfficialCatalogModel(catalogModelID, item, ctx)
		if replacementID != "" {
			replacements[catalogModelID] = replacementID
		}
		models = append(models, parsed)
	}

	sortModels(models)

	roleModelIDs := make(map[string][]string)
	for _, m := range models {
		for _, role := range m.Roles {
			roleModelIDs[role] = append(roleModelIDs[role], m.CatalogModelID)
		}
	}

	replacementList := make([]model.OfficialModelReplacement, 0, len(replacements))
	for oldID, newID := range replacements {
		replacementList = append(replacementList, model.OfficialModelReplacement{
			CatalogModelID:       oldID,
			ReplacementCatalogID: newID,
		})
	}
	slices.SortFunc(replacementList, func(a, b model.OfficialModelReplacement) int {
		if c := cmp.Compare(a.CatalogModelID, b.CatalogModelID); c != 0 {
			return c
		}
		return cmp.Compare(a.ReplacementCatalogID, b.ReplacementCatalogID)
	})

	return model.OfficialCatalogSnapshot{
		SchemaVersion:       model.OfficialCatalogSnapshotSchemaVersion,
		Models:              models,
		Replacements:        replacementList,
		TierGroups:          tierGroups,
		DefaultAgentModelID: defaultAgentModelID,
		RoleModelIDs:        roleModelIDs,
		FetchedAt:           time.Now().UnixMilli(),
	}
}

func extractCatalogRootAndResponse(body string) (map[string]any, map[string]any, map[string]any, bool) {
	body = strings.TrimSpace(body)
	if body == "" {
		return nil, nil, nil, false
	}

	var root map[string]any
	if err := json.Unmarshal([]byte(body), &root); err != nil {
		return nil, nil, nil, false
	}

	// 兼容 `{response:{...}}` 包装
	response := root
	if nested, ok := root["response"].(map[string]any); ok {
		response = nested
	}

	modelsObject, ok := response["models"].(map[string]any)
	if !ok || len(modelsObject) == 0 {
		return nil, nil, nil, false
	}
	return root, response, modelsObject, true
}

func collectHiddenCatalogModelIDs(modelsObject map[string]any) map[string]bool {
	hiddenIDs := make(map[string]bool)
	for rawID, rawValue := range modelsObject {
		item, ok := rawValue.(map[string]any)
		if !ok {
			continue
		}
		if valOr(itemBool(item, "disabled"), false) || valOr(itemBool(item, "isInternal", "is_internal"), false) {
			if norm := model.NormalizeModelID(rawID); norm != "" {
				hiddenIDs[norm] = true
			}
		}
	}
	return hiddenIDs
}

func parseOfficialCatalogModel(catalogModelID string, item map[string]any, ctx catalogParseContext) (model.OfficialCatalogModel, string) {
	runtimeModelID := normalizeOptional(model.FirstTrimmedMapString(item, "model"))
	providerModelID := model.FirstTrimmedMapString(item, "vertexModelId")
	canonicalModelID := model.FirstTrimmedMapString(item, "canonicalModelId")
	if canonicalModelID == "" {
		canonicalModelID = providerModelID
	}
	baseModelID := model.FirstTrimmedMapString(item, "baseModelId")
	version := model.FirstTrimmedMapString(item, "version")
	displayName := model.FirstNonEmptyTrimmed(model.FirstTrimmedMapString(item, "displayName"), model.FirstTrimmedMapString(item, "label"), catalogModelID)
	catalogAPIProvider := model.FirstTrimmedMapString(item, "apiProvider")
	providerVendor := model.FirstTrimmedMapString(item, "modelProvider")

	reasoningProfile, maxTokens, contextWindow, inputTokenLimit, outputTokenLimit := parseCatalogReasoningAndLimits(item)

	// 替换关系：优先取条目内的 replacement，其次取全局 deprecated 映射
	itemReplacement := normalizeOptional(model.FirstNonEmptyTrimmed(parseReplacementValue(item["replacement"]), model.FirstTrimmedMapString(item, "replacementModelId")))
	replacementCatalogModelID := itemReplacement
	if replacementCatalogModelID == "" {
		if v, ok := ctx.deprecated[catalogModelID]; ok {
			replacementCatalogModelID = v
		}
	}

	// roles：全局 role 映射 + 条目直声明的 roles，去重；若全局有 role 元数据但本模型无角色则留空
	directRoles := parseStringValues(item["roles"])
	roles := distinctStrings(append(append([]string{}, ctx.roleByModel[catalogModelID]...), directRoles...))
	if len(roles) == 0 && !ctx.hasRoleMetadata {
		roles = []string{"agent"}
	}

	var quotaInfo *model.OfficialModelQuotaInfo
	if quotaObj, ok := item["quotaInfo"].(map[string]any); ok {
		quotaInfo = &model.OfficialModelQuotaInfo{
			RemainingFraction: itemFloat(quotaObj, "remainingFraction", "remaining_fraction"),
			ResetTime:         model.FirstTrimmedMapString(quotaObj, "resetTime", "reset_time"),
		}
	}

	status := model.IdentityStatusUnresolved
	confidence := model.IdentityConfidenceUnknown
	if providerModelID != "" || canonicalModelID != "" {
		status = model.IdentityStatusResolved
		confidence = model.IdentityConfidenceExact
	}

	supportsReasoning := itemBool(item, "supportsThinking", "supportsReasoning")
	if supportsReasoning == nil {
		v := reasoningProfile != nil
		supportsReasoning = &v
	}

	m := model.OfficialCatalogModel{
		CatalogModelID:       catalogModelID,
		RuntimeModelID:       runtimeModelID,
		ProviderModelID:      providerModelID,
		CanonicalModelID:     canonicalModelID,
		BaseModelID:          baseModelID,
		Version:              version,
		DisplayName:          displayName,
		CatalogAPIProvider:   catalogAPIProvider,
		ProviderVendor:       providerVendor,
		ReasoningProfile:     reasoningProfile,
		ContextWindow:        contextWindow,
		MaxTokens:            maxTokens,
		InputTokenLimit:      inputTokenLimit,
		OutputTokenLimit:     outputTokenLimit,
		SupportsVision:       valOr(itemBool(item, "supportsImages", "supportsVision", "supportsImageInput"), true),
		SupportsTools:        valOr(itemBool(item, "supportsTools"), true),
		SupportsReasoning:    valOr(supportsReasoning, false),
		IsRecommended:        valOr(itemBool(item, "recommended"), true),
		IsDeprecated:         replacementCatalogModelID != "",
		ReplacementCatalogID: replacementCatalogModelID,
		AgentSortOrder:       ctx.agentOrder[catalogModelID],
		Roles:                roles,
		TierGroupIDs:         distinctStrings(ctx.tierGroupsByModel[catalogModelID]),
		QuotaInfo:            quotaInfo,
		Tags:                 parseTags(item),
		CompressionPolicy:    parseCheckpointExperimentPolicy(item),
		RawExtra:             item,
	}
	m.IdentityResolution = model.ModelIdentityResolution{
		Status:     status,
		Source:     model.IdentitySourceOfficialProviderModel,
		Confidence: confidence,
	}
	return m, replacementCatalogModelID
}

func parseCatalogReasoningAndLimits(item map[string]any) (
	reasoningProfile *model.ReasoningProfile,
	maxTokens, contextWindow, inputTokenLimit, outputTokenLimit *int64,
) {
	thinkingBudget := itemInt(item, "thinkingBudget")
	minThinkingBudget := itemInt(item, "minThinkingBudget")
	reasoningLevel := itemReasoningLevel(item, "thinkingLevel", "reasoningLevel")
	if thinkingBudget != nil || minThinkingBudget != nil || reasoningLevel != nil {
		reasoningProfile = &model.ReasoningProfile{
			Level:           reasoningLevel,
			BudgetTokens:    thinkingBudget,
			MinBudgetTokens: minThinkingBudget,
			Source:          string(model.IdentitySourceOfficialProviderModel),
		}
	}
	maxTokens = itemInt64(item, "maxTokens")
	contextWindow = maxOf(
		itemInt64(item, "maxContextWindow", "max_context_window", "contextWindow", "context_window"),
		maxTokens,
	)
	inputTokenLimit = maxOf(
		itemInt64(item, "maxInputTokens", "max_input_tokens", "inputTokenLimit", "input_token_limit"),
		contextWindow,
		maxTokens,
	)
	outputTokenLimit = itemInt64(item, "outputTokenLimit", "output_token_limit", "maxOutputTokens")
	return reasoningProfile, maxTokens, contextWindow, inputTokenLimit, outputTokenLimit
}

// parseDeprecatedModelIDs 解析 `deprecatedModelIds` 得到「旧模型 → 新模型」映射。
func parseDeprecatedModelIDs(response map[string]any) map[string]string {
	out := map[string]string{}
	deprecated, ok := response["deprecatedModelIds"].(map[string]any)
	if !ok {
		return out
	}
	for oldID, value := range deprecated {
		replacement := parseReplacementValue(value)
		normOld := model.NormalizeModelID(oldID)
		normNew := model.NormalizeModelID(replacement)
		if normOld == "" || normNew == "" {
			continue
		}
		out[normOld] = normNew
	}
	return out
}

// parseReplacementValue 解析多种形态的 replacement 值：
// 字符串、`{catalog_model_id, replacement_catalog_model_id}` 对象。
func parseReplacementValue(value any) string {
	switch v := value.(type) {
	case string:
		return strings.TrimSpace(v)
	case map[string]any:
		return model.FirstNonEmptyTrimmed(
			model.FirstTrimmedMapString(v, "replacement_catalog_model_id"),
			model.FirstTrimmedMapString(v, "replacementCatalogModelId"),
			model.FirstTrimmedMapString(v, "catalog_model_id"),
			model.FirstTrimmedMapString(v, "catalogModelId"),
		)
	default:
		return ""
	}
}

// parseTags 解析模型条目的 tags 元数据（兼容嵌套 tags 对象、扁平 tags 字符串/数组及 tagTitle/tagDescription 字段）。
func parseTags(item map[string]any) *model.OfficialModelTags {
	var title, desc string
	if tagsObj, ok := item["tags"].(map[string]any); ok {
		title = model.FirstTrimmedMapString(tagsObj, "title")
		desc = model.FirstTrimmedMapString(tagsObj, "description")
	} else if values := distinctStrings(parseStringValues(item["tags"])); len(values) > 0 {
		title = values[0]
		if len(values) > 1 {
			desc = strings.Join(values[1:], "; ")
		}
	}

	if title == "" {
		title = model.FirstTrimmedMapString(item, "tagTitle", "tag_title")
	}
	if desc == "" {
		desc = model.FirstTrimmedMapString(item, "tagDescription", "tag_description")
	}
	if title == "" && desc == "" {
		return nil
	}
	return &model.OfficialModelTags{Title: title, Description: desc}
}

// parseCheckpointExperimentPolicy 从 `modelExperiments.experiments.CASCADE_USE_EXPERIMENT_CHECKPOINTER`
// 提取官方模型默认检查点压缩策略（兼容字符串数字与原生数字两种 JSON 编码）。
func parseCheckpointExperimentPolicy(item map[string]any) *model.ModelCompressionPolicy {
	modelExps, ok := item["modelExperiments"].(map[string]any)
	if !ok {
		return nil
	}
	exps, ok := modelExps["experiments"].(map[string]any)
	if !ok {
		return nil
	}

	var cp map[string]any
	var rawJSON string
	switch entry := exps["CASCADE_USE_EXPERIMENT_CHECKPOINTER"].(type) {
	case map[string]any:
		if rawStr, ok := entry["stringValue"].(string); ok && strings.TrimSpace(rawStr) != "" {
			rawJSON = rawStr
		} else {
			cp = entry
		}
	case string:
		if strings.TrimSpace(entry) == "" {
			return nil
		}
		rawJSON = entry
	default:
		return nil
	}
	if rawJSON != "" {
		if err := json.Unmarshal([]byte(rawJSON), &cp); err != nil {
			return nil
		}
	}
	if len(cp) == 0 {
		return nil
	}

	policy := model.ModelCompressionPolicy{
		Enabled:                      valOr(itemBool(cp, "enabled"), false),
		CheckpointModel:              model.FirstTrimmedMapString(cp, "checkpoint_model"),
		Strategy:                     model.FirstTrimmedMapString(cp, "strategy"),
		MaxOverheadRatio:             parseFlexibleString(cp, "max_overhead_ratio"),
		MovingWindowSize:             parseFlexibleString(cp, "moving_window_size"),
		UseLastPlannerModel:          valOr(itemBool(cp, "use_last_planner_model"), false),
		IsSync:                       valOr(itemBool(cp, "is_sync"), false),
		MaxUserRequests:              valOr(parseFlexibleInt(cp, "max_user_requests"), 0),
		IncludeLastUserMessage:       valOr(itemBool(cp, "include_last_user_message"), false),
		IncludeConversationLog:       valOr(itemBool(cp, "include_conversation_log"), false),
		IncludeRunningTaskSnapshots:  valOr(itemBool(cp, "include_running_task_snapshots"), false),
		IncludeSubagentSnapshots:     valOr(itemBool(cp, "include_subagent_snapshots"), false),
		IncludeArtifactSnapshots:     valOr(itemBool(cp, "include_artifact_snapshots"), false),
		UseModelReportedTokenCount:   valOr(itemBool(cp, "use_model_reported_token_count"), false),
		SessionSummaryPromptOverride: rawStringField(cp, "session_summary_prompt_override"),
		TokenThreshold:               valOr(parseFlexibleInt64(cp, "token_threshold"), 0),
		MaxTokenLimit:                valOr(parseFlexibleInt64(cp, "max_token_limit"), 0),
		MaxOutputTokens:              valOr(parseFlexibleInt64(cp, "max_output_tokens"), 0),
	}

	if retryObj, ok := cp["retry_config"].(map[string]any); ok {
		policy.RetryConfig = model.CustomModelCheckpointRetryConfig{
			MaxRetries:             valOr(parseFlexibleInt(retryObj, "max_retries"), 0),
			InitialSleepDurationMs: valOr(parseFlexibleInt64(retryObj, "initial_sleep_duration_ms"), 0),
			ExponentialMultiplier:  valOr(parseFlexibleInt(retryObj, "exponential_multiplier"), 0),
			IncludeErrorFeedback:   valOr(itemBool(retryObj, "include_error_feedback"), false),
		}
	}

	if policy.MaxTokenLimit <= 0 && policy.TokenThreshold <= 0 && policy.MaxOutputTokens <= 0 && policy.Strategy == "" && !policy.Enabled {
		return nil
	}
	return &policy
}
