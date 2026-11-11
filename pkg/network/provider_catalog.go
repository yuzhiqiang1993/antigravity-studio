package network

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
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

// HasAPIVersionSegment 判断地址路径中是否已有 API 版本段（v1 / v1beta / v1beta1 / v4 等）。
func HasAPIVersionSegment(rawURL string) bool {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	for _, segment := range strings.Split(parsed.Path, "/") {
		if IsAPIVersionSegment(segment) {
			return true
		}
	}
	return false
}

// IsAPIVersionSegment 判断单个路径段是否为 API 版本号（如 v1 / v1beta / v4）。
func IsAPIVersionSegment(segment string) bool {
	rest, ok := strings.CutPrefix(segment, "v")
	if !ok || rest == "" || rest[0] < '0' || rest[0] > '9' {
		return false
	}
	rest = strings.TrimLeft(rest, "0123456789")
	for _, tag := range []string{"alpha", "beta"} {
		if after, found := strings.CutPrefix(rest, tag); found {
			rest = strings.TrimLeft(after, "0123456789")
			break
		}
	}
	return rest == ""
}

func withTimeoutClient(base *http.Client, timeout time.Duration) *http.Client {
	if base == nil {
		return &http.Client{Timeout: timeout}
	}
	copied := *base
	copied.Timeout = timeout
	return &copied
}

// FetchProviderModels 拉取上游模型列表。
//
// 纯探测：不写入任何配置，失败时通过 ErrorMessage 返回原因（不抛错），
// 便于前端在「添加供应商」向导里即时展示。
func FetchProviderModels(ctx context.Context, provider model.Provider) model.ProviderModelCatalogResult {
	return FetchProviderModelsWithClient(ctx, provider, nil)
}

// FetchProviderModelsWithClient 使用指定 HTTP 客户端（如全局出站代理客户端）拉取上游模型列表。
func FetchProviderModelsWithClient(ctx context.Context, provider model.Provider, baseClient *http.Client) model.ProviderModelCatalogResult {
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

	client := withTimeoutClient(baseClient, timeout)
	endpoint, googleToken, err := ResolveGoogleServiceAccountAuth(reqCtx, client, provider, endpoint)
	if err != nil {
		return model.ProviderModelCatalogResult{
			Endpoint:     endpoint,
			ErrorMessage: err.Error(),
			ErrorHint:    "请检查服务账号 JSON 是否完整、私钥是否已被禁用，以及网络能否访问 oauth2.googleapis.com",
		}
	}
	endpoint = vertexPublisherModelsEndpoint(endpoint)

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, endpoint, nil)
	if err != nil {
		return model.ProviderModelCatalogResult{
			Endpoint:     endpoint,
			ErrorMessage: "构造请求失败: " + err.Error(),
			ErrorHint:    "请检查 Base URL 是否为合法的 http(s) 地址",
		}
	}
	applyCatalogAuth(req, provider)
	ApplyGoogleBearer(req.Header, provider, googleToken)
	req.Header.Set("Accept", "application/json")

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
		if publisherModels, exists := value["publisherModels"]; exists {
			return parseCatalogNode(publisherModels, protocol) // Vertex AI publisher 模型列表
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
	}
	if info.DisplayName != "" {
		trimmedDisp := strings.TrimSpace(info.DisplayName)
		if trimmedDisp == id || strings.HasPrefix(trimmedDisp, "models/") || strings.HasPrefix(trimmedDisp, "publishers/") {
			info.DisplayName = ""
		} else if strings.Contains(id, "/") && (strings.HasSuffix(id, "/"+trimmedDisp) || strings.EqualFold(id[strings.LastIndex(id, "/")+1:], trimmedDisp)) {
			// 上游模型 ID 包含命名空间/渠道路径（如 Vertex/gemini-4-argon），而上游给出的 name 或 display_name
			// 仅为末尾叶子名（gemini-4-argon），丢弃了上游命名空间。置空以直接沿用完整 ID，防止前缀被移除导致同名冲突（#29）。
			info.DisplayName = ""
		} else {
			info.DisplayName = trimmedDisp
		}
	}
	info.Vendor = firstString(object, "owned_by", "ownedBy", "provider", "vendor", "organization")

	info.ContextWindow = firstInt(object, "context_window", "contextWindow", "context_length", "contextLength", "max_context_tokens", "maxContextTokens")
	info.InputTokenLimit = firstInt(object, "input_token_limit", "inputTokenLimit")
	info.MaxTokens = firstInt(object, "max_tokens", "maxTokens", "max_output_tokens", "maxOutputTokens")
	info.OutputTokenLimit = firstInt(object, "output_token_limit", "outputTokenLimit")

	info.SupportsVision = firstBool(object, "supports_vision", "supportsVision", "vision")
	info.SupportsTools = firstBool(object, "supports_tools", "supportsTools", "function_calling", "functionCalling")

	if architecture, ok := object["architecture"].(map[string]any); ok {
		info.InputModalities = stringSlice(architecture["input_modalities"])
		info.OutputModalities = stringSlice(architecture["output_modalities"])
	}
	if modalities, ok := object["modalities"].(map[string]any); ok {
		if len(info.InputModalities) == 0 {
			info.InputModalities = stringSlice(modalities["input"])
		}
		if len(info.OutputModalities) == 0 {
			info.OutputModalities = stringSlice(modalities["output"])
		}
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

	populateReasoningInfo(&info, object, protocol)
	return info, true
}

// populateReasoningInfo 解析推理相关元数据（1:1 对齐 CMP UniversalModelCatalogParser）。
func populateReasoningInfo(info *model.DiscoveredModelInfo, object map[string]any, protocol model.ProviderProtocol) {
	capabilities, _ := object["capabilities"].(map[string]any)
	topProvider, _ := object["top_provider"].(map[string]any)
	limits, _ := object["limits"].(map[string]any)
	tokenLimits, _ := object["token_limits"].(map[string]any)

	supportedParameters := mergeStringSlices(
		stringSlice(object["supported_parameters"]),
		stringSlice(object["supportedParameters"]),
		stringSlice(capabilities["supported_parameters"]),
		stringSlice(capabilities["supportedParameters"]),
	)
	supportedFeatures := mergeStringSlices(
		stringSlice(object["supported_features"]),
		stringSlice(object["supportedFeatures"]),
		stringSlice(capabilities["supported_features"]),
		stringSlice(capabilities["supportedFeatures"]),
	)

	collector := &reasoningCollector{
		protocol: protocol,
		mappings: make(map[string]model.ReasoningMapping),
	}

	// 采集 reasoning / thinking / effort / levels 等多种字段形态
	reasoningKeys := []string{
		"reasoning", "thinking", "reasoning_capability", "reasoningCapability",
		"effort", "supported_efforts", "supportedEfforts",
		"supported_reasoning_levels", "supportedReasoningLevels",
		"reasoning_levels", "reasoningLevels",
	}
	for _, key := range reasoningKeys {
		collector.collect(object[key])
		if capabilities != nil {
			collector.collect(capabilities[key])
		}
	}

	thinkingBudget := firstPositiveOrSentinelInt(
		collector.thinkingBudget,
		firstIntAllowSentinel(object, "thinking_budget", "thinkingBudget", "reasoning_budget_tokens", "reasoningBudgetTokens"),
		firstIntAllowSentinel(capabilities, "thinking_budget", "thinkingBudget", "reasoning_budget_tokens", "reasoningBudgetTokens"),
		firstIntAllowSentinel(limits, "thinking_budget", "thinkingBudget"),
		firstIntAllowSentinel(tokenLimits, "thinking_budget", "thinkingBudget"),
	)
	minThinkingBudget := firstPositiveOrSentinelInt(
		collector.minThinkingBudget,
		firstIntAllowSentinel(object, "min_thinking_budget", "minThinkingBudget"),
		firstIntAllowSentinel(capabilities, "min_thinking_budget", "minThinkingBudget"),
		firstIntAllowSentinel(limits, "min_thinking_budget", "minThinkingBudget"),
		firstIntAllowSentinel(tokenLimits, "min_thinking_budget", "minThinkingBudget"),
	)

	explicitThinking := firstNonNilBool(
		firstBool(object, "thinking", "supports_thinking", "supportsThinking", "supports_reasoning", "supportsReasoning", "reasoning", "is_reasoning", "isReasoning"),
		firstBool(capabilities, "thinking", "supports_thinking", "supportsThinking", "reasoning", "supports_reasoning", "supportsReasoning"),
		firstBool(topProvider, "supports_thinking", "supportsThinking", "supports_reasoning", "supportsReasoning", "reasoning"),
	)

	discoveredSupport := collector.supports
	if discoveredSupport == nil {
		if containsAnyFold(supportedParameters, "reasoning", "reasoning_effort", "thinking", "thinking_budget", "budget_tokens", "include_thoughts") ||
			containsAnyFold(supportedFeatures, "reasoning", "thinking", "extended_thinking") ||
			strings.EqualFold(firstString(object, "type"), "reasoning") {
			t := true
			discoveredSupport = &t
		} else if thinkingBudget != nil || minThinkingBudget != nil {
			b := *thinkingBudgetSafe(thinkingBudget) > 0 || *thinkingBudgetSafe(thinkingBudget) == -1 ||
				(minThinkingBudget != nil && *minThinkingBudget > 0)
			discoveredSupport = &b
		}
	}

	var supportsReasoning *bool
	switch {
	case explicitThinking != nil:
		supportsReasoning = explicitThinking
	case discoveredSupport != nil:
		supportsReasoning = discoveredSupport
	case len(collector.levels) > 0:
		t := true
		supportsReasoning = &t
	}

	info.SupportsReasoning = supportsReasoning
	if collector.defaultLevel != "" {
		info.DefaultReasoningLevel = collector.defaultLevel
	} else {
		if rawDefault := firstString(object, "default_reasoning_level", "defaultReasoningLevel", "reasoning_effort", "reasoningEffort"); rawDefault != "" {
			if lv, ok := normalizeCatalogReasoningLevel(rawDefault); ok {
				info.DefaultReasoningLevel = lv
			}
		}
	}
	if len(collector.levels) > 0 {
		info.SupportedReasoningLevels = collector.levels
	}
	info.ThinkingBudget = thinkingBudget
	info.MinThinkingBudget = minThinkingBudget
	if len(collector.mappings) > 0 {
		info.ReasoningMappings = collector.mappings
	}
}

type reasoningCollector struct {
	protocol          model.ProviderProtocol
	supports          *bool
	defaultLevel      string
	levels            []string
	mappings          map[string]model.ReasoningMapping
	thinkingBudget    *int
	minThinkingBudget *int
}

func (c *reasoningCollector) collect(element any) {
	if element == nil {
		return
	}
	switch v := element.(type) {
	case bool:
		if c.supports == nil {
			b := v
			c.supports = &b
		}
	case string:
		raw := strings.TrimSpace(v)
		if raw == "" {
			return
		}
		if b, ok := parseCatalogBoolString(raw); ok && c.supports == nil {
			c.supports = &b
		}
		if lv, ok := normalizeCatalogReasoningLevel(raw); ok {
			if c.defaultLevel == "" {
				c.defaultLevel = lv
			}
			c.addLevel(lv, nil)
		}
	case []any:
		for _, item := range v {
			switch elem := item.(type) {
			case string:
				if lv, ok := normalizeCatalogReasoningLevel(elem); ok {
					c.addLevel(lv, nil)
				}
			case map[string]any:
				rawName := firstString(elem, "id", "level", "name", "value", "effort")
				budget := firstIntAllowSentinel(elem, "budget_tokens", "budgetTokens", "thinking_budget", "thinkingBudget", "max_tokens", "maxTokens")
				if lv, ok := normalizeCatalogReasoningLevel(rawName); ok {
					c.addLevel(lv, budget)
				}
			}
		}
	case map[string]any:
		if c.supports == nil {
			c.supports = firstBool(v, "supported", "enabled", "available", "supports_reasoning", "supportsReasoning", "supports_thinking", "supportsThinking")
		}
		if c.supports == nil {
			for _, k := range []string{"type", "mode", "status", "state"} {
				if b, ok := parseCatalogBoolString(firstString(v, k)); ok {
					c.supports = &b
					break
				}
			}
		}
		if c.defaultLevel == "" {
			for _, k := range []string{"default_level", "defaultLevel", "default_effort", "defaultEffort", "level", "effort", "mode"} {
				if lv, ok := normalizeCatalogReasoningLevel(firstString(v, k)); ok {
					c.defaultLevel = lv
					break
				}
			}
		}
		if c.thinkingBudget == nil {
			c.thinkingBudget = firstIntAllowSentinel(v, "thinking_budget", "thinkingBudget", "budget_tokens", "budgetTokens", "max_budget_tokens", "maxBudgetTokens", "max_tokens", "maxTokens")
		}
		if c.minThinkingBudget == nil {
			c.minThinkingBudget = firstIntAllowSentinel(v, "min_thinking_budget", "minThinkingBudget", "min_budget_tokens", "minBudgetTokens", "min_tokens", "minTokens")
		}

		for _, key := range []string{"levels", "supported_levels", "supportedLevels", "efforts", "supported_efforts", "supportedEfforts", "options", "values"} {
			switch node := v[key].(type) {
			case []any:
				c.collect(node)
			case map[string]any:
				c.collectLevelsMap(node)
			}
		}
	}
}

func (c *reasoningCollector) collectLevelsMap(node map[string]any) {
	keys := make([]string, 0, len(node))
	for k := range node {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		lv, ok := normalizeCatalogReasoningLevel(k)
		if !ok {
			continue
		}
		rawVal := node[k]
		if obj, isObj := rawVal.(map[string]any); isObj {
			if enabled := firstBool(obj, "enabled", "supported", "available"); enabled != nil && !*enabled {
				continue
			}
			budget := firstIntAllowSentinel(obj, "budget_tokens", "budgetTokens", "thinking_budget", "thinkingBudget", "max_tokens", "maxTokens")
			c.addLevel(lv, budget)
			continue
		}
		if b, isBool := rawVal.(bool); isBool {
			if b {
				c.addLevel(lv, nil)
			}
			continue
		}
		if n := intFromAnyAllowSentinel(rawVal); n != nil {
			c.addLevel(lv, n)
		}
	}
}

func (c *reasoningCollector) addLevel(level string, budget *int) {
	if level == "" {
		return
	}
	if level != "off" && !containsFold(c.levels, level) {
		c.levels = append(c.levels, level)
	}
	if level == "off" {
		c.mappings[level] = model.ReasoningMapping{Kind: "disabled"}
		return
	}
	if level == "adaptive" && c.protocol == model.ProtocolAnthropicMessages {
		c.mappings[level] = model.ReasoningMapping{Kind: "adaptive"}
		return
	}
	if budget != nil && (*budget > 0 || *budget == -1) &&
		(c.protocol == model.ProtocolAnthropicMessages || c.protocol == model.ProtocolGeminiGenerateContent) {
		c.mappings[level] = model.ReasoningMapping{Kind: "budget_tokens", Value: *budget}
		return
	}
	if suggested := model.DefaultReasoningMapping(c.protocol, model.ReasoningLevel(level)); suggested != nil {
		c.mappings[level] = *suggested
	}
}

func normalizeCatalogReasoningLevel(raw string) (string, bool) {
	normalized := strings.ToLower(strings.TrimSpace(raw))
	normalized = strings.ReplaceAll(normalized, "-", "_")
	normalized = strings.ReplaceAll(normalized, " ", "_")
	switch normalized {
	case "none", "off", "disabled", "false":
		return "off", true
	case "minimal", "min", "low":
		return "low", true
	case "medium", "med", "balanced", "standard":
		return "medium", true
	case "high", "deep":
		return "high", true
	case "xhigh", "x_high", "extra_high", "very_high":
		return "x_high", true
	case "max", "maximum", "ultra":
		return "max", true
	case "adaptive", "dynamic":
		return "adaptive", true
	}
	return "", false
}

func parseCatalogBoolString(raw string) (bool, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "enabled", "required", "supported", "available", "auto", "adaptive", "dynamic", "on", "true":
		return true, true
	case "disabled", "unsupported", "unavailable", "none", "off", "false":
		return false, true
	}
	return false, false
}

func firstIntAllowSentinel(object map[string]any, keys ...string) *int {
	if object == nil {
		return nil
	}
	for _, key := range keys {
		if n := intFromAnyAllowSentinel(object[key]); n != nil {
			return n
		}
	}
	return nil
}

func intFromAnyAllowSentinel(raw any) *int {
	switch value := raw.(type) {
	case float64:
		n := int(value)
		if n > 0 || n == -1 {
			return &n
		}
	case int:
		if value > 0 || value == -1 {
			return &value
		}
	}
	return nil
}

func firstPositiveOrSentinelInt(values ...*int) *int {
	for _, v := range values {
		if v != nil && (*v > 0 || *v == -1) {
			return v
		}
	}
	return nil
}

func firstNonNilBool(values ...*bool) *bool {
	for _, v := range values {
		if v != nil {
			return v
		}
	}
	return nil
}

func thinkingBudgetSafe(v *int) *int {
	if v == nil {
		zero := 0
		return &zero
	}
	return v
}

func mergeStringSlices(slices ...[]string) []string {
	var out []string
	for _, s := range slices {
		for _, item := range s {
			if !containsFold(out, item) {
				out = append(out, item)
			}
		}
	}
	return out
}

func containsAnyFold(values []string, targets ...string) bool {
	for _, target := range targets {
		if containsFold(values, target) {
			return true
		}
	}
	return false
}

// normalizeModelID 归一模型 ID：去掉 Gemini 的 "models/" 与 Vertex 的 "publishers/{publisher}/models/" 前缀。
func normalizeModelID(id string, protocol model.ProviderProtocol) string {
	trimmed := strings.TrimSpace(id)
	if strings.HasPrefix(trimmed, "publishers/") {
		if index := strings.Index(trimmed, "/models/"); index >= 0 {
			return trimmed[index+len("/models/"):]
		}
	}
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
