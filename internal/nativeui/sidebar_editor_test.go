package nativeui

import (
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func TestSidebarEditor(t *testing.T) {
	svc, bus := windowService(t)
	prefs := store.DefaultDesktopPreferences()
	prefs.PasswordBookPinned = true // 旧版只有这个开关，没有布局。
	if err := store.UpdateDesktopPreferences(svc.GetAppInfo().DataDir, func(p *store.DesktopPreferences) { *p = prefs }); err != nil {
		t.Fatal(err)
	}
	var page *kit.Page
	pages := routes()
	for i, r := range pages {
		pages[i].view = func(p *kit.Page) {
			page = p
			if r.id == "sidebar" {
				r.view(p)
			} else {
				ui.Text("stub-" + r.id)
			}
		}
	}
	tt := ui.NewTester(func() { mount(svc, bus, &atomic.Bool{}, pages, &prefs) }, 1360, 892)
	defer tt.Close()
	tt.SetSystemMenus(true)
	frame := func() { tt.Advance(400 * time.Millisecond) }
	frame()
	open := func() { page.Navigate("sidebar"); frame() }
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		frame()
	}
	action := func(key, pageKey string) string { return page.T(key) + " · " + page.T(pageKey) }
	pos := func(key string) ui.Point {
		t.Helper()
		r, ok := tt.Find(action("sidebarRemove", key))
		if !ok {
			t.Fatal("missing row", key)
		}
		// 从行内的空白区域拖动，避开右侧操作按钮和同名的侧栏入口。
		return ui.Point{X: r.X - 148, Y: r.Center().Y}
	}
	open()
	if !tt.HasText(page.T("navAccountManager")) || page.Sidebar.Peek()[2] != kit.AccountManager {
		t.Fatal("旧版密码本固定设置未保留")
	}
	from, to := pos("navUsage"), pos("navAccounts")
	to.Y -= 10
	tt.Drag(from, to)
	frame()
	if got := page.Sidebar.Peek(); got[0] != "overview" || got[1] != "usage" {
		t.Fatal("拖动排序错误", got)
	}
	click(action("sidebarDown", "navUsage"))
	if page.Sidebar.Peek()[2] != "usage" {
		t.Fatal("下移未生效")
	}
	click(action("sidebarRemove", "navAccountManager"))
	click(action("sidebarAdd", "navAccountManager"))
	click(action("sidebarRemove", "navModels"))
	custom := slices.Clone(page.Sidebar.Peek())
	if !slices.Contains(custom, kit.AccountManager) || slices.Contains(custom, "models") {
		t.Fatal("显隐未生效", custom)
	}
	click(page.T("sidebarReset"))
	if !slices.Equal(page.Sidebar.Peek(), navigation) || prefs.PasswordBookPinned {
		t.Fatal("恢复默认未清除固定")
	}
	click(page.T("sidebarUndo"))
	if !slices.Equal(page.Sidebar.Peek(), custom) || !prefs.PasswordBookPinned {
		t.Fatal("恢复默认后撤销失败")
	}
	tt.Resize(1000, 670)
	frame()
	click(page.T("sidebarMore"))
	if err := tt.ChooseMenuItem(page.T("navModels")); err != nil {
		t.Fatal(err)
	}
	frame()
	if !tt.HasText("stub-models") {
		t.Fatal("更多菜单未打开隐藏页面")
	}
	tt.Key(ui.Cmd, ui.Key2)
	frame()
	if !tt.HasText("stub-accounts") {
		t.Fatal("排序改变了数字快捷键")
	}
	tt.Key(ui.Cmd, ui.Key3)
	frame()
	if !tt.HasText("stub-models") {
		t.Fatal("隐藏页面丢失原快捷键")
	}
	for end := time.Now().Add(3 * time.Second); ; {
		tt.Frame()
		saved, err := store.LoadDesktopPreferences(svc.GetAppInfo().DataDir)
		if err == nil && slices.Equal(saved.EffectiveSidebarOrder(), custom) {
			break
		}
		if time.Now().After(end) {
			t.Fatal("布局未保存", err, saved.SidebarOrder)
		}
		time.Sleep(5 * time.Millisecond)
	}
	if un, ow := tt.Untracked(), tt.OwnedWrites(); len(un)+len(ow) != 0 {
		t.Fatal(un, ow)
	}
}

func TestAccountManagerTabs(t *testing.T) {
	svc, bus := windowService(t)
	prefs := store.DefaultDesktopPreferences()
	prefs.SidebarOrder = []string{"overview", "browsers", "models", "passwords", "accounts"}
	if err := store.UpdateDesktopPreferences(svc.GetAppInfo().DataDir, func(p *store.DesktopPreferences) { *p = prefs }); err != nil {
		t.Fatal(err)
	}
	var page *kit.Page
	pages := routes()
	for i, r := range pages {
		pages[i].view = func(p *kit.Page) {
			page = p
			if r.id == kit.AccountManager {
				p.AccountManagerHeader(func() {})
			}
			ui.Text("stub-" + r.id)
		}
	}
	tt := ui.NewTester(func() { mount(svc, bus, &atomic.Bool{}, pages, &prefs) }, 1360, 892)
	defer tt.Close()
	frame := func() { tt.Advance(400 * time.Millisecond) }
	frame()
	click := func(key string) {
		t.Helper()
		if err := tt.Click(page.T(key)); err != nil {
			t.Fatal(err)
		}
		frame()
	}
	if !slices.Equal(page.Sidebar.Peek(), []string{"overview", kit.AccountManager, "models", "accounts"}) {
		t.Fatal("两个旧入口未按原先位置合并", page.Sidebar.Peek())
	}
	click("navAccountManager")
	if !page.BrowserTab {
		t.Fatal("原浏览器入口优先时应落在浏览器配置")
	}
	previous := page
	click("vaultTitle")
	if page.BrowserTab || previous.Ctx.Err() == nil {
		t.Fatal("切换密码本未释放浏览器页面")
	}
	previous = page
	click("browserEntryPillLabel")
	if !page.BrowserTab || previous.Ctx.Err() == nil {
		t.Fatal("切换浏览器未释放密码本")
	}
	page.Navigate("accounts")
	frame()
	click("navAccountManager")
	if !page.BrowserTab {
		t.Fatal("没有保留本次运行中上次使用的标签")
	}
	page.Navigate("accounts")
	frame()
	page.Jump("passwords", kit.Destination{PasswordAccountID: "fixture"})
	frame()
	if page.BrowserTab || page.PasswordAccountID != "fixture" {
		t.Fatal("卡片直达密码本被上次标签覆盖")
	}
	click("vaultUnpinSidebar")
	if page.Prefs.PasswordBookPinned || slices.Contains(page.Sidebar.Peek(), kit.AccountManager) {
		t.Fatal("旧固定开关未同步清除")
	}
	click("navAccounts")
	if tt.HasText(page.T("navAccountManager")) {
		t.Fatal("取消固定后残留侧栏入口")
	}
	page.Navigate("browsers")
	frame()
	if !page.BrowserTab {
		t.Fatal("浏览器直达失败")
	}
	if un, ow := tt.Untracked(), tt.OwnedWrites(); len(un)+len(ow) != 0 {
		t.Fatal(un, ow)
	}
}
