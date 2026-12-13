package service

import (
	"context"
	"errors"
	"log"
	"os"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/service/internal/hostroute"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

// =========================================================================
// 8. 宿主生态探测与控制 (Host Ecosystem Probing)
// =========================================================================

// GetHosts 扫描并返回宿主环境探测状态
func (s *StudioService) GetHosts() []model.HostDetailedStatus {
	return getHosts(s, false)
}

// RefreshHosts 强制重新扫描宿主环境探测状态（绕过缓存，保证实时一致性）
func (s *StudioService) RefreshHosts() []model.HostDetailedStatus {
	return getHosts(s, true)
}

// getHosts 探测宿主状态；fresh 为 true 时绕过探测缓存（强一致场景）。
func getHosts(s *StudioService, fresh bool) []model.HostDetailedStatus {
	return getHostsContext(s, s.operationContext(), fresh)
}

func syncHostCustomPaths(s *StudioService) {
	if s.hostManager != nil && s.configStore != nil {
		if snap := s.configStore.ReadOnlySnapshot(); snap != nil {
			s.hostManager.SetCustomPaths(snap.CustomHostPaths)
		}
	}
}

func getHostsContext(s *StudioService, ctx context.Context, fresh bool) []model.HostDetailedStatus {
	if s.hostManager == nil {
		return nil
	}
	syncHostCustomPaths(s)
	port := s.gatewayPort()
	var hosts []model.HostDetailedStatus
	var err error
	if fresh {
		hosts, err = s.hostManager.DetectAllFreshContext(ctx, port)
	} else {
		hosts, err = s.hostManager.DetectAllContext(ctx, port)
	}
	if len(hosts) > 0 {
		if err != nil && ctx.Err() == nil {
			log.Printf("[Host] detect: %v", err)
		}
		s.hostRoutes.EnrichAndSync(hosts, port)
		updateObservedHosts(s, hosts)
		return hosts
	}
	if ctx.Err() == nil {
		if fallback := s.hostSup.ObservedSnapshot(); len(fallback) > 0 {
			log.Printf("[Host] detect: %v (fallback to last observed snapshot)", err)
			return fallback
		}
		if err != nil {
			log.Printf("[Host] detect: %v", err)
		}
	}
	return hosts
}

// HostPathExists 判定自定义宿主路径是否真实存在（文件或目录）。
//
// 供设置页在用户手输路径时给三态提示，避免保存后才在探测阶段静默失效。
func (s *StudioService) HostPathExists(targetPath string) bool {
	trimmed := strings.TrimSpace(targetPath)
	if trimmed == "" {
		return false
	}
	_, err := os.Stat(trimmed)
	return err == nil
}

// CheckHostVersions 强制或非强制检测所有宿主组件最新版本
func (s *StudioService) CheckHostVersions(force bool) []model.HostDetailedStatus {
	// 强制刷新时绕过探测缓存，避免拿到上一次采样的版本号做比较。
	hosts := getHosts(s, force)
	if s.hostManager != nil && s.hostManager.GetVersionChecker() != nil {
		versions := make(map[string]string, len(hosts))
		for _, h := range hosts {
			key := string(h.Type)
			if h.Type == model.HostTypeExtension || h.Type == model.HostTypeVSCode {
				key = "extension"
			}
			versions[key] = h.Version
		}
		ctx, cancel := context.WithTimeout(s.operationContext(), 10*time.Second)
		defer cancel()
		results := s.hostManager.GetVersionChecker().CheckAll(ctx, versions, force)
		for i := range hosts {
			key := string(hosts[i].Type)
			if hosts[i].Type == model.HostTypeExtension || hosts[i].Type == model.HostTypeVSCode {
				key = "extension"
			}
			if verInfo, ok := results[key]; ok && verInfo.LatestVersion != "" {
				hosts[i].LatestVersion = verInfo.LatestVersion
				hosts[i].HasUpdate = verInfo.HasUpdate
				hosts[i].RolloutPercent = verInfo.RolloutPercent
				hosts[i].VersionUpdateURL = verInfo.ReleaseURL
			}
		}
		s.hostManager.InvalidateDetectCache()
	}
	return hosts
}

func toHostStatusEvent(item model.HostDetailedStatus, port int) model.HostStatusEvent {
	localKeyActive := item.LocalGeminiApiKeyActive
	return model.HostStatusEvent{
		HostType:                item.Type,
		Name:                    item.Name,
		IsInstalled:             item.IsInstalled,
		InstallPath:             item.InstallPath,
		Version:                 item.Version,
		IsRunning:               item.IsRunning,
		IntegrationState:        string(item.IntegrationState),
		RuntimeRouteState:       string(item.RuntimeRouteState),
		RestartRequired:         item.RestartRequired,
		PassthroughActive:       item.PassthroughActive,
		LocalGeminiApiKeyActive: &localKeyActive,
		LocalGeminiApiKeySource: item.LocalGeminiApiKeySource,
		Port:                    port,
	}
}

func (s *StudioService) currentHostRunningPIDs(ctx context.Context, ht model.HostType) (bool, []int) {
	norm := model.NormalizeCoreHostType(ht)
	if norm == "" || norm == model.HostTypeCLI {
		return false, nil
	}
	if s.hostManager != nil {
		pidHost := ht
		if norm == model.HostTypeExtension {
			pidHost = model.HostTypeExtension
		}
		if pids, err := s.hostManager.FindHostPIDsContext(ctx, pidHost); err == nil {
			pids = hostroute.CloneSortedPIDs(pids)
			return len(pids) > 0, pids
		}
	}
	for _, h := range s.hostSup.ObservedSnapshot() {
		if model.NormalizeCoreHostType(h.Type) == norm {
			pids := hostroute.CloneSortedPIDs(h.PIDs)
			return h.IsRunning || len(pids) > 0, pids
		}
	}
	return false, nil
}

// InjectHostProxy 注入宿主代理配置，并返回本次对运行中宿主的实际生效方式（热切换或待重启生效）。
func (s *StudioService) InjectHostProxy(hostType string) (*model.HostProxyToggleResult, error) {
	start := time.Now()
	port := s.gatewayPort()
	ctx := s.operationContext()
	log.Printf("[Host] inject started host=%s port=%d", hostType, port)
	syncHostCustomPaths(s)
	hotRPC, err := s.hostManager.InjectProxyWithDeliveryContext(ctx, model.HostType(hostType), port)
	if err != nil {
		log.Printf("[Host] inject host=%s port=%d elapsed=%s err=%v", hostType, port, time.Since(start).Round(time.Millisecond), err)
		return nil, err
	}

	norm := model.NormalizeCoreHostType(hostType)
	s.hostRoutes.SetManaged(norm, true)
	running, pids := s.currentHostRunningPIDs(ctx, model.HostType(hostType))

	res := &model.HostProxyToggleResult{
		HostType:           norm,
		IntegrationState:   model.IntegrationManaged,
		RuntimeRouteState:  model.HostRuntimeRouteManaged,
		CanOneClickRestart: norm != "" && norm != model.HostTypeCLI,
	}
	switch {
	case norm == model.HostTypeCLI || !running:
		s.hostRoutes.ClearPendingRestart(norm)
		res.Effect = model.HostToggleEffectConfiguredOffline
	case hotRPC:
		s.hostRoutes.RecordHotRPC(norm, true, port, pids)
		res.Effect = model.HostToggleEffectHotRPC
	case s.hostRoutes.IsGatewayRouted(norm, port, pids):
		s.hostRoutes.ClearPendingRestart(norm)
		res.Effect = model.HostToggleEffectHotManaged
	default:
		s.hostRoutes.MarkPendingRestart(norm)
		res.RuntimeRouteState = model.HostRuntimeRouteRestartRequired
		res.Effect = model.HostToggleEffectRestartRequired
		res.RestartRequired = true
	}

	s.hud.MarkHostIntegrationState(model.HostType(hostType), model.IntegrationManaged, s.proxyServer, s.cdpManager)
	if s.eventBus != nil {
		s.eventBus.EmitHostStatusChanged(model.HostStatusEvent{
			HostType:          norm,
			IsRunning:         running,
			IntegrationState:  model.IntegrationManaged,
			RuntimeRouteState: string(res.RuntimeRouteState),
			RestartRequired:   res.RestartRequired,
			PassthroughActive: false,
			Port:              port,
		})
	}
	log.Printf("[Host] inject host=%s port=%d effect=%s restart=%v elapsed=%s", hostType, port, res.Effect, res.RestartRequired, time.Since(start).Round(time.Millisecond))
	return res, nil
}

// RestoreHostProxy 恢复宿主为直连；若进程仍经由本网关路由则立即切入透明直通实现热生效。
func (s *StudioService) RestoreHostProxy(hostType string) (*model.HostProxyToggleResult, error) {
	start := time.Now()
	port := s.gatewayPort()
	ctx := s.operationContext()
	log.Printf("[Host] restore started host=%s port=%d", hostType, port)
	syncHostCustomPaths(s)
	hotRPC, err := s.hostManager.RestoreProxyWithDeliveryContext(ctx, model.HostType(hostType), port)
	if err != nil {
		log.Printf("[Host] restore host=%s port=%d elapsed=%s err=%v", hostType, port, time.Since(start).Round(time.Millisecond), err)
		return nil, err
	}

	norm := model.NormalizeCoreHostType(hostType)
	s.hostRoutes.SetManaged(norm, false)
	running, pids := s.currentHostRunningPIDs(ctx, model.HostType(hostType))

	res := &model.HostProxyToggleResult{
		HostType:           norm,
		IntegrationState:   model.IntegrationDirect,
		RuntimeRouteState:  model.HostRuntimeRouteDirect,
		CanOneClickRestart: norm != "" && norm != model.HostTypeCLI,
	}
	switch {
	case !running:
		res.Effect = model.HostToggleEffectDirect
	case hotRPC:
		s.hostRoutes.RecordHotRPC(norm, false, port, pids)
		res.Effect = model.HostToggleEffectHotRPC
	case s.hostRoutes.IsGatewayRouted(norm, port, pids):
		res.RuntimeRouteState = model.HostRuntimeRouteDirectPassthrough
		res.Effect = model.HostToggleEffectHotPassthrough
		res.PassthroughActive = true
	default:
		res.RuntimeRouteState = model.HostRuntimeRouteRestartRequired
		res.Effect = model.HostToggleEffectRestartRequired
		res.RestartRequired = true
	}

	s.hud.MarkHostIntegrationState(model.HostType(hostType), model.IntegrationDirect, s.proxyServer, s.cdpManager)
	if s.eventBus != nil {
		s.eventBus.EmitHostStatusChanged(model.HostStatusEvent{
			HostType:          norm,
			IsRunning:         running,
			IntegrationState:  model.IntegrationDirect,
			RuntimeRouteState: string(res.RuntimeRouteState),
			RestartRequired:   res.RestartRequired,
			PassthroughActive: res.PassthroughActive,
			Port:              port,
		})
	}
	log.Printf("[Host] restore host=%s port=%d effect=%s passthrough=%v elapsed=%s", hostType, port, res.Effect, res.PassthroughActive, time.Since(start).Round(time.Millisecond))
	return res, nil
}

func bindHostLaunchProxyResolver(pm *host.ProcessManager, configStore *store.ConfigStore) {
	if pm == nil {
		return
	}
	if configStore == nil {
		pm.SetLaunchProxyEnvResolver(nil)
		return
	}
	pm.SetLaunchProxyEnvResolver(func(ctx context.Context) (string, string) {
		cfg := configStore.Get()
		if !cfg.IsHostLaunchProxyEnvEnabled() {
			return "", ""
		}
		targets := network.ResolveHostLaunchProxyTargets(ctx, cfg.OutboundProxy, cfg.EffectiveGoProxyPort())
		return targets.HTTPProxyURL, targets.HTTPSProxyURL
	})
}

func syncHostLaunchConfig(pm *host.ProcessManager, configStore *store.ConfigStore) {
	if pm == nil {
		pm = host.DefaultProcessManager
	}
	bindHostLaunchProxyResolver(pm, configStore)
	if configStore != nil {
		cfg := configStore.Get()
		pm.SetCustomPaths(cfg.CustomHostPaths)
		pm.SetCustomLaunchArgs(cfg.CustomHostLaunchArgs)
		pm.SetExcludedLaunchInjections(cfg.HostLaunchExcludedInjections)
		pm.SetRemoteDebugLaunch(model.HostTypeApp, model.NormalizeComposerHUDConfig(cfg.ComposerHUD).AutoInject)
	}
}

// ControlHostProcess 真实启动、终止或重启宿主进程
func (s *StudioService) ControlHostProcess(hostType string, action string) (*model.HostControlResult, error) {
	pm := s.processMgr()
	syncHostLaunchConfig(pm, s.configStore)
	res, err := pm.ControlHostProcessContext(s.operationContext(), model.HostType(hostType), action)
	if err == nil {
		norm := model.NormalizeCoreHostType(hostType)
		port := s.gatewayPort()
		switch action {
		case "start", "launch", "restart":
			s.hostRoutes.RecordLaunched(norm, s.hostRoutes.IsManaged(norm), port)
		case "stop", "terminate":
			s.hostRoutes.RecordStopped(norm)
		}
		if s.hostManager != nil {
			s.hostManager.InvalidateDetectCache()
			status := s.hostManager.DetectHost(model.HostType(hostType), port)
			s.hostRoutes.EnrichSingle(&status, port)
			s.hud.RecordObservedHostStatuses([]model.HostDetailedStatus{status}, s.proxyServer, s.cdpManager)
			if s.eventBus != nil {
				s.eventBus.EmitHostStatusChanged(toHostStatusEvent(status, port))
			}
		}
	}
	return res, err
}

// ClearHostLocalGeminiApiKey 显式清除宿主（当前支持 Antigravity App）的本地 Gemini API Key（运行中 LS + 系统凭据），并刷新宿主状态。
func (s *StudioService) ClearHostLocalGeminiApiKey(hostType string) error {
	if s.hostManager == nil {
		return errors.New("宿主管理器不可用")
	}
	syncHostCustomPaths(s)
	ctx := s.operationContext()
	if err := s.hostManager.ClearLocalGeminiAPIKeyContext(ctx, model.HostType(hostType)); err != nil {
		return err
	}
	port := s.gatewayPort()
	status, err := s.hostManager.DetectHostContext(ctx, model.HostType(hostType), port)
	if err != nil && !host.IsOnlyHostAccountProbeError(err) {
		return err
	}
	s.hostRoutes.EnrichSingle(&status, port)
	mergeObservedHosts(s, []model.HostDetailedStatus{status})
	s.hud.RecordObservedHostStatuses([]model.HostDetailedStatus{status}, s.proxyServer, s.cdpManager)
	if s.eventBus != nil {
		s.eventBus.EmitHostStatusChanged(toHostStatusEvent(status, port))
	}
	if status.LocalGeminiApiKeyActive {
		return errors.New("仍检测到本地 Gemini API Key，请在宿主的 Manage API Key 中检查")
	}
	return nil
}

// MigrateSharedHostEnvironment 仅按已有 ownership 收据安全恢复本应用托管的环境变量。
func (s *StudioService) MigrateSharedHostEnvironment() error {
	store := s.ownership()
	err := store.MigrateLegacyEnvironment()
	if err == nil && s.eventBus != nil {
		s.eventBus.EmitHostStatusChanged(model.HostStatusEvent{
			HostType:         "env",
			IntegrationState: "MIGRATED",
			Port:             s.gatewayPort(),
		})
	}
	return err
}
