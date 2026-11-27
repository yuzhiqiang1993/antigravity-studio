package service

import (
	"context"

	"maps"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host/account"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/quota"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

// activeQuotaAccounts 只使用网关实际观测到的官方在途会话，不把选号偏好当作活跃证据。
func activeQuotaAccounts(accountStore *store.AccountStore, sessions []model.ActiveSessionNodeState) []model.AccountInfo {
	ids := make(map[string]bool)
	emails := make(map[string]bool)
	for _, session := range sessions {
		if !session.IsOfficial || session.IsRetiring || isLocalExecutionActionKind(session.ActionKind) {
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
	userAgentProvider := func() string { return resolveOfficialCloudCodeUserAgent(svc) }
	quotaFetcher := quota.NewFetcher(func(ctx context.Context, refreshToken string) (string, error) {
		return refreshAccountTokenContext(svc, ctx, refreshToken)
	}, clientRegistry, userAgentProvider)
	if accountStore != nil {
		quotaFetcher.SetProjectIDResolvedCallback(accountStore.UpdateCloudCodeProjectID)
	}
	svc.quotaService = NewQuotaService(quotaFetcher, accountStore, proxyServer, svc.accountPool, eventBus)
	svc.quotaService.onRelayEligibilityChanged = svc.enforceRelayAccountCountGuard
	svc.quotaService.onQuotaCommitted = func(string) {
		svc.hud.enqueuePush(svc.cdpManager, "")
	}
	svc.quotaService.onUpstreamOutcome = func(account *model.AccountInfo, err error) {
		observeQuotaUpstreamOutcome(svc, account, err)
	}
	svc.catalogProbe = catalog.NewProbe(userAgentProvider)
	svc.catalogProbe.SetSourceProvider(func() catalog.Source {
		return officialCatalogSource(svc)
	})
}

func wireHostAndAuthServices(svc *StudioService) {
	accountStore, eventBus := svc.accountStore, svc.eventBus
	proxyServer, clientRegistry := svc.proxyServer, svc.clientRegistry
	svc.hostAccountSync = account.NewHostAccountSyncService(
		accountStore,
		svc.hostManager,
		nil,
		func(_, _ string) {
			svc.enforceRelayAccountCountGuard()
			if eventBus != nil && svc.hostAccountSync != nil {
				eventBus.Emit(EventHostActiveEmailsChanged, svc.hostAccountSync.ActiveHostEmails())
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
			return svc.oauthFlowManager().RefreshAccessTokenContext(ctx, refreshToken, matchedAcc, clientRegistry)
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
				eventBus.Emit(EventClaudeScreeningProgress, progress)
			}
		},
	})

	svc.quotaPoller = quota.NewQuotaPollerWithRefresher(
		svc.quotaService.refresher,
		accountStore,
		svc.configStore,
		func() []model.AccountInfo {
			if proxyServer == nil || proxyServer.GetInFlightRegistry() == nil {
				return nil
			}
			return activeQuotaAccounts(accountStore, proxyServer.GetInFlightRegistry().GetActiveSessions())
		},
	)
	svc.quotaPoller.SetIdleDetector(func() bool {
		return isQuotaPollerBackgroundIdle(svc, proxyServer, accountStore)
	})
	if proxyServer != nil {
		proxyServer.SetOnTrafficResumed(svc.quotaPoller.Wake)
	}
	svc.quotaService.refreshStateProvider = svc.quotaPoller.RefreshState

	svc.accountWake = auth.NewAccountWakeRunner(
		accountStore,
		clientRegistry,
		func(refreshToken string) (string, int64, error) {
			accessToken, err := refreshAccountToken(svc, refreshToken)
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
	svc.accountWake.SetRefreshContext(func(ctx context.Context, refreshToken string) (string, int64, error) {
		accessToken, err := refreshAccountTokenContext(svc, ctx, refreshToken)
		return accessToken, 0, err
	})
	svc.accountWake.SetUserAgentProvider(svc.officialUserAgentProvider)
}

func wireTopologyEvents(svc *StudioService) {
	proxyServer, accountStore, eventBus := svc.proxyServer, svc.accountStore, svc.eventBus
	if proxyServer != nil && proxyServer.GetInFlightRegistry() != nil {
		var previousActiveIDs map[string]bool
		proxyServer.GetInFlightRegistry().SetExternalSessionsProvider(func(now time.Time, inFlight []model.ActiveSessionNodeState) []model.ActiveSessionNodeState {
			return collectLocalRunningTopologySessions(svc, now, inFlight)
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
			enrichActiveSessionsTitles(svc, sessions)
			notifyInFlightHUD(svc, sessions)
			eventBus.Emit(EventTopology, sessions)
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
