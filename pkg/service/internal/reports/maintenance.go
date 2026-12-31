package reports

import (
	"context"
	"errors"
	"log"
	"runtime"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

type maintenance struct {
	mu         sync.Mutex
	wake       chan struct{}
	next       time.Time
	queried    bool
	cancelWarm context.CancelFunc
}

// WarmToday 只预热可复用的本地汇总。前台已经查询过就跳过，正在预热时由前台取消。
func (s *Usage) WarmToday(parent context.Context) {
	m := &s.maintenance
	m.mu.Lock()
	if m.queried || m.cancelWarm != nil || parent.Err() != nil {
		m.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(parent)
	m.cancelWarm = cancel
	m.mu.Unlock()
	defer cancel()
	if _, err := s.queryLocal(ctx, "today", nil, nil, model.UsageCached); err != nil && ctx.Err() == nil {
		log.Printf("[UsageScanner] 后台预热失败: %v", err)
	}
	m.mu.Lock()
	m.cancelWarm = nil
	m.mu.Unlock()
}

func (m *maintenance) stopWarmup() {
	m.mu.Lock()
	m.queried = true
	cancel := m.cancelWarm
	m.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// 只在网关有实际在途请求时限速。多个维护任务共用同一时间表，
// 每次仅预约下一批，在锁外等待。空闲时直接让出调度机会。
const busyBatchPause = 8 * time.Millisecond

func (s *Usage) yieldMaintenance(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.GatewayBusy == nil || !s.GatewayBusy() {
		runtime.Gosched()
		return ctx.Err()
	}
	m := &s.maintenance
	m.mu.Lock()
	at := time.Now()
	if m.next.After(at) {
		at = m.next
	}
	m.next = at.Add(busyBatchPause)
	wait := time.Until(m.next)
	m.mu.Unlock()
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return ctx.Err()
	}
}

// StartPruner 启动后清理一次，自动维护模式下由同一协程处理定时和设置页请求。
func (s *Usage) StartPruner(ctx context.Context) {
	if s.Activity == nil {
		return
	}
	var wake chan struct{}
	if s.Automatic {
		s.maintenance.mu.Lock()
		if s.maintenance.wake != nil {
			s.maintenance.mu.Unlock()
			return
		}
		wake = make(chan struct{}, 1)
		s.maintenance.wake = wake
		s.maintenance.mu.Unlock()
	}
	s.Tasks.GoTracked(func() {
		s.prune(ctx)
		if wake == nil {
			return
		}
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			case <-wake:
			}
			s.prune(ctx)
		}
	})
}

func activityRetentionDays(configStore *store.ConfigStore) int {
	if configStore != nil {
		if days := configStore.ReadOnlySnapshot().ActivityRetentionDays; days > 0 {
			return days
		}
	}
	return 30
}

// Prune 合并连续变更，运行中的桌面端无需在配置保存路径等待 SQLite。
// 未启动定时维护的独立调用仍同步完成。
func (s *Usage) Prune() {
	if s.Activity == nil {
		return
	}
	s.maintenance.mu.Lock()
	wake := s.maintenance.wake
	s.maintenance.mu.Unlock()
	if wake == nil {
		s.prune(s.Tasks.OperationContext())
		return
	}
	select {
	case wake <- struct{}{}:
	default:
	}
}

var errRetentionChanged = errors.New("activity retention changed")

func (s *Usage) prune(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	days := activityRetentionDays(s.Config)
	removed, err := s.Activity.PruneLogsBatched(ctx, days, func(ctx context.Context) error {
		if err := s.yieldMaintenance(ctx); err != nil {
			return err
		}
		// 保留周期变长后不可继续按旧规则删。下一轮从最新配置重新计算。
		if days != activityRetentionDays(s.Config) {
			return errRetentionChanged
		}
		return nil
	})
	if ctx.Err() != nil || errors.Is(err, errRetentionChanged) {
		return
	}
	if err != nil {
		log.Printf("[ActivityStore] 日志清理失败: %v", err)
		return
	}
	if removed > 0 {
		log.Printf("[ActivityStore] 已清理 %d 条过期日志或抓包（保留 %d 天）", removed, days)
	}
}
