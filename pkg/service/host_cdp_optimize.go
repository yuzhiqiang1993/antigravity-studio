package service

import (
	"context"
	"errors"
	"log"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

// GetPromptOptimizeModelOptions 返回提示词增强可选模型（官方 Gemini 文本模型按 Flash 极速优先排序，附带已启用的 BYOK 模型）。
func (s *StudioService) GetPromptOptimizeModelOptions() []model.TitleModelOption {
	if s == nil {
		return []model.TitleModelOption{}
	}
	disabledInQuotas := map[string]bool{}
	if s.accountStore != nil {
		for _, snap := range s.accountStore.GetQuotas() {
			for _, q := range snap.Models {
				if q.Disabled && strings.TrimSpace(q.ID) != "" {
					disabledInQuotas[strings.ToLower(strings.TrimSpace(q.ID))] = true
				}
			}
		}
	}

	rawOfficial := s.GetAiTitleModelOptions()
	official := make([]model.TitleModelOption, 0, len(rawOfficial))
	for _, opt := range rawOfficial {
		id := strings.TrimSpace(opt.ID)
		if id == "" || session.IsExcludedOptimizeModel(id) || disabledInQuotas[strings.ToLower(id)] {
			continue
		}
		official = append(official, opt)
	}
	sort.SliceStable(official, func(i, j int) bool {
		si := session.ScoreOptimizeModelCandidate(official[i].ID)
		sj := session.ScoreOptimizeModelCandidate(official[j].ID)
		if si != sj {
			return si > sj
		}
		return official[i].DisplayName < official[j].DisplayName
	})

	options := make([]model.TitleModelOption, 0, len(official)+8)
	seen := make(map[string]struct{}, len(official)+8)
	for _, opt := range official {
		id := strings.TrimSpace(opt.ID)
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		options = append(options, opt)
	}

	if s.configStore != nil {
		cfg := s.configStore.Get()
		for _, v := range cfg.ModelRouteVariants {
			if !v.Enabled {
				continue
			}
			id := strings.TrimSpace(model.CatalogKey(v))
			if id == "" {
				id = strings.TrimSpace(v.RuntimeModelID)
			}
			if id == "" {
				continue
			}
			if _, dup := seen[id]; dup {
				continue
			}
			seen[id] = struct{}{}
			display := strings.TrimSpace(v.DisplayName)
			if display == "" {
				display = id
			}
			options = append(options, model.TitleModelOption{
				ID:           id,
				DisplayName:  display,
				GroupName:    "BYOK",
				VariantLabel: strings.TrimSpace(v.RuntimeModelID),
			})
		}
		for _, b := range cfg.ProviderModelBindings {
			if !b.Enabled {
				continue
			}
			id := strings.TrimSpace(b.ProviderModelID)
			if id == "" {
				continue
			}
			if _, dup := seen[id]; dup {
				continue
			}
			seen[id] = struct{}{}
			display := strings.TrimSpace(b.DisplayName)
			if display == "" {
				display = id
			}
			options = append(options, model.TitleModelOption{
				ID:          id,
				DisplayName: display,
				GroupName:   "BYOK",
			})
		}
	}
	return options
}

// OptimizePrompt 调用官方或本地 BYOK 模型对用户输入提示词进行结构化增强优化。
func (s *StudioService) OptimizePrompt(req model.PromptOptimizeRequest) (*model.PromptOptimizeResult, error) {
	return s.optimizePromptWithEndpoint(s.operationContext(), req, "")
}

func (s *StudioService) isBYOKOptimizeModel(appCfg model.AppConfig, modelID string) bool {
	trimmed := strings.TrimSpace(modelID)
	if trimmed == "" {
		return false
	}
	for _, v := range appCfg.ModelRouteVariants {
		if !v.Enabled {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(model.CatalogKey(v)), trimmed) ||
			strings.EqualFold(strings.TrimSpace(v.CatalogModelID), trimmed) ||
			strings.EqualFold(strings.TrimSpace(v.RuntimeModelID), trimmed) ||
			strings.EqualFold(strings.TrimSpace(v.VariantID), trimmed) {
			return true
		}
	}
	for _, b := range appCfg.ProviderModelBindings {
		if b.Enabled && strings.EqualFold(strings.TrimSpace(b.ProviderModelID), trimmed) {
			return true
		}
	}
	return false
}

func (s *StudioService) optimizePromptWithEndpoint(
	ctx context.Context,
	req model.PromptOptimizeRequest,
	officialEndpoint string,
) (*model.PromptOptimizeResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	var appCfg model.AppConfig
	if s.configStore != nil {
		appCfg = s.configStore.Get()
	}
	lang := model.NormalizeHUDLanguage(appCfg.Language)
	rawText := strings.TrimSpace(req.Text)
	if rawText == "" {
		return nil, errors.New(hudLocalizedText(lang, "待优化的提示词不能为空", "Prompt to optimize cannot be empty"))
	}
	composerCfg := model.NormalizeComposerHUDConfig(appCfg.ComposerHUD)

	style := strings.TrimSpace(string(req.Style))
	if style == "" {
		style = string(composerCfg.OptimizeStyle)
	}
	preferredModel := strings.TrimSpace(req.ModelID)
	if preferredModel == "" {
		preferredModel = strings.TrimSpace(composerCfg.OptimizeModel)
	}

	convID, convValid := normalizeHUDConversationID(req.ConversationID)
	if !convValid {
		return nil, errors.New(hudLocalizedText(lang, "会话 ID 格式非法", "Invalid conversation ID"))
	}
	started := time.Now()
	operationID := uuid.NewString()
	clientSource := promptOptimizeClientSource(ctx)
	attempts := 0
	onAttempt := func(attempt session.PromptOptimizeAttempt) {
		attempts++
		if shouldRecordPromptOptimizeAttempt(attempt) {
			s.recordPromptOptimizeAttempt(convID, clientSource, operationID, attempt)
		}
	}
	opCtx, cancel := context.WithTimeout(ctx, 29500*time.Millisecond)
	defer cancel()

	account, accounts, quotas, candidates := s.prepareOptimizeAccountAndCandidates(opCtx, appCfg, preferredModel)
	localProxy := s.localProxyBaseURL()
	forceLocalProxy := preferredModel != "" && s.isBYOKOptimizeModel(appCfg, preferredModel)

	var httpClient *http.Client
	if s.clientRegistry != nil {
		if forceLocalProxy && localProxy != "" && strings.TrimSpace(officialEndpoint) == "" {
			httpClient = s.clientRegistry.GlobalAPIClient()
		} else if account != nil {
			httpClient = s.clientRegistry.GetAPIClient(account)
		} else {
			httpClient = s.clientRegistry.GlobalAPIClient()
		}
	}

	var clientFactory func(*model.AccountInfo) *http.Client
	if s.clientRegistry != nil {
		clientFactory = func(acc *model.AccountInfo) *http.Client {
			if acc != nil {
				return s.clientRegistry.GetAPIClient(acc)
			}
			return s.clientRegistry.GlobalAPIClient()
		}
	}

	out, err := session.OptimizePrompt(opCtx, session.PromptOptimizeRequest{
		Text:              rawText,
		Style:             style,
		ModelID:           preferredModel,
		ConversationID:    convID,
		Language:          lang,
		Account:           account,
		Accounts:          accounts,
		CandidateModels:   candidates,
		Quotas:            quotas,
		HTTPClient:        httpClient,
		ClientForAccount:  clientFactory,
		OfficialEndpoint:  strings.TrimSpace(officialEndpoint),
		LocalProxyBaseURL: localProxy,
		ForceLocalProxy:   forceLocalProxy,
		ClientSource:      clientSource,
		OperationID:       operationID,
		OnAttempt:         onAttempt,
	})
	if err != nil {
		if attempts == 0 {
			cause := err
			if opCtx.Err() != nil {
				cause = opCtx.Err()
			}
			s.recordPromptOptimizeAttempt(convID, clientSource, operationID, session.PromptOptimizeAttempt{
				StartedAt: started, DurationMs: time.Since(started).Milliseconds(), ModelID: preferredModel, Err: cause,
			})
		}
		source, message := optimizeActivityError(err, 0)
		log.Printf("[ComposerHUD] 提示词优化失败 (%s): %s", source, message)
		return nil, err
	}
	return out.ToModel(), nil
}

func (s *StudioService) prepareOptimizeAccountAndCandidates(
	ctx context.Context,
	appCfg model.AppConfig,
	preferredModel string,
) (*model.AccountInfo, []model.AccountInfo, map[string]model.AccountQuotaSnapshot, []string) {
	var (
		primary  *model.AccountInfo
		accounts []model.AccountInfo
		quotas   map[string]model.AccountQuotaSnapshot
	)
	if s.accountStore != nil {
		accounts = append([]model.AccountInfo(nil), s.accountStore.GetAccounts()...)
		quotas = s.accountStore.GetQuotas()
		activeID := strings.TrimSpace(s.accountStore.GetActiveAccountID())

		orderedIdx := make([]int, 0, len(accounts))
		seenIdx := make(map[int]bool, len(accounts))
		addIdx := func(i int) {
			if i >= 0 && i < len(accounts) && !seenIdx[i] {
				seenIdx[i] = true
				orderedIdx = append(orderedIdx, i)
			}
		}
		for i := range accounts {
			if accounts[i].ID == activeID {
				addIdx(i)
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

		hasReadyAccessToken := false
		for _, idx := range orderedIdx {
			acc := accounts[idx]
			if acc.Status == model.AccountStatusError || acc.Tokens.ExpiryTimestamp < 0 {
				continue
			}
			if snap, ok := quotas[acc.ID]; ok && (snap.IsForbidden || snap.IsError) {
				continue
			}
			access := strings.TrimSpace(acc.Tokens.AccessToken)
			if access != "" && !strings.HasPrefix(access, "host:") && !store.IsOAuthTokenExpired(acc.Tokens) {
				hasReadyAccessToken = true
				break
			}
		}

		// 若已有立即可用的有效账号，直接跳过过期备选账号的同步续期，避免拖慢 10 秒超时上限；
		// 仅在全部候选均过期时，在 2.5s 短超时内最多尝试续期 2 个账号。
		refreshedCount := 0
		for _, idx := range orderedIdx {
			if ctx.Err() != nil {
				break
			}
			acc := accounts[idx]
			if acc.Status == model.AccountStatusError || acc.Tokens.ExpiryTimestamp < 0 {
				continue
			}
			if snap, ok := quotas[acc.ID]; ok && (snap.IsForbidden || snap.IsError) {
				continue
			}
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
				if hasReadyAccessToken || primary != nil || refreshedCount >= 2 {
					continue
				}
				refreshedCount++
				refreshCtx, cancelRefresh := context.WithTimeout(ctx, 2500*time.Millisecond)
				expected := acc.Tokens
				newToken, expiresAt, err := auth.GetDefaultOAuthManager().RefreshAccessTokenContext(refreshCtx, expected.RefreshToken, &acc, s.clientRegistry)
				cancelRefresh()
				if err != nil || strings.TrimSpace(newToken) == "" {
					continue
				}
				refreshed := model.OAuthTokens{
					AccessToken:     newToken,
					ExpiryTimestamp: expiresAt,
				}
				committed, err := s.accountStore.UpdateTokensIfUnchanged(acc.ID, expected, refreshed)
				if err != nil {
					log.Printf("[ComposerHUD] 刷新提示词优化凭据保存失败: %v", err)
					continue
				}
				if committed {
					acc.Tokens.AccessToken = newToken
					acc.Tokens.ExpiryTimestamp = expiresAt
				} else if latest, getErr := s.accountStore.GetAccount(ctx, acc.ID); getErr == nil && latest != nil {
					acc = *latest
				}
				accounts[idx] = acc
			}
			if strings.TrimSpace(acc.Tokens.AccessToken) != "" && !store.IsOAuthTokenExpired(acc.Tokens) && primary == nil {
				copyAcc := acc
				primary = &copyAcc
			}
		}
	}

	candidates := make([]string, 0, 10)
	seenModel := make(map[string]struct{}, 10)
	appendCandidate := func(id string, allowUserPreferred bool) {
		id = strings.TrimSpace(id)
		if id == "" {
			return
		}
		if !allowUserPreferred && session.IsExcludedOptimizeModel(id) {
			return
		}
		if _, dup := seenModel[id]; dup {
			return
		}
		seenModel[id] = struct{}{}
		candidates = append(candidates, id)
	}

	appendCandidate(preferredModel, true)
	for _, opt := range s.GetPromptOptimizeModelOptions() {
		appendCandidate(opt.ID, false)
	}
	for _, id := range s.resolveOfficialTitleModelCandidates(preferredModel) {
		appendCandidate(id, id == preferredModel)
	}
	if preferredModel == "" && len(candidates) == 0 {
		if resolved := s.resolvePreferredAdviceModelID(""); resolved != "" {
			appendCandidate(resolved, false)
		}
	}
	return primary, accounts, quotas, candidates
}

func (s *StudioService) currentOptimizeStyle() model.PromptOptimizeStyle {
	return model.PromptOptimizeStyleConcise
}

func (s *StudioService) currentOptimizeModel() string {
	if s == nil || s.configStore == nil {
		return ""
	}
	return model.NormalizeComposerHUDConfig(s.configStore.GetComposerConfig()).OptimizeModel
}
