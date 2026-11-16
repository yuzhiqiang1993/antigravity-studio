package service

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func stripHUDModelPrefix(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if idx := strings.LastIndex(s, "/models/"); idx >= 0 {
		s = s[idx+len("/models/"):]
	}
	for _, prefix := range []string{
		"official-variant:", "official-binding:", "variant:", "binding:", "catalog:", "runtime:", "models/",
	} {
		s = strings.TrimPrefix(s, prefix)
	}
	return strings.TrimSpace(s)
}

func compactHUDModelLabel(requested, runtime, upstream, response, displayName, fallback string) string {
	return stripHUDModelPrefix(firstNonEmpty(upstream, response, runtime, requested, displayName, fallback))
}

func formatHUDRoutingStrategyLabel(strategy string, isOfficial bool, providerName, rawReason string) string {
	key := strings.ToUpper(strings.TrimSpace(strategy))
	switch key {
	case "FAILOVER_RELAY", "FAILOVER":
		return "故障转移"
	case "RESET_FIRST":
		return "重置优先"
	case "STICKY_SESSION", "STICKY":
		return "粘性会话"
	case "ROUND_ROBIN", "SWRR":
		return "负载均衡"
	case "MODEL_DISPATCH":
		return "模型优先"
	case "DIRECT_BYPASS":
		return ""
	}
	if !isOfficial && (strings.TrimSpace(providerName) != "" || key == "BYOK") {
		return "BYOK"
	}
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(rawReason)), "relay disabled") {
		return "官方直连"
	}
	if isOfficial {
		return "官方直连"
	}
	return "网关转发"
}

func formatHUDDecisionReason(rawReason, target string, isOfficial bool, providerName string, retryCount int, isRelayed bool) string {
	raw := strings.TrimSpace(rawReason)
	t := strings.TrimSpace(target)
	if t == "" {
		t = strings.TrimSpace(providerName)
	}
	var translated string
	switch raw {
	case "Selected by earliest weekly reset priority":
		translated = "按周额度重置时间优先分配给 " + t
	case "Reused sticky session binding",
		"Reused existing sticky session binding",
		"Auxiliary task reused existing sticky session binding",
		"Auxiliary task reused session binding from another family":
		translated = "沿用当前会话绑定账号：" + t
	case "Bound new sticky session to account":
		translated = "已为当前会话绑定账号：" + t
	case "Selected primary host account":
		translated = "优先使用客户端登录账号：" + t
	case "Relay disabled or single account":
		translated = "单账号或未开启轮换，使用 " + t
	case "Relay disabled; keep host account":
		translated = "未开启账号轮换，直连宿主账号：" + t
	case "Primary unavailable; failover relayed to optimal backup account":
		translated = "主账号暂不可用，切至备用账号：" + t
	case "Keep current relay serving account", "Keep current relay serving account after failure":
		translated = "继续使用当前接力备用账号：" + t
	case "Failover relayed to next optimal backup account":
		translated = "请求异常自动重试，切换至下一备用账号：" + t
	case "Restored primary host account after failure":
		translated = "主账号已恢复可用，切回宿主账号：" + t
	case "Auxiliary task selected without occupying a new session binding":
		translated = "辅助轻量请求，免占绑定分配给 " + t
	case "Fallback to first eligible candidate":
		translated = "按候选顺序分配给可用账号：" + t
	case "Last-gasp fallback while all accounts are cooling down or circuit-open",
		"Last-gasp fallback to host account with remaining 5h quota",
		"Last-gasp fallback to backup with largest remaining 5h quota":
		translated = "全部账号冷却中，启用保底账号：" + t
	default:
		switch {
		case strings.HasPrefix(raw, "Inherited parent sticky session binding: "):
			translated = "继承父会话绑定账号：" + t
		case strings.HasPrefix(raw, "Selected by SWRR after failure"):
			translated = "遇到错误重试，按负载均衡分配给 " + t
		case strings.HasPrefix(raw, "Selected by SWRR"):
			translated = "按负载均衡分配给 " + t
		case raw != "":
			translated = raw
		case !isOfficial && strings.TrimSpace(providerName) != "":
			translated = "已由网关转换并路由至服务商 " + strings.TrimSpace(providerName)
		case isRelayed && t != "":
			translated = "已触发账号池接力，由 " + t + " 承接本轮请求"
		case t != "":
			translated = "由账号 " + t + " 承接本轮请求"
		}
	}
	if retryCount > 0 && translated != "" {
		translated = fmt.Sprintf("%s（已重试 %d 次）", translated, retryCount)
	}
	return translated
}

func buildComposerHUDRoutingFromSession(sess *model.ActiveSessionNodeState, quotaBadge, fallbackModel string) *model.ComposerHUDRoutingMetrics {
	if sess == nil {
		return nil
	}
	reqModel := strings.TrimSpace(sess.RequestedModelID)
	runModel := firstNonEmpty(sess.RuntimeModelID, sess.ModelName, fallbackModel)
	upModel := strings.TrimSpace(sess.UpstreamModelID)
	respModel := strings.TrimSpace(sess.ResponseModelID)
	if reqModel == "" {
		reqModel = firstNonEmpty(sess.ModelName, fallbackModel)
	}
	accEmail := strings.TrimSpace(sess.AccountEmail)
	hostEmail := strings.TrimSpace(sess.HostAccountEmail)
	provider := strings.TrimSpace(sess.ProviderName)
	target := firstNonEmpty(accEmail, provider, hostEmail)
	rawReason := strings.TrimSpace(sess.DecisionReason)
	return &model.ComposerHUDRoutingMetrics{
		Strategy:         strings.TrimSpace(sess.RoutingStrategy),
		StrategyLabel:    formatHUDRoutingStrategyLabel(sess.RoutingStrategy, sess.IsOfficial, provider, rawReason),
		IsOfficial:       sess.IsOfficial,
		IsRelayed:        sess.IsRelayed,
		AccountEmail:     accEmail,
		HostAccountEmail: hostEmail,
		ProviderName:     provider,
		QuotaBadge:       strings.TrimSpace(quotaBadge),
		RequestedModelID: reqModel,
		RuntimeModelID:   runModel,
		UpstreamModelID:  upModel,
		ResponseModelID:  respModel,
		DisplayModel:     compactHUDModelLabel(reqModel, runModel, upModel, respModel, "", fallbackModel),
		DecisionReason:   formatHUDDecisionReason(rawReason, target, sess.IsOfficial, provider, 0, sess.IsRelayed),
		DecisionRaw:      rawReason,
		StatusCode:       sess.StatusCode,
	}
}

func buildPassiveModelHUDRouting(modelID string) *model.ComposerHUDRoutingMetrics {
	m := strings.TrimSpace(modelID)
	if m == "" {
		return nil
	}
	return &model.ComposerHUDRoutingMetrics{
		IsOfficial:       true,
		RequestedModelID: m,
		RuntimeModelID:   m,
		DisplayModel:     compactHUDModelLabel(m, m, "", "", "", m),
	}
}

type hudModelIdentityPayload struct {
	RequestedModelID string `json:"requested_model_id"`
	CatalogModelID   string `json:"catalog_model_id"`
	RuntimeModelID   string `json:"runtime_model_id"`
	ProviderModelID  string `json:"provider_model_id"`
	UpstreamModelID  string `json:"upstream_model_id"`
	ResponseModelID  string `json:"response_model_id"`
	DisplayName      string `json:"display_name"`
}

type hudExtraMetaPayload struct {
	ContextBreakdown *model.ContextBreakdown `json:"context_breakdown"`
	RequestedModelID string                  `json:"requested_model_id"`
	UpstreamModelID  string                  `json:"upstream_model_id"`
	ResponseModelID  string                  `json:"response_model_id"`
	RoutingStrategy  string                  `json:"routing_strategy"`
	DecisionReason   string                  `json:"decision_reason"`
}

func parseHUDActivityIdentityAndExtra(r model.ActivityLog) (hudModelIdentityPayload, hudExtraMetaPayload) {
	var idDoc hudModelIdentityPayload
	if r.ModelIdentityJSON != nil {
		_ = json.Unmarshal([]byte(*r.ModelIdentityJSON), &idDoc)
	}
	var extraDoc hudExtraMetaPayload
	if r.ExtraMetadataJSON != nil {
		_ = json.Unmarshal([]byte(*r.ExtraMetadataJSON), &extraDoc)
	}
	return idDoc, extraDoc
}

func (s *StudioService) buildComposerHUDRoutingFromActivity(
	latest model.ActivityLog,
	anchor model.ActivityLog,
	list []model.ActivityLog,
	anchorQuotaBadge string,
) *model.ComposerHUDRoutingMetrics {
	hasRouting := func(log model.ActivityLog) bool {
		return firstNonEmpty(hudStringPtrVal(log.RoutedAccountEmail), hudStringPtrVal(log.ProviderName), hudStringPtrVal(log.RoutingStrategy)) != ""
	}
	routingRow := latest
	if !hasRouting(routingRow) {
		if hasRouting(anchor) {
			routingRow = anchor
		} else {
			for i := range list {
				if hasRouting(list[i]) {
					routingRow = list[i]
					break
				}
			}
		}
	}

	idDoc, extraDoc := parseHUDActivityIdentityAndExtra(routingRow)
	strategy := firstNonEmpty(hudStringPtrVal(routingRow.RoutingStrategy), extraDoc.RoutingStrategy)
	accEmail := strings.TrimSpace(hudStringPtrVal(routingRow.RoutedAccountEmail))
	hostEmail := strings.TrimSpace(hudStringPtrVal(routingRow.HostAccountEmail))
	provider := strings.TrimSpace(hudStringPtrVal(routingRow.ProviderName))
	modelID := hudStringPtrVal(routingRow.ModelID)
	reqModel := firstNonEmpty(idDoc.RequestedModelID, extraDoc.RequestedModelID, modelID)
	runModel := firstNonEmpty(idDoc.RuntimeModelID, idDoc.CatalogModelID, modelID)
	upModel := firstNonEmpty(idDoc.UpstreamModelID, extraDoc.UpstreamModelID, idDoc.ProviderModelID)
	respModel := firstNonEmpty(idDoc.ResponseModelID, extraDoc.ResponseModelID)
	displayModel := compactHUDModelLabel(reqModel, runModel, upModel, respModel, idDoc.DisplayName, modelID)
	rawReason := strings.TrimSpace(extraDoc.DecisionReason)
	target := firstNonEmpty(accEmail, provider, hostEmail)

	quota := anchorQuotaBadge
	if routingRow.ID != anchor.ID || quota == "" {
		quota = s.resolveHUDQuotaBadge(hudStringPtrVal(routingRow.RoutedAccountID), hudStringPtrVal(routingRow.RoutedAccountEmail), routingRow.IsOfficialPassthrough, modelID)
	}

	return &model.ComposerHUDRoutingMetrics{
		Strategy:         strategy,
		StrategyLabel:    formatHUDRoutingStrategyLabel(strategy, routingRow.IsOfficialPassthrough, provider, rawReason),
		IsOfficial:       routingRow.IsOfficialPassthrough,
		IsRelayed:        routingRow.IsRelayed,
		AccountEmail:     accEmail,
		HostAccountEmail: hostEmail,
		ProviderName:     provider,
		QuotaBadge:       strings.TrimSpace(quota),
		RequestedModelID: reqModel,
		RuntimeModelID:   runModel,
		UpstreamModelID:  upModel,
		ResponseModelID:  respModel,
		DisplayModel:     displayModel,
		DecisionReason:   formatHUDDecisionReason(rawReason, target, routingRow.IsOfficialPassthrough, provider, routingRow.RetryCount, routingRow.IsRelayed),
		DecisionRaw:      rawReason,
		RetryCount:       routingRow.RetryCount,
		StatusCode:       routingRow.StatusCode,
	}
}

func (s *StudioService) resolveHUDQuotaBadge(accountID, accountEmail string, isOfficial bool, modelID string) string {
	if !isOfficial {
		if strings.TrimSpace(accountID) != "" {
			return "BYOK"
		}
		return ""
	}
	if s == nil || s.proxyServer == nil {
		return ""
	}
	return s.proxyServer.ResolveQuotaBadgeText(strings.TrimSpace(accountID), strings.TrimSpace(accountEmail), strings.TrimSpace(modelID))
}
