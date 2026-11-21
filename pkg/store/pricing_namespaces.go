package store

import (
	"net/url"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func normalizeProviderNamespaces(src map[string][]string) map[string][]string {
	if len(src) == 0 {
		return nil
	}
	out := make(map[string][]string, len(src))
	for rawProvider, namespaces := range src {
		pKey := pricingKey(rawProvider)
		if pKey == "" || len(namespaces) == 0 {
			continue
		}
		var clean []string
		for _, ns := range namespaces {
			nsKey := pricingKey(ns)
			if nsKey == "" {
				continue
			}
			dup := false
			for _, existing := range clean {
				if existing == nsKey {
					dup = true
					break
				}
			}
			if !dup {
				clean = append(clean, nsKey)
			}
		}
		if len(clean) > 0 {
			out[pKey] = clean
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// BuildProviderPricingNamespaces 从已配置的公网官方/主流聚合供应商端点提取可信计费目录命名空间。
// 自建/本地网关（如 127.0.0.1、自定义中转域名）不参与自动推断，保持严格隔离。
func BuildProviderPricingNamespaces(providers []model.Provider) map[string][]string {
	if len(providers) == 0 {
		return nil
	}
	var out map[string][]string
	for _, p := range providers {
		id := pricingKey(p.ID)
		if id == "" {
			continue
		}
		ns := inferCatalogNamespacesFromBaseURL(p.BaseURL)
		if len(ns) == 0 {
			continue
		}
		if out == nil {
			out = make(map[string][]string)
		}
		out[id] = ns
	}
	return out
}

func inferCatalogNamespacesFromBaseURL(rawURL string) []string {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return nil
	}
	if !strings.Contains(trimmed, "://") {
		trimmed = "https://" + trimmed
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return nil
	}
	host := strings.ToLower(strings.TrimSpace(parsed.Hostname()))
	if host == "" {
		return nil
	}
	switch {
	case host == "api.openai.com":
		return []string{"openai"}
	case host == "api.anthropic.com":
		return []string{"anthropic"}
	case host == "generativelanguage.googleapis.com":
		return []string{"google"}
	case host == "aiplatform.googleapis.com" || strings.HasSuffix(host, "-aiplatform.googleapis.com"):
		return []string{"google-vertex", "google-vertex-anthropic", "google"}
	case host == "api.x.ai":
		return []string{"xai"}
	case host == "api.deepseek.com":
		return []string{"deepseek"}
	case host == "openrouter.ai":
		return []string{"openrouter"}
	case host == "api.groq.com":
		return []string{"groq"}
	case host == "api.together.xyz":
		return []string{"togetherai"}
	case host == "api.fireworks.ai":
		return []string{"fireworks-ai"}
	case host == "api.cerebras.ai":
		return []string{"cerebras"}
	case host == "api.sambanova.ai":
		return []string{"sambanova"}
	case host == "api.mistral.ai":
		return []string{"mistral"}
	case host == "api.cohere.ai" || host == "api.cohere.com":
		return []string{"cohere"}
	case host == "api.moonshot.cn":
		return []string{"moonshotai-cn", "moonshotai"}
	case host == "api.moonshot.ai":
		return []string{"moonshotai"}
	case host == "open.bigmodel.cn":
		return []string{"zhipuai"}
	case host == "api.deepinfra.com":
		return []string{"deepinfra"}
	case host == "api.siliconflow.cn":
		return []string{"siliconflow-cn", "siliconflow"}
	case host == "api.siliconflow.com":
		return []string{"siliconflow"}
	case host == "api.perplexity.ai":
		return []string{"perplexity"}
	case host == "integrate.api.nvidia.com":
		return []string{"nvidia"}
	case host == "router.huggingface.co":
		return []string{"huggingface"}
	case host == "dashscope.aliyuncs.com":
		return []string{"alibaba-cn", "alibaba"}
	case host == "dashscope-intl.aliyuncs.com":
		return []string{"alibaba"}
	case host == "api.minimax.chat" || host == "api.minimaxi.com":
		return []string{"minimax-cn", "minimax"}
	case strings.HasSuffix(host, ".volces.com"):
		return []string{"volcengine"}
	default:
		return nil
	}
}
