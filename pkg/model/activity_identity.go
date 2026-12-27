package model

import "strings"

// 活动日志中的模型身份。
//
// 拓扑卡片、日志列表等位置都优先展示 `displayName` / `detailedDisplayName`，
// 而不是内部 catalog / variant ID（例如 byok-xxx-db498837）。

// ActivityReasoningProfile 推理档位快照（仅记录档位，避免整份 profile 冗余）。
type ActivityReasoningProfile struct {
	Level *ReasoningLevel `json:"level,omitempty"`
}

// ActivityModelIdentity 请求的模型身份快照。
type ActivityModelIdentity struct {
	RequestedModelID *string `json:"requested_model_id,omitempty"`
	VariantID        *string `json:"variant_id,omitempty"`
	CatalogModelID   *string `json:"catalog_model_id,omitempty"`
	RuntimeModelID   *string `json:"runtime_model_id,omitempty"`
	BindingID        *string `json:"binding_id,omitempty"`
	ProviderConfigID *string `json:"provider_config_id,omitempty"`
	ProviderModelID  *string `json:"provider_model_id,omitempty"`
	UpstreamModelID  *string `json:"upstream_model_id,omitempty"`
	ResponseModelID  *string `json:"response_model_id,omitempty"`
	CanonicalModelID *string `json:"canonical_model_id,omitempty"`
	ProviderVendor   *string `json:"provider_vendor,omitempty"`
	DisplayName      *string `json:"display_name,omitempty"`

	ReasoningProfile     *ActivityReasoningProfile `json:"reasoning_profile,omitempty"`
	RequestedServiceTier string                    `json:"requested_service_tier,omitempty"`
	ResponseServiceTier  string                    `json:"response_service_tier,omitempty"`
	Generations          []GenerationUsage         `json:"generations,omitempty"`
}

// GenerationUsage 记录一次生成的互斥计费分量，仅在同一调用发生工具纠偏时保存。
type GenerationUsage struct {
	ModelID       string `json:"model_id,omitempty"`
	ServiceTier   string `json:"service_tier,omitempty"`
	Input         int64  `json:"input"`
	Output        int64  `json:"output"`
	CacheRead     int64  `json:"cache_read"`
	CacheWrite    int64  `json:"cache_write"`
	Reasoning     int64  `json:"reasoning"`
	CacheReported bool   `json:"cache_reported"`
	Reported      bool   `json:"reported"`
	Complete      bool   `json:"complete"`
}

// GenerationCacheCoverage 汇总多轮工具纠偏记录中已回报与未回报缓存的输入分量。
// 仅当记录包含多轮 generations 时返回 ok=true；调用方据此把未回报轮次排除出缓存命中率分母。
func (i *ActivityModelIdentity) GenerationCacheCoverage() (reportedRead, reportedInput, unreportedInput int64, hasReported, ok bool) {
	if i == nil || len(i.Generations) == 0 {
		return 0, 0, 0, false, false
	}
	for _, g := range i.Generations {
		if g.Input < 0 || g.CacheRead < 0 || g.CacheWrite < 0 {
			continue
		}
		turnInput := g.Input + g.CacheRead + g.CacheWrite
		if g.CacheReported {
			reportedRead += g.CacheRead
			reportedInput += turnInput
			hasReported = true
		} else {
			unreportedInput += turnInput
		}
	}
	return reportedRead, reportedInput, unreportedInput, hasReported, true
}

// BYOK 服务档同时用于计价键、用量分组和延迟分组。
const (
	OpenAIFastTier            = "priority"
	OpenAILegacyFastTier      = "fast"
	BYOKFastSuffix            = "#fast"
	BYOKUnconfirmedFastSuffix = "#fast-unconfirmed"
)

// BYOKPriceSuffix 区分服务商报价。同一轮工具调用未确认或出现多档时，不套用普通或 Fast 单价。
func (i *ActivityModelIdentity) BYOKPriceSuffix() string {
	if i == nil {
		return ""
	}
	switch i.ResponseServiceTier {
	case OpenAIFastTier, OpenAILegacyFastTier:
		return BYOKFastSuffix
	case "mixed":
		return BYOKUnconfirmedFastSuffix
	case "default":
		return ""
	}
	if i.RequestedServiceTier != "" {
		return BYOKUnconfirmedFastSuffix
	}
	return ""
}

// PrimaryModelID 返回最贴近用户可读的主模型 ID。
func (i *ActivityModelIdentity) PrimaryModelID() string {
	if i == nil {
		return ""
	}
	candidates := []*string{
		i.CatalogModelID, i.RuntimeModelID, i.VariantID,
		i.ProviderModelID, i.UpstreamModelID, i.RequestedModelID, i.ResponseModelID,
	}
	for _, candidate := range candidates {
		if candidate == nil {
			continue
		}
		value := strings.TrimSpace(*candidate)
		if value == "" {
			continue
		}
		for _, prefix := range []string{
			"official-variant:", "official-binding:", "variant:", "binding:", "catalog:", "runtime:", "models/",
		} {
			value = strings.TrimPrefix(value, prefix)
		}
		if value != "" {
			return value
		}
	}
	return ""
}

// DetailedDisplayName 返回带推理档位后缀的展示名。
func (i *ActivityModelIdentity) DetailedDisplayName() string {
	if i == nil {
		return ""
	}
	base := ""
	if i.DisplayName != nil {
		base = strings.TrimSpace(*i.DisplayName)
	}
	if base == "" {
		base = i.PrimaryModelID()
	}
	if base == "" {
		return ""
	}

	level := i.reasoningLevel()
	if level == nil {
		return base
	}
	return FormatActivityModelLabel(base, *level)
}

// FormatActivityModelLabel 保留目录中等价的档位写法，覆盖已过时的档位后缀。
func FormatActivityModelLabel(base string, level ReasoningLevel) string {
	label := ActivityReasoningLevelLabel(level)
	if label == "" {
		return base
	}
	suffix := displayLevelSuffix.FindString(strings.TrimSpace(base))
	tier := strings.Trim(strings.ToLower(suffix), " ()")
	if tier == strings.ToLower(label) || (level == ReasoningLevelXHigh && (strings.HasPrefix(tier, "extra") || strings.HasPrefix(tier, "x"))) {
		return base
	}
	if level == ReasoningLevelOff {
		return StripDisplayLevelSuffix(base)
	}
	if suffix == "" && strings.Contains(strings.ToLower(base), strings.ToLower(label)) {
		return base
	}
	return StripDisplayLevelSuffix(base) + " (" + label + ")"
}

func (i *ActivityModelIdentity) reasoningLevel() *ReasoningLevel {
	if i == nil || i.ReasoningProfile == nil {
		return nil
	}
	return i.ReasoningProfile.Level
}

// ActivityReasoningLevelLabel 推理档位展示标签。
//
// 与 `ReasoningLevelLabel`（用于生成变体名，如 "HIGH"/"Extra High"）不同，
// 这里采用精简展示口径：High / X-High / Medium …
func ActivityReasoningLevelLabel(level ReasoningLevel) string {
	switch level {
	case ReasoningLevelOff:
		return "Off"
	case ReasoningLevelLow:
		return "Low"
	case ReasoningLevelMedium:
		return "Medium"
	case ReasoningLevelHigh:
		return "High"
	case ReasoningLevelXHigh:
		return "X-High"
	case ReasoningLevelMax:
		return "Max"
	case ReasoningLevelAdaptive:
		return "Adaptive"
	case ReasoningLevelAuto:
		return "Auto"
	default:
		return ""
	}
}
