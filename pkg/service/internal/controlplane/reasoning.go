package controlplane

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func applyAutoReasoningMapping(b *model.ProviderModelBinding, protocol model.ProviderProtocol, raw string) error {
	mappings, err := model.ParseReasoningMappings(b.Capabilities.Reasoning.Levels)
	if err != nil || mappings == nil {
		mappings = map[string]model.ReasoningMapping{}
	}
	text := strings.TrimSpace(raw)
	if text == "" {
		delete(mappings, model.ReasoningLevelAuto)
		return encodeControlReasoningLevels(&b.Capabilities.Reasoning, mappings)
	}
	m, ok := parseAutoReasoningMapping(protocol, text, b.TokenLimits.OutputTokenLimit)
	if !ok {
		return fmt.Errorf("协议 %s 不支持自定义 auto 思考映射 %q", protocol, text)
	}
	mappings[model.ReasoningLevelAuto] = m
	b.Capabilities.Reasoning.Supported = new(true)
	return encodeControlReasoningLevels(&b.Capabilities.Reasoning, mappings)
}

func parseAutoReasoningMapping(protocol model.ProviderProtocol, text string, out *int64) (model.ReasoningMapping, bool) {
	var m model.ReasoningMapping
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

func encodeControlReasoningLevels(r *model.ReasoningCapability, mappings map[string]model.ReasoningMapping) error {
	if len(mappings) == 0 {
		r.Levels = nil
		return nil
	}
	rawJSON, err := json.Marshal(mappings)
	if err != nil {
		return err
	}
	var parsed model.ReasoningCapability
	if err := json.Unmarshal(rawJSON, &parsed.Levels); err != nil {
		return err
	}
	r.Levels = parsed.Levels
	return nil
}
