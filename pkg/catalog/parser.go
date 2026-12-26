package catalog

import (
	"cmp"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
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
	snapshot, _ := ParseCatalog(body)
	return snapshot, nil
}

// ParseCatalogIdentityModels 包含 isInternal 与 disabled 条目，供身份注册表学习。
func ParseCatalogIdentityModels(body string) []model.OfficialCatalogModel {
	_, all := ParseCatalog(body)
	return all
}

// ParseCatalog 一次解析同时返回可见目录和完整身份，隐藏模型不进入可见列表。
func ParseCatalog(body string) (model.OfficialCatalogSnapshot, []model.OfficialCatalogModel) {
	response, entries := readCatalog(body)
	if len(entries) == 0 {
		return model.OfficialCatalogSnapshot{}, nil
	}
	snapshot, all := buildCatalogSnapshot(response, entries, nil, nil)
	if len(all) == 0 {
		all = nil
	}
	return snapshot, all
}

func readCatalog(body string) (response, entries jsonwire.Object) {
	// 统一数值、转义和键顺序，避免仅空白变化触发快照更新。
	raw, err := jsonwire.NormalizeDocument(strings.TrimSpace(body))
	if err != nil {
		return nil, nil
	}
	response = jsonwire.ViewObject(raw)
	if wrapped := response.Object("response"); wrapped != nil {
		response = wrapped
	}
	return response, response.Object("models")
}

// 可见模型与身份学习共用一次解析和排序。先收齐原始 ID，避免别名隐藏与运行时占位受遍历顺序影响。
func buildCatalogSnapshot(response, entries jsonwire.Object, excluded map[string]struct{}, occupied map[string]bool) (model.OfficialCatalogSnapshot, []model.OfficialCatalogModel) {
	order := parseAgentModelOrder(response)
	roles, hasRoles := parseOfficialModelRoles(response, order)
	tiers, groupsByModel := parseTierGroups(response["tieredModelIds"])
	ctx := catalogParseContext{
		deprecated: parseDeprecatedModelIDs(response), agentOrder: order, roleByModel: roles,
		hasRoleMetadata: hasRoles, tierGroupsByModel: groupsByModel,
	}
	hidden := make(map[string]bool)
	all := make([]model.OfficialCatalogModel, 0, len(entries))
	for rawID, raw := range entries {
		// 官方模型通常带有身份、展示、能力和额度等十余个字段。
		item := make(jsonwire.Object, 12)
		if !item.ReadView(raw) {
			continue
		}
		id := model.NormalizeModelID(rawID)
		if _, skip := excluded[id]; occupied != nil && !skip {
			if runtime := model.NormalizeModelID(item.FirstString("model", "runtimeModelId")); runtime != "" {
				occupied[runtime] = true
			}
		}
		if id == "" {
			continue
		}
		if disabled, _ := item.Bool("disabled"); disabled {
			hidden[id] = true
		}
		if internal, _ := item.Bool("isInternal", "is_internal"); internal {
			hidden[id] = true
		}
		all = append(all, parseOfficialCatalogModel(id, item, ctx))
	}
	sortModels(all)
	visible := all
	if len(hidden) > 0 {
		visible = make([]model.OfficialCatalogModel, 0, len(all))
		for _, m := range all {
			if !hidden[m.CatalogModelID] {
				visible = append(visible, m)
			}
		}
		for groupID, ids := range tiers {
			tiers[groupID] = slices.DeleteFunc(ids, func(id string) bool { return hidden[id] })
		}
	}
	defaultAgentModelID := normalizeOptional(response.FirstString("defaultAgentModelId"))
	if hidden[defaultAgentModelID] {
		defaultAgentModelID = ""
	}
	roleModelIDs := make(map[string][]string)
	replacements := maps.Clone(ctx.deprecated)
	for _, m := range visible {
		if m.ReplacementCatalogID != "" {
			replacements[m.CatalogModelID] = m.ReplacementCatalogID
		}
		for _, role := range m.Roles {
			roleModelIDs[role] = append(roleModelIDs[role], m.CatalogModelID)
		}
	}
	replacementList := make([]model.OfficialModelReplacement, 0, len(replacements))
	for oldID, newID := range replacements {
		replacementList = append(replacementList, model.OfficialModelReplacement{CatalogModelID: oldID, ReplacementCatalogID: newID})
	}
	slices.SortFunc(replacementList, func(a, b model.OfficialModelReplacement) int {
		if c := cmp.Compare(a.CatalogModelID, b.CatalogModelID); c != 0 {
			return c
		}
		return cmp.Compare(a.ReplacementCatalogID, b.ReplacementCatalogID)
	})

	return model.OfficialCatalogSnapshot{
		SchemaVersion:       model.OfficialCatalogSnapshotSchemaVersion,
		Models:              visible,
		Replacements:        replacementList,
		TierGroups:          tiers,
		DefaultAgentModelID: defaultAgentModelID,
		RoleModelIDs:        roleModelIDs,
		FetchedAt:           time.Now().UnixMilli(),
	}, all
}

func parseOfficialCatalogModel(catalogModelID string, item jsonwire.Object, ctx catalogParseContext) model.OfficialCatalogModel {
	runtimeModelID := normalizeOptional(item.FirstString("model"))
	providerModelID := item.FirstString("vertexModelId")
	canonicalModelID := item.FirstString("canonicalModelId")
	if canonicalModelID == "" {
		canonicalModelID = providerModelID
	}
	baseModelID := item.FirstString("baseModelId")
	version := item.FirstString("version")
	displayName := model.FirstNonEmptyTrimmed(item.FirstString("displayName", "label"), catalogModelID)
	catalogAPIProvider := item.FirstString("apiProvider")
	providerVendor := item.FirstString("modelProvider")

	reasoningProfile, maxTokens, contextWindow, inputTokenLimit, outputTokenLimit := parseCatalogReasoningAndLimits(item)

	// 替换关系：优先取条目内的 replacement，其次取全局 deprecated 映射
	itemReplacement := normalizeOptional(model.FirstNonEmptyTrimmed(parseReplacementValue(item["replacement"]), item.FirstString("replacementModelId")))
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
	if quotaObj, ok := item.LookupObject("quotaInfo"); ok {
		quotaInfo = &model.OfficialModelQuotaInfo{
			RemainingFraction: itemFloat(quotaObj, "remainingFraction", "remaining_fraction"),
			ResetTime:         quotaObj.FirstString("resetTime", "reset_time"),
		}
	}

	status := model.IdentityStatusUnresolved
	confidence := model.IdentityConfidenceUnknown
	if providerModelID != "" || canonicalModelID != "" {
		status = model.IdentityStatusResolved
		confidence = model.IdentityConfidenceExact
	}

	supportsReasoning := item.BoolPtr("supportsThinking", "supportsReasoning")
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
		SupportsVision:       valOr(item.BoolPtr("supportsImages", "supportsVision", "supportsImageInput"), true),
		SupportsTools:        valOr(item.BoolPtr("supportsTools"), true),
		SupportsReasoning:    valOr(supportsReasoning, false),
		IsRecommended:        valOr(item.BoolPtr("recommended"), true),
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
	return m
}

func parseCatalogReasoningAndLimits(item jsonwire.Object) (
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
	maxTokens, contextWindow, inputTokenLimit, outputTokenLimit = catalogTokenLimits(item)
	return reasoningProfile, maxTokens, contextWindow, inputTokenLimit, outputTokenLimit
}

// parseDeprecatedModelIDs 解析 `deprecatedModelIds` 得到「旧模型 → 新模型」映射。
func parseDeprecatedModelIDs(response jsonwire.Object) map[string]string {
	out := map[string]string{}
	deprecated, ok := response.LookupObject("deprecatedModelIds")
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
// 字符串、`{newModelId, replacement_catalog_model_id, catalog_model_id}` 对象。
func parseReplacementValue(value json.RawMessage) string {
	if text, ok := jsonwire.String(value); ok {
		return strings.TrimSpace(text)
	}
	return jsonwire.ViewObject(value).FirstString(
		"newModelId",
		"new_model_id",
		"replacement_catalog_model_id",
		"replacementCatalogModelId",
		"catalog_model_id",
		"catalogModelId",
	)
}

// parseTags 解析模型条目的 tags 元数据（兼容嵌套 tags 对象、扁平 tags 字符串/数组及 tagTitle/tagDescription 字段）。
func parseTags(item jsonwire.Object) *model.OfficialModelTags {
	var title, desc string
	if tagsObj, ok := item.LookupObject("tags"); ok {
		title = tagsObj.FirstString("title")
		desc = tagsObj.FirstString("description")
	} else if values := distinctStrings(parseStringValues(item["tags"])); len(values) > 0 {
		title = values[0]
		if len(values) > 1 {
			desc = strings.Join(values[1:], "; ")
		}
	}

	if title == "" {
		title = item.FirstString("tagTitle", "tag_title")
	}
	if desc == "" {
		desc = item.FirstString("tagDescription", "tag_description")
	}
	if title == "" && desc == "" {
		return nil
	}
	return &model.OfficialModelTags{Title: title, Description: desc}
}

// parseCheckpointExperimentPolicy 从 `modelExperiments.experiments.CASCADE_USE_EXPERIMENT_CHECKPOINTER`
// 提取官方模型默认检查点压缩策略（兼容字符串数字与原生数字两种 JSON 编码）。
func parseCheckpointExperimentPolicy(item jsonwire.Object) *model.ModelCompressionPolicy {
	entry := item.Object("modelExperiments").Object("experiments")[checkpointExperiment]
	cp := jsonwire.ViewObject(entry)
	text, ok := jsonwire.String(entry)
	if !ok {
		text = cp.Text("stringValue")
	}
	if strings.TrimSpace(text) != "" {
		data := []byte(text)
		cp = jsonwire.ParseObject(data)
		if cp == nil || jsonwire.CheckFloatRange(data) != nil {
			return nil
		}
	}
	if len(cp) == 0 {
		return nil
	}

	policy := model.ModelCompressionPolicy{
		Enabled:                      valOr(cp.BoolPtr("enabled"), false),
		CheckpointModel:              cp.FirstString("checkpoint_model"),
		Strategy:                     cp.FirstString("strategy"),
		MaxOverheadRatio:             parseFlexibleString(cp, "max_overhead_ratio"),
		MovingWindowSize:             parseFlexibleString(cp, "moving_window_size"),
		UseLastPlannerModel:          valOr(cp.BoolPtr("use_last_planner_model"), false),
		IsSync:                       valOr(cp.BoolPtr("is_sync"), false),
		MaxUserRequests:              valOr(parseFlexibleInt(cp, "max_user_requests"), 0),
		IncludeLastUserMessage:       valOr(cp.BoolPtr("include_last_user_message"), false),
		IncludeConversationLog:       valOr(cp.BoolPtr("include_conversation_log"), false),
		IncludeRunningTaskSnapshots:  valOr(cp.BoolPtr("include_running_task_snapshots"), false),
		IncludeSubagentSnapshots:     valOr(cp.BoolPtr("include_subagent_snapshots"), false),
		IncludeArtifactSnapshots:     valOr(cp.BoolPtr("include_artifact_snapshots"), false),
		UseModelReportedTokenCount:   valOr(cp.BoolPtr("use_model_reported_token_count"), false),
		SessionSummaryPromptOverride: cp.Text("session_summary_prompt_override"),
		TokenThreshold:               valOr(parseFlexibleInt64(cp, "token_threshold"), 0),
		MaxTokenLimit:                valOr(parseFlexibleInt64(cp, "max_token_limit"), 0),
		MaxOutputTokens:              valOr(parseFlexibleInt64(cp, "max_output_tokens"), 0),
	}

	if retryObj, ok := cp.LookupObject("retry_config"); ok {
		policy.RetryConfig = model.CustomModelCheckpointRetryConfig{
			MaxRetries:             valOr(parseFlexibleInt(retryObj, "max_retries"), 0),
			InitialSleepDurationMs: valOr(parseFlexibleInt64(retryObj, "initial_sleep_duration_ms"), 0),
			ExponentialMultiplier:  valOr(parseFlexibleInt(retryObj, "exponential_multiplier"), 0),
			IncludeErrorFeedback:   valOr(retryObj.BoolPtr("include_error_feedback"), false),
		}
	}

	if policy.MaxTokenLimit <= 0 && policy.TokenThreshold <= 0 && policy.MaxOutputTokens <= 0 && policy.Strategy == "" && !policy.Enabled {
		return nil
	}
	return &policy
}
