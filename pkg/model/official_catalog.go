package model

import (
	"encoding/json"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
)

// =========================================================================
// 官方模型目录领域模型
// =========================================================================

// OfficialCatalogSnapshotSchemaVersion 当前官方目录快照 Schema 版本。
const OfficialCatalogSnapshotSchemaVersion = 1

// IdentityStatus 模型身份解析状态。
type IdentityStatus string

const (
	IdentityStatusResolved   IdentityStatus = "RESOLVED"
	IdentityStatusUnresolved IdentityStatus = "UNRESOLVED"
)

// IdentitySource 模型身份来源。
type IdentitySource string

const (
	IdentitySourceOfficialProviderModel IdentitySource = "OFFICIAL_PROVIDER_MODEL"
	IdentitySourceUserCustom            IdentitySource = "USER_CUSTOM"
	IdentitySourceInferred              IdentitySource = "INFERRED"
)

// IdentityConfidence 模型身份解析置信度。
type IdentityConfidence string

const (
	IdentityConfidenceExact   IdentityConfidence = "EXACT"
	IdentityConfidencePartial IdentityConfidence = "PARTIAL"
	IdentityConfidenceUnknown IdentityConfidence = "UNKNOWN"
)

// ModelIdentityResolution 模型身份解析结果。
type ModelIdentityResolution struct {
	Status     IdentityStatus     `json:"status"`
	Source     IdentitySource     `json:"source"`
	Confidence IdentityConfidence `json:"confidence"`
}

// OfficialModelQuotaInfo 官方模型配额信息。
type OfficialModelQuotaInfo struct {
	RemainingFraction *float64 `json:"remaining_fraction,omitempty"`
	ResetTime         string   `json:"reset_time,omitempty"`
}

// OfficialModelTags 官方模型标签元数据。
type OfficialModelTags struct {
	Title       string `json:"title,omitempty"`
	Description string `json:"description,omitempty"`
}

// EffectiveContextProfile 由后端代理统一按方案 A 优先级解析出的权威上下文画像，
// 供前端只读消费，避免前端镜像 4-Pass 上下文窗口优先级规则导致漂移。
type EffectiveContextProfile struct {
	WorkingLimit         int64  `json:"working_limit,omitempty"`
	PhysicalLimit        int64  `json:"physical_limit,omitempty"`
	CompressionThreshold int64  `json:"compression_threshold,omitempty"`
	LimitKind            string `json:"limit_kind,omitempty"`
}

// OfficialCatalogModel 官方目录模型条目。
type OfficialCatalogModel struct {
	CatalogModelID          string                     `json:"catalog_model_id"`
	RuntimeModelID          string                     `json:"runtime_model_id,omitempty"`
	ProviderModelID         string                     `json:"provider_model_id,omitempty"`
	CanonicalModelID        string                     `json:"canonical_model_id,omitempty"`
	BaseModelID             string                     `json:"base_model_id,omitempty"`
	Version                 string                     `json:"version,omitempty"`
	DisplayName             string                     `json:"display_name"`
	CatalogAPIProvider      string                     `json:"catalog_api_provider,omitempty"`
	ProviderVendor          string                     `json:"provider_vendor,omitempty"`
	ReasoningProfile        *ReasoningProfile          `json:"reasoning_profile,omitempty"`
	IdentityResolution      ModelIdentityResolution    `json:"identity_resolution"`
	ContextWindow           *int64                     `json:"context_window,omitempty"`
	MaxTokens               *int64                     `json:"max_tokens,omitempty"`
	InputTokenLimit         *int64                     `json:"input_token_limit,omitempty"`
	OutputTokenLimit        *int64                     `json:"output_token_limit,omitempty"`
	SupportsVision          bool                       `json:"supports_vision"`
	SupportsTools           bool                       `json:"supports_tools"`
	SupportsReasoning       bool                       `json:"supports_reasoning"`
	IsRecommended           bool                       `json:"is_recommended"`
	IsDeprecated            bool                       `json:"is_deprecated"`
	ReplacementCatalogID    string                     `json:"replacement_catalog_model_id,omitempty"`
	AgentSortOrder          *int64                     `json:"agent_sort_order,omitempty"`
	Roles                   []string                   `json:"roles"`
	TierGroupIDs            []string                   `json:"tier_group_ids"`
	QuotaInfo               *OfficialModelQuotaInfo    `json:"quota_info,omitempty"`
	Tags                    *OfficialModelTags         `json:"tags,omitempty"`
	CompressionPolicy       *ModelCompressionPolicy    `json:"compression_policy,omitempty"`
	EffectiveContextProfile *EffectiveContextProfile   `json:"effective_context_profile,omitempty"`
	RawExtra                map[string]json.RawMessage `json:"raw_extra,omitempty"`
}

// OfficialModelReplacement 官方模型废弃替换关系。
type OfficialModelReplacement struct {
	CatalogModelID       string `json:"catalog_model_id"`
	ReplacementCatalogID string `json:"replacement_catalog_model_id"`
}

// OfficialCatalogSnapshot 官方目录完整快照。
type OfficialCatalogSnapshot struct {
	SchemaVersion       int                        `json:"schema_version"`
	Models              []OfficialCatalogModel     `json:"models"`
	Replacements        []OfficialModelReplacement `json:"replacements"`
	TierGroups          map[string][]string        `json:"tier_groups"`
	DefaultAgentModelID string                     `json:"default_agent_model_id,omitempty"`
	RoleModelIDs        map[string][]string        `json:"role_model_ids"`
	FetchedAt           int64                      `json:"fetched_at"`
}

// =========================================================================
// 模型 ID 归一化
// =========================================================================

// ModelNamespacePrefix 模型命名空间前缀。
const ModelNamespacePrefix = "models/"

// NormalizeModelID 归一化模型标识符。
//
// `value.trim().removePrefix("models/")`
//
// 注意：原版**不做**大小写转换，也不做版本号点号/横杠转换，
// 因为模型 ID 在官方目录中是大小写敏感的键。
func NormalizeModelID(raw string) string {
	return strings.TrimPrefix(strings.TrimSpace(raw), ModelNamespacePrefix)
}

// HasFlag 判断原始目录是否明确打开任一标记。别名同时出现时保留任一为真的语义。
func (m OfficialCatalogModel) HasFlag(keys ...string) bool {
	for _, key := range keys {
		if string(m.RawExtra[key]) == "true" {
			return true
		}
	}
	return false
}

// ExtraStrings 保留单字符串与数组两种上游格式，区分未声明与显式空列表。
func (m OfficialCatalogModel) ExtraStrings(keys ...string) []string {
	raw := jsonwire.Object(m.RawExtra)
	for _, key := range keys {
		if text, ok := raw.String(key); ok {
			return []string{text}
		}
		if items := raw.Array(key); items != nil {
			values := make([]string, 0, len(items))
			for _, item := range items {
				if text, ok := jsonwire.String(item); ok {
					values = append(values, text)
				}
			}
			return values
		}
	}
	return nil
}
