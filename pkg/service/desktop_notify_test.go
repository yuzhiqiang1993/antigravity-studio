package service

import (
	"context"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/egoist/mygo"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func TestDesktopNotificationUsesServiceLifecycle(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		firstCtx, cancelFirst := context.WithCancel(context.Background())
		defer cancelFirst()
		secondCtx, cancelSecond := context.WithCancel(context.Background())
		defer cancelSecond()
		first := &StudioService{lifecycle: serviceLifecycle{ctx: firstCtx, cancel: cancelFirst}}
		second := &StudioService{lifecycle: serviceLifecycle{ctx: secondCtx, cancel: cancelSecond}}

		release := make(chan struct{})
		finish := sync.OnceFunc(func() { close(release) })
		defer finish()
		var firstMessages, secondMessages []string
		var notificationCtx context.Context
		SetDesktopHostBridge(first, DesktopHostBridge{DesktopNotifier: func(ctx context.Context, _, msg string) {
			firstMessages = append(firstMessages, msg)
			notificationCtx = ctx
			<-release
		}})
		SetDesktopHostBridge(second, DesktopHostBridge{DesktopNotifier: func(_ context.Context, _, msg string) {
			secondMessages = append(secondMessages, msg)
		}})

		first.notifyDesktop("first only")
		synctest.Wait()
		second.notifyDesktop("second only")
		synctest.Wait()
		if !slices.Equal(firstMessages, []string{"first only"}) || !slices.Equal(secondMessages, []string{"second only"}) {
			t.Fatalf("misrouted notifications: first=%q second=%q", firstMessages, secondMessages)
		}
		if notificationCtx.Err() != nil {
			t.Fatal("first notification started with a canceled context")
		}

		closed := false
		go func() {
			CloseStudioService(first)
			closed = true
		}()
		synctest.Wait()
		if notificationCtx.Err() != context.Canceled || closed {
			t.Fatal("close must cancel the notification and wait for its callback to return")
		}
		finish()
		synctest.Wait()
		if !closed {
			t.Fatal("service did not finish closing after the callback returned")
		}

		first.notifyDesktop("must be ignored after close")
		synctest.Wait()
		second.notifyDesktop("still active")
		synctest.Wait()
		if !slices.Equal(firstMessages, []string{"first only"}) || !slices.Equal(secondMessages, []string{"second only", "still active"}) {
			t.Fatalf("unexpected notifications after close: first=%q second=%q", firstMessages, secondMessages)
		}
	})
}

func TestNotifyDesktopHelper(t *testing.T) {
	// 验证 s == nil 防御
	NotifyDesktop(nil, "ignored")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	paths := store.NewAppDataPaths(t.TempDir())
	configStore, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	if err := configStore.Update(func(cfg *model.AppConfig) error {
		cfg.DesktopNotificationsEnabled = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	s := &StudioService{
		lifecycle:   serviceLifecycle{ctx: ctx, cancel: cancel},
		configStore: configStore,
	}

	notified := make(chan string, 1)
	SetDesktopHostBridge(s, DesktopHostBridge{DesktopNotifier: func(_ context.Context, _, msg string) {
		select {
		case notified <- msg:
		case <-ctx.Done():
		}
	}})

	NotifyDesktop(s, "hello tray notification")
	select {
	case msg := <-notified:
		if msg != "hello tray notification" {
			t.Fatalf("unexpected notification message: %s", msg)
		}
	case <-time.After(time.Second):
		t.Fatal("desktop notification was not delivered")
	}
}

func TestEventBusSubscribeTrayState(t *testing.T) {
	// 边界检查：nil bus 与 nil fn
	var nilBus *EventBus
	unsubNil := nilBus.SubscribeTrayState(func() {})
	if unsubNil == nil {
		t.Fatal("SubscribeTrayState on nil bus should return a non-nil no-op function")
	}
	unsubNil()

	bus := NewEventBus()
	unsubNilFn := bus.SubscribeTrayState(nil)
	if unsubNilFn == nil {
		t.Fatal("SubscribeTrayState with nil fn should return a non-nil no-op function")
	}
	unsubNilFn()

	var triggerCount atomic.Int64
	listener := func() {
		triggerCount.Add(1)
	}

	unsub := bus.SubscribeTrayState(listener)

	// 1. 验证触发托盘事件的各个广播入口
	bus.EmitAccountListChanged([]model.AccountInfo{})
	if got := triggerCount.Load(); got != 1 {
		t.Fatalf("EmitAccountListChanged trigger count=%d, want 1", got)
	}

	bus.EmitQuotaUpdated(model.QuotaUpdateEvent{})
	if got := triggerCount.Load(); got != 2 {
		t.Fatalf("EmitQuotaUpdated trigger count=%d, want 2", got)
	}

	bus.EmitQuotaRefreshState(model.QuotaRefreshState{})
	if got := triggerCount.Load(); got != 3 {
		t.Fatalf("EmitQuotaRefreshState trigger count=%d, want 3", got)
	}

	bus.EmitProxyStatusChanged(model.ProxyStatusEvent{})
	if got := triggerCount.Load(); got != 4 {
		t.Fatalf("EmitProxyStatusChanged trigger count=%d, want 4", got)
	}

	bus.EmitConfigChanged(model.AppConfig{})
	if got := triggerCount.Load(); got != 5 {
		t.Fatalf("EmitConfigChanged trigger count=%d, want 5", got)
	}

	bus.EmitOAuthCompleted(model.OAuthCompletedEvent{})
	if got := triggerCount.Load(); got != 6 {
		t.Fatalf("EmitOAuthCompleted trigger count=%d, want 6", got)
	}

	bus.EmitAccountPoolServingChanged()
	if got := triggerCount.Load(); got != 7 {
		t.Fatalf("EmitAccountPoolServingChanged trigger count=%d, want 7", got)
	}

	bus.Emit(EventTopology, []model.ActiveSessionNodeState{})
	if got := triggerCount.Load(); got != 8 {
		t.Fatalf("Emit(EventTopology, []ActiveSessionNodeState) trigger count=%d, want 8", got)
	}

	bus.EmitActivityLogRecord(model.ActivityLog{})
	if got := triggerCount.Load(); got != 9 {
		t.Fatalf("EmitActivityLogRecord trigger count=%d, want 9", got)
	}

	// 2. 验证不会触发托盘通知的事件
	bus.Emit(EventTopology, model.TopologyEvent{})
	if got := triggerCount.Load(); got != 9 {
		t.Fatalf("Emit(EventTopology, TopologyEvent) should not trigger tray listeners, got=%d", got)
	}

	bus.EmitTopologyEvent(model.TopologyEvent{})
	if got := triggerCount.Load(); got != 9 {
		t.Fatalf("EmitTopologyEvent should not trigger tray listeners, got=%d", got)
	}

	bus.EmitHostStatusChanged(model.HostStatusEvent{})
	if got := triggerCount.Load(); got != 9 {
		t.Fatalf("EmitHostStatusChanged should not trigger tray listeners, got=%d", got)
	}

	bus.Emit(EventModelCatalogUpdate, map[string]any{})
	if got := triggerCount.Load(); got != 9 {
		t.Fatalf("Emit(EventModelCatalogUpdate) should not trigger tray listeners, got=%d", got)
	}

	// 3. 验证幂等退订
	unsub()
	unsub() // 幂等调用

	bus.EmitAccountListChanged([]model.AccountInfo{})
	bus.EmitConfigChanged(model.AppConfig{})
	if got := triggerCount.Load(); got != 9 {
		t.Fatalf("unsubscribed listener was triggered, got=%d, want 9", got)
	}

	// 4. 并发安全性验证（并发注册、派发、注销与重入安全）
	const goroutines = 20
	var wg sync.WaitGroup
	wg.Add(goroutines * 3)

	for i := 0; i < goroutines; i++ {
		go func() {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				bus.EmitConfigChanged(model.AppConfig{})
				bus.Emit(EventTopology, []model.ActiveSessionNodeState{})
			}
		}()
		go func() {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				// 注册且在回调中读取事件总线或做其它无锁操作，验证无锁重入死锁
				u := bus.SubscribeTrayState(func() {
					// 确保不会死锁
				})
				time.Sleep(time.Microsecond * 10)
				u()
			}
		}()
		go func() {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				bus.Emit(EventTopology, model.TopologyEvent{})
			}
		}()
	}

	wg.Wait()
}

func TestLightweightModeRequiresTrayBeforeCommit(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	cfgStore, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	s := &StudioService{configStore: cfgStore, eventBus: NewEventBus()}
	SetDesktopHostBridge(s, DesktopHostBridge{
		IsTrayAvailable:    func() bool { return false },
		SetLightweightMode: func(bool) { t.Fatal("无托盘时不应切换窗口") },
	})
	before := cfgStore.Get()
	requested := before
	requested.LightweightMode = true
	if err := s.SetLightweightMode(true); err == nil {
		t.Fatal("专用设置应拒绝无托盘时开启轻量模式")
	}
	if err := s.SaveConfig(requested); err == nil {
		t.Fatal("全量保存应拒绝无托盘时开启轻量模式")
	}
	reloaded, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	for _, cfg := range []model.AppConfig{cfgStore.Get(), reloaded.Get()} {
		if cfg.LightweightMode || cfg.ConfigRevision != before.ConfigRevision {
			t.Fatalf("拒绝后配置仍被改动：轻量模式 %t，版本 %d", cfg.LightweightMode, cfg.ConfigRevision)
		}
	}
}

func TestStudioServiceLightweightModeAndGCProfile(t *testing.T) {
	// 1. 验证 GC Profile 切换函数正常调用
	ApplyLightweightGCProfile()
	ApplyGCProfile(true)
	ApplyGCProfile(false)

	// 2. 初始化 StudioService 与关联依赖
	paths := store.NewAppDataPaths(t.TempDir())
	configStore, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	bus := NewEventBus()
	activityStore, err := store.NewActivityStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = activityStore.Close() })

	s := &StudioService{
		configStore:    configStore,
		eventBus:       bus,
		activityStore:  activityStore,
		clientRegistry: sClientRegistry(),
	}

	// 3. 注册实例级 DesktopHostBridge
	var hookCalls []bool
	var themeCalls []string
	var mu sync.Mutex
	SetDesktopHostBridge(s, DesktopHostBridge{
		IsTrayAvailable: func() bool { return true },
		SetLightweightMode: func(enabled bool) {
			mu.Lock()
			defer mu.Unlock()
			hookCalls = append(hookCalls, enabled)
		},
		SetThemeMode: func(mode string) {
			mu.Lock()
			defer mu.Unlock()
			themeCalls = append(themeCalls, mode)
		},
	})

	var trayStateNotified int
	unsub := bus.SubscribeTrayState(func() {
		mu.Lock()
		trayStateNotified++
		mu.Unlock()
	})
	defer unsub()

	// 4. 调用 SetLightweightMode(true)
	if err := s.SetLightweightMode(true); err != nil {
		t.Fatalf("SetLightweightMode(true) failed: %v", err)
	}
	if !s.configStore.Get().LightweightMode {
		t.Fatal("expected LightweightMode to be true in configStore")
	}

	mu.Lock()
	if len(hookCalls) != 1 || !hookCalls[0] {
		t.Fatalf("expected hook to be called with [true], got %+v", hookCalls)
	}
	if trayStateNotified != 1 {
		t.Fatalf("expected 1 tray notification, got %d", trayStateNotified)
	}
	mu.Unlock()

	// 5. 调用 SetLightweightMode(false)
	if err := s.SetLightweightMode(false); err != nil {
		t.Fatalf("SetLightweightMode(false) failed: %v", err)
	}
	if s.configStore.Get().LightweightMode {
		t.Fatal("expected LightweightMode to be false in configStore")
	}

	mu.Lock()
	if len(hookCalls) != 2 || hookCalls[1] {
		t.Fatalf("expected hook to be called with [true, false], got %+v", hookCalls)
	}
	mu.Unlock()

	// 6. SaveConfig 开启 LightweightMode 仅保存偏好并更新主题，不立刻销毁当前设置窗口；关闭时通知恢复。
	cfg := s.configStore.Get()
	cfg.LightweightMode = true
	cfg.ThemeMode = "light"
	if err := s.SaveConfig(cfg); err != nil {
		t.Fatalf("SaveConfig failed: %v", err)
	}
	if !s.configStore.Get().LightweightMode {
		t.Fatal("expected SaveConfig to persist LightweightMode=true")
	}

	mu.Lock()
	if len(hookCalls) != 2 {
		t.Fatalf("SaveConfig enabling LightweightMode should not destroy main window immediately, got hookCalls=%+v", hookCalls)
	}
	if len(themeCalls) != 1 || themeCalls[0] != "light" {
		t.Fatalf("expected theme hook to be called with [light], got %+v", themeCalls)
	}
	mu.Unlock()

	cfg = s.configStore.Get()
	cfg.LightweightMode = false
	cfg.ThemeMode = "system"
	if err := s.SaveConfig(cfg); err != nil {
		t.Fatalf("SaveConfig(system) failed: %v", err)
	}
	mu.Lock()
	if len(hookCalls) != 3 || hookCalls[2] {
		t.Fatalf("SaveConfig disabling LightweightMode should call hook(false), got %+v", hookCalls)
	}
	if len(themeCalls) != 2 || themeCalls[1] != "system" {
		t.Fatalf("expected theme hook to be called with [light, system], got %+v", themeCalls)
	}
	mu.Unlock()

	// 7. TrimStudioServiceMemory 安全调用
	TrimStudioServiceMemory(nil, true)
	TrimStudioServiceMemory(s, true)
	TrimStudioServiceMemory(s, false)
}

func sClientRegistry() *network.Registry {
	return network.NewRegistry()
}

func TestEventBusWindowTargetResolverKeepsTrayNotifications(t *testing.T) {
	bus := NewEventBus()
	var visibleLookups atomic.Int64
	var mainLookups atomic.Int64
	var trayNotifications atomic.Int64

	bus.SetWindowTargetResolver(
		func() []*mygo.Window {
			visibleLookups.Add(1)
			return nil
		},
		func() *mygo.Window {
			mainLookups.Add(1)
			return nil
		},
	)
	unsub := bus.SubscribeTrayState(func() {
		trayNotifications.Add(1)
	})
	defer unsub()

	// 常规事件仅查可见窗口，且隐藏态不阻断进程内托盘状态通知。
	bus.EmitConfigChanged(model.AppConfig{})
	bus.EmitQuotaUpdated(model.QuotaUpdateEvent{})
	bus.EmitActivityLogRecord(model.ActivityLog{})
	bus.EmitTopologyEvent(model.TopologyEvent{})
	bus.Emit(EventTopology, []model.ActiveSessionNodeState{})
	if got := visibleLookups.Load(); got != 5 {
		t.Fatalf("visibleLookups = %d, want 5", got)
	}
	if got := mainLookups.Load(); got != 0 {
		t.Fatalf("mainLookups = %d, want 0 before main-only events", got)
	}
	if got := trayNotifications.Load(); got != 4 {
		t.Fatalf("trayNotifications = %d, want 4", got)
	}

	// 定向主窗口事件查 mainWindowFn，绝不走全窗口可见列表。
	bus.EmitOAuthCompleted(model.OAuthCompletedEvent{})
	bus.EmitOpenUpdateDialog()
	bus.EmitAccountWakeProgress(model.AccountWakeProgress{})
	bus.Emit(EventClaudeScreeningProgress, auth.ClaudeScreeningProgress{})
	if got := mainLookups.Load(); got != 4 {
		t.Fatalf("mainLookups = %d, want 4", got)
	}
	if got := visibleLookups.Load(); got != 5 {
		t.Fatalf("visibleLookups changed on main-only events: got %d, want 5", got)
	}
	if got := trayNotifications.Load(); got != 5 {
		t.Fatalf("trayNotifications after OAuth = %d, want 5", got)
	}
}
