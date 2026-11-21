package service

import (
	"context"
	"log"
	"os"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// hostReconcileInterval 接管对账间隔。
//
// 每次对账都要枚举进程，代价不低；只用于抢住 Language Server 自行重启后的漏网场景。
const hostReconcileInterval = 30 * time.Second

// =========================================================================
// 8. 宿主生态探测与控制 (Host Ecosystem Probing)
// =========================================================================

// GetHosts 扫描并返回宿主环境探测状态
func (s *StudioService) GetHosts() []model.HostDetailedStatus {
	return s.getHosts(false)
}

// RefreshHosts 强制重新扫描宿主环境探测状态（绕过缓存，保证实时一致性）
func (s *StudioService) RefreshHosts() []model.HostDetailedStatus {
	return s.getHosts(true)
}

// getHosts 探测宿主状态；fresh 为 true 时绕过探测缓存（强一致场景）。
func (s *StudioService) getHosts(fresh bool) []model.HostDetailedStatus {
	return s.getHostsContext(s.operationContext(), fresh)
}

func (s *StudioService) syncHostCustomPaths() {
	if s.hostManager != nil && s.configStore != nil {
		s.hostManager.SetCustomPaths(s.configStore.Get().CustomHostPaths)
	}
}

func (s *StudioService) getHostsContext(ctx context.Context, fresh bool) []model.HostDetailedStatus {
	if s.hostManager == nil {
		return nil
	}
	s.syncHostCustomPaths()
	port := s.gatewayPort()
	var hosts []model.HostDetailedStatus
	var err error
	if fresh {
		hosts, err = s.hostManager.DetectAllFreshContext(ctx, port)
	} else {
		hosts, err = s.hostManager.DetectAllContext(ctx, port)
	}
	if err != nil && ctx.Err() == nil {
		log.Printf("[Host] detect: %v", err)
	}
	if len(hosts) > 0 {
		s.updateObservedHosts(hosts)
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
	hosts := s.getHosts(force)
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

// startHostWatcher 启动宿主状态监视：仅在安装/运行/接管状态变化时广播事件。
func (s *StudioService) startHostWatcher() {
	if s == nil {
		return
	}
	s.startHostWatcherWithParent(s.operationContext())
}

func (s *StudioService) startHostWatcherWithParent(parent context.Context) {
	if s == nil || s.proxyServer == nil || s.lifecycle.isClosed() {
		return
	}
	s.hostSup.mu.Lock()
	defer s.hostSup.mu.Unlock()
	if s.hostSup.watcher != nil {
		return
	}
	ctx, cancel := context.WithCancel(parent)
	s.hostSup.watcherCancel = cancel
	s.hostSup.watcher = host.NewHostWatcherWithContext(
		func(ctx context.Context) []model.HostDetailedStatus {
			hosts := s.getHostsContext(ctx, false)
			s.recordObservedHostStatuses(hosts)
			return hosts
		},
		3*time.Second,
		func(ctx context.Context, changed []model.HostDetailedStatus) {
			s.recordObservedHostStatuses(changed)
			s.mergeObservedHosts(changed)
			if s.eventBus == nil {
				return
			}
			port := s.proxyServer.GetActualPort()
			for _, item := range changed {
				log.Printf("[Host] watch host=%s state=%s config=%s running=%v", item.Type, item.IntegrationState, item.ConfigurationState, item.IsRunning)
				// 宿主（及其 Language Server）重新启动后，接管必须重新下发，
				// 否则界面显示已接管、请求实际仍直连官方。
				if item.IsRunning && item.IntegrationState == "MANAGED" && port > 0 {
					s.rebroadcastHostIntegrations(ctx, port)
				}
				if ctx.Err() != nil {
					return
				}
				s.eventBus.EmitHostStatusChanged(model.HostStatusEvent{
					HostType:         item.Type,
					Name:             item.Name,
					IsInstalled:      item.IsInstalled,
					InstallPath:      item.InstallPath,
					Version:          item.Version,
					IsRunning:        item.IsRunning,
					IntegrationState: string(item.IntegrationState),
					Port:             port,
				})
			}
		},
	)
	s.hostSup.watcher.StartContext(ctx)

	// 启动后按已有接管收据重新下发端点，并开启周期性对账：
	// 接管是运行时状态，重启后只剩收据，必须主动补齐，否则界面显示已接管、实际直连。
	reapplyDone := make(chan struct{})
	s.hostSup.reapplyDone = reapplyDone
	s.lifecycle.goTracked(func() {
		defer close(reapplyDone)
		s.reapplyHostIntegrations(ctx)
	})
	s.startHostReconcilerLocked(ctx)
}

// startHostReconcilerLocked 启动接管的周期性对账；调用方持有 hostSup.mu。
func (s *StudioService) startHostReconcilerLocked(ctx context.Context) {
	if s.hostSup.watcher == nil || s.hostSup.reconcilerStop != nil {
		return
	}
	stop := make(chan struct{})
	done := make(chan struct{})
	s.hostSup.reconcilerStop = stop
	s.hostSup.reconcilerDone = done
	s.lifecycle.goTracked(func() {
		defer close(done)
		ticker := time.NewTicker(hostReconcileInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-stop:
				return
			case <-ticker.C:
				port := s.gatewayPort()
				if port <= 0 {
					continue
				}
				managed := false
				for _, h := range s.getHostsContext(ctx, false) {
					if h.IsRunning && h.IntegrationState == "MANAGED" {
						managed = true
						break
					}
				}
				if managed {
					s.rebroadcastHostIntegrations(ctx, port)
				}
			}
		}
	})
}

// reapplyHostIntegrations 在启动后按已有接管收据重新下发端点。
func (s *StudioService) reapplyHostIntegrations(ctx context.Context) {
	if s.hostManager == nil || s.proxyServer == nil {
		return
	}
	s.syncHostCustomPaths()
	port := s.gatewayPort()
	if err := s.hostManager.ReapplyActiveIntegrationsContext(ctx, port); err != nil && ctx.Err() == nil {
		log.Printf("[Host] reapply integrations: %v", err)
	}

	for i := 0; i < 20; i++ {
		if ctx.Err() != nil || s.rebroadcastHostIntegrations(ctx, port) > 0 {
			return
		}
		timer := time.NewTimer(500 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func (s *StudioService) rebroadcastHostIntegrations(ctx context.Context, port int) int {
	s.syncHostCustomPaths()
	count, err := s.hostManager.RebroadcastActiveIntegrationsContext(ctx, port)
	if err != nil && ctx.Err() == nil {
		log.Printf("[Host] rebroadcast integrations: %v", err)
	}
	return count
}

// stopHostWatcher 停止宿主状态监视与接管对账，并等待二者退出。
func (s *StudioService) stopHostWatcher() {
	if s == nil {
		return
	}
	s.hostSup.mu.Lock()
	cancel := s.hostSup.watcherCancel
	watcher := s.hostSup.watcher
	reapplyDone := s.hostSup.reapplyDone
	reconcilerStop := s.hostSup.reconcilerStop
	reconcilerDone := s.hostSup.reconcilerDone
	s.hostSup.watcherCancel = nil
	s.hostSup.watcher = nil
	s.hostSup.reapplyDone = nil
	s.hostSup.reconcilerStop = nil
	s.hostSup.reconcilerDone = nil
	if reconcilerStop != nil {
		close(reconcilerStop)
	}
	s.hostSup.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if watcher != nil {
		watcher.Stop()
	}
	if reapplyDone != nil {
		<-reapplyDone
	}
	if reconcilerDone != nil {
		<-reconcilerDone
	}
}

// InjectHostProxy 注入宿主代理配置；完整状态由 HostWatcher 广播，RPC 不等待账号探测。
func (s *StudioService) InjectHostProxy(hostType string) error {
	start := time.Now()
	port := s.proxyServer.GetActualPort()
	log.Printf("[Host] inject started host=%s port=%d", hostType, port)
	s.syncHostCustomPaths()
	err := s.hostManager.InjectProxyContext(s.operationContext(), model.HostType(hostType), port)
	if err == nil {
		s.markHostIntegrationState(model.HostType(hostType), model.IntegrationManaged)
	}
	log.Printf("[Host] inject host=%s port=%d elapsed=%s err=%v", hostType, port, time.Since(start).Round(time.Millisecond), err)
	return err
}

// RestoreHostProxy 恢复宿主为直连；完整状态由 HostWatcher 广播，RPC 不等待账号探测。
func (s *StudioService) RestoreHostProxy(hostType string) error {
	start := time.Now()
	port := s.gatewayPort()
	log.Printf("[Host] restore started host=%s port=%d", hostType, port)
	s.syncHostCustomPaths()
	err := s.hostManager.RestoreProxyContext(s.operationContext(), model.HostType(hostType), port)
	if err == nil {
		s.markHostIntegrationState(model.HostType(hostType), model.IntegrationDirect)
	}
	log.Printf("[Host] restore host=%s port=%d elapsed=%s err=%v", hostType, port, time.Since(start).Round(time.Millisecond), err)
	return err
}

func (s *StudioService) syncHostLaunchConfig() {
	if s.configStore != nil {
		cfg := s.configStore.Get()
		host.DefaultProcessManager.SetCustomPaths(cfg.CustomHostPaths)
		host.DefaultProcessManager.SetRemoteDebugLaunch(model.HostTypeApp, model.NormalizeComposerHUDConfig(cfg.ComposerHUD).AutoInject)
	}
}

// ControlHostProcess 真实启动、终止或重启宿主进程
func (s *StudioService) ControlHostProcess(hostType string, action string) (*model.HostControlResult, error) {
	s.syncHostLaunchConfig()
	res, err := host.DefaultProcessManager.ControlHostProcessContext(s.operationContext(), model.HostType(hostType), action)
	if err == nil {
		if s.hostManager != nil {
			s.hostManager.InvalidateDetectCache()
			port := s.proxyServer.GetActualPort()
			status := s.hostManager.DetectHost(model.HostType(hostType), port)
			s.recordObservedHostStatuses([]model.HostDetailedStatus{status})
			if s.eventBus != nil {
				s.eventBus.EmitHostStatusChanged(model.HostStatusEvent{
					HostType:         status.Type,
					Name:             status.Name,
					IsInstalled:      status.IsInstalled,
					InstallPath:      status.InstallPath,
					Version:          status.Version,
					IsRunning:        status.IsRunning,
					IntegrationState: string(status.IntegrationState),
					Port:             port,
				})
			}
		}
	}
	return res, err
}

// MigrateSharedHostEnvironment 仅按已有 ownership 收据安全恢复本应用托管的环境变量。
func (s *StudioService) MigrateSharedHostEnvironment() error {
	store := host.GetDefaultOwnershipStore()
	err := store.MigrateLegacyEnvironment()
	if err == nil && s.eventBus != nil {
		s.eventBus.EmitHostStatusChanged(model.HostStatusEvent{
			HostType:         "env",
			IntegrationState: "MIGRATED",
			Port:             s.proxyServer.GetActualPort(),
		})
	}
	return err
}
