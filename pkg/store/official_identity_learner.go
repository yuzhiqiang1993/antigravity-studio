package store

import (
	"database/sql"
	"encoding/json"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// LearnFromCatalogSnapshot 从完整官方目录快照中学习模型身份与上下文窗口。
func (r *OfficialIdentityRegistry) LearnFromCatalogSnapshot(snap model.OfficialCatalogSnapshot) bool {
	if r == nil || len(snap.Models) == 0 {
		return false
	}
	return r.LearnFromCatalogModels(snap.Models)
}

type learnedModelCandidate struct {
	canonical    string
	rawID        string
	displayName  string
	family       string
	contextWin   int64
	isArgon      bool
	isInternal   bool
	disabled     bool
	placeholders []string
	aliases      []string
	variants     []string
	orchVariants []string
}

func recordIdentityTargets(dst map[string]map[string]struct{}, keys []string, canonical string) {
	for _, key := range keys {
		targets := dst[key]
		if targets == nil {
			targets = make(map[string]struct{})
			dst[key] = targets
		}
		targets[canonical] = struct{}{}
	}
}

func applyTargetMapLocked(dst map[string]string, keys []string, canonical string, allowOverwrite, skipSelf bool, conflicts map[string]map[string]struct{}) bool {
	changed := false
	for _, key := range keys {
		if skipSelf && (key == "" || key == canonical) {
			continue
		}
		if allowOverwrite && len(conflicts[key]) > 1 {
			continue
		}
		if !allowOverwrite && len(conflicts[key]) > 0 {
			continue
		}
		prev, exists := dst[key]
		if !exists || (allowOverwrite && prev != canonical) {
			dst[key] = canonical
			changed = true
		}
	}
	return changed
}

func catalogModelCandidate(m model.OfficialCatalogModel) (learnedModelCandidate, bool) {
	isInternal := isCatalogModelInternal(m)
	isDisabled := isCatalogModelDisabled(m)

	rawIDs := collectNonEmptyStrings(
		m.CatalogModelID,
		m.RuntimeModelID,
		m.ProviderModelID,
		m.CanonicalModelID,
		m.BaseModelID,
	)
	var placeholders []string
	var explicitCanonical string
	var nonPlaceholderIDs []string

	for _, raw := range rawIDs {
		cleaned := stripModelWrapperPrefix(raw)
		if cleaned == "" {
			continue
		}
		if ph, ok := normalizePlaceholderKey(cleaned); ok {
			placeholders = appendUniqueString(placeholders, ph)
			continue
		}
		if strings.Contains(cleaned, "/") || strings.HasPrefix(strings.ToLower(cleaned), "byok-") {
			continue
		}
		nonPlaceholderIDs = appendUniqueString(nonPlaceholderIDs, cleaned)
	}

	// Canonical 优先级：CanonicalModelID > BaseModelID > 非内部 CatalogModelID > ProviderModelID > RuntimeModelID
	for _, fieldVal := range []string{m.CanonicalModelID, m.BaseModelID, m.CatalogModelID, m.ProviderModelID, m.RuntimeModelID} {
		cleaned := stripModelWrapperPrefix(fieldVal)
		if cleaned == "" || IsPlaceholderOrEmpty(cleaned) {
			continue
		}
		if strings.Contains(cleaned, "/") || strings.HasPrefix(strings.ToLower(cleaned), "byok-") {
			continue
		}
		explicitCanonical = normalizeLearnedCanonical(cleaned)
		if explicitCanonical != "" {
			break
		}
	}
	if explicitCanonical == "" {
		return learnedModelCandidate{}, false
	}

	isArgon := strings.Contains(strings.ToLower(explicitCanonical), "argon") ||
		strings.Contains(strings.ToLower(m.DisplayName), "argon")
	for _, id := range nonPlaceholderIDs {
		if strings.Contains(strings.ToLower(id), "argon") {
			isArgon = true
			break
		}
	}

	family := strings.ToLower(strings.TrimSpace(m.ProviderVendor))
	if isArgon {
		family = model.QuotaGroupGeminiArgon
	} else if family == "" {
		family = inferFamilyFromCanonical(explicitCanonical)
	}

	ctxWin := extractCatalogContextWindow(m)
	for _, id := range nonPlaceholderIDs {
		if ctxWin > 0 {
			break
		}
		ctxWin = parseContextWindowFromBracketTag(id)
	}

	aliases, argonVars, argonOrchVars := collectArgonVariants(m, explicitCanonical, nonPlaceholderIDs, isArgon, isDisabled, isInternal)

	displayName, _ := sanitizeLearnedDisplayName(strings.Join(nonPlaceholderIDs, ","), explicitCanonical, m.DisplayName)
	return learnedModelCandidate{
		canonical:    explicitCanonical,
		rawID:        strings.Join(nonPlaceholderIDs, ","),
		displayName:  displayName,
		family:       family,
		contextWin:   ctxWin,
		isArgon:      isArgon,
		isInternal:   isInternal,
		disabled:     isDisabled,
		placeholders: placeholders,
		aliases:      aliases,
		variants:     argonVars,
		orchVariants: argonOrchVars,
	}, true
}

func collectArgonVariants(
	m model.OfficialCatalogModel,
	explicitCanonical string,
	nonPlaceholderIDs []string,
	isArgon, isDisabled, isInternal bool,
) (aliases, argonVars, argonOrchVars []string) {
	for _, id := range nonPlaceholderIDs {
		aliases = appendUniqueString(aliases, strings.ToLower(id))
		if !isArgon || isDisabled || isInternal {
			continue
		}
		if isOrchestratorNonWorkerModelID(id) {
			argonOrchVars = appendUniqueString(argonOrchVars, id)
		} else if !IsOrchestratorOrWorkerModelID(id) {
			if !strings.EqualFold(id, explicitCanonical) {
				argonVars = appendUniqueString(argonVars, id)
			} else if catID := stripModelWrapperPrefix(m.CatalogModelID); catID != "" && !IsPlaceholderOrEmpty(m.CatalogModelID) && !IsOrchestratorOrWorkerModelID(catID) {
				argonVars = appendUniqueString(argonVars, catID)
			}
		}
	}
	if isArgon && !isDisabled && !isInternal && len(argonVars) == 0 && len(argonOrchVars) == 0 && len(nonPlaceholderIDs) > 0 {
		if isOrchestratorNonWorkerModelID(nonPlaceholderIDs[0]) {
			argonOrchVars = appendUniqueString(argonOrchVars, nonPlaceholderIDs[0])
		} else if !IsOrchestratorOrWorkerModelID(nonPlaceholderIDs[0]) {
			argonVars = appendUniqueString(argonVars, nonPlaceholderIDs[0])
		}
	}
	return aliases, argonVars, argonOrchVars
}

// LearnFromCatalogModels 从官方目录模型条目切片动态学习占位符、别名、展示名与窗口。
func (r *OfficialIdentityRegistry) LearnFromCatalogModels(models []model.OfficialCatalogModel) bool {
	return r.learnCatalogModels(models, true)
}

func (r *OfficialIdentityRegistry) learnCatalogModels(models []model.OfficialCatalogModel, persist bool) bool {
	if r == nil || len(models) == 0 {
		return false
	}

	candidates := make([]learnedModelCandidate, 0, len(models))
	activePlaceholderTargets := make(map[string]map[string]struct{})
	activeAliasTargets := make(map[string]map[string]struct{})

	for _, m := range models {
		c, ok := catalogModelCandidate(m)
		if !ok {
			continue
		}
		if !c.disabled {
			recordIdentityTargets(activePlaceholderTargets, c.placeholders, c.canonical)
			recordIdentityTargets(activeAliasTargets, c.aliases, c.canonical)
		}
		candidates = append(candidates, c)
	}

	if len(candidates) == 0 {
		return false
	}

	r.mu.Lock()
	changed := false

	// 第一遍：非 disabled/deprecated 观测；第二遍：disabled/deprecated 仅做缺口补全
	for _, passDisabled := range []bool{false, true} {
		for _, c := range candidates {
			if c.disabled != passDisabled {
				continue
			}
			if r.applyCandidateLocked(c, !passDisabled, activePlaceholderTargets, activeAliasTargets) {
				changed = true
			}
		}
	}
	if persist && r.pruneSunsetArgonVariantsLocked(candidates) {
		changed = true
	}

	committed := r.commitLocked(changed)
	r.mu.Unlock()

	if committed && persist {
		r.persistSnapshot()
	}
	return committed
}

func (r *OfficialIdentityRegistry) applyCandidateLocked(
	c learnedModelCandidate,
	allowOverwrite bool,
	conflictPlaceholders map[string]map[string]struct{},
	conflictAliases map[string]map[string]struct{},
) bool {
	changed := false
	if applyTargetMapLocked(r.placeholders, c.placeholders, c.canonical, allowOverwrite, false, conflictPlaceholders) {
		changed = true
	}
	if applyTargetMapLocked(r.aliases, c.aliases, c.canonical, allowOverwrite, true, conflictAliases) {
		changed = true
	}

	// 记录 canonical 自身存在（即便无额外别名，也代表其是官方已收录模型）
	if _, exists := r.aliases[c.canonical]; !exists {
		r.aliases[c.canonical] = c.canonical
		changed = true
	}

	if c.isInternal {
		if _, exists := r.internalIdentifiers[c.canonical]; !exists {
			r.internalIdentifiers[c.canonical] = struct{}{}
			changed = true
		}
		for _, ak := range c.aliases {
			if _, exists := r.internalIdentifiers[ak]; !exists {
				r.internalIdentifiers[ak] = struct{}{}
				changed = true
			}
		}
	}

	if c.displayName != "" {
		prev, exists := r.canonicalDisplayNames[c.canonical]
		if !exists || (allowOverwrite && prev != c.displayName) {
			r.canonicalDisplayNames[c.canonical] = c.displayName
			changed = true
		}
	}

	if c.family != "" {
		prev, exists := r.modelFamilies[c.canonical]
		if !exists || (allowOverwrite && prev != c.family) {
			r.modelFamilies[c.canonical] = c.family
			changed = true
		}
	}

	if c.contextWin > 0 {
		if prev := r.modelContextWindows[c.canonical]; prev <= 0 || (allowOverwrite && prev != c.contextWin) {
			r.modelContextWindows[c.canonical] = c.contextWin
			changed = true
		}
		for _, ak := range c.aliases {
			if prev := r.modelContextWindows[ak]; prev <= 0 || (allowOverwrite && prev != c.contextWin) {
				r.modelContextWindows[ak] = c.contextWin
				changed = true
			}
		}
	}

	for _, variant := range c.variants {
		if variant == "" || IsPlaceholderOrEmpty(variant) || isQuotaSummaryBucketID(variant) || IsOrchestratorOrWorkerModelID(variant) {
			continue
		}
		if _, exists := r.argonVariants[variant]; !exists {
			r.argonVariants[variant] = struct{}{}
			changed = true
		}
	}
	for _, orch := range c.orchVariants {
		if orch == "" || IsPlaceholderOrEmpty(orch) || isQuotaSummaryBucketID(orch) || !isOrchestratorNonWorkerModelID(orch) {
			continue
		}
		if _, exists := r.argonOrchestratorVariants[orch]; !exists {
			r.argonOrchestratorVariants[orch] = struct{}{}
			changed = true
		}
	}

	return changed
}

// LearnFromQuotaSnapshot 从全账号配额快照动态学习占位符映射与 Argon 分组变体。
func (r *OfficialIdentityRegistry) LearnFromQuotaSnapshot(snap model.AccountQuotaSnapshot) bool {
	if r == nil {
		return false
	}

	var modelsToLearn []model.OfficialCatalogModel
	var directArgonVars []string
	var directArgonOrchVars []string
	var directArgonPlaceholders []string

	appendQuotaInfo := func(m model.ModelQuotaInfo, groupFamily string, groupIsArgon bool) {
		id := stripModelWrapperPrefix(m.ID)
		rt := stripModelWrapperPrefix(m.RuntimeModelID)
		if isQuotaSummaryBucketID(id) || isQuotaSummaryBucketID(rt) {
			return
		}
		fam := groupFamily
		if m.Family != nil && strings.TrimSpace(*m.Family) != "" {
			fam = strings.TrimSpace(*m.Family)
		}
		isArgon := groupIsArgon || m.HasArgonIdentity()
		if isArgon {
			fam = model.QuotaGroupGeminiArgon
			for _, candidate := range []string{id, rt} {
				if candidate == "" || IsPlaceholderOrEmpty(candidate) || isQuotaSummaryBucketID(candidate) || m.Disabled {
					continue
				}
				if isOrchestratorNonWorkerModelID(candidate) {
					directArgonOrchVars = appendUniqueString(directArgonOrchVars, candidate)
				} else if !IsOrchestratorOrWorkerModelID(candidate) {
					directArgonVars = appendUniqueString(directArgonVars, candidate)
				}
			}
			if ph, ok := normalizePlaceholderKey(id); ok {
				directArgonPlaceholders = appendUniqueString(directArgonPlaceholders, ph)
			}
			if ph, ok := normalizePlaceholderKey(rt); ok {
				directArgonPlaceholders = appendUniqueString(directArgonPlaceholders, ph)
			}
		}

		// 至少需有一侧非占位 ID 才能构建身份映射（绝不用 displayName 逆推 canonical）
		hasNonPlaceholder := (id != "" && !IsPlaceholderOrEmpty(id)) || (rt != "" && !IsPlaceholderOrEmpty(rt))
		if !hasNonPlaceholder {
			return
		}
		modelsToLearn = append(modelsToLearn, model.OfficialCatalogModel{
			CatalogModelID: id,
			RuntimeModelID: rt,
			DisplayName:    m.DisplayName,
			ProviderVendor: fam,
			IsDeprecated:   m.Disabled,
		})
	}

	for _, m := range snap.Models {
		appendQuotaInfo(m, "", false)
	}
	for _, g := range snap.Groups {
		gText := strings.ToLower(g.ID + " " + g.Family + " " + g.Label + " " + g.DisplayName)
		gIsArgon := !g.IsMisclassifiedSharedGeminiGroup(nil) &&
			(strings.EqualFold(strings.TrimSpace(g.ID), model.QuotaGroupGeminiArgon) || strings.Contains(gText, "argon"))
		gFamily := strings.TrimSpace(g.Family)
		if gIsArgon {
			gFamily = model.QuotaGroupGeminiArgon
		} else if g.IsMisclassifiedSharedGeminiGroup(nil) && strings.EqualFold(gFamily, model.QuotaGroupGeminiArgon) {
			gFamily = "gemini"
		}
		for _, b := range g.Buckets {
			appendQuotaInfo(b, gFamily, gIsArgon)
		}
	}

	changed := len(modelsToLearn) > 0 && r.learnCatalogModels(modelsToLearn, false)
	if r.commitDirectArgonObservations(directArgonVars, directArgonOrchVars, directArgonPlaceholders) {
		changed = true
	}

	if changed {
		r.persistSnapshot()
	}
	return changed
}

func (r *OfficialIdentityRegistry) commitDirectArgonObservations(
	directArgonVars, directArgonOrchVars, directArgonPlaceholders []string,
) bool {
	if len(directArgonVars) == 0 && len(directArgonOrchVars) == 0 && len(directArgonPlaceholders) == 0 {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	extraChanged := false
	for _, v := range directArgonVars {
		if _, exists := r.argonVariants[v]; !exists {
			r.argonVariants[v] = struct{}{}
			extraChanged = true
		}
	}
	for _, orch := range directArgonOrchVars {
		if _, exists := r.argonOrchestratorVariants[orch]; !exists {
			r.argonOrchestratorVariants[orch] = struct{}{}
			extraChanged = true
		}
	}
	for _, ph := range directArgonPlaceholders {
		if canon, ok := r.placeholders[ph]; ok && canon != "" && r.modelFamilies[canon] != model.QuotaGroupGeminiArgon {
			r.modelFamilies[canon] = model.QuotaGroupGeminiArgon
			extraChanged = true
		}
	}
	return r.commitLocked(extraChanged)
}

func historyModelCandidate(rawModelID, rawJSON string) (learnedModelCandidate, bool) {
	type historyDoc struct {
		RequestedModelID     string `json:"requestedModelId"`
		RequestedModelIDSnk  string `json:"requested_model_id"`
		UpstreamModelID      string `json:"upstreamModelId"`
		UpstreamModelIDSnk   string `json:"upstream_model_id"`
		RuntimeModelID       string `json:"runtimeModelId"`
		RuntimeModelIDSnk    string `json:"runtime_model_id"`
		CatalogModelID       string `json:"catalogModelId"`
		CatalogModelIDSnk    string `json:"catalog_model_id"`
		ResponseModelID      string `json:"responseModelId"`
		ResponseModelIDSnk   string `json:"response_model_id"`
		CanonicalModelID     string `json:"canonicalModelId"`
		CanonicalModelIDSnk  string `json:"canonical_model_id"`
		DisplayName          string `json:"displayName"`
		DisplayNameSnk       string `json:"display_name"`
		IdentityUncertain    bool   `json:"identityUncertain"`
		IdentityUncertainSnk bool   `json:"identity_uncertain"`
	}

	var doc historyDoc
	if err := json.Unmarshal([]byte(rawJSON), &doc); err != nil {
		return learnedModelCandidate{}, false
	}
	if doc.IdentityUncertain || doc.IdentityUncertainSnk {
		return learnedModelCandidate{}, false
	}

	// 确定规范身份只采信高置信度非占位非内部字段（canonical_model_id > upstream_model_id > response_model_id）
	canonicalSource := ""
	for _, cand := range []string{
		doc.CanonicalModelIDSnk, doc.CanonicalModelID,
		doc.UpstreamModelIDSnk, doc.UpstreamModelID,
		doc.CatalogModelIDSnk, doc.CatalogModelID,
		doc.ResponseModelIDSnk, doc.ResponseModelID,
	} {
		cleaned := stripModelWrapperPrefix(cand)
		if cleaned == "" || isPlaceholderOrInternal(cleaned) {
			continue
		}
		if strings.Contains(cleaned, "/") {
			continue
		}
		if IsTruncatedResponseModelID(cleaned) {
			continue
		}
		normalized := normalizeLearnedCanonical(cleaned)
		if normalized != "" && !isPlaceholderOrInternal(normalized) {
			canonicalSource = normalized
			break
		}
	}
	if canonicalSource == "" {
		return learnedModelCandidate{}, false
	}

	var placeholders []string
	for _, cand := range []string{
		rawModelID,
		doc.RequestedModelIDSnk, doc.RequestedModelID,
		doc.RuntimeModelIDSnk, doc.RuntimeModelID,
		doc.CatalogModelIDSnk, doc.CatalogModelID,
	} {
		if ph, ok := normalizePlaceholderKey(cand); ok {
			placeholders = appendUniqueString(placeholders, ph)
		}
	}
	if len(placeholders) == 0 {
		return learnedModelCandidate{}, false
	}

	rawDisp := firstNonEmptyTrimmed(doc.DisplayNameSnk, doc.DisplayName)
	cleanDisp, _ := sanitizeLearnedDisplayName(rawModelID, canonicalSource, rawDisp)
	fam := inferFamilyFromCanonical(canonicalSource)
	if fam != model.QuotaGroupGeminiArgon && strings.Contains(strings.ToLower(cleanDisp), "argon") {
		fam = model.QuotaGroupGeminiArgon
	}
	isArgon := fam == model.QuotaGroupGeminiArgon
	return learnedModelCandidate{
		canonical:    canonicalSource,
		displayName:  cleanDisp,
		family:       fam,
		isArgon:      isArgon,
		disabled:     true, // 仅填补空缺，绝不覆写活跃目录
		placeholders: placeholders,
	}, true
}

// LearnFromActivityHistory 从 SQLite activity_logs 历史确定记录中自愈恢复已记录的模型身份映射。
//
// 仅在缺失条目时做低优先级补充（绝不覆盖当前活跃线上目录），且要求 is_official_passthrough = 1、
// 非 uncertain、非内部前缀的确定 canonical/upstream 身份。
func (r *OfficialIdentityRegistry) LearnFromActivityHistory(db *sql.DB) bool {
	if r == nil || db == nil {
		return false
	}
	rows, err := db.Query(`
		SELECT DISTINCT coalesce(model_id, ''), model_identity_json
		FROM (
			SELECT model_id, model_identity_json
			FROM activity_logs
			WHERE model_identity_json IS NOT NULL
			  AND model_identity_json != ''
			  AND is_official_passthrough = 1
			ORDER BY timestamp DESC
			LIMIT 5000
		)`)
	if err != nil {
		return false
	}
	defer rows.Close()

	var candidates []learnedModelCandidate
	for rows.Next() {
		var rawModelID, rawJSON string
		if err := rows.Scan(&rawModelID, &rawJSON); err != nil {
			continue
		}
		if c, ok := historyModelCandidate(rawModelID, rawJSON); ok {
			candidates = append(candidates, c)
		}
	}

	if len(candidates) == 0 {
		return false
	}

	r.mu.Lock()
	changed := false
	emptyTargets := map[string]map[string]struct{}{}
	for _, c := range candidates {
		if r.applyCandidateLocked(c, false, emptyTargets, emptyTargets) {
			changed = true
		}
	}
	committed := r.commitLocked(changed)
	r.mu.Unlock()

	if committed {
		r.persistSnapshot()
	}
	return committed
}
