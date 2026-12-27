package updates

import (
	"slices"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 只用内存窗口与假快照。nil 服务不会启动后台任务，安装只检查确认弹窗。
func testBeacon(t *testing.T) (*ui.Tester, *screen, *ui.Signal[bool], *[]string) {
	t.Helper()
	var v *screen
	var routes []string
	var prompts Prompts
	folded := ui.NewSignal(false)
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(func() s.Length {
			if folded.Get() {
				return s.Px(59)
			}
			return s.Px(203)
		}), s.Gap(8)).Children(func() {
			p := kit.NewPage(nil, nil, "en-US", false, func(id string) { routes = append(routes, id) })
			Beacon(p, folded.Get, &prompts)
			v = beacons[ui.Current()]
			ui.Text("after")
		})
	}, 720, 480)
	t.Cleanup(func() {
		if issues := slices.Concat(tt.Untracked(), tt.StaticEffects(), tt.DisposedMemos(), tt.OwnedWrites()); len(issues) > 0 {
			t.Error(issues)
		}
		tt.Close()
	})
	tt.SetReduceMotion(true)
	return tt, v, folded, &routes
}

func TestBeaconVisibilityPolicyAndMinimize(t *testing.T) {
	tt, v, fold, routes := testBeacon(t)
	position := func() float32 {
		t.Helper()
		tt.Frame()
		box, ok := tt.Find("after")
		if !ok {
			t.Fatal(tt.Texts())
		}
		return box.Y
	}
	before := position()
	r := model.UpdateCheckResult{HasUpdate: true, LatestVersion: "1.28.0", AssetSize: 2 << 20}
	v.apply(model.UpdateSnapshot{Release: &r})
	tt.Frame()
	if !tt.HasText("v1.28.0 · 2.0 MB") || !tt.HasText(v.T("updateBeaconTitle")) {
		t.Fatal(tt.Texts())
	}
	if err := tt.Click(v.T("updateBeaconCollapseTooltip")); err != nil {
		t.Fatal(err)
	}
	if y := position(); y-before != 34+8 {
		t.Fatal("精简条高度异常", y, before)
	}
	fold.Set(true)
	if y := position(); y-before != 46+8 {
		t.Fatal("折叠按钮高度异常", y, before)
	}
	if err := tt.Click(v.T("updateBeaconCollapsedDiscovered", "version", r.LatestVersion)); err != nil {
		t.Fatal(err)
	}
	fold.Set(false)
	tt.Frame()
	if err := tt.Click(v.T("updateBeaconAvailableMini", "version", r.LatestVersion)); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(*routes, []string{"updates", "updates"}) {
		t.Fatal(*routes)
	}
	r.Enforcement = model.UpdateEnforcementRequired
	v.apply(model.UpdateSnapshot{Release: &r})
	tt.Frame()
	if _, found := tt.Find(v.T("updateBeaconCollapseTooltip")); found || !tt.HasText(v.T("updateBeaconRequiredTitle")) {
		t.Fatal("必须升级时允许收起", tt.Texts())
	}
	v.apply(model.UpdateSnapshot{})
	if position() != before {
		t.Fatal("无更新时占用了侧栏空间")
	}
}

func TestBeaconProgressAndFailedActions(t *testing.T) {
	tt, v, fold, routes := testBeacon(t)
	r := model.UpdateCheckResult{HasUpdate: true, LatestVersion: "2.0", DownloadURL: "https://example.invalid/app.dmg"}
	d := model.UpdateDownloadState{Status: "downloading", ProgressRatio: -1}
	v.apply(model.UpdateSnapshot{Release: &r, DownloadState: d})
	tt.Frame()
	if !tt.HasText(v.T("updateBeaconConnecting")) || tt.HasText(v.T("updateDialogCancelDownload")) {
		t.Fatal(tt.Texts())
	}
	d.BytesDownloaded, d.SpeedBytesPerSec = 1<<20, 2<<20
	v.download.Set(d)
	tt.Frame()
	if !tt.HasText("2.0 MB/s · 1.0 MB") {
		t.Fatal(tt.Texts())
	}
	d.ProgressRatio, d.TotalBytes = .25, 4<<20
	v.download.Set(d)
	tt.Frame()
	if !tt.HasText("2.0 MB/s · 1.0/4.0 MB") || !tt.HasText("25%") {
		t.Fatal(tt.Texts())
	}
	fold.Set(true)
	tt.Frame()
	label := v.T("updateBeaconCollapsedDownloading", "version", r.LatestVersion, "progress", "25% · 2.0 MB/s")
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	if ring, ok := tt.Find(v.T("updateDialogDownloading")); !ok || ring.H != 34 || ring.W != 34 {
		t.Fatal("进度环尺寸异常", ring)
	}
	tt.SetReduceMotion(false)
	d.ProgressRatio = -1
	v.download.Set(d)
	tt.Advance(500 * time.Millisecond)
	if !tt.FrameRequested() {
		t.Fatal("未知总长度缺少进度环旋转反馈")
	}
	tt.SetReduceMotion(true)
	tt.Advance(500 * time.Millisecond)
	if tt.Animating() || tt.FrameRequested() {
		t.Fatal("减少动态时仍在刷新进度环")
	}
	d.Status = "failed"
	v.download.Set(d)
	tt.Frame()
	if err := tt.Click(v.T("updateBeaconCollapsedFailed", "version", r.LatestVersion)); err != nil {
		t.Fatal(err)
	}
	fold.Set(false)
	tt.Frame()
	if !tt.HasText(v.T("updateDialogRetryDownload")) {
		t.Fatal(tt.Texts())
	}
	r.DownloadURL = ""
	v.apply(model.UpdateSnapshot{Release: &r, DownloadState: d})
	tt.Frame()
	if err := tt.Click(v.T("updateBeaconReview")); err != nil || !slices.Equal(*routes, []string{"updates", "updates", "updates"}) {
		t.Fatal(err, *routes)
	}
}

func TestBeaconWaitAndRelease(t *testing.T) {
	tt, v, fold, routes := testBeacon(t)
	r := model.UpdateCheckResult{HasUpdate: true, LatestVersion: "1.29", DownloadURL: "https://example.invalid/app.dmg", CanAutoInstall: true}
	d := model.UpdateDownloadState{Status: "completed", FilePath: "app.dmg"}
	v.apply(model.UpdateSnapshot{Release: &r, DownloadState: d})
	tt.Frame()
	if !tt.HasText(v.T("updateDialogAutoInstall")) {
		t.Fatal("初始空闲不需要等待", tt.Texts())
	}
	v.sessions([]model.ActiveSessionNodeState{{}, {IsRetiring: true}})
	tt.Frame()
	if !tt.HasText(v.T("updateBeaconWaitingIdle", "count", "1")) {
		t.Fatal(tt.Texts())
	}
	v.sessions([]model.ActiveSessionNodeState{{IsRetiring: true}})
	tt.Advance(time.Second)
	v.sessions([]model.ActiveSessionNodeState{{}})
	tt.Frame()
	v.sessions(nil)
	// Advance 最后额外推进一帧，分别检查截止前一帧和截止帧。
	const frame = 16 * time.Millisecond
	tt.Advance(2*time.Second - 2*frame)
	if !tt.HasText(v.T("updateBeaconSettling")) || tt.HasText(v.T("updateDialogAutoInstall")) {
		t.Fatal(tt.Texts())
	}
	tt.Frame()
	if !tt.HasText(v.T("updateDialogAutoInstall")) {
		t.Fatal(tt.Texts())
	}
	border := tt.Image().RGBAAt(100, 0)
	tt.Advance(650*time.Millisecond - 2*frame)
	if tt.Image().RGBAAt(100, 0) != border {
		t.Fatal("高亮提前结束")
	}
	tt.Frame()
	if tt.Image().RGBAAt(100, 0) == border {
		t.Fatal("空闲放行高亮未按 650ms 结束")
	}
	fold.Set(true)
	tt.Frame()
	if err := tt.Click(v.T("updateBeaconCollapsedReady", "version", r.LatestVersion)); err != nil || !slices.Equal(*routes, []string{"updates"}) {
		t.Fatal(err, *routes)
	}
	fold.Set(false)
	tt.Frame()
	if err := tt.Click(v.T("updateDialogAutoInstall")); err != nil || !tt.HasText(v.T("commonConfirm")) {
		t.Fatal("重启前缺少确认", err, tt.Texts())
	}
}

func TestBeaconChecksOnlyOncePerWindow(t *testing.T) {
	var state Prompts
	var v *screen
	private := ui.NewSignal(false)
	tt := ui.NewTester(func() {
		ui.DynamicOn(private.Get, func(on bool) {
			p := kit.NewPage(nil, nil, "zh-CN", on, nil)
			Beacon(p, private.Get, &state)
			v = beacons[ui.Current()]
		})
	}, 420, 260)
	defer tt.Close()
	v.apply(model.UpdateSnapshot{})
	cfg := preferences{loaded: true, checkedAt: tt.Now().UnixMilli()}
	v.prefs.Set(cfg)
	tt.Frame()
	if state.startup {
		t.Fatal("关闭自动更新时触发了检查")
	}
	start := tt.Now()
	cfg.check = true
	v.prefs.Set(cfg)
	tt.Frame()
	if !state.startup || !v.checking.Peek() || !state.lastAttempt.Equal(start) {
		t.Fatal("开启时缺少冷启动检查")
	}
	private.Set(true)
	tt.Frame()
	v.apply(model.UpdateSnapshot{})
	v.prefs.Set(cfg)
	tt.SetWindowActive(false)
	tt.Advance(59 * time.Minute)
	tt.SetWindowActive(true)
	if v.checking.Peek() {
		t.Fatal("切换隐私或 1 小时冷却期内重新聚焦导致重复检查")
	}
	tt.SetWindowActive(false)
	tt.Advance(time.Minute)
	focus := tt.Now()
	tt.SetWindowActive(true)
	if !v.checking.Peek() || !state.lastAttempt.Equal(focus) {
		t.Fatal("满 1 小时后重新聚焦未检查")
	}
	v.checking.Set(false)
	tt.SetWindowActive(false)
	tt.SetWindowActive(true)
	if v.checking.Peek() {
		t.Fatal("冷却期内失焦切回不应重复检查")
	}
	// 从隐藏状态重新打开 App 主窗口时应立即检查一次。
	tt.SetWindowHidden(true)
	tt.Frame()
	reopen := tt.Now()
	tt.SetWindowHidden(false)
	if !v.checking.Peek() || !state.lastAttempt.Equal(reopen) {
		t.Fatal("从隐藏重新打开主窗口时未触发检查更新")
	}
}

func TestDialogSharesBeaconAndGuardsOuterClose(t *testing.T) {
	var view *kit.Page
	var v *screen
	var state Prompts
	show, fold := ui.NewSignal(false), ui.NewSignal(false)
	navigate := func(id string) { show.Set(id == "updates") }
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(203)).Children(func() {
			Beacon(kit.NewPage(nil, nil, "zh-CN", false, navigate), fold.Get, &state)
			v = beacons[ui.Current()]
		})
		ui.DialogBase(show, func(_, panel ui.Element) {
			panel.Style(s.Width(560), s.MaxHeight(460))
			view = kit.NewPage(nil, nil, "zh-CN", false, navigate)
			View(view)
		})
	}, 960, 700)
	defer tt.Close()
	r := model.UpdateCheckResult{HasUpdate: true, LatestVersion: "2.0.0", DownloadURL: "https://example.invalid/app.dmg", CanLaunch: true}
	d := model.UpdateDownloadState{Status: "completed", FilePath: "app.dmg"}
	v.apply(model.UpdateSnapshot{Release: &r, DownloadState: d})
	tt.Advance(300 * time.Millisecond)
	if err := tt.Click(v.T("updateDialogInstallNow")); err != nil {
		t.Fatal(err)
	}
	if !show.Peek() || view == nil || view.RequestClose == nil || !tt.HasText(v.T("updateDialogPackageReady")) {
		t.Fatal("手动安装按钮应打开共享更新状态的详情", tt.Texts())
	}
	r.Enforcement = model.UpdateEnforcementRequired
	v.apply(model.UpdateSnapshot{Release: &r, DownloadState: d})
	view.RequestClose()
	if !show.Peek() {
		t.Fatal("强制更新被外层关闭")
	}
	r.Enforcement = model.UpdateEnforcementRecommended
	v.apply(model.UpdateSnapshot{Release: &r, DownloadState: d})
	v.checking.Set(true)
	view.RequestClose()
	if !show.Peek() {
		t.Fatal("检查中被外层关闭")
	}
	v.checking.Set(false)
	view.RequestClose()
	if show.Peek() {
		t.Fatal("检查结束后未恢复关闭")
	}
}
