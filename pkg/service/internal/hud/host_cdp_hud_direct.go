package hud

import (
	"context"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host/account"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func isHUDHostDirect(s *Deps, ctx context.Context, hostType model.HostType, convID string) bool {
	if s == nil {
		return false
	}
	norm := resolveHUDHostType(ctx, s.ActivityStore, hostType, convID)

	if direct, known := s.HUD.observedHostDirect(norm); known {
		return direct
	}
	if norm == "" {
		return false
	}
	for _, observed := range s.HostSup.ObservedSnapshot() {
		if observed.IsRunning && model.NormalizeCoreHostType(observed.Type) == norm {
			return observed.IntegrationState != model.IntegrationManaged
		}
	}
	return false
}

func (h *Coordinator) observedHostDirect(norm model.HostType) (direct, known bool) {
	h.localStepMu.Lock()
	defer h.localStepMu.Unlock()
	if norm != "" {
		state, ok := h.observedHostStates[norm]
		return ok && state != model.IntegrationManaged, ok
	}
	// 无法识别宿主时，所有已观测宿主均未接管才视为直连。
	for _, state := range h.observedHostStates {
		if state == model.IntegrationManaged {
			return false, true
		}
	}
	observed := len(h.observedHostStates) > 0
	return observed, observed
}

func resolveHUDHostType(ctx context.Context, activityStore *store.ActivityStore, hostType model.HostType, convID string) model.HostType {
	if norm := model.NormalizeCoreHostType(hostType); norm != "" {
		return norm
	}
	if activityStore == nil || convID == "" {
		return ""
	}
	list, err := activityStore.ListRecentSessionActivity(ctx, convID)
	if err != nil || len(list) == 0 {
		return ""
	}
	clientSrc := strings.TrimSpace(hudStringPtrVal(list[0].ClientSource))
	if clientSrc == "" {
		return ""
	}
	srcHost, _ := ResolveLocalCandidateHost(clientSrc, "")
	return model.NormalizeCoreHostType(srcHost)
}

func isHUDGatewaySnapshotStale(
	l1Metrics *model.ComposerHUDMetrics,
	dbDetail session.SessionDBHUDDetail,
	dbOK bool,
	hostDirect bool,
) bool {
	if l1Metrics == nil || l1Metrics.Performance == nil || !dbOK || len(dbDetail.Rows) == 0 {
		return false
	}
	l1EndMs := l1Metrics.Performance.Timestamp
	if l1Metrics.Performance.DurationMs != nil && *l1Metrics.Performance.DurationMs > 0 {
		l1EndMs += *l1Metrics.Performance.DurationMs
	}
	minLagMs := int64(8000)
	if hostDirect {
		minLagMs = 1000
	}
	if dbDetail.UpdatedAtMs <= l1EndMs+minLagMs {
		return false
	}

	lastRow := dbDetail.Rows[len(dbDetail.Rows)-1]
	if strings.TrimSpace(lastRow.ModelID) != "" && !hudMatchesGatewayModel(l1Metrics, lastRow.ModelID) {
		return true
	}

	var l1UsedTok int64
	if l1Metrics.Context != nil {
		l1UsedTok = l1Metrics.Context.UsedTokens
	}
	l1OutTok := hudIntPtrVal(l1Metrics.Performance.OutputTokens)
	l1ReasTok := hudIntPtrVal(l1Metrics.Performance.ReasoningTokens)

	// session_db 的 LastContextTokens 包含 OutputText，而 L1 的 UsedTokens 仅含输入与缓存；
	// 优先用 lastRow 纯输入上下文与 L1 对比，避免因包含输出文本而误判同一轮为过期。
	dbInputTok := lastRow.InputTokens + lastRow.CacheWrite + lastRow.CacheRead
	ctxTol := max(int64(64), l1UsedTok/100)
	ctxExactMatch := false
	if l1UsedTok > 0 {
		switch {
		case dbInputTok > 0:
			diff := hudAbsDiff(dbInputTok, l1UsedTok)
			if diff > ctxTol {
				return true
			}
			ctxExactMatch = diff <= 16
		case dbDetail.LastContextTokens > 0:
			diff := min(hudAbsDiff(dbDetail.LastContextTokens, l1UsedTok), hudAbsDiff(dbDetail.LastContextTokens, l1UsedTok+l1OutTok))
			if diff > ctxTol {
				return true
			}
			ctxExactMatch = diff <= 16
		}
	}

	outMatched := false
	if lastRow.OutputTotal > 0 && l1OutTok > 0 {
		outTol := max(int64(8), lastRow.OutputTotal/50)
		if hudAbsDiff(lastRow.OutputTotal, l1OutTok) > outTol &&
			hudAbsDiff(lastRow.OutputTotal, l1OutTok+l1ReasTok) > outTol {
			return true
		}
		outMatched = true
	}
	if ctxExactMatch && outMatched {
		return false
	}

	l1SessTok := l1Metrics.Performance.SessionTotalTokens
	turnTolerance := max(int64(512), l1UsedTok/20)
	return (l1Metrics.Context == nil || !ctxExactMatch) &&
		dbDetail.TotalTokens > l1SessTok+turnTolerance
}

func isPassiveDirectHUDSnapshot(m *model.ComposerHUDMetrics) bool {
	if m == nil || m.SourceKind == "empty" || m.SourceKind == "gateway" {
		return false
	}
	if m.Routing == nil {
		return true
	}
	return m.Routing.IsOfficial &&
		strings.TrimSpace(m.Routing.Strategy) == "" &&
		strings.TrimSpace(m.Routing.AccountEmail) == "" &&
		strings.TrimSpace(m.Routing.ProviderName) == ""
}

func findAccountByEmailReadOnly(accountStore *store.AccountStore, email string) *model.AccountInfo {
	if accountStore == nil || strings.TrimSpace(email) == "" {
		return nil
	}
	for _, acc := range accountStore.AccountsSnapshotReadOnly() {
		if strings.EqualFold(strings.TrimSpace(acc.Profile.Email), email) {
			cp := store.SnapshotAccount(acc)
			return &cp
		}
	}
	return nil
}

func resolveDirectHostHUDAccount(
	s *Deps,
	ctx context.Context,
	hostType model.HostType,
	convID string,
) (string, *model.AccountInfo) {
	if s == nil {
		return "", nil
	}
	norm := resolveHUDHostType(ctx, s.ActivityStore, hostType, convID)
	if norm == "" {
		return "", nil
	}
	key := hostEmailMapKey(norm)

	if s.HostAccountSync != nil {
		emails := s.HostAccountSync.ActiveHostEmails()
		if active := strings.ToLower(strings.TrimSpace(emails[key])); model.IsValidAccountEmail(active) {
			return active, findAccountByEmailReadOnly(s.AccountStore, active)
		}
	}

	seenObserved := false
	hostRunning := false
	for _, observed := range s.HostSup.ObservedSnapshot() {
		if model.NormalizeCoreHostType(observed.Type) != norm {
			continue
		}
		seenObserved = true
		hostRunning = observed.IsRunning
		if observed.IsRunning && observed.ActiveEmail != nil {
			if active := strings.ToLower(strings.TrimSpace(*observed.ActiveEmail)); model.IsValidAccountEmail(active) {
				return active, findAccountByEmailReadOnly(s.AccountStore, active)
			}
		}
		break
	}

	if seenObserved && !hostRunning {
		return "", nil
	}
	if strings.TrimSpace(string(hostType)) == "" {
		return "", nil
	}
	if cand := account.ReadConfiguredHostEmail(ctx, key); model.IsValidAccountEmail(cand) {
		if acc := findAccountByEmailReadOnly(s.AccountStore, cand); acc != nil {
			return strings.ToLower(strings.TrimSpace(acc.Profile.Email)), acc
		}
	}
	return "", nil
}

func hasUsableDirectQuotaToken(acc model.AccountInfo) bool {
	if acc.Status == model.AccountStatusError {
		return false
	}
	if strings.TrimSpace(acc.Tokens.RefreshToken) != "" {
		return true
	}
	access := strings.TrimSpace(acc.Tokens.AccessToken)
	return access != "" && !strings.HasPrefix(access, "host:")
}

func maybeRefreshDirectHostQuota(
	s *Deps,
	convID string,
	out *model.ComposerHUDMetrics,
	acc model.AccountInfo,
) {
	if s == nil || s.AccountStore == nil || !hasUsableDirectQuotaToken(acc) {
		return
	}
	completedTurns := 0
	isStreaming := false
	if out != nil {
		if out.Performance != nil {
			completedTurns = max(out.Performance.SessionRequestCount, out.Performance.SessionStepsCount)
			isStreaming = out.Performance.Status == "streaming"
		}
		if completedTurns == 0 && out.Context != nil {
			completedTurns = out.Context.StepsCount
		}
	}
	_, hasSnap := s.AccountStore.GetQuotaSnapshot(acc.ID)
	shouldRefresh, since := s.HUD.shouldTriggerDirectQuotaRefresh(convID, acc.ID, completedTurns, isStreaming, !hasSnap, time.Now())
	if !shouldRefresh {
		return
	}
	s.HUD.directQuotaMu.Lock()
	hook := s.HUD.directQuotaHook
	s.HUD.directQuotaMu.Unlock()
	if hook != nil {
		hook(acc.ID, since)
		return
	}
	if !s.shouldSkipAutoBackground() {
		s.triggerQuotaRefresh(acc.ID, since)
	}
}

func applyDirectHostHUDOverride(
	s *Deps,
	ctx context.Context,
	hostType model.HostType,
	convID string,
	out *model.ComposerHUDMetrics,
	domModelLabel string,
	domLimit int64,
	lang string,
) {
	if out == nil || out.SourceKind == "empty" {
		return
	}
	wasGateway := out.SourceKind == "gateway"
	domModel := resolveHUDDOMModelID(s.CatalogProbe, s.ConfigStore, domModelLabel)
	curModel := currentHUDMetricsModelID(out)
	effectiveModel := curModel
	if domModel != "" && (curModel == "" || wasGateway || !sameHUDWindowModel(domModel, curModel)) {
		effectiveModel = domModel
	}

	hostEmail, hostAcc := resolveDirectHostHUDAccount(s, ctx, hostType, convID)
	accID := ""
	if hostAcc != nil {
		accID = hostAcc.ID
	}
	quotaBadge := ""
	if hostEmail != "" {
		quotaBadge = localizeHUDQuotaBadge(resolveHUDQuotaBadge(s.ProxyServer, accID, hostEmail, true, effectiveModel), lang)
	}

	out.Routing = buildDirectHostHUDRouting(effectiveModel, hostEmail, quotaBadge, lang)
	localLabel := model.LocalizedText(lang, "本地记录", "Local History")
	if wasGateway {
		out.SourceKind = "session_db"
		out.SourceLabel = localLabel
	}
	if out.Performance != nil {
		out.Performance.QuotaBadge = quotaBadge
		if effectiveModel != "" {
			out.Performance.ModelID = effectiveModel
		}
		if wasGateway {
			out.Performance.SourceKind = "session_db"
			out.Performance.SourceLabel = localLabel
			if out.Performance.Status != "streaming" {
				out.Performance.Status = "ok"
				out.Performance.ErrorHint = ""
			}
		}
	}
	if out.Context != nil {
		if wasGateway {
			out.Context.SourceKind = "session_db"
			out.Context.SourceLabel = localLabel
		}
		if effectiveModel != "" && !sameHUDWindowModel(out.Context.ModelID, effectiveModel) {
			out.Context.ModelID = effectiveModel
			out.Context.LimitTokens, out.Context.PhysicalContextLimit, out.Context.CompressionThreshold, out.Context.LimitKind = resolveHUDContextProfile(s.ConfigStore, s.CatalogProbe, effectiveModel, 0, domLimit)
			out.Context.RemainingTokens, out.Context.UsedPercent = computeHUDContextPercent(out.Context.UsedTokens, out.Context.LimitTokens)
		}
	}
	if hostAcc != nil {
		maybeRefreshDirectHostQuota(s, convID, out, *hostAcc)
	}
}
