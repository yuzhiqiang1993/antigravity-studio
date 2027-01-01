package network

import (
	"slices"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

func TestNodeSourceIsolation(t *testing.T) {
	n := newNodeCheck(&kit.Page{})
	src := &model.NodeCheckSources{Profiles: []model.NodeCheckSource{{ID: "a"}, {ID: "b"}}, Kernels: []model.NodeCheckKernel{{ID: "k"}}}
	n.setSources(src)
	n.selected["a"].Set(false)
	n.kernel.Set("k")
	n.portList.Set("8118\n1080")
	n.setSources(src)
	if req, ok := n.request(); !ok || !slices.Equal(req.SourceIDs, []string{"b"}) || req.KernelID != "k" || req.Direct || req.Ports != "" {
		t.Fatal("rescan changed the selection or mixed node sources")
	}
	n.mode.Set(direct)
	if _, ok := n.request(); ok {
		t.Fatal("direct mode allowed against current policy")
	}
	n.mode.Set(ports)
	if req, ok := n.request(); !ok || req.Direct || len(req.SourceIDs) != 0 || req.KernelID != "" || req.Ports != n.portList.Peek() {
		t.Fatal("local port check must not use profile or kernel settings")
	}
	n.portList.Set("http://u:p@127.0.0.1:8080")
	if _, ok := n.request(); ok {
		t.Fatal("port list accepted credentials")
	}
}

func TestRetainCompletedReport(t *testing.T) {
	n := newNodeCheck(&kit.Page{})
	rows := []model.NodeCheckResult{
		{Status: "unreachable"}, {Status: "passed", WorstMS: 20}, {Status: "passed", Rank: 1, WorstMS: 80},
		{Status: "passed", WorstMS: 10}, {Status: "unsupported_protocol"}, {Status: "unsupported"},
	}
	before := slices.Clone(rows)
	n.apply(&model.NodeCheckSnapshot{RunID: 1, Revision: 9, Stage: "completed", Results: rows})
	r := n.report.Peek()
	if r == nil || len(r.ranked) != 3 || r.rows[r.ranked[0]].WorstMS != 80 || r.rows[r.ranked[1]].WorstMS != 10 || r.rows[r.ranked[2]].Rank != 3 {
		t.Fatal("explicit ranks must precede unranked results in quality order")
	}
	if !slices.Equal(rows, before) || r.counts[failed] != 1 || r.counts[unsupportedProtocol] != 1 || r.counts[unsupportedRegion] != 1 {
		t.Fatal("report mutation or wrong failure classification")
	}
	n.apply(&model.NodeCheckSnapshot{RunID: 2, Revision: 8, Stage: "cancelled"})
	n.apply(&model.NodeCheckSnapshot{RunID: 2, Revision: 7, Stage: "deep"})
	n.apply(&model.NodeCheckSnapshot{RunID: 1, Revision: 30, Stage: "completed", Results: rows})
	if n.report.Peek() != r || n.current.Peek().Stage != "cancelled" {
		t.Fatal("late event replaced report or revived an old task")
	}
}

// 仅挂载内容，服务和事件总线均为空，不启动桌面程序或真实探测。
func mountContent(t *testing.T, private bool) (*ui.Tester, *screen) {
	t.Helper()
	var v *screen
	tt := ui.NewTester(func() {
		v = newScreen(kit.NewPage(nil, nil, "zh-CN", private, nil))
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(12)).Children(v.content)
	}, 1080, 700)
	t.Cleanup(tt.Close)
	cfg := model.OutboundProxyConfig{Mode: "manual", Protocol: "http", Host: "proxy.example", Port: 8118, Auth: &model.ProxyAuth{Username: "proxy-user", Password: "proxy-pass"}}
	v.proxy.reset(cfg)
	v.gateway.Set("8321")
	v.saved.Set(&settings{proxy: cfg, port: 8321, running: true})
	v.current.Set(&model.CurrentNetworkStatus{Status: "available", GatewayOK: true, AntigravityStatus: "reachable", OutboundEndpoint: "http://proxy.example:8118", PublicRegionCode: "GB"})
	tt.Frame()
	return tt, v
}

func TestNativeNetworkPrivacy(t *testing.T) {
	for _, private := range []bool{false, true} {
		tt, v := mountContent(t, private)
		v.proxy.test.Set(&model.OutboundProxyTestResult{Error: "proxy-pass"})
		v.diag.Set(&model.NetworkDiagnosis{Status: "fail", Issue: "proxy_unreachable", Checks: []model.NetworkCheck{{ID: "proxy_outbound", Status: "fail", Detail: "http://u:p@proxy.example:8118"}}})
		v.nodes.apply(&model.NodeCheckSnapshot{RunID: 1, Revision: 2, Stage: "screening", Active: []model.NodeCheckActiveItem{{Name: "private-node", Protocol: "http"}}})
		tt.Frame()
		if tt.HasText("proxy-user") || tt.HasText("proxy-pass") || tt.HasText("u:p@") {
			t.Fatal("credential exposed by the view")
		}
		if tt.HasText("proxy.example") == private || tt.HasText("private-node") == private {
			t.Fatal("proxy address or node label did not follow privacy mode")
		}
		if !tt.HasText(v.T("settingsNetworkDiagIssueProxyUnreachableTitle")) {
			t.Fatal("missing diagnosis conclusion")
		}
		if len(tt.Untracked()) != 0 || len(tt.OwnedWrites()) != 0 {
			t.Fatalf("untracked %v writes %v", tt.Untracked(), tt.OwnedWrites())
		}
	}
}

func TestNativeReportSearchAndProgress(t *testing.T) {
	tt, v := mountContent(t, false)
	n := v.nodes
	n.apply(&model.NodeCheckSnapshot{RunID: 1, Revision: 7, Stage: "completed", Results: []model.NodeCheckResult{
		{Name: "alpha", Protocol: "http", Status: "passed", Rank: 1, Success: 3, Transfers: 2},
		{Name: "beta", Protocol: "socks5", Status: "rate_limited"},
	}})
	tt.Frame()
	if err := tt.Click(v.T("nodeCheckViewDetails")); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if !tt.HasText(v.T("nodeCheckRateLimited")) {
		t.Fatal("missing node status")
	}
	if err := tt.Click(v.T("nodeCheckSearchPlaceholder")); err != nil {
		t.Fatal(err)
	}
	tt.Type("ALPHA")
	if tt.HasText(v.T("nodeCheckRateLimited")) || tt.HasText(v.T("nodeCheckSearchEmpty")) {
		t.Fatal("search did not narrow the report")
	}
	tt.Type("zzz")
	if !tt.HasText(v.T("nodeCheckSearchEmpty")) {
		t.Fatal("missing empty search state")
	}
	n.apply(&model.NodeCheckSnapshot{RunID: 2, Revision: 1, Stage: "preparing"})
	tt.Frame()
	if err := tt.Click(v.T("nodeCheckCancel")); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if err := tt.Click(v.T("commonCancel")); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if err := tt.Click(v.T("nodeCheckBackground")); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if !tt.HasText(v.T("nodeCheckResume")) || !running(n.current.Peek().Stage) {
		t.Fatal("dismissal cancelled active operation")
	}
	if len(tt.Untracked()) != 0 || len(tt.OwnedWrites()) != 0 {
		t.Fatalf("untracked %v writes %v", tt.Untracked(), tt.OwnedWrites())
	}
}

func TestConfirmBeforeChangingAuthenticatedRoute(t *testing.T) {
	tt, v := mountContent(t, false)
	original := v.saved.Peek().proxy
	if err := tt.Click(v.T("settingsOutboundSystem")); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if err := tt.Click(v.T("commonCancel")); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if !v.proxy.draft().Equal(original) {
		t.Fatal("cancel discarded saved authentication")
	}
	for _, host := range []string{"127.0.0.2", "[::]", "[::1]", "localhost.", "0.0.0.0", "http://u:p@proxy.example"} {
		if invalidProxy(model.OutboundProxyConfig{Mode: "manual", Host: host, Port: 8321}, 8321) == "" {
			t.Error("invalid gateway or embedded login accepted")
		}
	}
	if err := tt.Click(v.T("settingsOutboundHost")); err != nil {
		t.Fatal(err)
	}
	tt.Type("x")
	if v.proxy.draft().Auth != nil {
		t.Error("saved credentials would follow an edited endpoint")
	}
	if err := tt.Click(v.T("commonReset")); err != nil {
		t.Fatal(err)
	}
	if !v.proxy.draft().Equal(original) {
		t.Error("reset did not restore original configuration")
	}
}

func TestNativeNodeSetup(t *testing.T) {
	tt, v := mountContent(t, true)
	n := v.nodes
	n.setSources(&model.NodeCheckSources{Profiles: []model.NodeCheckSource{{ID: "source", Label: "private-profile"}}, Kernels: []model.NodeCheckKernel{{ID: "kernel", Path: "private-path"}}})
	n.kernel.Set("kernel")
	n.setup.Set(true)
	n.open.Set(true)
	tt.Advance(time.Second)
	if tt.HasText("private-profile") || tt.HasText("private-path") {
		t.Fatal("profile name or binary path visible in private mode")
	}
	if err := tt.Click(n.T("nodeCheckPorts")); err != nil {
		t.Fatal(err)
	}
	n.portList.Set("12133")
	tt.Frame()
	if n.mode.Peek() != ports || tt.HasText("12133") || !tt.HasText(n.T("nodeCheckPortsHelp")) {
		t.Fatal("port editor should hide private input")
	}
	if len(tt.Untracked()) != 0 || len(tt.OwnedWrites()) != 0 {
		t.Fatalf("untracked %v writes %v", tt.Untracked(), tt.OwnedWrites())
	}
}

func TestQuickProbePreservesNewerDiagnosis(t *testing.T) {
	v := newScreen(&kit.Page{})
	previous := &model.NetworkDiagnosis{Status: model.NetworkCheckFail, CheckedAt: 100}
	manual := &model.NetworkDiagnosis{Status: model.NetworkCheckWarn, CheckedAt: 120}
	cur := &model.CurrentNetworkStatus{AntigravityStatus: model.AntigravityReachable, GatewayOK: true, CheckedAt: 130}
	v.diag.Set(manual)
	v.advice.Set("advice")
	if v.discardStaleDiagnosis(previous, cur) || v.diag.Peek() != manual {
		t.Fatal("late quick probe removed the new diagnosis")
	}
	if !v.discardStaleDiagnosis(manual, cur) || v.advice.Peek() != "" || v.diag.Peek() != nil {
		t.Fatal("recovery kept a stale warning")
	}
}

// 侧栏与设置共用匿名探测与节点任务。只用内存快照，点击入口不会发出网络请求。
func TestSidebarNetworkState(t *testing.T) {
	for _, private := range []bool{false, true} {
		var m *Monitor
		var opened bool
		cur := &model.CurrentNetworkStatus{Status: model.CurrentNetworkAvailable, GatewayOK: true, AntigravityStatus: model.AntigravityReachable,
			AntigravityLatencyMs: 125, PublicRegionCode: "JP", OutboundEndpoint: "http://proxy.example:8080", Egress: &model.EgressRegionResult{RegionCode: "JP"}}
		tt := ui.NewTester(func() {
			p := kit.NewPage(nil, nil, "zh-CN", private, nil)
			p.Network = ui.NewSignal(cur)
			m = newMonitor(p)
			ui.Column().Style(s.Width(204)).Children(func() { m.beacon(ui.NewSignal(false), func() { opened = true }) })
			m.nodes.dialog()
		}, 800, 720)
		t.Cleanup(tt.Close)
		if m.current != m.Page.Network || m.form(m.Page).current != m.current {
			t.Fatal("网络设置和侧栏没有共用探测结果")
		}
		click := func(key string) {
			t.Helper()
			if err := tt.Click(m.T(key)); err != nil {
				t.Fatal(err)
			}
			tt.Advance(300 * time.Millisecond)
		}
		click("settingsNetwork")
		if !tt.HasText("125ms") || tt.HasText("proxy.example") == private || tt.HasText("JP") == private {
			t.Fatal("浮窗延迟或隐私状态错误")
		}
		m.nodes.apply(&model.NodeCheckSnapshot{RunID: 1, Revision: 1, Stage: "screening", Total: 7, Completed: 4})
		tt.Frame()
		if !tt.HasText(m.T("sidebarNetworkPillNodeCheckRunning", "done", "4", "total", "7")) {
			t.Fatal("侧栏未显示后台节点进度")
		}
		click("nodeCheckResume")
		click("nodeCheckBackground")
		click("settingsNetwork")
		click("sidebarNetworkActionSettings")
		if !opened || !running(m.nodes.current.Peek().Stage) {
			t.Fatal("打开设置中断了后台筛选")
		}
		if len(tt.Untracked())+len(tt.OwnedWrites()) != 0 {
			t.Fatalf("untracked %v writes %v", tt.Untracked(), tt.OwnedWrites())
		}
	}
}

func TestManualProxyDraftStaysLocal(t *testing.T) {
	tt, v := mountContent(t, false)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
	}
	if !v.gatewayBlocked() {
		t.Fatal("正在运行的相同端口不应允许重复应用")
	}
	fallback := *v.saved.Peek()
	fallback.configuredPort = 8320
	v.applySettings(&fallback)
	if v.gatewayBlocked() {
		t.Fatal("顺延端口尚未落盘时仍应允许应用")
	}
	v.gateway.Set("8432")
	click(v.T("settingsOutboundHost"))
	tt.Type("x")
	click("SOCKS5")
	click(v.T("settingsOutboundFallback"))
	draft := v.proxy.draft()
	if !draft.FallbackToDirect || draft.Auth != nil || draft.Protocol != "socks5" || tt.HasText(v.T("commonClear")) {
		t.Fatal("修改协议或回退不应触发保存认证确认")
	}
	click(v.T("settingsOutboundSystem"))
	click(v.T("commonCancel"))
	if !v.proxy.draft().Equal(draft) {
		t.Fatal("取消切换丢失手动草稿")
	}
	next := *v.saved.Peek()
	next.proxy.Host = "new.example.invalid"
	next.port = 8573
	v.applySettings(&next)
	tt.Frame()
	btn, ok := tt.AccessByRole(ui.RoleButton, v.T("commonSave"))
	if !ok || !btn.Disabled || !v.proxy.draft().Equal(draft) || !tt.HasText(v.T("accountsRelayConfigStale")) || v.gateway.Peek() != "8432" {
		t.Fatal("外部更新不能覆盖草稿或允许旧草稿保存")
	}
	click(v.T("commonReload"))
	click(v.T("commonDiscardChanges"))
	if !v.proxy.draft().Equal(next.proxy) || v.proxy.stale.Peek() {
		t.Fatal("无法放弃草稿并加载新配置")
	}
	click(v.T("settingsOutboundAuthUsername"))
	tt.Type("x")
	if v.proxy.password.Peek() != "" {
		t.Fatal("修改代理用户不应沿用原密码")
	}
	click(v.T("settingsOutboundAuthPassword"))
	tt.Type("draft")
	click(v.T("settingsOutboundHost"))
	tt.Type("x")
	if v.proxy.password.Peek() != "" {
		t.Fatal("修改用户名后换地址仍沿用了原密码")
	}
}

func TestProxyDraftSurvivesSettingsSearch(t *testing.T) {
	visible := ui.NewSignal(true)
	var p *kit.Page
	var m *Monitor
	tt := ui.NewTester(func() {
		p = kit.NewPage(nil, service.NewEventBus(), "zh-CN", false, nil)
		m = newMonitor(p)
		section := m.SettingsView(p)
		ui.Show(visible, func() { section(p.Child()) })
	}, 1080, 700)
	defer tt.Close()
	tt.SetReduceMotion(true)
	tt.Frame()
	v := m.section
	cfg := model.OutboundProxyConfig{Mode: "manual", Protocol: "http", Host: "local.example", Port: 8432}
	v.saved.Set(&settings{proxy: cfg, port: 8321})
	v.proxy.reset(cfg)
	v.gateway.Set("8321")
	tt.Frame()
	if err := tt.Click("SOCKS5"); err != nil {
		t.Fatal(err)
	}
	visible.Set(false)
	tt.Frame()
	if m.section != nil || v.Ctx.Err() == nil {
		t.Fatal("隐藏网络页没有释放订阅")
	}
	left := false
	p.BeforeLeave(func() { left = true })
	tt.Advance(time.Second)
	if left || !tt.HasText(p.T("commonDiscardChanges")) {
		t.Fatal("网络草稿未受离页保护")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	visible.Set(true)
	tt.Frame()
	if m.section == v || m.section.proxy.draft().Protocol != "socks5" || left {
		t.Fatal("返回网络页后草稿丢失")
	}
	if len(tt.OwnedWrites())+len(tt.Untracked()) != 0 {
		t.Fatal(tt.OwnedWrites(), tt.Untracked())
	}
}
