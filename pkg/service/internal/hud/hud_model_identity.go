package hud

import (
	"strings"
	"unicode"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// 官方模型的占位符只有在目录能还原时才可用，未收录的编号不能当成 Gemini。
func officialHUDModelID(identities *store.OfficialIdentityRegistry, candidates ...string) string {
	for _, raw := range candidates {
		if raw == "" {
			continue
		}
		if id := identities.FirstNonInternalModelCandidate(raw); id != "" {
			return id
		}
		if id, ok := identities.LookupPlaceholder(raw); ok {
			return id
		}
	}
	return ""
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
	matchingID := func(id, displayName string) string {
		if strings.EqualFold(cleaned, id) || strings.EqualFold(cleaned, displayName) ||
			hudModelSlug(id) == targetSlug || hudModelSlug(displayName) == targetSlug {
			return strings.TrimSpace(id)
		}
		return ""
	}
	if catalogProbe != nil {
		snapshot, identities := catalogProbe.ReadOnlySnapshot()
		for _, models := range [][]model.OfficialCatalogModel{snapshot.Models, identities} {
			for _, m := range models {
				if id := matchingID(m.CatalogModelID, m.DisplayName); id != "" {
					return id
				}
			}
		}
	}
	if configStore != nil {
		if cfg := configStore.ReadOnlySnapshot(); cfg != nil {
			for _, v := range cfg.ModelRouteVariants {
				if id := matchingID(v.CatalogModelID, v.DisplayName); id != "" {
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
