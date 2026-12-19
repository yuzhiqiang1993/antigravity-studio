package service

import (
	"context"
	"log"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/hud"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/usage"
)

// StartStudioService 由应用组合根显式启动后台任务，不暴露为 MyGo RPC。
func StartStudioService(s *StudioService) {
	if s != nil {
		s.start()
	}
}

func (s *StudioService) start() {
	if s == nil {
		return
	}
	ctx, ok := s.lifecycle.beginStart()
	if !ok {
		return
	}

	s.pricing.commitMu.Lock()
	if _, err := pricingSnapshotLocked(s); err != nil {
		log.Printf("[Pricing] 启动计价失败: %v", err)
	}
	if s.usageRepo == nil {
		s.usageRepo = usage.NewUsageRepository(s.paths, s.pricing.catalog, s.identities)
		if s.activityStore != nil && s.activityStore.DB() != nil {
			s.usageRepo.SetActivityStore(s.activityStore)
		}
	}
	s.pricing.commitMu.Unlock()
	loadOfficialCatalogCache(s)
	if s.quotaPoller == nil {
		learnStoredAccountQuotas(s.identities, s.accountStore)
	}
	if s.hostAccountSync != nil {
		s.hostAccountSync.Start(5 * time.Second)
	}
	if s.quotaPoller != nil {
		s.quotaPoller.Start(ctx)
	}
	startActivityLogPruner(s, ctx)
	startHostWatcherWithParent(s, ctx)
	hud.StartPushWorker(s.hudDeps(), ctx)
	if !shouldSkipAutoBackgroundTasks() {
		s.startAutomaticTasks(ctx)
		startCDPAutoInject(s, ctx)
	}
}

// startAutomaticTasks 延时执行启动扫描；取消发生在延时结束前时不会触发扫描。
func (s *StudioService) startAutomaticTasks(ctx context.Context) {
	s.lifecycle.goTracked(func() {
		timer := time.NewTimer(time.Second)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			if err := syncOfficialModels(s, ctx); err != nil && ctx.Err() == nil {
				log.Printf("[CatalogSync] 启动自动同步官方模型失败: %v", err)
			}
		}
	})

	if s.currentUsageRepo() != nil {
		s.lifecycle.goTracked(func() {
			if s.configStore != nil && s.configStore.ReadOnlySnapshot().LightweightMode {
				return
			}
			timer := time.NewTimer(300 * time.Millisecond)
			defer timer.Stop()
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
			}
			if ctx.Err() != nil {
				return
			}
			if s.configStore != nil && s.configStore.ReadOnlySnapshot().LightweightMode {
				return
			}
			if _, err := s.GetUsageStats("today", nil, nil); err != nil {
				log.Printf("[UsageScanner] 后台预热失败: %v", err)
			}
		})
	}
	startUpdatePoller(s, ctx)
	startPricingAndExchangeSync(s, ctx)
}

// CloseStudioService 幂等停止后台任务并等待服务自有协程退出（包级函数，避免暴露为 MyGo 前端 RPC）。
func CloseStudioService(s *StudioService) {
	if s != nil {
		s.close()
	}
}

func (s *StudioService) close() {
	if s == nil {
		return
	}
	cancel, done, first := s.lifecycle.beginClose()
	if !first {
		<-done
		return
	}
	defer close(done)

	if cancel != nil {
		cancel()
	}
	stopHostWatcher(s)
	if s.hostAccountSync != nil {
		s.hostAccountSync.Stop()
	}
	if s.quotaPoller != nil {
		s.quotaPoller.Stop()
	}
	if s.quotaService != nil {
		s.quotaService.Close()
	}
	if s.accountWake != nil {
		s.accountWake.Stop()
	}
	if s.claudeScreening != nil {
		s.claudeScreening.StopScreening()
	}
	if s.updater != nil {
		s.updater.Close(s.updateEventSink())
	}
	s.lifecycle.wait()
	if s.cdpManager != nil {
		s.cdpManager.Close()
	}
	if repo := s.currentUsageRepo(); repo != nil {
		_ = repo.Close()
	}
	if s.accountPool != nil {
		s.accountPool.Close()
	}
	if s.clientRegistry != nil {
		s.clientRegistry.Close()
	}
}

func (s *StudioService) operationContext() context.Context {
	if s == nil {
		return context.Background()
	}
	return s.lifecycle.operationContext()
}

// spawnBackground 在受管生命周期内派生后台协程并纳入退出等待。
func (s *StudioService) spawnBackground(requireStarted bool, fallbackToBackground bool, fn func(context.Context)) bool {
	if s == nil {
		return false
	}
	return s.lifecycle.spawn(requireStarted, fallbackToBackground, fn)
}

// NeedsSessionBroadcaster 判断后台无可见窗口时是否仍需保持在途与本地工具步骤采样（供宿主 Composer HUD 消费，不暴露为 MyGo RPC）。
func NeedsSessionBroadcaster(s *StudioService) bool {
	return s != nil && s.cdpManager != nil && s.cdpManager.NeedsLiveSessionPolling()
}

// TrimStudioServiceMemory 供桌面宿主或测试调用的内存修剪包级函数，避免注册为 MyGo 前端 RPC。
func TrimStudioServiceMemory(s *StudioService, lightweight bool) {
	if s == nil {
		return
	}
	if lightweight {
		s.sessionMgr.TrimMemory()
		if repo := s.currentUsageRepo(); repo != nil {
			repo.TrimMemory()
		}
		if s.activityStore != nil {
			s.activityStore.ShrinkMemory(true)
		}
		if s.clientRegistry != nil {
			s.clientRegistry.CloseIdleConnections()
		}
		return
	}
	if s.activityStore != nil {
		s.activityStore.ShrinkMemory(false)
	}
}

func (s *StudioService) currentUsageRepo() *usage.UsageRepository {
	if s == nil {
		return nil
	}
	s.pricing.commitMu.Lock()
	repo := s.usageRepo
	s.pricing.commitMu.Unlock()
	return repo
}
