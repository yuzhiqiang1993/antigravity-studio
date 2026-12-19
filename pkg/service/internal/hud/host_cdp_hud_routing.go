package hud

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func StripModelPrefix(raw string) string {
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

func CompactModelLabel(identities *store.OfficialIdentityRegistry, requested, runtime, upstream, response, displayName, fallback string) string {
	for _, raw := range []string{displayName, upstream, response, runtime, requested, fallback} {
		if name := identities.FirstNonInternalModelCandidate(StripModelPrefix(raw)); name != "" {
			return name
		}
	}
	return ""
}

func FormatRoutingStrategyLabel(strategy string, isOfficial bool, providerName, reasonCode, rawReason, lang string) string {
	isEn := model.IsEnglishLanguage(lang)
	key := strings.ToUpper(strings.TrimSpace(strategy))
	switch key {
	case "FAILOVER_RELAY", "FAILOVER":
		if isEn {
			return "Failover"
		}
		return "故障转移"
	case "RESET_FIRST":
		if isEn {
			return "Reset First"
		}
		return "重置优先"
	case "STICKY_SESSION", "STICKY":
		if isEn {
			return "Sticky Session"
		}
		return "粘性会话"
	case "ROUND_ROBIN", "SWRR":
		if isEn {
			return "Round Robin"
		}
		return "负载均衡"
	case "DIRECT_BYPASS":
		return ""
	}
	if !isOfficial && (strings.TrimSpace(providerName) != "" || key == "BYOK") {
		return "BYOK"
	}
	if strings.TrimSpace(reasonCode) == model.ReasonRelayDisabledKeepHost ||
		strings.TrimSpace(reasonCode) == model.ReasonPoolDisabledUseHost ||
		strings.HasPrefix(strings.ToLower(strings.TrimSpace(rawReason)), "relay disabled") ||
		isOfficial {
		if isEn {
			return "Official Direct"
		}
		return "官方直连"
	}
	if isEn {
		return "Gateway Relay"
	}
	return "网关转发"
}

func appendHUDReasonTarget(prefix, target string) string {
	if target == "" {
		return prefix
	}
	return prefix + ": " + target
}

func legacyReasonCodeFromRaw(raw string) model.SelectionReasonCode {
	switch raw {
	case "Selected by earliest weekly reset priority":
		return model.ReasonResetFirstEarliestWeekly
	case "Reused sticky session binding", "Reused existing sticky session binding":
		return model.ReasonStickyReusedBinding
	case "Auxiliary task reused existing sticky session binding":
		return model.ReasonAuxiliaryReusedSameFamily
	case "Auxiliary task reused session binding from another family":
		return model.ReasonAuxiliaryReusedOtherFamily
	case "Bound new sticky session to account":
		return model.ReasonStickyBoundNew
	case "Temporary account for model-scoped permission; sticky binding preserved":
		return model.ReasonStickyTempModelPermission
	case "Selected primary host account":
		return model.ReasonSelectedPrimaryHost
	case "Relay disabled; keep host account":
		return model.ReasonRelayDisabledKeepHost
	case "Account scheduling disabled; use current host account":
		return model.ReasonPoolDisabledUseHost
	case "Single account; scheduling admission enforced":
		return model.ReasonSingleAccountAdmitted
	case "Single account; keep admitted host account":
		return model.ReasonSingleAccountKeepAdmitted
	case "Primary unavailable; failover relayed to optimal backup account":
		return model.ReasonPrimaryUnavailableFailover
	case "Keep current relay serving account":
		return model.ReasonKeepCurrentRelayServing
	case "Keep current relay serving account after failure":
		return model.ReasonKeepRelayServingAfterFailure
	case "Temporary backup for model-scoped permission; serving mapping preserved":
		return model.ReasonTempBackupModelPermission
	case "Failover relayed to next optimal backup account":
		return model.ReasonFailoverNextBackup
	case "Failover relayed to next optimal backup account; serving mapping preserved":
		return model.ReasonFailoverNextBackupKeepMapping
	case "Restored primary host account after failure":
		return model.ReasonRestoredPrimaryAfterFailure
	case "Auxiliary task selected without occupying a new session binding":
		return model.ReasonAuxiliaryWithoutBinding
	case "Last-gasp fallback while all accounts are cooling down or circuit-open",
		"Last-gasp fallback to backup with largest remaining 5h quota":
		return model.ReasonLastGaspBackup
	case "Last-gasp fallback to host account with remaining 5h quota":
		return model.ReasonLastGaspHost
	case "Circuit breaker soft-bypass; best-effort upstream attempt":
		return model.ReasonCircuitBreakerSoftBypass
	default:
		switch {
		case strings.HasPrefix(raw, "Inherited parent sticky session binding: "):
			return model.ReasonStickyInheritedParent
		case strings.HasPrefix(raw, "Selected by SWRR after failure"):
			return model.ReasonSWRRSelectedAfterFailure
		case strings.HasPrefix(raw, "Selected by SWRR"):
			return model.ReasonSWRRSelected
		default:
			return ""
		}
	}
}

func FormatDecisionReason(reasonCode, rawReason, target string, isOfficial bool, providerName string, retryCount int, isRelayed bool, lang string) string {
	code := strings.TrimSpace(reasonCode)
	raw := strings.TrimSpace(rawReason)
	if code == "" && raw != "" {
		code = legacyReasonCodeFromRaw(raw)
	}
	t := strings.TrimSpace(target)
	if t == "" {
		t = strings.TrimSpace(providerName)
	}
	if model.IsEnglishLanguage(lang) {
		return englishHUDDecisionReason(code, raw, t, isOfficial, providerName, retryCount, isRelayed)
	}

	var translated string
	switch code {
	case model.ReasonResetFirstEarliestWeekly:
		translated = "按周额度重置时间优先分配给 " + t
	case model.ReasonStickyReusedBinding,
		model.ReasonAuxiliaryReusedSameFamily,
		model.ReasonAuxiliaryReusedOtherFamily:
		translated = "沿用当前会话绑定账号：" + t
	case model.ReasonStickyBoundNew:
		translated = "已为当前会话绑定账号：" + t
	case model.ReasonStickyTempModelPermission,
		model.ReasonTempBackupModelPermission:
		translated = "当前模型权限临时切号（保留原绑定）：" + t
	case model.ReasonSelectedPrimaryHost:
		translated = "优先使用客户端登录账号：" + t
	case model.ReasonRelayDisabledKeepHost:
		translated = "未开启账号轮换，直连宿主账号：" + t
	case model.ReasonPoolDisabledUseHost:
		translated = "账号调度已关闭，使用宿主账号：" + t
	case model.ReasonSingleAccountAdmitted,
		model.ReasonSingleAccountKeepAdmitted:
		translated = "单账号准入通过，使用账号：" + t
	case model.ReasonPrimaryUnavailableFailover:
		translated = "主账号暂不可用，切至备用账号：" + t
	case model.ReasonKeepCurrentRelayServing,
		model.ReasonKeepRelayServingAfterFailure:
		translated = "继续使用当前接力备用账号：" + t
	case model.ReasonFailoverNextBackup,
		model.ReasonFailoverNextBackupKeepMapping:
		translated = "请求异常自动重试，切换至下一备用账号：" + t
	case model.ReasonRestoredPrimaryAfterFailure:
		translated = "主账号已恢复可用，切回宿主账号：" + t
	case model.ReasonAuxiliaryWithoutBinding:
		translated = "辅助轻量请求，免占绑定分配给 " + t
	case model.ReasonStickyInheritedParent:
		translated = "继承父会话绑定账号：" + t
	case model.ReasonSWRRSelected:
		translated = "按负载均衡分配给 " + t
	case model.ReasonSWRRSelectedAfterFailure:
		translated = "遇到错误重试，按负载均衡分配给 " + t
	case model.ReasonLastGaspHost,
		model.ReasonLastGaspBackup:
		translated = "全部账号冷却中，启用保底账号：" + t
	case model.ReasonCircuitBreakerSoftBypass:
		translated = "断路器软放行试探：" + t
	default:
		switch {
		case raw == "Relay disabled or single account":
			translated = "单账号或未开启轮换，使用 " + t
		case raw == "Fallback to first eligible candidate":
			translated = "按候选顺序分配给可用账号：" + t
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

func englishHUDDecisionReason(code model.SelectionReasonCode, raw, t string, isOfficial bool, providerName string, retryCount int, isRelayed bool) string {
	var translated string
	switch code {
	case model.ReasonResetFirstEarliestWeekly:
		translated = appendHUDReasonTarget("Prioritized by earliest weekly reset", t)
	case model.ReasonStickyReusedBinding,
		model.ReasonAuxiliaryReusedSameFamily,
		model.ReasonAuxiliaryReusedOtherFamily:
		translated = appendHUDReasonTarget("Reused session account", t)
	case model.ReasonStickyBoundNew:
		translated = appendHUDReasonTarget("Bound session account", t)
	case model.ReasonStickyTempModelPermission,
		model.ReasonTempBackupModelPermission:
		translated = appendHUDReasonTarget("Temporary model-scoped account (binding preserved)", t)
	case model.ReasonSelectedPrimaryHost:
		translated = appendHUDReasonTarget("Preferred client account", t)
	case model.ReasonRelayDisabledKeepHost:
		translated = appendHUDReasonTarget("Relay off, using host account", t)
	case model.ReasonPoolDisabledUseHost:
		translated = appendHUDReasonTarget("Scheduling off, using host account", t)
	case model.ReasonSingleAccountAdmitted,
		model.ReasonSingleAccountKeepAdmitted:
		translated = appendHUDReasonTarget("Single account admitted", t)
	case model.ReasonPrimaryUnavailableFailover:
		translated = appendHUDReasonTarget("Primary unavailable, failed over to", t)
	case model.ReasonKeepCurrentRelayServing,
		model.ReasonKeepRelayServingAfterFailure:
		translated = appendHUDReasonTarget("Keeping backup relay account", t)
	case model.ReasonFailoverNextBackup,
		model.ReasonFailoverNextBackupKeepMapping:
		translated = appendHUDReasonTarget("Retrying on next backup account", t)
	case model.ReasonRestoredPrimaryAfterFailure:
		translated = appendHUDReasonTarget("Primary restored, switched back to", t)
	case model.ReasonAuxiliaryWithoutBinding:
		translated = appendHUDReasonTarget("Auxiliary task routed without binding", t)
	case model.ReasonStickyInheritedParent:
		translated = appendHUDReasonTarget("Inherited parent session account", t)
	case model.ReasonSWRRSelected:
		translated = appendHUDReasonTarget("Routed via round robin", t)
	case model.ReasonSWRRSelectedAfterFailure:
		translated = appendHUDReasonTarget("Retried via round robin", t)
	case model.ReasonLastGaspHost,
		model.ReasonLastGaspBackup:
		translated = appendHUDReasonTarget("All accounts cooling down, fallback", t)
	case model.ReasonCircuitBreakerSoftBypass:
		translated = appendHUDReasonTarget("Circuit breaker soft-bypass attempt", t)
	default:
		switch {
		case raw == "Relay disabled or single account":
			if t != "" {
				translated = "Single account or relay off, using " + t
			} else {
				translated = "Single account or relay off"
			}
		case raw == "Fallback to first eligible candidate":
			translated = appendHUDReasonTarget("Fallback to eligible candidate", t)
		case raw != "":
			translated = raw
		case !isOfficial && strings.TrimSpace(providerName) != "":
			translated = "Converted and routed via provider " + strings.TrimSpace(providerName)
		case isRelayed && t != "":
			translated = "Account pool relay active via " + t
		case t != "":
			translated = "Handled by account " + t
		}
	}
	if retryCount > 0 && translated != "" {
		unit := "times"
		if retryCount == 1 {
			unit = "time"
		}
		translated = fmt.Sprintf("%s (retried %d %s)", translated, retryCount, unit)
	}
	return translated
}

func BuildRoutingFromSession(identities *store.OfficialIdentityRegistry, sess *model.ActiveSessionNodeState, quotaBadge, lang string) *model.ComposerHUDRoutingMetrics {
	if sess == nil {
		return nil
	}
	reqModel := strings.TrimSpace(sess.RequestedModelID)
	runModel := model.FirstNonEmptyTrimmed(sess.RuntimeModelID, sess.ModelName)
	upModel := strings.TrimSpace(sess.UpstreamModelID)
	respModel := strings.TrimSpace(sess.ResponseModelID)
	if reqModel == "" {
		reqModel = strings.TrimSpace(sess.ModelName)
	}
	accEmail := strings.TrimSpace(sess.AccountEmail)
	hostEmail := strings.TrimSpace(sess.HostAccountEmail)
	provider := strings.TrimSpace(sess.ProviderName)
	target := model.FirstNonEmptyTrimmed(accEmail, provider, hostEmail)
	displayName := ""
	if !sess.IsOfficial {
		displayName = sess.ModelName
	}
	reasonCode := strings.TrimSpace(sess.DecisionReasonCode)
	rawReason := strings.TrimSpace(sess.DecisionReason)
	return &model.ComposerHUDRoutingMetrics{
		Strategy:         strings.TrimSpace(sess.RoutingStrategy),
		StrategyLabel:    FormatRoutingStrategyLabel(sess.RoutingStrategy, sess.IsOfficial, provider, reasonCode, rawReason, lang),
		IsOfficial:       sess.IsOfficial,
		IsRelayed:        sess.IsRelayed,
		AccountEmail:     accEmail,
		HostAccountEmail: hostEmail,
		ProviderName:     provider,
		QuotaBadge:       localizeHUDQuotaBadge(quotaBadge, lang),
		RequestedModelID: reqModel,
		RuntimeModelID:   runModel,
		UpstreamModelID:  upModel,
		ResponseModelID:  respModel,
		DisplayModel:     identities.FirstNonInternalModelCandidate(displayName, reqModel, runModel),
		DecisionReason:   FormatDecisionReason(reasonCode, rawReason, target, sess.IsOfficial, provider, 0, sess.IsRelayed, lang),
		DecisionRaw:      rawReason,
		StatusCode:       sess.StatusCode,
	}
}

func buildPassiveModelHUDRouting(identities *store.OfficialIdentityRegistry, modelID string) *model.ComposerHUDRoutingMetrics {
	m := strings.TrimSpace(modelID)
	if m == "" {
		return nil
	}
	return &model.ComposerHUDRoutingMetrics{
		IsOfficial:       true,
		RequestedModelID: m,
		RuntimeModelID:   m,
		DisplayModel:     CompactModelLabel(identities, m, m, "", "", "", m),
	}
}

func buildDirectHostHUDRouting(identities *store.OfficialIdentityRegistry, modelID, hostEmail, quotaBadge, lang string) *model.ComposerHUDRoutingMetrics {
	m := strings.TrimSpace(modelID)
	email := strings.TrimSpace(hostEmail)
	quota := localizeHUDQuotaBadge(quotaBadge, lang)
	if m == "" && email == "" && quota == "" {
		return nil
	}
	var displayModel string
	if m != "" {
		displayModel = CompactModelLabel(identities, m, m, "", "", "", m)
	}
	return &model.ComposerHUDRoutingMetrics{
		IsOfficial:       true,
		IsRelayed:        false,
		AccountEmail:     email,
		HostAccountEmail: email,
		QuotaBadge:       quota,
		RequestedModelID: m,
		RuntimeModelID:   m,
		DisplayModel:     displayModel,
	}
}

func localizeHUDQuotaBadge(badge, lang string) string {
	trimmed := strings.TrimSpace(badge)
	if trimmed == "" || !model.IsEnglishLanguage(lang) {
		return trimmed
	}
	if rest, ok := strings.CutPrefix(trimmed, "周 "); ok {
		return "Wk " + rest
	}
	return trimmed
}

type hudModelIdentityPayload struct {
	RequestedModelID    string                          `json:"requested_model_id"`
	CatalogModelID      string                          `json:"catalog_model_id"`
	RuntimeModelID      string                          `json:"runtime_model_id"`
	ProviderModelID     string                          `json:"provider_model_id"`
	UpstreamModelID     string                          `json:"upstream_model_id"`
	ResponseModelID     string                          `json:"response_model_id"`
	DisplayName         string                          `json:"display_name"`
	DetailedDisplayName string                          `json:"detailed_display_name"`
	ReasoningProfile    *model.ActivityReasoningProfile `json:"reasoning_profile"`
}

type hudExtraMetaPayload struct {
	ContextBreakdown   *model.ContextBreakdown   `json:"context_breakdown"`
	RequestedModelID   string                    `json:"requested_model_id"`
	UpstreamModelID    string                    `json:"upstream_model_id"`
	ResponseModelID    string                    `json:"response_model_id"`
	RoutingStrategy    string                    `json:"routing_strategy"`
	DecisionReasonCode model.SelectionReasonCode `json:"decision_reason_code"`
	DecisionReason     string                    `json:"decision_reason"`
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

func activityHUDModels(identities *store.OfficialIdentityRegistry, modelID string, idDoc hudModelIdentityPayload, evidence hudExtraMetaPayload) model.ComposerHUDRoutingMetrics {
	reqModel := model.FirstNonEmptyTrimmed(idDoc.RequestedModelID, evidence.RequestedModelID, modelID)
	runModel := model.FirstNonEmptyTrimmed(idDoc.RuntimeModelID, idDoc.CatalogModelID, modelID)
	upModel := model.FirstNonEmptyTrimmed(idDoc.UpstreamModelID, evidence.UpstreamModelID)
	respModel := model.FirstNonEmptyTrimmed(idDoc.ResponseModelID, evidence.ResponseModelID)
	displayModel := identities.FirstNonInternalModelCandidate(idDoc.DetailedDisplayName, idDoc.DisplayName, reqModel, runModel, modelID)
	if profile := idDoc.ReasoningProfile; displayModel != "" && profile != nil && profile.Level != nil {
		displayModel = model.FormatActivityModelLabel(displayModel, *profile.Level)
	}
	return model.ComposerHUDRoutingMetrics{
		RequestedModelID: reqModel,
		RuntimeModelID:   runModel,
		UpstreamModelID:  upModel,
		ResponseModelID:  respModel,
		DisplayModel:     displayModel,
	}
}

func buildComposerHUDRoutingFromActivity(
	identities *store.OfficialIdentityRegistry,
	proxyServer *proxy.Server,
	latest model.ActivityLog,
	anchor model.ActivityLog,
	list []model.ActivityLog,
	anchorQuotaBadge string,
	lang string,
) *model.ComposerHUDRoutingMetrics {
	hasRouting := func(log model.ActivityLog) bool {
		return model.FirstNonEmptyTrimmed(model.StringOrEmpty(log.RoutedAccountEmail), model.StringOrEmpty(log.ProviderName), model.StringOrEmpty(log.RoutingStrategy)) != ""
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

	idDoc, evidence := parseHUDActivityIdentityAndExtra(latest)
	extraDoc := evidence
	if routingRow.ID != latest.ID {
		_, extraDoc = parseHUDActivityIdentityAndExtra(routingRow)
	}
	strategy := model.FirstNonEmptyTrimmed(model.StringOrEmpty(routingRow.RoutingStrategy), extraDoc.RoutingStrategy)
	accEmail := strings.TrimSpace(model.StringOrEmpty(routingRow.RoutedAccountEmail))
	hostEmail := strings.TrimSpace(model.StringOrEmpty(routingRow.HostAccountEmail))
	provider := strings.TrimSpace(model.StringOrEmpty(routingRow.ProviderName))
	modelID := model.StringOrEmpty(latest.ModelID)
	route := activityHUDModels(identities, modelID, idDoc, evidence)
	reasonCode := strings.TrimSpace(extraDoc.DecisionReasonCode)
	rawReason := strings.TrimSpace(extraDoc.DecisionReason)
	target := model.FirstNonEmptyTrimmed(accEmail, provider, hostEmail)

	quota := anchorQuotaBadge
	if routingRow.ID != anchor.ID || quota == "" {
		quota = resolveHUDQuotaBadge(proxyServer, model.StringOrEmpty(routingRow.RoutedAccountID), model.StringOrEmpty(routingRow.RoutedAccountEmail), routingRow.IsOfficialPassthrough, model.StringOrEmpty(routingRow.ModelID))
	}

	return &model.ComposerHUDRoutingMetrics{
		Strategy:         strategy,
		StrategyLabel:    FormatRoutingStrategyLabel(strategy, routingRow.IsOfficialPassthrough, provider, reasonCode, rawReason, lang),
		IsOfficial:       routingRow.IsOfficialPassthrough,
		IsRelayed:        routingRow.IsRelayed,
		AccountEmail:     accEmail,
		HostAccountEmail: hostEmail,
		ProviderName:     provider,
		QuotaBadge:       localizeHUDQuotaBadge(quota, lang),
		RequestedModelID: route.RequestedModelID,
		RuntimeModelID:   route.RuntimeModelID,
		UpstreamModelID:  route.UpstreamModelID,
		ResponseModelID:  route.ResponseModelID,
		DisplayModel:     route.DisplayModel,
		DecisionReason:   FormatDecisionReason(reasonCode, rawReason, target, routingRow.IsOfficialPassthrough, provider, routingRow.RetryCount, routingRow.IsRelayed, lang),
		DecisionRaw:      rawReason,
		RetryCount:       routingRow.RetryCount,
		StatusCode:       routingRow.StatusCode,
	}
}

func resolveHUDQuotaBadge(proxyServer *proxy.Server, accountID, accountEmail string, isOfficial bool, modelID string) string {
	if !isOfficial {
		if strings.TrimSpace(accountID) != "" {
			return "BYOK"
		}
		return ""
	}
	if proxyServer == nil {
		return ""
	}
	return proxyServer.ResolveQuotaBadgeText(strings.TrimSpace(accountID), strings.TrimSpace(accountEmail), strings.TrimSpace(modelID))
}
