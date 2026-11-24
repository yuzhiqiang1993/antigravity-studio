package auth

import (
	"fmt"
	"sort"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func parseWakeTargets(targets []model.AccountWakeTarget) (map[model.AccountWakeTarget]bool, error) {
	targetMap := make(map[model.AccountWakeTarget]bool, len(targets))
	for _, target := range targets {
		switch target {
		case model.AccountWakeTargetGemini, model.AccountWakeTargetArgon, model.AccountWakeTargetClaude:
			targetMap[target] = true
		}
	}
	if len(targetMap) == 0 {
		return nil, fmt.Errorf("至少选择一个唤醒目标")
	}
	return targetMap, nil
}

func selectWakeTargetAccounts(
	accounts []model.AccountInfo,
	states map[string]model.AccountWakeItemState,
	requestedIDs []string,
) ([]model.AccountInfo, error) {
	requested := make(map[string]bool, len(requestedIDs))
	for _, id := range requestedIDs {
		requested[id] = true
	}
	var targetAccounts []model.AccountInfo
	for _, account := range accounts {
		isSelected := states[account.ID].IsSelected
		if len(requested) > 0 {
			isSelected = requested[account.ID]
		}
		if !isSelected || !hasWakeCredentials(account) {
			continue
		}
		targetAccounts = append(targetAccounts, account)
	}
	if len(targetAccounts) == 0 {
		return nil, fmt.Errorf("没有可唤醒的账号")
	}
	return targetAccounts, nil
}

func findWakeTargetAccount(accounts []model.AccountInfo, accountID string) (*model.AccountInfo, error) {
	for i := range accounts {
		if accounts[i].ID == accountID {
			if !hasWakeCredentials(accounts[i]) {
				return nil, fmt.Errorf("账号未配置有效凭据")
			}
			return &accounts[i], nil
		}
	}
	return nil, fmt.Errorf("未找到目标账号: %s", accountID)
}

func hasWakeCredentials(account model.AccountInfo) bool {
	return strings.TrimSpace(account.Tokens.RefreshToken) != "" ||
		strings.TrimSpace(account.Tokens.AccessToken) != ""
}

func isArgonModelName(id string) bool {
	return store.DefaultOfficialIdentityRegistry().IsArgonIdentifier(id)
}

func isClaudeModelName(id string) bool {
	lower := strings.ToLower(strings.TrimSpace(id))
	if canon, ok := store.DefaultOfficialIdentityRegistry().LookupPlaceholder(lower); ok {
		lower = canon
	}
	return strings.Contains(lower, "claude") ||
		strings.Contains(lower, "anthropic") ||
		strings.Contains(lower, "sonnet") ||
		strings.Contains(lower, "opus") ||
		strings.Contains(lower, "haiku")
}

func isGeminiModelName(id string) bool {
	lower := strings.ToLower(strings.TrimSpace(id))
	if isArgonModelName(lower) || isClaudeModelName(lower) {
		return false
	}
	if canon, ok := store.DefaultOfficialIdentityRegistry().LookupPlaceholder(lower); ok {
		lower = canon
	}
	if !strings.Contains(lower, "gemini") {
		return false
	}
	for _, nonChat := range []string{"image", "imagen", "audio", "tts", "embedding", "veo", "live"} {
		if strings.Contains(lower, nonChat) {
			return false
		}
	}
	return true
}

func isWakeEligibleOfficialModel(m model.OfficialCatalogModel) bool {
	if len(m.Roles) == 0 {
		return true
	}
	for _, r := range m.Roles {
		switch strings.ToLower(strings.TrimSpace(r)) {
		case "agent", "chat", "command":
			return true
		}
	}
	return false
}

func hasAgentRole(m model.OfficialCatalogModel) bool {
	for _, r := range m.Roles {
		if strings.EqualFold(r, "agent") {
			return true
		}
	}
	return false
}

func isWakeModelDisabled(id string, disabled bool) bool {
	return disabled || strings.HasSuffix(strings.ToLower(id), "-disabled")
}

func matchesWakeTargetIDs(target model.AccountWakeTarget, id, canonical, runtimeID string) bool {
	switch target {
	case model.AccountWakeTargetGemini:
		return isGeminiModelName(id)
	case model.AccountWakeTargetArgon:
		return isArgonModelName(id) ||
			(canonical != "" && isArgonModelName(canonical)) ||
			(runtimeID != "" && isArgonModelName(runtimeID))
	case model.AccountWakeTargetClaude:
		return isClaudeModelName(id)
	default:
		return false
	}
}

func hasWakeTargetPermission(account model.AccountInfo, snap *model.AccountQuotaSnapshot, target model.AccountWakeTarget) bool {
	switch target {
	case model.AccountWakeTargetArgon:
		if snap == nil || snap.IsForbidden || snap.IsError {
			return true
		}
		for _, m := range snap.Models {
			if !isWakeModelDisabled(m.ID, m.Disabled) && (isArgonModelName(m.ID) || (m.RuntimeModelID != "" && isArgonModelName(m.RuntimeModelID))) {
				return true
			}
		}
		for _, g := range snap.Groups {
			if g.IsIndependentArgonGroup(nil) {
				return true
			}
		}
		return false
	case model.AccountWakeTargetClaude:
		if account.ClaudeStatus == model.ProviderStatusRestricted {
			return false
		}
		if snap != nil && !snap.IsForbidden && !snap.IsError {
			for _, m := range snap.Models {
				if isClaudeModelName(m.ID) && !m.Disabled {
					return true
				}
			}
			for _, g := range snap.Groups {
				if strings.EqualFold(g.Family, "claude") {
					return true
				}
			}
			return false
		}
		isPaidTier := strings.EqualFold(account.Profile.Tier, model.TierPro) ||
			strings.EqualFold(account.Profile.Tier, model.TierUltra) ||
			strings.EqualFold(account.Profile.Tier, model.TierEnterprise)
		for _, tag := range account.Tags {
			if strings.EqualFold(tag, "jio") {
				return false
			}
		}
		return isPaidTier
	default:
		return true
	}
}

func wakeFallbackModelRank(target model.AccountWakeTarget, m model.OfficialCatalogModel) int {
	combined := strings.ToLower(m.CatalogModelID + " " + m.CanonicalModelID + " " + m.RuntimeModelID)
	switch target {
	case model.AccountWakeTargetGemini:
		for _, advanced := range []string{"neon", "carbon", "hydrogen", "argon", "orchestrator", "ultra"} {
			if strings.Contains(combined, advanced) {
				return 3
			}
		}
		if strings.Contains(combined, "flash") {
			return 0
		}
		if strings.Contains(combined, "pro") {
			return 1
		}
		return 2
	case model.AccountWakeTargetClaude:
		if strings.Contains(combined, "opus") {
			return 3
		}
		isGen5Plus := strings.Contains(combined, "-5") || strings.Contains(combined, "5.")
		if strings.Contains(combined, "haiku") || strings.Contains(combined, "sonnet") {
			if isGen5Plus {
				return 1
			}
			return 0
		}
		return 2
	case model.AccountWakeTargetArgon:
		if strings.Contains(combined, "orchestrator") {
			return 1
		}
		return 0
	default:
		return 0
	}
}

func sortWakeOfficialModels(target model.AccountWakeTarget, models []model.OfficialCatalogModel, hasSnapshotModels bool) {
	sort.SliceStable(models, func(i, j int) bool {
		if !hasSnapshotModels {
			ri, rj := wakeFallbackModelRank(target, models[i]), wakeFallbackModelRank(target, models[j])
			if ri != rj {
				return ri < rj
			}
		}
		ai, aj := hasAgentRole(models[i]), hasAgentRole(models[j])
		if ai != aj {
			return ai
		}
		vi, vj := int64(999999), int64(999999)
		if models[i].AgentSortOrder != nil {
			vi = *models[i].AgentSortOrder
		}
		if models[j].AgentSortOrder != nil {
			vj = *models[j].AgentSortOrder
		}
		if vi != vj {
			return vi < vj
		}
		return models[i].CatalogModelID < models[j].CatalogModelID
	})
}

// resolveAccountWakeCandidates 动态获取账号在特定目标族下实际可用的候选模型链（拒绝硬编码模型）
func (r *AccountWakeRunner) resolveAccountWakeCandidates(
	account model.AccountInfo,
	target model.AccountWakeTarget,
) []string {
	var snap *model.AccountQuotaSnapshot
	if r.account != nil {
		if s, ok := r.account.GetQuotaSnapshot(account.ID); ok {
			snap = &s
		}
	}
	var official []model.OfficialCatalogModel
	if r.getOfficialModels != nil {
		official = r.getOfficialModels()
	}

	if !hasWakeTargetPermission(account, snap, target) {
		return nil
	}

	accountAllowed := make(map[string]bool)
	hasSnapshotModels := false
	if snap != nil && !snap.IsForbidden && !snap.IsError && len(snap.Models) > 0 {
		hasSnapshotModels = true
		for _, q := range snap.Models {
			if isWakeModelDisabled(q.ID, q.Disabled) {
				continue
			}
			accountAllowed[strings.ToLower(model.NormalizeModelID(q.ID))] = true
			if q.RuntimeModelID != "" {
				accountAllowed[strings.ToLower(model.NormalizeModelID(q.RuntimeModelID))] = true
			}
		}
	}

	knownOfficial := make(map[string]bool, len(official))
	var familyOfficial []model.OfficialCatalogModel
	for _, m := range official {
		if norm := strings.ToLower(model.NormalizeModelID(m.CatalogModelID)); norm != "" {
			knownOfficial[norm] = true
		}
		if normRuntime := strings.ToLower(model.NormalizeModelID(m.RuntimeModelID)); normRuntime != "" {
			knownOfficial[normRuntime] = true
		}
		if !m.IsDeprecated && isWakeEligibleOfficialModel(m) &&
			matchesWakeTargetIDs(target, m.CatalogModelID, m.CanonicalModelID, m.RuntimeModelID) {
			familyOfficial = append(familyOfficial, m)
		}
	}
	sortWakeOfficialModels(target, familyOfficial, hasSnapshotModels)

	var candidates []string
	seen := make(map[string]bool)
	addCandidate := func(id string) {
		trimmed := strings.TrimSpace(id)
		if norm := strings.ToLower(model.NormalizeModelID(trimmed)); norm != "" && !seen[norm] {
			seen[norm] = true
			candidates = append(candidates, trimmed)
		}
	}

	for _, om := range familyOfficial {
		norm := strings.ToLower(model.NormalizeModelID(om.CatalogModelID))
		normRuntime := strings.ToLower(model.NormalizeModelID(om.RuntimeModelID))
		if hasSnapshotModels && !accountAllowed[norm] && (normRuntime == "" || !accountAllowed[normRuntime]) {
			continue
		}
		addCandidate(om.CatalogModelID)
		addCandidate(om.RuntimeModelID)
	}

	if snap != nil {
		for _, q := range snap.Models {
			normID := strings.ToLower(model.NormalizeModelID(q.ID))
			if !isWakeModelDisabled(q.ID, q.Disabled) && !knownOfficial[normID] &&
				matchesWakeTargetIDs(target, q.ID, "", q.RuntimeModelID) {
				addCandidate(q.ID)
				addCandidate(q.RuntimeModelID)
			}
		}
	}

	if len(candidates) == 0 && !hasSnapshotModels {
		for _, om := range familyOfficial {
			addCandidate(om.CatalogModelID)
			addCandidate(om.RuntimeModelID)
		}
	}
	return candidates
}

func isModelSpecificWakeDenial(executedModelID, message string) bool {
	if claudeModelAccessDenied(message) {
		return true
	}
	lower := strings.ToLower(strings.TrimSpace(message))
	if strings.Contains(lower, "讀取喚醒響應失敗") || strings.Contains(lower, "读取唤醒响应失败") {
		return true
	}
	for _, marker := range []string{
		"model_access_denied",
		"model_not_allowed",
		"model not allowed",
		"model access denied",
		"do not have access to this model",
		"does not have access to this model",
		"not available for your",
		"user location is not supported",
		"unsupported_location",
		"location_not_supported",
	} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	execLower := strings.ToLower(strings.TrimSpace(executedModelID))
	for _, exclusive := range []string{"opus", "neon", "carbon", "hydrogen", "argon", "orchestrator"} {
		if strings.Contains(execLower, exclusive) {
			return true
		}
	}
	return false
}

func assignedWakeStatus(
	current model.ProviderStatus,
	rateLimited bool,
	hasSnapshotModels bool,
	executedModelID string,
	message string,
) *model.ProviderStatus {
	lower := strings.ToLower(strings.TrimSpace(message))
	if rateLimited || strings.Contains(lower, "429") || strings.Contains(lower, "toomanyrequests") || strings.Contains(lower, "too many requests") {
		if current == model.ProviderStatusAvailable {
			return ptr(model.ProviderStatusAvailable)
		}
		return ptr(model.ProviderStatusRateLimited)
	}
	if strings.Contains(lower, "http 403") ||
		strings.HasPrefix(lower, "403") ||
		strings.Contains(lower, "permission_denied") ||
		strings.Contains(lower, "permission denied") ||
		strings.Contains(lower, "forbidden") {
		if !hasSnapshotModels || isModelSpecificWakeDenial(executedModelID, message) {
			return nil
		}
		return ptr(model.ProviderStatusRestricted)
	}
	return nil
}

func finalizeAccountWakeItemState(
	ctxErr error,
	executedTargets int,
	successCount int,
	rateLimited bool,
	errs []string,
	state *model.AccountWakeItemState,
) {
	if ctxErr != nil && executedTargets > 0 && successCount == 0 && !rateLimited {
		state.Status = model.AccountWakeStatusFailed
		state.ErrorMessage = ptr("唤醒任务已中止")
		return
	}

	switch {
	case executedTargets == 0, successCount == executedTargets:
		state.Status = model.AccountWakeStatusSuccess
	case successCount > 0:
		state.Status = model.AccountWakeStatusPartialSuccess
	case rateLimited:
		state.Status = model.AccountWakeStatusRateLimited
	default:
		state.Status = model.AccountWakeStatusFailed
	}
	if len(errs) > 0 {
		state.ErrorMessage = ptr(strings.Join(errs, "; "))
	}
}

func (r *AccountWakeRunner) persistWakeAccountStatuses(accountID string, state model.AccountWakeItemState) {
	if r.account == nil {
		return
	}
	var status *model.AccountStatus
	var fatalErrPtr *string
	if fatalErr, isFatal := fatalAccountWakeError(state); isFatal {
		errStatus := model.AccountStatusError
		status = &errStatus
		fatalErrPtr = &fatalErr
	}
	if changed, err := r.account.UpdateWakeStatuses(accountID, status, fatalErrPtr, state.GeminiAssignedStatus, state.ClaudeAssignedStatus); err == nil && changed {
		if r.onChanged != nil {
			r.onChanged()
		}
	}
}

func fatalAccountWakeError(state model.AccountWakeItemState) (string, bool) {
	for _, ptrMsg := range []*string{state.GeminiMessage, state.ArgonMessage, state.ClaudeMessage, state.ErrorMessage} {
		if ptrMsg != nil && model.IsAccountSuspendedMessage(*ptrMsg) {
			return *ptrMsg, true
		}
	}
	return "", false
}

func ptr[T any](v T) *T { return &v }
