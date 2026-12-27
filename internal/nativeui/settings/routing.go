package settings

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

var modes = []string{model.SubagentModelModeOfficialDefault, model.SubagentModelModeInherit, model.SubagentModelModeCustom}

func (e *editor) routing() {
	e.panel("bot", "settingsSubagentModel", "", 20, 16, func() {
		ui.Dynamic(func() {
			if e.modelsLoading.Get() {
				kit.Muted(e.T("modelsOfficialSyncing"))
			} else if e.modelsFailed.Get() {
				kit.Muted(e.T("storeCatalogInvalid"))
				button("refresh-cw", e.T("commonRetry"), outline, func() { e.loadModels(true) })
			}
		})
		kit.IconButton("layers", e.T("navModels"), e.navigate("models")).Style(s.Size(24)).Disabled(e.locked)
	}, func() {
		e.policy(false)
		divider()
		ui.Column().Style(s.Width(s.Fill), s.Gap(12), s.MarginTop(16)).Children(func() {
			ui.Row().Style(s.Gap(10), s.Align(s.Start)).Children(func() {
				kit.Icon("layers", 16).Style(s.MarginTop(2), s.TextColor(s.Palette.Accent))
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					ui.Text(e.T("settingsSubagentRoleRulesTitle")).Style(s.FontSize(13), s.FontWeight(s.Semibold))
					ui.Text(e.T("settingsSubagentRoleRulesDesc")).Style(caption, s.FontSize(11))
				})
			})
			e.rules()
			e.typeForm()
		})
	})
	e.panel("shield-check", "settingsPolicyGuardianCardTitle", "", 20, 16, nil, func() { e.policy(true) })
	e.panel("sparkles", "settingsAuxiliaryModelCardTitle", "", 20, 8, nil, func() {
		ui.Dynamic(func() { e.titlePicker(e.preview(), e.choices().titles) })
	})
}

func (e *editor) choices() *catalog {
	if c := e.models.Get(); c != nil {
		return c
	}
	return &catalog{}
}

// 全局策略与独立安全审查使用同样的三种模式。全局修改不替换角色列表。
func policyRead(c *model.AppConfig, guardian bool) model.PolicyGuardianModelPolicy {
	if guardian {
		return c.PolicyGuardianModelPolicy
	}
	p := c.SubagentModelPolicy
	return model.PolicyGuardianModelPolicy{Mode: p.Mode, ModelID: p.ModelID}
}

func policyChange(guardian bool, before, after model.PolicyGuardianModelPolicy) change {
	return replace(before, after, func(c *model.AppConfig) model.PolicyGuardianModelPolicy {
		return policyRead(c, guardian)
	}, func(c *model.AppConfig, p model.PolicyGuardianModelPolicy) {
		if guardian {
			c.PolicyGuardianModelPolicy = p
		} else {
			c.SubagentModelPolicy.Mode, c.SubagentModelPolicy.ModelID = p.Mode, p.ModelID
		}
	})
}

func (e *editor) policy(guardian bool) {
	key, icon := "settingsSubagent", "bot"
	if guardian {
		key, icon = "settingsPolicyGuardian", "shield-check"
	}
	read := func() model.PolicyGuardianModelPolicy { return policyRead(e.preview(), guardian) }
	settingRow("sliders-horizontal", e.T(key+"ModeTitle"), e.T(key+"ModeDesc"), func() {
		labels := []string{e.T("settingsSubagentModeOfficialDefault"), e.T("settingsSubagentModeInherit"), e.T(key + "ModeCustom")}
		control := e.segments(e.T(key+"ModeTitle"), func() string { return read().Mode }, modes, labels, func(mode string) {
			p := read()
			next := p
			next.Mode = mode
			if mode == model.SubagentModelModeCustom && stringValue(p.ModelID) == "" {
				next.ModelID = new(e.choices().routes.first())
			}
			e.submit(policyChange(guardian, p, next))
		})
		control.Choice(2).Disabled(e.noCandidates)
	})
	ui.Dynamic(func() {
		p, choices := read(), e.choices().routes
		current := stringValue(p.ModelID)
		e.policyBanner(key, p.Mode, choices.labels[current] != "" || e.modelsLoading.Get())
		if p.Mode == model.SubagentModelModeCustom {
			divider()
			settingRow(icon, e.T(key+"TargetModel"), e.T(key+"TargetModelDesc"), func() {
				e.modelPicker(e.T(key+"TargetModel"), current, e.T("settingsSubagentRuleSelectModel"), choices, 260, func(id string) {
					next := p
					next.ModelID = &id
					e.submit(policyChange(guardian, p, next))
				})
			})
		}
		if !guardian && len(choices.ids) == 0 && !e.modelsLoading.Get() {
			kit.Muted(e.T("settingsSubagentCandidateEmpty"))
		}
	})
}

func (e *editor) noCandidates() bool {
	return len(e.choices().routes.ids) == 0 || e.modelsLoading.Get()
}

func (e *editor) policyBanner(key, mode string, available bool) {
	icon, title, desc := "sparkles", "settingsSubagentModeOfficialDefault", key+"ModeOfficialDefaultDesc"
	c := kit.Colors()
	fg, bg, border := c.OnContainer, c.Lowest.Mix(c.Container, .76), c.Primary.Alpha(.30)
	if ui.Current().Theme().Dark {
		bg, border = c.Card.Mix(c.Container, .55), kit.TitleColor().Alpha(.38)
	}
	switch mode {
	case model.SubagentModelModeInherit:
		icon, title, desc = "refresh-cw", "settingsSubagentModeInherit", key+"ModeInheritDesc"
	case model.SubagentModelModeCustom:
		icon, title, desc = "info", key+"ModeCustom", key+"ModeCustomDesc"
		fg, bg, border = s.Hex("#0c4a6e"), c.Lowest.Mix(s.Hex("#e8f3fa"), .86), s.Hex("#075985").Alpha(.28)
		if ui.Current().Theme().Dark {
			fg, bg, border = s.Hex("#bae6fd"), c.Card.Mix(s.Hex("#0c2e45"), .78), s.Hex("#38bdf8").Alpha(.38)
		}
		if !available {
			icon, title, desc = "triangle-alert", "commonError", key+"ModelNotFound"
			fg, bg, border = s.Hex("#7f1d1d"), c.Lowest.Mix(s.Hex("#fdecec"), .88), c.Error.Alpha(.30)
			if ui.Current().Theme().Dark {
				fg, bg, border = s.Hex("#fecaca"), c.Card.Mix(s.Hex("#3b1215"), .82), c.Error.Alpha(.42)
			}
		}
	}
	ui.Row().Style(s.Width(s.Fill), s.Padding(10, 14), s.Gap(10), s.Radius(12), s.Align(s.Center), s.Background(bg), s.BorderWidth(1), s.BorderColor(border)).Children(func() {
		kit.Icon(icon, 18).Style(s.TextColor(fg))
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(e.T(title)).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(fg))
			ui.Text(e.T(desc)).Style(caption, s.TextColor(s.LightDark(s.Hex("#334155"), s.Hex("#cbd5e1"))))
		})
	})
}

func (e *editor) titlePicker(c *model.AppConfig, choices options) {
	id := strings.TrimSpace(c.AITitleModel)
	empty := e.T("composerHudOptimizeModelNoDefault")
	if len(choices.ids) == 0 {
		empty = e.T("composerHudOptimizeModelEmpty")
	}
	settingRow("sparkles", e.T("settingsAiTitleModel"), e.T("settingsAiTitleModelDescription"), func() {
		e.modelPicker(e.T("settingsAiTitleModel"), id, empty, choices, 260, func(value string) {
			e.submit(field(c, func(c *model.AppConfig) *string { return &c.AITitleModel }, value))
		})
	})
	if id != "" && choices.labels[id] == "" && !e.modelsLoading.Get() {
		ui.Text(e.T("composerHudOptimizeModelUnavailable", "model", e.Mask(id))).Style(s.TextColor(s.Palette.Danger))
	}
}
