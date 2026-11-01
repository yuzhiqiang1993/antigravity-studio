package proxy

import (
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// ResolveTopologyModelLabel 解析拓扑卡片展示用的模型名。
//
// 对齐 CMP `resolveLogModelDisplayName + resolveLogInferenceTier`：
// 优先使用变体/绑定的 displayName，并按推理档位追加 (High) 等后缀，
// 避免中枢出现 byok-xxx-db498837 这类内部 ID。
func ResolveTopologyModelLabel(cfg model.AppConfig, requestedModelID string, body []byte, officialOccupiedOpt ...map[string]bool) string {
	route, ok := ResolveBYOKRouteWithIntent(cfg, requestedModelID, RequestWantsImageOutput(body), officialOccupiedOpt...)
	if !ok || route.Variant == nil || route.Binding == nil {
		return requestedModelID
	}

	base := strings.TrimSpace(route.Variant.DisplayName)
	if base == "" {
		base = strings.TrimSpace(route.Binding.DisplayName)
	}
	if base == "" {
		base = requestedModelID
	}

	exec, err := ResolveExecution(cfg, route.Variant, extractParameterOverrides(body))
	if err != nil || exec.FinalReasoningLevel == nil {
		return base
	}
	level := *exec.FinalReasoningLevel
	if level == "" || level == model.ReasoningLevelOff {
		return base
	}
	label := model.ActivityReasoningLevelLabel(level)
	if label == "" || strings.Contains(strings.ToLower(base), strings.ToLower(label)) {
		return base
	}
	return model.StripDisplayLevelSuffix(base) + " (" + label + ")"
}

func nonEmptyString(value string) *string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}
