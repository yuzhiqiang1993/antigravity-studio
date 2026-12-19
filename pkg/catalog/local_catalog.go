package catalog

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 本地自定义模型目录响应拼装器：在目录根上注入 BYOK 变体条目、
// 角色引用与分层档位引用，并按需覆写子代理模型档位。

// BuildLocalCatalogResponse 生成 `/v1/models` 的本地目录响应报文。
func BuildLocalCatalogResponse(cfg *model.AppConfig, officialOccupiedOpt ...map[string]bool) (string, error) {
	return buildLocalCatalog(cfg, false, false, officialOccupiedOpt...)
}

// BuildCLIGatewayCatalog 只为 agy Gateway 的 /v1beta/models 适配输入预算。
func BuildCLIGatewayCatalog(cfg *model.AppConfig, officialOccupiedOpt ...map[string]bool) (string, error) {
	return buildLocalCatalog(cfg, false, true, officialOccupiedOpt...)
}

// BuildFallbackCatalog 生成「上游目录不可用」时的兜底目录。
//
// cloudCode=true 时使用宿主原生信封 {"response":{"models":{}}}（fetchAvailableModels），
// 否则使用 {"models":[]}（OpenAI 风格 /v1/models）。
// 两种形态都会注入本地自定义模型，保证宿主断网时仍能看到 BYOK 模型。
func BuildFallbackCatalog(cfg *model.AppConfig, cloudCode bool, officialOccupiedOpt ...map[string]bool) (string, error) {
	return buildLocalCatalog(cfg, cloudCode, false, officialOccupiedOpt...)
}

// 官方信封按 ID 写入字典，CLI 和本地 /v1/models 保持模型数组。
func buildLocalCatalog(cfg *model.AppConfig, cloudCode, cliGateway bool, occupied ...map[string]bool) (string, error) {
	doc := catalogDocument{root: make(jsonwire.Object), wrapped: cloudCode}
	if cloudCode {
		doc.response = make(jsonwire.Object)
		doc.models = make(jsonwire.Object)
	} else {
		doc.response = doc.root
		doc.list = []json.RawMessage{}
	}
	doc.injectCustomModels(cfg, cliGateway, occupied...)
	return doc.render("")
}

func (doc *catalogDocument) injectCustomModels(cfg *model.AppConfig, cliGateway bool, occupied ...map[string]bool) {
	if cfg == nil {
		return
	}
	if doc.models == nil && doc.list == nil && !doc.response.Present("models") {
		doc.models = make(jsonwire.Object)
	}
	if len(cfg.ModelRouteVariants) == 0 {
		return
	}
	entries, groups := buildLocalCatalogEntriesForContainer(cfg, *doc, extractOfficialIconsByProvider(doc.models), cliGateway, occupied...)
	if len(entries) > 0 {
		doc.mergeEntries(entries, groups)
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

type byokVariantRecord struct {
	variant          model.ModelRouteVariant
	binding          *model.ProviderModelBinding
	provider         *model.Provider
	entry            jsonwire.Object
	groupDisplayName string
}

func buildLocalCatalogEntriesForContainer(
	cfg *model.AppConfig,
	doc catalogDocument,
	officialIcons map[string]catalogIconDetails,
	cliGateway bool,
	officialOccupiedOpt ...map[string]bool,
) ([]jsonwire.Object, []byokModelGroup) {
	effectiveRuntimeIDs := model.ResolveEffectiveRuntimeModelIDs(cfg, officialOccupiedOpt...)
	if len(effectiveRuntimeIDs) == 0 {
		return nil, []byokModelGroup{}
	}
	bindings := indexCatalogBindings(cfg)
	policies := indexCatalogPolicies(cfg.CompressionPolicyAssignments)
	var entries []jsonwire.Object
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
				entry["inputTokenLimit"] = jsonwire.Scalar(input)
			}
		}
		entries = append(entries, entry)
		records = append(records, byokVariantRecord{
			variant: variant, binding: source.binding, provider: source.provider, entry: entry,
		})
	}

	disambiguateBYOKCatalogDisplayNames(records, doc, customCatalogKeys(cfg))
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
) jsonwire.Object {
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

	entry := jsonwire.Object{
		"id":                         jsonwire.Scalar(catalogModelID),
		"catalogKey":                 jsonwire.Scalar(catalogModelID),
		"runtimeModelId":             jsonwire.Scalar(runtimeModelID),
		"providerModelId":            jsonwire.Scalar(binding.ProviderModelID),
		"variantId":                  jsonwire.Scalar(variant.VariantID),
		"bindingId":                  jsonwire.Scalar(binding.BindingID),
		"name":                       jsonwire.Scalar("models/" + runtimeModelID),
		"model":                      jsonwire.Scalar(runtimeModelID),
		"planModel":                  jsonwire.Scalar(runtimeModelID),
		"requestedModel":             jsonwire.Scalar(runtimeModelID),
		"displayName":                jsonwire.Scalar(displayName),
		"description":                jsonwire.Scalar(fmt.Sprintf("Custom BYOK Model (Provider: %s)", provider.Name)),
		"apiProvider":                jsonwire.Scalar("API_PROVIDER_GOOGLE_GEMINI"),
		"modelProvider":              jsonwire.Scalar(providerModelProvider(provider.Protocol)),
		"recommended":                jsonwire.Scalar(false),
		"supportsImages":             jsonwire.Scalar(slices.Contains(capabilities.InputModalities, model.ModelModalityImage)),
		"supportsAudio":              jsonwire.Scalar(slices.Contains(capabilities.InputModalities, model.ModelModalityAudio)),
		"supportsVideo":              jsonwire.Scalar(slices.Contains(capabilities.InputModalities, model.ModelModalityVideo)),
		"supportsTools":              jsonwire.Scalar(capabilities.Tools),
		"supportsThinking":           jsonwire.Scalar(capabilities.Reasoning.Supported != nil && *capabilities.Reasoning.Supported),
		"roles":                      catalogJSON(lowerCatalogValues(capabilities.Roles)),
		"inputModalities":            catalogJSON(lowerCatalogValues(capabilities.InputModalities)),
		"outputModalities":           catalogJSON(lowerCatalogValues(capabilities.OutputModalities)),
		"supportedMimeTypes":         catalogJSON(mimeTypeMap(capabilities.InputMimeTypes)),
		"supportedGenerationMethods": catalogJSON([]string{"generateContent", "streamGenerateContent"}),
	}
	if contextWindow != nil {
		entry["contextWindow"] = jsonwire.Scalar(*contextWindow)
	}
	if inputLimit != nil {
		entry["inputTokenLimit"] = jsonwire.Scalar(*inputLimit)
		entry["maxTokens"] = jsonwire.Scalar(*inputLimit)
	}
	if outputLimit != nil {
		entry["outputTokenLimit"] = jsonwire.Scalar(*outputLimit)
		entry["maxOutputTokens"] = jsonwire.Scalar(*outputLimit)
	}
	if capabilities.Reasoning.Supported != nil && *capabilities.Reasoning.Supported {
		entry["thinkingBudget"] = jsonwire.Scalar(effectiveThinkingBudget(binding, variant.ReasoningProfile))
		if minBudget := minThinkingBudget(variant.ReasoningProfile, capabilities.Reasoning); minBudget != nil {
			entry["minThinkingBudget"] = jsonwire.Scalar(*minBudget)
		}
	}
	if name := strings.TrimSpace(provider.Name); name != "" {
		entry["tagTitle"] = jsonwire.Scalar(name)
		entry["tagDescription"] = jsonwire.Scalar("BYOK")
	}
	if iconDetails := resolveBYOKIconDetails(binding, provider, displayName, officialIcons); len(iconDetails) > 0 {
		entry["iconDetails"] = catalogJSON(iconDetails)
	}

	var resolved *model.ModelCompressionPolicy
	if policy != nil && policy.Enabled {
		resolved = model.ResolveEffectiveCompressionPolicy(policy, contextWindow, outputLimit)
	}
	if resolved != nil {
		entry["modelExperiments"] = catalogJSON(checkpointExperiments(resolved))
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

func mimeTypeMap(mimes []string) map[string]bool {
	out := make(map[string]bool, len(mimes))
	for _, m := range mimes {
		if m == "" {
			continue
		}
		out[m] = true
	}
	return out
}
