package service

import (
	"context"

	"maps"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/account"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/quota"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/hud"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/quotas"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// activeQuotaAccounts 只使用网关实际观测到的官方在途会话，不把选号偏好当作活跃证据。
func activeQuotaAccounts(accountStore *store.AccountStore, sessions []model.ActiveSessionNodeState) []model.AccountInfo {
	ids := make(map[string]bool)
	emails := make(map[string]bool)
	for _, session := range sessions {
		if !session.IsOfficial || session.IsRetiring || hud.IsLocalExecutionActionKind(session.ActionKind) {
			continue
		}
		if session.AccountID != "" {
			ids[session.AccountID] = true
		}
		if email := strings.ToLower(strings.TrimSpace(session.AccountEmail)); email != "" {
			emails[email] = true
		}
	}
	if len(ids) == 0 && len(emails) == 0 {
		return nil
	}
	seen := make(map[string]bool)
	var active []model.AccountInfo
	for _, account := range accountStore.AccountsSnapshotReadOnly() {
		if !seen[account.ID] && (ids[account.ID] || emails[strings.ToLower(strings.TrimSpace(account.Profile.Email))]) {
			seen[account.ID] = true
			active = append(active, store.SnapshotAccount(account))
		}
	}
	return active
}

func wireAccountServices(svc *StudioService) {
	wireQuotaAndCatalogServices(svc)
	if svc.accountStore != nil {
		wireHostAndAuthServices(svc)
	}
}

func wireQuotaAndCatalogServices(svc *StudioService) {
	accountStore, eventBus := svc.accountStore, svc.eventBus
	proxyServer, clientRegistry := svc.proxyServer, svc.clientRegistry
	userAgentProvider := svc.officialUserAgentProvider
	quotaFetcher := quota.NewFetcher(svc.identities, func(ctx context.Context, refreshToken string) (string, error) {
		return refreshAccountTokenContext(svc, ctx, refreshToken)
	}, clientRegistry, userAgentProvider)
	if accountStore != nil {
		quotaFetcher.SetProjectIDResolvedCallback(accountStore.UpdateCloudCodeProjectID)
	}
	svc.quotaService = quotas.New(quotaFetcher, accountStore, proxyServer, svc.accountPool, eventBus)
	svc.quotaService.OnRelayEligibilityChanged = svc.enforceRelayAccountCountGuard
	svc.quotaService.OnQuotaCommitted = func(string) {
		svc.hud.EnqueuePush(svc.cdpManager, "")
	}
	svc.quotaService.OnUpstreamOutcome = func(account *model.AccountInfo, err error) {
		observeQuotaUpstreamOutcome(svc, account, err)
	}
	svc.catalogProbe = catalog.NewProbe(clientRegistry, userAgentProvider)
	svc.catalogProbe.SetSourceProvider(func() catalog.Source {
		return officialCatalogSource(svc)
	})
}

func wireQuotaPolling(svc *StudioService) {
	proxyServer := svc.proxyServer
	svc.quotaPoller = quota.NewQuotaPollerWithRefresher(
		svc.quotaService.Refresher,
		svc.accountStore,
		svc.configStore,
		func() []model.AccountInfo {
			if proxyServer == nil || proxyServer.GetInFlightRegistry() == nil {
				return nil
			}
			return activeQuotaAccounts(svc.accountStore, proxyServer.GetInFlightRegistry().GetActiveSessions())
		},
	)
	svc.quotaPoller.SetIdleDetector(func() bool {
		return isQuotaPollerBackgroundIdle(svc, proxyServer, svc.accountStore)
	})
	if proxyServer != nil {
		proxyServer.SetOnTrafficResumed(svc.quotaPoller.Wake)
	}
	svc.quotaService.RefreshStateProvider = svc.quotaPoller.RefreshState
}

func wireHostAndAuthServices(svc *StudioService) {
	accountStore, eventBus := svc.accountStore, svc.eventBus
	clientRegistry := svc.clientRegistry
	svc.hostAccountSync = account.NewHostAccountSyncService(
		svc.systemCredentials,
		accountStore,
		svc.hostManager,
		nil,
		func(_, _ string) {
			svc.enforceRelayAccountCountGuard()
			if eventBus != nil && svc.hostAccountSync != nil {
				eventBus.EmitHostActiveEmailsChanged(svc.hostAccountSync.ActiveHostEmails())
			}
			handleHostActiveAccountChanged(svc)
		},
	)
	if svc.paths != nil {
		svc.hostAccountSync.SetObservedStatePath(svc.paths.HostObservedStateFile())
	}
	if svc.hostManager != nil {
		svc.hostManager.SetObservedHostEmailProvider(svc.hostAccountSync.FallbackRunningHostEmail)
	}

	svc.claudeScreening = auth.NewClaudeScreeningService(auth.ClaudeScreeningDeps{
		Identities:              svc.identities,
		UpdateClaudeStatus:      accountStore.UpdateClaudeStatus,
		UpdateClaudeStatuses:    accountStore.UpdateClaudeStatuses,
		UpdateTokensIfUnchanged: accountStore.UpdateTokensIfUnchanged,
		RefreshAccessToken: func(ctx context.Context, refreshToken string) (string, int64, error) {
			var matchedAcc *model.AccountInfo
			if accountStore != nil && strings.TrimSpace(refreshToken) != "" {
				trimmed := strings.TrimSpace(refreshToken)
				for _, acc := range accountStore.AccountsSnapshotReadOnly() {
					if strings.TrimSpace(acc.Tokens.RefreshToken) == trimmed {
						cp := store.SnapshotAccount(acc)
						matchedAcc = &cp
						break
					}
				}
			}
			return svc.oauthManager.RefreshAccessTokenContext(ctx, refreshToken, matchedAcc, clientRegistry)
		},
		GetQuotaSnapshot:    accountStore.GetQuotaSnapshot,
		ClientRegistry:      clientRegistry,
		UserAgentProvider:   svc.officialUserAgentProvider,
		OnProjectIDResolved: accountStore.UpdateCloudCodeProjectID,
		MarkAccountSuspended: func(accountID, reason string) error {
			if err := accountStore.MarkAccountStatus(accountID, model.AccountStatusError, &reason); err != nil {
				return err
			}
			if eventBus != nil {
				eventBus.EmitAccountListChanged(accountStore.GetAccounts())
			}
			return nil
		},
		OnProgress: func(progress auth.ClaudeScreeningProgress) {
			if eventBus != nil {
				eventBus.EmitClaudeScreeningProgress(progress)
			}
		},
	})

	wireQuotaPolling(svc)
	svc.accountWake = auth.NewAccountWakeRunner(
		svc.identities,
		accountStore,
		clientRegistry,
		func(ctx context.Context, refreshToken string) (string, int64, error) {
			accessToken, err := refreshAccountTokenContext(svc, ctx, refreshToken)
			return accessToken, 0, err
		},
		func() []model.OfficialCatalogModel {
			if svc.catalogProbe != nil {
				return svc.catalogProbe.Models()
			}
			return nil
		},
		func(progress model.AccountWakeProgress) {
			if eventBus != nil {
				eventBus.EmitAccountWakeProgress(progress)
			}
		},
		func() {
			if eventBus != nil {
				eventBus.EmitAccountListChanged(accountStore.GetAccounts())
			}
		},
	)
	svc.accountWake.SetUserAgentProvider(svc.officialUserAgentProvider)
}

func wireTopologyEvents(svc *StudioService) {
	proxyServer, accountStore, eventBus := svc.proxyServer, svc.accountStore, svc.eventBus
	if proxyServer != nil && proxyServer.GetInFlightRegistry() != nil {
		var previousActiveIDs map[string]bool
		proxyServer.GetInFlightRegistry().SetExternalSessionsProvider(func(now time.Time, inFlight []model.ActiveSessionNodeState) []model.ActiveSessionNodeState {
			return hud.CollectLocalRunningTopologySessions(svc.hudDeps(), now, inFlight)
		})
		proxyServer.GetInFlightRegistry().SetBroadcaster(func(sessions []model.ActiveSessionNodeState) {
			if svc.quotaPoller != nil {
				activeIDs := make(map[string]bool)
				for _, account := range activeQuotaAccounts(accountStore, sessions) {
					activeIDs[account.ID] = true
				}
				// 只在账号集合变化时唤醒，不跟随流式指标或退场动画刷新调度器。
				if !maps.Equal(previousActiveIDs, activeIDs) {
					for id := range previousActiveIDs {
						if !activeIDs[id] {
							svc.quotaService.EmitQuotaRefreshState(id)
						}
					}
					for id := range activeIDs {
						if !previousActiveIDs[id] {
							svc.quotaService.EmitQuotaRefreshState(id)
						}
					}
					previousActiveIDs = activeIDs
					svc.quotaPoller.Wake()
				}
			}
			svc.sessions().EnrichActiveSessions(sessions)
			hud.NotifyInFlightHUD(svc.hudDeps(), sessions)
			eventBus.EmitActiveSessions(sessions)
		})
	}
}

const quotaPollerIdleTrafficWindow = 30 * time.Minute

func isQuotaPollerBackgroundIdle(svc *StudioService, proxyServer *proxy.Server, accountStore *store.AccountStore) bool {
	if svc == nil || proxyServer == nil {
		return false
	}
	bridge := svc.desktopHostBridge()
	visibleFn := bridge.HasVisibleSurface
	if visibleFn == nil {
		visibleFn = bridge.IsWindowVisible
	}
	// 非桌面环境或未绑定窗口桥接时不进入挂机降频，避免影响独立测试或无界面服务。
	if visibleFn == nil || visibleFn() {
		return false
	}
	if reg := proxyServer.GetInFlightRegistry(); reg != nil && len(activeQuotaAccounts(accountStore, reg.GetActiveSessions())) > 0 {
		return false
	}
	lastTraffic := proxyServer.LastTrafficTime()
	return !lastTraffic.IsZero() && time.Since(lastTraffic) >= quotaPollerIdleTrafficWindow
}

// refreshAccountQuotaAsync 后台按需刷新单个账号配额，不阻塞当前请求。
// 上游 429 与续签失败后的 401 都走这里：前者校正余量，后者落失效快照并标记账号。
func refreshAccountQuotaAsync(s *StudioService, accountID string, since time.Time) {
	if s == nil || s.quotaService == nil || strings.TrimSpace(accountID) == "" {
		return
	}
	s.spawnBackground(true, false, func(ctx context.Context) {
		_, _ = s.quotaService.RefreshAccountSince(ctx, accountID, since)
	})
}
