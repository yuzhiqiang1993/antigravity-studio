package service

import (
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/hostops"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/hostroute"
)

func (s *StudioService) hostEnv() *hostroute.Environment {
	if s == nil {
		return nil
	}
	if s.hostEnvSvc != nil {
		return s.hostEnvSvc
	}
	return s.buildHostEnvironment()
}

func (s *StudioService) buildHostEnvironment() *hostroute.Environment {
	if s == nil {
		return nil
	}
	return &hostroute.Environment{
		Automatic: s.automaticTasks, Manager: s.hostManager, Config: s.configStore,
		Clients: s.clientRegistry, Supervisor: &s.hostSup, Tasks: &s.lifecycle,
	}
}

func (s *StudioService) hosts() *hostops.Service {
	if s == nil {
		return nil
	}
	if s.hostsSvc != nil {
		return s.hostsSvc
	}
	return s.buildHostsService()
}

func (s *StudioService) buildHostsService() *hostops.Service {
	if s == nil {
		return nil
	}
	h := &hostops.Service{
		Environment: s.hostEnv(), Routes: &s.hostRoutes, Processes: s.processManager, Ownership: s.ownershipStore,
		HUD: &s.hud, CDP: s.cdpManager, Proxy: s.proxyServer, GatewayPort: s.gatewayPort,
		Catalog: s.upstream(), Probe: func() network.OutboundProbe { return s.netOps().OutboundProbe() },
		UpdateConfig:           s.updateConfig,
		OnHostExperimentsSaved: func() { s.themeManager().SyncInstalledHostThemeLabels() },
	}
	if s.eventBus != nil {
		h.Emit = s.eventBus.EmitHostStatusChanged
	}
	return h
}

// GetHosts 扫描并返回宿主环境探测状态
func (s *StudioService) GetHosts() []model.HostDetailedStatus {
	return s.hosts().GetHosts()
}

// RefreshHosts 强制重新扫描宿主环境探测状态（绕过缓存，保证实时一致性）
func (s *StudioService) RefreshHosts() []model.HostDetailedStatus {
	return s.hosts().RefreshHosts()
}

// HostPathExists 判定自定义宿主路径是否真实存在（文件或目录）。
//
// 供设置页在用户手输路径时给三态提示，避免保存后才在探测阶段静默失效。
func (s *StudioService) HostPathExists(targetPath string) bool {
	return s.hosts().HostPathExists(targetPath)
}

// CheckHostVersions 强制或非强制检测所有宿主组件最新版本
func (s *StudioService) CheckHostVersions(force bool) []model.HostDetailedStatus {
	return s.hosts().CheckHostVersions(force)
}

// InjectHostProxy 注入宿主代理配置，并返回本次对运行中宿主的实际生效方式（热切换或待重启生效）。
func (s *StudioService) InjectHostProxy(hostType string) (*model.HostProxyToggleResult, error) {
	return s.hosts().InjectHostProxy(hostType)
}

// RestoreHostProxy 恢复宿主为直连；若进程仍经由本网关路由则立即切入透明直通实现热生效。
func (s *StudioService) RestoreHostProxy(hostType string) (*model.HostProxyToggleResult, error) {
	return s.hosts().RestoreHostProxy(hostType)
}

// ControlHostProcess 真实启动、终止或重启宿主进程
func (s *StudioService) ControlHostProcess(hostType string, action string) (*model.HostControlResult, error) {
	return s.hosts().ControlHostProcess(hostType, action)
}

// ClearHostLocalGeminiApiKey 显式清除宿主（当前支持 Antigravity App）的本地 Gemini API Key（运行中 LS + 系统凭据），并刷新宿主状态。
func (s *StudioService) ClearHostLocalGeminiApiKey(hostType string) error {
	return s.hosts().ClearHostLocalGeminiApiKey(hostType)
}

// MigrateSharedHostEnvironment 仅按已有 ownership 收据安全恢复本应用托管的环境变量。
func (s *StudioService) MigrateSharedHostEnvironment() error {
	return s.hosts().MigrateSharedHostEnvironment()
}

// GetHostExperimentsStatus 返回本地网关对宿主实验接口的拦截统计与当前覆写配置摘要。
func (s *StudioService) GetHostExperimentsStatus() model.HostExperimentsStatus {
	return s.hosts().GetHostExperimentsStatus()
}

// SaveHostExperimentsConfig 校验并原子保存宿主实验标志覆写配置。
func (s *StudioService) SaveHostExperimentsConfig(cfg model.HostExperimentsConfig) error {
	return s.hosts().SaveHostExperimentsConfig(cfg)
}

// GetHostLaunchPreview 返回通过 Studio 启动指定宿主时将自动附加的命令行参数与环境变量预览。
func (s *StudioService) GetHostLaunchPreview(hostType string) (*model.HostLaunchPreview, error) {
	return s.hosts().GetHostLaunchPreview(hostType)
}

// VerifyHostLaunchConfig 对通过 Studio 启动宿主时的路径、参数、回环放行、透传代理和 Google OAuth 认证链路执行一键真实探测。
// hostType 为空时执行网络页的全局透传环境校验；非空时同时校验该宿主的安装路径和自定义参数。
func (s *StudioService) VerifyHostLaunchConfig(hostType string) (*model.HostLaunchVerificationResult, error) {
	return s.hosts().VerifyHostLaunchConfig(hostType)
}

// PrepareHostLaunch 在从 Studio 启动或重启宿主前执行官方模型目录实时校验，
// 防止因代理节点不可用或地区受限导致宿主启动后注入缺失或错误的模型列表。
func (s *StudioService) PrepareHostLaunch(hostType string) model.HostLaunchPreflightResult {
	return s.hosts().PrepareHostLaunch(hostType)
}
