package catalog

import (
	"sort"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// populateReasoningInfo 解析推理相关元数据。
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
		"supported_reasoning_efforts", "supportedReasoningEfforts",
		"reasoning_efforts", "reasoningEfforts",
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
		itemBool(object, "thinking", "supports_thinking", "supportsThinking", "supports_reasoning", "supportsReasoning", "reasoning", "is_reasoning", "isReasoning"),
		itemBool(capabilities, "thinking", "supports_thinking", "supportsThinking", "reasoning", "supports_reasoning", "supportsReasoning"),
		itemBool(topProvider, "supports_thinking", "supportsThinking", "supports_reasoning", "supportsReasoning", "reasoning"),
	)

	discoveredSupport := collector.supports
	if discoveredSupport == nil {
		if containsAnyFold(supportedParameters, "reasoning", "reasoning_effort", "thinking", "thinking_budget", "budget_tokens", "include_thoughts") ||
			containsAnyFold(supportedFeatures, "reasoning", "thinking", "extended_thinking") ||
			strings.EqualFold(model.FirstTrimmedMapString(object, "type"), "reasoning") {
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
		if rawDefault := model.FirstTrimmedMapString(object, "default_reasoning_level", "defaultReasoningLevel", "default_reasoning_effort", "defaultReasoningEffort", "reasoning_effort", "reasoningEffort"); rawDefault != "" {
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
				rawName := model.FirstTrimmedMapString(elem, "id", "level", "name", "value", "effort")
				budget := firstIntAllowSentinel(elem, "budget_tokens", "budgetTokens", "thinking_budget", "thinkingBudget", "max_tokens", "maxTokens")
				if lv, ok := normalizeCatalogReasoningLevel(rawName); ok {
					c.addLevel(lv, budget)
				}
			}
		}
	case map[string]any:
		if c.supports == nil {
			c.supports = itemBool(v, "supported", "enabled", "available", "supports_reasoning", "supportsReasoning", "supports_thinking", "supportsThinking")
		}
		if c.supports == nil {
			for _, k := range []string{"type", "mode", "status", "state"} {
				if b, ok := parseCatalogBoolString(model.FirstTrimmedMapString(v, k)); ok {
					c.supports = &b
					break
				}
			}
		}
		if c.defaultLevel == "" {
			for _, k := range []string{"default_level", "defaultLevel", "default_effort", "defaultEffort", "level", "effort", "mode"} {
				if lv, ok := normalizeCatalogReasoningLevel(model.FirstTrimmedMapString(v, k)); ok {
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
			if enabled := itemBool(obj, "enabled", "supported", "available"); enabled != nil && !*enabled {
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
