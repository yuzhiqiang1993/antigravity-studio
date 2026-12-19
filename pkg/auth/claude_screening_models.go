package auth

import (
	"slices"
	"sort"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func appendUniqueTrimmed(dst []string, values ...string) []string {
	for _, raw := range values {
		v := strings.TrimSpace(raw)
		if v != "" && !slices.Contains(dst, v) {
			dst = append(dst, v)
		}
	}
	return dst
}

func (s *ClaudeScreeningService) resolveAccountClaudeModels(account model.AccountInfo, requested []ClaudeModelOption) []ClaudeModelOption {
	if s.deps.GetQuotaSnapshot == nil {
		return requested
	}
	snap, ok := s.deps.GetQuotaSnapshot(account.ID)
	if !ok || snap.IsForbidden || snap.IsError || len(snap.Models) == 0 {
		return requested
	}
	allowedByID := make(map[string]model.ModelQuotaInfo)
	var snapshotOptions []ClaudeModelOption
	for _, q := range snap.Models {
		if !isClaudeQuotaModel(s.deps.Identities, q) || isWakeModelDisabled(q.ID, q.Disabled) {
			continue
		}
		opt := buildClaudeOptionFromQuota(q)
		snapshotOptions = append(snapshotOptions, opt)
		for _, c := range opt.CandidateIDs {
			if norm := wakeModelKey(c); norm != "" {
				allowedByID[norm] = q
			}
		}
	}
	if len(snapshotOptions) == 0 {
		return requested
	}
	var matched []ClaudeModelOption
	for _, req := range requested {
		if q, ok := matchQuotaForClaudeOption(req, allowedByID); ok {
			merged := req
			merged.CandidateIDs = appendUniqueTrimmed(appendUniqueTrimmed(nil, q.ID, q.RuntimeModelID), req.CandidateIDs...)
			matched = append(matched, merged)
		}
	}
	if len(matched) > 0 {
		return matched
	}
	// 请求的模型不在该账号快照可用集中（如普通 Pro 无 5.5 但有 4.6）：优先回退账号自身可用基础款。
	sort.SliceStable(snapshotOptions, func(i, j int) bool {
		ri := wakeFallbackModelRank(model.AccountWakeTargetClaude, model.OfficialCatalogModel{CatalogModelID: snapshotOptions[i].ID})
		rj := wakeFallbackModelRank(model.AccountWakeTargetClaude, model.OfficialCatalogModel{CatalogModelID: snapshotOptions[j].ID})
		if ri != rj {
			return ri < rj
		}
		return snapshotOptions[i].ID < snapshotOptions[j].ID
	})
	return snapshotOptions[:1]
}

func matchQuotaForClaudeOption(opt ClaudeModelOption, allowed map[string]model.ModelQuotaInfo) (model.ModelQuotaInfo, bool) {
	if q, ok := allowed[wakeModelKey(opt.ID)]; ok {
		return q, true
	}
	for _, c := range opt.CandidateIDs {
		if q, ok := allowed[wakeModelKey(c)]; ok {
			return q, true
		}
	}
	return model.ModelQuotaInfo{}, false
}

// ExtractClaudeModels 从官方目录模型中提取 Claude 族候选。
func ExtractClaudeModels(models []model.OfficialCatalogModel) []ClaudeModelOption {
	if len(models) == 0 {
		return nil
	}

	var claudeModels []model.OfficialCatalogModel
	for _, m := range models {
		if IsClaudeModel(m) {
			claudeModels = append(claudeModels, m)
		}
	}

	var targets []model.OfficialCatalogModel
	for _, m := range claudeModels {
		if !m.IsDeprecated {
			targets = append(targets, m)
		}
	}
	if len(targets) == 0 {
		targets = claudeModels
	}

	sort.SliceStable(targets, func(i, j int) bool {
		oi, oj := int64(1<<62), int64(1<<62)
		if targets[i].AgentSortOrder != nil {
			oi = *targets[i].AgentSortOrder
		}
		if targets[j].AgentSortOrder != nil {
			oj = *targets[j].AgentSortOrder
		}
		if oi != oj {
			return oi < oj
		}
		return targets[i].CatalogModelID < targets[j].CatalogModelID
	})

	seen := map[string]bool{}
	var out []ClaudeModelOption
	for _, m := range targets {
		if seen[m.CatalogModelID] {
			continue
		}
		seen[m.CatalogModelID] = true

		candidates := appendUniqueTrimmed(nil, m.CatalogModelID, m.RuntimeModelID, m.CanonicalModelID, m.ProviderModelID)
		if len(candidates) == 0 {
			candidates = []string{m.CatalogModelID}
		}

		displayName := m.DisplayName
		if strings.TrimSpace(displayName) == "" {
			displayName = m.CatalogModelID
		}

		out = append(out, ClaudeModelOption{
			ID:           m.CatalogModelID,
			DisplayName:  displayName,
			CandidateIDs: candidates,
		})
	}
	return out
}

// ExtractClaudeModelsWithQuotas 从官方目录与账号快照中合并提取非禁用 Claude 族候选模型。
func ExtractClaudeModelsWithQuotas(identities *store.OfficialIdentityRegistry, models []model.OfficialCatalogModel, quotas map[string]model.AccountQuotaSnapshot) []ClaudeModelOption {
	out := ExtractClaudeModels(models)
	if len(quotas) == 0 {
		return out
	}
	seen := make(map[string]bool, len(out)*2)
	for _, opt := range out {
		seen[wakeModelKey(opt.ID)] = true
		for _, c := range opt.CandidateIDs {
			seen[wakeModelKey(c)] = true
		}
	}
	var extra []ClaudeModelOption
	for _, snap := range quotas {
		if snap.IsForbidden || snap.IsError {
			continue
		}
		for _, q := range snap.Models {
			if !isClaudeQuotaModel(identities, q) || isWakeModelDisabled(q.ID, q.Disabled) {
				continue
			}
			norm := wakeModelKey(q.ID)
			if norm == "" || seen[norm] {
				continue
			}
			seen[norm] = true
			extra = append(extra, buildClaudeOptionFromQuota(q))
		}
	}
	sort.SliceStable(extra, func(i, j int) bool { return extra[i].ID < extra[j].ID })
	return append(out, extra...)
}

func isClaudeQuotaModel(identities *store.OfficialIdentityRegistry, q model.ModelQuotaInfo) bool {
	if q.Family != nil && strings.EqualFold(strings.TrimSpace(*q.Family), "claude") {
		return true
	}
	return isClaudeModelName(identities, q.ID) || (q.RuntimeModelID != "" && isClaudeModelName(identities, q.RuntimeModelID))
}

func buildClaudeOptionFromQuota(q model.ModelQuotaInfo) ClaudeModelOption {
	candidates := appendUniqueTrimmed(nil, q.ID, q.RuntimeModelID)
	display := q.ID
	if strings.TrimSpace(q.DisplayName) != "" {
		display = strings.TrimSpace(q.DisplayName)
	}
	return ClaudeModelOption{ID: q.ID, DisplayName: display, CandidateIDs: candidates}
}

// IsClaudeModel 判定模型是否属于 Claude 族。
func IsClaudeModel(m model.OfficialCatalogModel) bool {
	if containsFold(m.ProviderVendor, "anthropic") || containsFold(m.CatalogAPIProvider, "anthropic") {
		return true
	}
	keywords := []string{"claude", "sonnet", "opus", "haiku"}
	matches := func(v string) bool {
		for _, kw := range keywords {
			if containsFold(v, kw) {
				return true
			}
		}
		return false
	}
	var title string
	if m.Tags != nil {
		title = m.Tags.Title
	}
	return matches(m.CatalogModelID) ||
		matches(m.DisplayName) ||
		matches(m.CanonicalModelID) ||
		matches(m.ProviderModelID) ||
		matches(m.BaseModelID) ||
		matches(m.RuntimeModelID) ||
		matches(title)
}

func containsFold(s, substr string) bool {
	return strings.Contains(strings.ToLower(s), strings.ToLower(substr))
}
