package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

// OptimizePrompt 调用官方或本地 BYOK 模型对用户输入提示词进行结构化增强优化。
func (s *StudioService) OptimizePrompt(req model.PromptOptimizeRequest) (*model.PromptOptimizeResult, error) {
	return optimizePromptWithEndpoint(s, s.operationContext(), req, "")
}

func validatePromptOptimizeInput(
	s *StudioService,
	appCfg model.AppConfig,
	lang string,
	req model.PromptOptimizeRequest,
) (rawText, style, convID string, opt model.TitleModelOption, err error) {
	rawText = strings.TrimSpace(req.Text)
	if rawText == "" {
		return "", "", "", opt, errors.New(hudLocalizedText(lang, "待优化的提示词不能为空", "Prompt to optimize cannot be empty"))
	}
	if utf8.RuneCountInString(rawText) > model.PromptOptimizeMaxRunes || len(rawText) > model.PromptOptimizeMaxBytes {
		return "", "", "", opt, errors.New(hudLocalizedText(lang,
			"待优化的提示词过长（上限 24000 字符 / 32KB），请精简后重试",
			"Prompt is too long to optimize (limit: 24,000 chars / 32KB); shorten it and retry"))
	}
	composerCfg := model.NormalizeComposerHUDConfig(appCfg.ComposerHUD)

	style = strings.TrimSpace(string(req.Style))
	if style == "" {
		style = string(composerCfg.OptimizeStyle)
	}
	var convValid bool
	convID, convValid = normalizeHUDConversationID(req.ConversationID)
	if !convValid {
		return "", "", "", opt, errors.New(hudLocalizedText(lang, "会话 ID 格式非法", "Invalid conversation ID"))
	}
	selected := strings.TrimSpace(req.ModelID)
	if selected == "" {
		selected = composerCfg.OptimizeModel
	} else if composerCfg.OptimizeModel != "" && selected != composerCfg.OptimizeModel {
		return "", "", "", opt, errors.New(hudLocalizedText(lang, "请求的模型与设置中的提示词优化模型不一致，请刷新后重试", "The requested model differs from the saved optimization model; refresh and retry"))
	}

	opt, err = selectedOptimizeOption(s, appCfg, selected)
	if err != nil {
		return "", "", "", opt, err
	}
	return rawText, style, convID, opt, nil
}

func optimizePromptWithEndpoint(
	s *StudioService,
	ctx context.Context,
	req model.PromptOptimizeRequest,
	officialEndpoint string,
) (*model.PromptOptimizeResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	opCtx, cancel := context.WithTimeout(ctx, model.PromptOptimizeTimeout)
	defer cancel()
	var appCfg model.AppConfig
	if s.configStore != nil {
		appCfg = s.configStore.Get()
	}
	lang := model.NormalizeHUDLanguage(appCfg.Language)
	rawText, style, convID, opt, err := validatePromptOptimizeInput(s, appCfg, lang, req)
	if err != nil {
		return nil, err
	}
	selected := opt.ID
	forceLocalProxy := opt.GroupName == "BYOK"
	if !forceLocalProxy {
		releaseSlot, guardErr := s.hud.acquireOfficialOptimizeSlot(opCtx, convID, lang)
		if guardErr != nil {
			return nil, guardErr
		}
		defer releaseSlot()
	}
	started := time.Now()
	operationID := uuid.NewString()
	clientSource := promptOptimizeClientSource(ctx)
	execCtx := prepareAuxiliaryExecution(s, opCtx, selected, convID, clientSource, forceLocalProxy)
	defer func() { releaseAuxiliaryReservation(s, execCtx.takeReservation()) }()

	if !forceLocalProxy && execCtx.Account == nil && len(execCtx.Accounts) == 0 && execCtx.NoAccountReason != "" {
		cause := errors.New(execCtx.NoAccountReason)
		recordPromptOptimizeAttempt(s, convID, clientSource, operationID, session.PromptOptimizeAttempt{
			StartedAt: started, DurationMs: time.Since(started).Milliseconds(), ModelID: selected, Err: cause,
		}, execCtx.Decision, execCtx.HostAccountEmail)
		return nil, cause
	}

	attempts := 0
	onAttempt := func(attempt session.PromptOptimizeAttempt) {
		attempts++
		reportAuxiliaryUpstreamFeedback(s, attempt, execCtx.takeReservation())
		if shouldRecordPromptOptimizeAttempt(attempt) {
			recordPromptOptimizeAttempt(s, convID, clientSource, operationID, attempt, execCtx.Decision, execCtx.HostAccountEmail)
		}
	}

	out, err := session.OptimizePrompt(opCtx, session.PromptOptimizeRequest{
		Text:               rawText,
		Style:              style,
		ModelID:            selected,
		ConversationID:     convID,
		Language:           lang,
		Account:            execCtx.Account,
		Accounts:           execCtx.Accounts,
		PreselectedAccount: execCtx.PreselectedAccount,
		Quotas:             execCtx.Quotas,
		OfficialModels:     execCtx.OfficialModels,
		LookupPlaceholder:  execCtx.LookupPlaceholder,
		HTTPClient:         execCtx.HTTPClient,
		ClientForAccount:   execCtx.ClientForAccount,
		WriteProjectID:     execCtx.WriteProjectID,
		UserAgentProvider:  s.officialUserAgentProvider,
		OfficialEndpoint:   strings.TrimSpace(officialEndpoint),
		LocalProxyBaseURL:  execCtx.LocalProxyBaseURL,
		ForceLocalProxy:    execCtx.ForceLocalProxy,
		ClientSource:       clientSource,
		OperationID:        operationID,
		OnAttempt:          onAttempt,
	})
	if err != nil {
		if attempts == 0 {
			cause := err
			if opCtx.Err() != nil {
				cause = opCtx.Err()
			}
			recordPromptOptimizeAttempt(s, convID, clientSource, operationID, session.PromptOptimizeAttempt{
				StartedAt: started, DurationMs: time.Since(started).Milliseconds(), ModelID: selected, Err: cause,
			}, execCtx.Decision, execCtx.HostAccountEmail)
		}
		source, message := optimizeActivityError(err, 0)
		log.Printf("[ComposerHUD] 提示词优化失败 (%s): %s", source, message)
		return nil, err
	}
	return out.ToModel(), nil
}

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
		cfg := s.configStore.Get()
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
				noAccountReason: hudLocalizedText(lang,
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
			noAccountReason: hudLocalizedText(lang,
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
	for _, observed := range s.hostSup.observedSnapshot() {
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
			return hudLocalizedText(lang,
				fmt.Sprintf("当前账号池中没有账号具备模型 %s 的可用权限，请更换模型或改用 BYOK 模型", modelID),
				fmt.Sprintf("No account in the relay pool has permission for model %s; switch models or use a BYOK model", modelID))
		case model.PreflightNoAccountReasonAllTrulyExhausted:
			return hudLocalizedText(lang,
				"当前账号池中所有可用账号额度已耗尽，请等待重置、补充账号或改用 BYOK 模型",
				"All eligible accounts in the relay pool have exhausted quota; wait for reset, add accounts, or use a BYOK model")
		case model.PreflightNoAccountReasonAllBelowThreshold:
			return hudLocalizedText(lang,
				"当前账号池中所有可用账号额度均低于准入阈值，请调低阈值、等待恢复或改用 BYOK 模型",
				"All eligible accounts in the relay pool are below the admission threshold; lower the threshold, wait, or use a BYOK model")
		}
	}
	return hudLocalizedText(lang,
		"当前账号池中所有可用账号已被排除或处于冷却期，请调整排除设置、等待冷却或改用 BYOK 模型",
		"All accounts in the relay pool are excluded or cooling down; adjust exclusions, wait, or switch to a BYOK model")
}

func ensureFreshAuxiliaryAccount(s *StudioService, ctx context.Context, acc model.AccountInfo) (model.AccountInfo, bool) {
	access := strings.TrimSpace(acc.Tokens.AccessToken)
	if strings.HasPrefix(access, "host:") {
		access = ""
	}
	hasAccess := access != ""
	hasRefresh := strings.TrimSpace(acc.Tokens.RefreshToken) != ""
	if (!hasAccess || store.IsOAuthTokenExpired(acc.Tokens)) && hasRefresh {
		acc = tryShortRefreshOptimizeAccount(s, ctx, acc)
	}
	trimmedAccess := strings.TrimSpace(acc.Tokens.AccessToken)
	if trimmedAccess == "" || strings.HasPrefix(trimmedAccess, "host:") || acc.Tokens.ExpiryTimestamp < 0 || store.IsOAuthTokenExpired(acc.Tokens) {
		return acc, false
	}
	return acc, true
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
			return nil, hudLocalizedText(lang,
				fmt.Sprintf("当前宿主账号 %s 未录入或不可用（已关闭账号调度），请同步账号、开启账号调度或切换 BYOK 模型", hostEmail),
				fmt.Sprintf("Current host account %s is not saved or unavailable (relay disabled); sync the account, enable relay, or switch to a BYOK model", hostEmail))
		}
		return matched, ""
	}
	if hostKnown {
		return nil, hudLocalizedText(lang,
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
		access := strings.TrimSpace(acc.Tokens.AccessToken)
		if strings.HasPrefix(access, "host:") {
			access = ""
		}
		hasAccess := access != ""
		hasRefresh := strings.TrimSpace(acc.Tokens.RefreshToken) != ""
		if !hasAccess && !hasRefresh {
			continue
		}
		if (!hasAccess || store.IsOAuthTokenExpired(acc.Tokens)) && hasRefresh {
			// 首选宿主账号即使备份号有现成凭据也优先尝试自身 2.5s 短续期，绝不因旁路号未过期而发生静默串号。
			if primary != nil || refreshedCount >= 2 || (pos > 0 && hasReadyTokenAfter(accounts, orderedIdx, pos+1)) {
				continue
			}
			refreshedCount++
			acc = tryShortRefreshOptimizeAccount(s, ctx, acc)
			accounts[idx] = acc
		}
		trimmedAccess := strings.TrimSpace(acc.Tokens.AccessToken)
		if trimmedAccess != "" && !strings.HasPrefix(trimmedAccess, "host:") && acc.Tokens.ExpiryTimestamp >= 0 && !store.IsOAuthTokenExpired(acc.Tokens) && primary == nil {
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
	refreshCtx, cancelRefresh := context.WithTimeout(ctx, 2500*time.Millisecond)
	expected := acc.Tokens
	newToken, expiresAt, err := s.oauthFlowManager().RefreshAccessTokenContext(refreshCtx, expected.RefreshToken, &acc, s.clientRegistry)
	cancelRefresh()
	refreshed := model.OAuthTokens{
		AccessToken:     newToken,
		ExpiryTimestamp: expiresAt,
	}
	trimmedNew := strings.TrimSpace(newToken)
	if err != nil || trimmedNew == "" || strings.HasPrefix(trimmedNew, "host:") || expiresAt < 0 || store.IsOAuthTokenExpired(refreshed) {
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

func currentOptimizeModel(cfgStore *store.ConfigStore) string {
	if cfgStore == nil {
		return ""
	}
	return model.NormalizeComposerHUDConfig(cfgStore.GetComposerConfig()).OptimizeModel
}
