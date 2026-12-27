package kit

import (
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestTabMotionInterruptAndReduce(t *testing.T) {
	selected := ui.NewSignal(0)
	labels := []string{"first", "second", "third"}
	tt := ui.NewTester(func() {
		Segmented(selected, labels...)
		TabContent(selected.Get, s.Of(s.Grow(1), s.Padding(20)), func(i int) {
			ui.Text("body-" + labels[i])
		})
	}, 400, 200)
	defer tt.Close()
	x := func() float32 {
		t.Helper()
		box, ok := tt.Find("body-" + labels[selected.Peek()])
		if !ok {
			t.Fatal("当前页签内容没有同步更新")
		}
		return box.X
	}
	rest := x()
	selected.Set(2)
	tt.Frame()
	start := x()
	tt.Advance(60 * time.Millisecond)
	mid := x()
	if start <= mid || mid <= rest || tt.HasText("body-first") {
		t.Fatalf("前进方向或内容异常 %v → %v → %v", start, mid, rest)
	}
	selected.Set(0)
	tt.Frame()
	if after := x(); after >= mid || after <= rest-10 {
		t.Fatalf("反向切换跳回起点 %v → %v", mid, after)
	}
	tt.Advance(320 * time.Millisecond)
	if x() != rest || tt.Animating() {
		t.Fatal("停止切换后仍在运动")
	}
	selected.Set(1)
	tt.Frame()
	tt.SetReduceMotion(true)
	tt.Frame()
	if x() != rest {
		t.Fatal("开启减少动态后未立即落位")
	}
	selected.Set(0)
	tt.Frame()
	if x() != rest || len(tt.Untracked())+len(tt.OwnedWrites()) != 0 {
		t.Fatalf("减少动态时发生位移或响应式错误 %v %v", tt.Untracked(), tt.OwnedWrites())
	}
}

// 退场元素已从无障碍树移除，只能从实际像素验证敏感信息是否还在绘制。
func TestPrivacyClearsExitingOverlay(t *testing.T) {
	private, open := ui.NewSignal(false), ui.NewSignal(false)
	tt := ui.NewTester(func() {
		BindOverlayPrivacy(private)
		ui.Dialog(open, func(panel ui.Element) {
			panel.Style(DialogMotion(), s.Height(90), s.Background(s.Hex("#ff0000")))
		})
	}, 360, 180)
	defer tt.Close()
	red := func() bool {
		c := tt.Image().RGBAAt(180, 90)
		return int(c.R)-int(c.G) > 40
	}
	open.Set(true)
	tt.Advance(300 * time.Millisecond)
	open.Set(false)
	tt.Frame()
	if !red() {
		t.Fatal("正常关闭时缺少退场帧")
	}
	private.Set(true)
	tt.Frame()
	if red() {
		t.Fatal("进入隐私模式首帧仍绘制旧弹窗")
	}
	private.Set(false)
	tt.Frame()
	if red() {
		t.Fatal("快速切回后旧弹窗重新出现")
	}
	open.Set(true)
	tt.Advance(300 * time.Millisecond)
	if !red() {
		t.Fatal("重新打开的弹窗不可见")
	}
}
