package proxy

import (
	"encoding/json"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/requestctx"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// 官方请求显式写出空串，避免前端合并同一请求时沿用上一账号的归属。
type officialActivityModels struct {
	RequestedModelID string `json:"requested_model_id"`
	ResponseModelID  string `json:"response_model_id"`
	UpstreamModelID  string `json:"upstream_model_id"`
}

type activityMetadata struct {
	requestctx.PurposeMetadata
	compressionMetadata
	*store.ActivityUsage
	*officialActivityModels

	ToolCalls              []model.ActivityToolCall  `json:"tool_calls,omitempty"`
	SpeedPrecision         string                    `json:"speed_precision,omitempty"`
	ResponseID             string                    `json:"response_id,omitempty"`
	GeneratedImageCount    int                       `json:"generated_image_count,omitempty"`
	GeneratedImageMimeType string                    `json:"generated_image_mime_type,omitempty"`
	ContextBreakdown       *model.ContextBreakdown   `json:"context_breakdown,omitempty"`
	BYOKDiagnostics        *byokDiagnostics          `json:"byok_diagnostics,omitempty"`
	RelayCategory          *string                   `json:"relay_category,omitempty"`
	DecisionReason         *string                   `json:"decision_reason,omitempty"`
	DecisionReasonCode     model.SelectionReasonCode `json:"decision_reason_code,omitempty"`
	RoutingStrategy        *string                   `json:"routing_strategy,omitempty"`
	FailureKind            string                    `json:"failure_kind,omitempty"`
	ContextLimitTokens     int64                     `json:"context_limit_tokens,omitempty"`
	RetryAfterMs           int64                     `json:"retry_after_ms,omitempty"`
}

// writeTo 在所有字段就绪后只编码一次。失败的非官方请求没有意图字段时仍不写元数据。
func (m *activityMetadata) writeTo(log *model.ActivityLog, attribution model.SessionAttribution) {
	if log.IsOfficialPassthrough {
		m.officialActivityModels = &officialActivityModels{
			RequestedModelID: attribution.RequestedModelID,
			ResponseModelID:  attribution.ResponseModelID,
			UpstreamModelID:  attribution.UpstreamModelID,
		}
		identity, _ := json.Marshal(m.officialActivityModels)
		log.ModelIdentityJSON = new(string(identity))
		log.RoutingStrategy = nonEmptyString(attribution.RoutingStrategy)
		if m.ActivityUsage == nil {
			m.ActivityUsage = store.NewActivityUsage(false)
		}
		m.RoutingStrategy = &attribution.RoutingStrategy
		m.DecisionReasonCode = attribution.DecisionReasonCode
		m.DecisionReason = &attribution.DecisionReason
		m.RelayCategory = nil
	}
	if data, err := json.Marshal(m); err == nil && len(data) > len("{}") {
		log.ExtraMetadataJSON = new(string(data))
	}
}
