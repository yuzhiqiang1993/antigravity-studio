package nativeui

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func TestSidebarPasswordBook(t *testing.T) {
	svc, bus := windowService(t)
	dir := svc.GetAppInfo().DataDir
	var page *kit.Page
	list := routes()
	for i, r := range list {
		list[i].view = func(p *kit.Page) {
			page = p
			if r.id == kit.AccountManager {
				r.view(p)
			} else {
				ui.Text(r.id)
			}
		}
	}
	for _, pinned := range []bool{false, true} {
		prefs, err := store.LoadDesktopPreferences(dir)
		if err != nil || prefs.PasswordBookPinned != pinned {
			t.Fatalf("启动时固定偏好错误 %v", err)
		}
		tt := ui.NewTester(func() { mount(svc, bus, &atomic.Bool{}, list, &prefs) }, 1360, 892)
		tt.Advance(time.Second)
		nav := page.T("navAccountManager")
		if tt.HasText(nav) != pinned {
			t.Fatal("启动时侧栏未应用固定偏好")
		}
		key := "vaultPinSidebar"
		if pinned {
			key = "vaultUnpinSidebar"
			if err := tt.Click(nav); err != nil {
				t.Fatal(err)
			}
		} else {
			page.Jump("passwords", kit.Destination{PasswordAccountID: "test-account"})
		}
		tt.Advance(300 * time.Millisecond)
		before := page
		if err := tt.Click(page.T(key)); err != nil {
			t.Fatal(err)
		}
		tt.Advance(300 * time.Millisecond)
		pos, found := tt.Find(nav)
		if before != page || page.Ctx.Err() != nil || !found || (pos.X < 228) == pinned {
			t.Fatal("固定状态切换应原地生效")
		}
		if !pinned {
			a, okA := tt.Find(page.T("navAccounts"))
			b, okB := tt.Find(nav)
			m, okM := tt.Find(page.T("navModels"))
			if !okA || !okB || !okM || a.Y >= b.Y || b.Y >= m.Y || page.PasswordAccountID != "test-account" {
				t.Fatal("侧栏顺序或账号定位错误")
			}
			tt.Key(ui.Cmd, ui.Key3)
			tt.Advance(300 * time.Millisecond)
			if !tt.HasText("models") {
				t.Fatal("固定密码本改变了模型服务快捷键")
			}
		}
		for end := time.Now().Add(3 * time.Second); ; {
			tt.Frame()
			saved, err := store.LoadDesktopPreferences(dir)
			if err == nil && saved.PasswordBookPinned != pinned {
				break
			}
			if time.Now().After(end) {
				t.Fatalf("固定偏好未保存 %v", err)
			}
			time.Sleep(5 * time.Millisecond)
		}
		tt.Close()
	}
}
