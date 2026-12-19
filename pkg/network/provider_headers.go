package network

import (
	"net/http"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// ProviderHeaderOption 控制 ApplyProviderHeaders 的协议鉴权头行为。
type ProviderHeaderOption func(*providerHeaderConfig)

type providerHeaderConfig struct {
	dualBearerCompat bool
}

// WithDualBearerCompat 为 Anthropic/Gemini 协议额外双写 Authorization: Bearer（部分模型目录网关仅认 Bearer）。
func WithDualBearerCompat() ProviderHeaderOption {
	return func(c *providerHeaderConfig) {
		c.dualBearerCompat = true
	}
}

// ApplyProviderHeaders 按 Provider 协议统一写入鉴权头，并按固定优先级叠加 Headers 与 HeaderOverrides。
// 应用顺序：协议鉴权 -> provider.Headers -> provider.HeaderOverrides。
func ApplyProviderHeaders(header http.Header, provider model.Provider, opts ...ProviderHeaderOption) {
	if header == nil {
		return
	}
	var cfg providerHeaderConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	apiKey := ""
	if provider.APIKey != nil {
		apiKey = strings.TrimSpace(*provider.APIKey)
	}

	switch provider.Protocol {
	case model.ProtocolAnthropicMessages:
		if apiKey != "" {
			if cfg.dualBearerCompat {
				header.Set(model.HeaderAuthorization, model.BearerPrefix+apiKey)
			} else {
				header.Del(model.HeaderAuthorization)
			}
			header.Set(model.HeaderXAPIKey, apiKey)
		}
		if header.Get("anthropic-version") == "" {
			header.Set("anthropic-version", "2023-06-01")
		}
	case model.ProtocolGeminiGenerateContent:
		if apiKey != "" {
			if cfg.dualBearerCompat {
				header.Set(model.HeaderAuthorization, model.BearerPrefix+apiKey)
			} else {
				header.Del(model.HeaderAuthorization)
			}
			header.Del(model.HeaderXAPIKey)
			header.Set(model.HeaderGoogleAPIKey, apiKey)
		}
	default:
		if apiKey != "" {
			header.Set(model.HeaderAuthorization, model.BearerPrefix+apiKey)
		}
	}

	for k, v := range provider.Headers {
		if strings.TrimSpace(k) == "" {
			continue
		}
		header.Set(k, v)
	}
	for k, v := range provider.HeaderOverrides {
		if strings.TrimSpace(k) == "" {
			continue
		}
		header.Set(k, v)
	}
}
