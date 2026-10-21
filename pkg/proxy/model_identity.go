package proxy

import (
	"encoding/json"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// buildBYOKModelIdentity 组装活动日志中的模型身份快照。
//
// 1:1 对齐 CMP `ActivityModelIdentity`：中枢拓扑卡片与日志列表据此展示
// 可读的 displayName（含推理档位），而不是内部 catalog / variant ID。
func buildBYOKModelIdentity(cfg model.AppConfig, requestedModelID string, body []byte) *string {
	route, ok := ResolveBYOKRouteWithIntent(cfg, requestedModelID, RequestWantsImageOutput(body))
	if !ok || route.Variant == nil || route.Binding == nil {
		return nil
	}

	identity := model.ActivityModelIdentity{
		RequestedModelID: nonEmptyString(requestedModelID),
		VariantID:        nonEmptyString(route.Variant.VariantID),
		CatalogModelID:   nonEmptyString(route.Variant.CatalogModelID),
		RuntimeModelID:   nonEmptyString(route.Variant.RuntimeModelID),
		BindingID:        nonEmptyString(route.Binding.BindingID),
		ProviderConfigID: nonEmptyString(route.Provider.ID),
		ProviderModelID:  nonEmptyString(route.Binding.ProviderModelID),
		ProviderVendor:   nonEmptyString(route.Binding.ProviderVendor),
	}

	displayName := strings.TrimSpace(route.Variant.DisplayName)
	if displayName == "" {
		displayName = strings.TrimSpace(route.Binding.DisplayName)
	}
	if displayName != "" {
		identity.DisplayName = &displayName
	}

	if exec, err := ResolveExecution(cfg, route.Variant, extractParameterOverrides(body)); err == nil &&
		exec.FinalReasoningLevel != nil && *exec.FinalReasoningLevel != "" {
		level := *exec.FinalReasoningLevel
		identity.ReasoningProfile = &model.ActivityReasoningProfile{Level: &level}
	}

	raw, err := json.Marshal(identity)
	if err != nil {
		return nil
	}
	encoded := string(raw)
	return &encoded
}

// ResolveTopologyModelLabel 解析拓扑卡片展示用的模型名。
//
// 对齐 CMP `resolveLogModelDisplayName + resolveLogInferenceTier`：
// 优先使用变体/绑定的 displayName，并按推理档位追加 (High) 等后缀，
// 避免中枢出现 byok-xxx-db498837 这类内部 ID。
func ResolveTopologyModelLabel(cfg model.AppConfig, requestedModelID string, body []byte) string {
	route, ok := ResolveBYOKRouteWithIntent(cfg, requestedModelID, RequestWantsImageOutput(body))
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
