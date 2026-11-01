package catalog

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// 本地自定义模型目录响应拼装器。
//
// 1:1 对齐 Kotlin `proxy/.../server/CatalogInjector.kt` 的
// `respondModelCatalog` 链路：在空本地目录上注入 BYOK 变体条目、
// 角色引用与分层档位引用，并按需覆写子代理模型档位。

// SubagentTierKeys 客户端解析子代理模型的三个档位键
// （1:1 对齐 Kotlin `CatalogInjector.SUBAGENT_TIER_KEYS`）。
var SubagentTierKeys = []string{"flash", "pro", "flashLite"}

// BuildLocalCatalogResponse 生成 `/v1/models` 的本地目录响应报文。
//
// 1:1 对齐 Kotlin `CatalogInjector.injectCustomModels(root, config, includeTiered = false)`，
// 其中 root 固定为空本地目录 `{"models": []}`。
func BuildLocalCatalogResponse(cfg *model.AppConfig) (string, error) {
	return buildLocalCatalogFromRoot(map[string]any{"models": []any{}}, cfg)
}

// BuildFallbackCatalog 生成「上游目录不可用」时的兜底目录。
//
// cloudCode=true 时使用宿主原生信封 {"response":{"models":{}}}（fetchAvailableModels），
// 否则使用 {"models":[]}（OpenAI 风格 /v1/models）。
// 两种形态都会注入本地自定义模型，保证宿主断网时仍能看到 BYOK 模型。
func BuildFallbackCatalog(cfg *model.AppConfig, cloudCode bool) (string, error) {
	if cloudCode {
		return buildLocalCatalogFromRoot(map[string]any{
			"response": map[string]any{"models": map[string]any{}},
		}, cfg)
	}
	return buildLocalCatalogFromRoot(map[string]any{"models": []any{}}, cfg)
}

// InjectCustomModels 把本地 BYOK 路由变体注入目录根。
//
// 1:1 对齐 CMP `CatalogInjector.injectCustomModels(root, config, includeTiered = true)`：
// 与本地目录共用同一套条目构造（catalogKey = 变体 ID），并补齐角色引用与分层档位引用。
// 官方目录（含 response 信封）与本地目录（models 数组/字典）两种形态都支持。
func InjectCustomModels(root map[string]any, cfg *model.AppConfig, officialOccupiedOpt ...map[string]bool) {
	if cfg == nil {
		return
	}
	officialOccupied := mergeRuntimeIDMaps(
		append([]map[string]bool{CollectOfficialRuntimeModelIDs(root, customCatalogKeys(cfg)...)}, officialOccupiedOpt...)...,
	)
	entries, needsOverride := buildLocalCatalogEntries(cfg, officialOccupied)
	if len(entries) == 0 && !needsOverride {
		return
	}

	// 定位内容容器：优先 response 子对象（fetchAvailableModels 信封）
	container := root
	nestedKey := ""
	if nested, ok := root["response"].(map[string]any); ok {
		container = nested
		nestedKey = "response"
	}
	if container["models"] == nil {
		container["models"] = map[string]any{}
	}

	updated := appendCatalogEntries(container, entries)
	withRoles := injectRoleReferences(updated, entries)
	final := injectTieredReferences(withRoles, entries, cfg)

	if nestedKey == "response" {
		root["response"] = final
		return
	}
	for key := range root {
		delete(root, key)
	}
	for key, value := range final {
		root[key] = value
	}
}

func customCatalogKeys(cfg *model.AppConfig) []string {
	if cfg == nil || len(cfg.ModelRouteVariants) == 0 {
		return nil
	}
	out := make([]string, 0, len(cfg.ModelRouteVariants))
	for _, v := range cfg.ModelRouteVariants {
		if k := model.CatalogKey(v); k != "" {
			out = append(out, k)
		}
	}
	return out
}

// HasCustomModels 判断配置中是否存在可注入的自定义模型。
func HasCustomModels(cfg *model.AppConfig) bool {
	if cfg == nil {
		return false
	}
	entries, needsOverride := buildLocalCatalogEntries(cfg)
	return len(entries) > 0 || needsOverride
}

func buildLocalCatalogFromRoot(root map[string]any, cfg *model.AppConfig) (string, error) {
	// 先按官方目录口径应用压缩策略指派（1:1 对齐 Kotlin
	// `applyOfficialCompressionPolicies(localCatalog, config.compressionPolicyAssignments)`）。
	applyCompressionPolicies(root, cfg.CompressionPolicyAssignments)

	entries, needsOverride := buildLocalCatalogEntries(cfg)
	if len(entries) == 0 && !needsOverride {
		return marshalIndent(root)
	}

	hasResponse := false
	container := root
	if nested, ok := root["response"].(map[string]any); ok && nested["models"] != nil {
		container = nested
		hasResponse = true
	}

	updated := appendCatalogEntries(container, entries)
	withRoles := injectRoleReferences(updated, entries)
	final := injectTieredReferences(withRoles, entries, cfg)

	if hasResponse {
		root["response"] = final
		return marshalIndent(root)
	}

	return marshalIndent(final)
}

// buildLocalCatalogEntries 产出直接条目，并返回子代理是否覆写目录档位。
//
// 1:1 对齐 Kotlin `CatalogInjector.injectCustomModels` 中
// `customCatalogEntries(config, includeTiered = false, ...)` 的调用与判定。
func buildLocalCatalogEntries(cfg *model.AppConfig, officialOccupiedOpt ...map[string]bool) ([]map[string]any, bool) {
	policy := cfg.SubagentModelPolicy
	needsOverride := policy.OverridesCatalog()
	effectiveRuntimeIDs := model.ResolveEffectiveRuntimeModelIDs(
		cfg.ModelRouteVariants,
		mergeRuntimeIDMaps(officialOccupiedOpt...),
	)

	var entries []map[string]any
	for i := range cfg.ModelRouteVariants {
		variant := cfg.ModelRouteVariants[i]
		if variant.Kind == model.ModelVariantTiered {
			continue
		}
		if variant.BindingID == nil {
			continue
		}
		binding, ok := findBindingByID(cfg, *variant.BindingID)
		if !ok {
			continue
		}
		provider, ok := findEnabledProviderByID(cfg, binding.ProviderConfigID)
		if !ok {
			continue
		}
		if !variant.Enabled || !binding.Enabled {
			continue
		}
		if effectiveID, ok := effectiveRuntimeIDs[variant.VariantID]; ok && effectiveID != "" {
			variant.RuntimeModelID = effectiveID
		}
		entry := buildCatalogEntry(variant, binding, provider, policyForVariant(cfg, variant, binding), false)
		entries = append(entries, entry)
	}

	return entries, needsOverride
}

// findBindingByID 按 bindingId 查找 Provider 模型绑定。
func findBindingByID(cfg *model.AppConfig, bindingID string) (model.ProviderModelBinding, bool) {
	for _, b := range cfg.ProviderModelBindings {
		if b.BindingID == bindingID {
			return b, true
		}
	}
	return model.ProviderModelBinding{}, false
}

// findEnabledProviderByID 按 id 查找已启用的 Provider。
func findEnabledProviderByID(cfg *model.AppConfig, providerID string) (model.Provider, bool) {
	for _, p := range cfg.Providers {
		if p.ID == providerID && p.Enabled {
			return p, true
		}
	}
	return model.Provider{}, false
}

// policyForVariant 解析变体生效的压缩策略（1:1 对齐 Kotlin `CustomCatalogBuilder.policyFor`）。
//
// 优先级：变体级指派 > 绑定级指派 > 绑定自带策略。
func policyForVariant(cfg *model.AppConfig, variant model.ModelRouteVariant, binding model.ProviderModelBinding) *model.ModelCompressionPolicy {
	for _, assignment := range cfg.CompressionPolicyAssignments {
		if assignment.TargetType == model.CompressionTargetModelRoute && assignment.TargetID == variant.VariantID {
			return &assignment.Policy
		}
	}
	for _, assignment := range cfg.CompressionPolicyAssignments {
		if assignment.TargetType == model.CompressionTargetProviderBinding && assignment.TargetID == binding.BindingID {
			return &assignment.Policy
		}
	}
	return binding.CompressionPolicy
}

// buildCatalogEntry 构造单条目录条目（1:1 对齐 Kotlin `CustomCatalogBuilder.buildCatalogEntry`）。
func buildCatalogEntry(
	variant model.ModelRouteVariant,
	binding model.ProviderModelBinding,
	provider model.Provider,
	policy *model.ModelCompressionPolicy,
	forceDynamicThinking bool,
) map[string]any {
	catalogModelID := model.CatalogKey(variant)
	runtimeModelID := model.EffectiveRuntimeModelID(variant)
	limits := binding.TokenLimits

	var contextWindow, inputLimit, outputLimit *int64
	if limits.ContextWindow != nil {
		v := *limits.ContextWindow
		contextWindow = &v
	} else if limits.InputTokenLimit != nil {
		v := *limits.InputTokenLimit
		contextWindow = &v
	}
	if limits.InputTokenLimit != nil {
		v := *limits.InputTokenLimit
		inputLimit = &v
	} else if limits.ContextWindow != nil {
		v := *limits.ContextWindow
		inputLimit = &v
	}
	if limits.OutputTokenLimit != nil {
		v := *limits.OutputTokenLimit
		outputLimit = &v
	}

	capabilities := binding.Capabilities
	displayName := variant.DisplayName
	if strings.TrimSpace(displayName) == "" {
		displayName = binding.EffectiveDisplayName()
	}

	entry := map[string]any{
		"id":                         catalogModelID,
		"catalogKey":                 catalogModelID,
		"runtimeModelId":             runtimeModelID,
		"providerModelId":            binding.ProviderModelID,
		"variantId":                  variant.VariantID,
		"bindingId":                  binding.BindingID,
		"name":                       "models/" + runtimeModelID,
		"model":                      runtimeModelID,
		"planModel":                  runtimeModelID,
		"requestedModel":             runtimeModelID,
		"displayName":                displayName,
		"description":                fmt.Sprintf("Custom BYOK Model (Provider: %s)", provider.Name),
		"apiProvider":                "API_PROVIDER_GOOGLE_GEMINI",
		"modelProvider":              providerModelProvider(provider.Protocol),
		"recommended":                false,
		"supportsImages":             hasModality(capabilities.InputModalities, model.ModelModalityImage),
		"supportsAudio":              hasModality(capabilities.InputModalities, model.ModelModalityAudio),
		"supportsVideo":              hasModality(capabilities.InputModalities, model.ModelModalityVideo),
		"supportsTools":              capabilities.Tools,
		"supportsThinking":           capabilities.Reasoning.Supported != nil && *capabilities.Reasoning.Supported,
		"roles":                      rolesToLower(capabilities.Roles),
		"inputModalities":            modalitiesToLower(capabilities.InputModalities),
		"outputModalities":           modalitiesToLower(capabilities.OutputModalities),
		"supportedMimeTypes":         mimeTypeMap(capabilities.InputMimeTypes),
		"supportedGenerationMethods": []string{"generateContent", "streamGenerateContent"},
	}
	if contextWindow != nil {
		entry["contextWindow"] = *contextWindow
	}
	if inputLimit != nil {
		entry["inputTokenLimit"] = *inputLimit
		entry["maxTokens"] = *inputLimit
	}
	if outputLimit != nil {
		entry["outputTokenLimit"] = *outputLimit
		entry["maxOutputTokens"] = *outputLimit
	}
	if capabilities.Reasoning.Supported != nil && *capabilities.Reasoning.Supported {
		if forceDynamicThinking {
			entry["thinkingBudget"] = -1
		} else {
			entry["thinkingBudget"] = effectiveThinkingBudget(binding, variant.ReasoningProfile)
		}
		if minBudget := minThinkingBudget(variant.ReasoningProfile, capabilities.Reasoning); minBudget != nil {
			entry["minThinkingBudget"] = *minBudget
		}
	}
	if name := strings.TrimSpace(provider.Name); name != "" {
		entry["tagTitle"] = name
		entry["tagDescription"] = "BYOK"
	}

	var resolved *model.ModelCompressionPolicy
	if policy != nil && policy.Enabled {
		resolved = model.ResolveEffectiveCompressionPolicy(policy, contextWindow, outputLimit)
	}
	if resolved != nil {
		entry["modelExperiments"] = checkpointExperiments(resolved)
	}

	return entry
}

// appendCatalogEntries 把条目合入目录容器（1:1 对齐 Kotlin `CatalogInjector.appendCatalogEntries`）。
func appendCatalogEntries(container map[string]any, entries []map[string]any) map[string]any {
	switch models := container["models"].(type) {
	case []any:
		var arrayEntries []map[string]any
		for _, e := range entries {
			if catalogKeyOf(e) == "" || !strings.HasSuffix(catalogKeyOf(e), "-tiered") {
				arrayEntries = append(arrayEntries, e)
			}
		}
		existing := make(map[string]bool, len(models))
		for _, item := range models {
			if m, ok := item.(map[string]any); ok {
				if id := catalogModelIDOf(m); id != "" {
					existing[id] = true
				}
			}
		}
		var additions []any
		for _, e := range arrayEntries {
			if id := catalogModelIDOf(e); id != "" && existing[id] {
				continue
			}
			additions = append(additions, e)
		}
		out := make(map[string]any, len(container))
		for k, v := range container {
			out[k] = v
		}
		out["models"] = append(append([]any{}, models...), additions...)
		return out

	case map[string]any:
		updated := make(map[string]any, len(models)+len(entries))
		for k, v := range models {
			updated[k] = v
		}
		for _, e := range entries {
			key := entryKeyOf(e)
			if key == "" {
				continue
			}
			trimmed := make(map[string]any, len(e))
			for k, v := range e {
				if k == "id" || k == "name" {
					continue
				}
				trimmed[k] = v
			}
			updated[key] = trimmed
		}
		out := make(map[string]any, len(container))
		for k, v := range container {
			out[k] = v
		}
		out["models"] = updated
		return out

	default:
		out := make(map[string]any, len(container))
		for k, v := range container {
			out[k] = v
		}
		var items []any
		for _, e := range entries {
			items = append(items, e)
		}
		out["models"] = items
		return out
	}
}

// injectRoleReferences 把 agent / image_generation 角色条目写入排序分组
// （1:1 对齐 Kotlin `CatalogInjector.injectRoleReferences`）。
func injectRoleReferences(container map[string]any, entries []map[string]any) map[string]any {
	out := cloneMap(container)

	var roleEntries []map[string]any
	for _, e := range entries {
		if key := catalogKeyOf(e); key == "" || !strings.HasSuffix(key, "-tiered") {
			roleEntries = append(roleEntries, e)
		}
	}
	if len(roleEntries) == 0 {
		return out
	}

	agentIDs := entryIDsWithRole(roleEntries, "agent")
	imageIDs := entryIDsWithRole(roleEntries, "image_generation")
	nonAgentIDs := entryIDsWithoutRole(roleEntries, "agent")

	sorts, ok := out["agentModelSorts"].([]any)
	if !ok {
		return out
	}
	if len(agentIDs) == 0 {
		return out
	}

	for i, raw := range sorts {
		sortObject, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		groups, ok := sortObject["groups"].([]any)
		if !ok {
			continue
		}
		newGroups := make([]any, 0, len(groups))
		for _, g := range groups {
			groupObject, ok := g.(map[string]any)
			if !ok {
				newGroups = append(newGroups, g)
				continue
			}
			current := toStringList(groupObject["modelIds"])
			current = removeAllStrings(current, nonAgentIDs)
			for _, id := range agentIDs {
				if !containsString(current, id) {
					current = append(current, id)
				}
			}
			newGroup := cloneMap(groupObject)
			newGroup["modelIds"] = current
			newGroups = append(newGroups, newGroup)
		}
		newSort := cloneMap(sortObject)
		newSort["groups"] = newGroups
		sorts[i] = newSort
	}

	out["agentModelSorts"] = sorts
	_ = imageIDs
	return out
}

// injectTieredReferences 写入分层档位引用并按需覆写子代理档位
// （1:1 对齐 Kotlin `CatalogInjector.injectTieredReferences`）。
func injectTieredReferences(container map[string]any, entries []map[string]any, cfg *model.AppConfig) map[string]any {
	models, ok := container["models"].(map[string]any)
	if !ok {
		return container
	}

	var tieredIDs []string
	for _, e := range entries {
		key := catalogKeyOf(e)
		if strings.HasSuffix(key, "-tiered") {
			if !containsString(tieredIDs, key) {
				tieredIDs = append(tieredIDs, key)
			}
		}
	}

	policy := cfg.SubagentModelPolicy
	if len(tieredIDs) == 0 && !policy.OverridesCatalog() {
		return container
	}

	out := cloneMap(container)
	current, _ := out["tieredModelIds"].(map[string]any)
	if current == nil {
		current = map[string]any{}
	} else {
		current = cloneMap(current)
	}

	if len(tieredIDs) > 0 {
		existing := toStringList(current["custom"])
		for _, id := range tieredIDs {
			if !containsString(existing, id) {
				existing = append(existing, id)
			}
		}
		current["custom"] = existing
	}

	// 子代理模型覆写：仅当指定模型确实存在于 models 字典时才改写，
	// 否则客户端会报 "model not found" 导致子代理完全无法启动。
	var overrideID string
	if policy.OverridesCatalog() && policy.ModelID != nil {
		candidate := model.NormalizeModelID(*policy.ModelID)
		if _, exists := models[candidate]; exists {
			overrideID = candidate
		}
	}
	if overrideID != "" {
		single := []string{overrideID}
		for _, tier := range SubagentTierKeys {
			current[tier] = single
		}
	}

	out["tieredModelIds"] = current
	return out
}

// checkpointExperiments 生成压缩策略的 modelExperiments 载荷
// （1:1 对齐 Kotlin `CatalogCompressionApplier.checkpointExperiments`）。
func checkpointExperiments(policy *model.ModelCompressionPolicy) map[string]any {
	payload := map[string]any{
		"enabled":                        policy.Enabled,
		"checkpoint_model":               policy.CheckpointModel,
		"strategy":                       policy.Strategy,
		"max_overhead_ratio":             policy.MaxOverheadRatio,
		"moving_window_size":             policy.MovingWindowSize,
		"use_last_planner_model":         policy.UseLastPlannerModel,
		"is_sync":                        policy.IsSync,
		"max_user_requests":              policy.MaxUserRequests,
		"include_last_user_message":      policy.IncludeLastUserMessage,
		"include_conversation_log":       policy.IncludeConversationLog,
		"include_running_task_snapshots": policy.IncludeRunningTaskSnapshots,
		"include_subagent_snapshots":     policy.IncludeSubagentSnapshots,
		"include_artifact_snapshots":     policy.IncludeArtifactSnapshots,
		"retry_config": map[string]any{
			"max_retries":               policy.RetryConfig.MaxRetries,
			"initial_sleep_duration_ms": policy.RetryConfig.InitialSleepDurationMs,
			"exponential_multiplier":    policy.RetryConfig.ExponentialMultiplier,
			"include_error_feedback":    policy.RetryConfig.IncludeErrorFeedback,
		},
		"token_threshold":   fmt.Sprintf("%d", policy.TokenThreshold),
		"max_token_limit":   fmt.Sprintf("%d", policy.MaxTokenLimit),
		"max_output_tokens": fmt.Sprintf("%d", policy.MaxOutputTokens),
	}
	encoded, _ := json.Marshal(payload)
	return map[string]any{
		"experiments": map[string]any{
			"CASCADE_USE_EXPERIMENT_CHECKPOINTER": map[string]any{
				"stringValue": string(encoded),
			},
		},
	}
}

// providerModelProvider 把协议映射为目录侧的 modelProvider 常量
// （1:1 对齐 Kotlin `CustomCatalogBuilder.modelProvider`）。
func providerModelProvider(protocol model.ProviderProtocol) string {
	switch protocol {
	case model.ProtocolAnthropicMessages:
		return "MODEL_PROVIDER_ANTHROPIC"
	case model.ProtocolGeminiGenerateContent:
		return "MODEL_PROVIDER_GOOGLE"
	case model.ProtocolOpenAIChatCompletions, model.ProtocolOpenAIResponses:
		return "MODEL_PROVIDER_OPENAI"
	}
	return "MODEL_PROVIDER_GOOGLE"
}

// effectiveThinkingBudget 解析生效思考预算（1:1 对齐 Kotlin `effectiveThinkingBudget`）。
func effectiveThinkingBudget(binding model.ProviderModelBinding, profile *model.ReasoningProfile) int {
	if profile != nil && profile.BudgetTokens != nil {
		return *profile.BudgetTokens
	}
	if profile != nil && profile.Level != nil {
		if v, ok := reasoningLevelBudget(binding.Capabilities.Reasoning.Levels, string(*profile.Level)); ok {
			return v
		}
	}
	if binding.Capabilities.Reasoning.ThinkingBudget != nil {
		return *binding.Capabilities.Reasoning.ThinkingBudget
	}
	return -1
}

// minThinkingBudget 解析最小思考预算。
func minThinkingBudget(profile *model.ReasoningProfile, reasoning model.ReasoningCapability) *int {
	if profile != nil && profile.MinBudgetTokens != nil {
		return profile.MinBudgetTokens
	}
	return reasoning.MinThinkingBudget
}

// reasoningLevelBudget 从 levels 映射表中取出数值型预算。
func reasoningLevelBudget(levels map[string]any, level string) (int, bool) {
	if levels == nil {
		return 0, false
	}
	raw, ok := levels[level]
	if !ok {
		return 0, false
	}
	switch v := raw.(type) {
	case float64:
		return int(v), true
	case int:
		return v, true
	case int64:
		return int(v), true
	case map[string]any:
		for _, key := range []string{"budget_tokens", "budgetTokens", "value", "tokens"} {
			if n, ok := numericFromAny(v[key]); ok {
				return n, true
			}
		}
	}
	return 0, false
}

func numericFromAny(v any) (int, bool) {
	switch n := v.(type) {
	case float64:
		return int(n), true
	case int:
		return n, true
	case int64:
		return int(n), true
	}
	return 0, false
}

func hasModality(modalities []model.ModelModality, target model.ModelModality) bool {
	for _, m := range modalities {
		if m == target {
			return true
		}
	}
	return false
}

func rolesToLower(roles []model.ModelRole) []string {
	out := make([]string, 0, len(roles))
	for _, r := range roles {
		out = append(out, strings.ToLower(string(r)))
	}
	return out
}

func modalitiesToLower(modalities []model.ModelModality) []string {
	out := make([]string, 0, len(modalities))
	for _, m := range modalities {
		out = append(out, strings.ToLower(string(m)))
	}
	return out
}

func mimeTypeMap(mimes []string) map[string]any {
	out := make(map[string]any, len(mimes))
	for _, m := range mimes {
		if m == "" {
			continue
		}
		out[m] = true
	}
	return out
}

// catalogKeyOf 返回条目的 catalogKey，优先 catalogKey 字段。
func catalogKeyOf(entry map[string]any) string {
	if v, ok := entry["catalogKey"].(string); ok {
		return v
	}
	return catalogModelIDOf(entry)
}

// catalogModelIDOf 返回条目的目录模型 ID。
func catalogModelIDOf(entry map[string]any) string {
	if v, ok := entry["id"].(string); ok {
		return model.NormalizeModelID(v)
	}
	return ""
}

// entryKeyOf 返回条目在 models 字典中的键（1:1 对齐 Kotlin 的 key 解析顺序）。
func entryKeyOf(entry map[string]any) string {
	if v, ok := entry["catalogKey"].(string); ok && v != "" {
		return v
	}
	if v, ok := entry["id"].(string); ok && v != "" {
		return v
	}
	return catalogModelIDOf(entry)
}

func entryIDsWithRole(entries []map[string]any, role string) []string {
	var out []string
	for _, e := range entries {
		if entryHasRole(e, role) {
			if id := entryKeyOf(e); id != "" {
				out = append(out, id)
			}
		}
	}
	return out
}

func entryIDsWithoutRole(entries []map[string]any, role string) []string {
	var out []string
	for _, e := range entries {
		if !entryHasRole(e, role) {
			if id := entryKeyOf(e); id != "" {
				out = append(out, id)
			}
		}
	}
	return out
}

func entryHasRole(entry map[string]any, role string) bool {
	for _, r := range toStringList(entry["roles"]) {
		if strings.EqualFold(r, role) {
			return true
		}
	}
	return false
}

func toStringList(v any) []string {
	switch raw := v.(type) {
	case []string:
		return append([]string{}, raw...)
	case []any:
		out := make([]string, 0, len(raw))
		for _, item := range raw {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

func containsString(list []string, target string) bool {
	for _, item := range list {
		if item == target {
			return true
		}
	}
	return false
}

func removeAllStrings(list []string, removals []string) []string {
	if len(removals) == 0 {
		return list
	}
	out := make([]string, 0, len(list))
	for _, item := range list {
		if !containsString(removals, item) {
			out = append(out, item)
		}
	}
	return out
}

func cloneMap(src map[string]any) map[string]any {
	out := make(map[string]any, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out
}
