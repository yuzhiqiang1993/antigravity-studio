package browsers

import (
	"math"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestBrowserActionMotion(t *testing.T) {
	for _, reduced := range []bool{false, true} {
		tt := ui.NewTesterWith(func() {
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				action("新建环境", primary, func() { kit.Icon("plus", 14).Label("图标") }).OnClick(func() {})
			})
		}, 300, 180, ui.TesterOptions{ReduceMotion: reduced})
		find := func(label string) ui.Rect {
			t.Helper()
			r, found := tt.Find(label)
			if !found || r.W <= 0 {
				t.Fatalf("无法定位 %s", label)
			}
			return r
		}
		icon, button := find("图标"), find("新建环境")
		tt.MoveTo(button.Center())
		tt.Advance(160 * time.Millisecond)
		hover := find("图标")
		tt.PressButton(button.Center(), 0, 1)
		tt.Advance(70 * time.Millisecond)
		press := find("图标")
		tt.Advance(80 * time.Millisecond)
		down := find("新建环境")
		tt.ReleaseButton(button.Center(), 0)
		tt.Close()
		if reduced {
			if icon != hover || icon != press || button != down {
				t.Error("减少动态时不应移动图标或缩放按钮")
			}
			continue
		}
		near := func(v, target float32) bool { return math.Abs(float64(v-target)) < .01 }
		if !near(hover.W/icon.W, 1.08) || !near(icon.Center().Y-hover.Center().Y, 1) || !near(down.W/button.W, .98) || press.W > icon.W*.91 {
			t.Fatalf("按钮反馈不符，悬停 %v，按压 %v，按钮 %v", hover, press, down)
		}
	}
}

func TestBrowserPreviewNeedsConfirmation(t *testing.T) {
	e := testEnvironment()
	pending := systemTarget(e.SystemProfiles[0])
	pending.NeedsConfirmation = true
	e.AccountBindings["a"] = pending
	if e.canPreview("a", confirmed(pending)) || !e.canPreview("a", managedTarget("p")) {
		t.Fatal("仅应阻止未确认的本机目标试开和打开快捷链接")
	}
	e.DefaultTarget = pending
	follow := target{Mode: model.BrowserTargetSystemDefault}
	if e.canPreview("", confirmed(pending)) || e.canPreview("a", follow) {
		t.Fatal("跟随全局时仍需确认本机目标")
	}
}
