package catalog

import (
	"cmp"
	"encoding/json"
	"sort"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// populateReasoningInfo 解析推理相关元数据。
func populateReasoningInfo(info *model.DiscoveredModelInfo, object, capabilities jsonwire.Object, supportedParameters []string, protocol model.ProviderProtocol) {
	topProvider := object.Object("top_provider")
	limits := object.Object("limits")
	tokenLimits := object.Object("token_limits")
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

	explicitThinking := cmp.Or(
		object.BoolPtr("thinking", "supports_thinking", "supportsThinking", "supports_reasoning", "supportsReasoning", "reasoning", "is_reasoning", "isReasoning"),
		capabilities.BoolPtr("thinking", "supports_thinking", "supportsThinking", "reasoning", "supports_reasoning", "supportsReasoning"),
		topProvider.BoolPtr("supports_thinking", "supportsThinking", "supports_reasoning", "supportsReasoning", "reasoning"),
	)

	discoveredSupport := collector.supports
	if discoveredSupport == nil {
		if containsAnyFold(supportedParameters, "reasoning", "reasoning_effort", "thinking", "thinking_budget", "budget_tokens", "include_thoughts") ||
			containsAnyFold(supportedFeatures, "reasoning", "thinking", "extended_thinking") ||
			strings.EqualFold(object.FirstString("type"), "reasoning") {
			t := true
			discoveredSupport = &t
		} else if thinkingBudget != nil || minThinkingBudget != nil {
			b := thinkingBudget != nil || minThinkingBudget != nil && *minThinkingBudget > 0
			discoveredSupport = &b
		}
	}

	info.SupportsReasoning = cmp.Or(explicitThinking, discoveredSupport)
	if info.SupportsReasoning == nil && len(collector.levels) > 0 {
		info.SupportsReasoning = new(true)
	}
	if collector.defaultLevel != "" {
		info.DefaultReasoningLevel = collector.defaultLevel
	} else {
		if rawDefault := object.FirstString("default_reasoning_level", "defaultReasoningLevel", "default_reasoning_effort", "defaultReasoningEffort", "reasoning_effort", "reasoningEffort"); rawDefault != "" {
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

func (c *reasoningCollector) collect(element json.RawMessage) {
	if len(element) == 0 {
		return
	}
	switch element[0] {
	case 't', 'f':
		if c.supports == nil {
			c.supports = new(element[0] == 't')
		}
	case '"':
		value, _ := jsonwire.String(element)
		raw := strings.TrimSpace(value)
		if raw == "" {
			return
		}
		if enabled, ok := parseCatalogBoolString(raw); ok && c.supports == nil {
			c.supports = &enabled
		}
		if lv, ok := normalizeCatalogReasoningLevel(raw); ok {
			if c.defaultLevel == "" {
				c.defaultLevel = lv
			}
			c.addLevel(lv, nil)
		}
	case '[':
		c.collectLevels(jsonwire.Array(element))
	case '{':
		c.collectCapability(jsonwire.ViewObject(element))
	}
}

func (c *reasoningCollector) collectLevels(items []json.RawMessage) {
	for _, raw := range items {
		name, _ := jsonwire.String(raw)
		var budget *int
		if obj := jsonwire.ViewObject(raw); obj != nil {
			name = obj.FirstString("id", "level", "name", "value", "effort")
			budget = firstIntAllowSentinel(obj, "budget_tokens", "budgetTokens", "thinking_budget", "thinkingBudget", "max_tokens", "maxTokens")
		}
		if lv, ok := normalizeCatalogReasoningLevel(name); ok {
			c.addLevel(lv, budget)
		}
	}
}

func (c *reasoningCollector) collectCapability(v jsonwire.Object) {
	if c.supports == nil {
		c.supports = v.BoolPtr("supported", "enabled", "available", "supports_reasoning", "supportsReasoning", "supports_thinking", "supportsThinking")
	}
	if c.supports == nil {
		for _, k := range []string{"type", "mode", "status", "state"} {
			if b, ok := parseCatalogBoolString(v.FirstString(k)); ok {
				c.supports = &b
				break
			}
		}
	}
	if c.defaultLevel == "" {
		for _, k := range []string{"default_level", "defaultLevel", "default_effort", "defaultEffort", "level", "effort", "mode"} {
			if lv, ok := normalizeCatalogReasoningLevel(v.FirstString(k)); ok {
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
		if obj := v.Object(key); obj != nil {
			c.collectLevelsMap(obj)
		} else {
			c.collectLevels(v.Array(key))
		}
	}
}

func (c *reasoningCollector) collectLevelsMap(node jsonwire.Object) {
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
		if obj := jsonwire.ViewObject(rawVal); obj != nil {
			if enabled := obj.BoolPtr("enabled", "supported", "available"); enabled != nil && !*enabled {
				continue
			}
			budget := firstIntAllowSentinel(obj, "budget_tokens", "budgetTokens", "thinking_budget", "thinkingBudget", "max_tokens", "maxTokens")
			c.addLevel(lv, budget)
			continue
		}
		if b, isBool := node.Bool(k); isBool {
			if b {
				c.addLevel(lv, nil)
			}
			continue
		}
		if n := parseBudget(rawVal); n != nil {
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

func firstIntAllowSentinel(object jsonwire.Object, keys ...string) *int {
	if object == nil {
		return nil
	}
	for _, key := range keys {
		if n := parseBudget(object[key]); n != nil {
			return n
		}
	}
	return nil
}

func parseBudget(raw json.RawMessage) *int {
	if n, ok := jsonwire.Number(raw); ok {
		if v, err := n.Float64(); err == nil && (int(v) > 0 || int(v) == -1) {
			return new(int(v))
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
