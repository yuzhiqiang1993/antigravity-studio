package catalog

import (
	"encoding/base64"
	"encoding/json"
	"regexp"
	"slices"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type catalogIconBrand string

const (
	iconBrandGemini   catalogIconBrand = "GEMINI"
	iconBrandClaude   catalogIconBrand = "CLAUDE"
	iconBrandOpenAI   catalogIconBrand = "OPENAI"
	iconBrandDeepSeek catalogIconBrand = "DEEPSEEK"
	iconBrandQwen     catalogIconBrand = "QWEN"
	iconBrandXAI      catalogIconBrand = "XAI"
	iconBrandGLM      catalogIconBrand = "GLM"
	iconBrandKimi     catalogIconBrand = "KIMI"
	iconBrandMiniMax  catalogIconBrand = "MINIMAX"
	iconBrandMeta     catalogIconBrand = "META"
	iconBrandMistral  catalogIconBrand = "MISTRAL"
	iconBrandCustom   catalogIconBrand = "CUSTOM"
)

type catalogIconDetails struct {
	URI     string
	DarkURI string
}

var (
	openaiShortModelPattern = regexp.MustCompile(`(?:^|[^a-z0-9])o[134](?:$|[^a-z0-9])`)
	xaiWordPattern          = regexp.MustCompile(`(?:^|[^a-z0-9])x-?ai(?:$|[^a-z0-9])`)
	glmWordPattern          = regexp.MustCompile(`(?:^|[^a-z0-9])(?:chat)?glm(?:$|[^a-z0-9])`)
)

// extractOfficialIconsByProvider 从官方目录容器按确定性顺序提取各 modelProvider 的 iconDetails，
// 供同品牌 BYOK 条目复用官方图标，保持与相邻官方模型视觉一致。
// 跳过禁用条目及 Orchestrator/Coordinator 复合入口，避免专属协调器图标串用到普通 BYOK 模型。
func extractOfficialIconsByProvider(models jsonwire.Object) map[string]catalogIconDetails {
	if len(models) == 0 {
		return nil
	}
	keys := make([]string, 0, len(models))
	for id := range models {
		keys = append(keys, id)
	}
	slices.Sort(keys)

	out := make(map[string]catalogIconDetails)
	for _, id := range keys {
		item, ok := jsonwire.AsObject(models[id])
		if !ok || isOrchestratorIconSource(id, item) {
			continue
		}
		if disabled, _ := item.Bool("disabled"); disabled {
			continue
		}
		provider := item.FirstString("modelProvider")
		if provider == "" {
			continue
		}
		if _, exists := out[provider]; exists {
			continue
		}
		if icon, ok := parseRawIconDetails(item["iconDetails"]); ok {
			out[provider] = icon
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func isOrchestratorIconSource(id string, item jsonwire.Object) bool {
	norm := strings.ToLower(model.NormalizeModelID(id))
	if norm == "gemini-pro-coordinator" || norm == "gemini-pro-orchestrator" || strings.HasPrefix(norm, "gemini-pro-orchestrator-") {
		return true
	}
	return strings.Contains(strings.ToLower(item.FirstString("displayName", "label")), "orchestrator")
}

func parseRawIconDetails(raw json.RawMessage) (catalogIconDetails, bool) {
	obj, ok := jsonwire.AsObject(raw)
	if !ok {
		return catalogIconDetails{}, false
	}
	uri := obj.FirstString("uri")
	darkURI := obj.FirstString("darkUri", "dark_uri")
	if uri == "" && darkURI == "" {
		return catalogIconDetails{}, false
	}
	return catalogIconDetails{URI: uri, DarkURI: darkURI}, true
}

func (d catalogIconDetails) toMap() map[string]string {
	out := make(map[string]string, 2)
	if d.URI != "" {
		out["uri"] = d.URI
	}
	if d.DarkURI != "" && d.DarkURI != d.URI {
		out["darkUri"] = d.DarkURI
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// resolveBYOKIconDetails 为 BYOK 目录条目生成宿主兼容的 iconDetails（https 或 data:image/svg+xml;base64）。
func resolveBYOKIconDetails(
	binding model.ProviderModelBinding,
	provider model.Provider,
	displayName string,
	officialByProvider map[string]catalogIconDetails,
) map[string]string {
	brand := resolveCatalogIconBrand(binding, provider, displayName)
	switch brand {
	case iconBrandGemini:
		if icon, ok := officialByProvider["MODEL_PROVIDER_GOOGLE"]; ok {
			return icon.toMap()
		}
	case iconBrandClaude:
		if icon, ok := officialByProvider["MODEL_PROVIDER_ANTHROPIC"]; ok {
			return icon.toMap()
		}
	}
	return builtinBrandIcon(brand).toMap()
}

func resolveCatalogIconBrand(binding model.ProviderModelBinding, provider model.Provider, displayName string) catalogIconBrand {
	canonical := ""
	if binding.CanonicalModelID != nil {
		canonical = *binding.CanonicalModelID
	}
	modelSignal := strings.ToLower(strings.Join([]string{
		binding.ProviderModelID,
		canonical,
		binding.DisplayName,
		displayName,
	}, " "))
	if brand := matchIconBrandByText(modelSignal); brand != "" {
		return brand
	}

	vendorSignal := strings.ToLower(strings.Join([]string{
		binding.ProviderVendor,
		provider.Name,
		provider.BaseURL,
	}, " "))
	if brand := matchIconBrandByVendor(vendorSignal); brand != "" {
		return brand
	}

	switch provider.Protocol {
	case model.ProtocolGeminiGenerateContent:
		return iconBrandGemini
	case model.ProtocolAnthropicMessages:
		return iconBrandClaude
	}
	return iconBrandCustom
}

func matchIconBrandByText(lower string) catalogIconBrand {
	switch {
	case strings.Contains(lower, "gemini") || strings.Contains(lower, "gemma") ||
		strings.Contains(lower, "imagen") || strings.Contains(lower, "veo"):
		return iconBrandGemini
	case strings.Contains(lower, "claude") || strings.Contains(lower, "sonnet") ||
		strings.Contains(lower, "opus") || strings.Contains(lower, "haiku"):
		return iconBrandClaude
	case strings.Contains(lower, "gpt") || strings.Contains(lower, "chatgpt") ||
		strings.Contains(lower, "codex") || openaiShortModelPattern.MatchString(lower):
		return iconBrandOpenAI
	case strings.Contains(lower, "deepseek"):
		return iconBrandDeepSeek
	case strings.Contains(lower, "qwen") || strings.Contains(lower, "qwq"):
		return iconBrandQwen
	case strings.Contains(lower, "grok") || xaiWordPattern.MatchString(lower):
		return iconBrandXAI
	case glmWordPattern.MatchString(lower):
		return iconBrandGLM
	case strings.Contains(lower, "kimi") || strings.Contains(lower, "moonshot"):
		return iconBrandKimi
	case strings.Contains(lower, "minimax") || strings.Contains(lower, "abab"):
		return iconBrandMiniMax
	case strings.Contains(lower, "llama"):
		return iconBrandMeta
	case strings.Contains(lower, "mistral") || strings.Contains(lower, "codestral") ||
		strings.Contains(lower, "pixtral") || strings.Contains(lower, "devstral") ||
		strings.Contains(lower, "mixtral"):
		return iconBrandMistral
	default:
		return ""
	}
}

func matchIconBrandByVendor(lower string) catalogIconBrand {
	switch {
	case strings.Contains(lower, "google") || strings.Contains(lower, "vertex") || strings.Contains(lower, "gemini"):
		return iconBrandGemini
	case strings.Contains(lower, "anthropic") || strings.Contains(lower, "claude"):
		return iconBrandClaude
	case (strings.Contains(lower, "openai") && !strings.Contains(lower, "compatible")) || strings.Contains(lower, "codex"):
		return iconBrandOpenAI
	case strings.Contains(lower, "deepseek"):
		return iconBrandDeepSeek
	case strings.Contains(lower, "qwen") || strings.Contains(lower, "alibaba") || strings.Contains(lower, "dashscope"):
		return iconBrandQwen
	case strings.Contains(lower, "grok") || xaiWordPattern.MatchString(lower):
		return iconBrandXAI
	case strings.Contains(lower, "zhipu") || strings.Contains(lower, "bigmodel") || glmWordPattern.MatchString(lower):
		return iconBrandGLM
	case strings.Contains(lower, "moonshot") || strings.Contains(lower, "kimi"):
		return iconBrandKimi
	case strings.Contains(lower, "minimax"):
		return iconBrandMiniMax
	case strings.Contains(lower, "meta"):
		return iconBrandMeta
	case strings.Contains(lower, "mistral"):
		return iconBrandMistral
	default:
		return ""
	}
}

func svgDataURI(svg string) string {
	return "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(svg))
}

func builtinBrandIcon(brand catalogIconBrand) catalogIconDetails {
	if icon, ok := builtinBrandIcons[brand]; ok {
		return icon
	}
	return builtinBrandIcons[iconBrandCustom]
}

var builtinBrandIcons = map[catalogIconBrand]catalogIconDetails{
	iconBrandGemini: {
		URI: svgDataURI(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><defs><linearGradient id="g" x1="2" y1="2" x2="22" y2="22" gradientUnits="userSpaceOnUse"><stop offset="0" stop-color="#4285F4"/><stop offset="0.38" stop-color="#9B72CB"/><stop offset="0.72" stop-color="#D96570"/><stop offset="1" stop-color="#F4B400"/></linearGradient></defs><path fill="url(#g)" d="M12 2c.6 5.4 4.6 9.4 10 10-5.4.6-9.4 4.6-10 10-.6-5.4-4.6-9.4-10-10 5.4-.6 9.4-4.6 10-10z"/></svg>`),
	},
	iconBrandClaude: {
		URI: svgDataURI(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><g stroke="#D97757" stroke-width="2.1" stroke-linecap="round"><line x1="12" y1="2.5" x2="12" y2="21.5"/><line x1="2.5" y1="12" x2="21.5" y2="12"/><line x1="5.3" y1="5.3" x2="18.7" y2="18.7"/><line x1="18.7" y1="5.3" x2="5.3" y2="18.7"/><line x1="8.4" y1="3.3" x2="15.6" y2="20.7"/><line x1="20.7" y1="8.4" x2="3.3" y2="15.6"/></g></svg>`),
	},
	iconBrandOpenAI: {
		URI:     svgDataURI(openAIIconSVG("#18181B")),
		DarkURI: svgDataURI(openAIIconSVG("#F4F4F5")),
	},
	iconBrandDeepSeek: {
		URI:     svgDataURI(deepSeekIconSVG("#4D6BFE")),
		DarkURI: svgDataURI(deepSeekIconSVG("#748EFF")),
	},
	iconBrandQwen: {
		URI:     svgDataURI(qwenIconSVG("#615CED")),
		DarkURI: svgDataURI(qwenIconSVG("#8F8BFF")),
	},
	iconBrandXAI: {
		URI:     svgDataURI(xaiIconSVG("#18181B")),
		DarkURI: svgDataURI(xaiIconSVG("#F4F4F5")),
	},
	iconBrandGLM: {
		URI:     svgDataURI(glmIconSVG("#3B5BFF")),
		DarkURI: svgDataURI(glmIconSVG("#7C94FF")),
	},
	iconBrandKimi: {
		URI:     svgDataURI(kimiIconSVG("#18181B")),
		DarkURI: svgDataURI(kimiIconSVG("#F4F4F5")),
	},
	iconBrandMiniMax: {
		URI: svgDataURI(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><defs><linearGradient id="m" x1="3" y1="4" x2="21" y2="20" gradientUnits="userSpaceOnUse"><stop offset="0" stop-color="#FF3B6B"/><stop offset="1" stop-color="#FF8F3F"/></linearGradient></defs><path fill="none" stroke="url(#m)" stroke-width="2.6" stroke-linecap="round" stroke-linejoin="round" d="M3.5 18V7.2c0-.9 1.1-1.3 1.7-.7L12 13.4l6.8-6.9c.6-.6 1.7-.2 1.7.7V18"/></svg>`),
	},
	iconBrandMeta: {
		URI:     svgDataURI(metaIconSVG("#0668E1")),
		DarkURI: svgDataURI(metaIconSVG("#4EA1FF")),
	},
	iconBrandMistral: {
		URI: svgDataURI(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><rect x="3" y="4" width="4" height="3.2" fill="#FFD800"/><rect x="17" y="4" width="4" height="3.2" fill="#FFD800"/><rect x="3" y="7.2" width="7.2" height="3.2" fill="#FFAF00"/><rect x="13.8" y="7.2" width="7.2" height="3.2" fill="#FFAF00"/><rect x="3" y="10.4" width="18" height="3.2" fill="#FF8205"/><rect x="3" y="13.6" width="4" height="3.2" fill="#FA500F"/><rect x="10" y="13.6" width="4" height="3.2" fill="#FA500F"/><rect x="17" y="13.6" width="4" height="3.2" fill="#FA500F"/><rect x="3" y="16.8" width="4" height="3.2" fill="#E10500"/><rect x="17" y="16.8" width="4" height="3.2" fill="#E10500"/></svg>`),
	},
	iconBrandCustom: {
		URI:     svgDataURI(customIconSVG("#52525B")),
		DarkURI: svgDataURI(customIconSVG("#D4D4D8")),
	},
}

func openAIIconSVG(color string) string {
	return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path fill="` + color + `" d="M21.2 10.1a5.4 5.4 0 0 0-.5-4.4 5.5 5.5 0 0 0-5.9-2.6A5.4 5.4 0 0 0 10.7 1.3a5.5 5.5 0 0 0-5.2 3.8 5.4 5.4 0 0 0-3.6 2.6 5.5 5.5 0 0 0 .7 6.4 5.4 5.4 0 0 0 .5 4.4 5.5 5.5 0 0 0 5.9 2.6 5.4 5.4 0 0 0 4.1 1.8 5.5 5.5 0 0 0 5.2-3.8 5.4 5.4 0 0 0 3.6-2.6 5.5 5.5 0 0 0-.7-6.4zm-8.1 11a4.1 4.1 0 0 1-2.6-.9l.1-.1 4.4-2.5a.7.7 0 0 0 .4-.6v-6.1l1.9 1.1v5.1a4.1 4.1 0 0 1-4.2 4zm-8.8-3.8a4.1 4.1 0 0 1-.5-2.7l.1.1 4.4 2.5a.7.7 0 0 0 .7 0l5.3-3.1v2.2l-4.4 2.5a4.1 4.1 0 0 1-5.6-1.5zm-1.1-9.5a4.1 4.1 0 0 1 2.1-1.8v5.2a.7.7 0 0 0 .4.6l5.3 3.1-1.9 1.1-4.4-2.5a4.1 4.1 0 0 1-1.5-5.7zm15.2 3.5-5.3-3.1 1.9-1.1 4.4 2.5a4.1 4.1 0 0 1-.6 7.4v-5.1a.7.7 0 0 0-.4-.6zm1.8-2.8-.1-.1-4.4-2.5a.7.7 0 0 0-.7 0L9.7 9V6.8l4.4-2.5a4.1 4.1 0 0 1 6.1 4.2zM8.6 12.4 6.7 11.3V6.2a4.1 4.1 0 0 1 6.7-3.1l-.1.1-4.4 2.5a.7.7 0 0 0-.3.6v6.1zm1-2.2 2.4-1.4 2.4 1.4v2.8L12 14.4 9.6 13v-2.8z"/></svg>`
}

func deepSeekIconSVG(color string) string {
	return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path fill="` + color + `" d="M19.8 9.2c-.8-1.4-2.4-2.1-3.9-1.7-.9-2-3-3.4-5.4-3.4-3.4 0-6.1 2.7-6.1 6.1 0 1.4.5 2.7 1.3 3.7-.7 1.1-1.1 2.3-1.1 3.6 0 1.3 1.1 2.4 2.4 2.4h6.7c3.9 0 7.1-3.1 7.1-7 0-1.3-.3-2.6-1-3.7zm-9.4 4.1a1.5 1.5 0 1 1 0-3 1.5 1.5 0 0 1 0 3zm5.2.9c-1.1 1.2-2.8 1.7-4.5 1.3l.6-1.6c1.1.3 2.2 0 2.9-.8l1 1.1z"/></svg>`
}

func qwenIconSVG(color string) string {
	return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path fill="none" stroke="` + color + `" stroke-width="2.1" stroke-linejoin="round" d="M12 2.6 19.8 7v9.2L12 20.8l-7.8-4.6V7L12 2.6z"/><path fill="` + color + `" d="M12 7.2 15.8 12 12 16.8 8.2 12 12 7.2z"/></svg>`
}

func xaiIconSVG(color string) string {
	return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path fill="none" stroke="` + color + `" stroke-width="2.3" stroke-linecap="round" d="M5 19L19 5M6.5 6.5l5 5M12.5 12.5l5 5"/></svg>`
}

func glmIconSVG(color string) string {
	return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path fill="none" stroke="` + color + `" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" d="M5.5 6.5h13L5.5 17.5h13"/><circle cx="18.5" cy="12" r="2" fill="` + color + `"/></svg>`
}

func kimiIconSVG(color string) string {
	return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path fill="none" stroke="` + color + `" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" d="M6.5 5v14M16.5 5 8.5 12l8.5 7"/><circle cx="18.5" cy="6.5" r="2" fill="` + color + `"/></svg>`
}

func metaIconSVG(color string) string {
	return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path fill="none" stroke="` + color + `" stroke-width="2.3" stroke-linecap="round" stroke-linejoin="round" d="M7.5 16.8c-2.6 0-4.5-2.1-4.5-4.8s2-4.8 4.5-4.8c2.3 0 3.7 1.8 4.5 3.6.8-1.8 2.2-3.6 4.5-3.6 2.5 0 4.5 2.1 4.5 4.8s-1.9 4.8-4.5 4.8c-2.3 0-3.7-1.8-4.5-3.6-.8 1.8-2.2 3.6-4.5 3.6z"/></svg>`
}

func customIconSVG(color string) string {
	return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><rect x="4" y="4" width="16" height="16" rx="4" fill="none" stroke="` + color + `" stroke-width="2"/><circle cx="12" cy="12" r="3" fill="` + color + `"/></svg>`
}
