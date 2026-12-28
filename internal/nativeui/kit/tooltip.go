package kit

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	tooltipEnterEase  = ui.CubicBezier(.22, 1, .36, 1)
	tooltipExitEase   = ui.CubicBezier(.4, 0, .2, 1)
	tooltipTransition = &ui.Transition{
		Animation:    ui.Animation{Duration: 150 * time.Millisecond, Ease: tooltipEnterEase},
		ExitDuration: 100 * time.Millisecond,
		ExitEase:     tooltipExitEase,
		Flip:         true,
	}
	tooltipLightShadow = s.Shadow(
		s.BoxShadow{Y: 6, Blur: 18, Spread: -2, Color: s.RGBA(15, 23, 42, .14)},
		s.BoxShadow{Y: 1, Blur: 3, Color: s.RGBA(15, 23, 42, .08)},
	)
	tooltipDarkShadow = s.Shadow(
		s.BoxShadow{Y: 8, Blur: 22, Spread: -2, Color: s.RGBA(0, 0, 0, .45)},
	)
)

func tooltipSurfaceColors(th *ui.Theme) (bg, border s.Color, shadow s.Attr) {
	c := Colors()
	if th != nil && th.Dark {
		return c.Card.Mix(c.High, .42), th.Resolve(s.Palette.BorderStrong).Alpha(.72), tooltipDarkShadow
	}
	return c.Surface, th.Resolve(s.Palette.Border), tooltipLightShadow
}

// TooltipSurfaceStyle 返回与调度中枢一致的悬停卡片表面与进退场动效，
// 供 TooltipBase（如调度中枢/调用日志悬停卡片）直接挂载，内部通过响应式读取跟随主题切换。
func TooltipSurfaceStyle() s.Attr {
	return s.Dynamic(func() s.Attr {
		c := ui.Current()
		return tooltipSurfaceAttr(c.Theme(), c.Preferences().ReduceMotion)
	})
}

func tooltipSurfaceAttr(th *ui.Theme, reduceMotion bool) s.Attr {
	bg, border, shadow := tooltipSurfaceColors(th)
	motion := ui.Animate(tooltipTransition)
	if reduceMotion {
		motion = ui.Animate(nil)
	}
	return s.Of(
		s.Radius(10),
		s.Background(bg),
		s.TextColor(s.Palette.Text),
		s.BorderWidth(1),
		s.BorderColor(border),
		shadow,
		s.Enter(s.Opacity(0), s.Y(4), s.Scale(.96)),
		s.Exit(s.Opacity(0), s.Y(2), s.Scale(.98)),
		motion,
	)
}

// MountTooltips 为当前窗口挂载与调度中枢一致的 Tooltip 外观，并随主题与减少动态自动同步。
func MountTooltips() {
	c := ui.Current()
	ui.Effect(func() {
		th := c.Theme()
		reduce := c.Preferences().ReduceMotion
		c.SetTooltipStyle(s.Of(
			tooltipSurfaceAttr(th, reduce),
			s.MaxWidth(380),
			s.Padding(7, 11),
			s.FontSize(12),
			s.LineHeight(1.45),
		))
	})
}
