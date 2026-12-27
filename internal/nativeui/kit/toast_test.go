package kit

import (
	"errors"
	"math"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func contrastRatio(fg, bg s.Color) float64 {
	l1, l2 := luminance(fg)+.05, luminance(bg)+.05
	return max(l1/l2, l2/l1)
}

func TestToastPaletteContrast(t *testing.T) {
	for _, palette := range []string{"white", "blue", "green", "red"} {
		for _, mode := range []string{"light", "dark"} {
			t.Run(palette+"/"+mode, func(t *testing.T) {
				tt := ui.NewTester(func() {
					ApplyTheme(model.AppConfig{ThemeMode: mode, ThemePalette: palette})
					th := ui.Current().Theme()
					for _, kind := range []string{"", "error", "warning", "success"} {
						tone := resolveToastTone(kind)
						bg, _, ink, _ := toastColors(th, tone)
						titleFg := th.Text
						if tone.tinted {
							titleFg = ink
						}
						if r := contrastRatio(titleFg, bg); r < 4.5 {
							t.Errorf("toast(%q) title contrast too low: %.2f (fg=%v bg=%v)", kind, r, titleFg, bg)
						}
						if r := contrastRatio(th.TextMuted, bg); r < 4.5 {
							t.Errorf("toast(%q) description contrast too low: %.2f (fg=%v bg=%v)", kind, r, th.TextMuted, bg)
						}
					}
				}, 400, 200)
				tt.Frame()
				tt.Close()
			})
		}
	}
}

func TestMountToastsLayoutAndInteractions(t *testing.T) {
	for _, width := range []float32{1080, 360} {
		t.Run(map[float32]string{1080: "desktop", 360: "tray"}[width], func(t *testing.T) {
			var p *Page
			clicked := 0
			undone := 0
			tt := ui.NewTester(func() {
				ui.Effect(func() { ApplyTheme(model.AppConfig{ThemeMode: "light", ThemePalette: "blue"}) })
				lang := ui.NewSignal("zh-CN")
				MountToasts(lang.Get)
				p = NewPage(nil, nil, "zh-CN", false, nil)
				ui.Button("page-btn").OnClick(func() { clicked++ })
			}, width, 500)
			defer tt.Close()
			tt.Frame()

			p.Error(errors.New("批量导入失败，凭据均无法兑换，请检查后重试"))
			tt.Advance(250 * time.Millisecond)

			box, ok := tt.Find(p.T("commonError"))
			if !ok || box.W < 40 || box.H < 12 {
				t.Fatalf("error toast not rendered: ok=%v box=%+v", ok, box)
			}
			if box.X < 0 || box.X+box.W > width+1 || box.Y < 320 || box.Y+box.H > 500 {
				t.Fatalf("error toast out of expected bottom bounds (w=%.0f): %+v", width, box)
			}
			if math.Abs(float64(box.X+box.W/2-width/2)) > float64(width)*0.25 {
				t.Fatalf("error toast not centered horizontally (w=%.0f): %+v", width, box)
			}

			// 浮层显示时不得拦截下层普通按钮点击。
			if err := tt.Click("page-btn"); err != nil || clicked != 1 {
				t.Fatalf("toast layer blocked background button click: err=%v clicked=%d", err, clicked)
			}

			// 点击关闭按钮立即关闭。
			if err := tt.Click(p.T("commonClose")); err != nil {
				t.Fatalf("close toast failed: %v", err)
			}
			tt.Advance(200 * time.Millisecond)
			if tt.HasText(p.T("commonError")) {
				t.Fatal("error toast did not close on CloseButton click")
			}

			// 带 Action 按钮的 Toast 点击后触发回调并关闭。
			p.window.AddToast(ui.Toast{
				ID:       "undo-demo",
				Title:    "已删除备注",
				Action:   "撤销",
				OnAction: func() { undone++ },
			})
			tt.Advance(250 * time.Millisecond)
			if err := tt.Click("撤销"); err != nil || undone != 1 {
				t.Fatalf("toast action click failed: err=%v undone=%d", err, undone)
			}
			tt.Advance(200 * time.Millisecond)
			if tt.HasText("已删除备注") {
				t.Fatal("action toast did not close after action")
			}
			if u := tt.Untracked(); len(u) != 0 {
				t.Fatalf("untracked reactive reads: %v", u)
			}
		})
	}
}
