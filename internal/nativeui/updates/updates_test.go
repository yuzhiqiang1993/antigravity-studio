package updates

import (
	"math"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestInstallRechecksConfirmedRelease(t *testing.T) {
	r := model.UpdateCheckResult{HasUpdate: true, LatestVersion: "2.0.0", AssetName: "studio.exe", DownloadURL: "https://example.invalid/studio.exe", CanLaunch: true}
	d := model.UpdateDownloadState{Status: "completed", FilePath: `C:\temp\studio.exe`}
	snapshot := model.UpdateSnapshot{Release: &r, DownloadState: d}
	if !canInstall(snapshot, r, manual) || canInstall(snapshot, r, automatic) || canIgnore(r, d) {
		t.Fatal("未遵守后端的手动安装能力或已完成状态")
	}
	confirmed := r
	for _, mutate := range []func(*model.UpdateCheckResult, *model.UpdateDownloadState){
		func(r *model.UpdateCheckResult, d *model.UpdateDownloadState) { r.LatestVersion = "2.0.1" },
		func(r *model.UpdateCheckResult, d *model.UpdateDownloadState) { r.DownloadURL = "" },
		func(r *model.UpdateCheckResult, d *model.UpdateDownloadState) { d.FilePath = "/tmp/stale.exe" },
		func(r *model.UpdateCheckResult, d *model.UpdateDownloadState) {
			d.Status, d.ProgressRatio = "downloading", 1
		},
		func(r *model.UpdateCheckResult, d *model.UpdateDownloadState) { r.CanLaunch = false },
	} {
		next, progress := r, d
		mutate(&next, &progress)
		if canInstall(model.UpdateSnapshot{Release: &next, DownloadState: progress}, confirmed, manual) {
			t.Fatalf("不应允许安装版本 %s，状态 %s", next.LatestVersion, progress.Status)
		}
	}
}

// 使用 MyGo 内存视图，所有交互止于确认框，不初始化客户端或接触本机安装器。
func testView(t *testing.T) (*screen, *ui.Tester) {
	t.Helper()
	var v *screen
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(12)).Children(func() {
			v = newScreen(kit.NewPage(nil, nil, model.LanguageEnglish, true, nil))
			v.watchActive()
			v.render()
		})
	}, 1080, 700)
	tt.Frame()
	t.Cleanup(tt.Close)
	v.prefs.Set(preferences{loaded: true, check: true, download: true})
	return v, tt
}

func TestRequiredUpdateCannotBeDismissedAndGuardsActiveRequests(t *testing.T) {
	v, tt := testView(t)
	r := model.UpdateCheckResult{HasUpdate: true, LatestVersion: "2.0.0", AssetName: "studio.dmg", DownloadURL: "https://example.invalid/studio.dmg", CanAutoInstall: true, Enforcement: model.UpdateEnforcementRequired}
	v.apply(model.UpdateSnapshot{Release: &r, DownloadState: model.UpdateDownloadState{Status: "completed", FilePath: "/tmp/studio.dmg"}})
	v.active.Set(2)
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.ClickAt(ui.Point{X: 4, Y: 4})
	tt.Frame()
	if !tt.HasText(v.T("updateDialogRequiredTitle")) || tt.HasText(v.T("updateDialogLater")) || tt.HasText(v.T("updateDialogIgnoreVersion")) {
		t.Fatal(tt.Texts())
	}
	if err := tt.Click(v.T("updateDialogForceAutoInstall")); err != nil {
		t.Fatal(err, tt.Texts())
	}
	if !tt.HasText(v.T("updateDialogForceRestartMessage", "count", "2")) {
		t.Fatal(tt.Texts())
	}
	v.active.Set(3)
	tt.Frame()
	if err := tt.Click(v.T("commonConfirm")); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText(v.T("updateDialogForceRestartMessage", "count", "3")) {
		t.Fatal("确认时新增的在途请求未被提示", tt.Texts())
	}
	if err := tt.Click(v.T("commonCancel")); err != nil {
		t.Fatal(err)
	}
	v.active.Set(0)
	tt.Advance(time.Second)
	v.active.Set(1)
	tt.Frame()
	v.active.Set(0)
	tt.Advance(1500 * time.Millisecond)
	if !tt.HasText(v.T("updateBeaconSettling")) {
		t.Fatal("新请求到来后没有重新计算空闲观察期", tt.Texts())
	}
	tt.Advance(time.Second)
	if !tt.HasText(v.T("updateDialogAutoInstall")) || tt.HasText(v.T("updateBeaconSettling")) {
		t.Fatal(tt.Texts())
	}
	if issues := tt.Untracked(); len(issues) > 0 {
		t.Fatal(issues)
	}
}

func TestCheckFailurePreservesAvailableVersion(t *testing.T) {
	v, tt := testView(t)
	r := model.UpdateCheckResult{HasUpdate: true, LatestVersion: "2.0.0", AssetName: "app.deb", DownloadURL: "https://example.invalid/app.deb"}
	v.apply(model.UpdateSnapshot{Release: &r})
	v.checkError.Set("[rate_limited] HTTP 429")
	tt.Frame()
	if !tt.HasText(v.T("updateCheckRestrictedTitle")) || !tt.HasText(v.T("updateDialogDownloadNow")) {
		t.Fatal(tt.Texts())
	}
	if err := tt.Click(v.T("updateDialogIgnoreVersion")); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText(versionLabel(r)) || !tt.HasText(v.T("commonCancel")) {
		t.Fatal(tt.Texts())
	}
}

func TestManualFallbackRequiresValidArtifact(t *testing.T) {
	v, tt := testView(t)
	r := model.UpdateCheckResult{HasUpdate: true, LatestVersion: "2.0.0", AssetName: "app.dmg", CanAutoInstall: true, CanLaunch: true}
	d := model.UpdateDownloadState{Status: "completed", FilePath: "/tmp/app.dmg"}
	v.apply(model.UpdateSnapshot{Release: &r, DownloadState: d})
	tt.Frame()
	if !tt.HasText(v.T("updateDialogMissingSignature")) || tt.HasText(v.T("updateDialogDownloadNow")) || tt.HasText(v.T("updateDialogSignatureVerified")) {
		t.Fatal(tt.Texts())
	}
	r.DownloadURL = "https://example.invalid/app.dmg"
	v.apply(model.UpdateSnapshot{Release: &r, DownloadState: d})
	v.autoTried.Set(true)
	tt.Frame()
	if !tt.HasText(v.T("updateDialogInstallNow")) || !tt.HasText(v.T("updateDialogAutoInstall")) || !tt.HasText(v.T("updateDialogSignatureVerified")) {
		t.Fatal(tt.Texts())
	}
	v.launched.Set(true)
	tt.Frame()
	if !tt.HasText(v.T("updateDialogMacDmgGuide")) || !tt.HasText(v.T("updateDialogQuitAndInstall")) {
		t.Fatal(tt.Texts())
	}
	d.Status = "failed"
	v.apply(model.UpdateSnapshot{Release: &r, DownloadState: d})
	tt.Frame()
	if !tt.HasText(v.T("updateDialogRetryDownload")) || tt.HasText(v.T("updateDialogQuitAndInstall")) || tt.HasText(v.T("updateDialogSignatureVerified")) {
		t.Fatal(tt.Texts())
	}
}

func TestDownloadProgressPreservesChangelogAndHidesPrivateErrors(t *testing.T) {
	v, tt := testView(t)
	r := model.UpdateCheckResult{HasUpdate: true, LatestVersion: "2.0.0", DownloadURL: "https://example.invalid/a%20b.dmg", ReleaseNotes: "### 🇨🇳\n**A**\n### 🌐 English\n`B`", Enforcement: model.UpdateEnforcementRecommended}
	d := model.UpdateDownloadState{Status: "downloading", ProgressRatio: -1}
	v.apply(model.UpdateSnapshot{Release: &r, DownloadState: d})
	tt.Frame()
	if !tt.HasText(v.T("updateDialogConnecting")) || !tt.HasText("B") || !tt.HasText("a b.dmg") {
		t.Fatal(tt.Texts())
	}
	if err := tt.Click(v.T("updateDialogTabZh")); err != nil {
		t.Fatal(err)
	}
	d.BytesDownloaded, d.SpeedBytesPerSec = 1024, 512
	d.ProgressRatio = math.NaN()
	v.apply(model.UpdateSnapshot{Release: &r, DownloadState: d})
	tt.Frame()
	if !tt.HasText("A") || !tt.HasText(transfer(d)) || strings.Contains(transfer(d), "%") || ratio(d) >= 0 {
		t.Fatal(tt.Texts())
	}
	d.Status, d.Error = "failed", "/private/path"
	v.apply(model.UpdateSnapshot{Release: &r, DownloadState: d})
	tt.Frame()
	if !tt.HasText(v.T("updateDialogRetryDownload")) || tt.HasText(v.T("updateDialogIgnoreVersion")) || strings.Contains(strings.Join(tt.Texts(), " "), d.Error) {
		t.Fatal(tt.Texts())
	}
}

func TestDismissAndRequiredExitDuringDownload(t *testing.T) {
	v, tt := testView(t)
	var routes []string
	v.Navigate = func(id string) { routes = append(routes, id) }
	r := model.UpdateCheckResult{HasUpdate: true, LatestVersion: "2.0.0", DownloadURL: "https://example.invalid/update.dmg"}
	d := model.UpdateDownloadState{Status: "idle"}
	show := func() {
		v.apply(model.UpdateSnapshot{Release: &r, DownloadState: d})
		tt.Frame()
	}
	show()
	if err := tt.Click(v.T("updateDialogLater")); err != nil {
		t.Fatal(err)
	}
	r.Enforcement, d.Status = model.UpdateEnforcementRecommended, "downloading"
	show()
	if err := tt.Click(v.T("updateDialogBackgroundDownload")); err != nil {
		t.Fatal(err)
	}
	if strings.Join(routes, ",") != "dismiss,dismiss" || v.download.Peek().Status != "downloading" {
		t.Fatal("稍后提醒和后台下载只能关闭弹窗", routes)
	}
	r.Enforcement = model.UpdateEnforcementRequired
	show()
	v.dismiss()
	if len(routes) != 2 || tt.HasText(v.T("updateDialogBackgroundDownload")) || tt.HasText(v.T("updateDialogBackgroundHint")) {
		t.Fatal("强制更新不可转入后台", tt.Texts())
	}
	if err := tt.Click(v.T("updateDialogQuitApp")); err != nil {
		t.Fatal(err)
	}
	// 确认过程中经历一次短请求，计数已归零，仍须重新提示空闲观察期。
	v.active.Set(1)
	tt.Frame()
	v.active.Set(0)
	tt.Frame()
	if err := tt.Click(v.T("commonConfirm")); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText(v.T("commonCancel")) || !tt.HasText(v.T("updateBeaconSettling")) {
		t.Fatal("退出前没有再次确认", tt.Texts())
	}
}

func TestDownloadProgressMotion(t *testing.T) {
	v, tt := testView(t)
	r := model.UpdateCheckResult{HasUpdate: true, LatestVersion: "2.0.0", DownloadURL: "https://example.invalid/update.dmg"}
	d := model.UpdateDownloadState{Status: "downloading", TotalBytes: 10240, BytesDownloaded: 1024, ProgressRatio: .1, SpeedBytesPerSec: 512}
	v.apply(model.UpdateSnapshot{Release: &r, DownloadState: d})
	tt.Frame()
	progress := func() float64 {
		bar, ok := tt.AccessByRole(ui.RoleProgress, v.T("updateDialogDownloading"))
		if !ok || bar.Bounds.H != 6 {
			t.Fatal("下载进度条不可见", bar.Bounds)
		}
		return bar.Now
	}
	if !tt.HasText("1.0 KB / 10.0 KB (10%) · 1 KB/s") {
		t.Fatal(tt.Texts())
	}
	d.ProgressRatio = .8
	v.download.Set(d)
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	if n := progress(); n <= .11 || n >= .79 {
		t.Fatal("进度过渡缺失", n)
	}
	tt.Advance(100 * time.Millisecond)
	if n := progress(); math.Abs(n-.8) > .001 {
		t.Fatal("进度未到目标值", n)
	}
	tt.SetReduceMotion(true)
	d.ProgressRatio = .92
	v.download.Set(d)
	tt.Frame()
	if n := progress(); math.Abs(n-.92) > .001 {
		t.Fatal("减少动态时未立即更新", n)
	}
	d.TotalBytes, d.ProgressRatio = 0, -1
	v.download.Set(d)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	if n := progress(); n >= 0 || tt.Animating() {
		t.Fatal("未知长度误报完成或持续请求动画帧", n)
	}
}
