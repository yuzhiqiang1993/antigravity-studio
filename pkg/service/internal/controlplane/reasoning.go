package controlplane

import (
	"fmt"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func applyAutoReasoningMapping(b *model.ProviderModelBinding, protocol model.ProviderProtocol, raw string) error {
	mappings, err := model.ParseReasoningMappings(b.Capabilities.Reasoning.Levels)
	if err != nil {
		return err
	}
	text := strings.TrimSpace(raw)
	if text == "" {
		delete(mappings, model.ReasoningLevelAuto)
		if len(mappings) == 0 {
			mappings = nil
		}
		return b.Capabilities.Reasoning.SetLevelMappings(mappings)
	}
	m, ok := model.ParseCustomReasoningMapping(protocol, text, b.TokenLimits.OutputTokenLimit)
	if !ok {
		return fmt.Errorf("协议 %s 不支持自定义 auto 思考映射 %q", protocol, text)
	}
	mappings[model.ReasoningLevelAuto] = m
	b.Capabilities.Reasoning.Supported = new(true)
	return b.Capabilities.Reasoning.SetLevelMappings(mappings)
}
