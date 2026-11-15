// Package catalog — 官方模型目录解析器。
//
// 1:1 对齐 Kotlin 原版 `OfficialCatalogProbe.parseOfficialCatalogSnapshot` 的字段映射与容错规则。
package catalog

import (
	"cmp"
	"encoding/json"
	"slices"
	"sort"
	"strconv"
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
// 1:1 对齐 Kotlin `parseOfficialCatalogSnapshot(body)`：
//   - 兼容 `{response:{...}}` 与根级两种报文结构；
//   - 解析 `models` 字典（key 为 catalogModelId，value 为模型元数据），过滤 `disabled` 与 `isInternal` 条目；
//   - 解析 `deprecatedModelIds` 得到替换关系；
//   - 解析 `agentModelSorts` 得到 agentSortOrder；
//   - 解析 `tieredModelIds` 得到 tierGroupIds；
//   - 解析 roles 元数据，缺省时回退为 `["agent"]`；
//   - 任何解析异常都返回空快照而非 panic（对齐 Kotlin 的 try/catch 兜底）。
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
	response, modelsObject, ok := extractCatalogResponse(body)
	if !ok {
		return model.OfficialCatalogSnapshot{}
	}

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
	defaultAgentModelID := normalizeOptional(itemString(response, "defaultAgentModelId"))
	if hiddenIDs[defaultAgentModelID] {
		defaultAgentModelID = ""
	}

	replacements := make(map[string]string, len(deprecated))
	for k, v := range deprecated {
		replacements[k] = v
	}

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

func extractCatalogResponse(body string) (map[string]any, map[string]any, bool) {
	body = strings.TrimSpace(body)
	if body == "" {
		return nil, nil, false
	}

	var root map[string]any
	if err := json.Unmarshal([]byte(body), &root); err != nil {
		return nil, nil, false
	}

	// 兼容 `{response:{...}}` 包装
	response := root
	if nested, ok := root["response"].(map[string]any); ok {
		response = nested
	}

	modelsObject, ok := response["models"].(map[string]any)
	if !ok || len(modelsObject) == 0 {
		return nil, nil, false
	}
	return response, modelsObject, true
}

func collectHiddenCatalogModelIDs(modelsObject map[string]any) map[string]bool {
	hiddenIDs := make(map[string]bool)
	for rawID, rawValue := range modelsObject {
		item, ok := rawValue.(map[string]any)
		if !ok {
			continue
		}
		if boolOr(itemBool(item, "disabled"), false) || boolOr(itemBool(item, "isInternal", "is_internal"), false) {
			if norm := model.NormalizeModelID(rawID); norm != "" {
				hiddenIDs[norm] = true
			}
		}
	}
	return hiddenIDs
}

func parseOfficialCatalogModel(catalogModelID string, item map[string]any, ctx catalogParseContext) (model.OfficialCatalogModel, string) {
	runtimeModelID := normalizeOptional(itemString(item, "model"))
	providerModelID := itemString(item, "vertexModelId")
	canonicalModelID := itemString(item, "canonicalModelId")
	if canonicalModelID == "" {
		canonicalModelID = providerModelID
	}
	baseModelID := itemString(item, "baseModelId")
	version := itemString(item, "version")
	displayName := firstNonEmpty(itemString(item, "displayName"), itemString(item, "label"), catalogModelID)
	catalogAPIProvider := itemString(item, "apiProvider")
	providerVendor := itemString(item, "modelProvider")

	thinkingBudget := itemInt(item, "thinkingBudget")
	minThinkingBudget := itemInt(item, "minThinkingBudget")
	reasoningLevel := itemReasoningLevel(item, "thinkingLevel", "reasoningLevel")

	var reasoningProfile *model.ReasoningProfile
	if thinkingBudget != nil || minThinkingBudget != nil || reasoningLevel != nil {
		reasoningProfile = &model.ReasoningProfile{
			Level:           reasoningLevel,
			BudgetTokens:    thinkingBudget,
			MinBudgetTokens: minThinkingBudget,
			Source:          string(model.IdentitySourceOfficialProviderModel),
		}
	}

	maxTokens := itemInt64(item, "maxTokens")
	contextWindow := maxOf(
		itemInt64(item, "maxContextWindow", "max_context_window", "contextWindow", "context_window"),
		maxTokens,
	)
	inputTokenLimit := maxOf(
		itemInt64(item, "maxInputTokens", "max_input_tokens", "inputTokenLimit", "input_token_limit"),
		contextWindow,
		maxTokens,
	)
	outputTokenLimit := itemInt64(item, "outputTokenLimit", "output_token_limit", "maxOutputTokens")

	// 替换关系：优先取条目内的 replacement，其次取全局 deprecated 映射
	itemReplacement := normalizeOptional(firstNonEmpty(parseReplacementValue(item["replacement"]), itemString(item, "replacementModelId")))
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
			ResetTime:         itemString(quotaObj, "resetTime", "reset_time"),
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
		SupportsVision:       boolOr(itemBool(item, "supportsImages", "supportsVision", "supportsImageInput"), true),
		SupportsTools:        boolOr(itemBool(item, "supportsTools"), true),
		SupportsReasoning:    boolOr(supportsReasoning, false),
		IsRecommended:        boolOr(itemBool(item, "recommended"), true),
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
		return firstNonEmpty(
			itemString(v, "replacement_catalog_model_id"),
			itemString(v, "replacementCatalogModelId"),
			itemString(v, "catalog_model_id"),
			itemString(v, "catalogModelId"),
		)
	default:
		return ""
	}
}

// parseAgentModelOrder 解析 `agentModelSorts[].groups[].modelIds[]` 得到模型排序权重。
//
// 1:1 对齐 Kotlin `parseAgentModelOrder(response)`。
func parseAgentModelOrder(response map[string]any) map[string]*int64 {
	out := map[string]*int64{}
	sorts, ok := response["agentModelSorts"].([]any)
	if !ok {
		return out
	}

	order := int64(0)
	for _, sortEntry := range sorts {
		sortObj, ok := sortEntry.(map[string]any)
		if !ok {
			continue
		}
		groups, ok := sortObj["groups"].([]any)
		if !ok {
			continue
		}
		for _, groupEntry := range groups {
			groupObj, ok := groupEntry.(map[string]any)
			if !ok {
				continue
			}
			for _, id := range parseStringValues(groupObj["modelIds"]) {
				norm := model.NormalizeModelID(id)
				if norm == "" {
					continue
				}
				if _, exists := out[norm]; !exists {
					v := order
					out[norm] = &v
					order++
				}
			}
		}
	}
	return out
}

// parseOfficialModelRoles 解析官方模型角色元数据：
// 1:1 对齐 CMP `OfficialCatalogProbe.parseOfficialModelRoles(response, agentSortOrder)`。
// 涵盖：agentModelSorts、defaultAgentModelId、专用角色字段（commandModelIds、tabModelIds、
// imageGenerationModelIds、mqueryModelIds、webSearchModelIds、commitMessageModelIds、
// audioTranscriptionModelIds）以及 clientModelRoles。
//
// 返回 (模型 → 角色列表, 是否存在 role 元数据)。
func parseOfficialModelRoles(response map[string]any, agentOrder map[string]*int64) (map[string][]string, bool) {
	rolesByModel := make(map[string]map[string]struct{})

	roleFields := []struct {
		field string
		role  string
	}{
		{"commandModelIds", "command"},
		{"tabModelIds", "tab"},
		{"imageGenerationModelIds", "image_generation"},
		{"mqueryModelIds", "mquery"},
		{"webSearchModelIds", "web_search"},
		{"commitMessageModelIds", "commit_message"},
		{"audioTranscriptionModelIds", "audio_transcription"},
	}

	_, hasAgentSorts := response["agentModelSorts"]
	_, hasDefaultAgent := response["defaultAgentModelId"]
	_, hasClientRoles := response["clientModelRoles"]
	hasAnyRoleField := false
	for _, rf := range roleFields {
		if _, ok := response[rf.field]; ok {
			hasAnyRoleField = true
			break
		}
	}

	hasMetadata := len(agentOrder) > 0 || hasAgentSorts || hasDefaultAgent || hasClientRoles || hasAnyRoleField

	add := func(role string, modelIDs []string) {
		for _, rawID := range modelIDs {
			norm := model.NormalizeModelID(rawID)
			if norm != "" {
				hasMetadata = true
				if rolesByModel[norm] == nil {
					rolesByModel[norm] = make(map[string]struct{})
				}
				rolesByModel[norm][role] = struct{}{}
			}
		}
	}

	// 1. agentModelSorts 中的所有模型标记为 "agent"
	agentIDs := make([]string, 0, len(agentOrder))
	for id := range agentOrder {
		agentIDs = append(agentIDs, id)
	}
	add("agent", agentIDs)

	// 2. defaultAgentModelId 标记为 "agent"
	if defAgent := itemString(response, "defaultAgentModelId"); defAgent != "" {
		add("agent", []string{defAgent})
	}

	// 3. 常见专用模型角色字段
	for _, rf := range roleFields {
		add(rf.role, parseStringValues(response[rf.field]))
	}

	// 4. clientModelRoles (支持 map 或 array)
	if clientRoles, ok := response["clientModelRoles"].(map[string]any); ok {
		for role, ids := range clientRoles {
			add(strings.ToLower(role), parseStringValues(ids))
		}
	} else if clientRolesArr, ok := response["clientModelRoles"].([]any); ok {
		for _, elem := range clientRolesArr {
			if roleObj, ok := elem.(map[string]any); ok {
				role := strings.ToLower(firstNonEmpty(
					itemString(roleObj, "role"),
					itemString(roleObj, "name"),
					itemString(roleObj, "id"),
				))
				if role != "" {
					var rawList any
					if v, ok := roleObj["modelIds"]; ok {
						rawList = v
					} else if v, ok := roleObj["models"]; ok {
						rawList = v
					} else if v, ok := roleObj["ids"]; ok {
						rawList = v
					}
					add(role, parseStringValues(rawList))
				}
			}
		}
	}

	// 5. 兼容历史 roleModelIds 与 roles 字典
	if roleObj, ok := response["roleModelIds"].(map[string]any); ok {
		for role, idsValue := range roleObj {
			add(strings.ToLower(role), parseStringValues(idsValue))
		}
	}
	if roleObj, ok := response["roles"].(map[string]any); ok {
		for role, idsValue := range roleObj {
			add(strings.ToLower(role), parseStringValues(idsValue))
		}
	}

	out := make(map[string][]string, len(rolesByModel))
	for id, rolesMap := range rolesByModel {
		rolesList := make([]string, 0, len(rolesMap))
		for r := range rolesMap {
			rolesList = append(rolesList, r)
		}
		sort.Strings(rolesList)
		out[id] = rolesList
	}

	return out, hasMetadata
}

// parseTierGroups 解析 `tieredModelIds` 得到 (分组 → 模型列表) 与 (模型 → 分组列表)。
func parseTierGroups(value any) (map[string][]string, map[string][]string) {
	byGroup := map[string][]string{}
	byModel := map[string][]string{}

	root, ok := value.(map[string]any)
	if !ok {
		return byGroup, byModel
	}

	for groupID, idsValue := range root {
		ids := parseStringValues(idsValue)
		normalized := make([]string, 0, len(ids))
		for _, id := range ids {
			norm := model.NormalizeModelID(id)
			if norm == "" {
				continue
			}
			normalized = append(normalized, norm)
			byModel[norm] = append(byModel[norm], groupID)
		}
		byGroup[groupID] = normalized
	}

	return byGroup, byModel
}

// parseTags 解析模型条目的 tags 元数据（兼容嵌套 tags 对象、扁平 tags 字符串/数组及 tagTitle/tagDescription 字段）。
func parseTags(item map[string]any) *model.OfficialModelTags {
	var title, desc string
	if tagsObj, ok := item["tags"].(map[string]any); ok {
		title = itemString(tagsObj, "title")
		desc = itemString(tagsObj, "description")
	} else if values := distinctStrings(parseStringValues(item["tags"])); len(values) > 0 {
		title = values[0]
		if len(values) > 1 {
			desc = strings.Join(values[1:], "; ")
		}
	}

	if title == "" {
		title = itemString(item, "tagTitle", "tag_title")
	}
	if desc == "" {
		desc = itemString(item, "tagDescription", "tag_description")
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
	switch entry := exps["CASCADE_USE_EXPERIMENT_CHECKPOINTER"].(type) {
	case map[string]any:
		if rawStr, ok := entry["stringValue"].(string); ok && strings.TrimSpace(rawStr) != "" {
			if err := json.Unmarshal([]byte(rawStr), &cp); err != nil {
				return nil
			}
		} else {
			cp = entry
		}
	case string:
		if strings.TrimSpace(entry) == "" {
			return nil
		}
		if err := json.Unmarshal([]byte(entry), &cp); err != nil {
			return nil
		}
	default:
		return nil
	}
	if len(cp) == 0 {
		return nil
	}

	policy := model.ModelCompressionPolicy{
		Enabled:                      boolOr(itemBool(cp, "enabled"), false),
		CheckpointModel:              itemString(cp, "checkpoint_model"),
		Strategy:                     itemString(cp, "strategy"),
		MaxOverheadRatio:             parseFlexibleString(cp, "max_overhead_ratio"),
		MovingWindowSize:             parseFlexibleString(cp, "moving_window_size"),
		UseLastPlannerModel:          boolOr(itemBool(cp, "use_last_planner_model"), false),
		IsSync:                       boolOr(itemBool(cp, "is_sync"), false),
		MaxUserRequests:              intOr(parseFlexibleInt(cp, "max_user_requests"), 0),
		IncludeLastUserMessage:       boolOr(itemBool(cp, "include_last_user_message"), false),
		IncludeConversationLog:       boolOr(itemBool(cp, "include_conversation_log"), false),
		IncludeRunningTaskSnapshots:  boolOr(itemBool(cp, "include_running_task_snapshots"), false),
		IncludeSubagentSnapshots:     boolOr(itemBool(cp, "include_subagent_snapshots"), false),
		IncludeArtifactSnapshots:     boolOr(itemBool(cp, "include_artifact_snapshots"), false),
		UseModelReportedTokenCount:   boolOr(itemBool(cp, "use_model_reported_token_count"), false),
		SessionSummaryPromptOverride: rawStringField(cp, "session_summary_prompt_override"),
		TokenThreshold:               int64Or(parseFlexibleInt64(cp, "token_threshold"), 0),
		MaxTokenLimit:                int64Or(parseFlexibleInt64(cp, "max_token_limit"), 0),
		MaxOutputTokens:              int64Or(parseFlexibleInt64(cp, "max_output_tokens"), 0),
	}

	if retryObj, ok := cp["retry_config"].(map[string]any); ok {
		policy.RetryConfig = model.CustomModelCheckpointRetryConfig{
			MaxRetries:             intOr(parseFlexibleInt(retryObj, "max_retries"), 0),
			InitialSleepDurationMs: int64Or(parseFlexibleInt64(retryObj, "initial_sleep_duration_ms"), 0),
			ExponentialMultiplier:  intOr(parseFlexibleInt(retryObj, "exponential_multiplier"), 0),
			IncludeErrorFeedback:   boolOr(itemBool(retryObj, "include_error_feedback"), false),
		}
	}

	if policy.MaxTokenLimit <= 0 && policy.TokenThreshold <= 0 && policy.MaxOutputTokens <= 0 && policy.Strategy == "" && !policy.Enabled {
		return nil
	}
	return &policy
}

func parseFlexibleInt(obj map[string]any, keys ...string) *int {
	if v := parseFlexibleInt64(obj, keys...); v != nil {
		iv := int(*v)
		return &iv
	}
	return nil
}

func parseFlexibleInt64(obj map[string]any, keys ...string) *int64 {
	if v := itemInt64(obj, keys...); v != nil {
		return v
	}
	for _, k := range keys {
		if s, ok := obj[k].(string); ok {
			trimmed := strings.TrimSpace(s)
			if trimmed == "" {
				continue
			}
			if parsed, err := strconv.ParseInt(trimmed, 10, 64); err == nil {
				return &parsed
			}
		}
	}
	return nil
}

func parseFlexibleString(obj map[string]any, keys ...string) string {
	for _, k := range keys {
		switch v := obj[k].(type) {
		case string:
			if s := strings.TrimSpace(v); s != "" {
				return s
			}
		case float64:
			return strconv.FormatFloat(v, 'f', -1, 64)
		case int64:
			return strconv.FormatInt(v, 10)
		case int:
			return strconv.Itoa(v)
		case json.Number:
			if s := strings.TrimSpace(v.String()); s != "" {
				return s
			}
		}
	}
	return ""
}

func rawStringField(obj map[string]any, key string) string {
	if s, ok := obj[key].(string); ok {
		return s
	}
	return ""
}

func intOr(v *int, fallback int) int {
	if v == nil {
		return fallback
	}
	return *v
}

func int64Or(v *int64, fallback int64) int64 {
	if v == nil {
		return fallback
	}
	return *v
}

// itemReasoningLevel 从对象中解析推理等级（同时兼容字符串与官方目录 0/1/2/3 数字枚举）。
func itemReasoningLevel(obj map[string]any, keys ...string) *string {
	for _, k := range keys {
		raw, exists := obj[k]
		if !exists || raw == nil {
			continue
		}
		switch v := raw.(type) {
		case string:
			if parsed := parseReasoningLevel(v); parsed != nil {
				return parsed
			}
		case float64:
			if parsed := parseNumericReasoningLevel(int(v)); parsed != nil {
				return parsed
			}
		case int:
			if parsed := parseNumericReasoningLevel(v); parsed != nil {
				return parsed
			}
		case json.Number:
			if i, err := v.Int64(); err == nil {
				if parsed := parseNumericReasoningLevel(int(i)); parsed != nil {
					return parsed
				}
			}
		}
	}
	return nil
}

func parseNumericReasoningLevel(code int) *string {
	switch code {
	case 0:
		v := "Off"
		return &v
	case 1:
		v := "Low"
		return &v
	case 2:
		v := "Medium"
		return &v
	case 3:
		v := "High"
		return &v
	default:
		return nil
	}
}

// parseReasoningLevel 解析思考推理等级字符串。
func parseReasoningLevel(raw string) *string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "off", "none", "disabled", "0":
		v := "Off"
		return &v
	case "low", "1":
		v := "Low"
		return &v
	case "medium", "mid", "2":
		v := "Medium"
		return &v
	case "high", "3":
		v := "High"
		return &v
	case "thinking", "dynamic", "adaptive":
		v := "Adaptive"
		return &v
	default:
		return nil
	}
}

// =========================================================================
// 通用 JSON 取值辅助函数（容错优先，类型不符时返回零值）
// =========================================================================

func itemString(obj map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := obj[k].(string); ok {
			if s := strings.TrimSpace(v); s != "" {
				return s
			}
		}
	}
	return ""
}

func itemInt(obj map[string]any, keys ...string) *int {
	for _, k := range keys {
		switch v := obj[k].(type) {
		case float64:
			i := int(v)
			return &i
		case int:
			i := v
			return &i
		case json.Number:
			if i, err := v.Int64(); err == nil {
				iv := int(i)
				return &iv
			}
		}
	}
	return nil
}

func itemInt64(obj map[string]any, keys ...string) *int64 {
	for _, k := range keys {
		switch v := obj[k].(type) {
		case float64:
			i := int64(v)
			return &i
		case int64:
			return &v
		case int:
			i := int64(v)
			return &i
		case json.Number:
			if i, err := v.Int64(); err == nil {
				return &i
			}
		}
	}
	return nil
}

func itemFloat(obj map[string]any, keys ...string) *float64 {
	for _, k := range keys {
		switch v := obj[k].(type) {
		case float64:
			return &v
		case json.Number:
			if f, err := v.Float64(); err == nil {
				return &f
			}
		}
	}
	return nil
}

func itemBool(obj map[string]any, keys ...string) *bool {
	for _, k := range keys {
		if v, ok := obj[k].(bool); ok {
			return &v
		}
	}
	return nil
}

// parseStringValues 把任意 JSON 值解析为字符串列表（支持数组与单值）。
func parseStringValues(value any) []string {
	switch v := value.(type) {
	case []any:
		out := make([]string, 0, len(v))
		for _, e := range v {
			if s, ok := e.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, strings.TrimSpace(s))
			}
		}
		return out
	case []string:
		return v
	case string:
		if strings.TrimSpace(v) != "" {
			return []string{strings.TrimSpace(v)}
		}
	}
	return nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func normalizeOptional(s string) string {
	if strings.TrimSpace(s) == "" {
		return ""
	}
	return model.NormalizeModelID(s)
}

func boolOr(v *bool, fallback bool) bool {
	if v == nil {
		return fallback
	}
	return *v
}

func maxOf(values ...*int64) *int64 {
	var best *int64
	for _, v := range values {
		if v == nil {
			continue
		}
		if best == nil || *v > *best {
			best = v
		}
	}
	return best
}

func distinctStrings(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if _, dup := seen[s]; dup {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}

// jsonString 把字符串编码为 JSON 字符串字面量（用于拼接请求体）。
func jsonString(s string) string {
	b, err := json.Marshal(s)
	if err != nil {
		return `""`
	}
	return string(b)
}
