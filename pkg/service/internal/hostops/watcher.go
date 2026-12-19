package hostops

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
const (
	reapplyAttempts = 20
	reapplyDelay    = 500 * time.Millisecond
)

func (s *Service) StartWatcher(parent context.Context) {
	if s == nil || s.Proxy == nil || s.Tasks.IsClosed() {
		return
	}
	s.Supervisor.Mu.Lock()
	defer s.Supervisor.Mu.Unlock()
	if s.Supervisor.Watcher != nil {
		return
	}
	ctx, cancel := context.WithCancel(parent)
	s.Supervisor.WatcherCancel = cancel
	s.Supervisor.Watcher = host.NewHostWatcherWithContext(
		func(ctx context.Context) []model.HostDetailedStatus {
			hosts := s.Detect(ctx, false)
			s.HUD.RecordObservedHostStatuses(hosts, s.Proxy, s.CDP)
			return hosts
		},
		hostWatchInterval,
		func(ctx context.Context, changed []model.HostDetailedStatus) {
			s.HUD.RecordObservedHostStatuses(changed, s.Proxy, s.CDP)
			s.Merge(changed)
			if s.Emit == nil {
				return
			}
			port := s.GatewayPort()
			for _, item := range changed {
				log.Printf("[Host] watch host=%s state=%s config=%s running=%v", item.Type, item.IntegrationState, item.ConfigurationState, item.IsRunning)
				// 宿主（及其 Language Server）重新启动后，接管必须重新下发，
				// 否则界面显示已接管、请求实际仍直连官方。
				if item.IsRunning && item.IntegrationState == model.IntegrationManaged && port > 0 {
					s.rebroadcast(ctx, port)
				}
				if ctx.Err() != nil {
					return
				}
				s.Emit(StatusEvent(item, port))
			}
		},
	)
	s.Supervisor.Watcher.StartContext(ctx)

	// 启动后按已有接管收据重新下发端点，并开启周期性对账：
	// 接管是运行时状态，重启后只剩收据，必须主动补齐，否则界面显示已接管、实际直连。
	reapplyDone := make(chan struct{})
	s.Supervisor.ReapplyDone = reapplyDone
	s.Tasks.GoTracked(func() {
		defer close(reapplyDone)
		s.reapply(ctx)
	})
	s.startReconcilerLocked(ctx)
}

// startReconcilerLocked 启动接管的周期性对账；调用方持有 Supervisor.Mu。
func (s *Service) startReconcilerLocked(ctx context.Context) {
	if s.Supervisor.Watcher == nil || s.Supervisor.ReconcilerStop != nil {
		return
	}
	stop := make(chan struct{})
	done := make(chan struct{})
	s.Supervisor.ReconcilerStop = stop
	s.Supervisor.ReconcilerDone = done
	s.Tasks.GoTracked(func() {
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
				port := s.GatewayPort()
				if port <= 0 {
					continue
				}
				managed := false
				for _, h := range s.Detect(ctx, false) {
					if h.IsRunning && h.IntegrationState == model.IntegrationManaged {
						managed = true
						break
					}
				}
				if managed {
					s.rebroadcast(ctx, port)
				}
			}
		}
	})
}

// reapply 在启动后按已有接管收据重新下发端点。
func (s *Service) reapply(ctx context.Context) {
	if s.Manager == nil || s.Proxy == nil {
		return
	}
	s.syncPaths()
	port := s.GatewayPort()
	if err := s.Manager.ReapplyActiveIntegrationsContext(ctx, port); err != nil && ctx.Err() == nil {
		log.Printf("[Host] reapply integrations: %v", err)
	}

	for range reapplyAttempts {
		if ctx.Err() != nil || s.rebroadcast(ctx, port) > 0 {
			return
		}
		timer := time.NewTimer(reapplyDelay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func (s *Service) rebroadcast(ctx context.Context, port int) int {
	s.syncPaths()
	count, err := s.Manager.RebroadcastActiveIntegrationsContext(ctx, port)
	if err != nil && ctx.Err() == nil && !host.IsLSAuthRequiredError(err) {
		log.Printf("[Host] rebroadcast integrations: %v", err)
	}
	return count
}

// StopWatcher 停止宿主状态监视与接管对账，并等待二者退出。
func (s *Service) StopWatcher() {
	if s == nil {
		return
	}
	s.Supervisor.Mu.Lock()
	cancel := s.Supervisor.WatcherCancel
	watcher := s.Supervisor.Watcher
	reapplyDone := s.Supervisor.ReapplyDone
	reconcilerStop := s.Supervisor.ReconcilerStop
	reconcilerDone := s.Supervisor.ReconcilerDone
	s.Supervisor.WatcherCancel = nil
	s.Supervisor.Watcher = nil
	s.Supervisor.ReapplyDone = nil
	s.Supervisor.ReconcilerStop = nil
	s.Supervisor.ReconcilerDone = nil
	if reconcilerStop != nil {
		close(reconcilerStop)
	}
	s.Supervisor.Mu.Unlock()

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
