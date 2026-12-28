package settings

import (
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

var modes = []string{model.SubagentModelModeOfficialDefault, model.SubagentModelModeInherit, model.SubagentModelModeCustom}

func (e *editor) routing() {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Wrap(true), s.Gap(10)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(220), s.Gap(3)).Children(func() {
			e.domainHeader("settingsAiPolicyTab", "settingsSubagentModeDesc")
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
			ui.Dynamic(func() {
				if e.modelsLoading.Get() {
					kit.Muted(e.T("modelsOfficialSyncing"))
				} else if e.modelsFailed.Get() {
					kit.Muted(e.T("storeCatalogInvalid"))
					button("refresh-cw", e.T("commonRetry"), outline, func() { e.loadModels(true) }).Style(s.Height(28), s.Padding(0, 10))
				}
			})
		})
	})
	e.grid(12, 900, 0, func() {
		e.policyTile(false)
		e.policyTile(true)
	})
	e.roleRulesTile()
}

func (e *editor) choices() *catalog {
	if c := e.models.Get(); c != nil {
		return c
	}
	return &catalog{}
}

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

func (e *editor) policyTile(guardian bool) {
	id, key, titleKey := "subagent", "settingsSubagent", "settingsSubagentModel"
	if guardian {
		id, key, titleKey = "guardian", "settingsPolicyGuardian", "settingsPolicyGuardianCardTitle"
	}
	read := func() model.PolicyGuardianModelPolicy { return policyRead(e.preview(), guardian) }
	mod := func() bool {
		m := read().Mode
		return m != "" && m != model.SubagentModelModeOfficialDefault
	}
	e.BindSpotlight(e.coreTile(mod, func() {
		ui.Column().Style(s.Gap(3)).Children(func() {
			ui.Text(e.T(titleKey)).Style(s.FontSize(13.5), s.FontWeight(s.Semibold))
			ui.Text(e.T(key + "ModeDesc")).Style(caption)
		})
		labels := []string{e.T("settingsSubagentModeOfficialDefault"), e.T("settingsSubagentModeInherit"), e.T(key + "ModeCustom")}
		control := e.segments(e.T(key+"ModeTitle"), func() string { return read().Mode }, modes, labels, func(mode string) {
			cur := read()
			next := cur
			next.Mode = mode
			if mode == model.SubagentModelModeCustom && stringValue(cur.ModelID) == "" {
				next.ModelID = new(e.choices().routes.first())
			}
			e.submit(policyChange(guardian, cur, next))
		})
		control.Style(s.AlignSelf(s.Start), s.Wrap(true), s.MaxWidth(s.Fill))
		control.Choice(2).Disabled(e.noCandidates)
		ui.Dynamic(func() {
			p, choices := read(), e.choices().routes
			current := stringValue(p.ModelID)
			if p.Mode == model.SubagentModelModeCustom {
				e.modelPicker(e.T(key+"TargetModel"), current, e.T("settingsSubagentRuleSelectModel"), choices, 240, func(id string) {
					next := p
					next.ModelID = &id
					e.submit(policyChange(guardian, p, next))
				})
				if choices.labels[current] == "" && !e.modelsLoading.Get() {
					ui.Text(e.T(key+"ModelNotFound")).Style(s.FontSize(12), s.TextColor(s.Palette.Danger))
				}
			} else if !guardian && len(choices.ids) == 0 && !e.modelsLoading.Get() {
				kit.Muted(e.T("settingsSubagentCandidateEmpty"))
			}
		})
	}), id, 16, true)
}

func (e *editor) roleRulesTile() {
	e.BindSpotlight(e.coreTile(func() bool { return len(activeRoleRules(e.preview().SubagentModelPolicy.RoleRules)) > 0 }, func() {
		ui.Dynamic(func() {
			active := activeRoleRules(e.preview().SubagentModelPolicy.RoleRules)
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Justify(s.SpaceBetween), s.Gap(10)).Children(func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
					ui.Text(e.T("settingsSubagentRoleRulesTitle")).Style(s.FontSize(13.5), s.FontWeight(s.Semibold))
					ui.Text(e.T("settingsSubagentRoleRulesDesc")).Style(caption)
				})
				button("sliders-horizontal", e.T("settingsEditRulesBtn", "count", strconv.Itoa(len(active))), outline, func() {
					e.rulesOpen.Set(true)
				}).Disabled(e.locked).Style(s.Height(28), s.Padding(0, 10), s.NoShrink(true))
			})
			if len(active) == 0 {
				kit.Muted(e.T("settingsRulesAllFallback"))
				return
			}
			ui.Column().Style(s.Width(s.Fill), s.Padding(8, 12), s.Radius(10), s.Background(surface), s.Gap(4)).Children(func() {
				for _, r := range active[:min(4, len(active))] {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
						ui.Text(e.Mask(model.NormalizeSubagentRuleMatch(r.Match))).Style(s.Font("monospace"), s.FontSize(12), s.TextColor(variantText), s.SingleLine(true))
						ui.Text(e.policySummary(r.Mode, r.ModelID)).Style(s.FontSize(12), s.FontWeight(s.Medium), s.SingleLine(true))
					})
				}
			})
		})
	}), "subagentRules", 16, true)
}

func (e *editor) noCandidates() bool {
	return len(e.choices().routes.ids) == 0 || e.modelsLoading.Get()
}
