package nativeui

import (
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 仅挂载入口和导航信号，不创建真实服务，也不启动探测。
func TestNetworkEntryReopensSettings(t *testing.T) {
	w := &window{lang: ui.NewSignal("zh-CN"), private: ui.NewSignal(false), required: ui.NewSignal(false), collapsed: ui.NewSignal(false),
		network:        ui.NewSignal(&model.CurrentNetworkStatus{Status: model.CurrentNetworkAvailable, GatewayOK: true, PublicRegionCode: "JP"}),
		showingNetwork: ui.NewSignal(false), modal: ui.NewSignal[*route](nil), routes: []route{{id: "network", label: "settingsNetwork", parent: "settings"}},
	}
	original := w.lookup("network")
	w.active = ui.NewSignal(original)
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(228), s.Height(s.Fill), s.Padding(12, 12, 84), s.Justify(s.End)).Children(func() { w.networkEntry(original) })
	}, 800, 650)
	defer tt.Close()
	for _, key := range []string{"settingsNetwork", "sidebarNetworkActionSettings"} {
		if err := tt.Click(w.networkMonitor.T(key)); err != nil {
			t.Fatal(err)
		}
		tt.Advance(300 * time.Millisecond)
	}
	if active := w.active.Peek(); active == original || active.id != "network" {
		t.Fatal("网络路由切至其他设置分段后，再次点击没有重新定位")
	}
	before := w.networkMonitor
	w.private.Set(true)
	tt.Frame()
	if w.networkMonitor == before || before.Ctx.Err() == nil || tt.HasText("JP") {
		t.Fatal("切换隐私后仍保留旧浮窗或地区")
	}
	if len(tt.Untracked())+len(tt.OwnedWrites()) > 0 {
		t.Fatalf("untracked %v writes %v", tt.Untracked(), tt.OwnedWrites())
	}
}
