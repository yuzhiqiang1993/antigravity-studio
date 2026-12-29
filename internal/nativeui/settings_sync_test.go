package nativeui

import (
	"sync/atomic"
	"testing"
	"testing/synctest"

	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/settings"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

func TestSettingsRefreshAndPresetReadback(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		svc, bus := windowService(t)
		var reads atomic.Int32
		service.SetDesktopHostBridge(svc, service.DesktopHostBridge{
			IsTrayAvailable: func() bool { return true },
			GetGlobalShortcutsStatus: func() model.GlobalShortcutsStatus {
				reads.Add(1)
				return model.GlobalShortcutsStatus{TrayAvailable: true}
			},
		})
		var p *kit.Page
		tt := ui.NewTester(func() {
			p = kit.NewPage(svc, bus, "zh-CN", false, nil)
			settings.View(p)
		}, 1600, 900)
		defer tt.Close()
		settle := func() {
			for range 5 {
				synctest.Wait()
				tt.Frame()
			}
		}
		click := func(key string) {
			t.Helper()
			if err := tt.Click(p.T(key)); err != nil {
				t.Fatal(err)
			}
			settle()
		}
		settle()
		reads.Store(0)
		bus.NotifyDesktopRefresh()
		settle()
		if n := reads.Load(); n != 1 {
			t.Errorf("刷新一次总览读取了 %d 次快捷键状态", n)
		}
		tt.SetWindowHidden(true)
		settle()
		reads.Store(0)
		bus.EmitGlobalShortcutsChanged()
		settle()
		if reads.Load() != 0 {
			t.Error("隐藏的设置页仍在读取快捷键状态")
		}
		tt.SetWindowHidden(false)
		settle()
		if n := reads.Swap(0); n != 1 {
			t.Errorf("恢复窗口读取了 %d 次快捷键状态", n)
		}
		bus.EmitGlobalShortcutsChanged()
		settle()
		if n := reads.Load(); n != 1 {
			t.Errorf("恢复后单独更新快捷键时读取了 %d 次状态", n)
		}

		click("settingsPresetSaverName")
		click("settingsPresetApplyBtn")
		click("commonConfirm")
		if !svc.GetConfig().LightweightMode || tt.HasText(p.T("accountsRelayConfigStale")) {
			t.Error("应用预设后未正确回读配置")
		}
		reads.Store(0)
		click("settingsGeneral")
		if n := reads.Load(); n != 1 {
			t.Errorf("切到常规设置读取了 %d 次快捷键状态", n)
		}
	})
}
