package settings

import (
	"reflect"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

func typeMatch(name string) string {
	name = strings.TrimSpace(name)
	if prefix, rest, ok := strings.Cut(name, ":"); ok && strings.EqualFold(strings.TrimSpace(prefix), "type") {
		name = strings.TrimSpace(rest)
	}
	return model.NormalizeSubagentRuleMatch("type:" + name)
}

func ruleIndex(rules []model.SubagentRoleRule, match string) int {
	return slices.IndexFunc(rules, func(r model.SubagentRoleRule) bool {
		return strings.EqualFold(model.NormalizeSubagentRuleMatch(r.Match), match)
	})
}

func findRule(rules []model.SubagentRoleRule, match string) *model.SubagentRoleRule {
	if i := ruleIndex(rules, match); i >= 0 {
		return &rules[i]
	}
	return nil
}

func ruleChange(match string, before, after *model.SubagentRoleRule) change {
	return replace(before, after, func(c *model.AppConfig) *model.SubagentRoleRule {
		return findRule(c.SubagentModelPolicy.RoleRules, match)
	}, func(c *model.AppConfig, next *model.SubagentRoleRule) {
		rules := slices.Clone(c.SubagentModelPolicy.RoleRules)
		i := ruleIndex(rules, match)
		switch {
		case next == nil && i >= 0:
			rules = slices.Delete(rules, i, i+1)
		case next != nil && i >= 0:
			rules[i] = *next
		case next != nil:
			rules = append(rules, *next)
		}
		c.SubagentModelPolicy.RoleRules = rules
	})
}

func clearRoleRules(before []model.SubagentRoleRule) change {
	return change{apply: func(c *model.AppConfig, confirmed bool) (bool, error) {
		current := c.SubagentModelPolicy.RoleRules
		if len(current) == 0 {
			return false, nil
		}
		if !confirmed && !reflect.DeepEqual(current, before) {
			return false, service.ErrConfigConflict
		}
		c.SubagentModelPolicy.RoleRules = nil
		return true, nil
	}}
}

func makeRule(match, first string) model.SubagentRoleRule {
	r := model.SubagentRoleRule{ID: strings.ToLower(match), Match: match, Enabled: true, Mode: model.SubagentModelModeInherit}
	if first != "" {
		r.Mode, r.ModelID = model.SubagentModelModeCustom, &first
	}
	return r
}

func (e *editor) rulesDialog() {
	ui.Dialog(e.rulesOpen, func(panel ui.Element) {
		dismiss := func() { e.rulesOpen.Set(false) }
		kit.DialogScaffold(panel, kit.DialogSpec{
			Title:      e.T("settingsSubagentRoleRulesTitle"),
			Subtitle:   e.T("settingsSubagentRoleRulesDesc"),
			Icon:       "layers",
			Width:      680,
			CloseLabel: e.T("commonClose"),
			OnClose:    dismiss,
		}, func() {
			e.rules()
			e.typeForm()
		}, func() {
			kit.DialogOutlineButton(e.T("commonClose"), "", dismiss)
		})
	})
}

func (e *editor) rules() {
	e.grid(10, 1160, 0, func() {
		for _, role := range []struct{ id, key, icon string }{
			{model.SubagentRoleResearch, "settingsSubagentRoleResearch", "search"},
			{model.SubagentRoleCoder, "settingsSubagentRoleCoder", "code-xml"},
			{model.SubagentRoleAuditor, "settingsSubagentRoleAuditor", "shield-check"},
			{model.SubagentRoleBrowser, "settingsSubagentRoleBrowser", "globe"},
			{model.SubagentRoleImage, "settingsSubagentRoleImage", "image"},
			{model.SubagentRoleSelf, "settingsSubagentRoleSelf", "git-branch"},
		} {
			ui.Column().Style(s.Width(s.Fill), s.Radius(12), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.50)), s.Justify(s.Center),
				s.Background(func() s.Color { c := kit.Colors(); return c.Surface.Mix(c.Variant, .34) })).Children(func() {
				e.rule("role:"+role.id, role.icon, e.T(role.key), e.T(role.key+"Desc"))
			})
		}
	})
}

func (e *editor) rule(match, icon, title, desc string) {
	read := func() *model.SubagentRoleRule { return findRule(e.preview().SubagentModelPolicy.RoleRules, match) }
	on := func() bool { r := read(); return r != nil && r.Enabled }
	custom := strings.HasPrefix(match, "type:")
	ui.Row().Style(s.Width(s.Fill), s.Padding(10, 12), s.Align(s.Center), s.Gap(10), s.Wrap(true)).Children(func() {
		value := follow(on)
		ui.CheckboxBase(value).Group().Label(title).Style(s.Grow(1), s.Basis(180), s.Gap(9), s.Align(s.Center), s.Cursor(s.CursorPointer)).
			Disabled(e.locked).OnChange(func() {
			previous := read()
			next := makeRule(match, e.choices().routes.first())
			if previous != nil {
				next = *previous
			}
			next.Enabled = value.Peek()
			e.submit(ruleChange(match, previous, &next))
		}).Children(func() {
			kit.CheckMark(value.Get)
			kit.Icon(icon, 14).Style(s.TextColor(s.Palette.TextMuted), s.When(on, s.TextColor(s.Palette.Accent)))
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text(title).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.SingleLine(true), s.TextColor(variantText), s.When(on, s.TextColor(s.Palette.Text)), s.When(custom, s.Font("monospace"))).Tooltip(title)
				ui.Text(func() string {
					r := read()
					if r != nil && r.Enabled && r.Mode == model.SubagentModelModeCustom && e.choices().routes.labels[stringValue(r.ModelID)] == "" && !e.modelsLoading.Get() {
						return e.T("settingsSubagentRuleModelUnavailable")
					}
					return desc
				}).Style(caption, s.FontSize(10.5), s.SingleLine(true)).Tooltip(desc)
			})
		})
		ui.Row().Style(s.MaxWidth(s.Fill), s.Gap(8), s.Align(s.Center), s.Justify(s.End), s.Wrap(true), s.MarginLeft(s.AutoMargin)).Children(func() {
			ui.Show(on, func() { e.rulePicker(match, title, read) }, func() {
				ui.Text(e.T("settingsSubagentRuleStrategyFallback")).Style(caption, s.FontSize(11), s.Padding(2, 8), s.Radius(6), s.Background(func() s.Color { return kit.Colors().Variant.Alpha(.55) }))
			})
			if custom {
				kit.IconButton("trash-2", e.T("commonDelete"), func() {
					previous := read()
					e.ConfirmDanger(e.T("commonDelete"), desc, e.T("commonDelete"), func() { e.submit(ruleChange(match, previous, nil)) })
				}).Disabled(e.locked).Style(destructiveIcon)
			}
		})
	})
}

var destructiveIcon = s.Of(s.Size(28), s.TextColor(variantText), s.Radius(6), s.Hover(s.Background(s.Palette.Danger.Alpha(.10)), s.TextColor(s.Palette.Danger)))

func (e *editor) rulePicker(match, title string, read func() *model.SubagentRoleRule) {
	labels := []string{e.T("settingsSubagentRuleStrategyOfficial"), e.T("settingsSubagentRuleStrategyInherit"), e.T("settingsSubagentRuleStrategyCustom")}
	control := e.segments(title, func() string {
		if r := read(); r != nil {
			return r.Mode
		}
		return ""
	}, modes, labels, func(mode string) {
		previous := read()
		if previous == nil {
			return
		}
		next := *previous
		next.Mode = mode
		if mode != model.SubagentModelModeCustom {
			next.ModelID = nil
		} else if stringValue(next.ModelID) == "" {
			next.ModelID = new(e.choices().routes.first())
		}
		e.submit(ruleChange(match, previous, &next))
	})
	control.Style(s.Padding(2))
	for i := range labels {
		control.Choice(i).Style(s.PaddingX(8), s.FontSize(11))
	}
	control.Choice(2).Disabled(e.noCandidates)
	ui.Dynamic(func() {
		r := read()
		if r != nil && r.Mode == model.SubagentModelModeCustom {
			e.modelPicker(title+" · "+e.T("settingsSubagentRuleSelectModel"), stringValue(r.ModelID), e.T("settingsSubagentRuleSelectModel"), e.choices().routes, 216, func(id string) {
				next := *r
				next.ModelID = &id
				e.submit(ruleChange(match, r, &next))
			})
		}
	})
}

func (e *editor) typeForm() {
	ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Padding(12), s.Radius(12), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.55)), s.Background(func() s.Color { return kit.Colors().Card.Alpha(.40) })).Children(func() {
		ui.Text(e.T("settingsSubagentCustomTypeTitle")).Style(s.FontSize(12), s.FontWeight(s.Semibold))
		types := ui.NewMemoFunc(func() []string {
			var matches []string
			for _, r := range e.preview().SubagentModelPolicy.RoleRules {
				if match := model.NormalizeSubagentRuleMatch(r.Match); strings.HasPrefix(match, "type:") {
					matches = append(matches, match)
				}
			}
			return matches
		}, slices.Equal)
		ui.Show(func() bool { return len(types.Get()) > 0 }, func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(1), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.45)), s.Background(surface), s.Radius(8)).Dividers(s.Rule{Width: 1, Color: s.Palette.Border.Alpha(.4)}).Children(func() {
				ui.For(types, func(match string) string { return match }, func(match string) { e.rule(match, "tag", e.Mask(strings.TrimPrefix(match, "type:")), e.Mask(match)) })
			})
		})
		e.typeInput()
	})
}

func (e *editor) typeInput() {
	duplicate := func() bool {
		match := typeMatch(e.typeName.Get())
		return match != "" && !e.locked() && findRule(e.saved.Get().SubagentModelPolicy.RoleRules, match) != nil
	}
	blocked := func() bool {
		return e.locked() || typeMatch(e.typeName.Get()) == "" || e.modelsLoading.Get() || duplicate()
	}
	add := func() {
		if !blocked() {
			e.addType(e.typeName.Peek())
		}
	}
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
		ui.TextInput(e.typeName).Placeholder(e.T("settingsSubagentCustomTypePlaceholder")).
			OnSubmit(add).Invalid(duplicate).Disabled(e.locked).Label(e.T("settingsSubagentCustomTypeTitle")).Style(fieldStyle, s.Font("monospace"), s.Grow(1), s.Basis(220), s.When(duplicate, s.BorderColor(s.Palette.Danger)))
		button("plus", e.T("settingsSubagentCustomTypeAdd"), filled, add).Disabled(blocked).Style(s.MarginLeft(s.AutoMargin))
	})
	ui.Show(duplicate, func() {
		ui.Text(e.T("settingsSubagentCustomTypeExists")).Role(ui.RoleAlert).Style(caption, s.TextColor(s.Palette.Danger))
	})
	kit.Toolbar(func() {
		for _, name := range []string{"DeepCoderWorkerL0", "teamwork_preview_explorer", "module-auditor", "backend-updater"} {
			ui.ButtonBase().Label("+ "+name).Style(outline, s.Font("monospace"), s.Padding(2, 8), s.Height(22), s.FontSize(10.5), s.Radius(6), s.TextColor(variantText)).Children(func() { ui.Text("+ " + name) }).Disabled(func() bool {
				return e.locked() || e.modelsLoading.Get() || findRule(e.saved.Get().SubagentModelPolicy.RoleRules, typeMatch(name)) != nil
			}).OnClick(func() { e.addType(name) })
		}
	})
}

func (e *editor) addType(input string) {
	match := typeMatch(input)
	if match == "" || e.pending.Peek() != nil || e.modelsLoading.Peek() {
		return
	}
	if findRule(e.saved.Peek().SubagentModelPolicy.RoleRules, match) != nil {
		e.Toast(e.T("settingsSubagentCustomTypeExists"))
		return
	}
	r := makeRule(match, e.choices().routes.first())
	d := ruleChange(match, nil, &r)
	d.done = func() {
		if e.typeName.Peek() == input {
			e.typeName.Set("")
		}
		e.Toast(e.T("settingsConfigSaved"))
	}
	e.submit(d)
}
