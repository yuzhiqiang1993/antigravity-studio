package main

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func TestDesktopAppLifecycleAndStopIdempotency(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	app, err := newDesktopApp(paths)
	if err != nil {
		t.Fatalf("newDesktopApp: %v", err)
	}

	if app.isLightweight.Load() {
		t.Fatal("default config should not start in lightweight mode")
	}
	if !app.hasVisibleSurface() {
		t.Fatal("initial non-lightweight app should report visible surface")
	}

	// 验证活动日志补全队列与优雅关闭能排空在途日志并安全退出。
	var received atomic.Int32
	unsub := app.eventBus.SubscribeDesktop(service.DesktopEvents{
		Activity: func(model.ActivityLog) {
			received.Add(1)
		},
	})
	defer unsub()

	app.recordCh <- model.ActivityLog{
		ID:         "req-lifecycle-1",
		Method:     "POST",
		Path:       "/v1internal:streamGenerateContent",
		StatusCode: 200,
		DurationMs: 120,
		Timestamp:  time.Now().UnixMilli(),
	}

	// 反复调用 stopMainThreadServices 应保持幂等，不 panic。
	app.stopMainThreadServices()
	app.stopMainThreadServices()

	// 验证无主窗口时 destroyMainWindow 安全幂等并清除可见标记。
	app.destroyMainWindow()
	if app.isWindowVisible.Load() || app.hasVisibleSurface() {
		t.Fatal("destroyMainWindow should clear visible surface flag")
	}

	app.Close()
	if received.Load() != 1 {
		t.Fatalf("expected 1 activity log drained before Close, got %d", received.Load())
	}
}

func TestDesktopAppWindowVisibilityConcurrency(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	app, err := newDesktopApp(paths)
	if err != nil {
		t.Fatalf("newDesktopApp: %v", err)
	}
	defer app.Close()

	var wg sync.WaitGroup
	for i := range 8 {
		worker := i
		wg.Go(func() {
			for j := range 50 {
				visible := (worker+j)%2 == 0
				app.isWindowVisible.Store(visible)
				app.isFlyoutVisible.Store(!visible)
				_ = app.hasVisibleSurface()
				app.syncSessionBroadcaster()
				if j%10 == 0 {
					app.destroyMainWindow()
				}
			}
		})
	}
	wg.Wait()
}
