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
				!got.RefreshBatchCheckAvailability || got.LastWorkspaceImportSource != dir {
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
