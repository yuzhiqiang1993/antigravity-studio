package hud

import (
	"context"
	"strings"
	"time"
	"unicode"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host/account"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func isHUDHostDirect(s *Deps, ctx context.Context, hostType model.HostType, convID string) bool {
	if s == nil {
		return false
	}
	norm := normalizeObservedHostType(hostType)
	if norm == "" && convID != "" {
		if clientSrc := latestHUDActivityClientSource(s.ActivityStore, ctx, convID); clientSrc != "" {
			srcHost, _ := ResolveLocalCandidateHost(clientSrc, "")
			norm = normalizeObservedHostType(model.HostType(srcHost))
		}
	}

	s.HUD.localStepMu.Lock()
	if norm != "" {
		if state, known := s.HUD.observedHostStates[norm]; known {
			s.HUD.localStepMu.Unlock()
			return state != model.IntegrationManaged
		}
	} else if len(s.HUD.observedHostStates) > 0 {
		anyManaged := false
		for _, state := range s.HUD.observedHostStates {
			if state == model.IntegrationManaged {
				anyManaged = true
				break
			}
		}
		s.HUD.localStepMu.Unlock()
		return !anyManaged
	}
	s.HUD.localStepMu.Unlock()

	if norm != "" {
		for _, observed := range s.HostSup.ObservedSnapshot() {
			if observed.IsRunning && normalizeObservedHostType(observed.Type) == norm {
				return observed.IntegrationState != model.IntegrationManaged
			}
		}
	}
	return false
}

func latestHUDActivityClientSource(activityStore *store.ActivityStore, ctx context.Context, convID string) string {
	if activityStore == nil || convID == "" {
		return ""
	}
	list, err := activityStore.ListRecentSessionActivity(ctx, convID)
	if err != nil || len(list) == 0 {
		return ""
	}
	return strings.TrimSpace(hudStringPtrVal(list[0].ClientSource))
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

func hudModelSlug(raw string) string {
	s := StripModelPrefix(model.StripContextWindowSuffix(raw))
	if s == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(len(s))
	lastDash := true
	for _, r := range strings.ToLower(s) {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '.' || r == '/':
			b.WriteRune(r)
			lastDash = false
		case r == '-' || r == '_' || unicode.IsSpace(r) || r == '(' || r == ')' || r == '[' || r == ']':
			if !lastDash {
				b.WriteByte('-')
				lastDash = true
			}
		}
	}
	slug := strings.Trim(b.String(), "-")
	if strings.HasSuffix(slug, "-extra-high") {
		slug = strings.TrimSuffix(slug, "-extra-high") + "-xhigh"
	} else if strings.HasSuffix(slug, "-x-high") {
		slug = strings.TrimSuffix(slug, "-x-high") + "-xhigh"
	}
	return slug
}

func hudModelsMatch(a, b string) bool {
	sa, sb := hudModelSlug(a), hudModelSlug(b)
	return sa != "" && sb != "" && sa == sb
}

// 容量后缀属于工作窗口的身份，不能像展示名称那样忽略。
func sameHUDWindowModel(a, b string) bool {
	if strings.Contains(a, "[") || strings.Contains(b, "[") {
		return strings.EqualFold(StripModelPrefix(a), StripModelPrefix(b))
	}
	return hudModelsMatch(a, b)
}

func hudModelWindowSuffix(raw string) string {
	norm := strings.ToLower(strings.TrimSpace(raw))
	start := strings.IndexByte(norm, '[')
	end := strings.LastIndexByte(norm, ']')
	if start >= 0 && end > start {
		return norm[start : end+1]
	}
	return ""
}

func compactHUDModelIDs(values ...string) []string {
	out := make([]string, 0, len(values))
	seen := make(map[string]struct{}, len(values))
	for _, raw := range values {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		key := strings.ToLower(trimmed)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, trimmed)
	}
	return out
}

func hudMetricsModelIDs(m *model.ComposerHUDMetrics) []string {
	if m == nil {
		return nil
	}
	var raw []string
	if m.Context != nil {
		raw = append(raw, m.Context.ModelID)
	}
	if m.Performance != nil {
		raw = append(raw, m.Performance.ModelID)
	}
	if r := m.Routing; r != nil {
		raw = append(raw, r.RequestedModelID, r.RuntimeModelID, r.UpstreamModelID, r.ResponseModelID)
	}
	return compactHUDModelIDs(raw...)
}

func hudInFlightModelIDs(sess *model.ActiveSessionNodeState, fallbackModelID string) []string {
	var raw []string
	if sess != nil {
		raw = append(raw,
			sess.RuntimeModelID,
			sess.UpstreamModelID,
			sess.ResponseModelID,
			sess.RequestedModelID,
			sess.ModelName,
		)
	}
	raw = append(raw, fallbackModelID)
	return compactHUDModelIDs(raw...)
}

func sameHUDWindowModelSet(a, b []string) bool {
	if len(a) == 0 || len(b) == 0 {
		return false
	}
	firstSuffix := func(list []string) string {
		for _, item := range list {
			if s := hudModelWindowSuffix(item); s != "" {
				return s
			}
		}
		return ""
	}
	if sa, sb := firstSuffix(a), firstSuffix(b); (sa != "" || sb != "") && sa != sb {
		return false
	}
	for _, x := range a {
		for _, y := range b {
			if sameHUDWindowModel(x, y) {
				return true
			}
		}
	}
	return false
}

func hudMatchesGatewayModel(l1 *model.ComposerHUDMetrics, candidate string) bool {
	candSlug := hudModelSlug(candidate)
	if l1 == nil || candSlug == "" {
		return false
	}
	check := func(val string) bool {
		return val != "" && hudModelSlug(val) == candSlug
	}
	if l1.Context != nil && check(l1.Context.ModelID) {
		return true
	}
	if l1.Performance != nil && check(l1.Performance.ModelID) {
		return true
	}
	if r := l1.Routing; r != nil {
		return check(r.RequestedModelID) || check(r.RuntimeModelID) ||
			check(r.UpstreamModelID) || check(r.ResponseModelID) || check(r.DisplayModel)
	}
	return false
}

func cleanHUDDOMModelTriggerLabel(raw string) string {
	trimmed := strings.Map(func(r rune) rune {
		switch r {
		case '▾', '▴', '⌄', '⌃', '∨', '∧', '▼', '▲', '›', '‹':
			return ' '
		default:
			return r
		}
	}, raw)
	cleaned := strings.Join(strings.Fields(trimmed), " ")
	for {
		lower := strings.ToLower(cleaned)
		if strings.HasPrefix(lower, "orchestrator ") {
			cleaned = strings.TrimSpace(cleaned[len("orchestrator "):])
			continue
		}
		break
	}
	if cleaned == "" || len(cleaned) > 80 {
		return ""
	}
	switch strings.ToLower(cleaned) {
	case "model", "select model", "choose model", "选择模型", "切换模型":
		return ""
	}
	return cleaned
}

func resolveHUDDOMModelID(catalogProbe *catalog.Probe, configStore *store.ConfigStore, rawLabel string) string {
	cleaned := cleanHUDDOMModelTriggerLabel(rawLabel)
	if cleaned == "" {
		return ""
	}
	targetSlug := hudModelSlug(cleaned)
	if targetSlug == "" {
		return ""
	}
	if catalogProbe != nil {
		for _, models := range [][]model.OfficialCatalogModel{catalogProbe.Models(), catalogProbe.IdentityModels()} {
			for _, m := range models {
				if strings.EqualFold(cleaned, m.CatalogModelID) || strings.EqualFold(cleaned, m.DisplayName) ||
					hudModelSlug(m.CatalogModelID) == targetSlug || hudModelSlug(m.DisplayName) == targetSlug {
					if id := strings.TrimSpace(m.CatalogModelID); id != "" {
						return id
					}
				}
			}
		}
	}
	if configStore != nil {
		if cfg := configStore.ReadOnlySnapshot(); cfg != nil {
			for _, v := range cfg.ModelRouteVariants {
				if strings.EqualFold(cleaned, v.CatalogModelID) || strings.EqualFold(cleaned, v.DisplayName) ||
					hudModelSlug(v.CatalogModelID) == targetSlug || hudModelSlug(v.DisplayName) == targetSlug {
					if id := strings.TrimSpace(v.CatalogModelID); id != "" {
						return id
					}
				}
			}
		}
	}
	hasAlpha := false
	for _, r := range targetSlug {
		if r >= 'a' && r <= 'z' {
			hasAlpha = true
			break
		}
	}
	if !hasAlpha || len(targetSlug) < 3 {
		return ""
	}
	return targetSlug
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
	norm := normalizeObservedHostType(hostType)
	if norm == "" && convID != "" {
		if clientSrc := latestHUDActivityClientSource(s.ActivityStore, ctx, convID); clientSrc != "" {
			srcHost, _ := ResolveLocalCandidateHost(clientSrc, "")
			norm = normalizeObservedHostType(model.HostType(srcHost))
		}
	}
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
		if normalizeObservedHostType(observed.Type) != norm {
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

func currentHUDMetricsModelID(out *model.ComposerHUDMetrics) string {
	if out == nil {
		return ""
	}
	var routeModel, ctxModel, perfModel string
	if out.Routing != nil {
		routeModel = model.FirstNonEmptyTrimmed(out.Routing.RequestedModelID, out.Routing.RuntimeModelID)
	}
	if out.Context != nil {
		ctxModel = strings.TrimSpace(out.Context.ModelID)
	}
	if out.Performance != nil {
		perfModel = strings.TrimSpace(out.Performance.ModelID)
	}
	return model.FirstNonEmptyTrimmed(routeModel, ctxModel, perfModel)
}
