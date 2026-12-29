package svgraster

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestAnimatedSVGClipsSpriteBeforeMovingAndFlipping(t *testing.T) {
	// 用两行两列不同颜色模拟划水和变姿势。第二行左右异色，便于核对转身。
	sheet := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 32 {
			col := color.RGBA{R: 255, A: 255}
			if x >= 16 {
				col = color.RGBA{G: 255, A: 255}
			}
			if y >= 16 && x < 8 {
				col = color.RGBA{B: 255, A: 255}
			}
			sheet.SetRGBA(x, y, col)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, sheet); err != nil {
		t.Fatal(err)
	}
	svg := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 40"><style>
	.swim{animation:swim 4s linear infinite} @keyframes swim{from{transform:translateX(0)}to{transform:translateX(40px)}}
	.face{animation:face 4s steps(1,end) infinite} @keyframes face{0%,90%{transform:scaleX(1)}49%{transform:scaleX(-1)}}
	.row{animation:row 4s steps(1,end) infinite} @keyframes row{0%{transform:translateY(0)}50%{transform:translateY(-16px)}}
	.step{animation:step 1s steps(2,end) infinite} @keyframes step{to{transform:translateX(-32px)}}
	</style><defs><clipPath id="cell"><path d="M0 0h16v16H0z"/></clipPath></defs>
	<g transform="translate(20 20)"><g class="swim"><g class="face"><g transform="translate(-8 -8)">
	<g clip-path="url(#cell)"><g class="row"><g class="step"><image width="32" height="32" href="data:image/png;base64,` + base64.StdEncoding.EncodeToString(buf.Bytes()) + `"/></g></g></g></g></g></g></g></svg>`
	motion := PreviewMotion([]byte(svg), 100, true)
	if motion == nil {
		t.Fatal("精灵图未生成动画")
	}
	tt := ui.NewTester(func() { motion.CoverView().Style(s.Width(s.Fill), s.Height(s.Fill)) }, 100, 40)
	defer tt.Close()
	tt.Frame()
	if p := tt.Image().RGBAAt(17, 20); p.R != 255 || p.G != 0 {
		t.Fatalf("第一帧错误 %v", p)
	}
	tt.Advance(750 * time.Millisecond)
	if p := tt.Image().RGBAAt(24, 20); p.G != 255 || p.R != 0 {
		t.Fatalf("移动时未切换列 %v", p)
	}
	tt.Advance(1500 * time.Millisecond)
	img := tt.Image()
	if a, b := img.RGBAAt(39, 20), img.RGBAAt(47, 20); a.R != 255 || a.G != 0 || b.B != 255 || b.R != 0 {
		t.Fatalf("未同时完成换行和翻转 %v %v", a, b)
	}
}

// 对话层排在大量装饰动画之后。人物转身时，另一帧的图形仍可被镜像复用。
func TestPreviewPathVariable(t *testing.T) {
	const css = `.track {offset-path:var(--routeA)} .speed {animation:go 4s linear infinite}
	@keyframes go {from{offset-distance:0%}to{offset-distance:100%}}`
	const style = `--other:path('M0 0L0 80');--routeA:path('M0 0L80 0');animation-delay:-500ms`
	hints := parseCSSMotionHints(css, nil)
	base, _, ok := evalMotionTransform("track speed", style, hints)
	pose := offsetPose("track speed", style, hints)
	if !ok || base.e != 10 || pose == nil {
		t.Fatal("应按 offset-path 引用的变量和延迟定位")
	}
	if m, _ := pose(1); m.X != 20 || m.Y != 0 {
		t.Fatal("应使用声明的时长沿路径运动")
	}
	if offsetPose("speed", style, hints) != nil {
		t.Fatal("未被引用的变量不能触发路径动画")
	}
}

func TestPreviewVectorStyles(t *testing.T) {
	const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 60"><style>
	.faint, #beacon {opacity:0;animation:2000ms linear infinite blink}
	@keyframes blink {0%,100%{opacity:0}25%,75%{opacity:1}}
	</style><rect width="100" height="60" fill="white"/>
	<rect id="beacon" style="animation-delay:-1s" width="40" height="60"/>
	<g style="opacity:0;animation-name:blink;animation-duration:2s;animation-iteration-count:infinite">
	<circle cx="80" cy="30" r="15"/></g></svg>`
	motion := PreviewMotion([]byte(svg), 200, false)
	if motion == nil {
		t.Fatal("小型纯矢量图应按 CSS 播放")
	}
	tt := ui.NewTester(func() { motion.CoverView().Style(s.Width(s.Fill), s.Height(s.Fill)) }, 100, 60)
	defer tt.Close()
	tt.Frame()
	if img := tt.Image(); img.RGBAAt(20, 30).R > 20 || img.RGBAAt(80, 30).R < 240 {
		t.Fatal("ID 选择器与行内延迟未生效")
	}
	tt.Advance(time.Second)
	if img := tt.Image(); img.RGBAAt(20, 30).R < 240 || img.RGBAAt(80, 30).R > 20 {
		t.Fatal("行内动画属性未按周期生效")
	}
}

func TestPreviewDialogueTimeline(t *testing.T) {
	svg := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 200 100"><style>
	.glow{animation:glow 1s linear infinite}
	@keyframes glow{from{opacity:.5}to{opacity:1}}
	.left, .right{opacity:0;animation:talk 8s linear infinite}
	.left{animation-delay:-1s}
	.right{animation-name:short;animation-delay:3s}
	@keyframes talk{0%,50%,100%{opacity:0;transform:translateY(2px)}10%,40%{opacity:1;transform:none}}
	@keyframes short{0%,25%,100%{opacity:0}5%,20%{opacity:1}}
	.actor{animation:move 8s linear infinite}
	@keyframes move{from{transform:translateX(0)}to{transform:translateX(16px)}}
	</style><rect width="200" height="100" fill="#fff"/>` +
		strings.Repeat(`<circle class="glow" cx="5" cy="90" r="2"/>`, 32) + `
	<g class="actor"><g class="left"><g id="line"><rect x="10" y="10" width="50" height="26" fill="red"/>
	<text x="24" y="28" font-size="16" fill="black">Hi</text></g></g>
	<g class="right"><use href="#line" transform="translate(180 0) scale(-1 1)"/></g></g></svg>`
	motion := PreviewMotion([]byte(svg), 200, false)
	if motion == nil {
		t.Fatal("对话动画丢失")
	}
	tt := ui.NewTester(func() { motion.CoverView().Style(s.Width(s.Fill), s.Height(s.Fill)) }, 200, 100)
	defer tt.Close()
	tt.Frame()
	first := tt.Image()
	if first.RGBAAt(15, 20).G > 20 || first.RGBAAt(140, 20).G < 240 {
		t.Fatal("首轮应只显示提前出场的左侧气泡")
	}
	ink := false
	for y := 14; y < 33; y++ {
		for x := 21; x < 47; x++ {
			if first.RGBAAt(x, y).R < 100 {
				ink = true
			}
		}
	}
	if !ink {
		t.Fatal("气泡里缺少台词文字")
	}
	tt.Advance(4 * time.Second)
	next := tt.Image()
	if next.RGBAAt(25, 20).G < 240 || next.RGBAAt(123, 20).G < 240 || next.RGBAAt(135, 20).G > 20 {
		t.Fatal("左侧应退场，右侧应随父层移动并显示镜像图形")
	}
	tt.Advance(1500 * time.Millisecond)
	if tt.Image().RGBAAt(145, 20).G < 240 {
		t.Fatal("独立 animation-name 指定的短台词未按时退场")
	}
	tt.Advance(2500 * time.Millisecond)
	if tt.Image().RGBAAt(15, 20).G > 20 {
		t.Fatal("下一轮未恢复左侧对话")
	}
}

func TestPreviewNestedSVGSpriteAndCompoundTransform(t *testing.T) {
	// 2 帧竖条精灵表：第 1 帧左红右黑，第 2 帧左蓝右绿，检验嵌套 <svg> 切帧、水平镜像和 rotate·scale·rotate 组合变换。
	sheet := image.NewRGBA(image.Rect(0, 0, 16, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 16; x++ {
			switch {
			case y < 16 && x < 8:
				sheet.Set(x, y, color.RGBA{R: 255, A: 255})
			case y < 16:
				sheet.Set(x, y, color.RGBA{R: 20, G: 20, B: 20, A: 255})
			case x < 8:
				sheet.Set(x, y, color.RGBA{B: 255, A: 255})
			default:
				sheet.Set(x, y, color.RGBA{G: 255, A: 255})
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, sheet); err != nil {
		t.Fatal(err)
	}
	svg := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 80 60"><style>
	.pulse{animation:pulse 2s steps(1) infinite}
	@keyframes pulse{0%{transform:rotate(0deg) scale(1,1) rotate(0deg)}50%{transform:rotate(90deg) scale(1,1) rotate(-90deg)}100%{transform:rotate(0deg) scale(1,1) rotate(0deg)}}
	.bell{animation:bell 2s steps(1) infinite}
	@keyframes bell{0%{transform:translateY(-16px)}50%{transform:translateY(0px)}100%{transform:translateY(-16px)}}
	</style><rect width="80" height="60" fill="#000"/>
	<g transform="translate(40 30) scale(-1 1) translate(-40 -30)">
	<g class="pulse" style="transform-origin:40px 30px">
	<svg x="32" y="22" width="16" height="16"><image class="bell" width="16" height="32" preserveAspectRatio="none" href="data:image/png;base64,` + base64.StdEncoding.EncodeToString(buf.Bytes()) + `"/></svg>
	</g></g></svg>`

	motion := PreviewMotion([]byte(svg), 160, true)
	if motion == nil {
		t.Fatal("嵌套 <svg> 精灵表未生成预览动画")
	}
	tt := ui.NewTester(func() { motion.CoverView().Style(s.Width(s.Fill), s.Height(s.Fill)) }, 80, 60)
	defer tt.Close()
	tt.Frame()
	img0 := tt.Image()
	// t=0: translateY(-16px) 选中第 2 帧（左蓝右绿），经 scale(-1 1) 镜像后变为左绿右蓝，且保持在 y=22..38 框内不向上飞出。
	if left, right := img0.RGBAAt(35, 30), img0.RGBAAt(44, 30); left.G < 200 || right.B < 200 {
		t.Fatalf("首帧镜像切帧错误: left=%v right=%v", left, right)
	}
	if above := img0.RGBAAt(40, 14); above.G > 20 || above.B > 20 || above.R > 20 {
		t.Fatalf("精灵帧不应位移到嵌套 <svg> 裁剪框之外: above=%v", above)
	}
	tt.Advance(1100 * time.Millisecond)
	img1 := tt.Image()
	// t=1.1s: 切换至第 1 帧（左红右黑），镜像后右侧应为红色。
	if right := img1.RGBAAt(44, 30); right.R < 200 || right.B > 30 {
		t.Fatalf("切帧后未显示镜像第 1 帧: right=%v", right)
	}
}
