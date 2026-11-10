package main

import (
	"bytes"
	"context"
	"image/color"
	"image/png"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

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

	// 1. 验证无快照时忽略 Profile.Tier 假值，且无配额伪造
	if got := resolveSnapshotTier(nil); got != "" {
		t.Fatalf("resolveSnapshotTier(nil) = %q, want empty string", got)
	}
	if got := formatAccountQuotaSummary(acc, nil, nil, nil); got != "" {
		t.Fatalf("formatAccountQuotaSummary(nil) = %q, want empty string", got)
	}

	// 2. 验证仅有 5h 桶时绝不伪造周窗口
	snap5hOnly := &model.AccountQuotaSnapshot{
		AccountID: acc.ID,
		FetchedAt: time.Now().Unix(),
		Groups: []model.QuotaGroup{
			{
				Family: "gemini",
				Buckets: []model.ModelQuotaInfo{
					{
						ID:                "gemini-5h",
						Window:            model.QuotaWindowFiveHour,
						RemainingFraction: 0.854,
						Percentage:        85,
					},
				},
			},
		},
	}
	summary5h := formatAccountQuotaSummary(acc, snap5hOnly, nil, nil)
	if !strings.Contains(summary5h, "5h 85%") {
		t.Errorf("expected 5h 85%% in summary, got %q", summary5h)
	}
	if strings.Contains(summary5h, "周") {
		t.Errorf("weekly quota must not be fabricated when missing, got %q", summary5h)
	}

	// 3. 验证仅有周桶（无 5h 桶）时不误显 5h 0%
	snapWeeklyOnly := &model.AccountQuotaSnapshot{
		AccountID: acc.ID,
		FetchedAt: time.Now().Unix(),
		Groups: []model.QuotaGroup{
			{
				Family: "gemini",
				Buckets: []model.ModelQuotaInfo{
					{
						ID:                "gemini-weekly",
						Window:            model.QuotaWindowWeekly,
						RemainingFraction: 0.60,
						Percentage:        60,
					},
				},
			},
		},
	}
	summaryWeekly := formatAccountQuotaSummary(acc, snapWeeklyOnly, nil, nil)
	if summaryWeekly != "周 60%" {
		t.Errorf("summaryWeekly = %q, want '周 60%%'", summaryWeekly)
	}

	// 4. 验证 PaidTierID: "g1-pro-tier" 正确识别为 Pro
	snapPaidPro := &model.AccountQuotaSnapshot{
		AccountID:     acc.ID,
		FetchedAt:     time.Now().Unix(),
		PaidTierID:    "g1-pro-tier",
		PaidTierName:  "Google AI Pro",
		CurrentTierID: "free-tier",
	}
	if got := resolveSnapshotTier(snapPaidPro); got != "Pro" {
		t.Errorf("resolveSnapshotTier(snapPaidPro) = %q, want 'Pro'", got)
	}

	// 验证双窗口同时存在时正常拼接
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
	if got := formatAccountQuotaSummary(acc, snapBoth, nil, nil); got != "5h 85% · 周 92%" {
		t.Errorf("summaryBoth = %q, want '5h 85%% · 周 92%%'", got)
	}

	// 5. 验证 buildTraySnapshot 正确解析主账号与悬停提示（零 STW 内存读取）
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
	cache := newTrayIconCache(trayIconSolidMac)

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

	var lightweight atomic.Bool
	lightweight.Store(true)

	ctx, cancel := context.WithCancel(context.Background())
	ctrl := &trayController{
		deps: trayControllerDeps{
			IsLightweightMode: lightweight.Load,
		},
		refreshCh: make(chan struct{}, 1),
		ctx:       ctx,
		cancel:    cancel,
	}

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
	dotPNG := renderMenuStatusDotPNG(color.NRGBA{R: 16, G: 185, B: 129, A: 255})
	if len(dotPNG) == 0 {
		t.Fatalf("renderMenuStatusDotPNG returned empty slice")
	}
	img, err := png.Decode(bytes.NewReader(dotPNG))
	if err != nil {
		t.Fatalf("failed to decode status dot PNG: %v", err)
	}
	if img.Bounds().Dx() != 32 || img.Bounds().Dy() != 32 {
		t.Errorf("unexpected dot PNG bounds: %v, want 32x32", img.Bounds())
	}

	sdfs := []func(float64, float64) float64{
		drawFlyoutIconSDF,
		drawLayersIconSDF,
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
