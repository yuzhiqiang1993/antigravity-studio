package tray

import (
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func newTestPanel(t *testing.T, ctrl *Controller, menu bool) (*ui.Tester, *trayView) {
	t.Helper()
	w, h := trayFlyoutWidth, trayFlyoutHeight
	if menu {
		w, h = trayContextMenuWidth, trayContextMenuHeight
	}
	var v *trayView
	tt := ui.NewTester(func() {
		ui.Effect(func() { kit.ApplyTheme(model.AppConfig{ThemeMode: "system"}) })
		v = newTrayView(ctrl, kit.NewPage(nil, nil, "zh-CN", true, nil), menu)
		v.mount()
	}, float32(w), float32(h))
	t.Cleanup(tt.Close)
	v.data.Set(&trayData{
		loaded: true, relay: model.AccountPoolRelayConfig{Enabled: true, Strategy: model.StrategyFailoverRelay},
		SystemSummaryDTO: model.SystemSummaryDTO{WindowVisible: true, IsRunning: true, ProxyPort: 8321, AccountCount: 6, RelayPoolCount: 6},
		pool: &model.ComposerHUDPoolQuota{Families: []model.ComposerHUDPoolFamily{
			{Family: "gemini", FiveHour: &model.ComposerHUDPoolWindow{Capacity: 95, Remaining: 92}, Weekly: &model.ComposerHUDPoolWindow{Capacity: 95, Remaining: 77}},
			{Family: "claude", FiveHour: &model.ComposerHUDPoolWindow{Capacity: 95, Remaining: 90}, Weekly: &model.ComposerHUDPoolWindow{Capacity: 95, Remaining: 76}},
		}},
	})
	tt.Frame()
	return tt, v
}

func TestNativeTrayDispatchAndUsage(t *testing.T) {
	ctrl := &Controller{}
	dir := t.TempDir()
	ctrl.restoreTab(dir)
	tt, v := newTestPanel(t, ctrl, false)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatalf("%s %v, 文本 %q", label, err, tt.Texts())
		}
	}
	v.applySessions([]model.ActiveSessionNodeState{
		{RequestID: "1", ModelName: "gemini-4-neon", FlowPhase: model.PhaseStreamingBack},
		{RequestID: "2", ModelName: "stale", FlowPhase: model.PhaseThinking},
	})
	v.logs.Set([]dispatchItem{
		completedDispatch(model.ActivityLog{ID: "2", ModelID: new("claude-opus"), IsOfficialPassthrough: true, RoutedAccountEmail: new("tester@example.com"), StatusCode: 429}),
		completedDispatch(model.ActivityLog{ID: "3", ModelID: new("cancelled"), StatusCode: 499}),
	})
	tt.Frame()
	if tt.HasText("stale") || !tt.HasText("92%") || !tt.HasText("全部 (3)") {
		t.Fatal(tt.Texts())
	}
	click("异常 (1)")
	if tt.HasText("gemini-4-neon") || tt.HasText("cancelled") {
		t.Fatal(tt.Texts())
	}
	click("异常 (1)")
	if !tt.HasText("gemini-4-neon") {
		t.Fatal("再次点击异常没有取消筛选")
	}
	click("claude-opus")
	if !tt.HasText("te***er@example.com") || tt.HasText("tester@example.com") {
		t.Fatal(tt.Texts())
	}
	click("用量")
	if ctrl.activeTab.Load() != 1 || !tt.HasText("加载中") {
		t.Fatal(tt.Texts())
	}
	ctrl.saveTab()
	reopened := &Controller{}
	reopened.restoreTab(dir)
	if reopened.activeTab.Load() != 1 {
		t.Fatal("重开后未恢复上次的用量视图")
	}
	click("7天")
	if v.period.Peek() != 1 {
		t.Fatal("切换时间范围未生效")
	}
	v.usage.Set(usageResult{period: 1, stats: &model.UsageStats{
		TotalCalls: 2, TotalTokens: 1400, TotalInput: 1200, TotalOutput: 200, CostLowerBound: true, UnpricedCalls: 1, EstimatedCostUsd: 1, CnyRate: 7,
		DailyBuckets: []model.DailyUsageBucket{{Date: "2026-11-02", TotalTokens: 1400, CallCount: 2, CostUsd: 1}},
		ModelBuckets: []model.UsageModelBucket{{ID: "model", DisplayName: "Test model", Calls: 2, TotalTokens: 1400, Input: 1200, Output: 200}},
	}})
	tt.Frame()
	click("成本")
	click("Test model")
	if !tt.HasText("≥¥7.00") || !tt.HasText("2 次调用") || !tt.HasText("未定价") {
		t.Fatal(tt.Texts())
	}
	tt.Resize(trayFlyoutWidth, 320)
	tt.Scroll(ui.Point{X: 100, Y: 210}, 0, 300)
	tt.Frame()
	if row, ok := tt.AccessByRole(ui.RoleButton, "Test model"); !ok || row.Bounds.H <= 0 {
		t.Fatalf("小工作区记录不可访问，%+v", row)
	}
	tt.Resize(trayFlyoutWidth, trayFlyoutHeight)
	click("调度")
	if ctrl.activeTab.Load() != 0 || !tt.HasText("claude-opus") {
		t.Fatal(tt.Texts())
	}
	if u := append(tt.Untracked(), tt.OwnedWrites()...); len(u) > 0 {
		t.Fatalf("原生视图信号异常 %s", strings.Join(u, "\n"))
	}
}

func TestNativeTrayMenu(t *testing.T) {
	shown := false
	ctrl := &Controller{deps: Deps{OnShowWindow: func() { shown = true }}}
	tt, v := newTestPanel(t, ctrl, true)
	for _, strategy := range trayStrategies {
		if !tt.HasText(model.SelectionStrategyLabel(strategy.key, "zh-CN")) {
			t.Fatal(tt.Texts())
		}
	}
	if sw, ok := tt.AccessByRole(ui.RoleSwitch, "账号调度"); !ok || !sw.Checked || sw.Disabled || !tt.HasText("隐藏主窗口") {
		t.Fatal(tt.Texts())
	}
	d := *v.data.Peek()
	d.RelayPoolDisabledReason, d.WindowVisible = "host_only_pool", false
	v.data.Set(&d)
	tt.Frame()
	sw, ok := tt.AccessByRole(ui.RoleSwitch, "账号调度")
	if !ok || sw.Checked || !sw.Disabled || tt.HasText("隐藏主窗口") {
		t.Fatal(tt.Texts())
	}
	tt.MoveTo(sw.Bounds.Center())
	tt.Advance(time.Second)
	if !tt.HasText(v.T("trayMenuNeedMoreHostOnlyPool")) {
		t.Fatalf("禁用调度缺少说明 %v", tt.Texts())
	}
	if err := tt.Click("打开主窗口"); err != nil || !shown {
		t.Fatalf("菜单未打开主窗口 %v", err)
	}
}

func TestNativeTrayMountResume(t *testing.T) {
	for _, menu := range []bool{false, true} {
		ctrl := &Controller{}
		opts := mygo.FlyoutOptions{}
		ctrl.configureFlyout(&opts, menu)
		if opts.Content == nil || opts.URL != "" || opts.FitContent != menu {
			t.Fatalf("原生托盘内容不正确 menu=%v", menu)
		}
		tt := ui.NewTester(func() { ctrl.nativeView(menu) }, trayFlyoutWidth, trayFlyoutHeight)
		tt.SetWindowHidden(true)
		tt.SetPreferences(ui.Preferences{TextScale: 1.25})
		tt.SetWindowHidden(false)
		tt.Frame()
		if !tt.HasText("Antigravity") || len(tt.OwnedWrites()) > 0 || len(tt.Untracked()) > 0 {
			t.Errorf("重显示异常 menu=%t 文本=%q 写入=%v 未跟踪=%v", menu, tt.Texts(), tt.OwnedWrites(), tt.Untracked())
		}
		tt.Close()
	}
}

// 直接驱动原生控件与真实服务，不启动后台任务、系统托盘和外网请求。
func TestNativeTrayMenuCommits(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv(model.AppDataDirEnv, home)
	paths := store.NewAppDataPaths(home)
	cfg, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.Update(func(c *model.AppConfig) error {
		c.Language = "zh-CN"
		c.AccountPoolRelayConfig.Enabled = false
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	accounts, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	if err := accounts.SaveAccounts([]model.AccountInfo{
		{ID: "first", Profile: model.AccountProfile{Email: "first@example.com"}, Tokens: model.OAuthTokens{RefreshToken: "first"}, Status: model.AccountStatusActive},
		{ID: "second", Profile: model.AccountProfile{Email: "second@example.com"}, Tokens: model.OAuthTokens{RefreshToken: "second"}, Status: model.AccountStatusActive},
	}); err != nil {
		t.Fatal(err)
	}
	bus := service.NewEventBus()
	svc := service.NewStudioServiceWithDependencies(cfg, accounts, nil, nil, nil, service.StudioServiceDependencies{Paths: paths, EventBus: bus,
		DesktopHost: service.DesktopHostBridge{IsTrayAvailable: func() bool { return true }},
	})
	ctrl := &Controller{deps: Deps{StudioService: svc, ConfigStore: cfg, EventBus: bus}}
	synctest.Test(t, func(t *testing.T) {
		defer service.CloseStudioService(svc)
		tt := ui.NewTester(func() { ctrl.nativeView(true) }, trayContextMenuWidth, trayContextMenuHeight)
		defer tt.Close()
		settle := func() {
			for range 4 {
				synctest.Wait()
				tt.Frame()
			}
		}
		settle()
		if err := tt.Click("重置优先"); err != nil {
			t.Fatal(err, tt.Texts())
		}
		settle()
		if relay := cfg.GetRelayConfig(); !relay.Enabled || relay.Strategy != model.StrategyResetFirst {
			t.Fatal("策略没有生效", relay, tt.Texts())
		}
		if err := tt.Click("轻量模式"); err != nil {
			t.Fatal(err, tt.Texts())
		}
		settle()
		if !cfg.GetLightweightMode() {
			t.Fatal("轻量模式没有生效", tt.Texts())
		}
		tt.SetWindowHidden(true)
		if err := cfg.Update(func(c *model.AppConfig) error {
			c.AccountPoolRelayConfig.CandidateMinPercent = 2
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		tt.SetWindowHidden(false)
		settle()
		if err := tt.Click("账号调度"); err != nil {
			t.Fatal(err, tt.Texts())
		}
		settle()
		if relay := cfg.GetRelayConfig(); relay.Enabled || relay.CandidateMinPercent != 2 || !cfg.GetLightweightMode() {
			t.Fatal("关闭调度未生效或覆盖轻量偏好", tt.Texts())
		}
	})
}

func TestTraySummaryUsesOneSessionSnapshot(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		paths := store.NewAppDataPaths(t.TempDir())
		cfg, err := store.NewConfigStore(paths)
		if err != nil {
			t.Fatal(err)
		}
		accounts, err := store.NewAccountStore(paths)
		if err != nil {
			t.Fatal(err)
		}
		logs, err := store.NewActivityStore(paths, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer logs.Close()
		server := proxy.NewServer(cfg, accounts, logs, nil, nil, nil)
		reg := server.GetInFlightRegistry()
		defer reg.Close()
		bus := service.NewEventBus()
		svc := service.NewStudioServiceWithDependencies(cfg, accounts, logs, nil, server, service.StudioServiceDependencies{Paths: paths, EventBus: bus})
		defer service.CloseStudioService(svc)
		ctrl := &Controller{deps: Deps{StudioService: svc, ProxyServer: server, ConfigStore: cfg, EventBus: bus}}

		var reads atomic.Int32
		reg.SetExternalSessionsProvider(func(time.Time, []model.ActiveSessionNodeState) []model.ActiveSessionNodeState {
			if reads.Add(1) == 1 {
				return []model.ActiveSessionNodeState{{RequestID: "local_bg_a", ActionKind: "background_task"}}
			}
			return nil
		})
		var panel *trayView
		tt := ui.NewTester(func() {
			panel = newTrayView(ctrl, kit.NewPage(svc, bus, "zh-CN", true, nil), false)
			panel.mount()
		}, trayFlyoutWidth, trayFlyoutHeight)
		defer tt.Close()
		settle := func() {
			for range 4 {
				synctest.Wait()
				tt.Frame()
			}
		}
		settle()
		if n, d := reads.Load(), panel.data.Peek(); n != 1 || !d.loaded || d.ActiveReqs != 1 || panel.active.Peek() != 1 {
			t.Fatalf("读取 %d 次，摘要 %d，浮窗 %d", n, d.ActiveReqs, panel.active.Peek())
		}
		if rows := panel.sessions.Peek(); len(rows) != 1 || rows[0].id != "local_bg_a" {
			t.Fatal("浮窗没有展示摘要对应的会话")
		}

		// 刷新进行中收到更新的会话广播，旧快照晚到时不能把计数清零。
		release := make(chan struct{})
		reg.SetExternalSessionsProvider(func(time.Time, []model.ActiveSessionNodeState) []model.ActiveSessionNodeState {
			<-release
			return nil
		})
		panel.loadSummary()
		synctest.Wait()
		bus.EmitActiveSessions([]model.ActiveSessionNodeState{{RequestID: "a"}, {RequestID: "b"}, {IsRetiring: true}})
		tt.Frame()
		close(release)
		settle()
		if panel.active.Peek() != 2 || panel.data.Peek().ActiveReqs != 2 || len(panel.sessions.Peek()) != 2 {
			t.Fatal("旧摘要覆盖了较新的会话广播")
		}
	})
}

func TestTrayTitleSkipsLocalStepsButKeepsBackgroundTasks(t *testing.T) {
	server := proxy.NewServer(nil, nil, nil, nil, nil, nil)
	reg := server.GetInFlightRegistry()
	defer reg.Close()
	rows := []model.ActiveSessionNodeState{
		{RequestID: "local_step_a_1", ActionKind: "thinking"},
		{RequestID: "tool", ActionKind: "local_tool"},
		{RequestID: "local_bg_b", ActionKind: "background_task"},
		{RequestID: "done", IsRetiring: true},
	}
	reg.SetExternalSessionsProvider(func(time.Time, []model.ActiveSessionNodeState) []model.ActiveSessionNodeState {
		return rows
	})
	snap := collectTraySnapshotWithMetrics(nil, nil, server, nil, nil, nil)
	if snap.InFlightCount != 1 || model.ActiveSessionCount(rows) != 3 {
		t.Fatal("菜单栏只计后台任务，浮窗还应包括两条本地步骤")
	}
}

func TestNativeTrayMotionAndLiveRow(t *testing.T) {
	tt, v := newTestPanel(t, &Controller{}, false)
	tt.Advance(2 * time.Second)
	if tt.FrameRequested() {
		t.Fatal("无在途数据时托盘未停止请求帧")
	}
	rows := []model.ActiveSessionNodeState{
		{RequestID: "active", ModelName: "live", FlowPhase: model.PhaseThinking},
		{RequestID: "next", ModelName: "next", FlowPhase: model.PhaseStreamingBack},
	}
	v.applySessions(rows)
	tt.Frame()
	if !tt.FrameRequested() {
		t.Fatal("在途状态点没有请求后续帧")
	}
	tt.SetWindowHidden(true)
	tt.Advance(time.Second)
	if tt.FrameRequested() {
		t.Fatal("隐藏浮窗仍在请求动效帧")
	}
	tt.SetWindowHidden(false)
	tt.Advance(time.Second)
	if !tt.FrameRequested() {
		t.Fatal("重开窗口后未恢复真实在途圆点动画")
	}
	rowY := func() float32 {
		r, ok := tt.Find("next")
		if !ok {
			t.Fatal("未找到第二行")
		}
		return r.Y
	}
	closed := rowY()
	if err := tt.Click("live"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(40 * time.Millisecond)
	mid := rowY()
	rows[0].TokenCount = 1234
	v.applySessions(rows)
	tt.Advance(250 * time.Millisecond)
	if mid <= closed || mid >= rowY() || !tt.HasText("1.2K") {
		t.Fatalf("详情展开或流式更新中断 %v %v %v %q", closed, mid, rowY(), tt.Texts())
	}
	tt.SetReduceMotion(true)
	tt.Advance(time.Second)
	if err := tt.Click("live"); err != nil {
		t.Fatal(err)
	}
	if rowY() != closed {
		t.Fatal("减少动态效果时折叠未即时生效")
	}
	tt.Advance(time.Second)
	if tt.FrameRequested() {
		t.Fatal("减少动态效果时仍有持续重绘")
	}
}

func TestMenuDismissAndActiveQuit(t *testing.T) {
	quits := 0
	ctrl := &Controller{deps: Deps{OnQuitApp: func() { quits++ }}}
	tt, v := newTestPanel(t, ctrl, true)
	tt.SetReduceMotion(true)
	v.active.Set(2)
	ctrl.menuFlyoutVisible.Store(true)
	click := func(key string) {
		t.Helper()
		if err := tt.Click(v.T(key)); err != nil {
			t.Fatal(err)
		}
	}
	click("trayFooterQuit")
	if !tt.Focused(v.T("commonCancel")) || quits != 0 {
		t.Fatal("有在途会话时退出需确认，默认焦点应在取消")
	}
	tt.Key(0, ui.KeyEscape)
	if !ctrl.HasVisibleFlyout() || tt.HasText(v.T("updateDialogQuitApp")) {
		t.Fatal("Esc 应只关闭确认框")
	}
	click("trayFooterQuit")
	tt.SetWindowHidden(true)
	tt.Frame()
	tt.SetWindowHidden(false)
	tt.Frame()
	if tt.HasText(v.T("updateDialogQuitApp")) {
		t.Fatal("重新展开菜单不应保留退出确认")
	}
	click("commonClose")
	if ctrl.HasVisibleFlyout() || quits != 0 {
		t.Fatal("收起菜单不应退出应用")
	}
	ctrl.menuFlyoutVisible.Store(true)
	click("trayFooterQuit")
	click("updateDialogQuitApp")
	if quits != 1 || ctrl.HasVisibleFlyout() {
		t.Fatal("确认退出后必须先收起菜单并仅退出一次")
	}
}
