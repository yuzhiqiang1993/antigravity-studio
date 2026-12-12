package catalog

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// 本地自定义模型目录响应拼装器：在目录根上注入 BYOK 变体条目、
// 角色引用与分层档位引用，并按需覆写子代理模型档位。

// BuildLocalCatalogResponse 生成 `/v1/models` 的本地目录响应报文。
func BuildLocalCatalogResponse(cfg *model.AppConfig, officialOccupiedOpt ...map[string]bool) (string, error) {
	return buildLocalCatalogFromRoot(map[string]any{"models": []any{}}, cfg, false, officialOccupiedOpt...)
}

// BuildCLIGatewayCatalog 只为 agy Gateway 的 /v1beta/models 适配输入预算。
func BuildCLIGatewayCatalog(cfg *model.AppConfig, officialOccupiedOpt ...map[string]bool) (string, error) {
	return buildLocalCatalogFromRoot(map[string]any{"models": []any{}}, cfg, true, officialOccupiedOpt...)
}

// BuildFallbackCatalog 生成「上游目录不可用」时的兜底目录。
//
// cloudCode=true 时使用宿主原生信封 {"response":{"models":{}}}（fetchAvailableModels），
// 否则使用 {"models":[]}（OpenAI 风格 /v1/models）。
// 两种形态都会注入本地自定义模型，保证宿主断网时仍能看到 BYOK 模型。
func BuildFallbackCatalog(cfg *model.AppConfig, cloudCode bool, officialOccupiedOpt ...map[string]bool) (string, error) {
	if cloudCode {
		return buildLocalCatalogFromRoot(map[string]any{
			"response": map[string]any{"models": map[string]any{}},
		}, cfg, false, officialOccupiedOpt...)
	}
	return BuildLocalCatalogResponse(cfg, officialOccupiedOpt...)
}

// InjectCustomModels 把本地 BYOK 路由变体注入目录根。
//
// 与本地目录共用同一套条目构造（catalogKey = 变体 ID），并补齐角色引用与分层档位引用。
// 官方目录（含 response 信封）与本地目录（models 数组/字典）两种形态都支持。
func InjectCustomModels(root map[string]any, cfg *model.AppConfig, officialOccupiedOpt ...map[string]bool) {
	if cfg == nil {
		return
	}
	officialOccupied := model.NormalizeModelIDSet(
		append([]map[string]bool{CollectOfficialRuntimeModelIDs(root, customCatalogKeys(cfg)...)}, officialOccupiedOpt...)...,
	)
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

	officialIcons := extractOfficialIconsByProvider(container)
	entries, groups := buildLocalCatalogEntriesForContainer(cfg, container, officialIcons, false, officialOccupied)
	if len(entries) == 0 {
		return
	}

	final := mergeCatalogEntries(container, entries, groups...)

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
	effectiveRuntimeIDs := model.ResolveEffectiveRuntimeModelIDs(cfg)
	for _, variant := range cfg.ModelRouteVariants {
		if variant.Kind == model.ModelVariantTiered || variant.BindingID == nil || !variant.Enabled {
			continue
		}
		if effectiveRuntimeIDs[variant.VariantID] == "" {
			continue
		}
		if hasCatalogBinding(cfg, *variant.BindingID) {
			return true
		}
	}
	return false
}

func buildLocalCatalogFromRoot(root map[string]any, cfg *model.AppConfig, cliGateway bool, officialOccupiedOpt ...map[string]bool) (string, error) {
	// 先按官方目录口径应用压缩策略指派。
	applyCompressionPolicies(root, cfg.CompressionPolicyAssignments)

	hasResponse := false
	container := root
	if nested, ok := root["response"].(map[string]any); ok && nested["models"] != nil {
		container = nested
		hasResponse = true
	}

	entries, groups := buildLocalCatalogEntriesForContainer(cfg, container, extractOfficialIconsByProvider(container), cliGateway, officialOccupiedOpt...)
	if len(entries) == 0 {
		return marshalIndent(root)
	}

	final := mergeCatalogEntries(container, entries, groups...)

	if hasResponse {
		root["response"] = final
		return marshalIndent(root)
	}

	return marshalIndent(final)
}

type byokVariantRecord struct {
	variant          model.ModelRouteVariant
	binding          *model.ProviderModelBinding
	provider         *model.Provider
	entry            map[string]any
	groupDisplayName string
}

func buildLocalCatalogEntriesForContainer(
	cfg *model.AppConfig,
	container map[string]any,
	officialIcons map[string]catalogIconDetails,
	cliGateway bool,
	officialOccupiedOpt ...map[string]bool,
) ([]map[string]any, []byokModelGroup) {
	effectiveRuntimeIDs := model.ResolveEffectiveRuntimeModelIDs(cfg, officialOccupiedOpt...)
	if len(effectiveRuntimeIDs) == 0 {
		return nil, []byokModelGroup{}
	}
	bindings := indexCatalogBindings(cfg)
	policies := indexCatalogPolicies(cfg.CompressionPolicyAssignments)
	var entries []map[string]any
	var records []byokVariantRecord
	for _, variant := range cfg.ModelRouteVariants {
		if !variant.Enabled || variant.Kind == model.ModelVariantTiered || variant.BindingID == nil {
			continue
		}
		source, ok := bindings[*variant.BindingID]
		if !ok || !source.binding.Enabled || source.provider == nil {
			continue
		}
		variant.RuntimeModelID = effectiveRuntimeIDs[variant.VariantID]
		if variant.RuntimeModelID == "" {
			continue
		}
		policy := policies.forVariant(variant.VariantID, source.binding)
		entry := buildCatalogEntry(variant, *source.binding, *source.provider, policy, officialIcons)
		if cliGateway && policy != nil && entry["modelExperiments"] != nil {
			if input, _ := source.binding.TokenLimits.CLIGatewayWindow(policy.MaxTokenLimit); input > 0 {
				entry["inputTokenLimit"] = input
			}
		}
		entries = append(entries, entry)
		records = append(records, byokVariantRecord{
			variant: variant, binding: source.binding, provider: source.provider, entry: entry,
		})
	}

	disambiguateBYOKCatalogDisplayNames(records, container, customCatalogKeys(cfg))
	return entries, buildBYOKGroupedModels(records)
}

// 存在性检查通常首项即命中，直接短路，避免为一次查找构造完整索引。
func hasCatalogBinding(cfg *model.AppConfig, id string) bool {
	for i := range cfg.ProviderModelBindings {
		binding := &cfg.ProviderModelBindings[i]
		if binding.BindingID != id {
			continue
		}
		if !binding.Enabled {
			return false
		}
		for j := range cfg.Providers {
			provider := &cfg.Providers[j]
			if provider.Enabled && provider.ID == binding.ProviderConfigID {
				return true
			}
		}
		return false
	}
	return false
}

// 目录按配置中的首个绑定及首个已启用服务商查找。倒序填表保留旧配置里重复 ID 的优先级。
type catalogBinding struct {
	binding  *model.ProviderModelBinding
	provider *model.Provider
}

func indexCatalogBindings(cfg *model.AppConfig) map[string]catalogBinding {
	providers := make(map[string]*model.Provider, len(cfg.Providers))
	for i := len(cfg.Providers) - 1; i >= 0; i-- {
		p := &cfg.Providers[i]
		if p.Enabled {
			providers[p.ID] = p
		}
	}
	bindings := make(map[string]catalogBinding, len(cfg.ProviderModelBindings))
	for i := len(cfg.ProviderModelBindings) - 1; i >= 0; i-- {
		b := &cfg.ProviderModelBindings[i]
		bindings[b.BindingID] = catalogBinding{binding: b, provider: providers[b.ProviderConfigID]}
	}
	return bindings
}

// 目录与 CLI 共享同一优先级。变体级指派优先，随后是绑定级指派和绑定自带策略。
type catalogPolicies struct {
	byVariant, byBinding map[string]*model.ModelCompressionPolicy
}

func indexCatalogPolicies(assignments []model.ModelCompressionPolicyAssignment) catalogPolicies {
	var policies catalogPolicies
	if len(assignments) == 0 {
		return policies
	}
	policies.byVariant = make(map[string]*model.ModelCompressionPolicy)
	policies.byBinding = make(map[string]*model.ModelCompressionPolicy)
	for i := len(assignments) - 1; i >= 0; i-- {
		a := &assignments[i]
		switch a.TargetType {
		case model.CompressionTargetModelRoute:
			policies.byVariant[a.TargetID] = &a.Policy
		case model.CompressionTargetProviderBinding:
			policies.byBinding[a.TargetID] = &a.Policy
		}
	}
	return policies
}

func (p catalogPolicies) forVariant(id string, binding *model.ProviderModelBinding) *model.ModelCompressionPolicy {
	return cmp.Or(p.byVariant[id], p.byBinding[binding.BindingID], binding.CompressionPolicy)
}

// buildCatalogEntry 构造单条目录条目。
func buildCatalogEntry(
	variant model.ModelRouteVariant,
	binding model.ProviderModelBinding,
	provider model.Provider,
	policy *model.ModelCompressionPolicy,
	officialIcons map[string]catalogIconDetails,
) map[string]any {
	catalogModelID := model.CatalogKey(variant)
	runtimeModelID := model.EffectiveRuntimeModelID(variant)
	limits := binding.TokenLimits

	contextWindow := cmp.Or(limits.ContextWindow, limits.InputTokenLimit)
	inputLimit := cmp.Or(limits.InputTokenLimit, limits.ContextWindow)
	outputLimit := limits.OutputTokenLimit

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
		"supportsImages":             slices.Contains(capabilities.InputModalities, model.ModelModalityImage),
		"supportsAudio":              slices.Contains(capabilities.InputModalities, model.ModelModalityAudio),
		"supportsVideo":              slices.Contains(capabilities.InputModalities, model.ModelModalityVideo),
		"supportsTools":              capabilities.Tools,
		"supportsThinking":           capabilities.Reasoning.Supported != nil && *capabilities.Reasoning.Supported,
		"roles":                      lowerCatalogValues(capabilities.Roles),
		"inputModalities":            lowerCatalogValues(capabilities.InputModalities),
		"outputModalities":           lowerCatalogValues(capabilities.OutputModalities),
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
		entry["thinkingBudget"] = effectiveThinkingBudget(binding, variant.ReasoningProfile)
		if minBudget := minThinkingBudget(variant.ReasoningProfile, capabilities.Reasoning); minBudget != nil {
			entry["minThinkingBudget"] = *minBudget
		}
	}
	if name := strings.TrimSpace(provider.Name); name != "" {
		entry["tagTitle"] = name
		entry["tagDescription"] = "BYOK"
	}
	if iconDetails := resolveBYOKIconDetails(binding, provider, displayName, officialIcons); len(iconDetails) > 0 {
		entry["iconDetails"] = iconDetails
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

// providerModelProvider 把协议映射为目录侧的 modelProvider 常量。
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

// effectiveThinkingBudget 解析生效思考预算。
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

func lowerCatalogValues[T ~string](values []T) []string {
	out := make([]string, 0, len(values))
	for _, v := range values {
		out = append(out, strings.ToLower(string(v)))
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
