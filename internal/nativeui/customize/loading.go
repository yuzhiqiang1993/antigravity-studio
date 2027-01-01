package customize

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
)

func refreshBar() {
	ui.Box().Style(s.Width(s.Fill), s.Height(2), s.Radius(1), s.Overflow(s.Clip), s.Background(s.Palette.Accent.Alpha(.14)), s.Enter(s.Opacity(0)), s.Exit(s.Opacity(0)), ui.Animate(&ui.Transition{Opacity: true, Animation: ui.Animation{Duration: 200 * time.Millisecond}})).Children(func() {
		loop := kit.VisibilityLoop(1100*time.Millisecond, standard)
		ui.Box().Style(s.Width(s.Percent(100.0/3)), s.Height(s.Fill), s.When(func() bool { return ui.Current().Preferences().ReduceMotion }, s.Width(s.Fill)), ui.LivePose(func() s.Transform {
			if ui.Current().Preferences().ReduceMotion {
				return s.Transform{}
			}
			return s.Transform{XPercent: 420*loop.Get() - 100}
		}), ui.GradientFill(ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{{Color: s.Transparent}, {At: .5, Color: s.Palette.Accent}, {At: 1, Color: s.Transparent}}}))
	})
}

func shimmer(loop *ui.Animated, w s.Length, h int) {
	ui.Box().AccessHidden(true).Style(s.Width(w), s.Height(h), s.Radius(6), s.Overflow(s.Clip), s.Background(func() s.Color { return kit.Colors().Card })).Children(func() {
		ui.Box().Style(layer, s.Dynamic(func() s.Attr {
			p := kit.Colors()
			return ui.GradientFill(ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{{Color: p.Card}, {At: .5, Color: p.Highest}, {At: 1, Color: p.Card}}})
		}), ui.LivePose(func() s.Transform { return s.Transform{XPercent: 100 - 200*loop.Get()} }))
	})
}

func skeletonGrid() {
	loop := kit.VisibilityLoop(1200*time.Millisecond, ui.Linear)
	ui.Box().Style(cardGrid).Children(func() {
		for range 6 {
			ui.Column().Style(cardStyle).Children(func() {
				shimmer(loop, s.Fill, 176)
				ui.Column().Style(s.Gap(10), s.Padding(10, 14)).Children(func() {
					shimmer(loop, s.Fill, 12)
					shimmer(loop, s.Percent(80), 12)
					ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
						shimmer(loop, 24, 24)
						shimmer(loop, 96, 14)
						kit.Spacer()
						shimmer(loop, 40, 24)
						shimmer(loop, 40, 24)
					})
					ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
						shimmer(loop, 64, 14)
						kit.Spacer()
						shimmer(loop, 72, 28)
						shimmer(loop, 56, 28)
					})
				})
			})
		}
	})
}

func (g *gallery) loadingPreview() {
	c := g.openingCard
	loop := kit.VisibilityLoop(1200*time.Millisecond, ui.Linear)
	back := func() { g.openSequence++; g.opening.Set(false) }
	ui.Shortcut(0, ui.KeyEscape, back)
	header := ui.Row().DragWindow().Style(headerStyle)
	size := header.Size()
	narrow := func() bool { return size.Get().Width < 896 }
	header.Children(func() {
		outline("arrow-left", g.T("themeWorkbenchBack"), back).Style(s.Height(32))
		ui.Text(g.Mask(c.title())).Style(kit.HeadingStyle, s.Grow(1), s.Basis(0), s.MinWidth(0), s.SingleLine(true)).TooltipTruncated()
		ui.Show(func() bool { return !narrow() }, func() {
			if !g.Private {
				ui.Text(c.PackID).Style(kit.MutedStyle, s.MaxWidth(240), s.SingleLine(true)).TooltipTruncated()
			}
			shimmer(loop, 80, 32)
			shimmer(loop, 96, 32)
		})
	})
	refreshBar()
	ui.Row().Style(s.Grow(1), s.MinHeight(0), s.Align(s.Stretch)).Children(func() {
		ui.Column().Style(s.Grow(1), s.Width(0), s.Padding(20), s.Gap(12)).Children(func() {
			shimmer(loop, 208, 32)
			palette := coverPalette(c)
			ui.Box().Style(cardStyle, s.Background(palette.bg), s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				paletteCover(palette)
				if job := g.covers[c.coverKey()]; job != nil {
					ui.Image(job.pic).Fit(ui.Cover).Style(layer, s.Opacity(.45), s.Blur(8))
				}
				ui.Column().Style(s.Gap(6), s.Padding(16, 22), s.Align(s.Center), s.Radius(16), s.Background(s.Palette.Surface.Alpha(.95))).Children(func() {
					kit.Spinner()
					kit.Heading(g.T("themeWorkbenchLoadingPreview"))
					kit.Muted(g.T("themeWorkbenchLoadingDesc"))
				})
			})
			shimmer(loop, s.Fill, 32)
		})
		ui.Column().Hidden(narrow).Style(s.Width(356), s.Padding(14), s.Gap(12), s.Background(s.Palette.Surface)).Children(func() {
			shimmer(loop, s.Fill, 32)
			for range 6 {
				shimmer(loop, s.Fill, 56)
			}
		})
	})
}
