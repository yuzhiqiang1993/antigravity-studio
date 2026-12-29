package nativeui

import (
	"sync/atomic"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/locale"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func windowService(t testing.TB) (*service.StudioService, *service.EventBus) {
	return localizedService(t, "zh-CN")
}

func localizedService(t testing.TB, lang string) (*service.StudioService, *service.EventBus) {
	t.Helper()
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "LOCALAPPDATA", "ANTIGRAVITY_APP_DATA_DIR", "ANTIGRAVITY_STUDIO_CONFIG_PATH"} {
		t.Setenv(key, home)
	}
	paths := store.NewAppDataPaths(home)
	cfg, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.Update(func(c *model.AppConfig) error {
		c.HasCompletedOnboarding = true
		c.AutoCheckUpdate = false
		c.Language = lang
		c.ThemeMode = "light"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	accounts, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	bus := service.NewEventBus()
	svc := service.NewStudioServiceWithDependencies(cfg, accounts, nil, nil, nil, service.StudioServiceDependencies{Paths: paths, EventBus: bus})
	t.Cleanup(func() { service.CloseStudioService(svc) })
	return svc, bus
}

// 不启动宿主与调度，验证窗口切换和事件生命周期。
func TestWindowNavigationAndSubscriptions(t *testing.T) {
	svc, bus := windowService(t)
	private := &atomic.Bool{}
	var mounted *kit.Page
	var updates int
	view := func(p *kit.Page) {
		mounted = p
		p.Header("navOverview", nil, p.PrivacyButton)
		ui.Text(p.Mask("alice@example.test"))
		p.On("privacy_changed", func() { updates++ })
	}
	routes := []route{{"overview", "navOverview", "layout-grid", "", view}, {"accounts", "navAccounts", "users", "", view}, {"settings", "navSettings", "settings", "", view}}
	tt := ui.NewTester(func() { mount(svc, bus, private, routes, nil) }, 1400, 860)
	defer tt.Close()
	tt.Frame()
	click := func(key string) {
		t.Helper()
		if err := tt.Click(locale.Text("zh-CN", key)); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	first := mounted
	click("navAccounts")
	if first.Ctx.Err() == nil || first == mounted {
		t.Fatal("旧页未解除绑定")
	}
	click("privacyModeOff")
	if !private.Load() || tt.HasText("alice@example.test") || !tt.HasText("al***ce@example.test") {
		t.Fatal("切换后仍然显示未脱敏信息")
	}
	click("sidebarCollapse")
	click("navSettings")
	if !mounted.Private {
		t.Fatal("切页丢失隐私模式")
	}
	before := updates
	for range 20 {
		bus.NotifyPrivacyChanged()
	}
	tt.Frame()
	if updates != before+1 {
		t.Fatalf("事件未合并 %d → %d", before, updates)
	}
	tt.SetWindowHidden(true)
	bus.NotifyPrivacyChanged()
	tt.Frame()
	if updates != before+1 {
		t.Fatal("隐藏期间未停止订阅")
	}
	tt.SetWindowHidden(false)
	tt.Frame()
	tt.Frame()
	if updates != before+2 {
		t.Fatalf("恢复时未同步快照 %d → %d", before, updates)
	}
	if errors := tt.Untracked(); len(errors) > 0 {
		t.Errorf("未跟踪读取 %v", errors)
	}
}

// 和旧版 Sidebar 的 228/92 宽、280 ms 收放及首行间距保持一致。
func TestSidebarMotionAndIdle(t *testing.T) {
	svc, bus := windowService(t)
	list := []route{{"overview", "navOverview", "layout-grid", "", func(*kit.Page) {}}}
	tt := ui.NewTester(func() { mount(svc, bus, &atomic.Bool{}, list, nil) }, 1280, 800)
	defer tt.Close()
	tt.SetTitleBar(ui.TitleBar{Left: 80, Bottom: 24, Height: 34})
	first := func() ui.Rect {
		t.Helper()
		r, ok := tt.Find(locale.Text("zh-CN", "navOverview"))
		if !ok {
			t.Fatal("找不到导航入口")
		}
		return r
	}
	tt.Advance(1500 * time.Millisecond)
	open := first()
	if open != (ui.Rect{X: 12, Y: 165, W: 203, H: 46}) {
		t.Fatalf("展开态错位 %v", open)
	}
	tt.Key(ui.Cmd, ui.KeyB)
	tt.Advance(90 * time.Millisecond)
	mid := first()
	if mid.W >= open.W || mid.W <= 59 || mid.Y >= open.Y || mid.Y <= 115 {
		t.Fatalf("缺少收起中间帧 %v", mid)
	}
	tt.Key(ui.Cmd, ui.KeyB)
	tt.Advance(300 * time.Millisecond)
	if r := first(); r != open {
		t.Fatalf("中途反转后未复位 %v", r)
	}
	tt.SetReduceMotion(true)
	tt.Key(ui.Cmd, ui.KeyB)
	tt.Frame()
	if r := first(); r != (ui.Rect{X: 16, Y: 115, W: 59, H: 46}) {
		t.Fatalf("减少动效时未直接收起 %v", r)
	}
	tt.Advance(time.Second)
	before := tt.Stats().Frames
	tt.Advance(5 * time.Second)
	if d := tt.Stats().Frames - before; d > 0 {
		t.Fatalf("静止侧栏仍重绘 %d 帧", d)
	}
	if len(tt.Untracked())+len(tt.OwnedWrites()) != 0 {
		t.Fatalf("响应式错误 %v %v", tt.Untracked(), tt.OwnedWrites())
	}
}

func TestSidebarScrollKeepsBrandFixed(t *testing.T) {
	svc, bus := windowService(t)
	pages := routes()
	for i := range pages {
		pages[i].view = func(*kit.Page) {}
	}
	tt := ui.NewTester(func() { mount(svc, bus, &atomic.Bool{}, pages, nil) }, 1160, 570)
	defer tt.Close()
	tt.SetReduceMotion(true)
	tt.Frame()
	box := func(key string) ui.Rect {
		t.Helper()
		r, ok := tt.Find(locale.Text("zh-CN", key))
		if !ok {
			t.Fatal(key)
		}
		return r
	}
	for _, collapsed := range []bool{false, true} {
		if collapsed {
			tt.Key(ui.Cmd, ui.KeyB)
			tt.Frame()
		}
		logo, settings := box("sidebarExpand"), box("navSettings")
		tt.Scroll(ui.Point{X: 40, Y: 300}, 0, 600)
		tt.Advance(500 * time.Millisecond)
		if after := box("navSettings"); after.Y >= settings.Y || after.Y+after.H > 570 {
			t.Fatalf("未滚动到底部设置 %v → %v", settings, after)
		}
		if after := box("sidebarExpand"); after != logo {
			t.Fatalf("滚动时标志发生位移 %v → %v", logo, after)
		}
		tt.Scroll(ui.Point{X: 40, Y: 300}, 0, -600)
		tt.Advance(500 * time.Millisecond)
	}
	tt.Resize(1160, 940)
	tt.Advance(time.Second)
	if r := box("navSettings"); r.Y+r.H != 940-16 {
		t.Fatalf("空间充足时设置应贴底 %v", r)
	}
}

func TestDialogCloseGuardAndDestination(t *testing.T) {
	svc, bus := windowService(t)
	var page *kit.Page
	var dialog *kit.Page
	var prompts int
	show := func(p *kit.Page) { page = p; ui.Button("设置调度").OnClick(func() { p.Navigate("relay") }) }
	dialogView := func(p *kit.Page) {
		dialog = p
		p.RequestClose = func() {
			prompts++
			p.Confirm("未保存的配置", "", func() { p.Navigate("dismiss") })
		}
		ui.Text("编辑草稿")
	}
	list := []route{{"overview", "navOverview", "layout-grid", "", show}, {"usage", "navUsage", "chart-column", "", show}, {"settings", "navSettings", "settings", "", show}, {"relay", "accountsRelayConfigTitle", "waypoints", "accounts", dialogView}}
	tt := ui.NewTester(func() { mount(svc, bus, &atomic.Bool{}, list, nil) }, 1280, 800)
	defer tt.Close()
	click := func(txt string) {
		t.Helper()
		if err := tt.Click(txt); err != nil {
			t.Fatal(err)
		}
		tt.Advance(350 * time.Millisecond)
	}
	tt.Advance(350 * time.Millisecond)
	original := page
	click("设置调度")
	draft := dialog
	if draft == nil {
		t.Fatal("未挂载调度弹窗")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(350 * time.Millisecond)
	if !tt.HasText("未保存的配置") || draft != dialog || prompts != 1 {
		t.Fatalf("Esc 绕过草稿确认或重新挂载 %d %v", prompts, tt.Texts())
	}
	click(page.T("commonCancel"))
	if !tt.HasText("编辑草稿") || draft.Ctx.Err() != nil {
		t.Fatal("取消后草稿丢失")
	}
	click(page.T("commonClose"))
	click(page.T("commonConfirm"))
	if page != original || draft.Ctx.Err() == nil || tt.HasText("编辑草稿") {
		t.Fatal("弹窗关闭后没有保留下层页面或释放订阅")
	}
	page.OpenQuotaValue("claude", "pro")
	tt.Frame()
	if !page.QuotaValue || page.QuotaFamily != "claude" || page.QuotaTier != "pro" {
		t.Fatal("估值跳转条件丢失")
	}
	page.Navigate("data")
	tt.Frame()
	if !page.DataSettings || page.QuotaValue {
		t.Fatal("数据设置跳转缺失或残留估值条件")
	}
	if len(tt.Untracked())+len(tt.OwnedWrites()) != 0 {
		t.Fatalf("响应式错误 %v %v", tt.Untracked(), tt.OwnedWrites())
	}
}

func TestPageLeaveAndViewPreferences(t *testing.T) {
	svc, bus := windowService(t)
	var current *kit.Page
	var next func()
	render := func(p *kit.Page) { current = p }
	list := []route{{"overview", "navOverview", "layout-grid", "", render}, {"activity", "navActivity", "file-text", "", render}}
	tt := ui.NewTester(func() { mount(svc, bus, &atomic.Bool{}, list, nil) }, 1280, 800)
	defer tt.Close()
	tt.Frame()
	start := current
	current.SaveListMode(true, true)
	current.BeforeLeave = func(continueLeave func()) { next = continueLeave }
	tt.Key(ui.Cmd, ui.Key7)
	tt.Frame()
	if next == nil || start != current || start.Ctx.Err() != nil {
		t.Fatal("快捷键绕过了工作台草稿确认")
	}
	next()
	tt.Frame()
	if start == current || current.Prefs.ActivityListMode != "cluster" || current.Prefs.OverviewListMode != "timeline" {
		t.Fatal("两个列表的组织方式串扰或未保存")
	}
}

// 保留正式导航顺序、图标、标题和快捷键。内容换成内存标签，不触发宿主、网络和存储读取。
func TestDesktopShortcutsAcrossLocalesAndScale(t *testing.T) {
	items := []string{"overview", "accounts", "models", "customize", "sessions", "usage", "activity", "backup", "settings"}
	keys := []ui.Key{ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5, ui.Key6, ui.Key7, ui.Key8, ui.Key9}
	for _, lang := range model.StudioLanguages() {
		t.Run(lang, func(t *testing.T) {
			svc, bus := localizedService(t, lang)
			all := routes()
			var subset []route
			for _, id := range items {
				for _, item := range all {
					if item.id != id {
						continue
					}
					item.view = func(p *kit.Page) { ui.Text("page-" + id) }
					subset = append(subset, item)
				}
			}
			if len(subset) != len(items) {
				t.Fatal("主导航条目缺失")
			}
			tt := ui.NewTester(func() { mount(svc, bus, &atomic.Bool{}, subset, nil) }, 1400, 860)
			defer tt.Close()
			tt.SetTitleBar(ui.TitleBar{Right: 138, Height: 32})
			tt.SetReduceMotion(true)
			for _, scale := range []float32{1, 1.5, 2} {
				tt.SetScale(scale)
				tt.Frame()
				for i, r := range subset {
					label := locale.Text(lang, r.label)
					if rect, ok := tt.Find(label); !ok || rect.W < 44 || rect.H < 36 || label == r.label || kit.Glyph(r.icon) == nil {
						t.Fatalf("%s @%.1fx 无可用入口 %v", r.id, scale, rect)
					}
					tt.Key(ui.Cmd, keys[i])
					tt.Frame()
					if !tt.HasText("page-" + r.id) {
						t.Fatalf("%s @%.1fx 快捷键不匹配", r.id, scale)
					}
				}
				tt.Key(ui.Cmd, ui.Key1)
				tt.Key(ui.Cmd, ui.KeyComma)
				tt.Frame()
				if !tt.HasText("page-settings") {
					t.Fatal("逗号快捷键未进入设置")
				}
				tt.Key(ui.Cmd, ui.KeyB)
				tt.Frame()
			}
			if len(tt.Untracked())+len(tt.OwnedWrites()) > 0 {
				t.Fatalf("%v %v", tt.Untracked(), tt.OwnedWrites())
			}
		})
	}
}

func TestAuxiliaryJumpReachesComposerChild(t *testing.T) {
	for _, target := range []string{"title", "optimize"} {
		t.Run(target, func(t *testing.T) {
			svc, bus := windowService(t)
			var child *kit.Page
			start := func(p *kit.Page) {
				ui.Button("Open auxiliary setting").OnClick(func() { p.Jump("composer", kit.Destination{ComposerSetting: target}) })
			}
			config := func(p *kit.Page) {
				child = p
				ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
					ui.Box().Style(s.Height(1000), s.NoShrink(true))
					p.BindSpotlight(ui.Text("target preference").Style(s.Height(40), s.NoShrink(true)), target, 0, false)
				})
			}
			list := []route{{"overview", "navOverview", "layout-grid", "", start}, {"composer", "composerHudHeaderLabel", "monitor", "customize", config}}
			tt := ui.NewTester(func() { mount(svc, bus, &atomic.Bool{}, list, nil) }, 1280, 800)
			defer tt.Close()
			tt.Advance(time.Second)
			if err := tt.Click("Open auxiliary setting"); err != nil {
				t.Fatal(err)
			}
			tt.Advance(time.Second)
			if child == nil || child.Spotlight.Peek().ID != target || child.Spotlight.Peek().At.IsZero() || child.ComposerSetting != "" {
				t.Fatal("composer child did not receive the one-shot setting spotlight")
			}
			pref, found := tt.AccessNamed("target preference")
			if !found || pref.Bounds.Y < 0 || pref.Bounds.Y >= 800 {
				t.Fatalf("preference not scrolled into view: %+v", pref)
			}
			if issues := append(tt.Untracked(), tt.OwnedWrites()...); len(issues) > 0 {
				t.Fatal(issues)
			}
		})
	}
}
