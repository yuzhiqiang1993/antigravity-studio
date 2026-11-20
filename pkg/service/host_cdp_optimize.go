package service

import (
	"context"
	"errors"

	"log"
	"net/http"

	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

// OptimizePrompt 调用官方或本地 BYOK 模型对用户输入提示词进行结构化增强优化。
func (s *StudioService) OptimizePrompt(req model.PromptOptimizeRequest) (*model.PromptOptimizeResult, error) {
	return s.optimizePromptWithEndpoint(s.operationContext(), req, "")
}

func (s *StudioService) optimizePromptWithEndpoint(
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
	rawText := strings.TrimSpace(req.Text)
	if rawText == "" {
		return nil, errors.New(hudLocalizedText(lang, "待优化的提示词不能为空", "Prompt to optimize cannot be empty"))
	}
	composerCfg := model.NormalizeComposerHUDConfig(appCfg.ComposerHUD)

	style := strings.TrimSpace(string(req.Style))
	if style == "" {
		style = string(composerCfg.OptimizeStyle)
	}
	convID, convValid := normalizeHUDConversationID(req.ConversationID)
	if !convValid {
		return nil, errors.New(hudLocalizedText(lang, "会话 ID 格式非法", "Invalid conversation ID"))
	}
	selected := strings.TrimSpace(req.ModelID)
	if selected == "" {
		selected = composerCfg.OptimizeModel
	} else if composerCfg.OptimizeModel != "" && selected != composerCfg.OptimizeModel {
		return nil, errors.New(hudLocalizedText(lang, "请求的模型与设置中的提示词优化模型不一致，请刷新后重试", "The requested model differs from the saved optimization model; refresh and retry"))
	}

	opt, err := s.selectedOptimizeOption(appCfg, selected)
	if err != nil {
		return nil, err
	}
	selected = opt.ID
	forceLocalProxy := opt.GroupName == "BYOK"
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

	var account *model.AccountInfo
	var accounts []model.AccountInfo
	var quotas map[string]model.AccountQuotaSnapshot
	var localProxy string
	if forceLocalProxy {
		localProxy = s.localProxyBaseURL()
	} else {
		account, accounts, quotas = s.prepareOptimizeAccounts(opCtx)
	}

	var httpClient *http.Client
	if s.clientRegistry != nil {
		if account != nil {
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
		Text:           rawText,
		Style:          style,
		ModelID:        selected,
		ConversationID: convID,
		Language:       lang,
		Account:        account,
		Accounts:       accounts,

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
				StartedAt: started, DurationMs: time.Since(started).Milliseconds(), ModelID: selected, Err: cause,
			})
		}
		source, message := optimizeActivityError(err, 0)
		log.Printf("[ComposerHUD] 提示词优化失败 (%s): %s", source, message)
		return nil, err
	}
	return out.ToModel(), nil
}

func (s *StudioService) prepareOptimizeAccounts(ctx context.Context) (*model.AccountInfo, []model.AccountInfo, map[string]model.AccountQuotaSnapshot) {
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

		// 若已有立即可用的有效账号，直接跳过过期备选账号的同步续期，避免占用生成请求的时间预算；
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
				refreshed := model.OAuthTokens{
					AccessToken:     newToken,
					ExpiryTimestamp: expiresAt,
				}
				trimmedNew := strings.TrimSpace(newToken)
				if err != nil || trimmedNew == "" || strings.HasPrefix(trimmedNew, "host:") || expiresAt < 0 || store.IsOAuthTokenExpired(refreshed) {
					continue
				}
				committed, err := s.accountStore.UpdateTokensIfUnchanged(acc.ID, expected, refreshed)
				if err != nil {
					log.Printf("[ComposerHUD] 刷新辅助模型凭据保存失败: %v", err)
					continue
				}
				if committed {
					acc.Tokens.AccessToken = newToken
					acc.Tokens.ExpiryTimestamp = expiresAt
				} else {
					var latest *model.AccountInfo
					for _, candidate := range s.accountStore.GetAccounts() {
						if acc.ID != "" && candidate.ID == acc.ID {
							copyCand := candidate
							latest = &copyCand
							break
						}
					}
					if latest != nil {
						acc = *latest
					} else {
						acc.Tokens = model.OAuthTokens{}
					}
				}
				accounts[idx] = acc
			}
			trimmedAccess := strings.TrimSpace(acc.Tokens.AccessToken)
			if trimmedAccess != "" && !strings.HasPrefix(trimmedAccess, "host:") && acc.Tokens.ExpiryTimestamp >= 0 && !store.IsOAuthTokenExpired(acc.Tokens) && primary == nil {
				copyAcc := acc
				primary = &copyAcc
			}
		}
	}

	return primary, accounts, quotas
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
