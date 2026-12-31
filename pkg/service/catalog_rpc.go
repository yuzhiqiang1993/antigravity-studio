package service

import (
	"context"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/catalogmgr"
)

func (s *StudioService) catalogResolver() catalogmgr.Resolver {
	return catalogmgr.Resolver{
		State: &s.officialCatalog, Accounts: s.accountStore, Config: s.configStore,
		Hosts: &s.hostSup, Profiles: s.clientRegistry.Hosts(), ActiveEmails: s.GetHostActiveEmails,
	}
}

func (s *StudioService) upstream() *catalogmgr.Service {
	if s == nil {
		return nil
	}
	if s.upstreamSvc != nil {
		return s.upstreamSvc
	}
	return s.buildUpstreamService()
}

func (s *StudioService) buildUpstreamService() *catalogmgr.Service {
	if s == nil {
		return nil
	}
	upstream := &catalogmgr.Service{
		Resolver: s.catalogResolver(),
		Paths:    s.paths, Tasks: &s.lifecycle, Clients: s.clientRegistry, Probe: s.catalogProbe, Identities: s.identities, Prices: &s.pricing,
		Automatic: s.automaticTasks, GatewayPort: s.gatewayPort, Notify: s.notifyDesktop,
		PrimeHost:    func() { s.hostEnv().CatalogHost() },
		ProbeContext: func() network.OutboundProbe { return s.netOps().OutboundProbe() },
		CanNotify:    func() bool { return canSendBackgroundDesktopNotice(s) },
		RefreshToken: func(ctx context.Context, token string) (string, error) {
			return s.accounts().RefreshToken(ctx, token)
		},
		UpdateConfig: s.updateConfigAndWakePoller,
		PushHUD:      func() { s.hud.EnqueuePush(s.cdpManager, "") },
	}
	if s.quotaPoller != nil {
		upstream.QueueQuota = s.quotaPoller.QueueCatalogRefresh
	}
	if s.eventBus != nil {
		upstream.Events = s.eventBus
	}
	return upstream
}

func canSendBackgroundDesktopNotice(s *StudioService) bool {
	bridge := s.desktopHostBridge()
	if bridge.IsWindowVisible != nil {
		return !bridge.IsWindowVisible()
	}
	if bridge.DesktopNotifier != nil {
		return !s.isMainWindowVisible()
	}
	return false
}

// SetOfficialCatalogHost 更新模型配置中使用的官方宿主（auto/app/cli/extension/ide）。
func (s *StudioService) SetOfficialCatalogHost(host string) error {
	return s.upstream().SetOfficialCatalogHost(host)
}

// SyncOfficialModels 从 Google 官方 CloudCode PA 端点真实拉取官方模型目录
//
//   - 使用所选账号或所选宿主当前登录账号的凭据（含 token 自动续期）；
//   - 调用 `/v1internal:loadCodeAssist` 取 projectId；
//   - 调用 `/v1internal:fetchAvailableModels` 拉取并解析官方模型；
//   - 成功后广播事件，让前端刷新模型矩阵并持久化到本地磁盘快照缓存。
func (s *StudioService) SyncOfficialModels() error {
	return s.upstream().SyncOfficialModels()
}

// EnsureOfficialCatalog 确保当前所选宿主与账号对应的官方模型目录已就绪（命中内存或同源磁盘缓存时零请求返回）。
func (s *StudioService) EnsureOfficialCatalog() error {
	return s.upstream().EnsureOfficialCatalog()
}

// SetOfficialCatalogAccount 选择官方目录账号；空字符串使用所选宿主当前登录账号。
func (s *StudioService) SetOfficialCatalogAccount(accountID string) error {
	return s.upstream().SetOfficialCatalogAccount(accountID)
}

// GetUpstreamHealth 返回当前上游节点与官方模型目录健康状态快照。
func (s *StudioService) GetUpstreamHealth() model.UpstreamHealthStatus {
	return s.upstream().GetUpstreamHealth()
}

// RetryUpstreamSync 刷新系统代理缓存并驱逐空闲连接后，重新同步官方模型目录并返回最新节点健康状态。
func (s *StudioService) RetryUpstreamSync() model.UpstreamHealthStatus {
	return s.upstream().RetryUpstreamSync()
}
