package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

const (
	auxiliaryRefreshTimeout     = 2500 * time.Millisecond
	maxAuxiliaryRefreshAttempts = 2
)

type auxiliaryAccountSelection struct {
	account          *model.AccountInfo
	accounts         []model.AccountInfo
	preselected      bool
	quotas           map[string]model.AccountQuotaSnapshot
	noAccountReason  string
	decision         *model.AccountSelectionDecision
	hostAccountEmail string
}

// selectAuxiliaryOfficialAccount 为提示词优化与会话标题生成统一执行账号选择：
//   - 关闭调度时严格锁定请求宿主账号，绝不跨号接力；
//   - 开启调度时统一委托 AccountPool 按当前策略与会话主账号跟随规则选号，避免辅助任务私自切号；
//   - 仅在未装配 AccountPool 的最小隔离测试中退回基础候选顺序。
func selectAuxiliaryOfficialAccount(
	s *StudioService,
	ctx context.Context,
	modelID, sessionID, clientSource string,
) auxiliaryAccountSelection {
	if s.accountStore == nil {
		return auxiliaryAccountSelection{}
	}
	var relayCfg model.AccountPoolRelayConfig
	lang := "zh-CN"
	if s.configStore != nil {
		cfg := s.configStore.ReadOnlySnapshot()
		relayCfg = cfg.AccountPoolRelayConfig
		lang = model.NormalizeHUDLanguage(cfg.Language)
	}
	allAccounts := s.accountStore.GetAccounts()
	quotas := s.accountStore.GetQuotas()
	activeID := strings.TrimSpace(s.accountStore.GetActiveAccountID())
	hostType, hostEmail, hostKnown := resolveAuxiliaryHostContext(s, ctx)

	if !relayCfg.Enabled {
		baseAccounts := filterOptimizeBaseAccounts(allAccounts, quotas)
		scoped, reason := filterHostLockedOptimizeAccounts(s, baseAccounts, hostType, hostEmail, hostKnown, activeID, lang)
		if len(scoped) == 0 {
			return auxiliaryAccountSelection{quotas: quotas, noAccountReason: reason, hostAccountEmail: hostEmail}
		}
		orderedIdx := optimizeAccountOrder(scoped, hostEmail, activeID)
		primary, updated := refreshAndSelectOptimizePrimary(s, ctx, scoped, orderedIdx)
		if primary == nil {
			return auxiliaryAccountSelection{
				accounts:         updated,
				quotas:           quotas,
				hostAccountEmail: hostEmail,
				noAccountReason: model.LocalizedText(lang,
					"当前宿主账号凭据已过期或不可用（已关闭账号调度），请重新登录后重试",
					"Current host account credentials expired or unavailable (relay disabled); sign in again and retry"),
			}
		}
		return auxiliaryAccountSelection{
			account:          primary,
			preselected:      true,
			quotas:           quotas,
			hostAccountEmail: primary.Profile.Email,
			decision: &model.AccountSelectionDecision{
				SelectedAccount: primary,
				ReasonCode:      model.ReasonPoolDisabledUseHost,
				Reason:          "Account scheduling disabled; use current host account",
			},
		}
	}

	if s.accountPool != nil {
		return selectAuxiliaryAccountViaPool(s, ctx, allAccounts, quotas, modelID, sessionID, clientSource, hostType, hostEmail, hostKnown, lang)
	}

	baseAccounts := filterOptimizeBaseAccounts(allAccounts, quotas)
	if len(baseAccounts) == 0 {
		return auxiliaryAccountSelection{quotas: quotas, hostAccountEmail: hostEmail}
	}
	orderedIdx := optimizeAccountOrder(baseAccounts, hostEmail, activeID)
	primary, updated := refreshAndSelectOptimizePrimary(s, ctx, baseAccounts, orderedIdx)
	return auxiliaryAccountSelection{account: primary, accounts: updated, quotas: quotas, hostAccountEmail: hostEmail}
}

func selectAuxiliaryAccountViaPool(
	s *StudioService,
	ctx context.Context,
	allAccounts []model.AccountInfo,
	quotas map[string]model.AccountQuotaSnapshot,
	modelID, sessionID, clientSource string,
	hostType model.HostType,
	hostEmail string,
	hostKnown bool,
	lang string,
) auxiliaryAccountSelection {
	dCtx := buildAuxiliaryDecisionContext(s, allAccounts, modelID, sessionID, clientSource, hostType, hostEmail, hostKnown)
	decision, err := s.accountPool.SelectAccountWithContext(ctx, dCtx)
	if (decision == nil || decision.SelectedAccount == nil) && !errors.Is(err, pool.ErrRoutingDenied) && ctx.Err() == nil {
		if soft := s.accountPool.SelectBestEffortCircuitBrokenAccount(dCtx); soft != nil && soft.SelectedAccount != nil {
			decision, err = soft, nil
		}
	}
	if err != nil || decision == nil || decision.SelectedAccount == nil {
		return auxiliaryAccountSelection{
			quotas:           quotas,
			hostAccountEmail: dCtx.HostAccountEmail,
			noAccountReason:  formatAuxiliaryPoolNoAccountReason(s, modelID, lang),
		}
	}

	freshAcc, ok := ensureFreshAuxiliaryAccount(s, ctx, *decision.SelectedAccount)
	if !ok {
		releaseAuxiliaryReservation(s, decision.Reservation)
		decision.Reservation = nil
		return auxiliaryAccountSelection{
			quotas:           quotas,
			hostAccountEmail: dCtx.HostAccountEmail,
			noAccountReason: model.LocalizedText(lang,
				"当前调度账号凭据已过期且续期失败，请检查账号凭据后重试",
				"The scheduled account credentials expired and could not be refreshed; check account credentials and retry"),
		}
	}
	decision.SelectedAccount = &freshAcc
	return auxiliaryAccountSelection{
		account:          &freshAcc,
		preselected:      true,
		quotas:           quotas,
		decision:         decision,
		hostAccountEmail: dCtx.HostAccountEmail,
	}
}

func buildAuxiliaryDecisionContext(
	s *StudioService,
	accounts []model.AccountInfo,
	modelID, sessionID, clientSource string,
	hostType model.HostType,
	hostEmail string,
	hostKnown bool,
) model.AccountDecisionContext {
	dCtx := model.AccountDecisionContext{
		ModelID:          modelID,
		SessionID:        strings.TrimSpace(sessionID),
		ClientSource:     strings.TrimSpace(clientSource),
		HostAccountEmail: hostEmail,
		ActiveHostIDs:    resolveAuxiliaryActiveHostIDs(s, accounts),
		IsAuxiliaryTask:  true,
	}
	if hostEmail != "" {
		for i := range accounts {
			if strings.EqualFold(strings.TrimSpace(accounts[i].Profile.Email), hostEmail) {
				dCtx.HostAccountID = accounts[i].ID
				dCtx.HostAccountEmail = accounts[i].Profile.Email
				break
			}
		}
		return dCtx
	}
	if hostKnown || hostType != "" {
		return dCtx
	}
	activeID := strings.TrimSpace(s.accountStore.GetActiveAccountID())
	if hostIDs := resolveCurrentHostAccountIDs(s, accounts); len(hostIDs) > 0 {
		for i := range accounts {
			if hostIDs[accounts[i].ID] {
				dCtx.HostAccountID = accounts[i].ID
				dCtx.HostAccountEmail = accounts[i].Profile.Email
				return dCtx
			}
		}
	}
	if activeID != "" {
		for i := range accounts {
			if accounts[i].ID == activeID {
				dCtx.HostAccountID = accounts[i].ID
				dCtx.HostAccountEmail = accounts[i].Profile.Email
				return dCtx
			}
		}
	}
	return dCtx
}

func resolveAuxiliaryActiveHostIDs(s *StudioService, accounts []model.AccountInfo) []string {
	if s == nil || len(accounts) == 0 {
		return nil
	}
	emailSet := make(map[string]bool, 4)
	for _, raw := range s.GetHostActiveEmails() {
		if email := strings.ToLower(strings.TrimSpace(raw)); email != "" {
			emailSet[email] = true
		}
	}
	for _, observed := range s.hostSup.ObservedSnapshot() {
		if observed.IsRunning && observed.ActiveEmail != nil {
			if email := strings.ToLower(strings.TrimSpace(*observed.ActiveEmail)); email != "" {
				emailSet[email] = true
			}
		}
	}
	if len(emailSet) == 0 {
		return nil
	}
	ids := make([]string, 0, len(emailSet))
	for i := range accounts {
		if email := strings.ToLower(strings.TrimSpace(accounts[i].Profile.Email)); email != "" && emailSet[email] {
			ids = append(ids, accounts[i].ID)
		}
	}
	return ids
}

func formatAuxiliaryPoolNoAccountReason(s *StudioService, modelID, lang string) string {
	if s != nil && s.accountPool != nil {
		diag := s.accountPool.DiagnosePreflight(pool.ResolveModelFamily(modelID), modelID)
		switch diag.Reason {
		case model.PreflightNoAccountReasonModelUnsupported:
			return model.LocalizedText(lang,
				fmt.Sprintf("当前账号池中没有账号具备模型 %s 的可用权限，请更换模型或改用 BYOK 模型", modelID),
				fmt.Sprintf("No account in the relay pool has permission for model %s; switch models or use a BYOK model", modelID))
		case model.PreflightNoAccountReasonAllTrulyExhausted:
			return model.LocalizedText(lang,
				"当前账号池中所有可用账号额度已耗尽，请等待重置、补充账号或改用 BYOK 模型",
				"All eligible accounts in the relay pool have exhausted quota; wait for reset, add accounts, or use a BYOK model")
		case model.PreflightNoAccountReasonAllBelowThreshold:
			return model.LocalizedText(lang,
				"当前账号池中所有可用账号额度均低于准入阈值，请调低阈值、等待恢复或改用 BYOK 模型",
				"All eligible accounts in the relay pool are below the admission threshold; lower the threshold, wait, or use a BYOK model")
		}
	}
	return model.LocalizedText(lang,
		"当前账号池中所有可用账号已被排除或处于冷却期，请调整排除设置、等待冷却或改用 BYOK 模型",
		"All accounts in the relay pool are excluded or cooling down; adjust exclusions, wait, or switch to a BYOK model")
}

func needsAuxiliaryRefresh(tokens model.OAuthTokens) bool {
	// 已有刷新凭据时，IsExpired 也会识别空令牌和宿主占位令牌。
	return strings.TrimSpace(tokens.RefreshToken) != "" && tokens.IsExpired()
}

func ensureFreshAuxiliaryAccount(s *StudioService, ctx context.Context, acc model.AccountInfo) (model.AccountInfo, bool) {
	if needsAuxiliaryRefresh(acc.Tokens) {
		acc = tryShortRefreshOptimizeAccount(s, ctx, acc)
	}
	return acc, acc.Tokens.HasUsableAccessToken(time.Now())
}

func filterOptimizeBaseAccounts(accounts []model.AccountInfo, quotas map[string]model.AccountQuotaSnapshot) []model.AccountInfo {
	return slices.DeleteFunc(accounts, func(a model.AccountInfo) bool {
		if strings.TrimSpace(a.ID) == "" || strings.TrimSpace(a.Profile.Email) == "" {
			return true
		}
		if a.Status == model.AccountStatusError || a.Tokens.ExpiryTimestamp < 0 {
			return true
		}
		if snap, ok := quotas[a.ID]; ok && (snap.IsForbidden || snap.IsError) {
			return true
		}
		return false
	})
}

func filterHostLockedOptimizeAccounts(
	s *StudioService,
	accounts []model.AccountInfo,
	hostType model.HostType,
	hostEmail string,
	hostKnown bool,
	activeID, lang string,
) ([]model.AccountInfo, string) {
	if hostEmail != "" {
		matched := make([]model.AccountInfo, 0, 1)
		for _, acc := range accounts {
			if strings.EqualFold(strings.TrimSpace(acc.Profile.Email), hostEmail) {
				matched = append(matched, acc)
			}
		}
		if len(matched) == 0 {
			return nil, model.LocalizedText(lang,
				fmt.Sprintf("当前宿主账号 %s 未录入或不可用（已关闭账号调度），请同步账号、开启账号调度或切换 BYOK 模型", hostEmail),
				fmt.Sprintf("Current host account %s is not saved or unavailable (relay disabled); sync the account, enable relay, or switch to a BYOK model", hostEmail))
		}
		return matched, ""
	}
	if hostKnown {
		return nil, model.LocalizedText(lang,
			"当前宿主尚未登录账号（已关闭账号调度），请先在宿主中登录、开启账号调度或切换 BYOK 模型",
			"No account is signed in to the current host (relay disabled); sign in, enable relay, or switch to a BYOK model")
	}

	matched := make([]model.AccountInfo, 0, len(accounts))
	if hostType == "" {
		if hostIDs := resolveCurrentHostAccountIDs(s, accounts); len(hostIDs) > 0 {
			for _, acc := range accounts {
				if hostIDs[acc.ID] {
					matched = append(matched, acc)
				}
			}
		}
	}
	if len(matched) == 0 {
		for _, acc := range accounts {
			if (activeID != "" && acc.ID == activeID) || acc.IsActive {
				matched = append(matched, acc)
			}
		}
	}
	if len(matched) == 0 && len(accounts) == 1 {
		matched = append(matched, accounts[0])
	}
	return matched, ""
}

func refreshAndSelectOptimizePrimary(
	s *StudioService,
	ctx context.Context,
	accounts []model.AccountInfo,
	orderedIdx []int,
) (*model.AccountInfo, []model.AccountInfo) {
	var primary *model.AccountInfo
	refreshedCount := 0
	for pos, idx := range orderedIdx {
		if ctx.Err() != nil {
			break
		}
		acc := accounts[idx]
		if needsAuxiliaryRefresh(acc.Tokens) {
			// 首选宿主账号即使备份号有现成凭据也优先尝试自身 2.5s 短续期，绝不因旁路号未过期而发生静默串号。
			if primary != nil || refreshedCount >= maxAuxiliaryRefreshAttempts || (pos > 0 && hasReadyTokenAfter(accounts, orderedIdx, pos+1)) {
				continue
			}
			refreshedCount++
			acc = tryShortRefreshOptimizeAccount(s, ctx, acc)
			accounts[idx] = acc
		}
		if primary == nil && acc.Tokens.HasUsableAccessToken(time.Now()) {
			copyAcc := acc
			primary = &copyAcc
		}
	}
	return primary, accounts
}

func hasReadyTokenAfter(accounts []model.AccountInfo, orderedIdx []int, startPos int) bool {
	for i := startPos; i < len(orderedIdx); i++ {
		acc := accounts[orderedIdx[i]]
		access := strings.TrimSpace(acc.Tokens.AccessToken)
		if access != "" && !strings.HasPrefix(access, "host:") && !store.IsOAuthTokenExpired(acc.Tokens) {
			return true
		}
	}
	return false
}

func tryShortRefreshOptimizeAccount(s *StudioService, ctx context.Context, acc model.AccountInfo) model.AccountInfo {
	refreshCtx, cancelRefresh := context.WithTimeout(ctx, auxiliaryRefreshTimeout)
	expected := acc.Tokens
	newToken, expiresAt, err := s.oauthFlowManager().RefreshAccessTokenContext(refreshCtx, expected.RefreshToken, &acc, s.clientRegistry)
	cancelRefresh()
	refreshed := model.OAuthTokens{
		AccessToken:     newToken,
		ExpiryTimestamp: expiresAt,
	}
	if err != nil || !refreshed.HasUsableAccessToken(time.Now()) {
		return acc
	}
	committed, err := s.accountStore.UpdateTokensIfUnchanged(acc.ID, expected, refreshed)
	if err != nil {
		log.Printf("[ComposerHUD] 刷新辅助模型凭据保存失败: %v", err)
		return acc
	}
	if committed {
		acc.Tokens.AccessToken = newToken
		acc.Tokens.ExpiryTimestamp = expiresAt
		return acc
	}
	for _, candidate := range s.accountStore.GetAccounts() {
		if candidate.ID == acc.ID && strings.EqualFold(strings.TrimSpace(candidate.Profile.Email), strings.TrimSpace(acc.Profile.Email)) {
			return candidate
		}
	}
	acc.Tokens = model.OAuthTokens{}
	return acc
}

func optimizeAccountOrder(accounts []model.AccountInfo, hostEmail, activeID string) []int {
	orderedIdx := make([]int, 0, len(accounts))
	seenIdx := make(map[int]bool, len(accounts))
	addIdx := func(i int) {
		if i >= 0 && i < len(accounts) && !seenIdx[i] {
			seenIdx[i] = true
			orderedIdx = append(orderedIdx, i)
		}
	}
	if hostEmail != "" {
		for i := range accounts {
			if strings.EqualFold(strings.TrimSpace(accounts[i].Profile.Email), hostEmail) {
				addIdx(i)
			}
		}
	}
	if activeID != "" {
		for i := range accounts {
			if accounts[i].ID == activeID {
				addIdx(i)
			}
		}
	}
	for i := range accounts {
		if accounts[i].IsActive {
			addIdx(i)
		}
	}
	for i := range accounts {
		addIdx(i)
	}
	return orderedIdx
}
