package service

import (
	"log"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/requestctx"
)

func wireProxyRouting(svc *StudioService) {
	proxyServer, clientRegistry := svc.proxyServer, svc.clientRegistry
	if proxyServer != nil {
		if clientRegistry != nil {
			proxyServer.SetClientRegistry(clientRegistry)
		}
		upstream := svc.upstream()
		proxyServer.SetOfficialCatalogSourceProvider(upstream.Source)
		proxyServer.SetOfficialCatalogSync(upstream.Ensure)
		proxyServer.SetCatalogProbe(svc.catalogProbe)
		proxyServer.SetCustomRuntimeModelReconciler(upstream.PersistRuntimeIDs)
		proxyServer.SetTokenRefresher(svc.oauthManager.RefreshAccessTokenContext)
		tracker := svc.portHostTracker
		proxyServer.SetClientSourceResolver(requestctx.ClientSourceDetectors{
			IsKnownVsCodeSessionFn: svc.vsCodeSessionHelper.IsKnownVsCodeSession,
			ResolvePortClientFn:    tracker.ResolveClient,
			ResolveConnClientFn: func(remote, local string) string {
				var paths map[string]string
				if cfg := svc.configStore.ReadOnlySnapshot(); cfg != nil {
					paths = cfg.CustomHostPaths
				}
				return tracker.ResolveConnClientWithPaths(remote, local, paths)
			},
		})
		proxyServer.SetHostDirectPassthroughChecker(svc.hostRoutes.IsHostDirectPassthrough)
		proxyServer.SetOnObservedHostTraffic(svc.hosts().ObserveTraffic)
	}
}

func wireHostAccountProviders(svc *StudioService) {
	if svc.hostAccountSync == nil {
		return
	}
	accounts := svc.accounts()
	if server := svc.proxyServer; server != nil {
		server.SetHostActiveEmailProvider(accounts.ProxyHostEmail)
		server.SetActiveHostEmailsProvider(accounts.HostEmails)
		server.SetOnObservedHostAccount(svc.hostAccountSync.RecordObservedHostEmail)
		server.SetTokenEmailResolver(svc.oauthManager.ResolveUserEmailContext)
	}
	if svc.accountPool != nil && svc.accountStore != nil {
		svc.accountPool.SetActiveHostIDsProvider(accounts.HostIDs)
	}
}

func initializeProxyCatalog(svc *StudioService) {
	proxyServer := svc.proxyServer
	svc.hostEnv().LoadCachedVersions(svc.identities)
	if proxyServer != nil {
		proxyServer.SetParentSessionResolver(svc.parentSessionResolver)
		proxyServer.SetSubagentIdentityResolver(svc.subagentIdentityResolver)
		proxyServer.SetQuotaRefreshTrigger(func(accountID string, since time.Time) {
			refreshAccountQuotaAsync(svc, accountID, since)
		})
		upstream := svc.upstream()
		proxyServer.SetOnOfficialCatalogUpdated(upstream.ProxyCatalogUpdated)
		proxyServer.SetOnOfficialHostBuildUpdated(upstream.HostBuildUpdated)
		proxyServer.SetOnUpstreamHealthSignal(upstream.ObserveProxy)
		proxyServer.SetOfficialCatalogHostProvider(func() model.HostType {
			return svc.hostEnv().CatalogHost()
		})
		if _, err := svc.pricing.Reload(); err != nil {
			log.Printf("[Pricing] 初始化计价失败: %v", err)
		}
	}
}
