package sessions

import (
	"cmp"
	"path"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const titleModelKey = "sessions.title.model"

func editableTitle(raw string) string {
	if safeText(raw) != raw {
		return ""
	}
	return raw
}

func (v *screen) renameDialog(panel ui.Element, d *dialog) {
	e := d.items[0]
	v.dialogHeading(panel, "sessionsRenameDialogTitle", 580, v.T("sessionsRenameDialogSubtitle"))
	original := editableTitle(e.Title)
	title := ui.NewSignal(original)
	locked := func() bool {
		text := strings.TrimSpace(title.Get())
		return text == "" || text == strings.TrimSpace(original) || v.editing()
	}
	save := func() {
		if locked() {
			return
		}
		id, name, svc := e.ID, strings.TrimSpace(title.Peek()), v.Svc
		v.write("commonSaving", func() error { return svc.RenameSession(id, name) }, func() {
			if v.action.Peek() == d {
				v.close()
			}
			v.Toast(v.T("sessionsRenameSuccess", "title", clip(safeText(name), 100)))
		})
	}
	ui.ScrollView().Scrollbars(false).Style(s.Width(s.Fill), s.MinHeight(0), s.Gap(16), s.PaddingY(8)).Children(func() {
		ui.Row().Style(line, s.Padding(8, 12), s.Radius(12), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.4)), s.Gap(10)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Padding(2, 8), s.Gap(4), s.Radius(6), s.BorderWidth(1), s.BorderColor(s.Palette.Accent.Alpha(.2)), s.Background(s.Palette.Accent.Alpha(.10)), s.TextColor(kit.TitleColor)).Children(func() {
				kit.Icon("folder", 12)
				ui.Text(path.Base(cmp.Or(e.WorkspaceName, cleanPath(e.WorkspacePath), v.T("sessionsGeneralWorkspace")))).Style(s.MaxWidth(140), s.SingleLine(true), s.FontWeight(s.Semibold))
			})
			ui.Text(v.T("sessionsRenameOriginalLabel", "original", v.title(e))).Style(muted, grow, s.FontSize(12)).Tooltip(v.title(e))
		})
		ui.Column().Style(s.Gap(6)).Children(func() {
			ui.Text(v.T("sessionsRenameInputLabel")).Style(s.FontWeight(s.Semibold))
			ui.Row().Style(line, s.Height(40), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.7)), s.Radius(8), s.PaddingX(8), s.FocusWithin(s.BorderColor(s.Palette.Accent)), feedback).Children(func() {
				field := ui.TextInput(title).Placeholder(v.T("sessionsRenameInputPlaceholder")).OnSubmit(save).Label(v.T("sessionsRenameInputLabel")).Style(grow, s.BorderWidth(0), s.Background(s.Transparent), s.FontSize(14), s.PaddingX(2))
				field.Focus()
				ui.ButtonBase().Style(iconAction).Label(v.T("commonClear")).Tooltip(v.T("commonClear")).Hidden(func() bool { return title.Get() == "" }).OnClick(func() { title.Set(""); field.Focus() }).Children(func() { kit.Icon("x", 14) })
			})
		})
		ui.Column().Style(s.Gap(10), s.Padding(16), s.BorderWidth(1), s.BorderColor(s.Palette.Accent.Alpha(.32)), s.Radius(16), s.Background(s.Palette.Accent.Alpha(.04))).Children(func() { v.suggestions(d, title) })
	})
	ui.Row().Style(kit.DialogActions).Children(func() {
		ui.ButtonBase().Style(plain).Label(v.T("sessionsRenameRestoreOriginal")).Hidden(func() bool { return title.Get() == original }).OnClick(func() { title.Set(original) }).Children(func() { kit.Icon("rotate-ccw", 12); ui.Text(v.T("sessionsRenameRestoreOriginal")) })
		kit.Spacer()
		ui.Button(v.T("commonCancel")).Style(kit.DialogOutlineStyle).OnClick(v.close)
		ui.PrimaryButton(v.T("sessionsRenameConfirm")).Style(kit.DialogPrimaryStyle).Disabled(locked).OnClick(save)
	})
}

func (v *screen) suggestions(d *dialog, title *ui.Signal[string]) {
	svc, id := v.Svc, d.items[0].ID
	choices := ui.NewSignalFunc([]string(nil), nil)
	pending := ui.NewSignal(true)
	issue := ui.NewSignal("")
	generate := func() {
		previous := choices.Peek()
		var candidates []string
		v.Load("sessions.titles", func() error {
			var err error
			candidates, err = svc.GenerateSessionTitles(id, previous)
			return safeError(err)
		}, func(err error) {
			if v.action.Peek() != d {
				return
			}
			pending.Set(false)
			if err != nil {
				issue.Set(err.Error())
				return
			}
			var next []string
			for _, option := range candidates {
				if clean := strings.TrimSpace(editableTitle(option)); clean != "" {
					next = append(next, clean)
				}
			}
			if len(next) == 0 {
				issue.Set(v.T("sessionsAiNoSuggestions"))
				return
			}
			choices.Set(next)
		})
	}
	generate()
	ui.Row().Style(line, s.Gap(6)).Children(func() {
		kit.Icon("sparkles", 14).Style(s.TextColor(s.Palette.Accent))
		ui.Text(func() string {
			if pending.Get() {
				return v.T("sessionsRenameGeneratingHint")
			}
			if n := len(choices.Get()); n > 0 {
				return v.count("sessionsRenameCandidates", n)
			}
			return v.T("sessionsRenameSuggestHint")
		}).Style(grow)
	})
	ui.Show(pending, func() { shimmer(s.Percent(75), 28); shimmer(s.Percent(50), 28) }, func() {
		ui.Dynamic(func() {
			if len(choices.Get()) == 0 {
				return
			}
			for _, candidate := range choices.Get() {
				picked := func() bool { return strings.TrimSpace(title.Get()) == candidate }
				ui.ButtonBase().Label(candidate).Tooltip(candidate).Style(button, s.Width(s.Fill), s.Height(s.Auto), s.MinHeight(34), s.Padding(8, 12), s.Background(surface), s.TextColor(s.Palette.Text), s.Justify(s.Start), chosen(picked)).OnClick(func() { title.Set(candidate) }).Children(func() {
					ui.Text(candidate).Style(grow)
					ui.Show(picked, func() { kit.Icon("check", 15) })
				})
			}
		})
	})
	v.titleModels(d, pending, issue, func() {
		label := func() string {
			if pending.Get() {
				return v.T("sessionsRenameGenerating")
			}
			if len(choices.Get()) > 0 {
				return v.T("sessionsRenameMore")
			}
			return v.T("sessionsRenameGenerate")
		}
		ui.ButtonBase().Label(label).Style(button, s.Background(s.Palette.Accent.Alpha(.1)), s.TextColor(kit.TitleColor), s.BorderColor(s.Palette.Accent.Alpha(.35))).Disabled(func() bool { return pending.Get() || v.Busy(titleModelKey) }).OnClick(func() { issue.Set(""); pending.Set(true); generate() }).Children(func() {
			ui.Show(pending, func() { kit.Icon("refresh-cw", 12).Style(spin()) }, func() { kit.Icon("refresh-cw", 12) })
			ui.Text(label).Style(s.SingleLine(true))
		})
	})
	ui.Show(func() bool { return issue.Get() != "" }, func() { ui.Text(issue).Style(s.MaxLines(3), s.TextColor(warnText)).Tooltip(issue) })
}

func (v *screen) titleModels(d *dialog, pending *ui.Signal[bool], issue *ui.Signal[string], renderButton func()) {
	svc := v.Svc
	var options []model.TitleModelOption
	var current string
	loaded, active := ui.NewSignal(false), ui.NewSignal("")
	v.Load("sessions.models", func() error {
		options = svc.GetAiTitleModelOptions()
		current = strings.TrimSpace(svc.GetConfig().AITitleModel)
		return nil
	}, func(err error) {
		if v.action.Peek() != d {
			return
		}
		if err != nil {
			issue.Set(v.T("composerHudOptimizeModelListUnavailable"))
		}
		active.Set(current)
		loaded.Set(true)
	})
	names := make(map[string]string)
	ui.Row().Style(line).Children(func() {
		ui.Show(loaded, func() {
			var ids []string
			for _, m := range options {
				if m.ID == "" {
					continue
				}
				label := cmp.Or(m.DisplayName, m.ID)
				group := strings.TrimSpace(m.GroupName)
				showGroup := group != "" && !strings.EqualFold(group, strings.TrimSpace(label))
				if m.VariantLabel != "" {
					label += " (" + m.VariantLabel + ")"
				}
				if m.IsDefault && names[""] == "" {
					ids = append([]string{""}, ids...)
					names[""] = v.T("composerHudOptimizeModelDefault", "model", safeText(label))
				}
				if _, ok := names[m.ID]; ok {
					continue
				}
				if showGroup {
					label = group + " · " + label
				}
				ids = append(ids, m.ID)
				names[m.ID] = safeText(label)
			}
			ui.ButtonBase().Style(button, s.Width(248), s.NoShrink(false), s.MinWidth(100)).Children(func() {
				kit.Icon("sparkles", 12).Style(s.TextColor(s.Palette.Accent))
				ui.Text(func() string {
					if len(ids) == 0 {
						return v.T("composerHudOptimizeModelEmpty")
					}
					return cmp.Or(names[active.Get()], v.T("composerHudOptimizeModelChoose"))
				}).Style(grow, s.SingleLine(true)).TooltipTruncated()
				kit.Icon("chevron-down", 12)
			}).Label(v.T("composerHudOptimizeModelChoose")).Disabled(func() bool { return len(ids) == 0 || pending.Get() || v.Busy(titleModelKey) }).Menu(func(m *ui.Menu) {
				for _, id := range ids {
					m.Item(names[id]).Checked(active.Peek() == id).OnClick(func() {
						if id == active.Peek() {
							return
						}
						v.Do(titleModelKey, func() error { return safeError(svc.UpdateAiTitleModel(id)) }, func() { active.Set(id); issue.Set("") })
					})
				}
			})
		}, func() {
			ui.ButtonBase().Style(button, s.Width(248), s.NoShrink(false), s.MinWidth(100)).Label(v.T("composerHudOptimizeModelChoose")).Disabled(true).Children(func() {
				kit.Icon("sparkles", 12)
				ui.Text(v.T("composerHudOptimizeModelChoose")).Style(grow, s.SingleLine(true))
				kit.Icon("chevron-down", 12)
			})
		})
		renderButton()
	})
	ui.Show(func() bool { return loaded.Get() && names[active.Get()] == "" }, func() {
		ui.Text(func() string {
			if active.Get() == "" {
				return v.T("composerHudOptimizeModelNoDefault")
			}
			return v.T("composerHudOptimizeModelUnavailable", "model", safeText(active.Get()))
		}).Style(s.FontSize(12), s.TextColor(warnText), s.Width(s.Fill))
	})
}
