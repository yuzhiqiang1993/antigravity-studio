package composer

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func sidebarLines(a, b int) {
	ui.Column().Style(s.Gap(6), s.Padding(4, 2, 0, 2), s.Opacity(.4)).Children(func() {
		ui.Box().Style(s.Width(a), s.Height(8), s.Radius(4), s.Background(s.Palette.Border.Alpha(.6)))
		ui.Box().Style(s.Width(b), s.Height(8), s.Radius(4), s.Background(s.Palette.Border.Alpha(.45)))
	})
}

func (c *controller) sidebarFoot() {
	ui.Row().Style(demoLine, s.TextColor(s.Palette.TextMuted), s.Padding(0, 4)).Children(func() {
		kit.Icon("settings", 11)
		ui.Text(c.T("composerHudPoolSettingsMock"))
	})
}

func (c *controller) demoFamily(v model.ComposerHUDSidebarConfig, claude bool) {
	name, five, week, members, dot := "Gemini", "211%", "377%", "3/9", s.LightDark(s.Hex("#4338ca"), s.Hex("#818cf8"))
	if claude {
		name, five, week, members, dot = "Claude", "86%", "159%", "2/4", s.LightDark(s.Hex("#c2410c"), s.Hex("#fb923c"))
	}
	if !v.Expanded {
		name = c.T("composerHudPoolName", "name", name)
	}
	ui.Row().Style(demoLine, s.Gap(3), s.Grow(1), s.GapY(2), s.Wrap(v.Expanded), s.MinWidth(0)).Children(func() {
		ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(dot))
		ui.Text(name).Style(s.FontWeight(s.Semibold), s.SingleLine(true)).Tooltip(name)
		if v.Expanded {
			kit.Spacer()
		}
		if v.PoolWindow != model.QuotaWindowWeekly {
			metric("5h", five, s.Palette.Danger)
		}
		if v.PoolWindow != model.QuotaWindowFiveHour {
			metric(c.T("composerHudPoolWeek"), week, warning)
		}
		if v.ShowPoolMembers {
			separator()
			ui.Text(members).Style(demoMuted, s.FontSize(10))
		}
	})
}

// 与旧版的演示数值保持一致。真实宿主快照在放大的用量预览和设置卡片的提示中展示。
func (c *controller) demoQuota(v model.ComposerHUDSidebarConfig, click func()) ui.Element {
	panel := ui.Column().Style(outline, s.Width(s.Fill), s.Radius(12), s.Padding(8, 10), s.Gap(6), s.Background(surface), s.BorderColor(s.Palette.Border.Alpha(.75)), micro, feedback)
	if click == nil && !v.Expanded {
		panel.Style(s.Padding(8, 4))
	}
	var trigger ui.Element
	panel.Children(func() {
		c.quotaContent(v)
		if click != nil {
			// 整张示意卡只提供展开或收起，内部账号、数字和齿轮均为展示内容。
			trigger = ui.ButtonBase().Label(c.T("composerHudPoolSidebarShort")+" · "+c.expandText(!v.Expanded)).Expanded(v.Expanded).Disabled(c.saving).
				Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Bottom(0), s.Radius(12), s.BorderWidth(1), s.BorderColor(s.Transparent), s.Cursor(s.CursorPointer),
					s.Hover(s.BorderColor(s.Palette.Accent.Alpha(.60))), s.Pressed(s.Background(s.Palette.Accent.Alpha(.05))), focusRing, feedback).OnClick(click)
		}
	})
	if click != nil {
		return trigger
	}
	return panel
}

func (c *controller) quotaContent(v model.ComposerHUDSidebarConfig) {
	ui.Row().Style(s.Align(s.Center), s.Gap(3)).Children(func() {
		if v.ShowPoolQuota && !v.Expanded {
			c.demoFamily(v, v.PoolFamily == "claude")
		} else {
			if v.ShowPoolQuota {
				ui.Text(c.T("composerHudPoolItemPoolQuota")).Style(s.FontWeight(s.Semibold))
				ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(success))
				ui.Text(c.T("composerHudPoolStatusActive")).Style(demoMuted)
			} else {
				ui.Text(c.T("composerHudPoolItemHostAccount")).Style(s.FontWeight(s.Semibold))
			}
			kit.Spacer()
		}
		if v.Expanded {
			kit.Icon("chevron-down", 12)
		} else {
			kit.Icon("chevron-up", 12)
		}
		kit.Icon("sliders-horizontal", 11)
	})
	if !v.Expanded {
		return
	}
	if v.ShowPoolQuota {
		c.demoFamily(v, v.PoolFamily == "claude")
		if v.PoolFamily == "both" {
			c.demoFamily(v, true)
		}
		if v.ShowHostAccount || v.ShowAccountQuota {
			rule()
		}
	}
	if v.ShowHostAccount {
		ui.Row().Style(demoLine, s.Justify(s.SpaceBetween)).Children(func() {
			ui.Text(c.T("composerHudPoolHostTag")).Style(demoMuted)
			ui.Text(c.Mask("host@gmail.com"))
		})
	}
	if v.ShowAccountQuota {
		ui.Row().Style(demoLine).Children(func() {
			ui.Text(c.T("composerHudPoolSingleQuotaTag")).Style(demoMuted)
			kit.Spacer()
			metric("5h", "68%", success)
			metric(c.T("composerHudPoolWeek"), "73%", success)
		})
	}
}
