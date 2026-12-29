package tray

import (
	"bytes"
	"context"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/apptest"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func TestMain(m *testing.M) {
	os.Exit(apptest.Run(m))
}

func TestTraySnapshotQuotaAndTierContract(t *testing.T) {
	acc := model.AccountInfo{
		ID: "acc_test",
		Profile: model.AccountProfile{
			Email: "developer@example.com",
			Tier:  model.TierUltra, // 假值，无快照时必须忽略
		},
		Tokens: model.OAuthTokens{
			RefreshToken: "rt_test_token",
		},
		Status: model.AccountStatusActive,
	}

	snapBoth := &model.AccountQuotaSnapshot{
		AccountID: acc.ID,
		FetchedAt: time.Now().Unix(),
		Groups: []model.QuotaGroup{
			{
				Family: "gemini",
				Buckets: []model.ModelQuotaInfo{
					{
						ID:                "gemini-5h",
						Window:            model.QuotaWindowFiveHour,
						RemainingFraction: 0.85,
						Percentage:        85,
					},
					{
						ID:                "gemini-weekly",
						Window:            model.QuotaWindowWeekly,
						RemainingFraction: 0.92,
						Percentage:        92,
					},
				},
			},
		},
	}

	// 验证 buildTraySnapshot 正确解析主账号与悬停提示（零 STW 内存读取）
	primaryAcc := acc
	primaryAcc.IsActive = true
	snapProBoth := *snapBoth
	snapProBoth.PaidTierID = "g1-pro-tier"
	snapProBoth.PaidTierName = "Google AI Pro"
	builtSnap := buildTraySnapshot(traySnapshotInput{
		Accounts: []model.AccountInfo{primaryAcc},
		Quotas: map[string]model.AccountQuotaSnapshot{
			primaryAcc.ID: snapProBoth,
		},
		ProxyRunning: true,
		ProxyPort:    8321,
	})
	if builtSnap.PrimaryEmail != "developer@example.com" {
		t.Errorf("builtSnap.PrimaryEmail = %q, want developer@example.com", builtSnap.PrimaryEmail)
	}
	if !strings.Contains(builtSnap.ToolTip, "developer@example.com") {
		t.Errorf("builtSnap.ToolTip = %q, expected primary email", builtSnap.ToolTip)
	}

	resetSnap := buildTraySnapshot(traySnapshotInput{
		Config: model.AppConfig{
			AccountPoolRelayConfig: model.AccountPoolRelayConfig{
				Enabled:  true,
				Strategy: model.StrategyResetFirst,
			},
		},
		Accounts:     []model.AccountInfo{primaryAcc},
		ProxyRunning: true,
		ProxyPort:    8321,
	})
	if resetSnap.StrategyLabel != "重置优先" || !strings.Contains(resetSnap.ToolTip, "重置优先") {
		t.Errorf("resetSnap strategy mismatch: label=%q tooltip=%q", resetSnap.StrategyLabel, resetSnap.ToolTip)
	}
	if strings.Contains(resetSnap.ToolTip, "代跑") || strings.Contains(resetSnap.ToolTip, "接力") {
		t.Errorf("legacy relay wording leaked into tooltip: %q", resetSnap.ToolTip)
	}
}

func TestTraySnapshotLanguage(t *testing.T) {
	in := traySnapshotInput{
		Config:       model.AppConfig{Language: "en-GB", AccountPoolRelayConfig: model.AccountPoolRelayConfig{Enabled: true, Strategy: model.StrategyResetFirst}},
		ProxyRunning: true, ProxyPort: 8321, InFlightCount: 1, Metrics: model.TodayTrayMetrics{AvgLatencySec: 1.2},
	}
	if got := buildTraySnapshot(in).ToolTip; got != "Antigravity Studio · Reset First · 1 session · Latency 1.20s" {
		t.Fatalf("unexpected English tooltip %q", got)
	}
	in.Config.Language = "zh-Hans"
	if got := buildTraySnapshot(in).ToolTip; got != "Antigravity Studio · 重置优先 · 1 个会话 · 耗时 1.20s" {
		t.Fatalf("unexpected Chinese tooltip %q", got)
	}
	in.Config.Language = "zh-Hant"
	if got := buildTraySnapshot(in).ToolTip; got != "Antigravity Studio · 重設優先 · 1 個對話 · 耗時 1.20s" {
		t.Fatalf("unexpected Traditional Chinese tooltip %q", got)
	}
}

func TestTraySnapshotVisualStatePriority(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	cfgStore, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatalf("NewConfigStore: %v", err)
	}
	accStore, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatalf("NewAccountStore: %v", err)
	}

	acc1 := model.AccountInfo{
		ID: "acc_primary",
		Profile: model.AccountProfile{
			Email: "primary@example.com",
		},
		Tokens: model.OAuthTokens{
			RefreshToken: "rt_primary",
		},
		Status:   model.AccountStatusActive,
		IsActive: true,
	}
	acc2 := model.AccountInfo{
		ID: "acc_backup",
		Profile: model.AccountProfile{
			Email: "backup@example.com",
		},
		Tokens: model.OAuthTokens{
			RefreshToken: "rt_backup",
		},
		Status: model.AccountStatusActive,
	}
	accounts := []model.AccountInfo{acc1, acc2}
	if err := accStore.SaveAccounts(accounts); err != nil {
		t.Fatalf("SaveAccounts: %v", err)
	}

	accountPool := pool.NewAccountPool(accStore, pool.WithConfigStore(cfgStore))
	cfg := cfgStore.Get()

	// 1. Idle 优先级：正常代理，无在途，无代跑，无阻断
	snapIdle := buildTraySnapshot(traySnapshotInput{
		Config:        cfg,
		Accounts:      accounts,
		ProxyRunning:  true,
		ProxyPort:     8321,
		InFlightCount: 0,
		AccountPool:   accountPool,
	})
	if snapIdle.VisualState != trayStateIdle {
		t.Errorf("snapIdle.VisualState = %v, want trayStateIdle", snapIdle.VisualState)
	}

	// 2. 接力代跑 Warning 优先级（高于 Idle）
	relayAssignments := []model.RelayServingAssignment{
		{
			HostAccountID:    acc1.ID,
			ServingAccountID: acc2.ID,
			SuspendedReason:  model.SuspendedReasonRateLimited,
		},
	}
	snapRelay := buildTraySnapshot(traySnapshotInput{
		Config:           cfg,
		Accounts:         accounts,
		ProxyRunning:     true,
		ProxyPort:        8321,
		InFlightCount:    0,
		AccountPool:      accountPool,
		RelayAssignments: relayAssignments,
	})
	if snapRelay.VisualState != trayStateWarning {
		t.Errorf("snapRelay.VisualState = %v, want trayStateWarning", snapRelay.VisualState)
	}
	if !snapRelay.RelayActive {
		t.Errorf("snapRelay.RelayActive = false, want true")
	}

	// 3. InFlight Active 优先级（高于接力代跑 Warning）
	snapActive := buildTraySnapshot(traySnapshotInput{
		Config:           cfg,
		Accounts:         accounts,
		ProxyRunning:     true,
		ProxyPort:        8321,
		InFlightCount:    3,
		AccountPool:      accountPool,
		RelayAssignments: relayAssignments,
	})
	if snapActive.VisualState != trayStateActive {
		t.Errorf("snapActive.VisualState = %v, want trayStateActive", snapActive.VisualState)
	}

	// 4. 阻断 Warning 优先级（高于 InFlight Active）：
	// 标记全池限流冷却
	accountPool.MarkCooldown(acc1.ID, 60*time.Second)
	accountPool.MarkCooldown(acc2.ID, 60*time.Second)
	snapBlocked := buildTraySnapshot(traySnapshotInput{
		Config:           cfg,
		Accounts:         accounts,
		ProxyRunning:     true,
		ProxyPort:        8321,
		InFlightCount:    3,
		AccountPool:      accountPool,
		RelayAssignments: relayAssignments,
	})
	if snapBlocked.VisualState != trayStateWarning {
		t.Errorf("snapBlocked.VisualState = %v, want trayStateWarning", snapBlocked.VisualState)
	}
	if !snapBlocked.RateLimitedBlocked {
		t.Errorf("snapBlocked.RateLimitedBlocked = false, want true")
	}

	// 5. Error 优先级（最高，高于阻断 Warning 与 InFlight Active）
	snapError := buildTraySnapshot(traySnapshotInput{
		Config:           cfg,
		Accounts:         accounts,
		ProxyRunning:     false,
		ProxyPort:        0,
		InFlightCount:    3,
		AccountPool:      accountPool,
		RelayAssignments: relayAssignments,
	})
	if snapError.VisualState != trayStateError {
		t.Errorf("snapError.VisualState = %v, want trayStateError", snapError.VisualState)
	}
}

func TestFormatDarwinTrayTitle(t *testing.T) {
	// 离线
	offlineSnap := traySnapshot{ProxyRunning: false, ProxyPort: 0}
	if got := formatDarwinTrayTitle(offlineSnap); got != " !" {
		t.Errorf("formatDarwinTrayTitle(offline) = %q, want ' !'", got)
	}

	// 个位数在途
	singleInFlight := traySnapshot{ProxyRunning: true, ProxyPort: 8321, InFlightCount: 3}
	if got := formatDarwinTrayTitle(singleInFlight); got != " 3" {
		t.Errorf("formatDarwinTrayTitle(3) = %q, want ' 3'", got)
	}

	// 两位数在途
	doubleInFlight := traySnapshot{ProxyRunning: true, ProxyPort: 8321, InFlightCount: 12}
	if got := formatDarwinTrayTitle(doubleInFlight); got != " 12" {
		t.Errorf("formatDarwinTrayTitle(12) = %q, want ' 12'", got)
	}

	// 429 阻断
	blockedSnap := traySnapshot{ProxyRunning: true, ProxyPort: 8321, InFlightCount: 0, RateLimitedBlocked: true}
	if got := formatDarwinTrayTitle(blockedSnap); got != " 429" {
		t.Errorf("formatDarwinTrayTitle(blocked) = %q, want ' 429'", got)
	}

	// 正常空闲
	idleSnap := traySnapshot{ProxyRunning: true, ProxyPort: 8321, InFlightCount: 0, RateLimitedBlocked: false}
	if got := formatDarwinTrayTitle(idleSnap); got != "" {
		t.Errorf("formatDarwinTrayTitle(idle) = %q, want ''", got)
	}

	// 纯图标模式
	iconOnlySnap := traySnapshot{
		ProxyRunning:  true,
		ProxyPort:     8321,
		InFlightCount: 5,
		TrayConfig: model.TrayTitleConfig{
			ShowOnlyIcon: true,
		},
	}
	if got := formatDarwinTrayTitle(iconOnlySnap); got != "" {
		t.Errorf("formatDarwinTrayTitle(iconOnly) = %q, want ''", got)
	}

	// 多指标紧凑风格
	compactSnap := traySnapshot{
		ProxyRunning:  true,
		ProxyPort:     8321,
		InFlightCount: 2,
		AvgLatencySec: 1.25,
		AvgTPS:        45.2,
		LatestModel:   "gemini-3.5-flash-lite",
		TrayConfig: model.TrayTitleConfig{
			ShowActiveSessions: true,
			ShowAvgDuration:    true,
			ShowTPS:            true,
			ShowLatestModel:    true,
			Style:              model.TrayTitleStyleCompact,
		},
	}
	wantCompact := " 2 · 1.25s · 45.2t/s · gemini-3.5-flash-lite"
	if got := formatDarwinTrayTitle(compactSnap); got != wantCompact {
		t.Errorf("formatDarwinTrayTitle(compact) = %q, want %q", got, wantCompact)
	}

	// 多指标紧凑风格（BYOK 原样展示）
	compactByokSnap := traySnapshot{
		ProxyRunning:  true,
		ProxyPort:     8321,
		InFlightCount: 1,
		AvgLatencySec: 10.59,
		AvgTPS:        136.2,
		LatestModel:   "auto/deepseek-4.1-flash (MAX)",
		TrayConfig: model.TrayTitleConfig{
			ShowActiveSessions: true,
			ShowAvgDuration:    true,
			ShowTPS:            true,
			ShowLatestModel:    true,
			Style:              model.TrayTitleStyleCompact,
		},
	}
	wantCompactByok := " 1 · 10.59s · 136.2t/s · auto/deepseek-4.1-flash (MAX)"
	if got := formatDarwinTrayTitle(compactByokSnap); got != wantCompactByok {
		t.Errorf("formatDarwinTrayTitle(compactByok) = %q, want %q", got, wantCompactByok)
	}

	// 多指标微标签风格 (默认中文)
	labeledSnapZh := traySnapshot{
		ProxyRunning:  true,
		ProxyPort:     8321,
		InFlightCount: 2,
		AvgLatencySec: 1.25,
		AvgTPS:        45.2,
		LatestModel:   "claude-sonnet-4",
		Language:      "zh-CN",
		TrayConfig: model.TrayTitleConfig{
			ShowActiveSessions: true,
			ShowAvgDuration:    true,
			ShowTPS:            true,
			ShowLatestModel:    true,
			Style:              model.TrayTitleStyleLabeled,
		},
	}
	wantLabeledZh := " 会话 2 · 耗时 1.25s · TPS 45.2 · claude-sonnet-4"
	if got := formatDarwinTrayTitle(labeledSnapZh); got != wantLabeledZh {
		t.Errorf("formatDarwinTrayTitle(labeledZh) = %q, want %q", got, wantLabeledZh)
	}

	// 多指标微标签风格 (英文)
	labeledSnapEn := traySnapshot{
		ProxyRunning:  true,
		ProxyPort:     8321,
		InFlightCount: 2,
		AvgLatencySec: 1.25,
		AvgTPS:        45.2,
		LatestModel:   "claude-sonnet-4",
		Language:      "en-US",
		TrayConfig: model.TrayTitleConfig{
			ShowActiveSessions: true,
			ShowAvgDuration:    true,
			ShowTPS:            true,
			ShowLatestModel:    true,
			Style:              model.TrayTitleStyleLabeled,
		},
	}
	wantLabeledEn := " SES 2 · LAT 1.25s · TPS 45.2 · claude-sonnet-4"
	if got := formatDarwinTrayTitle(labeledSnapEn); got != wantLabeledEn {
		t.Errorf("formatDarwinTrayTitle(labeledEn) = %q, want %q", got, wantLabeledEn)
	}
}

func TestTrayIconCacheEncoding(t *testing.T) {
	testTrayIconSolidMac, err := os.ReadFile(filepath.Join("..", "..", "assets", "tray-icon-solid.png"))
	if err != nil {
		t.Fatalf("read test tray icon: %v", err)
	}
	cache := newTrayIconCache(testTrayIconSolidMac)

	states := []trayVisualState{
		trayStateIdle,
		trayStateActive,
		trayStateWarning,
		trayStateError,
	}
	themes := []bool{true, false}

	for _, state := range states {
		for _, dark := range themes {
			pngBytes, isTemplate := cache.Icon(state, dark)
			if len(pngBytes) == 0 {
				t.Fatalf("empty png bytes for state=%v dark=%v", state, dark)
			}

			if state == trayStateIdle {
				if !isTemplate {
					t.Errorf("expected isTemplate=true for idle state")
				}
			} else {
				if isTemplate {
					t.Errorf("expected isTemplate=false for state=%v", state)
				}
			}

			img, err := png.Decode(bytes.NewReader(pngBytes))
			if err != nil {
				t.Fatalf("failed to decode generated png (state=%v, dark=%v): %v", state, dark, err)
			}
			bounds := img.Bounds()
			if bounds.Dx() != 64 || bounds.Dy() != 64 {
				t.Errorf("unexpected image bounds: %dx%d, want 64x64", bounds.Dx(), bounds.Dy())
			}

			// 验证二次调用复用同一底层切片缓存
			secondBytes, _ := cache.Icon(state, dark)
			if unsafe.SliceData(pngBytes) != unsafe.SliceData(secondBytes) {
				t.Errorf("cache failed to reuse slice buffer for state=%v dark=%v", state, dark)
			}
		}
	}
}

func TestCloseWhileTrayRefreshNeedsMainThread(t *testing.T) {
	server := proxy.NewServer(nil, nil, nil, nil, nil, nil)
	defer server.Stop()
	var ctrl *Controller
	var err error
	var updates atomic.Int32
	mygo.RunOnMain(func() {
		ctrl, err = NewController(Deps{
			ProxyServer: server,
			IsPrivate:   func() bool { updates.Add(1); return false },
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	defer ctrl.tray.Destroy()
	defer mygo.RunOnMain(ctrl.Close)

	// 把后台刷新停在读取会话的阶段，等主线程进入退出流程后再返回快照。
	reading, resume := make(chan struct{}), make(chan struct{})
	server.GetInFlightRegistry().SetExternalSessionsProvider(func(time.Time, []model.ActiveSessionNodeState) []model.ActiveSessionNodeState {
		close(reading)
		<-resume
		return nil
	})
	ctrl.RequestRefresh()
	select {
	case <-reading:
	case <-time.After(2 * time.Second):
		close(resume)
		t.Fatal("tray refresh did not start")
	}

	stopped := make(chan struct{})
	mygo.RunOnMain(func() {
		// 模拟 Close 取消并等待 runLoop。限时等待，避免回归时卡住整个测试进程。
		ctrl.cancel()
		close(resume)
		go func() {
			ctrl.wg.Wait()
			close(stopped)
		}()
		select {
		case <-stopped:
		case <-time.After(2 * time.Second):
			t.Error("tray shutdown waited for a main-thread update")
		}
	})
	<-stopped
	mygo.RunOnMain(func() {}) // 排空已入队的刷新
	if got := updates.Load(); got != 1 {
		t.Fatalf("got %d updates, want only the initial refresh", got)
	}
}

func TestHideFlyoutNotifiesDesktopOnce(t *testing.T) {
	icon, err := mygo.NewTray(mygo.TrayOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer icon.Destroy()
	f := mygo.NewFlyout(mygo.FlyoutOptions{
		Tray: icon, Placement: mygo.PlacementBottom, Hidden: true,
		Content: ui.View(func() { ui.Text("Panel") }),
	})
	defer f.Destroy()

	var events []bool
	ctrl := &Controller{flyout: f}
	ctrl.deps.OnFlyoutVisibilityChanged = func(visible bool) { events = append(events, visible) }
	ctrl.bindFlyout(f, false)
	defer ctrl.cancelFlyoutIdleTimer()

	f.Show()
	ctrl.HideFlyout()
	ctrl.HideFlyout()
	if f.IsVisible() || ctrl.HasVisibleFlyout() || !slices.Equal(events, []bool{true, false}) {
		t.Fatalf("window visible=%t, controller visible=%t, events=%v, want hidden with [true false]", f.IsVisible(), ctrl.HasVisibleFlyout(), events)
	}
}

func TestCancelledFlyoutTimerCannotReleaseWindow(t *testing.T) {
	window := &mygo.Window{}
	ctrl := &Controller{flyout: window}
	oldSeq := ctrl.flyoutIdleSeq
	ctrl.cancelFlyoutIdleTimer()
	ctrl.releaseIdleFlyout(oldSeq)
	if ctrl.flyout != window {
		t.Fatal("过期定时器回收了仍在使用的浮窗")
	}
}

func TestTrayLightweightModeLifecycleContract(t *testing.T) {
	if trayFlyoutWidth != 368 {
		t.Fatalf("trayFlyoutWidth = %d, want 368", trayFlyoutWidth)
	}
	if trayFlyoutHeight != 600 {
		t.Fatalf("trayFlyoutHeight = %d, want 600", trayFlyoutHeight)
	}
	if trayContextMenuWidth != 264 {
		t.Fatalf("trayContextMenuWidth = %d, want 264", trayContextMenuWidth)
	}
	if trayContextMenuMinHeight != 140 || trayContextMenuMaxHeight != 480 {
		t.Fatalf("unexpected context menu height bounds: min=%d max=%d", trayContextMenuMinHeight, trayContextMenuMaxHeight)
	}
	if trayFlyoutLightweightIdleTimeout != 20*time.Second {
		t.Fatalf("trayFlyoutLightweightIdleTimeout = %v, want 20s", trayFlyoutLightweightIdleTimeout)
	}
	if trayFlyoutNormalIdleTimeout != 60*time.Second {
		t.Fatalf("trayFlyoutNormalIdleTimeout = %v, want 60s", trayFlyoutNormalIdleTimeout)
	}

	var lightweight atomic.Bool
	var preferred atomic.Bool
	lightweight.Store(true)
	preferred.Store(true)

	ctx, cancel := context.WithCancel(context.Background())
	ctrl := &Controller{
		deps: Deps{
			IsLightweightMode:      lightweight.Load,
			IsLightweightPreferred: preferred.Load,
		},
		refreshCh: make(chan struct{}, 1),
		ctx:       ctx,
		cancel:    cancel,
	}
	if got := ctrl.currentFlyoutIdleTimeout(); got != 20*time.Second {
		t.Fatalf("lightweight currentFlyoutIdleTimeout = %v, want 20s", got)
	}
	lightweight.Store(false)
	if got := ctrl.currentFlyoutIdleTimeout(); got != 60*time.Second {
		t.Fatalf("normal currentFlyoutIdleTimeout = %v, want 60s", got)
	}
	if !ctrl.isLightweightPreferred() {
		t.Fatalf("expected isLightweightPreferred() to preserve true preference when temporarily showing main window")
	}
	lightweight.Store(true)

	// 1. 预置一个挂起的 idle 定时器，验证退出轻量模式时能立即取消并置空
	ctrl.flyoutMu.Lock()
	ctrl.flyoutIdleTimer = time.NewTimer(time.Hour)
	ctrl.flyoutMu.Unlock()

	lightweight.Store(false)
	ctrl.OnLightweightModeChanged(false)

	ctrl.flyoutMu.Lock()
	hasTimerAfterDisable := ctrl.flyoutIdleTimer != nil
	ctrl.flyoutMu.Unlock()
	if hasTimerAfterDisable {
		t.Fatalf("expected flyoutIdleTimer to be cleared when lightweight mode is disabled")
	}

	// 验证 RequestRefresh 已被触发
	select {
	case <-ctrl.refreshCh:
	default:
		t.Fatalf("expected OnLightweightModeChanged to trigger RequestRefresh")
	}

	// 2. 轻量模式下当 flyout 与 menuFlyout 均为 nil 时，HideFlyout / HideMenuFlyout 清理状态且不挂定时器
	lightweight.Store(true)
	ctrl.flyoutMu.Lock()
	ctrl.pendingMenuShow = true
	ctrl.flyoutMu.Unlock()

	ctrl.HideFlyout()
	ctrl.HideMenuFlyout()
	ctrl.OnLightweightModeChanged(true)

	ctrl.flyoutMu.Lock()
	hasTimerWithoutFlyout := ctrl.flyoutIdleTimer != nil
	pendingAfterHide := ctrl.pendingMenuShow
	ctrl.flyoutMu.Unlock()
	if hasTimerWithoutFlyout {
		t.Fatalf("expected no flyoutIdleTimer when flyout and menuFlyout are nil")
	}
	if pendingAfterHide {
		t.Fatalf("expected HideMenuFlyout() to clear pendingMenuShow")
	}

	// 3. 验证 Close() 能安全停止挂起的定时器
	ctrl.flyoutMu.Lock()
	ctrl.flyoutIdleTimer = time.NewTimer(time.Hour)
	ctrl.flyoutMu.Unlock()

	ctrl.Close()

	ctrl.flyoutMu.Lock()
	hasTimerAfterClose := ctrl.flyoutIdleTimer != nil
	ctrl.flyoutMu.Unlock()
	if hasTimerAfterClose {
		t.Fatalf("expected Close() to stop and clear flyoutIdleTimer")
	}
}

func TestTrayContextMenuIcons(t *testing.T) {
	sdfs := []func(float64, float64) float64{
		drawFlyoutIconSDF,
		drawWindowShowIconSDF,
		drawWindowHideIconSDF,
		drawFeatherIconSDF,
		drawPowerIconSDF,
	}
	for idx, sdf := range sdfs {
		raw := renderMenuTemplateIconPNG(sdf)
		if len(raw) == 0 {
			t.Fatalf("template icon %d returned empty PNG", idx)
		}
		decoded, err := png.Decode(bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("template icon %d decode error: %v", idx, err)
		}
		if decoded.Bounds().Dx() != 32 || decoded.Bounds().Dy() != 32 {
			t.Errorf("template icon %d bounds = %v, want 32x32", idx, decoded.Bounds())
		}
	}
}

func TestNativeTraySizesRespectTextScale(t *testing.T) {
	for _, tc := range []struct {
		scale                        float64
		panelW, panelH, menuW, menuH int
	}{
		{0.75, 368, 600, 264, 336},
		{1.08, 398, 648, 286, 363},
		{1.25, 460, 750, 330, 420},
		{3, 736, 1000, 528, 672},
	} {
		w, h := defaultMainFlyoutSize(tc.scale)
		mw, mh := defaultMenuFlyoutSize(tc.scale)
		if w != tc.panelW || h != tc.panelH || mw != tc.menuW || mh != tc.menuH {
			t.Fatalf("scale %v: panel %dx%d, menu %dx%d", tc.scale, w, h, mw, mh)
		}
	}
}

func TestControllerHasVisibleFlyoutAtomicRace(t *testing.T) {
	var nilCtrl *Controller
	if nilCtrl.HasVisibleFlyout() {
		t.Fatal("nil controller must report false")
	}
	ctrl := &Controller{}
	if ctrl.HasVisibleFlyout() {
		t.Fatal("zero controller must report false")
	}

	var wg sync.WaitGroup
	for i := range 6 {
		worker := i
		wg.Go(func() {
			for j := range 100 {
				ctrl.flyoutVisible.Store((worker+j)%3 == 0)
				ctrl.menuFlyoutVisible.Store((worker+j)%2 == 0)
				_ = ctrl.HasVisibleFlyout()
			}
		})
	}
	wg.Wait()

	ctrl.flyoutVisible.Store(false)
	ctrl.menuFlyoutVisible.Store(true)
	if !ctrl.HasVisibleFlyout() {
		t.Fatal("menuFlyoutVisible=true should make HasVisibleFlyout true")
	}
	ctrl.menuFlyoutVisible.Store(false)
	if ctrl.HasVisibleFlyout() {
		t.Fatal("both flyout flags false should make HasVisibleFlyout false")
	}
}
