package service

import (
	"context"
	"log"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// hostReconcileInterval 接管对账间隔。
//
// 每次对账都要枚举进程，代价不低；只用于抢住 Language Server 自行重启后的漏网场景。
const hostReconcileInterval = 30 * time.Second
const hostWatchInterval = 3 * time.Second
const hostAccountSyncInterval = 5 * time.Second

func startHostWatcherWithParent(s *StudioService, parent context.Context) {
	if s == nil || s.proxyServer == nil || s.lifecycle.IsClosed() {
		return
	}
	s.hostSup.Mu.Lock()
	defer s.hostSup.Mu.Unlock()
	if s.hostSup.Watcher != nil {
		return
	}
	ctx, cancel := context.WithCancel(parent)
	s.hostSup.WatcherCancel = cancel
	s.hostSup.Watcher = host.NewHostWatcherWithContext(
		func(ctx context.Context) []model.HostDetailedStatus {
			hosts := getHostsContext(s, ctx, false)
			s.hud.RecordObservedHostStatuses(hosts, s.proxyServer, s.cdpManager)
			return hosts
		},
		hostWatchInterval,
		func(ctx context.Context, changed []model.HostDetailedStatus) {
			s.hud.RecordObservedHostStatuses(changed, s.proxyServer, s.cdpManager)
			mergeObservedHosts(s, changed)
			if s.eventBus == nil {
				return
			}
			port := s.gatewayPort()
			for _, item := range changed {
				log.Printf("[Host] watch host=%s state=%s config=%s running=%v", item.Type, item.IntegrationState, item.ConfigurationState, item.IsRunning)
				// 宿主（及其 Language Server）重新启动后，接管必须重新下发，
				// 否则界面显示已接管、请求实际仍直连官方。
				if item.IsRunning && item.IntegrationState == "MANAGED" && port > 0 {
					rebroadcastHostIntegrations(s, ctx, port)
				}
				if ctx.Err() != nil {
					return
				}
				s.eventBus.EmitHostStatusChanged(toHostStatusEvent(item, port))
			}
		},
	)
	s.hostSup.Watcher.StartContext(ctx)

	// 启动后按已有接管收据重新下发端点，并开启周期性对账：
	// 接管是运行时状态，重启后只剩收据，必须主动补齐，否则界面显示已接管、实际直连。
	reapplyDone := make(chan struct{})
	s.hostSup.ReapplyDone = reapplyDone
	s.lifecycle.GoTracked(func() {
		defer close(reapplyDone)
		reapplyHostIntegrations(s, ctx)
	})
	startHostReconcilerLocked(s, ctx)
}

// startHostReconcilerLocked 启动接管的周期性对账；调用方持有 hostSup.mu。
func startHostReconcilerLocked(s *StudioService, ctx context.Context) {
	if s.hostSup.Watcher == nil || s.hostSup.ReconcilerStop != nil {
		return
	}
	stop := make(chan struct{})
	done := make(chan struct{})
	s.hostSup.ReconcilerStop = stop
	s.hostSup.ReconcilerDone = done
	s.lifecycle.GoTracked(func() {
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
				for _, h := range getHostsContext(s, ctx, false) {
					if h.IsRunning && h.IntegrationState == "MANAGED" {
						managed = true
						break
					}
				}
				if managed {
					rebroadcastHostIntegrations(s, ctx, port)
				}
			}
		}
	})
}

// reapplyHostIntegrations 在启动后按已有接管收据重新下发端点。
func reapplyHostIntegrations(s *StudioService, ctx context.Context) {
	if s.hostManager == nil || s.proxyServer == nil {
		return
	}
	syncHostCustomPaths(s)
	port := s.gatewayPort()
	if err := s.hostManager.ReapplyActiveIntegrationsContext(ctx, port); err != nil && ctx.Err() == nil {
		log.Printf("[Host] reapply integrations: %v", err)
	}

	for i := 0; i < 20; i++ {
		if ctx.Err() != nil || rebroadcastHostIntegrations(s, ctx, port) > 0 {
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

func rebroadcastHostIntegrations(s *StudioService, ctx context.Context, port int) int {
	syncHostCustomPaths(s)
	count, err := s.hostManager.RebroadcastActiveIntegrationsContext(ctx, port)
	if err != nil && ctx.Err() == nil && !host.IsLSAuthRequiredError(err) {
		log.Printf("[Host] rebroadcast integrations: %v", err)
	}
	return count
}

// stopHostWatcher 停止宿主状态监视与接管对账，并等待二者退出。
func stopHostWatcher(s *StudioService) {
	if s == nil {
		return
	}
	s.hostSup.Mu.Lock()
	cancel := s.hostSup.WatcherCancel
	watcher := s.hostSup.Watcher
	reapplyDone := s.hostSup.ReapplyDone
	reconcilerStop := s.hostSup.ReconcilerStop
	reconcilerDone := s.hostSup.ReconcilerDone
	s.hostSup.WatcherCancel = nil
	s.hostSup.Watcher = nil
	s.hostSup.ReapplyDone = nil
	s.hostSup.ReconcilerStop = nil
	s.hostSup.ReconcilerDone = nil
	if reconcilerStop != nil {
		close(reconcilerStop)
	}
	s.hostSup.Mu.Unlock()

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
