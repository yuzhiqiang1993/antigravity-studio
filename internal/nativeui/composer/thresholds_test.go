package composer

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
)

// 两个滑块叠在同一条轨道上，越过另一端后，指针仍应调整最初按下的节点。
func TestStageTrackDoesNotCross(t *testing.T) {
	var c *controller
	var d petDraft
	tt := ui.NewTester(func() {
		c = &controller{Page: kit.NewPage(nil, nil, "zh-CN", false, nil)}
		d = petDraft{low: ui.NewSignal(40.), high: ui.NewSignal(70.), custom: ui.NewSignal(true), stage: ui.NewSignal(0)}
		ui.Column().Style(s.Width(s.Fill), s.Padding(20)).Children(func() { c.stageTrack(d, func() bool { return !d.custom.Get() }) })
	}, 440, 140)
	defer tt.Close()
	track, ok := tt.AccessByRole(ui.RoleSlider, c.T("composerHudPetStage2Label"))
	if !ok {
		t.Fatal("找不到二阶滑块")
	}
	at := func(pct float32) ui.Point { b := track.Bounds; return ui.Point{X: b.X + b.W*pct/100, Y: b.Center().Y} }
	tt.Drag(at(40), at(83))
	if d.low.Peek() != 69 || d.high.Peek() != 70 {
		t.Fatalf("拖动二阶后阈值为 %v/%v", d.low.Peek(), d.high.Peek())
	}
	tt.SetReduceMotion(true)
	tt.Drag(at(70), at(90))
	tt.Key(0, ui.KeyLeft)
	if d.low.Peek() != 69 || d.high.Peek() != 89 {
		t.Fatalf("拖动并微调三阶后阈值为 %v/%v", d.low.Peek(), d.high.Peek())
	}
	d.custom.Set(false)
	tt.Frame()
	tt.Drag(at(69), at(37))
	if d.low.Peek() != 69 {
		t.Fatal("跟随主题时仍可拖动")
	}
}
