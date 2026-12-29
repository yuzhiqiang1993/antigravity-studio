package kit

import (
	"image"
	"math"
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

func TestIconButtonHoverDoesNotBlink(t *testing.T) {
	tt := ui.NewTester(func() {
		ui.Box().Style(s.Padding(20)).Children(func() {
			IconButton("refresh-cw", "Refresh", func() {})
		})
	}, 120, 100)
	defer tt.Close()
	tt.Frame()
	box, ok := tt.Find("Refresh")
	if !ok {
		t.Fatal("未找到图标按钮")
	}
	ink := func(img *image.RGBA) int {
		b := img.Bounds()
		x0, y0 := max(b.Min.X, int(box.X)+4), max(b.Min.Y, int(box.Y)+4)
		x1, y1 := min(b.Max.X, int(math.Ceil(float64(box.X+box.W)))-4), min(b.Max.Y, int(math.Ceil(float64(box.Y+box.H)))-4)
		ref := img.RGBAAt(int(box.X)+2, int(box.Y)+2)
		n := 0
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				c := img.RGBAAt(x, y)
				dr, dg, db := int(c.R)-int(ref.R), int(c.G)-int(ref.G), int(c.B)-int(ref.B)
				if dr*dr+dg*dg+db*db > 25*25 {
					n++
				}
			}
		}
		return n
	}
	before := ink(tt.Image())
	if before < 10 {
		t.Fatalf("悬停前未检测到图标像素: %d", before)
	}
	tt.MoveTo(ui.Point{X: box.X + box.W/2, Y: box.Y + box.H/2})
	for step := range 12 {
		if got := ink(tt.Image()); got < before/2 {
			t.Fatalf("图标按钮移入第 %d 帧闪烁消失: %d/%d", step, got, before)
		}
		tt.Advance(16 * time.Millisecond)
	}
	tt.MoveTo(ui.Point{X: 2, Y: 2})
	for step := range 12 {
		if got := ink(tt.Image()); got < before/2 {
			t.Fatalf("图标按钮移出第 %d 帧闪烁消失: %d/%d", step, got, before)
		}
		tt.Advance(16 * time.Millisecond)
	}
}

func TestLoopMotionFollowsWindowAndPreferences(t *testing.T) {
	var progress *ui.Animated
	tt := ui.NewTester(func() {
		progress = VisibilityLoop(time.Second, nil)
		ui.Box().Style(s.Size(20), ui.LiveOpacity(progress), SpinAttr())
		ui.Box().Style(s.Size(20), PulseOpacity(.4, 500*time.Millisecond, nil))
	}, 120, 100)
	defer tt.Close()
	check := func(playing bool) {
		t.Helper()
		tt.Advance(200 * time.Millisecond)
		if tt.Animating() != playing || (progress.Peek() > 0) != playing {
			t.Fatalf("playing=%v running=%v progress=%v", playing, tt.Animating(), progress.Peek())
		}
	}
	check(true)
	tt.SetWindowHidden(true)
	check(false)
	tt.SetWindowHidden(false)
	check(true)
	tt.SetReduceMotion(true)
	check(false)
	tt.SetReduceMotion(false)
	check(true)
}
