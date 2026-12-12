package service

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
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/auxiliary"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/requestctx"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/sse"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

// 宿主由已附着的 CDP 会话提供，不接受网页 payload 自报身份。
type promptOptimizeHostKey struct{}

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
	operationIDKey      string
	errorSourceFallback string
	actionEn            string
}

var (
	studioAuxLogSpecPromptOptimize = studioAuxiliaryLogSpec{
		idPrefix:            "opt_",
		path:                "/studio/prompt-optimize",
		compressionState:    string(requestctx.CompressionStatePromptOptimize),
		purposeSubtype:      string(requestctx.CompressionStatePromptOptimize),
		operationIDKey:      "prompt_optimize_operation_id",
		errorSourceFallback: "PROMPT_OPTIMIZE",
		actionEn:            "Prompt optimization",
	}
	studioAuxLogSpecSessionTitle = studioAuxiliaryLogSpec{
		idPrefix:            "title_",
		path:                "/studio/session-title",
		compressionState:    string(requestctx.CompressionStateTitleGeneration),
		purposeSubtype:      requestctx.StudioSessionTitlePurposeSubtype,
		operationIDKey:      "title_generation_operation_id",
		errorSourceFallback: "SESSION_TITLE",
		actionEn:            "Session title generation",
	}
)

func optimizeActivityError(err error, status int) (source, message string) {
	return auxiliaryActivityError(studioAuxLogSpecPromptOptimize, err, status)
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
		// 错误可能携带上游响应或 URL；默认日志不保存提示词、凭据或原始错误正文。
		return spec.errorSourceFallback, spec.actionEn + " failed; inspect the response in developer mode for details"
	default:
		return "", ""
	}
}

func shouldRecordPromptOptimizeAttempt(attempt auxiliary.PromptOptimizeAttempt) bool {
	return shouldRecordAuxiliaryAttempt(attempt)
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
	n := min(len(body), 16*1024)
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

func recordPromptOptimizeAttempt(
	s *StudioService,
	convID, clientSource, operationID string,
	attempt auxiliary.PromptOptimizeAttempt,
	decision *model.AccountSelectionDecision,
	hostAccountEmail string,
) {
	recordStudioAuxiliaryAttempt(s, studioAuxLogSpecPromptOptimize, convID, clientSource, operationID, attempt, "", decision, hostAccountEmail)
}

func recordSessionTitleAttempt(
	s *StudioService,
	sessionID, clientSource, operationID string,
	attempt auxiliary.AuxiliaryTextAttempt,
	generatedTitle string,
	decision *model.AccountSelectionDecision,
	hostAccountEmail string,
) {
	recordStudioAuxiliaryAttempt(s, studioAuxLogSpecSessionTitle, sessionID, clientSource, operationID, attempt, generatedTitle, decision, hostAccountEmail)
}

func recordStudioAuxiliaryAttempt(
	s *StudioService,
	spec studioAuxiliaryLogSpec,
	convID, clientSource, operationID string,
	attempt auxiliary.AuxiliaryTextAttempt,
	generatedTitle string,
	decision *model.AccountSelectionDecision,
	hostAccountEmail string,
) {
	if s.activityStore == nil || (s.configStore != nil && !s.configStore.Get().ActivityPersistenceEnabled) {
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
	if decision != nil {
		row.IsRelayed = decision.IsRelayed
		if strat := strings.TrimSpace(string(decision.Strategy)); strat != "" {
			row.RoutingStrategy = &strat
		}
	}
	source, message := auxiliaryActivityError(spec, attempt.Err, attempt.StatusCode)
	if source != "" {
		row.ErrorSource, row.ErrorMessage = &source, &message
	}
	usage, complete := sse.ObserveResponseUsage(attempt.ResponseBody)
	complete = complete && attempt.Err == nil && attempt.StatusCode >= 200 && attempt.StatusCode < 400
	meta := map[string]any{
		"purpose_subtype":         spec.purposeSubtype,
		spec.operationIDKey:       operationID,
		"usage_semantics_version": 1,
		"usage_complete":          complete,
		"pricing_matched":         false,
		"cost_lower_bound":        true,
	}
	if decision != nil {
		if strat := strings.TrimSpace(string(decision.Strategy)); strat != "" {
			meta["routing_strategy"] = strat
		}
		if code := strings.TrimSpace(decision.ReasonCode); code != "" {
			meta["decision_reason_code"] = code
		}
		if reason := strings.TrimSpace(decision.Reason); reason != "" {
			meta["decision_reason"] = reason
		}
	}
	if title := truncateLogTitle(generatedTitle); title != "" && attempt.Err == nil && attempt.StatusCode >= 200 && attempt.StatusCode < 400 {
		meta["generated_title"] = title
	}
	if usage != nil {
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
		if snapshot := s.pricing.currentSnapshot(); snapshot != nil && hasPricedUsage {
			value := func(p *int) int64 {
				if p == nil {
					return 0
				}
				return int64(*p)
			}
			estimate := snapshot.EstimateCostWithKeys(store.UsagePriceKeys(attempt.ModelID, row.IsOfficialPassthrough, nil),
				value(row.InputTokens), value(row.OutputTokens), value(row.CacheReadTokens), value(row.CacheWriteTokens), value(row.ReasoningTokens))
			meta["pricing_revision"], meta["pricing_matched"] = snapshot.Revision(), estimate.Matched
			meta["cost_lower_bound"] = !complete || !estimate.Complete
			if estimate.Matched {
				meta["pricing_key"], meta["cost_usd"], meta["savings_usd"] = estimate.Key, estimate.CostUSD, estimate.SavingsUSD
			}
		}
	}
	encoded, _ := json.Marshal(meta)
	metadata := string(encoded)
	row.ExtraMetadataJSON = &metadata
	var payload *model.ActivityPayload
	if s.configStore != nil && s.configStore.Get().DeveloperMode {
		payload = &model.ActivityPayload{
			LogID: row.ID, RequestBody: optimizeBodyExcerpt(attempt.RequestBody), ResponseBody: optimizeBodyExcerpt(attempt.ResponseBody),
		}
		row.HasPayload = payload.RequestBody != nil || payload.ResponseBody != nil
		if !row.HasPayload {
			payload = nil
		}
	}
	s.activityStore.Enqueue(row, payload)
}
