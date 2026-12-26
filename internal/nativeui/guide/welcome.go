package guide

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 品牌、弹窗标题与关闭按钮由主窗口提供，内容沿用 WelcomeGuideDialog 的顺序。
func (g *guide) content(snapshot *model.LocalControlInfo, compact, beside bool) {
	var info model.LocalControlInfo
	if snapshot != nil {
		info = *snapshot
	}
	pad, inset := float32(28), 20
	if compact {
		pad, inset = 20, 16
	}
	c := kit.Colors()
	picked, selected := g.selection(info)
	details := func() {
		g.connection(info)
		g.skills(info.SkillTargets, picked, selected)
	}
	ui.Row().Style(s.Gap(12), s.Align(s.Start)).Children(func() {
		ui.Column().Style(s.Width(580), s.MinWidth(0), s.MaxWidth(s.Fill), s.TextColor(surfaceText(c)), s.When(beside, s.Background(c.Surface), s.Radius(16), s.Padding(20, 0, 0))).Children(func() {
			ui.Text(g.T("welcomeGuideTag")).Style(s.FontSize(13), s.LineHeight(1.375), s.TextColor(c.VariantText),
				s.Margin(0, pad+38, 14, 76), s.When(beside, s.Margin(0, pad, 14, pad)))
			ui.Column().Style(s.Gap(14), s.Padding(4, pad, 20)).Children(func() {
				ui.Dynamic(func() {
					if g.failure.Get() != "" {
						g.alert(c)
					}
				})
				if snapshot != nil {
					g.notice(info, selected, c)
				}
				g.prompts(info, inset)
				g.status(info, selected, beside, c)
				if !beside && snapshot != nil {
					ui.Show(g.advanced, func() {
						ui.Column().Style(s.Gap(14), disclosure).Children(func() { ui.Dynamic(details) })
					})
				}
			})
			g.footer(pad, c)
		})
		if beside && snapshot != nil {
			ui.Column().Style(s.Grow(1), s.MinWidth(360), s.Gap(12)).Children(details)
		}
	})
}

func (g *guide) alert(c kit.Scheme) {
	fg, bg := s.Hex("#7f1d1d"), c.Lowest.Mix(s.Hex("#fdecec"), .88)
	if ui.Current().Theme().Dark {
		fg, bg = s.Hex("#fecaca"), c.Card.Mix(s.Hex("#3b1215"), .82)
	}
	ui.Row().Style(s.Gap(8), s.Align(s.Start), s.Padding(8, 10), s.Background(bg), s.Radius(12),
		s.BorderWidth(1), s.BorderColor(fg.Alpha(.28)), s.TextColor(fg)).Children(func() {
		kit.Icon("circle-alert", 14).Style(s.Margin(2, 0, 0))
		ui.Text(g.failure).Role(ui.RoleAlert).Style(s.Grow(1), s.MinWidth(0), s.FontSize(11), s.LineHeight(1.625), s.BreakAll(true)).Selectable()
		g.recheckButton("commonRetry")
	})
}

func (g *guide) recheckButton(key string) {
	label := g.T(key)
	button := action(textButton(), g.recheck).Label(label).Disabled(g.busy)
	button.Children(func() {
		ui.Show(g.checking, func() { spinner(12) }, func() { kit.Icon("refresh-cw", 12).Style(iconMotion(button)) })
		ui.Text(label).Style(s.NoWrap(true))
	})
}

func (g *guide) notice(info model.LocalControlInfo, selected func() []model.LocalControlSkillTarget, c kit.Scheme) {
	op, hint, key := coreSetup(info)
	if key == "" && hint != "welcomeCliProtected" {
		return
	}
	ui.Row().Style(wrap, s.Gap(12), s.Padding(12, 16), s.Radius(16), s.BorderWidth(1),
		s.BorderColor(c.Border.Alpha(.60)), s.Background(c.Low)).Children(func() {
		if hint == "welcomeCliProtected" {
			ui.Text(g.protectedNotice(info)).Style(s.Grow(1), s.MinWidth(96), s.TextColor(c.VariantText),
				s.FontSize(12), s.LineHeight(1.625), s.BreakAll(true)).Selectable()
			g.recheckButton("welcomeRecheck")
			return
		}
		ui.Text(g.T(hint)).Style(s.Grow(1), s.MinWidth(100), s.LineHeight(1.375))
		label := g.T(key)
		setup := func() {
			request := op
			request.skills = selected()
			g.request(request, label, g.T(hint)+"\n"+g.T("welcomeSafeNote"))
		}
		loading := func() bool { return g.Busy(writeKey) && (g.pending.cli || g.pending.enable != nil) }
		button := action(tonalButton(c, false), setup).Label(label).Disabled(g.busy)
		button.Children(func() {
			ui.Show(loading, func() { spinner(16) }, func() { kit.Icon("sparkles", 13).Style(iconMotion(button)) })
			ui.Text(label).Style(s.NoWrap(true))
		})
	})
}

func (g *guide) statusToggle(beside bool, c kit.Scheme) ui.Element {
	if beside {
		return ui.Row()
	}
	label := "CLI / MCP · " + g.T("modelsContextSkills")
	return ui.ButtonBase().Label(label).Tooltip(label).Expanded(g.advanced).
		OnClick(func() { g.advanced.Set(!g.advanced.Peek()) }).Style(s.Radius(6), s.Cursor(s.CursorPointer),
		s.Hover(s.Background(c.High)), s.Pressed(s.Scale(.98)), s.When(moving, buttonMotion))
}

func (g *guide) status(info model.LocalControlInfo, selected func() []model.LocalControlSkillTarget, beside bool, c kit.Scheme) {
	ready := info.Enabled && info.Running && info.CLIStatus == "current"
	ui.Row().Style(wrap, s.GapX(12), s.GapY(6), s.Padding(0, 4), s.FontSize(12), s.TextColor(c.VariantText)).Children(func() {
		ui.Row().Style(s.Wrap(true), s.Gap(8), s.MinWidth(0), s.MaxWidth(s.Fill)).Children(func() {
			if info.CLIStatus == "" {
				ui.Show(g.checking, func() { ui.Text(g.T("hostStatusChecking")).Role(ui.RoleStatus) }, func() { ui.Text(g.T("welcomeSafeNote")) })
				return
			}
			g.statusToggle(beside, c).Style(s.Gap(6), s.MinWidth(0), s.MaxWidth(s.Fill)).Children(func() {
				if ready {
					kit.Icon("check", 14).Style(s.TextColor(kit.TitleColor()))
					ui.Text(g.T("welcomeReadyStatus")).Role(ui.RoleStatus).Style(s.TextColor(surfaceText(c)), s.FontWeight(s.Medium), s.MinWidth(0))
				} else {
					ui.Text(g.T("welcomeSafeNote")).Style(s.MinWidth(0))
				}
				if !beside {
					kit.Icon("chevron-down", 12).Style(s.When(moving, buttonMotion), s.When(g.advanced, s.Rotate(180)))
				}
			})
			if ready {
				ui.Dynamic(func() {
					if len(selected()) != 0 {
						g.syncButton(selected)
					}
				})
			}
		})
		ui.Row().Style(s.Wrap(true), s.Gap(4), s.MaxWidth(s.Fill)).Children(func() {
			if info.MCPConfigJSON != "" {
				label := g.T("welcomeAiCopyMcp")
				button := action(textButton(), func() {
					g.copyLocal(info.MCPConfigJSON, "welcomeAiCopyMcp", "welcomeAiMcpCopied", !info.CLIInPath)
				}).Label(label)
				button.Children(func() {
					kit.Icon("copy", 12).Style(iconMotion(button))
					ui.Text(label)
				})
			}
			guideURL := "https://" + strings.ToLower(model.UpdateGithubOwner) + ".github.io/" + model.UpdateGithubRepo + "/"
			label := g.T("welcomeDocsOpen")
			button := action(textButton(), g.link(guideURL)).Label(label)
			button.Children(func() {
				kit.Icon("external-link", 12).Style(iconMotion(button))
				ui.Text(label)
			})
		})
	})
}

func (g *guide) syncButton(selected func() []model.LocalControlSkillTarget) {
	label := func() string { return g.T(skillsLabel(selected())) }
	loading := func() bool {
		return g.Busy(writeKey) && !g.pending.cli && g.pending.enable == nil && len(g.pending.skills) > 0
	}
	click := func() { g.request(change{skills: selected()}, label(), "") }
	action(textButton(), click).Label(label).Disabled(func() bool { return g.busy() || len(selected()) == 0 }).Children(func() {
		ui.Show(loading, func() { spinner(12) })
		ui.Text(label)
	})
}

func (g *guide) footer(pad float32, c kit.Scheme) {
	ui.Row().Style(wrap, s.Gap(12), s.Padding(12, pad), s.BorderWidth(1, 0, 0, 0), s.BorderColor(c.Border.Alpha(.5))).Children(func() {
		ui.Row().Style(s.GapX(8), s.GapY(2), s.Wrap(true), s.MinWidth(0), s.MaxWidth(s.Fill), s.TextColor(c.VariantText)).Children(func() {
			ui.Row().Style(s.Gap(6)).Children(func() {
				kit.Icon("star", 14).Style(s.TextColor(c.Primary))
				ui.Text(g.T("welcomeStarDesc")).Style(s.TextColor(surfaceText(c)), s.MinWidth(0))
			})
			ui.Text("·").Style(s.Opacity(.4))
			ui.Text(g.T("welcomeFooterHint")).Style(s.FontSize(12.5), s.MinWidth(0))
		})
		ui.Row().Style(s.Wrap(true), s.Gap(10), s.MaxWidth(s.Fill)).Children(func() {
			star := g.T("welcomeStarBtn")
			button := action(tonalButton(c, true), g.link(model.UpdateRepositoryURL)).Label(star)
			button.Children(func() {
				kit.Icon("star", 13).Style(iconMotion(button))
				ui.Text(star).Style(s.NoWrap(true))
			})
			start := g.T("welcomeStartBtn")
			action(neutralButton(c), g.start).Label(start).Tooltip(ui.ShortcutText(0, ui.KeyEscape)).
				Disabled(func() bool { return g.Busy(writeKey) }).Children(func() { ui.Text(start).Style(s.NoWrap(true)) })
		})
	})
}
