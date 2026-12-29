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
	if tt.HasExactText(d.T("activityColTime")) {
		t.Fatal("折叠后仍在构建日志行")
	}
	if err := tt.Click(d.T("dispatchTableExpand")); err != nil {
		t.Fatal(err)
	}
	if !tt.HasExactText(d.T("activityColTime")) {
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

	officialLog := model.ActivityLog{
		ID: "official-xhigh", StatusCode: 200, IsOfficialPassthrough: true, ModelID: new("gemini-4-neon-xhigh"),
		ModelIdentityJSON: new(`{"requested_model_id":"gemini-4-neon-xhigh","upstream_model_id":"gemini-4-neon-xhigh","response_model_id":"gemini-4-neon"}`),
	}
	r = completedRecord(officialLog, "zh-CN")
	if r.model != "gemini-4-neon-xhigh" || r.response != "gemini-4-neon" {
		t.Fatalf("官方终态记录丢失思考等级或响应模型: model=%q response=%q", r.model, r.response)
	}
	byokLog := model.ActivityLog{
		ID: "byok-xhigh", StatusCode: 200, IsOfficialPassthrough: false, ModelID: new("byok-gpt-6-3-astra-xhigh"),
		ModelIdentityJSON: new(`{"upstream_model_id":"gpt-6.3-astra","response_model_id":"codex/gpt-6.3-astra","display_name":"GPT-6.3 Astra (Extra High)","reasoning_profile":{"level":"x_high"}}`),
	}
	r = completedRecord(byokLog, "zh-CN")
	if r.model != "GPT-6.3 Astra (Extra High)" || r.response != "codex/gpt-6.3-astra" {
		t.Fatalf("BYOK 终态记录丢失展示名或思考等级: model=%q response=%q", r.model, r.response)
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

func TestHistoryActionAndOwnerCellDisplay(t *testing.T) {
	var d *dashboard
	records := []record{
		{id: "1", session: "s1", title: "测试会话与工具调用", host: "app", model: "gemini-4-neon", official: true, account: "ui_test_001@gmail.com", action: "调用工具", status: "topologyTickerSucceeded", at: 1700000001000, duration: 13970, ttft: 13850, rate: "≈228 t/s", input: 1000, read: 240000, context: 244700, code: 200},
		{id: "2", session: "s1", title: "测试会话与工具调用", host: "app", model: "gemini-4-hydrogen-preview", official: true, subagent: true, account: "ui_test_001@gmail.com", status: "topologyTickerSucceeded", at: 1700000002000, duration: 6930, ttft: 6490, rate: "≈137 t/s", input: 3000, read: 88000, context: 91000, code: 200},
		{id: "3", session: "s1", title: "测试会话与工具调用", host: "app", model: "gemini-4-hydrogen-preview", official: true, subagent: true, account: "ui_test_001@gmail.com", action: "发送消息", status: "topologyTickerSucceeded", at: 1700000003000, duration: 9020, ttft: 6670, rate: "≈399 t/s", input: 6000, read: 84000, context: 90100, code: 200},
		{id: "4", session: "s1", title: "测试会话与工具调用", host: "app", model: "gemini-4-neon", official: true, subagent: true, account: "alice@example.org", action: "下一句预测", status: "topologyTickerSucceeded", at: 1700000006000, duration: 5120, ttft: 1200, context: 52000, code: 200},
		{id: "5", session: "s1", title: "测试会话与工具调用", host: "app", model: "gemini-4-neon", official: true, subagent: true, account: "ultra_demo@gmail.com", action: "查看文件", status: "topologyTickerSucceeded", at: 1700000007000, duration: 4200, ttft: 900, context: 41000, code: 200},
	}
	group := ui.NewSignal(false)
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			d = newDashboard(kit.NewPage(nil, nil, "zh-CN", false, nil))
			root := ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill))
			size := root.Size()
			root.Children(func() {
				ui.DynamicOn(func() listView {
					return listView{"all", group.Get()}
				}, func(v listView) {
					groups := ui.NewMemoFunc(func() []cluster { return d.clusters(records, v.mode, v.group) }, nil)
					d.history(groups, v, size)
				})
			})
		})
	}, 980, 420)
	defer tt.Close()
	tt.SetReduceMotion(true)
	d.catalog.Set(&catalogState{tiers: map[string]string{
		"ui_test_001@gmail.com": "advanced",
		"alice@example.org":     model.TierPro,
		"ultra_demo@gmail.com":  model.PlanTierUltra20x,
	}})
	tt.Frame()
	tt.Frame()
	tt.Advance(300 * time.Millisecond)

	if !tt.HasExactText("ui_test_001") || tt.HasExactText("ui_test_001@gmail.com") {
		t.Fatalf("窄宽度下应省略 @gmail.com，当前文本: %v", tt.Texts())
	}
	if !tt.HasExactText("alice@example.org") {
		t.Fatalf("非 gmail 域名不应被裁剪，当前文本: %v", tt.Texts())
	}
	if !tt.HasExactText(d.T("accountsTierPro")) || !tt.HasExactText(strings.ToUpper(d.T("accountsTierUltra20x"))) {
		t.Fatalf("套餐徽章缺失，当前文本: %v", tt.Texts())
	}
	proBox, ok := tt.Find(d.T("accountsTierPro"))
	if !ok || proBox.W < 28 {
		t.Fatalf("Pro 徽章被压缩: %+v", proBox)
	}
	ultraBox, ok := tt.Find(strings.ToUpper(d.T("accountsTierUltra20x")))
	if !ok || ultraBox.W < 52 {
		t.Fatalf("Ultra 20x 徽章被压缩: %+v", ultraBox)
	}
	subBox, ok := tt.Find(d.T("topologySubagentBadge"))
	if !ok || subBox.W > 24 || subBox.W < 18 {
		t.Fatalf("子代理标记尺寸不符合紧凑图标预期: %+v", subBox)
	}
	for _, want := range []string{"请求成功", "发送消息", "调用工具", "下一句预测", "查看文件"} {
		if !tt.HasExactText(want) {
			t.Fatalf("缺少完整动作文本 %q", want)
		}
	}
	before := tt.Stats().Frames
	tt.Advance(500 * time.Millisecond)
	if tt.Stats().Frames != before {
		t.Fatalf("窄宽度收敛后仍发生重绘/震荡: %d -> %d", before, tt.Stats().Frames)
	}

	// 拉宽窗口，空间足够时正常恢复完整 @gmail.com（留足跨平台字体宽度余量）
	tt.Resize(1640, 420)
	tt.Frame()
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	if !tt.HasExactText("ui_test_001@gmail.com") || !tt.HasExactText("ultra_demo@gmail.com") {
		t.Fatalf("宽宽度下应恢复完整 @gmail.com，当前文本: %v", tt.Texts())
	}

	// 分组模式（中等宽度 1040），空间足够时同样展示完整邮箱
	group.Set(true)
	tt.Resize(1040, 460)
	tt.Frame()
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	if !tt.HasExactText("ui_test_001@gmail.com") {
		t.Fatalf("分组模式空间足够时应正常展示完整邮箱，当前文本: %v", tt.Texts())
	}

	// 在途计时更新时验证单帧结果，既更新耗时又保留原有账号和套餐节点。
	live := ui.NewSignalFunc([]record{records[0]}, nil)
	var ld *dashboard
	liveTT := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ld = newDashboard(kit.NewPage(nil, nil, "zh-CN", false, nil))
			root := ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill))
			size := root.Size()
			root.Children(func() {
				groups := ui.NewMemoFunc(func() []cluster { return ld.clusters(live.Get(), "all", false) }, nil)
				ld.history(groups, listView{"all", false}, size)
			})
		})
	}, 980, 160)
	defer liveTT.Close()
	liveTT.SetReduceMotion(true)
	ld.catalog.Set(&catalogState{tiers: map[string]string{"ui_test_001@gmail.com": "advanced"}})
	liveTT.Frame()
	liveTT.Frame()
	var badge ui.Rect
	for step := int64(1); step <= 3; step++ {
		next := records[0]
		next.live = true
		next.duration += step * 1000
		made := liveTT.Stats().Made
		live.Set([]record{next})
		liveTT.Frame()
		plan, ok := liveTT.Find(ld.T("accountsTierPro"))
		if !ok || step > 1 && (plan != badge || liveTT.Stats().Made != made) || !liveTT.HasExactText(shortTime(next.duration)) {
			t.Fatalf("第 %d 帧未更新耗时或重建了套餐徽章，当前文本 %v", step, liveTT.Texts())
		}
		badge = plan
		if !liveTT.HasExactText("ui_test_001") || liveTT.HasExactText("ui_test_001@gmail.com") {
			t.Fatalf("在途行第 %d 次刷新首帧闪现了完整邮箱，当前文本: %v", step, liveTT.Texts())
		}
	}
	if len(liveTT.Untracked())+len(liveTT.OwnedWrites()) != 0 {
		t.Errorf("在途刷新存在未追踪读取 %v 或构建时写入 %v", liveTT.Untracked(), liveTT.OwnedWrites())
	}

	if len(tt.Untracked())+len(tt.OwnedWrites()) != 0 {
		t.Errorf("未追踪的读取 %v，构建时写入 %v", tt.Untracked(), tt.OwnedWrites())
	}
}

func TestHistoryOwnerCellPrivacyAndDeferredTier(t *testing.T) {
	var d *dashboard
	var fullW float32
	records := []record{
		{id: "1", session: "s1", title: "secret-title", host: "app", model: "gemini-4-neon", official: true, account: "ui_test_001@gmail.com", action: "调用工具", status: "topologyTickerSucceeded", at: 1700000001000, duration: 1000, code: 200},
	}
	tt := ui.NewTester(func() {
		fullW = ui.Current().ShapeText("ui_t***001@gmail.com", s.FontSize(13), 0).Width
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			d = newDashboard(kit.NewPage(nil, nil, "zh-CN", true, nil))
			root := ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill))
			size := root.Size()
			root.Children(func() {
				groups := ui.NewMemoFunc(func() []cluster { return d.clusters(records, "all", false) }, nil)
				d.history(groups, listView{"all", false}, size)
			})
		})
	}, 1020, 140)
	defer tt.Close()
	tt.SetReduceMotion(true)
	// 按当前系统字体真实宽度挑选临界窗口宽度：无徽章时放得下完整脱敏邮箱，加载 Pro 徽章后空间不足自动省略 @gmail.com。
	entry := d.logEntry(records[0])
	metrics := []kit.LogRowMetrics{entry.LayoutMetrics(d.Page)}
	for w := float32(940); w <= 1560; w += 8 {
		ownerW := kit.ComputeLogTableLayout(metrics, false, false, int(w)-2).OwnerWidth(w - 2)
		if ownerW >= fullW+8 && ownerW <= fullW+26 {
			tt.Resize(w, 140)
			break
		}
	}
	tt.Frame()
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	if !tt.HasExactText("ui_t***001@gmail.com") {
		t.Fatalf("无套餐徽章且空间足够时应完整显示脱敏邮箱，当前文本: %v", tt.Texts())
	}
	d.catalog.Set(&catalogState{tiers: map[string]string{"ui_test_001@gmail.com": model.TierPro}})
	tt.Frame()
	tt.Frame()
	if !tt.HasExactText("ui_t***001") || !tt.HasExactText(d.T("accountsTierPro")) {
		t.Fatalf("异步加载套餐徽章后空间不足应省略 @gmail.com 并保留脱敏前缀，当前文本: %v", tt.Texts())
	}
	for _, text := range tt.Texts() {
		if strings.Contains(text, "ui_test_001") {
			t.Fatalf("隐私模式泄露原始邮箱: %q", text)
		}
	}
	if len(tt.Untracked())+len(tt.OwnedWrites()) != 0 {
		t.Errorf("未追踪的读取 %v，构建时写入 %v", tt.Untracked(), tt.OwnedWrites())
	}
}

func TestHistoryTimeColumnsAndHoverTooltip(t *testing.T) {
	var d *dashboard
	records := []record{
		{id: "1", session: "s1", title: "Sample dispatch history", host: "app", model: "gemini-4-neon-xhigh", response: "gemini-4-neon", official: true, account: "ui_test_001@gmail.com", strategy: model.StrategyResetFirst, reason: model.ReasonResetFirstEarliestWeekly, action: "模型思考", status: "topologyTickerSucceeded", live: true, at: 1700000001000, duration: 17770, ttft: 11050, rate: "18.0 t/s", input: 1800, output: 320, read: 156000, context: 157800, code: 200},
		{id: "2", session: "s1", title: "Sample dispatch history", host: "app", model: "gemini-4-neon", official: true, account: "ui_test_001@gmail.com", strategy: model.StrategyResetFirst, reason: model.ReasonResetFirstEarliestWeekly, action: "查看文件", status: "topologyTickerSucceeded", at: 1700000002000, duration: 9100, ttft: 8110, rate: "≈167.4 t/s", input: 1400, output: 410, read: 155000, context: 156400, code: 200},
		{id: "3", session: "s1", title: "Sample dispatch history", host: "app", model: "gemini-4-neon-xhigh", response: "gemini-4-neon", official: true, subagent: true, account: "ui_test_001@gmail.com", strategy: model.StrategyResetFirst, reason: model.ReasonResetFirstEarliestWeekly, action: "执行命令", status: "topologyTickerSucceeded", at: 1700000003000, duration: 14200, ttft: 14120, rate: "≈198.3 t/s", input: 1200, output: 560, read: 154800, context: 156000, code: 200},
		{id: "4", session: "s1", title: "Sample dispatch history", host: "app", model: "gemini-4-neon", official: true, account: "ui_test_001@gmail.com", strategy: model.StrategyResetFirst, reason: model.ReasonResetFirstEarliestWeekly, action: "编辑文件", status: "topologyTickerSucceeded", at: 1700000004000, duration: 137350, ttft: 9210, rate: "≈145.2 t/s", input: 1900, output: 1100, read: 127300, context: 129200, code: 200},
	}
	group := ui.NewSignal(false)
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(80, 0, 0, 0)).Children(func() {
			d = newDashboard(kit.NewPage(nil, nil, "zh-CN", false, nil))
			root := ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill))
			size := root.Size()
			root.Children(func() {
				ui.DynamicOn(func() listView {
					return listView{"all", group.Get()}
				}, func(v listView) {
					groups := ui.NewMemoFunc(func() []cluster { return d.clusters(records, v.mode, v.group) }, nil)
					d.history(groups, v, size)
				})
			})
		})
	}, 1000, 420)
	defer tt.Close()
	tt.SetReduceMotion(true)
	d.catalog.Set(&catalogState{tiers: map[string]string{"ui_test_001@gmail.com": "advanced"}})
	tt.Frame()
	tt.Frame()
	tt.Advance(300 * time.Millisecond)

	for _, want := range []string{"11.05s", "14.12s", "14.20s", "137.35s"} {
		if !tt.HasExactText(want) {
			t.Fatalf("缺少完整时间文本 %q，当前文本: %v", want, tt.Texts())
		}
	}

	r3, ok := tt.Find("执行命令")
	if !ok {
		t.Fatal("未找到第 3 行")
	}
	tt.MoveTo(ui.Point{X: 480, Y: r3.Center().Y})
	tt.Advance(800 * time.Millisecond)
	tt.Frame()

	wantStrategy := model.SelectionStrategyLabel(model.StrategyResetFirst, "zh-CN")
	wantDecision := d.decision(records[2])
	for _, want := range []string{
		wantStrategy,
		wantDecision,
		"ui_test_001@gmail.com",
		d.T("modelsRouteResponse") + " gemini-4-neon",
		d.T("topologySubagentBadge"),
		d.T("dispatchTableClickDetailHint"),
	} {
		if !tt.HasText(want) {
			t.Fatalf("悬停卡片缺少调度信息 %q，当前文本: %v", want, tt.Texts())
		}
	}

	tt.SetDark(true)
	tt.Frame()
	tt.SetDark(false)
	tt.MoveTo(ui.Point{X: 1, Y: 1})
	group.Set(true)
	tt.Resize(1040, 460)
	tt.Frame()
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	if !tt.HasExactText(records[0].clock()) || !tt.HasExactText("137.35s") {
		t.Fatalf("分组模式时间列展示不完整，当前文本: %v", tt.Texts())
	}

	if len(tt.Untracked())+len(tt.OwnedWrites()) != 0 {
		t.Errorf("未追踪的读取 %v，构建时写入 %v", tt.Untracked(), tt.OwnedWrites())
	}
}

func TestLiveDurationSmoothClock(t *testing.T) {
	var d *dashboard
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			d = newDashboard(kit.NewPage(nil, nil, "zh-CN", false, nil))
			d.render()
		})
	}, 1080, 700)
	defer tt.Close()
	tt.SetReduceMotion(false)
	d.hub.Set(gateway{model.DefaultGoProxyPort, true, 1, "1.25 s", model.SelectionStrategyLabel(model.StrategyResetFirst, d.Lang)})
	d.setHosts([]model.HostDetailedStatus{
		{Type: "app", IsInstalled: true, IsRunning: true, CanLaunch: true, CanDisable: true, IntegrationState: model.IntegrationManaged},
	})
	startedAt := d.now().UnixMilli() - 1200
	d.receiveSessions([]model.ActiveSessionNodeState{
		{RequestID: "smooth-1", SessionID: "s1", SourceHost: "app", ModelName: "gemini-4-neon", IsOfficial: true, AccountEmail: "smooth@local.invalid", FlowPhase: model.PhaseThinking, StartedAtMs: startedAt, ElapsedSeconds: 1},
	})
	tt.Frame()
	if !tt.HasExactText("1.20s") {
		t.Fatalf("应按精确 StartedAtMs 显示初始耗时 1.20s，当前文本: %v", tt.Texts())
	}
	tt.Advance(100 * time.Millisecond)
	ticked := d.clock.Peek()
	want := shortTime(ticked - startedAt)
	if ticked <= startedAt+1200 || want == "1.20s" || !tt.HasExactText(want) {
		t.Fatalf("本地高频时钟推进后应显示最新耗时 %s（clock=%d），当前文本: %v", want, ticked-startedAt, tt.Texts())
	}
	tt.SetWindowHidden(true)
	tt.Advance(200 * time.Millisecond)
	before := tt.Stats().Frames
	tt.Advance(1 * time.Second)
	if frames := tt.Stats().Frames - before; frames != 0 {
		t.Fatalf("窗口隐藏期间平滑时钟未停止，重绘 %d 帧", frames)
	}
	tt.SetWindowHidden(false)
	d.catalog.Set(&catalogState{})
	d.cdp.Set([]model.HostCDPStatus{})
	d.receiveSessions(nil)
	tt.Advance(8 * time.Second)
	before = tt.Stats().Frames
	tt.Advance(2 * time.Second)
	if frames := tt.Stats().Frames - before; frames != 0 {
		t.Fatalf("会话结束后平滑时钟未停止，重绘 %d 帧", frames)
	}
	if len(tt.Untracked())+len(tt.OwnedWrites()) != 0 {
		t.Errorf("未追踪的读取 %v，构建时写入 %v", tt.Untracked(), tt.OwnedWrites())
	}
}
