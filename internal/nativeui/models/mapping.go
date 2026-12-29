package models

import (
	"cmp"
	"encoding/json"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type choice struct {
	binding *ui.Signal[*model.ProviderModelBinding]
	checked *ui.Signal[bool]
	probe   *ui.Signal[*probe]
}

func newChoice(b model.ProviderModelBinding, on bool) *choice {
	return &choice{binding: ui.NewSignal(&b), checked: ui.NewSignal(on), probe: ui.NewSignal[*probe](nil)}
}

func protocolVendor(protocol string) string {
	switch protocol {
	case model.ProtocolGeminiGenerateContent:
		return "Google"
	case model.ProtocolAnthropicMessages:
		return "Anthropic"
	}
	return "OpenAI"
}

func newBinding(providerID, id string) model.ProviderModelBinding {
	return model.ProviderModelBinding{BindingID: newID(), ProviderConfigID: providerID, ProviderModelID: id, DisplayName: id, Source: "byok", Enabled: true,
		IdentityResolution: model.IdentityResolution{Status: "unresolved", Source: "user_configured", Confidence: "unknown"},
	}
}

func manualBinding(providerID, id string) model.ProviderModelBinding {
	b := newBinding(providerID, id)
	b.Capabilities = model.ModelCapabilities{InputModalities: []string{"text", "image"}, OutputModalities: []string{"text"}, Roles: []string{model.ModelRoleAgent}, Tools: true}
	setLimit(&b, true, 131072)
	setLimit(&b, false, 4096)
	alignMIME(&b.Capabilities)
	return b
}

func incomplete(b model.ProviderModelBinding) bool {
	in, out := firstLimit(b.TokenLimits.ContextWindow, b.TokenLimits.InputTokenLimit), firstLimit(b.TokenLimits.OutputTokenLimit)
	return in == 0 || out == 0 || in > math.MaxUint32 || out > math.MaxUint32
}

func setLimit(b *model.ProviderModelBinding, input bool, n int64) {
	var value *int64
	source := ""
	if n > 0 {
		value = &n
		source = model.TokenLimitSourceConfigured
	}
	limits := &b.TokenLimits
	if input {
		limits.ContextWindow = value
		limits.InputTokenLimit = value
		limits.InputTokenLimitSource = source
		limits.ContextWindowSource = source
	} else {
		limits.OutputTokenLimit = value
		limits.OutputTokenLimitSource = source
	}
}

func mergeLimit(current *int64, source string, candidates ...*int) (*int64, string) {
	if current != nil && *current > 0 && source != model.TokenLimitSourceCatalog {
		return current, source
	}
	for _, n := range candidates {
		if n != nil && *n > 0 {
			return new(int64(*n)), model.TokenLimitSourceCatalog
		}
	}
	return current, source
}

const autoSelectionLimit = 8

func mergeDiscovery(rows []*choice, items []model.DiscoveredModelInfo, p model.Provider) ([]*choice, int, int) {
	existing := make(map[string]*choice, len(rows))
	selected := false
	for _, r := range rows {
		existing[r.binding.Peek().ProviderModelID] = r
		selected = selected || r.checked.Peek()
	}
	seen := make(map[string]bool)
	var merged []*choice
	for _, m := range items {
		m.ID = strings.TrimSpace(m.ID)
		if m.ID == "" || seen[m.ID] {
			continue
		}
		seen[m.ID] = true
		prior := existing[m.ID]
		var b model.ProviderModelBinding
		if prior != nil {
			b = *prior.binding.Peek()
		} else {
			b = newBinding(p.ID, m.ID)
			b.DisplayName = cmp.Or(strings.TrimSpace(m.DisplayName), m.ID)
			b.ProviderVendor = cmp.Or(m.Vendor, protocolVendor(p.Protocol))
		}
		limits := &b.TokenLimits
		if limits.ContextWindow == nil {
			limits.ContextWindow, limits.ContextWindowSource = limits.InputTokenLimit, limits.InputTokenLimitSource
		}
		limits.ContextWindow, limits.ContextWindowSource = mergeLimit(limits.ContextWindow, limits.ContextWindowSource, m.InputTokenLimit, m.ContextWindow)
		limits.InputTokenLimit, limits.InputTokenLimitSource = mergeLimit(limits.InputTokenLimit, limits.InputTokenLimitSource, m.InputTokenLimit, m.ContextWindow)
		limits.OutputTokenLimit, limits.OutputTokenLimitSource = mergeLimit(limits.OutputTokenLimit, limits.OutputTokenLimitSource, m.OutputTokenLimit, m.MaxTokens)
		mergeCapabilities(&b.Capabilities, m, p.Protocol, limits.OutputTokenLimit, prior != nil)
		merged = append(merged, newChoice(b, prior != nil && prior.checked.Peek()))
	}
	n := len(merged)
	if !selected && n <= autoSelectionLimit {
		for _, row := range merged {
			row.checked.Set(true)
		}
	}
	for _, r := range rows {
		if !seen[r.binding.Peek().ProviderModelID] {
			merged = append(merged, r)
		}
	}
	return merged, n, len(merged) - n
}

func modalities(reported, old []string) []string {
	var actual, common []string
	for _, value := range reported {
		key := strings.ToLower(strings.TrimSpace(value))
		if key == "" || slices.Contains(actual, key) {
			continue
		}
		actual = append(actual, key)
		if slices.Contains(old, key) {
			common = append(common, key)
		}
	}
	if len(common) > 0 {
		return common
	}
	if len(actual) > 0 {
		return actual
	}
	return old
}

func mergeCapabilities(c *model.ModelCapabilities, m model.DiscoveredModelInfo, protocol string, out *int64, prior bool) {
	c.RestoreVisionTextInput(model.ContainsTrimmedFold(m.InputModalities, "text"))
	c.InputModalities = modalities(m.InputModalities, c.InputModalities)
	c.OutputModalities = modalities(m.OutputModalities, c.OutputModalities)
	if len(c.OutputModalities) == 0 {
		if slices.Contains(c.Roles, model.ModelRoleImageGeneration) && !slices.Contains(c.Roles, model.ModelRoleAgent) {
			c.OutputModalities = []string{"image"}
		} else {
			c.OutputModalities = []string{"text"}
		}
	}
	roles := slices.DeleteFunc(slices.Clone(c.Roles), func(role string) bool {
		return role == model.ModelRoleAgent && !slices.Contains(c.OutputModalities, "text") || role == model.ModelRoleImageGeneration && !slices.Contains(c.OutputModalities, "image")
	})
	if len(roles) == 0 {
		if slices.Contains(c.OutputModalities, "text") {
			roles = append(roles, model.ModelRoleAgent)
		}
		if slices.Contains(c.OutputModalities, "image") {
			roles = append(roles, model.ModelRoleImageGeneration)
		}
	}
	c.Roles = roles
	imageOnly := slices.Contains(roles, model.ModelRoleImageGeneration) && !slices.Contains(roles, model.ModelRoleAgent)
	if len(c.InputModalities) == 0 {
		c.InputModalities = []string{"text"}
		if (m.SupportsVision == nil && !imageOnly) || m.SupportsVision != nil && *m.SupportsVision {
			c.InputModalities = append(c.InputModalities, "image")
		}
	}
	alignMIME(c)
	if !prior {
		c.Tools = !imageOnly
		if m.SupportsTools != nil {
			c.Tools = *m.SupportsTools
		}
	}
	r := &c.Reasoning
	if imageOnly || r.Supported != nil && !*r.Supported || len(r.Levels) > 0 {
		return
	}
	supported := m.SupportsReasoning != nil && *m.SupportsReasoning || len(m.SupportedReasoningLevels) > 0 || len(m.ReasoningMappings) > 0
	if !supported && m.ThinkingBudget == nil && m.MinThinkingBudget == nil {
		return
	}
	r.Supported = new(true)
	r.ThinkingBudget = cmp.Or(r.ThinkingBudget, m.ThinkingBudget)
	r.MinThinkingBudget = cmp.Or(r.MinThinkingBudget, m.MinThinkingBudget)
	levels := m.SupportedReasoningLevels
	if len(levels) == 0 && len(m.ReasoningMappings) == 0 {
		levels = []string{"low", "medium", "high"}
	}
	mappings := make(map[string]model.ReasoningMapping)
	for key, value := range m.ReasoningMappings {
		if level, ok := model.ParseReasoningLevelKey(key); ok {
			mappings[level] = value
		}
	}
	for _, key := range levels {
		if level, ok := model.ParseReasoningLevelKey(key); ok {
			if mapping := model.ResolveReasoningMapping(protocol, level, mappings, out); mapping != nil {
				mappings[level] = *mapping
			}
		}
	}
	encodeLevels(r, mappings)
}

func alignMIME(c *model.ModelCapabilities) {
	var mimes []string
	found := make(map[string]bool)
	for _, raw := range c.InputMimeTypes {
		mime := strings.ToLower(strings.TrimSpace(raw))
		kind, _, ok := strings.Cut(mime, "/")
		if !ok || kind == "text" {
			continue
		}
		if strings.HasPrefix(mime, "video/audio/") {
			kind = "audio"
		}
		if kind != "image" && kind != "video" && kind != "audio" {
			kind = "document"
		}
		if slices.Contains(c.InputModalities, kind) && !slices.Contains(mimes, mime) {
			mimes = append(mimes, mime)
			found[kind] = true
		}
	}
	for _, kind := range c.InputModalities {
		if found[kind] {
			continue
		}
		switch kind {
		case "image":
			mimes = append(mimes, "image/png", "image/jpeg", "image/webp")
		case "audio":
			mimes = append(mimes, "audio/wav")
		case "video":
			mimes = append(mimes, "video/mp4", "video/webm")
		case "document":
			mimes = append(mimes, "application/pdf")
		}
	}
	c.InputMimeTypes = mimes
}

var reasoningLevels = []string{"low", "medium", "high", "x_high", "max", "adaptive", "auto"}

func hasReasoning(c model.ReasoningCapability) bool {
	if c.Supported != nil {
		return *c.Supported
	}
	return len(c.Levels) > 0 || c.ThinkingBudget != nil || c.MinThinkingBudget != nil
}

// Levels 是支持开放 JSON 字段的模型类型，通过它的 JSON 契约写入协议映射。
func encodeLevels(c *model.ReasoningCapability, mappings map[string]model.ReasoningMapping) bool {
	data, err := json.Marshal(mappings)
	if err != nil {
		return false
	}
	var next model.ReasoningCapability
	if json.Unmarshal(data, &next.Levels) != nil {
		return false
	}
	c.Levels = next.Levels
	return true
}

func customMapping(protocol, text string, out *int64) (model.ReasoningMapping, bool) {
	var m model.ReasoningMapping
	text = strings.TrimSpace(text)
	n, err := strconv.Atoi(text)
	switch {
	case protocol == model.ProtocolOpenAIChatCompletions || protocol == model.ProtocolOpenAIResponses:
		m = model.ReasoningMapping{Kind: "effort"}
	case err == nil:
		if n < 1024 {
			return m, false
		}
		m = model.BudgetMapping(n)
	case protocol == model.ProtocolAnthropicMessages && strings.EqualFold(text, "adaptive"):
		m.Kind = "adaptive"
	case protocol == model.ProtocolAnthropicMessages:
		m.Kind = "effort"
	default:
		m.Kind = "native_level"
	}
	if m.Kind == "effort" || m.Kind == "native_level" {
		data, _ := json.Marshal(text)
		if json.Unmarshal(data, &m.Value) != nil {
			return m, false
		}
	}
	return m, model.IsReasoningMappingSupported(protocol, m, out)
}

func alignProtocol(b *model.ProviderModelBinding, protocol string) string {
	if !b.CanOfferFast(protocol) {
		b.ShowFast = false
	}
	r := &b.Capabilities.Reasoning
	if !hasReasoning(*r) {
		return ""
	}
	if protocol != model.ProtocolGeminiGenerateContent {
		r.ThinkingBudget = nil
		r.MinThinkingBudget = nil
	}
	levels, err := model.ParseReasoningMappings(r.Levels)
	if err != nil {
		return "reasoningCustomValueInvalid"
	}
	changed := false
	for level, m := range levels {
		if model.IsReasoningMappingSupported(protocol, m, b.TokenLimits.OutputTokenLimit) {
			continue
		}
		mapping := model.ResolveReasoningMapping(protocol, level, levels, b.TokenLimits.OutputTokenLimit)
		if mapping == nil {
			return "reasoningCustomValueInvalid"
		}
		levels[level] = *mapping
		changed = true
	}
	if changed && !encodeLevels(r, levels) {
		return "reasoningCustomValueInvalid"
	}
	return ""
}
