package network

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// 供应商模型目录探测。
//
// 1:1 对齐 CMP `ProviderAdapter.fetchModelCatalog` + `UniversalModelCatalogParser`：
// 按协议选择端点与鉴权头，宽容解析 OpenAI / Anthropic / Gemini / OpenRouter / Ollama 等
// 主流响应结构，返回真实模型元数据（而不是硬编码候选）。

const providerCatalogTimeout = 15 * time.Second

// ResolveModelsEndpoint 计算模型列表端点。
func ResolveModelsEndpoint(provider model.Provider) string {
	if provider.ModelsEndpoint != nil {
		if endpoint := strings.TrimSpace(*provider.ModelsEndpoint); endpoint != "" {
			return endpoint
		}
	}
	base := strings.TrimRight(strings.TrimSpace(provider.BaseURL), "/")
	if base == "" {
		return ""
	}
	if strings.HasSuffix(base, "/models") {
		return base
	}
	return base + "/models"
}

// FetchProviderModels 拉取上游模型列表。
//
// 纯探测：不写入任何配置，失败时通过 ErrorMessage 返回原因（不抛错），
// 便于前端在「添加供应商」向导里即时展示。
func FetchProviderModels(ctx context.Context, provider model.Provider) model.ProviderModelCatalogResult {
	endpoint := ResolveModelsEndpoint(provider)
	if endpoint == "" {
		return model.ProviderModelCatalogResult{ErrorMessage: "未配置 Base URL 或模型列表地址"}
	}

	timeout := providerCatalogTimeout
	if provider.ConnectTimeoutMs > 0 {
		timeout = time.Duration(provider.ConnectTimeoutMs) * time.Millisecond
		if timeout < 3*time.Second {
			timeout = 3 * time.Second
		}
	}
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, endpoint, nil)
	if err != nil {
		return model.ProviderModelCatalogResult{
			Endpoint:     endpoint,
			ErrorMessage: "构造请求失败: " + err.Error(),
			ErrorHint:    "请检查 Base URL 是否为合法的 http(s) 地址",
		}
	}
	applyCatalogAuth(req, provider)
	req.Header.Set("Accept", "application/json")

	client := &http.Client{Timeout: timeout}
	resp, err := client.Do(req)
	if err != nil {
		return model.ProviderModelCatalogResult{
			Endpoint:     endpoint,
			ErrorMessage: "请求失败: " + err.Error(),
			ErrorHint:    "无法连接上游：请检查网络、Base URL 是否可达，或是否需要配置出站代理",
		}
	}
	defer resp.Body.Close()

	body, readErr := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	result := model.ProviderModelCatalogResult{
		Endpoint:   endpoint,
		StatusCode: resp.StatusCode,
		RawBody:    string(body),
	}
	if readErr != nil {
		result.ErrorMessage = "读取响应失败: " + readErr.Error()
		return result
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		result.ErrorMessage = fmt.Sprintf("上游返回 HTTP %d", resp.StatusCode)
		result.ErrorHint = catalogErrorHint(resp.StatusCode)
		return result
	}

	models := ParseModelCatalog(body, provider.Protocol)
	if len(models) == 0 {
		result.ErrorMessage = "上游响应中没有可识别的模型"
		result.ErrorHint = "请确认该地址返回的是模型列表（GET /models），而不是网页或错误页"
		return result
	}
	result.Models = models
	return result
}

// catalogErrorHint 按状态码给出可操作的排查建议。
func catalogErrorHint(statusCode int) string {
	switch {
	case statusCode == http.StatusUnauthorized || statusCode == http.StatusForbidden:
		return "API Key 无效或无权限：请检查密钥是否正确、是否已过期，以及该密钥是否允许访问此模型列表"
	case statusCode == http.StatusNotFound:
		return "端点不存在：请确认 Base URL 是否包含正确的版本前缀（如 /v1），或填写自定义模型列表地址"
	case statusCode == http.StatusTooManyRequests:
		return "上游限流：请稍后重试，或检查该密钥的速率限制"
	case statusCode >= 500:
		return "上游服务异常：请稍后重试；若持续失败请联系供应商"
	default:
		return "请检查 Base URL、API Key 与供应商协议是否匹配"
	}
}

// applyCatalogAuth 按协议注入鉴权头，并合并 Provider 自定义头。
func applyCatalogAuth(req *http.Request, provider model.Provider) {
	apiKey := ""
	if provider.APIKey != nil {
		apiKey = strings.TrimSpace(*provider.APIKey)
	}
	if apiKey != "" {
		switch provider.Protocol {
		case model.ProtocolAnthropicMessages:
			req.Header.Set("x-api-key", apiKey)
			req.Header.Set("anthropic-version", "2023-06-01")
			// 部分网关只认 Bearer，双写以兼容
			req.Header.Set("Authorization", "Bearer "+apiKey)
		case model.ProtocolGeminiGenerateContent:
			req.Header.Set("x-goog-api-key", apiKey)
			req.Header.Set("Authorization", "Bearer "+apiKey)
		default:
			req.Header.Set("Authorization", "Bearer "+apiKey)
		}
	}
	for key, value := range provider.Headers {
		if strings.TrimSpace(key) != "" {
			req.Header.Set(key, value)
		}
	}
	for key, value := range provider.HeaderOverrides {
		if strings.TrimSpace(key) != "" {
			req.Header.Set(key, value)
		}
	}
}

// ParseModelCatalog 宽容解析模型列表响应。
//
// 覆盖：顶层数组、response/result/payload 包装、data/models 数组或对象映射、
// 直接以模型 ID 为 key 的字典，以及单个模型对象。
func ParseModelCatalog(body []byte, protocol model.ProviderProtocol) []model.DiscoveredModelInfo {
	var root any
	if err := json.Unmarshal(body, &root); err != nil {
		return nil
	}
	models := parseCatalogNode(root, protocol)
	// 按 ID 去重并保持顺序
	seen := make(map[string]struct{}, len(models))
	result := make([]model.DiscoveredModelInfo, 0, len(models))
	for _, item := range models {
		if item.ID == "" {
			continue
		}
		if _, exists := seen[item.ID]; exists {
			continue
		}
		seen[item.ID] = struct{}{}
		result = append(result, item)
	}
	return result
}

func parseCatalogNode(node any, protocol model.ProviderProtocol) []model.DiscoveredModelInfo {
	switch value := node.(type) {
	case []any:
		models := make([]model.DiscoveredModelInfo, 0, len(value))
		for _, item := range value {
			if object, ok := item.(map[string]any); ok {
				if parsed, ok := parseCatalogModelObject(object, "", protocol); ok {
					models = append(models, parsed)
				}
				continue
			}
			if text, ok := item.(string); ok && strings.TrimSpace(text) != "" {
				models = append(models, model.DiscoveredModelInfo{ID: normalizeModelID(text, protocol)})
			}
		}
		return models

	case map[string]any:
		for _, wrapper := range []string{"response", "result", "payload"} {
			if nested, ok := value[wrapper].(map[string]any); ok {
				return parseCatalogNode(nested, protocol)
			}
		}
		if data, exists := value["data"]; exists {
			return parseCatalogNode(data, protocol)
		}
		if modelsNode, exists := value["models"]; exists {
			if modelMap, ok := modelsNode.(map[string]any); ok {
				return parseCatalogModelMap(modelMap, protocol)
			}
			return parseCatalogNode(modelsNode, protocol)
		}

		// 直接字典：{"gpt-4o": {...}, "claude-3-5": {...}}
		if len(value) > 0 {
			allObjects := true
			for _, item := range value {
				if _, ok := item.(map[string]any); !ok {
					allObjects = false
					break
				}
			}
			if allObjects {
				return parseCatalogModelMap(value, protocol)
			}
		}

		if parsed, ok := parseCatalogModelObject(value, "", protocol); ok {
			return []model.DiscoveredModelInfo{parsed}
		}
	}
	return nil
}

// parseCatalogModelMap 解析「以模型 ID 为 key」的对象映射，按 key 排序保证输出稳定。
func parseCatalogModelMap(modelMap map[string]any, protocol model.ProviderProtocol) []model.DiscoveredModelInfo {
	keys := make([]string, 0, len(modelMap))
	for key := range modelMap {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	models := make([]model.DiscoveredModelInfo, 0, len(keys))
	for _, key := range keys {
		if object, ok := modelMap[key].(map[string]any); ok {
			if parsed, ok := parseCatalogModelObject(object, key, protocol); ok {
				models = append(models, parsed)
			}
			continue
		}
		models = append(models, model.DiscoveredModelInfo{ID: normalizeModelID(key, protocol)})
	}
	return models
}

func parseCatalogModelObject(object map[string]any, fallbackID string, protocol model.ProviderProtocol) (model.DiscoveredModelInfo, bool) {
	id := firstString(object, "id", "model", "model_id", "modelId", "slug", "name")
	if id == "" {
		id = fallbackID
	}
	if id == "" {
		return model.DiscoveredModelInfo{}, false
	}
	id = normalizeModelID(id, protocol)

	info := model.DiscoveredModelInfo{ID: id}
	info.DisplayName = firstString(object, "display_name", "displayName", "label", "title")
	if info.DisplayName == "" {
		info.DisplayName = firstString(object, "name")
		if info.DisplayName == id || strings.HasPrefix(info.DisplayName, "models/") {
			info.DisplayName = ""
		}
	}

	info.ContextWindow = firstInt(object, "context_window", "contextWindow", "context_length", "contextLength", "max_context_tokens", "maxContextTokens")
	info.InputTokenLimit = firstInt(object, "input_token_limit", "inputTokenLimit")
	info.MaxTokens = firstInt(object, "max_tokens", "maxTokens", "max_output_tokens", "maxOutputTokens")
	info.OutputTokenLimit = firstInt(object, "output_token_limit", "outputTokenLimit")

	info.SupportsVision = firstBool(object, "supports_vision", "supportsVision", "vision")
	info.SupportsTools = firstBool(object, "supports_tools", "supportsTools", "function_calling", "functionCalling")
	info.SupportsReasoning = firstBool(object, "supports_reasoning", "supportsReasoning", "reasoning")

	if architecture, ok := object["architecture"].(map[string]any); ok {
		info.InputModalities = stringSlice(architecture["input_modalities"])
		info.OutputModalities = stringSlice(architecture["output_modalities"])
	}
	if len(info.InputModalities) == 0 {
		info.InputModalities = stringSlice(object["input_modalities"])
	}
	if len(info.OutputModalities) == 0 {
		info.OutputModalities = stringSlice(object["output_modalities"])
	}
	if info.SupportsVision == nil && containsFold(info.InputModalities, "image") {
		vision := true
		info.SupportsVision = &vision
	}
	return info, true
}

// normalizeModelID 归一模型 ID：去掉 Gemini 的 "models/" 前缀。
func normalizeModelID(id string, protocol model.ProviderProtocol) string {
	trimmed := strings.TrimSpace(id)
	if protocol == model.ProtocolGeminiGenerateContent || strings.HasPrefix(trimmed, "models/") {
		trimmed = strings.TrimPrefix(trimmed, "models/")
	}
	return trimmed
}

func firstString(object map[string]any, keys ...string) string {
	for _, key := range keys {
		if value, ok := object[key].(string); ok && strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func firstInt(object map[string]any, keys ...string) *int {
	for _, key := range keys {
		switch value := object[key].(type) {
		case float64:
			n := int(value)
			if n > 0 {
				return &n
			}
		case int:
			if value > 0 {
				return &value
			}
		}
	}
	return nil
}

func firstBool(object map[string]any, keys ...string) *bool {
	for _, key := range keys {
		if value, ok := object[key].(bool); ok {
			return &value
		}
	}
	return nil
}

func stringSlice(value any) []string {
	items, ok := value.([]any)
	if !ok {
		return nil
	}
	result := make([]string, 0, len(items))
	for _, item := range items {
		if text, ok := item.(string); ok && strings.TrimSpace(text) != "" {
			result = append(result, strings.ToLower(strings.TrimSpace(text)))
		}
	}
	return result
}

func containsFold(values []string, target string) bool {
	for _, value := range values {
		if strings.EqualFold(value, target) {
			return true
		}
	}
	return false
}
