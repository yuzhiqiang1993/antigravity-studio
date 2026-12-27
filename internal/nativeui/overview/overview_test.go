package overview

import (
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 全部事件从内存注入，窗口、剪贴板、宿主进程与账号库均不接入系统。
func TestOverviewLifecycle(t *testing.T) {
	var d *dashboard
	var route string
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(12)).Children(func() {
			d = newDashboard(kit.NewPage(nil, nil, "zh-CN", true, func(dest string) { route = dest }))
			d.render()
		})
	}, 1080, 700)
	defer tt.Close()
	tt.SetReduceMotion(true)
	d.hub.Set(gateway{9210, true, 23, "2.34 s", model.SelectionStrategyLabel(model.StrategyRoundRobin, d.Lang)})
	d.setHosts([]model.HostDetailedStatus{
		{Type: "app", IsInstalled: true, IsRunning: true, CanLaunch: true, CanDisable: true, IntegrationState: model.IntegrationManaged},
		{Type: "vscode", IsInstalled: true, CanLaunch: true, CanEnable: true},
		{Type: "ide"}, {Type: "cli", IsInstalled: true, CanEnable: true},
	})
	tt.Frame()
	if len(d.hosts.Peek()) != 4 || !tt.HasText(d.T("routingIdleTitle")) {
		t.Fatal("没有收到完整的宿主快照或待命状态")
	}
	if err := tt.Click(d.T("hostOtherToolsToggle")); err != nil || !tt.HasText(hostName("cli")) {
		t.Fatalf("未能展开未接入宿主 %v", err)
	}
	if err := tt.Click(d.T("hostOtherToolsToggle")); err != nil {
		t.Fatal(err)
	}
	entry := model.ActiveSessionNodeState{RequestID: "a", SessionID: "s", SessionTitle: "private-project", AccountEmail: "example@local.invalid", SourceHost: "vscode", ModelName: "test-model", IsOfficial: true, FlowPhase: model.PhaseThinking, QuotaBadgeText: "5h 82.37%"}
	d.receiveTopology(model.TopologyEvent{Type: "request_start", RequestID: entry.RequestID})
	d.receiveSessions([]model.ActiveSessionNodeState{entry, {RequestID: "retired", IsRetiring: true}})
	tt.Frame()
	if len(d.live.Peek()) != 1 || !tt.HasText("5h 82.37%") || d.live.Peek()[0].host != model.HostTypeExtension {
		t.Fatal("退场节点、宿主别名或额度错误")
	}
	if err := tt.Click(model.LoopbackAddress(9210)); err != nil {
		t.Fatal(err)
	}
	if tt.Clipboard() != model.LoopbackHTTPURL(9210) {
		t.Fatal("复制的不是实际监听地址")
	}
	if err := tt.Click(d.T("hostRestart")); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText(d.T("hostRestartConfirmTitle", "hostName", hostName("app"))) {
		t.Fatal("重启前未确认")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if err := tt.Click(d.T("activityDetailTitle")); err != nil {
		t.Fatal(err)
	}
	d.recent.Set([]record{completedRecord(model.ActivityLog{ID: "a", Timestamp: entry.ActionStartedAtMs, StatusCode: 429, IsOfficialPassthrough: true, SessionTitle: &entry.SessionTitle, RoutedAccountEmail: &entry.AccountEmail}, d.Lang)})
	d.receiveSessions(nil)
	tt.Frame()
	if !tt.HasText(d.T("topologyTickerRateLimited")) || len(d.feed.Peek()) != 1 {
		t.Fatal("终态没有接替同请求在途详情")
	}
	for _, text := range tt.Texts() {
		if strings.Contains(text, entry.AccountEmail) || strings.Contains(text, entry.SessionTitle) {
			t.Fatal("隐私模式泄露标题或邮箱")
		}
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(3 * time.Second)
	if err := tt.Click(d.T("dispatchTableOpenAll")); err != nil || route != "activity" {
		t.Fatalf("打开日志失败 %v", err)
	}
	tt.Resize(720, 660)
	tt.Frame()
	tt.Resize(1080, 700)
	tt.Frame()
	if len(tt.Untracked())+len(tt.OwnedWrites()) != 0 {
		t.Errorf("未追踪的读取 %v，构建时写入 %v", tt.Untracked(), tt.OwnedWrites())
	}
}

func TestLaunchAndEnhancementDialogs(t *testing.T) {
	var d *dashboard
	open := ui.NewSignal(false)
	tt := ui.NewTester(func() {
		d = newDashboard(kit.NewPage(nil, nil, "en-US", false, func(string) {}))
		ui.DialogFor(d.preflight, d.preflightDialog)
		ui.DialogFor(d.editPath, d.pathDialog)
		ui.Dialog(open, func(panel ui.Element) {
			panel.Style(s.Width(710), s.Gap(12))
			d.hostEnhancements(func(key string) { d.editPath.Set(&pathSettings{key: key}) })
		})
	}, 1080, 700)
	defer tt.Close()
	tt.SetReduceMotion(true)
	d.preflight.Set(&launchCheck{key: model.HostTypeApp, action: "launch", result: model.HostLaunchPreflightResult{Status: model.HostLaunchPreflightWarning, LocalGeminiApiKeyActive: true}})
	tt.Frame()
	if err := tt.Click(d.T("hostLaunchPreflightClearAndLaunch")); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText(d.T("hostLocalApiKeyConfirmTitle")) {
		t.Fatal("清除本地密钥未二次确认")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if !tt.HasText(d.T("hostLaunchPreflightForceLocalKey")) {
		t.Fatal("取消清除后未回到预检选择")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	const sample = "hidden-value"
	d.editPath.Set(&pathSettings{key: model.HostTypeIDE, args: "--api-key=" + sample})
	tt.Frame()
	if !tt.HasText(d.T("settingsHostLaunchArgsLabel")) || tt.HasText(sample) {
		t.Fatal("启动参数泄露密钥")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	d.cdp.Set([]model.HostCDPStatus{{HostType: model.HostTypeApp, State: model.HostCDPStateInjected}})
	open.Set(true)
	tt.Frame()
	if !tt.HasText(d.T("composerHudStopHostBtn")) || !tt.HasText(d.T("composerHudClientPathBtn")) {
		t.Fatal("缺少客户端控制或路径入口")
	}
	if err := tt.Click(d.T("composerHudClientPathBtn")); err != nil || d.editPath.Peek() == nil || d.editPath.Peek().key != model.HostTypeApp {
		t.Fatal("路径入口未传递当前宿主")
	}
	if len(tt.Untracked())+len(tt.OwnedWrites()) != 0 {
		t.Errorf("未追踪的读取 %v，构建时写入 %v", tt.Untracked(), tt.OwnedWrites())
	}
}

func TestTopologyLayoutAndRouting(t *testing.T) {
	var d *dashboard
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(12)).Children(func() {
			d = newDashboard(kit.NewPage(nil, nil, "zh-CN", false, func(string) {}))
			d.render()
		})
	}, 1080, 700)
	defer tt.Close()
	var hosts []model.HostDetailedStatus
	var live []model.ActiveSessionNodeState
	for _, k := range hostOrder {
		hosts = append(hosts, model.HostDetailedStatus{Type: k, IsInstalled: true, CanLaunch: true, CanDisable: true, IsRunning: k != "cli", IntegrationState: model.IntegrationManaged})
		if k == "cli" {
			continue
		}
		live = append(live, model.ActiveSessionNodeState{RequestID: k, SourceHost: k, ModelName: "example-model-" + k, IsOfficial: true, AccountEmail: k + "@local.invalid", FlowPhase: model.PhaseThinking})
	}
	d.hub.Set(gateway{model.DefaultGoProxyPort, true, 1, "1.25 s", model.SelectionStrategyLabel(model.StrategyFailoverRelay, d.Lang)})
	d.setHosts(hosts)
	d.receiveSessions(live)
	tt.Frame()
	bounds := func(name string) ui.Rect {
		t.Helper()
		r, ok := tt.Find(name)
		if !ok || r.W <= 0 || r.H <= 0 {
			t.Fatalf("缺少可见元素 %s", name)
		}
		return r
	}
	left, center, right := bounds(hostName("app")), bounds(model.LoopbackAddress(model.DefaultGoProxyPort)), bounds("app@local.invalid")
	if left.X+left.W >= center.X || center.X+center.W >= right.X || bounds(d.T("dispatchTableTitle")).Y > 670 {
		t.Fatal("三栏被挤压，或首屏不可见调度记录")
	}
	d.receiveTopology(model.TopologyEvent{Type: "token_chunk", RequestID: "app"})
	tt.Frame()
	tt.Advance(time.Second)
	tt.SetWindowHidden(true)
	tt.Advance(time.Second)
	before := tt.Stats().Frames
	tt.Advance(2 * time.Second)
	if frames := tt.Stats().Frames - before; frames != 0 {
		t.Fatalf("隐藏期间拓扑图仍重绘 %d 帧", frames)
	}
	tt.SetWindowHidden(false)
	tt.Frame()
	before = tt.Stats().Frames
	tt.Advance(300 * time.Millisecond)
	if tt.Stats().Frames == before {
		t.Fatal("窗口恢复后没有继续绘制在途动画")
	}
	if err := tt.Click(d.T("dispatchTableCollapse")); err != nil {
		t.Fatal(err)
	}
	if tt.HasText(d.T("activityColTime")) {
		t.Fatal("折叠后仍在构建日志行")
	}
	if err := tt.Click(d.T("dispatchTableExpand")); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText(d.T("activityColTime")) {
		t.Fatal("展开后未恢复日志")
	}
	d.catalog.Set(&catalogState{})
	d.cdp.Set([]model.HostCDPStatus{})
	d.receiveSessions(nil)
	tt.Advance(8 * time.Second)
	before = tt.Stats().Frames
	hosts[0].LastCheckedAt++
	d.setHosts(hosts)
	tt.Advance(5 * time.Second)
	if frames := tt.Stats().Frames - before; frames != 0 {
		t.Fatalf("请求结束后仅探测时间变化仍重绘 %d 帧", frames)
	}
	hosts[0].Version = "8.7.6"
	d.setHosts(hosts)
	tt.Frame()
	if !tt.HasText("v8.7.6") {
		t.Fatal("宿主版本变化后没有更新卡片")
	}
	if len(tt.Untracked())+len(tt.OwnedWrites()) != 0 {
		t.Errorf("未追踪的读取 %v，构建时写入 %v", tt.Untracked(), tt.OwnedWrites())
	}
}

func TestRecentDispatchAttribution(t *testing.T) {
	log := model.ActivityLog{ID: "sample", StatusCode: 200, DurationMs: 1250, FirstTextMs: new(int64(250)), TokensPerSecond: new(42.1),
		SpeedMetricsVersion: new(model.SpeedMetricsVersionGeneration), InputTokens: new(50), CacheReadTokens: new(30), CacheWriteTokens: new(20),
		ExtraMetadataJSON: new(`{"decision_reason_code":"SELECTED_PRIMARY_HOST","speed_precision":"estimated"}`),
		ErrorSource:       new(model.ErrorSourceDownstreamTransport), ErrorMessage: new("Bearer hidden"),
	}
	r := completedRecord(log, "en-US")
	if !r.failed || r.status != "topologyTickerInterrupted" || r.issue != "topologyTickerDownstreamTransport" || r.reason != model.ReasonSelectedPrimaryHost {
		t.Fatal("回传中断被归为成功，或丢失选号决策")
	}
	if r.cache() != "30.0%" || r.ttft != 250 || r.rate != "≈42.1 t/s" || elapsed(r.duration) != "1.25 s" {
		t.Fatal("耗时、缓存或输出速度口径错误")
	}
	log.StatusCode = 499
	log.SpeedMetricsVersion = new(1)
	r = completedRecord(log, "en-US")
	if r.failed || r.status != "topologyTickerCancelled" || r.rate != "" {
		t.Fatal("取消不应算异常，旧版本速率不可显示")
	}
}

func TestVisibleOverviewHeartbeat(t *testing.T) {
	n := 0
	show := ui.NewSignal(true)
	tt := ui.NewTester(func() { ui.Show(show, func() { visibleOverview(ui.Current(), func() { n++ }) }) }, 500, 300)
	defer tt.Close()
	tt.Advance(11 * time.Second)
	if n != 2 {
		t.Fatalf("11 秒只应读取 2 次，得到 %d", n)
	}
	tt.SetWindowHidden(true)
	tt.Advance(2 * time.Minute)
	if n != 2 {
		t.Fatal("隐藏期间读取了汇总")
	}
	tt.SetWindowHidden(false)
	tt.Advance(6 * time.Second)
	show.Set(false)
	tt.Frame()
	tt.Advance(time.Minute)
	if n != 3 {
		t.Fatalf("恢复或离开页面后的计时器异常 %d", n)
	}
}
