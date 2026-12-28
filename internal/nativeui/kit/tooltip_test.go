package kit

import (
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestMountTooltipsMatchesDispatchSurface(t *testing.T) {
	const tipText = "1 天 12 小时后重置 (12/29 21:56)\n本机已计 124241133 tokens (≈$45.15) · 推算满额 ≈$117.24"
	for _, tc := range []struct {
		name, mode, palette string
	}{
		{"light-white", "light", "white"},
		{"dark-white", "dark", "white"},
		{"light-blue", "light", "blue"},
		{"dark-red", "dark", "red"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var wantBg s.Color
			var wantInk s.Color
			tt := ui.NewTester(func() {
				ui.Effect(func() { ApplyTheme(model.AppConfig{ThemeMode: tc.mode, ThemePalette: tc.palette}) })
				ui.Effect(func() {
					th := ui.Current().Theme()
					c := Colors()
					if th.Dark {
						wantBg = c.Card.Mix(c.High, .42)
					} else {
						wantBg = c.Surface
					}
					wantInk = th.Text
				})
				MountTooltips()
				ui.Column().Style(s.Width(520), s.Height(240), s.Padding(140, 24, 16, 24), s.Background(s.Palette.Background)).Children(func() {
					ui.Row().Label("quota-row").Style(s.Width(280), s.Height(36), s.Padding(0, 10), s.Align(s.Center), s.Radius(10),
						s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).
						Tooltip(tipText).
						Children(func() {
							ui.Text("周额度  61.49%").Style(s.FontSize(12.5), s.FontWeight(s.Semibold))
						})
				})
			}, 520, 240)
			defer tt.Close()
			tt.SetReduceMotion(true)
			tt.SetScale(2)
			tt.Frame()

			row, ok := tt.Find("quota-row")
			if !ok {
				t.Fatal("未找到目标行")
			}
			tt.MoveTo(row.Center())
			tt.Advance(600 * time.Millisecond)
			tt.Frame()

			tipBox, ok := tt.Find(tipText)
			if !ok {
				t.Fatalf("Tooltip 未展示，当前文本: %v", tt.Texts())
			}
			// 取 Tooltip 内边距背景像素，确认颜色对齐调度中枢卡片底色而非黑/白反色。
			img := tt.Image()
			px := img.RGBAAt(int((tipBox.X-5)*2), int((tipBox.Y+4)*2))
			diff := func(a, b uint8) int {
				if a > b {
					return int(a - b)
				}
				return int(b - a)
			}
			if diff(px.R, wantBg.R) > 12 || diff(px.G, wantBg.G) > 12 || diff(px.B, wantBg.B) > 12 {
				t.Fatalf("%s Tooltip 背景 %v 未对齐卡片色 %v", tc.name, px, wantBg)
			}
			if ratio := contrastRatio(wantInk, wantBg); ratio < 4.5 {
				t.Fatalf("%s Tooltip 文字对比度不足: %.2f", tc.name, ratio)
			}
			if len(tt.Untracked()) != 0 || len(tt.OwnedWrites()) != 0 {
				t.Fatalf("响应式诊断异常: untracked=%v owned=%v", tt.Untracked(), tt.OwnedWrites())
			}
		})
	}
}
