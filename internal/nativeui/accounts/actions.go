package accounts

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

func (v *page) ultraMenu(sub *ui.Menu, e *entry) {
	for i, tier := range []string{model.UltraTier5x, model.UltraTier20x, model.UltraTierAuto} {
		key := []string{"accountsUltraTier5xOption", "accountsUltraTier20xOption", "accountsUltraTierAutoOption"}[i]
		sub.Item(v.T(key)).Checked(e.UltraTier == tier).OnClick(func() { v.applyUltra(e, tier) })
	}
}

func (v *page) applyUltra(e *entry, tier model.UltraTier) {
	svc, id := v.Svc, e.ID
	v.Do("tier:"+id, func() error { return svc.UpdateAccountUltraTier(id, tier) }, func() {
		v.reload()
		msg := "accountsUltraTierSavedNotice"
		if tier == model.UltraTierAuto {
			msg = "accountsUltraTierResetAutoNotice"
		}
		v.Toast(v.T(msg, "email", v.Mask(e.Profile.Email), "tier", tier))
	})
}

func (v *page) setDisabled(e *entry, disabled bool) {
	svc, id := v.Svc, e.ID
	apply := func() {
		v.Do("disabled:"+id, func() error { return svc.SetAccountDisabled(id, disabled) }, v.reload)
	}
	if disabled {
		v.ConfirmDanger(v.T("accountsDisabledDisable"), v.Mask(e.Profile.Email)+"\n\n"+v.T("accountsDisabledConfirm"), v.T("accountsBatchDisableAction"), apply)
		return
	}
	apply()
}

func (v *page) tagMenu(trigger ui.Element) {
	m := trigger.MenuBase(ui.NewSignal(false))
	m.Popup(func(panel ui.Element) {
		d := v.data.Peek()
		if d == nil {
			return
		}
		panel.Scrollbars(false).Style(menuPanel, kit.PopupPanelStyle(), s.Width(272), s.MaxHeight(340))
		total, untagged := 0, 0
		counts := map[string]int{}
		for _, e := range d.accounts {
			if v.tab.Peek() == 1 && !e.hasClaude {
				continue
			}
			total++
			if len(e.Tags) == 0 {
				untagged++
			}
			for _, tag := range e.Tags {
				counts[tag]++
			}
		}
		option := func(label, tag string, untagged bool, count int) {
			selected := v.tag.Peek() == tag && v.untagged.Peek() == untagged
			menuOption(m, label, selected, func() {
				if selected {
					tag, untagged = "", false
				}
				v.tag.Set(tag)
				v.untagged.Set(untagged)
			}).Children(func() { ui.Text(strconv.Itoa(count)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted)) })
		}
		option(v.T("accountsTagAll"), "", false, total)
		option(v.T("accountsTagUntagged"), "", true, untagged)
		if v.Private {
			return
		}
		for _, tag := range d.tags {
			option(oneLine(tag), tag, false, counts[tag])
		}
		ui.Divider()
		v.item(m, "accountsTagManage", func() { kit.Icon("tag", 14) }, v.manageTags)
	}, ui.Placement{Align: s.End, Offset: 5})
}

func (v *page) editTags(e *entry) {
	id := e.ID
	tags := ui.NewSignalFunc(slices.Clone(e.Tags), slices.Equal[[]string])
	query, note := ui.NewSignal(""), ui.NewSignal(value(e.CustomNote))
	var save func()
	v.openDialog(sheetOptions{
		title:    v.T("accountsManageTagsDialogTitle"),
		subtitle: v.Mask(e.Profile.Email),
		icon:     "tag",
		width:    500,
		footer: func(d *sheet) {
			kit.DialogOutlineButton(v.T("commonCancel"), "", d.close)
			kit.DialogPrimaryButton(v.T("commonSave"), "save", func() { save() }).Disabled(func() bool { return v.Busy("tags:" + id) })
		},
	}, func(d *sheet) {
		save = func() {
			selected := append([]string{}, tags.Peek()...)
			if extra := strings.TrimSpace(query.Peek()); extra != "" && !slices.Contains(selected, extra) {
				selected = append(selected, extra)
			}
			v.saveNote(e, strings.TrimSpace(note.Peek()), selected, d.close)
		}
		ui.Column().Style(kit.DialogCardStyle).Children(func() {
			ui.Text(v.T("accountsCurrentTagsLabel")).Style(s.FontSize(12.5), s.FontWeight(s.Semibold))
			ui.TokenField(tags, func() []string { return v.data.Get().tags }).Query(query).Label(v.T("accountsCurrentTagsLabel")).Placeholder(v.T("accountsQuickAddTagPlaceholder"))
			ui.Show(func() bool { return len(v.data.Get().tags) > 0 }, func() {
				kit.Muted(v.T("accountsAvailableTagsLabel"))
				kit.DialogMultiSelect(tags, func() []string { return v.data.Get().tags }, v.T("accountsTagFilter")).Label(v.T("accountsTagFilter")).Style(s.Width(s.Fill))
			})
		})
		ui.Column().Style(kit.DialogCardStyle).Children(func() {
			ui.Text(v.T("accountsCustomNoteLabel")).Style(s.FontSize(12.5), s.FontWeight(s.Semibold))
			ui.TextArea(note).Placeholder(v.T("accountsNoteInputPlaceholder")).Lines(3, 6).OnSubmit(save).Label(v.T("accountsCustomNoteLabel")).Scrollbars(false)
			kit.Muted(v.T("accountsNoteShortcutHint"))
		})
	})
}

func (v *page) deleteNote(e *entry) {
	if strings.TrimSpace(value(e.CustomNote)) != "" {
		v.saveNote(e, "", nil, nil)
	}
}

func (v *page) saveNote(e *entry, text string, tags []string, closeDialog func()) {
	svc, id, email, old := v.Svc, e.ID, e.Profile.Email, value(e.CustomNote)
	deleting := text == "" && strings.TrimSpace(old) != ""
	commit := func() {
		v.Do("tags:"+id, func() error {
			return service.UpdateConfirmedAccountNote(svc, id, email, old, text, tags)
		}, func() {
			if closeDialog != nil {
				closeDialog()
			}
			v.reload()
			if deleting {
				v.noteUndo(id, email, old)
			} else {
				ui.Current().CloseToast(noteUndoToast)
				v.Toast(v.T("accountsTagSaveSuccess"))
			}
		})
	}
	if deleting {
		v.ConfirmDanger(v.T("accountsNoteDeleteAction"), v.Mask(email), v.T("commonDelete"), commit)
	} else {
		commit()
	}
}

const noteUndoToast = "account-note-undo"

func (v *page) noteUndo(id, email, old string) {
	svc := v.Svc
	v.undoToast(noteUndoToast, v.T("accountsNoteDeletedNotice", "email", v.Mask(email)), func() {
		v.Do("tags:"+id, func() error { return service.UpdateConfirmedAccountNote(svc, id, email, "", old, nil) }, func() {
			v.reload()
			v.Toast(v.T("accountsNoteRestoredNotice", "email", v.Mask(email)))
		})
	})
}

func (v *page) undoToast(id, title string, undo func()) {
	c := ui.Current()
	c.CloseToast(id)
	// 悬浮与键盘聚焦不延长短时撤销窗口。
	cancel := c.After(5*time.Second, func() { c.CloseToast(id) })
	c.AddToast(ui.Toast{ID: id, Title: kit.SafeMessage(title), Timeout: -1, OnClose: cancel, Action: v.T("accountsNoteUndoAction"), OnAction: undo})
}

func (v *page) manageTags() {
	v.openDialog(sheetOptions{
		title:    v.T("accountsTagManage"),
		subtitle: v.T("accountsTagManageDesc"),
		icon:     "tag",
		width:    500,
		footer: func(d *sheet) {
			kit.DialogOutlineButton(v.T("commonClose"), "", d.close)
		},
	}, func(d *sheet) {
		svc := v.Svc
		before, text := ui.NewSignal(""), ui.NewSignal("")
		var input ui.Element
		reset := func() { before.Set(""); text.Set("") }
		submit := func() {
			old, name := before.Peek(), strings.TrimSpace(text.Peek())
			if name == "" || name == old {
				return
			}
			if slices.Contains(v.data.Peek().tags, name) {
				v.Toast(v.T("accountsTagExists"))
				return
			}
			v.Do("tag", func() error {
				if old == "" {
					return svc.CreateCustomTag(name)
				}
				return svc.RenameCustomTag(old, name)
			}, func() {
				if old != "" && v.tag.Peek() == old {
					v.tag.Set(name)
				}
				if old == "" {
					v.Toast(v.T("accountsTagAddSuccess"))
				} else {
					v.Toast(v.T("accountsTagRenameSuccess"))
				}
				reset()
				v.reload()
			})
		}
		ui.Row().Style(kit.DialogSoftCardStyle, s.Align(s.Center)).Children(func() {
			ui.TextInput(text).Placeholder(v.T("accountsTagPlaceholder")).OnSubmit(submit).Label(v.T("accountsTagPlaceholder")).Ref(&input).Style(stretch).AutoFocus()
			ui.Show(func() bool { return before.Get() != "" }, func() { kit.DialogOutlineButton(v.T("commonCancel"), "", reset) })
			kit.DialogLabelButton(func() string {
				if before.Get() == "" {
					return v.T("accountsTagAdd")
				}
				return v.T("accountsTagRename")
			}, "", true, submit).Disabled(func() bool {
				return v.Busy("tag") || strings.TrimSpace(text.Get()) == "" || strings.TrimSpace(text.Get()) == before.Get()
			})
		})
		ui.Column().Style(kit.DialogCardStyle, s.Gap(6)).Children(func() {
			ui.Dynamic(func() {
				snap := v.data.Get()
				if len(snap.tags) == 0 {
					kit.Muted(v.T("accountsTagEmptyList"))
					return
				}
				for _, tag := range snap.tags {
					count := strconv.Itoa(snap.tagCounts[tag])
					ui.Row().Style(line, s.Padding(6, 8), s.Radius(8), s.Background(func() s.Color { return kit.Colors().Variant.Alpha(.4) })).Children(func() {
						kit.Icon("tag", 13).Style(s.TextColor(s.Palette.Accent))
						ui.Text(tag).Style(stretch, short, s.FontWeight(s.Medium)).TruncateMiddle().TooltipTruncated()
						ui.Text(count).Style(s.Padding(2, 7), s.Radius(99), s.FontSize(11), s.Background(s.Palette.Accent.Alpha(.12)), s.TextColor(kit.TitleColor))
						kit.DialogQuietButton(v.T("accountsTagRename"), "", func() { before.Set(tag); text.Set(tag); input.Focus() }).Disabled(func() bool { return v.Busy("tag") }).Style(s.Height(28), s.FontSize(12))
						kit.IconButtonSized("trash-2", v.T("accountsTagDelete"), 14, func() {
							v.ConfirmDanger(v.T("accountsTagDelete"), v.T("accountsTagDeleteConfirm", "tag", tag, "count", count), v.T("commonDelete"), func() {
								v.Do("tag", func() error { return svc.DeleteCustomTag(tag) }, func() {
									if before.Peek() == tag {
										reset()
									}
									v.reload()
									v.Toast(v.T("accountsTagDeleteSuccess"))
								})
							})
						}).Disabled(func() bool { return v.Busy("tag") }).Style(s.Size(28), s.TextColor(bad), s.Hover(s.TextColor(bad), s.Background(bad.Alpha(.09))))
					})
				}
			})
		})
	})
}

type hostScan struct {
	running   map[string]bool
	uncertain bool
}

func scanHosts(hosts []model.HostDetailedStatus) *hostScan {
	result := &hostScan{running: map[string]bool{}, uncertain: len(hosts) == 0}
	stopped := map[string]bool{}
	for _, h := range hosts {
		key := model.HostEmailKey(h.Type)
		if h.IsRunning {
			result.running[key] = true
		} else {
			stopped[key] = true
		}
	}
	for k := range stopped {
		if result.running[k] {
			result.uncertain = true
			delete(result.running, k)
		}
	}
	return result
}

func (v *page) switchAccount(e *entry) {
	reauth := e.NeedsAICodeReauth || e.issue == "accountsBadgeExpired"
	v.openDialog(sheetOptions{
		title:    v.T("accountsSwitchDialogTitle"),
		subtitle: v.Mask(e.Profile.Email),
		icon:     "repeat",
		width:    500,
	}, func(d *sheet) {
		if reauth {
			ui.Column().Style(kit.DialogBannerStyle(warn)).Children(func() {
				if e.NeedsAICodeReauth {
					ui.Text(v.T("accountsAICodeHint")).Style(s.FontSize(12.5), s.LineHeight(1.5))
				} else {
					ui.Text(v.T("accountsAnomalyExpiredSuggestion")).Style(s.FontSize(12.5), s.LineHeight(1.5))
				}
			})
			ui.Row().Style(line, s.Justify(s.End), s.PaddingTop(6)).Children(func() {
				kit.DialogOutlineButton(v.T("commonCancel"), "", d.close)
				kit.DialogPrimaryButton(v.T("accountsBrowserReauth"), "log-in", func() { v.authorize(e, false) })
			})
			return
		}
		d.restartOptions(e)
	})
}

var switchRestartHostOrder = []string{model.HostTypeIDE, model.HostTypeApp, model.HostTypeVSCode}

func mergeSwitchRestartHosts(saved []string, running, chosen map[string]bool) []string {
	var next []string
	for _, key := range switchRestartHostOrder {
		on := slices.Contains(saved, key)
		if running[key] {
			on = chosen[key]
		}
		if on {
			next = append(next, key)
		}
	}
	return next
}

func (d *sheet) restartOptions(e *entry) { d.restartOptionsWithScan(e, nil) }

func (d *sheet) restartOptionsWithScan(e *entry, initial *hostScan) {
	svc := d.Svc
	scan := ui.NewSignal(initial)
	checks := map[string]*ui.Signal[bool]{
		model.HostTypeIDE:    ui.NewSignal(slices.Contains(d.Prefs.SwitchRestartHosts, model.HostTypeIDE)),
		model.HostTypeApp:    ui.NewSignal(slices.Contains(d.Prefs.SwitchRestartHosts, model.HostTypeApp)),
		model.HostTypeVSCode: ui.NewSignal(slices.Contains(d.Prefs.SwitchRestartHosts, model.HostTypeVSCode)),
	}
	refresh := func() {
		scan.Set(nil)
		var next *hostScan
		d.Load("switch-hosts", func() error { next = scanHosts(svc.RefreshHosts()); return nil }, func(err error) {
			if d.current() {
				scan.Set(next)
			}
		})
	}
	ui.Row().Style(kit.DialogSoftCardStyle, s.Align(s.Center)).Children(func() {
		kit.Icon("info", 14).Style(s.TextColor(s.Palette.Accent))
		ui.Text(d.T("accountsSwitchHotReloadHint")).Style(stretch, s.FontSize(12), s.LineHeight(1.45), s.TextColor(s.Palette.TextMuted))
	})
	ui.Column().Style(kit.DialogCardStyle).Children(func() {
		ui.Row().Style(line).Children(func() {
			ui.Text(d.T("accountsSwitchRestartTitle")).Style(stretch, s.FontSize(13), s.FontWeight(s.Semibold))
			kit.DialogOutlineButton(d.T("accountsSwitchRefreshHosts"), "refresh-cw", refresh).Style(s.Height(26), s.Padding(0, 8), s.FontSize(11)).Disabled(func() bool { return scan.Get() == nil || d.Busy("switch") })
		})
		ui.Dynamic(func() {
			state := scan.Get()
			if state == nil {
				kit.Muted(d.T("accountsSwitchCheckingHosts"))
				return
			}
			if state.uncertain {
				ui.Text(d.T("accountsSwitchHostCheckFailed")).Style(s.FontSize(12), s.TextColor(warn))
			}
			var count int
			for _, key := range switchRestartHostOrder {
				if state.running[key] {
					kit.Checkbox(checks[key], model.HostDisplayName(key)).Disabled(func() bool { return d.Busy("switch") })
					count++
				}
			}
			if count == 0 && !state.uncertain && !state.running[model.HostTypeCLI] {
				kit.Muted(d.T("accountsSwitchNoRunningApps"))
			}
			if state.running[model.HostTypeCLI] {
				kit.Muted(d.T("accountsSwitchCliManualRestart"))
			}
			active := func(key string) bool { return state.running[key] && checks[key].Get() }
			restart := func() bool {
				return active(model.HostTypeIDE) || active(model.HostTypeApp) || active(model.HostTypeVSCode)
			}
			ui.Show(restart, func() { ui.Text(d.T("accountsSwitchAutoRestartNotice")).Style(s.FontSize(12), s.TextColor(warn)) })
			ui.Show(func() bool { return active(model.HostTypeVSCode) }, func() {
				ui.Text(d.T("accountsSwitchVsCodeRestartNotice")).Style(s.FontSize(12), s.TextColor(warn))
			})
			ui.Row().Style(line, s.Justify(s.End), s.PaddingTop(8)).Children(func() {
				kit.DialogOutlineButton(d.T("commonCancel"), "", d.close)
				kit.DialogLabelButton(func() string {
					if d.Busy("switch") {
						return d.T("accountsSwitching")
					}
					if restart() {
						return d.T("accountsSwitchConfirmRestart")
					}
					return d.T("accountsSwitchConfirm")
				}, "repeat", true, func() {
					chosen := map[string]bool{
						model.HostTypeIDE:    checks[model.HostTypeIDE].Peek(),
						model.HostTypeApp:    checks[model.HostTypeApp].Peek(),
						model.HostTypeVSCode: checks[model.HostTypeVSCode].Peek(),
					}
					if next := mergeSwitchRestartHosts(d.Prefs.SwitchRestartHosts, state.running, chosen); !slices.Equal(d.Prefs.SwitchRestartHosts, next) {
						d.Prefs.SwitchRestartHosts = next
						d.SavePreferences()
					}
					req := model.AccountSwitchRequest{
						TargetAccountID: e.ID,
						ApplyToIDE:      true,
						ApplyToAppCli:   true,
						RestartIDE:      state.running[model.HostTypeIDE] && chosen[model.HostTypeIDE],
						RestartApp:      state.running[model.HostTypeApp] && chosen[model.HostTypeApp],
						RestartVSCode:   state.running[model.HostTypeVSCode] && chosen[model.HostTypeVSCode],
					}
					d.runSwitch(req)
				}).Disabled(func() bool { return d.Busy("switch") })
			})
		})
	})
	if initial == nil {
		refresh()
	}
}

func (d *sheet) runSwitch(req model.AccountSwitchRequest) {
	var report *model.AccountSwitchReport
	svc, failed := d.Svc, errors.New(d.T("accountsHostSwitchFailed"))
	d.switchID.Set(req.TargetAccountID)
	d.Do("switch", func() error {
		var err error
		report, err = svc.SwitchAccount(req)
		if report == nil || err != nil && !report.PrimaryAccountUpdated {
			d.Post(func() { d.report(req.TargetAccountID, failed.Error(), bad, true) })
			return failed
		}
		return nil
	}, func() {
		d.reload()
		d.finishSwitch(req, report)
	})
}
