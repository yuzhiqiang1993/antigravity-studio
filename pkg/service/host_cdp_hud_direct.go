package service

import (
	"context"
	"strings"
	"unicode"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
)

func (s *StudioService) isHUDHostDirect(ctx context.Context, hostType model.HostType, convID string) bool {
	if s == nil {
		return false
	}
	norm := normalizeObservedHostType(hostType)
	if norm == "" && convID != "" {
		if clientSrc := s.latestHUDActivityClientSource(ctx, convID); clientSrc != "" {
			srcHost, _ := resolveLocalCandidateHost(clientSrc, "")
			norm = normalizeObservedHostType(model.HostType(srcHost))
		}
	}

	s.hud.localStepMu.Lock()
	if norm != "" {
		if state, known := s.hud.observedHostStates[norm]; known {
			s.hud.localStepMu.Unlock()
			return state != model.IntegrationManaged
		}
	} else if len(s.hud.observedHostStates) > 0 {
		anyManaged := false
		for _, state := range s.hud.observedHostStates {
			if state == model.IntegrationManaged {
				anyManaged = true
				break
			}
		}
		s.hud.localStepMu.Unlock()
		return !anyManaged
	}
	s.hud.localStepMu.Unlock()

	if norm != "" {
		for _, observed := range s.observedHostsSnapshot() {
			if observed.IsRunning && normalizeObservedHostType(observed.Type) == norm {
				return observed.IntegrationState != model.IntegrationManaged
			}
		}
	}
	return false
}

func (s *StudioService) latestHUDActivityClientSource(ctx context.Context, convID string) string {
	if s == nil || s.activityStore == nil || convID == "" {
		return ""
	}
	list, err := s.activityStore.ListRecentSessionActivity(ctx, convID)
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
	if l1UsedTok > 0 && dbDetail.LastContextTokens > 0 &&
		hudAbsDiff(dbDetail.LastContextTokens, l1UsedTok) > max(int64(64), l1UsedTok/100) {
		return true
	}

	l1OutTok := hudIntPtrVal(l1Metrics.Performance.OutputTokens)
	l1ReasTok := hudIntPtrVal(l1Metrics.Performance.ReasoningTokens)
	if lastRow.OutputTotal > 0 && l1OutTok > 0 {
		outTol := max(int64(8), lastRow.OutputTotal/50)
		if hudAbsDiff(lastRow.OutputTotal, l1OutTok) > outTol &&
			hudAbsDiff(lastRow.OutputTotal, l1OutTok+l1ReasTok) > outTol {
			return true
		}
	}

	l1SessTok := l1Metrics.Performance.SessionTotalTokens
	turnTolerance := max(int64(512), l1UsedTok/20)
	return (l1Metrics.Context == nil || dbDetail.LastContextTokens != l1UsedTok) &&
		dbDetail.TotalTokens > l1SessTok+turnTolerance
}

func hudModelSlug(raw string) string {
	s := stripHUDModelPrefix(model.StripContextWindowSuffix(raw))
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
	return strings.Trim(b.String(), "-")
}

func hudModelsMatch(a, b string) bool {
	sa, sb := hudModelSlug(a), hudModelSlug(b)
	return sa != "" && sb != "" && sa == sb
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

func (s *StudioService) resolveHUDDOMModelID(rawLabel string) string {
	cleaned := cleanHUDDOMModelTriggerLabel(rawLabel)
	if cleaned == "" {
		return ""
	}
	targetSlug := hudModelSlug(cleaned)
	if targetSlug == "" {
		return ""
	}
	if s != nil && s.catalogProbe != nil {
		for _, models := range [][]model.OfficialCatalogModel{s.catalogProbe.Models(), s.catalogProbe.IdentityModels()} {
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
	if s != nil && s.configStore != nil {
		cfg := s.configStore.Get()
		for _, v := range cfg.ModelRouteVariants {
			if strings.EqualFold(cleaned, v.CatalogModelID) || strings.EqualFold(cleaned, v.DisplayName) ||
				hudModelSlug(v.CatalogModelID) == targetSlug || hudModelSlug(v.DisplayName) == targetSlug {
				if id := strings.TrimSpace(v.CatalogModelID); id != "" {
					return id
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

func (s *StudioService) applyDirectHostHUDOverride(
	out *model.ComposerHUDMetrics,
	domModelLabel string,
	domLimit int64,
	lang string,
) {
	if out == nil || out.SourceKind == "empty" {
		return
	}
	wasGateway := out.SourceKind == "gateway"
	domModel := s.resolveHUDDOMModelID(domModelLabel)
	curModel := currentHUDMetricsModelID(out)
	effectiveModel := curModel
	if domModel != "" && (curModel == "" || wasGateway || !hudModelsMatch(domModel, curModel)) {
		effectiveModel = domModel
	}

	out.Routing = buildPassiveModelHUDRouting(effectiveModel)
	localLabel := hudLocalizedText(lang, "本地记录", "Local History")
	if wasGateway {
		out.SourceKind = "session_db"
		out.SourceLabel = localLabel
	}
	if out.Performance != nil {
		out.Performance.QuotaBadge = ""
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
		if effectiveModel != "" && (!hudModelsMatch(out.Context.ModelID, effectiveModel) || (wasGateway && domLimit > 0 && out.Context.LimitTokens != domLimit)) {
			out.Context.ModelID = effectiveModel
			limitTokens, physicalLimit, compThreshold, limitKind := s.resolveHUDContextProfile(effectiveModel, 0, domLimit)
			if limitTokens > 0 {
				out.Context.LimitTokens = limitTokens
				out.Context.PhysicalContextLimit = physicalLimit
				out.Context.CompressionThreshold = compThreshold
				out.Context.LimitKind = limitKind
				out.Context.RemainingTokens, out.Context.UsedPercent = computeHUDContextPercent(out.Context.UsedTokens, limitTokens)
			}
		}
	}
}

func currentHUDMetricsModelID(out *model.ComposerHUDMetrics) string {
	if out == nil {
		return ""
	}
	var routeModel, ctxModel, perfModel string
	if out.Routing != nil {
		routeModel = firstNonEmpty(out.Routing.DisplayModel, out.Routing.RequestedModelID, out.Routing.RuntimeModelID, out.Routing.ResponseModelID)
	}
	if out.Context != nil {
		ctxModel = strings.TrimSpace(out.Context.ModelID)
	}
	if out.Performance != nil {
		perfModel = strings.TrimSpace(out.Performance.ModelID)
	}
	return firstNonEmpty(routeModel, ctxModel, perfModel)
}
