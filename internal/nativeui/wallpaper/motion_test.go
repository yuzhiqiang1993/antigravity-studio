package wallpaper

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func movingWall(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile("../testdata/moving-wall.svg")
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestWallpaperLoopLayersAndLifecycle(t *testing.T) {
	motion := ParseMotion(movingWall(t), 1600, false)
	if motion == nil || len(motion.layers) != 4 {
		t.Fatal("未按 SVG 画序识别可播放图层")
	}
	pose, alpha := motion.layers[1].loop.at(1)
	if pose.X != 40 || alpha != .5 {
		t.Fatalf("独立透明度与位移动画 %v α=%f", pose, alpha)
	}
	if pose, _ = motion.layers[1].loop.at(3); pose.X != 40 {
		t.Fatal("往返播放未反向")
	}
	if pose, _ = motion.layers[2].loop.at(0); pose.X != 20 {
		t.Fatal("延迟或时长覆写失效")
	}
	show := ui.NewSignal(true)
	tt := ui.NewTester(func() {
		ui.Show(show, func() { motion.View(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill)) })
	}, 160, 90)
	defer tt.Close()
	tt.Frame()
	initial := tt.Image()
	if pixel := initial.RGBAAt(18, 18); pixel.G < 220 {
		t.Fatalf("初始图层像素错误 %v", pixel)
	}
	tt.Advance(time.Second)
	after := tt.Image()
	if pixel := after.RGBAAt(58, 18); pixel.G < 95 || pixel.G > 165 || bytes.Equal(after.Pix, initial.Pix) {
		t.Fatalf("位置和透明度未随时钟更新 %v", pixel)
	}
	tt.SetReduceMotion(true)
	tt.Advance(150 * time.Millisecond)
	still := tt.Image()
	if still.RGBAAt(18, 18).G < 230 || still.RGBAAt(18, 68).G < 230 {
		t.Fatal("降低动效未恢复原始静态布局")
	}
	idle := func() {
		t.Helper()
		tt.Advance(150 * time.Millisecond)
		before := tt.Stats().Painted
		tt.Advance(time.Second)
		if tt.Stats().Painted != before {
			t.Fatal("停止时仍在续帧")
		}
	}
	idle()
	tt.SetReduceMotion(false)
	tt.Advance(300 * time.Millisecond)
	if bytes.Equal(still.Pix, tt.Image().Pix) {
		t.Fatal("动效未恢复")
	}
	tt.SetWindowHidden(true)
	idle()
	tt.SetWindowHidden(false)
	tt.Advance(150 * time.Millisecond)
	before := tt.Stats().Frames
	tt.Advance(500 * time.Millisecond)
	if frames := tt.Stats().Frames - before; frames < 9 || frames > 11 {
		t.Fatalf("恢复后 500 ms 绘制 %d 帧", frames)
	}
	show.Set(false)
	idle()
	if len(tt.Untracked()) != 0 || len(tt.OwnedWrites()) != 0 {
		t.Fatalf("响应式诊断 %v %v", tt.Untracked(), tt.OwnedWrites())
	}
}

func TestWallpaperMotionFallback(t *testing.T) {
	rawSVG := string(movingWall(t))
	for _, bad := range []string{
		`<script/>`, `<image href="file:///tmp/x"/>`, `<use href="https://example.invalid/m.svg"/>`,
		`<path onload="foo()"/>`, `<style>@import "remote";</style>`, `<image href="data:image/png;base64,aA=="/>`,
		`<g style="animation:rise 1s infinite"/>`, `<rect fill="url(//example.invalid)"/>`,
		strings.Repeat(`<rect class="dot"/>`, maxWallLayers+1),
		strings.Repeat(` `, MaxMotionBytes),
	} {
		if ParseMotion([]byte(strings.Replace(rawSVG, "</svg>", bad+"</svg>", 1)), 160, false) != nil {
			t.Fatalf("不得启用未支持的动画输入 %.48s", bad)
		}
	}
	for _, unsafe := range []string{"scale(100)", "translate(1e30px,0)", "rotate(NaNdeg)", "matrix(1,0,0,1,1,1)"} {
		raw := strings.Replace(rawSVG, "translateX(80px)", unsafe, 1)
		if ParseMotion([]byte(raw), 160, false) != nil {
			t.Fatalf("动画变换应回退到静态 %s", unsafe)
		}
	}
}
