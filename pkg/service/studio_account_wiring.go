package service

import (
	"context"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host/account"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/quota"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/hostroute"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/hud"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/quotas"
)

func wireAccountServices(svc *StudioService) {
	wireQuotaAndCatalogServices(svc)
	if svc.accountStore != nil {
		wireHostAndAuthServices(svc)
	}
}

func (s *StudioService) newAccountSwitchCoordinator() *account.AccountSwitchCoordinator {
	// 协调器在构造时复制宿主路径，每次切号都要先同步最新启动配置。
	hostroute.SyncLaunchConfig(s.processManager, s.configStore)
	return account.NewAccountSwitchCoordinator(s.accountStore, s.clientRegistry, s.oauthManager, s.processManager, s.ownershipStore, s.systemCredentials)
}

// 筛查和唤醒只读当前来源的可见模型，各自构造候选后再排序。
func (s *StudioService) visibleOfficialModels() []model.OfficialCatalogModel {
	if s.catalogProbe == nil {
		return nil
	}
	return s.catalogProbe.Snapshot().Models
}

func wireQuotaAndCatalogServices(svc *StudioService) {
	accountStore, eventBus := svc.accountStore, svc.eventBus
	proxyServer, clientRegistry := svc.proxyServer, svc.clientRegistry
	userAgentProvider := svc.officialUserAgentProvider
	quotaFetcher := quota.NewFetcher(svc.identities, func(ctx context.Context, refreshToken string) (string, error) {
		return svc.accounts().RefreshToken(ctx, refreshToken)
	}, clientRegistry, userAgentProvider)
	if accountStore != nil {
		quotaFetcher.SetProjectIDResolvedCallback(accountStore.UpdateCloudCodeProjectID)
	}
	svc.quotaService = quotas.New(quotaFetcher, accountStore, proxyServer, svc.accountPool, eventBus)
	svc.quotaService.OnRelayEligibilityChanged = svc.enforceRelayAccountCountGuard
	svc.quotaService.OnQuotaCommitted = func(accountID string) {
		svc.hud.EnqueuePush(svc.cdpManager, "")
		if svc.reports.QuotaValue != nil {
			svc.reports.QuotaValue.NotifyQuotaCommitted(accountID)
		}
	}
	svc.catalogProbe = catalog.NewProbe(clientRegistry, userAgentProvider)
	upstream := svc.upstream()
	svc.quotaService.OnUpstreamOutcome = upstream.ObserveQuota
	svc.catalogProbe.SetSourceProvider(upstream.Source)
}

func wireQuotaPolling(svc *StudioService) {
	proxyServer := svc.proxyServer
	svc.quotaPoller = quota.NewQuotaPollerWithRefresher(
		svc.quotaService.Refresher,
		svc.accountStore,
		svc.configStore,
		svc.quotaService.PollingAccounts,
	)
	svc.quotaPoller.SetIdleDetector(func() bool {
		bridge := svc.desktopHostBridge()
		visible := bridge.HasVisibleSurface
		if visible == nil {
			visible = bridge.IsWindowVisible
		}
		return svc.quotaService.BackgroundIdle(visible)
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
			svc.upstream().HostAccountChanged()
		},
	)
	if svc.paths != nil {
		svc.hostAccountSync.SetObservedStatePath(svc.paths.HostObservedStateFile())
	}
	if svc.hostManager != nil {
		svc.hostManager.SetObservedHostEmailProvider(svc.hostAccountSync.FallbackRunningHostEmail)
	}

	accounts := svc.accounts()
	svc.claudeScreening = auth.NewClaudeScreeningService(auth.ClaudeScreeningDeps{
		Identities:              svc.identities,
		UpdateClaudeStatus:      accountStore.UpdateClaudeStatus,
		UpdateClaudeStatuses:    accountStore.UpdateClaudeStatuses,
		UpdateTokensIfUnchanged: accountStore.UpdateTokensIfUnchanged,
		RefreshAccessToken:      accounts.RefreshForScreening,
		GetQuotaSnapshot:        accountStore.GetQuotaSnapshot,
		ClientRegistry:          clientRegistry,
		UserAgentProvider:       svc.officialUserAgentProvider,
		OnProjectIDResolved:     accountStore.UpdateCloudCodeProjectID,
		MarkAccountSuspended:    accounts.MarkSuspended,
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
			accessToken, err := svc.accounts().RefreshToken(ctx, refreshToken)
			return accessToken, 0, err
		},
		svc.visibleOfficialModels,
		func(progress model.AccountWakeProgress) {
			if eventBus != nil {
				eventBus.EmitAccountWakeProgress(progress)
			}
		},
		func() {
			if eventBus != nil {
				eventBus.EmitAccountListChanged(accountStore.AccountsSnapshotReadOnly())
			}
		},
	)
	svc.accountWake.SetUserAgentProvider(svc.officialUserAgentProvider)
}

func wireTopologyEvents(svc *StudioService) {
	proxyServer, eventBus := svc.proxyServer, svc.eventBus
	if proxyServer != nil && proxyServer.GetInFlightRegistry() != nil {
		observe := svc.quotaService.ActivityObserver()
		proxyServer.GetInFlightRegistry().SetExternalSessionsProvider(func(now time.Time, inFlight []model.ActiveSessionNodeState) []model.ActiveSessionNodeState {
			return hud.CollectLocalRunningTopologySessions(svc.hudDeps(), now, inFlight)
		})
		proxyServer.GetInFlightRegistry().SetBroadcaster(func(sessions []model.ActiveSessionNodeState) {
			if svc.quotaPoller != nil {
				observe(sessions, svc.quotaPoller.Wake)
			}
			svc.sessions().EnrichActiveSessions(sessions)
			hud.NotifyInFlightHUD(svc.hudDeps(), sessions)
			eventBus.EmitActiveSessions(sessions)
		})
	}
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
