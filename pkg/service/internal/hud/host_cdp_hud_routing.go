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
	key := strings.ToUpper(strings.TrimSpace(strategy))
	switch key {
	case "FAILOVER_RELAY", "FAILOVER":
		return model.SelectionStrategyLabel(model.StrategyFailoverRelay, lang)
	case "RESET_FIRST":
		return model.SelectionStrategyLabel(model.StrategyResetFirst, lang)
	case "STICKY_SESSION", "STICKY":
		return model.SelectionStrategyLabel(model.StrategyStickySession, lang)
	case "ROUND_ROBIN", "SWRR":
		return model.SelectionStrategyLabel(model.StrategyRoundRobin, lang)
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
		return msgOfficialDirect.Text(lang)
	}
	return msgGatewayRelay.Text(lang)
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

func hudDecisionMessage(code model.SelectionReasonCode) (model.LocalizedMessage, string) {
	switch code {
	case model.ReasonResetFirstEarliestWeekly:
		return msgReasonWeeklyReset, "routeWeeklyReset"
	case model.ReasonStickyReusedBinding,
		model.ReasonAuxiliaryReusedSameFamily,
		model.ReasonAuxiliaryReusedOtherFamily:
		return msgReasonReuseBinding, "routeSessionBinding"
	case model.ReasonStickyBoundNew:
		return msgReasonBindAccount, "routeNewBinding"
	case model.ReasonStickyTempModelPermission,
		model.ReasonTempBackupModelPermission:
		return msgReasonTemporaryAccount, "routeModelScope"
	case model.ReasonSelectedPrimaryHost:
		return msgReasonPrimaryHost, "routeHostAccount"
	case model.ReasonRelayDisabledKeepHost:
		return msgReasonRelayDisabled, "routeRelayOff"
	case model.ReasonPoolDisabledUseHost:
		return msgReasonPoolDisabled, "routeSchedulingOff"
	case model.ReasonSingleAccountAdmitted,
		model.ReasonSingleAccountKeepAdmitted:
		return msgReasonSingleAccount, "routeSingleAccount"
	case model.ReasonPrimaryUnavailableFailover:
		return msgReasonFailover, "routeFailover"
	case model.ReasonKeepCurrentRelayServing,
		model.ReasonKeepRelayServingAfterFailure:
		return msgReasonKeepBackup, "routeKeepBackup"
	case model.ReasonFailoverNextBackup,
		model.ReasonFailoverNextBackupKeepMapping:
		return msgReasonNextBackup, "routeRetryBackup"
	case model.ReasonRestoredPrimaryAfterFailure:
		return msgReasonPrimaryRestored, "routePrimaryRestored"
	case model.ReasonAuxiliaryWithoutBinding:
		return msgReasonAuxiliary, "routeUnbound"
	case model.ReasonStickyInheritedParent:
		return msgReasonInheritBinding, "routeParentBinding"
	case model.ReasonSWRRSelected:
		return msgReasonRoundRobin, "routeLoadBalanced"
	case model.ReasonSWRRSelectedAfterFailure:
		return msgReasonRoundRobinRetry, "routeRetryBalanced"
	case model.ReasonLastGaspHost,
		model.ReasonLastGaspBackup:
		return msgReasonLastGasp, "routeCooldown"
	case model.ReasonCircuitBreakerSoftBypass:
		return msgReasonSoftBypass, "routeRecoveryProbe"
	default:
		return nil, ""
	}
}

// FormatDecisionReason 同时返回悬停说明和 HUD 短标签键，避免从翻译结果反推策略或账号。
func FormatDecisionReason(reasonCode, rawReason, target string, isOfficial bool, providerName string, retryCount int, isRelayed bool, lang string) (string, string) {
	code := strings.TrimSpace(reasonCode)
	raw := strings.TrimSpace(rawReason)
	if code == "" && raw != "" {
		code = legacyReasonCodeFromRaw(raw)
	}
	providerName = strings.TrimSpace(providerName)
	target = model.FirstNonEmptyTrimmed(target, providerName)
	msg, key := hudDecisionMessage(code)
	if msg == nil && raw == "Fallback to first eligible candidate" {
		msg, key = msgReasonEligibleCandidate, "routeCandidate"
	}
	var translated string
	switch {
	case msg != nil:
		translated = fmt.Sprintf(msg.Text(lang), target)
		if target == "" {
			translated = strings.TrimSuffix(translated, ": ")
		}
	case raw == "Relay disabled or single account":
		key = "routeSingleAccount"
		if target == "" {
			translated = msgReasonSingleOrRelayOffNoTarget.Text(lang)
		} else {
			translated = fmt.Sprintf(msgReasonSingleOrRelayOff.Text(lang), target)
		}
	case raw != "":
		translated = raw
	case !isOfficial && providerName != "":
		key = "routeProvider"
		translated = fmt.Sprintf(msgReasonProvider.Text(lang), providerName)
	case isRelayed && target != "":
		key = "routePoolRelay"
		translated = fmt.Sprintf(msgReasonPoolRelay.Text(lang), target)
	case target != "":
		key = "routeHandledBy"
		translated = fmt.Sprintf(msgReasonHandledBy.Text(lang), target)
	}
	if retryCount > 0 && translated != "" {
		translated = fmt.Sprintf(msgReasonRetried.Text(lang, retryCount), translated, retryCount)
	}
	return translated, key
}

func BuildRoutingFromSession(identities *store.OfficialIdentityRegistry, sess *model.ActiveSessionNodeState, quotaBadge, lang string) *model.ComposerHUDRoutingMetrics {
	if sess == nil {
		return nil
	}
	reqModel := strings.TrimSpace(sess.RequestedModelID)
	runModel := strings.TrimSpace(sess.RuntimeModelID)
	upModel := strings.TrimSpace(sess.UpstreamModelID)
	respModel := strings.TrimSpace(sess.ResponseModelID)
	// 本地步骤的名称可能来自配置，仅用于展示，不能补写执行编号。
	if !model.IsLocalExecutionActionKind(sess.ActionKind) {
		reqModel = model.FirstNonEmptyTrimmed(reqModel, sess.ModelName)
		runModel = model.FirstNonEmptyTrimmed(runModel, sess.ModelName)
	}
	accEmail := strings.TrimSpace(sess.AccountEmail)
	hostEmail := strings.TrimSpace(sess.HostAccountEmail)
	provider := strings.TrimSpace(sess.ProviderName)
	target := model.FirstNonEmptyTrimmed(accEmail, provider, hostEmail)
	var displayName string
	if sess.IsOfficial {
		displayName = officialHUDModelID(identities, reqModel, runModel)
	} else {
		displayName = identities.FirstNonInternalModelCandidate(sess.ModelName, reqModel, runModel)
	}
	reasonCode := strings.TrimSpace(sess.DecisionReasonCode)
	rawReason := strings.TrimSpace(sess.DecisionReason)
	decision, key := FormatDecisionReason(reasonCode, rawReason, target, sess.IsOfficial, provider, 0, sess.IsRelayed, lang)
	return &model.ComposerHUDRoutingMetrics{
		Strategy:          strings.TrimSpace(sess.RoutingStrategy),
		StrategyLabel:     FormatRoutingStrategyLabel(sess.RoutingStrategy, sess.IsOfficial, provider, reasonCode, rawReason, lang),
		IsOfficial:        sess.IsOfficial,
		IsRelayed:         sess.IsRelayed,
		AccountEmail:      accEmail,
		HostAccountEmail:  hostEmail,
		ProviderName:      provider,
		QuotaBadge:        localizeHUDQuotaBadge(quotaBadge, lang),
		RequestedModelID:  reqModel,
		RuntimeModelID:    runModel,
		UpstreamModelID:   upModel,
		ResponseModelID:   respModel,
		DisplayModel:      displayName,
		DecisionReason:    decision,
		DecisionReasonKey: key,
		DecisionRaw:       rawReason,
		StatusCode:        sess.StatusCode,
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
	// 网关和旧会话用“周 ”标记周额度，保留原始百分比。
	if rest, ok := strings.CutPrefix(trimmed, "周 "); ok {
		return fmt.Sprintf(msgWeeklyBadge.Text(lang), rest)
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
	return parseHUDIdentityAndExtra(model.StringOrEmpty(r.ModelIdentityJSON), model.StringOrEmpty(r.ExtraMetadataJSON))
}

func parseHUDIdentityAndExtra(identityJSON, extraJSON string) (hudModelIdentityPayload, hudExtraMetaPayload) {
	var idDoc hudModelIdentityPayload
	if identityJSON != "" {
		_ = json.Unmarshal([]byte(identityJSON), &idDoc)
	}
	var extraDoc hudExtraMetaPayload
	if extraJSON != "" {
		_ = json.Unmarshal([]byte(extraJSON), &extraDoc)
	}
	// 旧记录把模型编号放在附加信息里，只补同一条记录缺失的对应字段。
	idDoc.RequestedModelID = model.FirstNonEmptyTrimmed(idDoc.RequestedModelID, extraDoc.RequestedModelID)
	idDoc.RuntimeModelID = strings.TrimSpace(idDoc.RuntimeModelID)
	idDoc.UpstreamModelID = model.FirstNonEmptyTrimmed(idDoc.UpstreamModelID, extraDoc.UpstreamModelID)
	idDoc.ResponseModelID = model.FirstNonEmptyTrimmed(idDoc.ResponseModelID, extraDoc.ResponseModelID)
	return idDoc, extraDoc
}

// 只有本轮没记名称时才查目录或配置。服务商返回的型号不能用来推断调用模型。
func (id *hudModelIdentityPayload) calledModelName(s *Deps, modelID string, official bool) string {
	name := s.Identities.FirstNonInternalModelCandidate(id.DetailedDisplayName, id.DisplayName)
	if name == "" && !official {
		name = lookupBYOKVariantDisplayName(s.ConfigStore.ReadOnlySnapshot(), id.RuntimeModelID, id.CatalogModelID, id.RequestedModelID, modelID)
	}
	if name == "" {
		if official {
			name = officialHUDModelID(s.Identities, id.RequestedModelID, modelID, id.RuntimeModelID, id.CatalogModelID)
		} else {
			name = s.Identities.FirstNonInternalModelCandidate(id.RequestedModelID, modelID, id.RuntimeModelID, id.CatalogModelID)
		}
	}
	if profile := id.ReasoningProfile; name != "" && profile != nil && profile.Level != nil {
		return model.FormatActivityModelLabel(name, *profile.Level)
	}
	return name
}

func activityHUDModels(s *Deps, modelID string, official bool, idDoc *hudModelIdentityPayload) model.ComposerHUDRoutingMetrics {
	return model.ComposerHUDRoutingMetrics{
		RequestedModelID: model.FirstNonEmptyTrimmed(idDoc.RequestedModelID, modelID),
		RuntimeModelID:   model.FirstNonEmptyTrimmed(idDoc.RuntimeModelID, idDoc.CatalogModelID, modelID),
		UpstreamModelID:  idDoc.UpstreamModelID,
		ResponseModelID:  idDoc.ResponseModelID,
		DisplayModel:     idDoc.calledModelName(s, modelID, official),
	}
}

func buildComposerHUDRoutingFromActivity(
	s *Deps,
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

	idDoc, extraDoc := parseHUDActivityIdentityAndExtra(latest)
	if routingRow.ID != latest.ID {
		_, extraDoc = parseHUDActivityIdentityAndExtra(routingRow)
	}
	strategy := model.FirstNonEmptyTrimmed(model.StringOrEmpty(routingRow.RoutingStrategy), extraDoc.RoutingStrategy)
	accEmail := strings.TrimSpace(model.StringOrEmpty(routingRow.RoutedAccountEmail))
	hostEmail := strings.TrimSpace(model.StringOrEmpty(routingRow.HostAccountEmail))
	provider := strings.TrimSpace(model.StringOrEmpty(routingRow.ProviderName))
	modelID := model.StringOrEmpty(latest.ModelID)
	route := activityHUDModels(s, modelID, latest.IsOfficialPassthrough, &idDoc)
	reasonCode := strings.TrimSpace(extraDoc.DecisionReasonCode)
	rawReason := strings.TrimSpace(extraDoc.DecisionReason)
	target := model.FirstNonEmptyTrimmed(accEmail, provider, hostEmail)

	quota := anchorQuotaBadge
	if routingRow.ID != anchor.ID || quota == "" {
		quota = activityHUDQuotaBadge(s.Identities, s.ProxyServer, routingRow)
	}

	decision, key := FormatDecisionReason(reasonCode, rawReason, target, routingRow.IsOfficialPassthrough, provider, routingRow.RetryCount, routingRow.IsRelayed, lang)
	return &model.ComposerHUDRoutingMetrics{
		Strategy:          strategy,
		StrategyLabel:     FormatRoutingStrategyLabel(strategy, routingRow.IsOfficialPassthrough, provider, reasonCode, rawReason, lang),
		IsOfficial:        routingRow.IsOfficialPassthrough,
		IsRelayed:         routingRow.IsRelayed,
		AccountEmail:      accEmail,
		HostAccountEmail:  hostEmail,
		ProviderName:      provider,
		QuotaBadge:        localizeHUDQuotaBadge(quota, lang),
		RequestedModelID:  route.RequestedModelID,
		RuntimeModelID:    route.RuntimeModelID,
		UpstreamModelID:   route.UpstreamModelID,
		ResponseModelID:   route.ResponseModelID,
		DisplayModel:      route.DisplayModel,
		DecisionReason:    decision,
		DecisionReasonKey: key,
		DecisionRaw:       rawReason,
		RetryCount:        routingRow.RetryCount,
		StatusCode:        routingRow.StatusCode,
	}
}

func activityHUDQuotaBadge(identities *store.OfficialIdentityRegistry, proxyServer *proxy.Server, row model.ActivityLog) string {
	id := model.StringOrEmpty(row.ModelID)
	if row.IsOfficialPassthrough && store.IsPlaceholderOrEmpty(id) {
		doc, _ := parseHUDActivityIdentityAndExtra(row)
		id = officialHUDModelID(identities, doc.UpstreamModelID, doc.RuntimeModelID, id, doc.RequestedModelID, doc.ResponseModelID)
	}
	return resolveHUDQuotaBadge(proxyServer, model.StringOrEmpty(row.RoutedAccountID), model.StringOrEmpty(row.RoutedAccountEmail), row.IsOfficialPassthrough, id)
}

func resolveHUDQuotaBadge(proxyServer *proxy.Server, accountID, accountEmail string, isOfficial bool, modelID string) string {
	if !isOfficial {
		if strings.TrimSpace(accountID) != "" {
			return "BYOK"
		}
		return ""
	}
	if proxyServer == nil || strings.TrimSpace(modelID) == "" {
		return ""
	}
	return proxyServer.ResolveQuotaBadgeText(strings.TrimSpace(accountID), strings.TrimSpace(accountEmail), strings.TrimSpace(modelID))
}
