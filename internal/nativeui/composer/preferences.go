package composer

import (
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 配置回读只更新相应行，保留开关的原生焦点和滑动轨迹。
func (c *controller) preferences() {
	tooltipArea(180).Style(card, s.Padding(0, 16), s.Width(s.Fill)).Children(func() {
		auto := func() bool { return c.config().AutoInject }
		c.prefRow("composerHudAutoInjectLabel", auto, func() { kit.Icon("power", 14) }, func() {
			ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				ui.Text(c.T("composerHudAutoInjectLabel")).Style(labelStyle)
				tip := kit.Icon("info", 13).Style(s.TextColor(s.Palette.TextMuted), s.Cursor(s.CursorHelp), s.Hover(s.TextColor(s.Palette.Text)), feedback)
				tooltip(tip, func() string {
					if auto() {
						return c.T("composerHudAutoInjectHint")
					}
					return c.T("composerHudAutoInjectOffHint")
				})
				ui.Show(c.saving, func() {
					spin(kit.Icon("loader-circle", 12))
					ui.Text(c.T("composerHudDialogSavingHint")).Style(hintStyle)
				})
			})
			ui.Text(c.T("composerHudAutoInjectDesc")).Style(hintStyle)
		}, func() {
			c.toggle("composerHudAutoInjectLabel", auto, func(v *model.ComposerHUDConfig, on bool) { v.AutoInject = on })
		})
		rule()
		c.optimizeRow()
		rule()
		predict := func() bool { return !c.config().DisablePromptPrediction }
		c.prefRow("composerHudPredictionLabel", predict, func() { kit.Icon("message-square-text", 14) }, func() {
			c.preferenceText("composerHudPredictionLabel", "composerHudPredictionDesc")
		}, func() {
			ui.Show(predict, func() {
				ui.DynamicOn(func() string { return c.config().PredictionModel }, func(id string) {
					c.modelPicker("composerHudPredictionModelLabel", id, true, func(id string) {
						c.save(func(v *model.ComposerHUDConfig) { v.PredictionModel = id }, nil)
					})
				})
			})
			c.toggle("composerHudPredictionLabel", predict, func(v *model.ComposerHUDConfig, on bool) { v.DisablePromptPrediction = !on })
		})
		rule()
		c.poolRow()
		rule()
		ui.Dynamic(func() { c.petRow(c.pet.Get()) })
		rule()
		files := func() bool { return !c.config().HideFileActions }
		c.prefRow("composerHudFileActionsLabel", files, func() { kit.Icon("folder-open", 14) }, func() {
			c.preferenceText("composerHudFileActionsLabel", "composerHudFileActionsDesc")
		}, func() {
			c.toggle("composerHudFileActionsLabel", files, func(v *model.ComposerHUDConfig, on bool) { v.HideFileActions = !on })
		})
	})
}

func (c *controller) config() model.ComposerHUDConfig {
	if pref := c.prefs.Get(); pref != nil {
		return pref.hud
	}
	return model.ComposerHUDConfig{}
}

func (c *controller) preferenceText(title, hint string) {
	ui.Text(c.T(title)).Style(labelStyle)
	ui.Text(c.T(hint)).Style(hintStyle)
}

func (c *controller) prefRow(key string, enabled func() bool, icon, description, controls func()) {
	ui.Row().Style(s.Width(s.Fill), s.GapX(16), s.GapY(10), s.Padding(12, 0), s.Wrap(true), s.Align(s.Center)).Children(func() {
		ui.Row().Style(s.Basis(240), s.Grow(1), s.MinWidth(0), s.Gap(10), s.Align(s.Start)).Children(func() {
			ui.Box().Style(outline, s.Width(28), s.Height(28), s.NoShrink(true), s.Y(2), s.Justify(s.Center), s.Align(s.Center),
				s.Background(low), s.TextColor(secondary), feedback, s.Dynamic(func() s.Attr {
					if enabled() {
						return activeStyle()
					}
					return s.BorderColor(s.Palette.Border.Alpha(.75))
				})).Children(icon)
			ui.Column().Style(s.Gap(2), s.Basis(0), s.Grow(1), s.MinWidth(0)).Children(description)
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Wrap(true), s.MaxWidth(s.Fill), s.When(func() bool {
			w := c.width.Get().Width
			return w > 0 && w < 672 && (key == "composerHudOptimizeModelLabel" || key == "composerHudPredictionLabel" && !c.config().DisablePromptPrediction)
		}, s.Width(s.Fill), s.Padding(0, 0, 0, 38))).Children(controls)
	})
}

func (c *controller) optimizeRow() {
	custom := func() bool {
		v := c.config()
		return v.OptimizeCustomPrompt != "" || v.OptimizeShortcut != "" || v.OptimizeDisableWorkspace || v.OptimizeIncludeRules || v.OptimizeDisableHistory
	}
	c.prefRow("composerHudOptimizeModelLabel", func() bool { return true }, func() { kit.Icon("zap", 14) }, func() {
		kit.Toolbar(func() {
			ui.Text(c.T("composerHudOptimizeModelLabel")).Style(labelStyle)
			ui.Show(func() bool { return !custom() }, func() { ui.Text(c.T("composerHudConcisePolicyBadge")).Style(pillStyle) })
		})
		ui.Text(c.T("composerHudOptimizeModelDesc")).Style(hintStyle)
	}, func() {
		ui.Dynamic(func() {
			c.settingsChip("composerHudOptimizeSettingsBtn", c.promptSummary(c.config()), "prompt", custom(), true)
		})
		ui.DynamicOn(func() string { return c.config().OptimizeModel }, func(active string) {
			c.modelPicker("composerHudOptimizeModelLabel", active, false, func(id string) {
				c.save(func(v *model.ComposerHUDConfig) { v.OptimizeModel = id }, nil)
			})
		})
	})
}

// 原生版已有的标题模型入口独立在四个客户端之后，保留与常规设置相同的服务调用。
func (c *controller) titleModel(current *preferences) {
	ui.Column().Style(card, s.Padding(0, 16)).Children(func() {
		c.prefRow("settingsAiTitleModel", func() bool { return true }, func() { kit.Icon("sparkles", 14) }, func() {
			c.preferenceText("settingsAiTitleModel", "settingsAiTitleModelDescription")
		}, func() {
			c.modelPicker("settingsAiTitleModel", current.title, false, func(id string) {
				svc := c.Svc
				c.Do(saveKey, func() error { return safeError(svc.UpdateAiTitleModel(id)) }, func() {
					if current := c.prefs.Peek(); current != nil {
						next := *current
						next.title = id
						c.prefs.Set(&next)
					}
					c.loadConfig()
					c.Toast(c.T("composerHudConfigSaved"))
				})
			})
		})
	})
}

func (c *controller) toggle(key string, read func() bool, change func(*model.ComposerHUDConfig, bool)) {
	value := ui.NewSignal(ui.Untrack(read))
	ui.Watch(read, func(on, _ bool) { value.Set(on) })
	switchControl(value, c.T(key)).Disabled(func() bool { return c.saving() || c.hostBusy() }).OnChange(func() {
		on := value.Peek()
		save := func() { c.save(func(v *model.ComposerHUDConfig) { change(v, on) }, nil) }
		if key == "composerHudPredictionLabel" && on {
			value.Set(false)
			c.Confirm(c.T(key), c.T("composerHudPredictionDesc"), save)
			return
		}
		save()
	})
	ui.Watch(c.saving, func(busy, wasBusy bool) {
		if !busy && wasBusy {
			value.Set(ui.Untrack(read))
		}
	})
}

func (c *controller) modelPicker(labelKey, active string, follow bool, apply func(string)) {
	ui.Dynamic(func() {
		options := c.models.Get()
		ids, labels := c.modelLabels(options, follow)
		missing := active != "" && labels[active] == ""
		if options == nil {
			labels[active] = c.T("commonLoading")
			missing = false
		} else if len(ids) == 0 {
			labels[active] = c.T("composerHudOptimizeModelEmpty")
		} else if missing {
			labels[active] = c.T("composerHudOptimizeModelChoose")
		} else if active == "" && labels[active] == "" {
			labels[active] = c.T("composerHudOptimizeModelNoDefault")
		}
		selected := ui.NewSignal(active)
		ui.Column().Style(s.Width(228), s.MaxWidth(s.Fill), s.MinWidth(0), s.Gap(4)).Children(func() {
			sel := ui.SelectBase(selected)
			sel.Trigger.Label(c.T(labelKey)).Value(func() string { return labels[selected.Get()] }).Tooltip(func() string { return labels[selected.Get()] }).Style(outline, s.Width(s.Fill), s.MinHeight(32), s.Padding(4, 10), s.Gap(6), s.Background(low),
				s.Hover(s.Background(s.Palette.SurfaceHover), s.BorderColor(s.Palette.BorderStrong)), s.When(sel.Open, s.BorderColor(s.Palette.Accent), s.Background(s.Palette.SurfaceHover)),
				s.Disabled(s.Opacity(.6)), focusRing, feedback).Disabled(func() bool { return len(ids) == 0 || c.saving() }).OnChange(func() {
				if id := selected.Peek(); id != active {
					apply(id)
				}
			}).Children(func() {
				if follow {
					kit.Icon("message-square-text", 12).Style(s.TextColor(kit.TitleColor))
				} else {
					kit.Icon("zap", 12).Style(s.TextColor(kit.TitleColor))
				}
				ui.Text(func() string { return labels[selected.Get()] }).Style(s.MinWidth(0), s.Basis(0), s.Grow(1), s.FontSize(12), s.FontWeight(s.Medium), s.LineHeight(1.35))
				kit.Icon("chevron-down", 13).Style(s.TextColor(secondary), s.When(sel.Open, s.Rotate(180)), feedback)
			})
			sel.Popup(func(panel ui.Element) {
				panel.Style(card, s.Background(s.Palette.SurfaceHover), s.Radius(12), s.Padding(6, 4), s.Width(236), s.MaxHeight(300),
					s.Shadow(s.BoxShadow{Y: 16, Blur: 36, Spread: -8, Color: s.RGBA(15, 23, 42, .22)}, s.BoxShadow{Spread: 1, Color: s.RGBA(15, 23, 42, .05)}),
					s.Enter(s.Opacity(0), s.Scale(.97)), s.Origin(1, 0), transition(150, ui.CubicBezier(0, 0, .58, 1)))
				sel.Items(ids, func(id string, item ui.Element) {
					item.Label(labels[id]).Style(s.Gap(6), s.MinHeight(30), s.Padding(6, 8), s.Radius(8), s.FontSize(12), s.Focused(s.Background(s.Palette.SurfacePressed)), s.Checked(s.Background(s.Palette.Accent.Alpha(.10)), s.TextColor(s.Palette.Accent)), feedback).Children(func() {
						ui.Text(labels[id]).Style(s.Grow(1), s.MinWidth(0))
						ui.Show(func() bool { return id == selected.Get() }, func() { kit.Icon("check", 12) })
					})
				}).ItemLabel(func(id string) string { return labels[id] }).Scrollbars(false)
			}, ui.Placement{Side: ui.SideBottom, Align: s.End, Offset: 4})
			if missing {
				ui.Text(c.T("composerHudOptimizeModelUnavailable", "model", c.safeText(active))).Style(s.TextColor(warning), s.FontSize(12))
			}
		})
		ui.Watch(c.saving, func(busy, wasBusy bool) {
			if !busy && wasBusy {
				selected.Set(active)
			}
		})
	})
}

// 默认角色与固定同一个模型是两个选择，预测的空值则表示跟随优化模型。
func (c *controller) modelLabels(options []model.TitleModelOption, follow bool) ([]string, map[string]string) {
	ids := make([]string, 0, len(options)+1)
	labels := make(map[string]string, len(options)+1)
	for _, opt := range options {
		id := strings.TrimSpace(opt.ID)
		if id == "" {
			continue
		}
		if opt.IsDefault && !follow && labels[""] == "" {
			labels[""] = c.T("composerHudOptimizeModelDefault", "model", c.safeText(id))
		}
		if _, seen := labels[id]; seen {
			continue
		}
		ids = append(ids, id)
		name := id
		if opt.GroupName == "BYOK" {
			if display := strings.TrimSpace(opt.DisplayName); !c.Private && display != "" && display != id {
				name = display + " (" + id + ")"
			}
			name = "BYOK · " + name
		}
		labels[id] = c.safeText(name)
	}
	if len(ids) > 0 && follow {
		labels[""] = c.T("composerHudPredictionFollowOptimize")
	}
	if labels[""] != "" {
		ids = append([]string{""}, ids...)
	}
	return ids, labels
}

func (c *controller) promptSummary(cfg model.ComposerHUDConfig) string {
	summary := c.T("composerHudOptimizeSettingsSummaryDefault")
	if cfg.OptimizeCustomPrompt != "" {
		summary = c.T("composerHudOptimizeSettingsSummaryCustom")
	}
	count := 0
	for _, enabled := range []bool{cfg.IncludeOptimizeWorkspace(), cfg.IncludeOptimizeRules(), cfg.IncludeOptimizeHistory()} {
		if enabled {
			count++
		}
	}
	if count == 0 {
		return summary + " · " + c.T("composerHudOptimizeSettingsSummaryPlain")
	}
	return summary + " · " + c.T("composerHudOptimizeSettingsSummaryContext", "count", strconv.Itoa(count))
}
