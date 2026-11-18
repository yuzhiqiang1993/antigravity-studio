package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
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

type promptOptimizeLogPage struct {
	Items              []model.ActivityLog `json:"items"`
	PersistenceEnabled bool                `json:"persistence_enabled"`
}

func (s *StudioService) getPromptOptimizeLogs(ctx context.Context, hostType model.HostType, rawConvID string) (*promptOptimizeLogPage, error) {
	convID, valid := normalizeHUDConversationID(rawConvID)
	if !valid {
		return nil, s.hudLocalizedError("会话 ID 格式非法", "Invalid conversation ID")
	}
	hostType, valid = host.NormalizeCDPHostType(hostType)
	if !valid {
		return nil, s.hudLocalizedError("不支持的宿主", "Unsupported host")
	}
	page := &promptOptimizeLogPage{Items: []model.ActivityLog{}, PersistenceEnabled: s.activityStore != nil}
	if s.configStore != nil {
		page.PersistenceEnabled = page.PersistenceEnabled && s.configStore.Get().ActivityPersistenceEnabled
	}
	if !page.PersistenceEnabled || convID == "" {
		return page, nil
	}
	items, err := s.activityStore.ListPromptOptimizeLogs(ctx, convID, host.CDPHostDisplayName(hostType))
	if err != nil {
		return nil, err
	}
	// HUD 仅展示调用摘要，完整请求/响应仍由 Studio 的开发者模式详情读取。
	for i := range items {
		items[i].HostAccountEmail = nil
		items[i].RoutedAccountEmail = nil
		items[i].RoutedAccountID = nil
		items[i].ExtraMetadataJSON = nil
		items[i].ModelIdentityJSON = nil
		items[i].ErrorMessage = nil
	}
	page.Items = items
	return page, nil
}

func optimizeActivityError(err error, status int) (source, message string) {
	switch {
	case errors.Is(err, context.Canceled):
		return "REQUEST_CANCELLED", "Prompt optimization was canceled"
	case errors.Is(err, context.DeadlineExceeded):
		return "UPSTREAM_TIMEOUT", "Prompt optimization timed out"
	case status >= 400:
		return "UPSTREAM_RESPONSE", fmt.Sprintf("Prompt optimization returned HTTP %d", status)
	case err != nil:
		var networkErr net.Error
		if errors.As(err, &networkErr) && networkErr.Timeout() {
			return "UPSTREAM_TIMEOUT", "Prompt optimization timed out"
		}
		// 错误可能携带上游响应或 URL；默认日志不保存提示词、凭据或原始错误正文。
		return "PROMPT_OPTIMIZE", "Prompt optimization failed; inspect the response in developer mode for details"
	default:
		return "", ""
	}
}

func shouldRecordPromptOptimizeAttempt(attempt session.PromptOptimizeAttempt) bool {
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

func (s *StudioService) recordPromptOptimizeAttempt(convID, clientSource, operationID string, attempt session.PromptOptimizeAttempt) {
	if s.activityStore == nil || (s.configStore != nil && !s.configStore.Get().ActivityPersistenceEnabled) {
		return
	}
	purpose := string(proxy.CompressionStatePromptOptimize)
	row := &model.ActivityLog{
		ID: "opt_" + uuid.NewString(), Timestamp: attempt.StartedAt.UnixMilli(),
		Method: http.MethodPost, Path: "/studio/prompt-optimize", StatusCode: attempt.StatusCode,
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
	source, message := optimizeActivityError(attempt.Err, attempt.StatusCode)
	if source != "" {
		row.ErrorSource, row.ErrorMessage = &source, &message
	}
	usage, complete := proxy.ObserveResponseUsage(attempt.ResponseBody)
	complete = complete && attempt.Err == nil && attempt.StatusCode >= 200 && attempt.StatusCode < 400
	meta := map[string]any{
		"purpose_subtype": purpose, "prompt_optimize_operation_id": operationID,
		"usage_semantics_version": 1, "usage_complete": complete,
		"pricing_matched": false, "cost_lower_bound": true,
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
		// 此处只记录官方 Gemini：promptTokenCount 包含缓存，candidatesTokenCount 不含思考。
		if row.InputTokens != nil && row.CacheReadTokens != nil {
			*row.InputTokens = max(0, *row.InputTokens-*row.CacheReadTokens)
		}
		// 与网关一致：空 usage 或仅有总量不计价，显式零分项仍是已知用量。
		hasPricedUsage := usage.InputTokens != nil || usage.OutputTokens != nil ||
			usage.CacheReadTokens != nil || usage.CacheWriteTokens != nil || usage.ReasoningTokens != nil
		if s.pricingCatalog != nil && hasPricedUsage {
			value := func(p *int) int64 {
				if p == nil {
					return 0
				}
				return int64(*p)
			}
			snapshot := s.pricingCatalog.Snapshot()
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
