package service

import (
	"bytes"
	"context"
	"errors"
	"log"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func TestDesktopNotificationTextIsData(t *testing.T) {
	const title = "--中文标题 ' \" \\ & % !"
	const message = "正文\n第二行\r\n' \" \\ & % ! $(not-a-command)"
	failure := errors.New("fake command failed")
	for _, goos := range []string{"darwin", "linux"} {
		t.Run(goos, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			var script string
			for i, text := range [][2]string{{"first title", "first message"}, {title, message}} {
				title, message := text[0], text[1]
				err := sendDesktopNotificationCommand(ctx, goos, title, message, func(gotCtx context.Context, name string, args ...string) error {
					if gotCtx != ctx {
						t.Fatal("command lost its context")
					}
					if goos == "linux" {
						if name != "notify-send" || !reflect.DeepEqual(args, []string{"--", title, message}) {
							t.Fatalf("notify-send changed raw arguments: %q %q", name, args)
						}
					} else {
						if name != "osascript" || len(args) != 5 || args[0] != "-e" || args[2] != "--" || args[3] != title || args[4] != message {
							t.Fatalf("osascript changed raw arguments: %q %q", name, args)
						}
						if i == 0 {
							script = args[1]
						} else if args[1] != script {
							t.Fatal("changing notification text changed the executed script")
						}
					}
					return failure
				})
				if !errors.Is(err, failure) {
					t.Fatalf("lost command failure: %v", err)
				}
			}
		})
	}
	if err := sendDesktopNotificationCommand(context.Background(), "windows", title, message, func(context.Context, string, ...string) error {
		t.Fatal("Windows must not fall back to a shell command")
		return nil
	}); err == nil {
		t.Fatal("unsupported command route must not report success")
	}
}

func TestNativeDesktopNotificationLifecycleAndFailure(t *testing.T) {
	var logs bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(previous) })
	const title, message = "中文 ' \" \\", "message\n& % !"
	var queued func()
	called := false
	schedule := func(fn func()) { queued = fn }
	show := func(gotTitle, gotMessage string) error {
		called = true
		if gotTitle != title || gotMessage != message {
			t.Fatal("native notification text changed")
		}
		return errors.New("private notification content")
	}
	queueNativeDesktopNotification(context.Background(), title, message, false, schedule, show)
	if queued != nil || called || !strings.Contains(logs.String(), "not ready") {
		t.Fatal("unready application must skip native calls with a diagnosis")
	}
	queueNativeDesktopNotification(context.Background(), title, message, true, schedule, show)
	if queued == nil || called {
		t.Fatal("notification must run only inside the scheduled main-thread callback")
	}
	queued()
	if !called || !strings.Contains(logs.String(), "native notification failed") {
		t.Fatal("native failure was not diagnosed")
	}
	if strings.Contains(logs.String(), "private notification content") {
		t.Fatal("notification failure log must not include arbitrary error text")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	called = false
	queueNativeDesktopNotification(ctx, title, message, true, schedule, show)
	cancel()
	queued()
	if called {
		t.Fatal("queued notification ran after service cancellation")
	}
}

func TestDesktopNotificationUsesServiceLifecycle(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := &StudioService{lifecycle: serviceLifecycle{ctx: ctx, cancel: cancel}}
	previous := desktopNotifier
	started := make(chan struct{})
	finished := make(chan struct{})
	desktopNotifier = func(gotCtx context.Context, _, _ string) {
		close(started)
		<-gotCtx.Done()
		close(finished)
	}
	t.Cleanup(func() { desktopNotifier = previous })
	s.notifyDesktop("fake notification")
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("notification task did not start")
	}
	closed := make(chan struct{})
	go func() {
		CloseStudioService(s)
		close(closed)
	}()
	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Fatal("service close failed to cancel and join the notification")
	}
	select {
	case <-finished:
	default:
		t.Fatal("service closed before the notification task finished")
	}
	s.notifyDesktop("must be ignored after close")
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
	_ = configStore.Update(func(cfg *model.AppConfig) error {
		cfg.DesktopNotificationsEnabled = true
		return nil
	})

	s := &StudioService{
		lifecycle:   serviceLifecycle{ctx: ctx, cancel: cancel},
		configStore: configStore,
	}

	previous := desktopNotifier
	notified := make(chan string, 1)
	desktopNotifier = func(_ context.Context, _, msg string) {
		notified <- msg
	}
	t.Cleanup(func() { desktopNotifier = previous })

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
	var mu sync.Mutex
	SetDesktopHostBridge(s, DesktopHostBridge{
		SetLightweightMode: func(enabled bool) {
			mu.Lock()
			defer mu.Unlock()
			hookCalls = append(hookCalls, enabled)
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

	// 6. SaveConfig 变更 LightweightMode 同步触发 hook
	cfg := s.configStore.Get()
	cfg.LightweightMode = true
	if err := s.SaveConfig(cfg); err != nil {
		t.Fatalf("SaveConfig failed: %v", err)
	}

	mu.Lock()
	if len(hookCalls) != 3 || !hookCalls[2] {
		t.Fatalf("expected hook to be called after SaveConfig, got %+v", hookCalls)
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
