package byok

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/requestctx"
)

// BYOKRoute 解析后的自备模型（BYOK）执行路由
type BYOKRoute struct {
	VariantID        string
	BindingID        string
	ProviderModelID  string
	CanonicalModelID string
	DisplayName      string
	Provider         model.Provider

	// Variant / Binding 携带完整路由上下文，供 ResolveExecution
	// 进一步解析推理映射与参数覆盖。
	Variant *model.ModelRouteVariant
	Binding *model.ProviderModelBinding
}

// ResolveBYOKRouteWithIntent 在解析时额外考虑生图意图：
// wantsImageOutput 为 true 时，未命中任何显式变体可重定向到已配置的 BYOK 生图模型。
func ResolveBYOKRouteWithIntent(
	cfg model.AppConfig,
	requestedModelID string,
	wantsImageOutput bool,
	officialOccupiedOpt ...map[string]bool,
) (*BYOKRoute, bool) {
	if requestedModelID == "" || len(cfg.ModelRouteVariants) == 0 || len(cfg.ProviderModelBindings) == 0 || len(cfg.Providers) == 0 {
		return nil, false
	}

	bindingByID := make(map[string]model.ProviderModelBinding, len(cfg.ProviderModelBindings))
	for _, b := range cfg.ProviderModelBindings {
		bindingByID[b.BindingID] = b
	}

	providersByID := make(map[string]model.Provider, len(cfg.Providers))
	for _, p := range cfg.Providers {
		providersByID[p.ID] = p
	}

	effectiveRuntimeIDs := model.ResolveEffectiveRuntimeModelIDs(&cfg, officialOccupiedOpt...)
	withEffectiveRuntime := func(v *model.ModelRouteVariant) *model.ModelRouteVariant {
		if v == nil {
			return nil
		}
		copied := *v
		if copied.Kind != model.ModelVariantTiered {
			copied.RuntimeModelID = effectiveRuntimeIDs[copied.VariantID]
		}
		return &copied
	}

	// 请求 ID 归一化，并准备不带上下文窗口后缀的形式
	normalizedRequestID := model.NormalizeModelID(requestedModelID)
	strippedRequestID := model.StripContextWindowSuffix(normalizedRequestID)
	_, reservedID := cfg.CustomRuntimeModelSlots[strippedRequestID]

	// 通过 acceptedIds 统一匹配：覆盖 variantId / 生效 runtimeModelId / catalogModelId
	// （含各自的上下文窗口剥离形式）
	var matched *model.ModelRouteVariant
	for i := range cfg.ModelRouteVariants {
		candidate := withEffectiveRuntime(&cfg.ModelRouteVariants[i])
		if candidate.Kind != model.ModelVariantTiered && candidate.RuntimeModelID == "" {
			continue
		}
		if reservedID && effectiveRuntimeIDs[candidate.VariantID] != strippedRequestID {
			continue
		}
		for _, accepted := range model.AcceptedIDs(*candidate) {
			if accepted == normalizedRequestID || accepted == strippedRequestID {
				matched = candidate
				break
			}
		}
		if matched != nil {
			break
		}
	}
	// 未命中任何显式变体：依次尝试 tiered 合成下沉与生图重定向
	// （调用顺序：exactVariant -> syntheticTiered -> imageGeneration -> 404）
	if matched == nil {
		if reservedID {
			return nil, false
		}
		for _, candidate := range []string{normalizedRequestID, strippedRequestID} {
			if !strings.HasSuffix(candidate, "-tiered") {
				continue
			}
			if member := resolveSyntheticTieredVariant(cfg, candidate, bindingByID, providersByID, effectiveRuntimeIDs); member != nil {
				if route, ok := buildBYOKRoute(withEffectiveRuntime(member), bindingByID, providersByID); ok {
					return route, true
				}
			}
			return nil, false
		}
		if imageVariant := resolveImageGenerationVariant(cfg, normalizedRequestID, wantsImageOutput, bindingByID, providersByID, effectiveRuntimeIDs); imageVariant != nil {
			return buildBYOKRoute(withEffectiveRuntime(imageVariant), bindingByID, providersByID)
		}
		return nil, false
	}

	if !matched.Enabled {
		return nil, false
	}

	// tiered 变体不直接绑定 Provider，需要下沉到成员变体
	if matched.Kind == model.ModelVariantTiered {
		if member := resolveTierMember(cfg, matched, bindingByID, providersByID, effectiveRuntimeIDs); member != nil {
			if route, ok := buildBYOKRoute(withEffectiveRuntime(member), bindingByID, providersByID); ok {
				return route, true
			}
		}
		return nil, false
	}

	return buildBYOKRoute(matched, bindingByID, providersByID)
}

// resolveTierMember 解析 tiered 变体最终下沉到的具体成员变体。
//
// 解析顺序：
//  1. 显式声明的 tierMemberVariantIds；
//  2. 显式成员为空时，回落到同一模型族（catalogFamilyBase）下的其它具体变体；
//  3. 候选必须可路由（启用 + 绑定启用 + Provider 启用 + 生效运行期槽位非空）；
//  4. 按 REASONING_LEVEL_PRIORITY 优选档位。
func resolveTierMember(
	cfg model.AppConfig,
	tiered *model.ModelRouteVariant,
	bindingByID map[string]model.ProviderModelBinding,
	providersByID map[string]model.Provider,
	effectiveRuntimeIDs map[string]string,
) *model.ModelRouteVariant {
	var candidates []*model.ModelRouteVariant
	collect := func(ids []string, useFamily bool) {
		familyBase := ""
		if useFamily {
			familyBase = model.CatalogFamilyBase(*tiered)
		}
		for i := range cfg.ModelRouteVariants {
			v := &cfg.ModelRouteVariants[i]
			if v.VariantID == tiered.VariantID {
				continue
			}
			if useFamily {
				if v.Kind == model.ModelVariantTiered {
					continue
				}
				if model.CatalogFamilyBase(*v) != familyBase {
					continue
				}
			} else if !slices.Contains(ids, v.VariantID) {
				continue
			}
			if !isConcreteVariantRoutable(*v, bindingByID, providersByID, effectiveRuntimeIDs) {
				continue
			}
			candidates = append(candidates, v)
		}
	}

	if len(tiered.TierMemberVariantIDs) > 0 {
		collect(tiered.TierMemberVariantIDs, false)
	} else {
		collect(nil, true)
	}
	return preferredVariant(candidates)
}

// resolveSyntheticTieredVariant 按 "-tiered" 后缀合成解析成员变体。
func resolveSyntheticTieredVariant(
	cfg model.AppConfig,
	normalizedRequestedID string,
	bindingByID map[string]model.ProviderModelBinding,
	providersByID map[string]model.Provider,
	effectiveRuntimeIDs map[string]string,
) *model.ModelRouteVariant {
	familyBase, ok := strings.CutSuffix(normalizedRequestedID, "-tiered")
	if !ok {
		return nil
	}

	var candidates []*model.ModelRouteVariant
	for i := range cfg.ModelRouteVariants {
		v := &cfg.ModelRouteVariants[i]
		if v.Kind == model.ModelVariantTiered {
			continue
		}
		if model.CatalogFamilyBase(*v) != familyBase {
			continue
		}
		if !isConcreteVariantRoutable(*v, bindingByID, providersByID, effectiveRuntimeIDs) {
			continue
		}
		candidates = append(candidates, v)
	}
	return preferredVariant(candidates)
}

// isConcreteVariantRoutable 判定具体变体当前是否可路由。
func isConcreteVariantRoutable(
	variant model.ModelRouteVariant,
	bindingByID map[string]model.ProviderModelBinding,
	providersByID map[string]model.Provider,
	effectiveRuntimeIDs map[string]string,
) bool {
	if !variant.Enabled || variant.Kind == model.ModelVariantTiered {
		return false
	}
	if effectiveRuntimeIDs[variant.VariantID] == "" {
		return false
	}
	if variant.BindingID == nil {
		return false
	}
	binding, ok := bindingByID[*variant.BindingID]
	if !ok || !binding.Enabled {
		return false
	}
	provider, ok := providersByID[binding.ProviderConfigID]
	return ok && provider.Enabled
}

// officialImageKeywords 官方生图模型关键词。
var officialImageKeywords = []string{
	"flash-image", "imagen", "nano-banana", "image-generation", "image_generation",
	"text-to-image", "text2image", "image-to-image", "image2image", "text-to-video",
	"text2video", "dall-e", "dalle", "gpt-image", "gpt_image", "flux", "midjourney",
	"sdxl", "stable-diffusion", "stable_diffusion", "stable-image", "recraft", "ideogram",
	"kling", "cogview", "grok-imagine", "imagine", "hunyuan-image", "hunyuan-video",
	"doubao-image", "wanx",
}

type modalityFieldSet struct {
	ResponseModalities      any `json:"responseModalities"`
	ResponseModalitiesSnake any `json:"response_modalities"`
	OutputModalities        any `json:"outputModalities"`
	OutputModalitiesSnake   any `json:"output_modalities"`
}

func (m *modalityFieldSet) firstPresent() (any, bool) {
	if m == nil {
		return nil, false
	}
	for _, v := range []any{
		m.ResponseModalities,
		m.ResponseModalitiesSnake,
		m.OutputModalities,
		m.OutputModalitiesSnake,
	} {
		if v != nil {
			return v, true
		}
	}
	return nil, false
}

type modalityContainer struct {
	modalityFieldSet
	GenerationConfig *modalityFieldSet `json:"generationConfig"`
}

type modalityRequestEnvelope struct {
	modalityContainer
	Request *modalityContainer `json:"request"`
}

// RequestWantsImageOutput 从请求体判断是否显式要求图片输出。
//
// 取值顺序：generationConfig -> payload 顶层 -> root，
// 支持数组与逗号分隔字符串两种形态。
// 采用轻量结构体跳过 contents/messages 大数组，避免全量反序列化 map[string]any 导致内存放大。
func RequestWantsImageOutput(body []byte) bool {
	if len(body) == 0 {
		return false
	}
	if !requestctx.ContainsFoldASCII(body, "modalities") && !bytes.Contains(body, []byte(`\u`)) {
		return false
	}
	var env modalityRequestEnvelope
	if err := json.Unmarshal(body, &env); err != nil {
		return false
	}

	payload := &env.modalityContainer
	if env.Request != nil {
		payload = env.Request
	}

	var raw any
	for _, src := range []*modalityFieldSet{payload.GenerationConfig, &payload.modalityFieldSet, &env.modalityFieldSet} {
		if v, ok := src.firstPresent(); ok {
			raw = v
			break
		}
	}
	for _, v := range normalizeModalityValues(raw) {
		switch v {
		case "image", "images":
			return true
		}
	}
	return false
}

// normalizeModalityValues 把模态字段归一化为小写字符串列表。
func normalizeModalityValues(raw any) []string {
	switch v := raw.(type) {
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if s, ok := item.(string); ok {
				out = append(out, strings.ToLower(strings.TrimSpace(s)))
			}
		}
		return out
	case string:
		parts := strings.Split(v, ",")
		out := make([]string, 0, len(parts))
		for _, p := range parts {
			out = append(out, strings.ToLower(strings.TrimSpace(p)))
		}
		return out
	}
	return nil
}

// IsOfficialImageModelID 判定请求 ID 是否为官方生图模型。
func IsOfficialImageModelID(modelID string) bool {
	lower := strings.ToLower(modelID)
	for _, kw := range officialImageKeywords {
		if strings.Contains(lower, kw) {
			return true
		}
	}
	imageIndex := strings.Index(lower, "image")
	if imageIndex < 0 {
		return false
	}
	suffix := strings.TrimLeft(lower[imageIndex+len("image"):], "-_ ")
	if suffix == "" {
		return false
	}
	first := suffix[0]
	return (first >= '0' && first <= '9') || first == 'v'
}

// findActiveCustomImageVariant 查找当前可路由的生图变体。
func findActiveCustomImageVariant(
	cfg model.AppConfig,
	bindingByID map[string]model.ProviderModelBinding,
	providersByID map[string]model.Provider,
	effectiveRuntimeIDs map[string]string,
) *model.ModelRouteVariant {
	for i := range cfg.ModelRouteVariants {
		v := &cfg.ModelRouteVariants[i]
		if !isConcreteVariantRoutable(*v, bindingByID, providersByID, effectiveRuntimeIDs) {
			continue
		}
		binding, ok := bindingByID[*v.BindingID]
		if !ok {
			continue
		}
		if slices.Contains(binding.Capabilities.Roles, model.ModelRoleImageGeneration) ||
			slices.Contains(binding.Capabilities.OutputModalities, model.ModelModalityImage) {
			return v
		}
	}
	return nil
}

// resolveImageGenerationVariant 按生图意图解析重定向目标。
func resolveImageGenerationVariant(
	cfg model.AppConfig,
	normalizedRequestedID string,
	wantsImageOutput bool,
	bindingByID map[string]model.ProviderModelBinding,
	providersByID map[string]model.Provider,
	effectiveRuntimeIDs map[string]string,
) *model.ModelRouteVariant {
	if !wantsImageOutput && !IsOfficialImageModelID(normalizedRequestedID) {
		return nil
	}
	return findActiveCustomImageVariant(cfg, bindingByID, providersByID, effectiveRuntimeIDs)
}

// preferredVariant 按推理档位优先级优选候选。
func preferredVariant(candidates []*model.ModelRouteVariant) *model.ModelRouteVariant {
	if len(candidates) == 0 {
		return nil
	}
	for _, level := range model.ReasoningLevelPriority {
		for _, v := range candidates {
			if v.ReasoningProfile != nil && v.ReasoningProfile.Level != nil && *v.ReasoningProfile.Level == level {
				return v
			}
		}
	}
	return candidates[0]
}

func buildBYOKRoute(
	variant *model.ModelRouteVariant,
	bindings map[string]model.ProviderModelBinding,
	providers map[string]model.Provider,
) (*BYOKRoute, bool) {
	if variant.BindingID == nil {
		return nil, false
	}
	binding, ok := bindings[*variant.BindingID]
	if !ok || !binding.Enabled {
		return nil, false
	}
	provider, ok := providers[binding.ProviderConfigID]
	if !ok || !provider.Enabled {
		return nil, false
	}

	canonical := ""
	if binding.CanonicalModelID != nil {
		canonical = *binding.CanonicalModelID
	}

	display := variant.DisplayName
	if display == "" {
		display = binding.DisplayName
	}

	return &BYOKRoute{
		VariantID:        variant.VariantID,
		BindingID:        binding.BindingID,
		ProviderModelID:  binding.ProviderModelID,
		CanonicalModelID: canonical,
		DisplayName:      display,
		Provider:         provider,
		Variant:          variant,
		Binding:          &binding,
	}, true
}

// BuildUpstreamURL 按 Provider 协议与配置拼装真实上游请求地址。
func BuildUpstreamURL(provider model.Provider, providerModelID string, stream bool) (string, error) {
	providerModelID = model.StripContextWindowSuffix(strings.TrimSpace(providerModelID))
	base := strings.TrimRight(strings.TrimSpace(provider.BaseURL), "/")
	if base == "" {
		if provider.GenerateEndpoint != nil {
			base = strings.TrimRight(strings.TrimSpace(*provider.GenerateEndpoint), "/")
		}
	}
	if base == "" {
		return "", fmt.Errorf("provider %s 未配置 base_url", provider.ID)
	}

	// 显式 generate_endpoint 优先，支持 {model} 占位符
	if provider.GenerateEndpoint != nil {
		raw := strings.TrimSpace(*provider.GenerateEndpoint)
		if raw != "" {
			if strings.Contains(raw, "{model}") {
				target := strings.ReplaceAll(raw, "{model}", url.PathEscape(providerModelID))
				if provider.Protocol == model.ProtocolGeminiGenerateContent {
					return normalizeGeminiUpstreamURL(target, stream)
				}
				return target, nil
			}
			// 未带占位符但已包含完整路径时直接使用
			if strings.Contains(raw, "://") && strings.Contains(raw, "/") &&
				!strings.HasSuffix(raw, "/v1") && !strings.HasSuffix(raw, "/v1beta") {
				if provider.Protocol == model.ProtocolGeminiGenerateContent {
					return normalizeGeminiUpstreamURL(raw, stream)
				}
				return raw, nil
			}
		}
	}

	switch provider.Protocol {
	case model.ProtocolOpenAIChatCompletions:
		if strings.HasSuffix(base, "/chat/completions") {
			return base, nil
		}
		return base + "/chat/completions", nil
	case model.ProtocolOpenAIResponses:
		if strings.HasSuffix(base, "/responses") {
			return base, nil
		}
		return base + "/responses", nil
	case model.ProtocolAnthropicMessages:
		if strings.HasSuffix(base, "/messages") {
			return base, nil
		}
		return base + "/messages", nil
	case model.ProtocolGeminiGenerateContent:
		method := "generateContent"
		if stream {
			method = "streamGenerateContent"
		}
		prefix := base
		// Vertex AI 等地址的版本段位于路径中部（/v1/publishers/google），已含版本时不再追加
		if !network.HasAPIVersionSegment(prefix) {
			prefix += "/v1beta"
		}
		target := prefix + "/models/" + url.PathEscape(providerModelID) + ":" + method
		if stream {
			target += "?alt=sse"
		}
		return target, nil
	default:
		return "", fmt.Errorf("不支持的 Provider 协议: %s", provider.Protocol)
	}
}

// normalizeGeminiUpstreamURL 精确改写 Gemini 自定义端点路径后缀与 alt=sse 参数，保留原有 query 参数与路径转义。
func normalizeGeminiUpstreamURL(endpoint string, stream bool) (string, error) {
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return "", fmt.Errorf("Gemini 生成端点无效: %w", err)
	}
	from, to := ":streamGenerateContent", ":generateContent"
	if stream {
		from, to = to, from
	}
	path, converted := strings.CutSuffix(parsed.Path, from)
	if converted {
		rawPath, _ := strings.CutSuffix(parsed.EscapedPath(), from)
		parsed.Path = path + to
		if rawPath != "" {
			parsed.RawPath = rawPath + to
		} else {
			parsed.RawPath = ""
		}
	}
	query := parsed.Query()
	if stream && (converted || strings.HasSuffix(parsed.Path, ":streamGenerateContent")) && query.Get("alt") != "sse" {
		query.Set("alt", "sse")
		parsed.RawQuery = query.Encode()
	} else if !stream && query.Get("alt") == "sse" && (converted || strings.HasSuffix(parsed.Path, ":generateContent")) {
		query.Del("alt")
		parsed.RawQuery = query.Encode()
	}
	return parsed.String(), nil
}

// ApplyProviderAuth 按协议写入真实鉴权头，并叠加用户自定义 headers / header_overrides。
// 应用顺序：协议鉴权 -> headers -> headerOverrides（统一委托 pkg/network.ApplyProviderHeaders）。
func ApplyProviderAuth(header http.Header, provider model.Provider) {
	network.ApplyProviderHeaders(header, provider)
}
