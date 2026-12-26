package kit

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

const movingWall = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 160 90">
<defs><style>
.dot {animation:rise 2s linear infinite alternate}
.late {animation-duration:4s; animation-delay:-1s}
@keyframes rise {0% {transform:translateX(0);opacity:1} 50% {opacity:0.5} 100% {transform:translateX(80px);opacity:1}}
@media (prefers-reduced-motion: reduce) { .dot { animation: none } }
</style></defs>
<rect width="160" height="90" fill="#101010"/>
<g fill="#fff"><rect class="dot" x="10" y="10" width="18" height="18"/><rect class="dot late" x="10" y="60" width="18" height="18"/></g>
<rect x="100" y="8" width="10" height="22" fill="#f00"/></svg>`

func TestWallpaperLoopLayersAndLifecycle(t *testing.T) {
	w := &model.ActiveThemeWallpaper{MimeType: "image/svg+xml", DataURL: "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(movingWall))}
	motion := loadWallpaper(w, false).motion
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

func TestAnimatedWallpaperSwitch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		bus := service.NewEventBus()
		cfg := model.AppConfig{ThemeMode: "light", ThemeProfile: model.ThemeProfileConfig{Source: model.ThemeSourcePack, PackID: "day"}}
		load := func(mode string) model.ActiveThemePayload {
			raw := movingWall
			if mode == "dark" {
				raw = strings.Replace(raw, "2s linear infinite", "2s steps(3) infinite", 1)
			}
			wall := &model.ActiveThemeWallpaper{MimeType: "image/svg+xml", DataURL: "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(raw))}
			return model.ActiveThemePayload{Found: true, Variant: model.ThemeVariant{Mode: mode, WallpaperOpacity: 1}, Wallpaper: wall}
		}
		tt := ui.NewTester(func() {
			windowTheme(NewPage(&service.StudioService{}, bus, "zh-CN", false, nil), func() model.AppConfig { return cfg }, load)
		}, 160, 90)
		defer tt.Close()
		settle := func() { tt.Frame(); synctest.Wait(); tt.Frame(); tt.Advance(150 * time.Millisecond) }
		settle()
		before := tt.Image()
		tt.Advance(900 * time.Millisecond)
		if bytes.Equal(before.Pix, tt.Image().Pix) {
			t.Fatal("主窗口未开始播放")
		}
		cfg.ThemeMode = "dark"
		bus.EmitConfigChanged(cfg)
		settle()
		before = tt.Image()
		start := tt.Stats().Frames
		tt.Advance(time.Second)
		if before.RGBAAt(18, 18).G < 230 || !bytes.Equal(before.Pix, tt.Image().Pix) || tt.Stats().Frames != start {
			t.Fatal("切至不支持的主题后，静态回退或旧动画清理失败")
		}
	})
}

func TestWallpaperMotionFallback(t *testing.T) {
	for _, bad := range []string{
		`<script/>`, `<image href="file:///tmp/x"/>`, `<use href="https://example.invalid/m.svg"/>`,
		`<path onload="foo()"/>`, `<style>@import "remote";</style>`, `<image href="data:image/png;base64,aA=="/>`,
		`<g style="animation:rise 1s infinite"/>`, `<rect fill="url(//example.invalid)"/>`,
		strings.Repeat(`<rect class="dot"/>`, maxWallLayers+1),
		strings.Repeat(` `, maxMotionBytes),
	} {
		if ParseWallpaperMotion([]byte(strings.Replace(movingWall, "</svg>", bad+"</svg>", 1)), 160, false) != nil {
			t.Fatalf("不得启用未支持的动画输入 %.48s", bad)
		}
	}
	for _, unsafe := range []string{"scale(100)", "translate(1e30px,0)", "rotate(NaNdeg)", "matrix(1,0,0,1,1,1)"} {
		raw := strings.Replace(movingWall, "translateX(80px)", unsafe, 1)
		if ParseWallpaperMotion([]byte(raw), 160, false) != nil {
			t.Fatalf("动画变换应回退到静态 %s", unsafe)
		}
	}
}
