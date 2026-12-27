package browsers

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestProfileSizeRefresh(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "data")
	if err := os.WriteFile(path, []byte("123"), 0o600); err != nil {
		t.Fatal(err)
	}
	profile := model.ManagedBrowserProfileView{ID: "p", DirectoryPath: dir}
	rows := []model.ManagedBrowserProfileView{profile}
	if err := measureProfiles(t.Context(), rows, nil); err != nil || rows[0].DiskBytes != 3 {
		t.Fatalf("首轮统计失败：%v %v", rows, err)
	}
	prev := newEnvironment(model.BrowserEnvironmentSnapshot{ManagedProfiles: rows}, nil, model.OutboundProxyConfig{})
	if err := os.WriteFile(path, []byte("123456"), 0o600); err != nil {
		t.Fatal(err)
	}
	check := func(p model.ManagedBrowserProfileView, snapshot *environment, want int64) {
		t.Helper()
		result := []model.ManagedBrowserProfileView{p}
		if err := measureProfiles(t.Context(), result, snapshot); err != nil || result[0].DiskBytes != want {
			t.Fatalf("目录统计应为 %d，实际 %d，错误 %v", want, result[0].DiskBytes, err)
		}
	}
	check(profile, prev, 3)
	check(profile, nil, 6)
	profile.IsRunning = true
	check(profile, prev, 6)
	profile.IsRunning = false
	profile.DirectoryPath = t.TempDir()
	check(profile, prev, 0)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := measureProfiles(ctx, rows, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("页面关闭后仍使用了不完整的结果：%v", err)
	}
}

func TestAccountOverride(t *testing.T) {
	global := managedTarget("global")
	bound := managedTarget("selected")
	follow := target{Mode: model.BrowserTargetSystemDefault}
	e := newEnvironment(model.BrowserEnvironmentSnapshot{
		DefaultTarget: global, AccountBindings: map[string]target{"a": bound},
	}, nil, model.OutboundProxyConfig{})
	if e.override("a", bound) != nil || e.override("b", follow) != nil || e.override("", global) != nil {
		t.Fatal("saved targets must resolve in the service")
	}
	if got := e.override("a", follow); got == nil || *got != global {
		t.Fatal("preview of unbinding should skip the previous binding")
	}
	if got := e.override("", follow); got == nil || *got != follow {
		t.Fatal("an explicit system choice must bypass the global default")
	}
}

func TestProfileUpdatePreservesBindings(t *testing.T) {
	m := model.ManagedBrowserProfileView{ID: "restored", Name: "Restored", NeedsBrowser: true, BrowserEngine: model.BrowserEngineChromium,
		BoundAccountIDs: []string{"a", "b"}, ProxyMode: model.BrowserProxyModeCustom,
		CustomProxy:         &model.BrowserCustomProxy{Protocol: model.OutboundProxyProtocolSOCKS5, Host: model.LoopbackIPv4, Port: 1080},
		FingerprintOverride: &model.BrowserFingerprintOverride{HardwareConcurrency: 12, WebGLRenderer: "Custom", WebGLVendor: "Vendor"},
	}
	e := newEnvironment(model.BrowserEnvironmentSnapshot{Browsers: []model.DetectedBrowser{
		{ID: "firefox", Engine: model.BrowserEngineGecko, Available: true, SupportsProfiles: true},
		{ID: "chrome", Engine: model.BrowserEngineChromium, Available: true, SupportsProfiles: true},
	}}, nil, model.OutboundProxyConfig{})
	b := newScreen(&kit.Page{Lang: "en-US"})
	b.data.Set(e)
	f := b.form(&editRequest{profile: m})
	if !slices.Equal(f.kernels, []string{"chrome"}) || f.kernel.Peek() != "" {
		t.Fatal("relink needs an explicit compatible kernel")
	}
	f.kernel.Set("chrome")
	r, msg := f.payload()
	if msg != "" {
		t.Fatal(msg)
	}
	u := f.updateRequest(r)
	if u.UpdateBinding || u.BrowserID != "chrome" || u.ID != m.ID || *u.CustomProxy != *m.CustomProxy || *u.FingerprintOverride != *m.FingerprintOverride {
		t.Fatal("relink must preserve bindings and overrides")
	}
	f.host.Set("user:pass@example.invalid")
	if _, msg = f.payload(); msg == "" || strings.Contains(msg, "pass") {
		t.Fatal("invalid proxy should fail without echoing user info")
	}
	f.host.Set(model.LoopbackIPv4)
	f.width.Set("1280px")
	if _, msg = f.payload(); msg == "" {
		t.Fatal("invalid viewport accepted")
	}
	f.isolated.Set(false)
	if r, msg = f.payload(); msg != "" || r.FingerprintMode != model.BrowserFingerprintModeOff || r.FingerprintOverride != m.FingerprintOverride {
		t.Fatal("invalid hidden draft should not prevent turning off fingerprint isolation")
	}
}

func TestLateBindingChange(t *testing.T) {
	original := testEnvironment()
	b := newScreen(&kit.Page{Lang: "en-US"})
	b.data.Set(original)
	f := b.form(&editRequest{profile: original.ManagedProfiles[0]})
	if f.stale("") {
		t.Fatal("unchanged binding rejected")
	}
	current := testEnvironment()
	current.ManagedProfiles[0].BoundAccountIDs = []string{"a", "other"}
	b.data.Set(current)
	if !f.stale("") || f.stale("a") {
		t.Fatal("a concurrent binding should only block an overwrite")
	}
}

func TestBrowserDialogs(t *testing.T) {
	// 仅挂载渲染层；不扫描机器、不构造服务，也不执行写入和启动操作。
	for _, lang := range model.StudioLanguages() {
		t.Run(lang, func(t *testing.T) {
			var b *screen
			tt := ui.NewTester(func() {
				b = newScreen(kit.NewPage(nil, nil, lang, true, nil))
				b.data = ui.NewSignal(testEnvironment())
				b.loading = ui.NewSignal(false)
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(12), s.FontSize(13)).Children(b.render)
			}, 1080, 700)
			defer tt.Close()
			click := func(text string) {
				t.Helper()
				if err := tt.Click(text); err != nil {
					t.Fatal(err)
				}
				tt.Advance(300 * time.Millisecond)
				for _, node := range tt.AccessAll() {
					if strings.Contains(node.Name+node.Value+node.Description, "private-") || strings.Contains(node.Name+node.Value, "personal@example.org") {
						t.Fatalf("private text exposed after %q", text)
					}
					box := node.UnclippedBounds
					if node.Focusable && !node.Offscreen && (box.X < -1 || box.X+box.W > 1081) {
						t.Fatalf("control %q out of frame after %q: %v", node.Name, text, box)
					}
				}
			}
			click(b.T("accountsMoreActionsTooltip"))
			click(b.T("browserActionDelete"))
			if !tt.HasExactText(b.T("commonConfirm")) {
				t.Fatal("delete should require confirmation")
			}
			click(b.T("commonCancel"))
			click(b.T("browserActionEdit"))
			click(b.T("browserFormAdvancedToggle"))
			if !tt.HasExactText(b.T("browserFieldNote")) {
				t.Fatal("advanced fields not loaded")
			}
			click(b.T("commonCancel"))
			click(b.T("browserCreateManagedBtn"))
			click(b.T("browserFingerprintModeNative"))
			if tt.HasExactText(b.T("browserFormFingerprintSeed")) {
				t.Fatal("本机模式不应展示独立指纹参数")
			}
			click(b.T("browserFingerprintModeIsolated"))
			if !tt.HasExactText(b.T("browserFormFingerprintSeed")) {
				t.Fatal("切回独立指纹时应展开参数")
			}
			click(b.T("browserFormFingerprintTitle"))
			click(b.T("browserFormFingerprintRandomize"))
			click(b.T("browserFormFingerprintTitle"))
			click(b.T("browserFormProxySectionModes"))
			click(b.T("browserProxyModeCustom"))
			if !tt.HasExactText(b.T("browserProxyCustomPort")) {
				t.Fatal("missing custom proxy editor")
			}
			click(b.T("commonCancel"))
			click(b.T("browserTabSystem"))
			click(b.T("browserTabKernels"))
			click(b.T("browserKernelAddBtn"))
			click(b.T("commonCancel"))
			click(b.T("browserActionBindAccount"))
			click(b.T("browserAnomalyEnvSwitch"))
			click(b.T("browserActionQuickLinks"))
			click(b.T("browserFormBack"))
			e := b.data.Peek()
			click(b.targetName(e, systemTarget(e.SystemProfiles[0])))
			click(b.T("browserAccountActionSaveBind"))
			if !tt.HasExactText(b.T("commonConfirm")) {
				t.Fatal("changing a binding should require confirmation")
			}
			click(b.T("commonCancel"))
			click(b.T("commonCancel"))
			click(b.T("browserLaunchUrlsLabel") + " (1)")
			click(b.T("browserLaunchUrlsPresetGmail"))
			if !tt.HasText("2 / 8") {
				t.Fatal("preset not added")
			}
			click(b.T("commonCancel"))
			if len(tt.Untracked()) > 0 || len(tt.OwnedWrites()) > 0 {
				t.Fatalf("signal reads %v writes %v", tt.Untracked(), tt.OwnedWrites())
			}
		})
	}
}

func testEnvironment() *environment {
	return newEnvironment(model.BrowserEnvironmentSnapshot{
		Browsers: []model.DetectedBrowser{{ID: "chrome", Name: "Chrome", Engine: model.BrowserEngineChromium, Available: true, SupportsProfiles: true, ExecutablePath: "/private-path/Chrome"}},
		ManagedProfiles: []model.ManagedBrowserProfileView{{ID: "p", Name: "private-name", BrowserID: "chrome", BrowserEngine: model.BrowserEngineChromium, BrowserAvailable: true, DirectoryPath: "/private-path",
			BoundAccountIDs: []string{"a"}, FingerprintSeed: "private-seed", EffectiveProxy: "http://private-proxy:80", DetectedEmail: "personal@example.org"}},
		SystemProfiles:  []model.SystemBrowserProfile{{BrowserID: "chrome", DisplayName: "private-name", ProfileDirectory: "private-path", Engine: model.BrowserEngineChromium}},
		ProfilesRootDir: "/private-path", DefaultProfilesRootDir: "/private-path", LaunchURLs: []string{model.DefaultBrowserLaunchURL},
		DefaultTarget: target{Mode: model.BrowserTargetSystemDefault}, AccountBindings: map[string]target{"a": managedTarget("p")},
	}, []model.AccountInfo{{ID: "a", Profile: model.AccountProfile{Email: "personal@example.org"}}}, model.OutboundProxyConfig{})
}
