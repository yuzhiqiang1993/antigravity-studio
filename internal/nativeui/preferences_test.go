package nativeui

import (
	"io"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/control"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func TestDesktopPreferenceWriters(t *testing.T) {
	svc, bus := windowService(t)
	dir := svc.GetAppInfo().DataDir
	prefs := store.DefaultDesktopPreferences()
	var page *kit.Page
	pages := routes()
	for i := range pages {
		pages[i].view = func(p *kit.Page) { page = p; ui.Text("stub") }
	}
	tt := ui.NewTester(func() { mount(svc, bus, &atomic.Bool{}, pages, &prefs) }, 1360, 800)
	defer tt.Close()
	tt.Advance(400 * time.Millisecond)
	if err := store.UpdateDesktopPreferences(dir, func(p *store.DesktopPreferences) {
		p.CardViewConfig.Density = "compact"
		p.PasswordBookPinned = true
		p.SidebarOrder = []string{"overview", kit.AccountManager}
		p.RefreshBatchCheckAvailability = true
		p.SwitchRestartHosts = []string{"app"}
		p.LastWorkspaceImportSource = dir
	}); err != nil {
		t.Fatal(err)
	}
	// 同一帧内多次写入，包含待保存的不同字段和一次撤销。
	page.SaveListMode(true, false)
	prefs.CardViewConfig.ShowProxy = false
	page.SavePreferences()
	page.SaveListMode(false, false)
	page.SaveListMode(true, true)
	for end := time.Now().Add(3 * time.Second); ; {
		tt.Frame()
		got, err := store.LoadDesktopPreferences(dir)
		if err != nil {
			t.Fatal(err)
		}
		if got.OverviewListMode == "timeline" {
			if got.ActivityListMode != "cluster" || got.CardViewConfig.ShowProxy || got.CardViewConfig.Density != "compact" ||
				!got.PasswordBookPinned || !slices.Equal(got.SidebarOrder, []string{"overview", kit.AccountManager}) ||
				!got.RefreshBatchCheckAvailability || !slices.Equal(got.SwitchRestartHosts, []string{"app"}) || got.LastWorkspaceImportSource != dir {
				t.Fatalf("保存覆盖了独立偏好或丢失了待写字段：%+v", got)
			}
			break
		}
		if time.Now().After(end) {
			t.Fatalf("偏好未保存：%+v", got)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestDesktopPreferencesFollowControlAcrossWindows(t *testing.T) {
	svc, bus := windowService(t)
	dir := svc.GetAppInfo().DataDir
	state := store.NewAppDataPaths(dir).ControlStateFile()
	server := control.NewServer(svc, state, dir)
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	defer server.Stop()
	update := func(density, pin string, want int) {
		t.Helper()
		args := []string{"settings", "--card-density", density, "--pin-account-manager=" + pin, "--no-autostart", "--json"}
		if code := control.RunCLI(args, io.Discard, io.Discard, strings.NewReader(""), control.WithStatePath(state), control.WithAutoStart(false)); code != want {
			t.Fatalf("settings 退出码 %d，预期 %d", code, want)
		}
	}

	prefs := store.DefaultDesktopPreferences()
	var page *kit.Page
	pages := routes()
	for i := range pages {
		pages[i].view = func(p *kit.Page) { page = p; ui.Text("stub") }
	}
	open := func() *ui.Tester {
		tt := ui.NewTester(func() { mount(svc, bus, &atomic.Bool{}, pages, &prefs) }, 1360, 800)
		tt.Advance(400 * time.Millisecond)
		return tt
	}
	wait := func(tt *ui.Tester, density string, pinned bool) {
		t.Helper()
		for end := time.Now().Add(3 * time.Second); ; {
			tt.Frame()
			if prefs.CardViewConfig.Density == density && prefs.PasswordBookPinned == pinned && slices.Contains(page.Sidebar.Peek(), kit.AccountManager) == pinned {
				return
			}
			if time.Now().After(end) {
				t.Fatalf("未同步偏好 %s %v，当前为 %+v %v", density, pinned, prefs, page.Sidebar.Peek())
			}
			time.Sleep(5 * time.Millisecond)
		}
	}
	func() {
		tt := open()
		defer tt.Close()
		original := page
		update("compact", "true", 0)
		wait(tt, "compact", true)
		// 同一请求的侧栏已保存，后续卡片参数无效时仍需同步前者。
		update("invalid", "false", 1)
		wait(tt, "compact", false)
		update("compact", "true", 0)
		wait(tt, "compact", true)
		tt.SetWindowHidden(true)
		tt.Frame()
		update("standard", "false", 0)
		tt.Advance(300 * time.Millisecond)
		if !prefs.PasswordBookPinned {
			t.Fatal("隐藏期间仍在刷新偏好")
		}
		tt.SetWindowHidden(false)
		wait(tt, "standard", false)
		if original != page || len(tt.OwnedWrites())+len(tt.Untracked()) != 0 {
			t.Fatal("同步偏好重新挂载了页面或触发了受限写入", tt.OwnedWrites(), tt.Untracked())
		}
	}()
	// 轻量模式已销毁窗口，下一次打开仍沿用启动时的内存对象。
	update("compact", "true", 0)
	tt := open()
	defer tt.Close()
	wait(tt, "compact", true)
}

func TestDesktopPreferencesCloseWithPendingChanges(t *testing.T) {
	svc, bus := windowService(t)
	dir := svc.GetAppInfo().DataDir
	prefs := store.DefaultDesktopPreferences()
	var page *kit.Page
	pages := []route{{"overview", "navOverview", "layout-grid", "", func(p *kit.Page) { page = p; ui.Text("stub") }}}
	tt := ui.NewTester(func() { mount(svc, bus, &atomic.Bool{}, pages, &prefs) }, 1360, 800)
	tt.Advance(400 * time.Millisecond)
	if err := store.UpdateDesktopPreferences(dir, func(saved *store.DesktopPreferences) {
		saved.CardViewConfig.Density = "compact"
		saved.LastWorkspaceImportSource = dir
	}); err != nil {
		tt.Close()
		t.Fatal(err)
	}

	// 轻量模式关窗会直接卸载，连续编辑后没有下一帧来启动排队的保存。
	page.SaveListMode(true, false)
	page.SaveListMode(true, true)
	tt.Close()
	got, err := store.LoadDesktopPreferences(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got.ActivityListMode != "timeline" || got.OverviewListMode != "timeline" ||
		got.CardViewConfig.Density != "compact" || got.LastWorkspaceImportSource != dir {
		t.Fatalf("关窗丢失了待写更改或覆盖了其他入口的偏好 %+v", got)
	}
}
