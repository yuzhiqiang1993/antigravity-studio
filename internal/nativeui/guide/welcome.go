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
	pad, inset := float32(24), float32(18)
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
		ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.MaxWidth(s.Fill), s.TextColor(surfaceText(c)), s.When(beside, s.Width(580), s.Background(c.Surface), s.Radius(16), s.Padding(20, 0, 0))).Children(func() {
			if beside {
				ui.Text(g.T("welcomeGuideTag")).Style(s.TextColor(s.Palette.TextMuted), s.Margin(0, pad, 14))
			}
			ui.Column().Style(s.Gap(14), s.Padding(0, pad, 14)).Children(func() {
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
		})
		if beside && snapshot != nil {
			ui.Column().Style(s.Grow(1), s.MinWidth(360), s.Gap(12)).Children(details)
		}
	})
}

func (g *guide) alert(c kit.Scheme) {
	fg, bg := s.Palette.Danger, c.Lowest.Mix(s.Hex("#fdecec"), .88)
	if ui.Current().Theme().Dark {
		bg = c.Card.Mix(s.Hex("#3b1215"), .82)
	}
	ui.Row().Style(s.Gap(8), s.Align(s.Start), s.Padding(10, 12), s.Background(bg), s.Radius(10),
		s.BorderWidth(1), s.BorderColor(fg.Alpha(.28)), s.TextColor(fg)).Children(func() {
		kit.Icon("circle-alert", 14).Style(s.Margin(2, 0, 0))
		ui.Text(g.failure).Role(ui.RoleAlert).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12), s.LineHeight(1.5), s.BreakAll(true)).Selectable()
		g.recheckButton("commonRetry")
	})
}

func (g *guide) recheckButton(key string) {
	label := g.T(key)
	button := action(mutedLinkButton(), g.recheck).Label(label).Disabled(g.busy)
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
	bg := c.Container.Alpha(.34)
	if ui.Current().Theme().Dark {
		bg = c.Container.Alpha(.22)
	}
	ui.Row().Style(wrap, s.Align(s.Center), s.Gap(12), s.Padding(10, 14), s.Radius(12), s.BorderWidth(1),
		s.BorderColor(c.Primary.Alpha(.24)), s.Background(bg)).Children(func() {
		if hint == "welcomeCliProtected" {
			ui.Text(g.protectedNotice(info)).Style(s.Grow(1), s.MinWidth(96), s.TextColor(c.VariantText),
				s.FontSize(12), s.LineHeight(1.5), s.BreakAll(true)).Selectable()
			g.recheckButton("welcomeRecheck")
			return
		}
		ui.Text(g.T(hint)).Style(s.Grow(1), s.MinWidth(100), s.FontSize(12.5), s.LineHeight(1.45))
		label := g.T(key)
		setup := func() {
			request := op
			request.skills = selected()
			g.request(request, label, g.T(hint)+"\n"+g.T("welcomeSafeNote"))
		}
		loading := func() bool { return g.Busy(writeKey) && (g.pending.cli || g.pending.enable != nil) }
		button := action(tonalButton(c), setup).Label(label).Disabled(g.busy)
		button.Children(func() {
			ui.Show(loading, func() { spinner(14) }, func() { kit.Icon("sparkles", 13).Style(iconMotion(button)) })
			ui.Text(label).Style(s.NoWrap(true))
		})
	})
}

func (g *guide) statusToggle(beside, ready bool, c kit.Scheme) ui.Element {
	if beside {
		return ui.Row()
	}
	label := "CLI / MCP · " + g.T("modelsContextSkills")
	pill := s.Dynamic(func() s.Attr {
		bg, hover, border := c.Variant.Alpha(.48), c.High, s.Palette.Border.Alpha(.45)
		if ready {
			tone := s.Hex("#16a34a")
			alpha, hoverAlpha, borderAlpha := float32(.08), float32(.14), float32(.22)
			if ui.Current().Theme().Dark {
				tone = s.Hex("#10b981")
				alpha, hoverAlpha, borderAlpha = .13, .20, .26
			}
			bg, hover, border = tone.Alpha(alpha), tone.Alpha(hoverAlpha), tone.Alpha(borderAlpha)
		}
		return s.Of(s.Height(28), s.Padding(0, 9), s.Radius(8), s.Align(s.Center),
			s.BorderWidth(1), s.BorderColor(border), s.Background(bg), s.Hover(s.Background(hover)))
	})
	return ui.ButtonBase().Label(label).Tooltip(label).Expanded(g.advanced).
		OnClick(func() { g.advanced.Set(!g.advanced.Peek()) }).Style(pill, s.Cursor(s.CursorPointer),
		s.Pressed(s.Scale(.98)), s.When(moving, buttonMotion))
}

func (g *guide) status(info model.LocalControlInfo, selected func() []model.LocalControlSkillTarget, beside bool, c kit.Scheme) {
	ready := info.Enabled && info.Running && info.CLIStatus == "current"
	readyCheck := s.LightDark(s.Hex("#15803d"), s.Hex("#34d399"))
	ui.Row().Style(wrap, s.Align(s.Center), s.GapX(10), s.GapY(6), s.Padding(0, 2), s.FontSize(12), s.TextColor(s.Palette.TextMuted)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Wrap(true), s.Gap(6), s.MinWidth(0), s.MaxWidth(s.Fill)).Children(func() {
			if info.CLIStatus == "" {
				ui.Show(g.checking, func() { ui.Text(g.T("hostStatusChecking")).Role(ui.RoleStatus) }, func() { ui.Text(g.T("welcomeSafeNote")) })
				return
			}
			g.statusToggle(beside, ready, c).Style(s.Gap(6), s.MinWidth(0), s.MaxWidth(s.Fill)).Children(func() {
				if ready {
					kit.Icon("check", 13).Style(s.TextColor(readyCheck))
					ui.Text(g.T("welcomeReadyStatus")).Role(ui.RoleStatus).Style(s.TextColor(surfaceText(c)), s.FontWeight(s.Medium), s.MinWidth(0))
				} else {
					ui.Text(g.T("welcomeSafeNote")).Style(s.TextColor(s.Palette.TextMuted), s.MinWidth(0))
				}
				if !beside {
					kit.Icon("chevron-down", 12).Style(s.TextColor(s.Palette.TextMuted), s.When(moving, buttonMotion), s.When(g.advanced, s.Rotate(180)))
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
		ui.Row().Style(s.Align(s.Center), s.Wrap(true), s.Gap(2), s.MaxWidth(s.Fill)).Children(func() {
			if info.MCPConfigJSON != "" {
				label := g.T("welcomeAiCopyMcp")
				button := action(mutedLinkButton(), func() {
					g.copyLocal(info.MCPConfigJSON, "welcomeAiCopyMcp", "welcomeAiMcpCopied", !info.CLIInPath)
				}).Label(label)
				button.Children(func() {
					kit.Icon("copy", 12).Style(iconMotion(button))
					ui.Text(label)
				})
			}
			guideURL := "https://" + strings.ToLower(model.UpdateGithubOwner) + ".github.io/" + model.UpdateGithubRepo + "/"
			label := g.T("welcomeDocsOpen")
			button := action(mutedLinkButton(), g.link(guideURL)).Label(label)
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
	action(accentChipButton(), click).Label(label).Disabled(func() bool { return g.busy() || len(selected()) == 0 }).Children(func() {
		ui.Show(loading, func() { spinner(12) })
		ui.Text(label)
	})
}

func (g *guide) footer() {
	starIcon := s.LightDark(s.Hex("#d97706"), s.Hex("#fbbf24"))
	starHover := s.LightDark(s.Hex("#fef3c7").Alpha(.72), s.Hex("#f59e0b").Alpha(.14))
	bg := s.Background(func() s.Color {
		c := kit.Colors()
		if ui.Current().Theme().Dark {
			return c.Background.Alpha(.28)
		}
		return c.Low.Mix(c.Surface, .42)
	})
	ui.Row().Style(kit.DialogActions, bg, s.Padding(12, 24, 14), s.Justify(s.SpaceBetween)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(160), s.MaxWidth(s.Fill), s.Gap(2)).Children(func() {
			ui.Text(g.T("welcomeStarDesc")).Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(s.Palette.Text))
			ui.Text(g.T("welcomeFooterHint")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted.Alpha(.85)))
		})
		ui.Row().Style(s.Wrap(true), s.Align(s.Center), s.Gap(8), s.MaxWidth(s.Fill), s.MarginLeft(s.AutoMargin), s.Justify(s.End)).Children(func() {
			starBtn := action(s.Of(s.Height(32), s.Padding(0, 11), s.Radius(8), s.FontSize(12.5), s.FontWeight(s.Medium),
				s.TextColor(s.Palette.Text), s.Hover(s.Background(starHover), s.TextColor(s.Palette.Text))), g.link(model.UpdateRepositoryURL)).Label(g.T("welcomeStarBtn"))
			starBtn.Children(func() {
				kit.Icon("star", 13).Style(s.TextColor(starIcon), iconMotion(starBtn))
				ui.Text(g.T("welcomeStarBtn")).Style(s.NoWrap(true))
			})
			kit.DialogOutlineButton(g.T("welcomeStartBtn"), "", g.start).Style(s.Height(32), s.Radius(8), s.FontSize(12.5), s.Padding(0, 14)).
				Tooltip(ui.ShortcutText(0, ui.KeyEscape)).Disabled(func() bool { return g.Busy(writeKey) })
		})
	})
}
