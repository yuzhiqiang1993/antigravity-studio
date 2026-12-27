package composer

import (
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

func visible(side model.ComposerHUDSidebarConfig) bool {
	return side.Enabled && (side.ShowPoolQuota || side.ShowAccountQuota || side.ShowHostAccount)
}

func applySidebar(cfg *model.ComposerHUDConfig, side model.ComposerHUDSidebarConfig) {
	cfg.HidePoolQuota = !visible(side)
	if cfg.HidePoolQuota {
		// 下次打开仍可恢复上次可见的配置。
		return
	}
	if side == model.DefaultComposerHUDSidebarConfig() {
		cfg.PoolSidebar = nil
	} else {
		cfg.PoolSidebar = &side
	}
}

func (c *controller) poolRow() {
	enabled := func() bool { cfg := c.config(); return !cfg.HidePoolQuota && visible(cfg.EffectivePoolSidebar()) }
	c.prefRow("composerHudPoolTitle", enabled, func() { kit.Icon("layers", 14) }, func() {
		ui.Text(c.T("composerHudPoolTitle")).Style(labelStyle)
		ui.Text(func() string {
			if !enabled() {
				return c.T("composerHudPoolHidden")
			}
			return c.T("composerHudPoolDesc")
		}).Style(hintStyle)
	}, func() {
		ui.Dynamic(func() {
			side := c.config().EffectivePoolSidebar()
			if !enabled() {
				tooltip(c.settingsChip("composerHudPoolCustomize", "", "pool", false, false), func() string { return c.T("composerHudPoolTurnOnFirstHint") })
				return
			}
			family := c.familyText(side.PoolFamily)
			if !side.ShowPoolQuota {
				family = c.T("composerHudPoolItemHostAccount")
			}
			c.settingsChip("composerHudPoolCustomize", c.expandText(side.Expanded)+" · "+family, "pool", true, true).Tooltip(c.poolSummary(side))
		})
		c.toggle("composerHudPoolTitle", enabled, func(v *model.ComposerHUDConfig, on bool) {
			v.HidePoolQuota = !on
			if on && !visible(v.EffectivePoolSidebar()) {
				restored := v.EffectivePoolSidebar()
				restored.Enabled = true
				if !visible(restored) {
					restored = model.DefaultComposerHUDSidebarConfig()
				}
				applySidebar(v, restored)
			}
		})
	})
}

func (c *controller) expandText(expanded bool) string {
	if expanded {
		return c.T("composerHudPoolCardExpand")
	}
	return c.T("composerHudPoolCardCollapse")
}

func (c *controller) familyText(id string) string {
	switch id {
	case "both":
		return c.T("composerHudPoolBothFamilies")
	case "gemini":
		return "Gemini"
	case "claude":
		return "Claude"
	default:
		return c.T("composerHudPoolFollow")
	}
}

func (c *controller) windowText(id string) string {
	switch id {
	case model.QuotaWindowFiveHour:
		return "5h"
	case model.QuotaWindowWeekly:
		return c.T("composerHudPoolWeek")
	default:
		return c.T("composerHudPoolBoth")
	}
}

func (c *controller) poolSummary(v model.ComposerHUDSidebarConfig) string {
	if v.ShowPoolQuota {
		return c.familyText(v.PoolFamily) + " · " + c.windowText(v.PoolWindow)
	}
	if v.ShowHostAccount {
		return c.T("composerHudPoolItemHostAccount")
	}
	return c.T("composerHudPoolItemAccountQuota")
}

func (c *controller) poolDialog(panel ui.Element, cfg model.ComposerHUDConfig) {
	panel.Style(s.Width(510), kit.DialogMaxHeight(.86), s.Gap(14))
	c.dialogTitle(panel, c.T("composerHudPoolDialogTitle"), c.T("composerHudPoolDialogSubtitle"))
	saved := cfg.EffectivePoolSidebar()
	draft := ui.NewSignal(saved)
	data := ui.NewSignal[*sidebarData](nil)
	c.loadSidebar(data)
	reset := func() { draft.Set(model.DefaultComposerHUDSidebarConfig()) }
	update := func(change func(*model.ComposerHUDSidebarConfig)) {
		v := draft.Peek()
		v.Enabled = true
		change(&v)
		draft.Set(v)
	}
	short := func() bool { return ui.Current().Size().Get().Height < 600 }
	preview := func() {
		ui.Dynamic(func() {
			v := draft.Get()
			ui.Column().Style(s.Padding(14, 16), s.Background(low), s.Radius(16), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				ui.Column().Style(card, s.Width(s.Fill), s.MaxWidth(292), s.Padding(10, 10, 8, 10), s.Radius(12), s.Gap(8)).Children(func() {
					sidebarLines(80, 144)
					if visible(v) {
						c.demoQuota(v, func() { update(func(row *model.ComposerHUDSidebarConfig) { row.Expanded = !row.Expanded }) }).Tooltip(func() string {
							if snapshot := data.Get(); snapshot != nil {
								return strings.Join(c.poolLines(v, snapshot), "\n")
							}
							return c.expandText(!v.Expanded)
						})
					} else {
						ui.ButtonBase().Label(c.T("composerHudOptimizeResetBtn")).Style(outlined, s.BorderStyle(s.Dashed), s.Height(40)).Disabled(c.saving).OnClick(reset).Children(func() { kit.Icon("rotate-ccw", 12); ui.Text(c.T("composerHudOptimizeResetBtn")) })
					}
					c.sidebarFoot()
				})
			})
		})
		rule()
	}
	ui.Show(func() bool { return !short() }, preview)
	ui.ScrollView().Scrollbars(false).Style(s.MinHeight(0), s.Gap(10), s.Padding(0, 2, 2, 0)).Children(func() {
		ui.Show(short, preview)
		c.poolControls(draft, update)
	})
	c.editorActions(c.T("composerHudOptimizeResetBtn"), reset, func() bool { return draft.Get() == saved }, func() string {
		if !visible(draft.Get()) {
			return c.T("composerHudPoolSaveAndHideBtn")
		}
		return c.T("composerHudOptimizeSaveBtn")
	}, func() {
		next := draft.Peek()
		apply := func() { c.save(func(v *model.ComposerHUDConfig) { applySidebar(v, next) }, c.dismiss) }
		if !visible(next) {
			c.Confirm(c.T("composerHudPoolSaveAndHideBtn"), c.T("composerHudPoolEmptySaveHint"), apply)
		} else {
			apply()
		}
	})
}

func (c *controller) poolControls(draft *ui.Signal[model.ComposerHUDSidebarConfig], update func(func(*model.ComposerHUDSidebarConfig))) {
	c.poolChoices("composerHudPoolDefaultStateLabel", c.T("composerHudPoolSidebarDesc"), []string{c.expandText(false), c.expandText(true)}, func() int {
		if draft.Get().Expanded {
			return 1
		}
		return 0
	}, func(i int) { update(func(row *model.ComposerHUDSidebarConfig) { row.Expanded = i == 1 }) })
	rule()
	ui.Text(c.T("composerHudPoolSidebarItemsLabel")).Style(s.FontSize(12), s.FontWeight(s.Medium))
	ui.Box().Style(s.Columns(s.Repeat(3, s.Fr(1))), s.Gap(8)).Children(func() {
		for i, key := range []string{"composerHudPoolItemPoolQuota", "composerHudPoolItemHostAccount", "composerHudPoolItemAccountQuota"} {
			field := func(v *model.ComposerHUDSidebarConfig) *bool {
				return []*bool{&v.ShowPoolQuota, &v.ShowHostAccount, &v.ShowAccountQuota}[i]
			}
			on := ui.NewSignal(false)
			ui.Watch(func() bool { v := draft.Get(); return *field(&v) }, func(now, _ bool) { on.Set(now) })
			ui.CheckboxBase(on).Label(c.T(key)).Tooltip(c.T(key)).Disabled(c.saving).Style(outlined, s.Justify(s.Center), s.Height(32), s.FontSize(12), s.Padding(0, 8), s.Gap(6), s.FontWeight(s.Medium), s.TextColor(secondary),
				s.Dynamic(func() s.Attr {
					if on.Get() {
						return activeStyle()
					}
					return s.Background(s.Transparent)
				})).OnChange(func() { update(func(v *model.ComposerHUDSidebarConfig) { *field(v) = on.Peek() }) }).Children(func() {
				ui.Box().Style(outline, s.NoShrink(true), s.Width(14), s.Height(14), s.Radius(4), s.Align(s.Center), s.Justify(s.Center), feedback, s.Dynamic(func() s.Attr {
					if on.Get() {
						return s.Of(s.Background(primary()), s.BorderColor(primary()))
					}
					return s.Background(s.Transparent)
				})).Children(func() {
					kit.Icon("check", 10).Style(s.TextColor(white), s.When(func() bool { return !on.Get() }, s.Opacity(0)), feedback)
				})
				ui.Text(c.T(key)).Style(s.SingleLine(true))
			})
		}
	})
	ui.Show(func() bool { return draft.Get().ShowPoolQuota }, func() {
		rule()
		families := []string{"both", "", "gemini", "claude"}
		windows := []string{"", model.QuotaWindowFiveHour, model.QuotaWindowWeekly}
		c.poolChoices("composerHudPoolFamily", "", []string{c.familyText("both"), c.familyText(""), "Gemini", "Claude"}, func() int { return slices.Index(families, draft.Get().PoolFamily) }, func(i int) { update(func(v *model.ComposerHUDSidebarConfig) { v.PoolFamily = families[i] }) })
		c.poolChoices("composerHudPoolWindow", "", []string{c.windowText(""), "5h", c.T("composerHudPoolWeek")}, func() int { return slices.Index(windows, draft.Get().PoolWindow) }, func(i int) { update(func(v *model.ComposerHUDSidebarConfig) { v.PoolWindow = windows[i] }) })
		c.poolChoices("composerHudPoolMembers", "", []string{c.T("composerHudPoolShow"), c.T("composerHudPoolHide")}, func() int {
			if draft.Get().ShowPoolMembers {
				return 0
			}
			return 1
		}, func(i int) { update(func(v *model.ComposerHUDSidebarConfig) { v.ShowPoolMembers = i == 0 }) })
	})
	ui.Show(func() bool { return !visible(draft.Get()) }, func() {
		ui.Text(c.T("composerHudPoolEmptySaveHint")).Style(outline, s.Padding(8, 12), s.FontSize(11.5), s.TextColor(warning), s.Background(warning.Alpha(.08)), s.BorderColor(warning.Alpha(.3)))
	})
}

func (c *controller) poolChoices(key, hint string, labels []string, read func() int, apply func(int)) {
	selected := ui.NewSignal(ui.Untrack(read))
	ui.Watch(read, func(index, _ int) { selected.Set(index) })
	ui.Row().Style(kit.ToolbarStyle, s.Justify(s.SpaceBetween)).Children(func() {
		ui.Column().Style(s.Gap(2)).Children(func() {
			ui.Text(c.T(key)).Style(s.FontSize(12), s.FontWeight(s.Medium))
			if hint != "" {
				ui.Text(hint).Style(hintStyle, s.FontSize(11))
			}
		})
		bar := kit.Segmented(selected, labels...)
		bar.Label(c.T(key)).Style(s.MaxWidth(s.Fill), s.Height(28), s.Padding(2), s.Radius(12), s.Gap(0)).OnChange(func() { apply(selected.Peek()) })
		for i, label := range labels {
			bar.Choice(i).Style(s.FontSize(11), s.Height(22), s.MinHeight(22), s.NoShrink(false), s.MinWidth(0), s.Padding(0, 8), s.Radius(7), feedback).Tooltip(label).Disabled(c.saving)
		}
	})
}

// 账号池直接读桌面端与宿主共用的聚合快照。宿主额度只对应 App 当前登录身份。
type sidebarData struct {
	pool  *model.ComposerHUDPoolQuota
	email string
	quota map[string][]model.ModelQuotaInfo
}

func (c *controller) loadSidebar(data *ui.Signal[*sidebarData]) {
	svc := c.Svc
	var next sidebarData
	c.Load("composer.sidebar", func() error {
		next.pool = service.DesktopPoolQuota(svc)
		next.email = strings.TrimSpace(svc.GetHostActiveEmails()[model.HostTypeApp])
		if next.email != "" {
			for _, snapshot := range svc.GetQuotas() {
				if strings.EqualFold(snapshot.Email, next.email) && !snapshot.IsForbidden && !snapshot.IsError {
					next.quota = quotaWindows(&snapshot)
					break
				}
			}
		}
		return nil
	}, func(err error) {
		if err != nil {
			c.Error(safeError(err))
		}
		data.Set(&next)
	})
}

func (c *controller) poolLines(v model.ComposerHUDSidebarConfig, data *sidebarData) []string {
	var lines []string
	if data.pool != nil && v.ShowPoolQuota {
		for _, f := range data.pool.Families {
			if v.PoolFamily != "both" && v.PoolFamily != "" && f.Family != v.PoolFamily {
				continue
			}
			line := c.familyText(f.Family)
			if v.PoolWindow != model.QuotaWindowWeekly && f.FiveHour != nil {
				line += fmt.Sprintf("  5h %.2f%%", f.FiveHour.Remaining)
			}
			if v.PoolWindow != model.QuotaWindowFiveHour && f.Weekly != nil {
				line += fmt.Sprintf("  %s %.2f%%", c.T("composerHudPoolWeek"), f.Weekly.Remaining)
			}
			if v.ShowPoolMembers {
				line += fmt.Sprintf("  %d/%d", f.Available, f.Members)
			}
			lines = append(lines, line)
			if !v.Expanded || v.PoolFamily == "" {
				break
			}
		}
	}
	if v.ShowPoolQuota && len(lines) == 0 {
		lines = append(lines, c.poolSummary(v)+" · "+c.T("accountsPoolNoQuotaSnapshot"))
	}
	if v.ShowHostAccount {
		name := c.safeText(data.email)
		if name == "" {
			name = c.T("commonUnknown")
		}
		lines = append(lines, model.HostDisplayName(model.HostTypeApp)+" · "+name)
	}
	if v.ShowAccountQuota {
		var amounts []string
		for _, family := range []string{"gemini", "claude"} {
			if label := c.quotaText(data.quota[family]); label != "" {
				amounts = append(amounts, c.familyText(family)+"  "+label)
			}
		}
		if len(amounts) == 0 {
			amounts = append(amounts, c.T("accountsPoolNoQuotaSnapshot"))
		}
		lines = append(lines, c.T("composerHudPoolHostTag")+" · "+strings.Join(amounts, "   "))
	}
	return lines
}

func (c *controller) sidebarPreview(v model.ComposerHUDSidebarConfig, data *sidebarData, toggle func()) {
	if !visible(v) {
		kit.Muted(c.T("composerHudPoolEmptySaveHint"))
		return
	}
	text := c.T("commonLoading")
	if data != nil {
		sep := "   ·   "
		if v.Expanded {
			sep = "\n"
		}
		text = strings.Join(c.poolLines(v, data), sep)
	}
	ui.Button("").Label(c.T("composerHudPoolSidebarShort")+" · "+c.expandText(!v.Expanded)).Disabled(c.saving).Style(s.Width(s.Fill), s.Padding(12), s.Gap(8)).OnClick(toggle).Children(func() {
		ui.Text(text).Style(s.Grow(1), s.FontSize(13), s.SingleLine(!v.Expanded)).Tooltip(text)
		ui.Text(c.expandText(!v.Expanded)).Style(s.TextColor(s.Palette.Accent))
	})
}
