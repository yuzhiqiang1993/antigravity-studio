package service

import (
	"context"
	"log"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/requestctx"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func wireProxyRouting(svc *StudioService) {
	proxyServer, clientRegistry := svc.proxyServer, svc.clientRegistry
	if proxyServer != nil {
		if clientRegistry != nil {
			proxyServer.SetClientRegistry(clientRegistry)
		}
		proxyServer.SetOfficialCatalogSourceProvider(func() catalog.Source {
			return officialCatalogSource(svc)
		})
		proxyServer.SetOfficialCatalogSync(func(ctx context.Context) error {
			return ensureOfficialCatalog(svc, ctx)
		})
		proxyServer.SetCatalogProbe(svc.catalogProbe)
		proxyServer.SetCustomRuntimeModelReconciler(func(officialIDs map[string]bool) error {
			return persistCustomRuntimeModelIDs(svc, officialIDs)
		})
		proxyServer.SetTokenRefresher(func(ctx context.Context, refreshToken string, acc *model.AccountInfo, cr *network.Registry) (string, int64, error) {
			return svc.oauthFlowManager().RefreshAccessTokenContext(ctx, refreshToken, acc, cr)
		})
		tracker := svc.portTracker()
		proxyServer.SetClientSourceResolver(requestctx.ClientSourceDetectors{
			IsKnownVsCodeSessionFn: svc.vsCodeHelper().IsKnownVsCodeSession,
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
		proxyServer.SetOnObservedHostTraffic(func(hostType model.HostType) {
			port := svc.gatewayPort()
			if svc.hostRoutes.ObserveGatewayTraffic(hostType, port) {
				if svc.hostManager != nil {
					svc.hostManager.InvalidateDetectCache()
				}
				if svc.eventBus != nil {
					svc.eventBus.EmitHostStatusChanged(model.HostStatusEvent{
						HostType:          hostType,
						IsRunning:         true,
						IntegrationState:  model.IntegrationManaged,
						RuntimeRouteState: model.HostRuntimeRouteManaged,
						RestartRequired:   false,
						PassthroughActive: false,
						Port:              port,
					})
				}
			}
		})
	}
}

// app_cli 是展示用聚合值，不是任何一个宿主的凭据来源。
func proxyHostActiveEmail(emails map[string]string, clientSource string) string {
	hostType := model.NormalizeOfficialCatalogHostType(clientSource)
	if hostType == "" {
		return ""
	}
	if hostType == model.HostTypeExtension {
		hostType = model.HostTypeVSCode
	}
	return strings.TrimSpace(emails[hostType])
}

func wireHostAccountProviders(svc *StudioService) {
	proxyServer, accountPool, accountStore := svc.proxyServer, svc.accountPool, svc.accountStore
	if proxyServer != nil && svc.hostAccountSync != nil {
		hostAccountSync := svc.hostAccountSync
		proxyServer.SetHostActiveEmailProvider(func(clientSource string) string {
			return proxyHostActiveEmail(hostAccountSync.ActiveHostEmails(), clientSource)
		})
		proxyServer.SetActiveHostEmailsProvider(func() []string {
			emails := hostAccountSync.ActiveHostEmails()
			return []string{emails[model.HostTypeIDE], emails[model.HostTypeApp], emails[model.HostTypeCLI], emails[model.HostTypeVSCode]}
		})
		proxyServer.SetOnObservedHostAccount(hostAccountSync.RecordObservedHostEmail)
		proxyServer.SetTokenEmailResolver(svc.oauthFlowManager().ResolveUserEmailContext)
	}

	// 备用候选预览与真实选号共用同一份「其它宿主登录账号」证据，避免界面显示
	// 一个实际不会被选中的候选。账号池在此处才拿到宿主同步服务，故用 Option 后置注入。
	if accountPool != nil && svc.hostAccountSync != nil && accountStore != nil {
		hostAccountSync := svc.hostAccountSync
		accountPool.SetActiveHostIDsProvider(func() []string {
			emails := hostAccountSync.ActiveHostEmails()
			accounts := accountStore.AccountsSnapshotReadOnly()
			if len(accounts) == 0 {
				return nil
			}
			var ids []string
			seen := make(map[string]bool, 4)
			for _, email := range []string{emails[model.HostTypeIDE], emails[model.HostTypeApp], emails[model.HostTypeCLI], emails[model.HostTypeVSCode]} {
				email = strings.TrimSpace(email)
				if email == "" {
					continue
				}
				for _, acc := range accounts {
					if acc.ID == "" || seen[acc.ID] {
						continue
					}
					if strings.EqualFold(acc.Profile.Email, email) {
						seen[acc.ID] = true
						ids = append(ids, acc.ID)
					}
				}
			}
			return ids
		})
	}
}

func initializeProxyCatalog(svc *StudioService) {
	proxyServer := svc.proxyServer
	// 非测试隔离模式下，启动期同步探测本机磁盘真实安装的宿主版本（不扫进程表、不发外网），
	// 并仅当磁盘缓存中的 build_cl 与当前真实安装版本一致时才复用，防旧版本 CL 污染。
	installedVersions := make(map[string]string, 4)
	if !shouldSkipAutoBackgroundTasks() {
		for _, h := range detectLocalInstalledHosts(svc, svc.operationContext()) {
			if h.IsInstalled && strings.TrimSpace(h.Version) != "" {
				key := string(model.NormalizeOfficialCatalogHostType(h.Type))
				if key != "" && installedVersions[key] == "" {
					installedVersions[key] = strings.TrimSpace(h.Version)
				}
			}
		}
	}
	if reg := store.DefaultOfficialIdentityRegistry(); reg != nil {
		if ver, cl := reg.CloudCodeHostBuild(); ver != "" || cl != "" {
			if appInstalled := installedVersions[string(model.HostTypeApp)]; appInstalled == "" || appInstalled == ver {
				network.AdvanceCloudCodeHostBuild(ver, cl)
			}
		}
		for hostKey, entry := range reg.CloudCodeHostBuilds() {
			if instVer := installedVersions[hostKey]; instVer != "" && entry.Version != instVer {
				continue
			}
			network.AdvanceHostBuildProfile(hostKey, entry.Subclient, entry.Version, entry.BuildCL)
		}
	}
	if proxyServer != nil {
		proxyServer.SetParentSessionResolver(svc.parentSessionResolver)
		proxyServer.SetSubagentIdentityResolver(svc.subagentIdentityResolver)
		proxyServer.SetQuotaRefreshTrigger(func(accountID string, since time.Time) {
			refreshAccountQuotaAsync(svc, accountID, since)
		})
		proxyServer.SetOnOfficialCatalogUpdated(func(rawBody, accountID string) {
			handleProxyOfficialCatalogUpdated(svc, rawBody, accountID)
		})
		proxyServer.SetOnOfficialHostBuildUpdated(func(version, buildCL string) {
			handleOfficialHostBuildUpdated(svc, version, buildCL)
		})
		proxyServer.SetOnUpstreamHealthSignal(func(sig proxy.UpstreamHealthSignal) {
			handleProxyUpstreamHealthSignal(svc, sig)
		})
		proxyServer.SetOfficialCatalogHostProvider(func() model.HostType {
			return effectiveOfficialCatalogHost(svc)
		})
		if _, err := pricingSnapshot(svc); err != nil {
			log.Printf("[Pricing] 初始化计价失败: %v", err)
		}
	}
}
