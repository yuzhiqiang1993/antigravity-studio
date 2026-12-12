package byok

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
)

// BuildUpstreamURL 按 Provider 协议与配置拼装真实上游请求地址。
func BuildUpstreamURL(provider model.Provider, providerModelID string, stream bool) (string, error) {
	return buildUpstreamURL(provider, providerModelID, stream, false)
}

// BuildToolProbeURL 使用相同的上游路由，按工具探测的响应模式处理 Gemini 自定义端点。
func BuildToolProbeURL(provider model.Provider, providerModelID string, stream bool) (string, error) {
	return buildUpstreamURL(provider, providerModelID, stream, true)
}

func buildUpstreamURL(provider model.Provider, modelID string, stream, toolProbe bool) (string, error) {
	var endpoint string
	if provider.GenerateEndpoint != nil {
		endpoint = strings.TrimSpace(*provider.GenerateEndpoint)
	}
	base := strings.TrimRight(strings.TrimSpace(provider.BaseURL), "/")
	if base == "" {
		base = strings.TrimRight(endpoint, "/")
	}
	if base == "" {
		return "", fmt.Errorf("provider %s 未配置 base_url", provider.ID)
	}

	modelID = model.StripContextWindowSuffix(strings.TrimSpace(modelID))
	// 含占位符或完整路径的显式端点优先，单独的版本前缀仍需补齐协议路径。
	fullURL := strings.Contains(endpoint, "://") && !strings.HasSuffix(endpoint, "/v1") && !strings.HasSuffix(endpoint, "/v1beta")
	if strings.Contains(endpoint, "{model}") || fullURL {
		endpoint = strings.ReplaceAll(endpoint, "{model}", url.PathEscape(modelID))
		if provider.Protocol != model.ProtocolGeminiGenerateContent {
			return endpoint, nil
		}
		return normalizeGeminiUpstreamURL(endpoint, stream, toolProbe)
	}

	var suffix string
	switch provider.Protocol {
	case model.ProtocolOpenAIChatCompletions:
		suffix = "/chat/completions"
	case model.ProtocolOpenAIResponses:
		suffix = "/responses"
	case model.ProtocolAnthropicMessages:
		suffix = "/messages"
	case model.ProtocolGeminiGenerateContent:
		// Vertex AI 等地址的版本段位于路径中部（/v1/publishers/google）。
		if !network.HasAPIVersionSegment(base) {
			base += "/v1beta"
		}
		endpoint = base + "/models/" + url.PathEscape(modelID)
		if stream {
			endpoint += ":streamGenerateContent?alt=sse"
		} else {
			endpoint += ":generateContent"
		}
		if toolProbe {
			return normalizeGeminiUpstreamURL(endpoint, stream, true)
		}
		return endpoint, nil
	default:
		return "", fmt.Errorf("不支持的 Provider 协议: %s", provider.Protocol)
	}
	if strings.HasSuffix(base, suffix) {
		return base, nil
	}
	return base + suffix, nil
}

// normalizeGeminiUpstreamURL 仅切换路径末尾的方法，保留模型 ID 的转义和其他查询参数。
func normalizeGeminiUpstreamURL(endpoint string, stream, toolProbe bool) (string, error) {
	parsed, err := url.Parse(endpoint)
	if err != nil {
		if toolProbe {
			return "", fmt.Errorf("Gemini 工具探测的生成端点无效")
		}
		return "", fmt.Errorf("Gemini 生成端点无效: %w", err)
	}
	from, to := ":streamGenerateContent", ":generateContent"
	if stream {
		from, to = to, from
	}
	if path, ok := strings.CutSuffix(parsed.Path, from); ok {
		rawPath, _ := strings.CutSuffix(parsed.EscapedPath(), from)
		parsed.Path = path + to
		parsed.RawPath = rawPath + to
	}

	// 正式转发只处理标准方法后缀。工具探测还兼容方法后带路径的网关，并确保非流式请求不走 SSE。
	handleAlt := strings.HasSuffix(parsed.Path, to)
	if toolProbe {
		handleAlt = !stream || strings.Contains(parsed.Path, to)
	}
	if !handleAlt {
		return parsed.String(), nil
	}
	query := parsed.Query()
	if stream && query.Get("alt") != "sse" {
		query.Set("alt", "sse")
		parsed.RawQuery = query.Encode()
	} else if !stream && query.Get("alt") == "sse" {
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
