package assistance

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/auxiliary"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/requestctx"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/sse"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// 宿主由已附着的 CDP 会话提供，不接受网页 payload 自报身份。
type promptOptimizeHostKey struct{}

func WithHost(ctx context.Context, hostType model.HostType) context.Context {
	return context.WithValue(ctx, promptOptimizeHostKey{}, hostType)
}

func promptOptimizeClientSource(ctx context.Context) string {
	if h, ok := ctx.Value(promptOptimizeHostKey{}).(model.HostType); ok {
		if normalized, valid := host.NormalizeCDPHostType(h); valid {
			return host.CDPHostDisplayName(normalized)
		}
	}
	return "Studio"
}

type studioAuxiliaryLogSpec struct {
	idPrefix            string
	path                string
	compressionState    string
	purposeSubtype      string
	errorSourceFallback string
	actionEn            string
}

func promptLog() studioAuxiliaryLogSpec {
	return studioAuxiliaryLogSpec{
		idPrefix:            "opt_",
		path:                "/studio/prompt-optimize",
		compressionState:    string(requestctx.CompressionStatePromptOptimize),
		purposeSubtype:      string(requestctx.CompressionStatePromptOptimize),
		errorSourceFallback: "PROMPT_OPTIMIZE",
		actionEn:            "Prompt optimization",
	}
}

func predictionLog() studioAuxiliaryLogSpec {
	return studioAuxiliaryLogSpec{
		idPrefix:            "prediction_",
		path:                "/studio/prompt-prediction",
		compressionState:    string(requestctx.CompressionStatePromptPrediction),
		purposeSubtype:      string(requestctx.CompressionStatePromptPrediction),
		errorSourceFallback: "PROMPT_PREDICTION",
		actionEn:            "Next prompt prediction",
	}
}

func titleLog() studioAuxiliaryLogSpec {
	return studioAuxiliaryLogSpec{
		idPrefix:            "title_",
		path:                "/studio/session-title",
		compressionState:    string(requestctx.CompressionStateTitleGeneration),
		purposeSubtype:      requestctx.StudioSessionTitlePurposeSubtype,
		errorSourceFallback: "SESSION_TITLE",
		actionEn:            "Session title generation",
	}
}

func auxiliaryActivityError(spec studioAuxiliaryLogSpec, err error, status int) (source, message string) {
	switch {
	case errors.Is(err, context.Canceled):
		return model.ErrorSourceRequestCancelled, spec.actionEn + " was canceled"
	case errors.Is(err, context.DeadlineExceeded):
		return model.ErrorSourceUpstreamTimeout, spec.actionEn + " timed out"
	case status >= 400:
		return model.ErrorSourceUpstreamResponse, fmt.Sprintf("%s returned HTTP %d", spec.actionEn, status)
	case err != nil:
		var networkErr net.Error
		if errors.As(err, &networkErr) && networkErr.Timeout() {
			return model.ErrorSourceUpstreamTimeout, spec.actionEn + " timed out"
		}
		if spec.compressionState == string(requestctx.CompressionStatePromptPrediction) {
			return spec.errorSourceFallback, spec.actionEn + " failed"
		}
		// 错误可能携带上游响应或 URL；默认日志不保存提示词、凭据或原始错误正文。
		return spec.errorSourceFallback, spec.actionEn + " failed; inspect the response in developer mode for details"
	default:
		return "", ""
	}
}

func shouldRecordAuxiliaryAttempt(attempt auxiliary.AuxiliaryTextAttempt) bool {
	if !attempt.LocalProxy {
		return true
	}
	// 已到达网关的 BYOK 请求由网关记录；只有连接建立失败才在服务层补一条。
	var opErr *net.OpError
	return attempt.StatusCode == 0 && errors.As(attempt.Err, &opErr) && opErr.Op == "dial"
}

func optimizeBodyExcerpt(body []byte) *string {
	if len(body) == 0 {
		return nil
	}
	const maxExcerptBytes = 16 << 10
	n := min(len(body), maxExcerptBytes)
	text := strings.ToValidUTF8(string(body[:n]), "")
	return &text
}

func truncateLogTitle(raw string) string {
	s := strings.TrimSpace(raw)
	const maxRunes = 72
	if s == "" || utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	runes := []rune(s)
	return string(runes[:maxRunes-3]) + "..."
}

func (s *Service) RecordPromptAttempt(
	convID, clientSource, operationID string,
	attempt auxiliary.PromptOptimizeAttempt,
	decision *model.AccountSelectionDecision,
	hostAccountEmail string,
) {
	s.recordAttempt(promptLog(), convID, clientSource, operationID, attempt, "", decision, hostAccountEmail)
}

func (s *Service) recordTitleAttempt(
	sessionID, clientSource, operationID string,
	attempt auxiliary.AuxiliaryTextAttempt,
	generatedTitle string,
	decision *model.AccountSelectionDecision,
	hostAccountEmail string,
) {
	s.recordAttempt(titleLog(), sessionID, clientSource, operationID, attempt, generatedTitle, decision, hostAccountEmail)
}

type auxiliaryMetadata struct {
	*store.ActivityUsage
	PurposeSubtype      string  `json:"purpose_subtype"`
	PromptOperation     *string `json:"prompt_optimize_operation_id,omitempty"`
	PredictionOperation *string `json:"prompt_prediction_operation_id,omitempty"`
	TitleOperation      *string `json:"title_generation_operation_id,omitempty"`
	Strategy            string  `json:"routing_strategy,omitempty"`
	ReasonCode          string  `json:"decision_reason_code,omitempty"`
	Reason              string  `json:"decision_reason,omitempty"`
	Title               string  `json:"generated_title,omitempty"`
}

func (s *Service) recordAttempt(
	spec studioAuxiliaryLogSpec,
	convID, clientSource, operationID string,
	attempt auxiliary.AuxiliaryTextAttempt,
	generatedTitle string,
	decision *model.AccountSelectionDecision,
	hostAccountEmail string,
) {
	if s.Activity == nil || (s.Config != nil && !s.Config.ReadOnlySnapshot().ActivityPersistenceEnabled) {
		return
	}
	purpose := spec.compressionState
	row := &model.ActivityLog{
		ID: spec.idPrefix + uuid.NewString(), Timestamp: attempt.StartedAt.UnixMilli(),
		Method: http.MethodPost, Path: spec.path, StatusCode: attempt.StatusCode,
		DurationMs: attempt.DurationMs, ClientSource: &clientSource, CompressionState: &purpose,
		IsOfficialPassthrough: attempt.Account != nil,
	}
	if convID != "" {
		row.SessionID = &convID
	}
	if attempt.ModelID != "" {
		row.ModelID = &attempt.ModelID
	}
	if attempt.Account != nil {
		id, email := attempt.Account.ID, attempt.Account.Profile.Email
		row.RoutedAccountID, row.RoutedAccountEmail = &id, &email
	}
	if trimmedHost := strings.TrimSpace(hostAccountEmail); trimmedHost != "" {
		row.HostAccountEmail = &trimmedHost
	}
	source, message := auxiliaryActivityError(spec, attempt.Err, attempt.StatusCode)
	if source != "" {
		row.ErrorSource, row.ErrorMessage = &source, &message
	}
	success := attempt.Err == nil && attempt.StatusCode >= http.StatusOK && attempt.StatusCode < http.StatusBadRequest
	meta := &auxiliaryMetadata{PurposeSubtype: spec.purposeSubtype}
	switch requestctx.ContextCompressionState(purpose) {
	case requestctx.CompressionStatePromptOptimize:
		meta.PromptOperation = &operationID
	case requestctx.CompressionStatePromptPrediction:
		meta.PredictionOperation = &operationID
	case requestctx.CompressionStateTitleGeneration:
		meta.TitleOperation = &operationID
		if success {
			meta.Title = truncateLogTitle(generatedTitle)
		}
	}
	if decision != nil {
		row.IsRelayed = decision.IsRelayed
		if strat := strings.TrimSpace(string(decision.Strategy)); strat != "" {
			row.RoutingStrategy = &strat
			meta.Strategy = strat
		}
		if code := strings.TrimSpace(decision.ReasonCode); code != "" {
			meta.ReasonCode = code
		}
		if reason := strings.TrimSpace(decision.Reason); reason != "" {
			meta.Reason = reason
		}
	}
	s.applyUsage(row, meta, &attempt, success)
	encoded, _ := json.Marshal(meta)
	metadata := string(encoded)
	row.ExtraMetadataJSON = &metadata
	var payload *model.ActivityPayload
	if purpose != string(requestctx.CompressionStatePromptPrediction) && s.Config != nil && s.Config.ReadOnlySnapshot().DeveloperMode {
		payload = &model.ActivityPayload{
			LogID: row.ID, RequestBody: optimizeBodyExcerpt(attempt.RequestBody), ResponseBody: optimizeBodyExcerpt(attempt.ResponseBody),
		}
		row.HasPayload = payload.RequestBody != nil || payload.ResponseBody != nil
		if !row.HasPayload {
			payload = nil
		}
	}
	s.Activity.Enqueue(row, payload)
}

func (s *Service) applyUsage(
	row *model.ActivityLog, meta *auxiliaryMetadata,
	attempt *auxiliary.AuxiliaryTextAttempt, success bool,
) {
	usage, complete := sse.ObserveResponseUsage(attempt.ResponseBody)
	complete = complete && success
	meta.ActivityUsage = store.NewActivityUsage(complete)
	if usage == nil {
		return
	}
	toInt := func(value *int64) *int {
		if value == nil {
			return nil
		}
		v := int(*value)
		return &v
	}
	row.InputTokens, row.OutputTokens = toInt(usage.InputTokens), toInt(usage.OutputTokens)
	row.CacheReadTokens, row.CacheWriteTokens = toInt(usage.CacheReadTokens), toInt(usage.CacheWriteTokens)
	row.ReasoningTokens, row.TotalTokens = toInt(usage.ReasoningTokens), toInt(usage.TotalTokens)
	// 此处只记录官方直连：promptTokenCount 包含缓存，candidatesTokenCount 不含思考。
	if row.InputTokens != nil && row.CacheReadTokens != nil {
		*row.InputTokens = max(0, *row.InputTokens-*row.CacheReadTokens)
	}
	// 与网关一致：空 usage 或仅有总量不计价，显式零分项仍是已知用量。
	hasPricedUsage := usage.InputTokens != nil || usage.OutputTokens != nil ||
		usage.CacheReadTokens != nil || usage.CacheWriteTokens != nil || usage.ReasoningTokens != nil
	snapshot := s.Prices.CurrentSnapshot()
	if snapshot == nil || !hasPricedUsage {
		return
	}
	keys := snapshot.ModelIdentities().UsagePriceKeys(attempt.ModelID, row.IsOfficialPassthrough, nil)
	meta.ApplyEstimate(snapshot.Revision(), snapshot.EstimateActivityCost(keys, row))
}
