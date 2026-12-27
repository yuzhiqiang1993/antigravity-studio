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

func (v *page) remove(e *entry) {
	svc, id := v.Svc, e.ID
	title := v.T("accountsDeleteConfirmTitle")
	detail := v.T("accountsDeleteConfirmMsg", "email", v.Mask(e.Profile.Email))
	if e.login != "" {
		title = v.T("accountsDeleteActiveHostTitle")
		detail += "\n\n" + v.T("accountsDeleteActiveHostWarning", "hosts", e.login)
	}
	v.Confirm(title, detail, func() {
		v.Do("remove:"+id, func() error { return svc.DeleteAccount(id) }, func() { v.reload(); v.Toast(v.T("noticeAccountRemoved")) })
	})
}

func (v *page) clean() {
	confirmed := make(map[string]string)
	var names []string
	for _, e := range v.data.Peek().accounts {
		if !e.IsActive && (e.Status == model.AccountStatusError || e.Status == model.AccountStatusExpired || !e.HasUsableCredential && !e.HasRefreshToken) {
			confirmed[e.ID] = e.Profile.Email
			names = append(names, v.Mask(e.Profile.Email))
		}
	}
	if len(names) == 0 {
		v.Toast(v.T("noticeCleanAccountsNone"))
		return
	}
	detail := v.T("accountsPoolQuotaSampleCount", "count", strconv.Itoa(len(names))) + "\n" + strings.Join(names[:min(len(names), 6)], "\n")
	if len(names) > 6 {
		detail += "\n…"
	}
	svc := v.Svc
	v.Confirm(v.T("accountsCleanInvalidMenu"), detail, func() {
		var count int
		v.Do("clean", func() error { var err error; count, err = service.CleanConfirmedAccounts(svc, confirmed); return err }, func() { v.reload(); v.Toast(v.T("noticeCleanAccountsSuccess", "count", strconv.Itoa(count))) })
	})
}

func (v *page) syncAuth(e *entry, d *sheet) {
	svc, id := v.Svc, e.ID
	failure := errors.New(v.T("accountsSyncHostAuthFailed"))
	v.Confirm(v.T("accountsSyncHostAuth"), v.Mask(e.Profile.Email), func() {
		v.Do("sync:"+id, func() error {
			if svc.SyncHostAuthorization(id) != nil {
				return failure
			}
			return nil
		}, func() {
			if d != nil {
				d.close()
			}
			v.Toast(v.T("accountsSyncHostAuthDone"))
			v.reload()
		})
	})
}

func (v *page) tagMenu(trigger ui.Element) {
	m := trigger.MenuBase(ui.NewSignal(false))
	m.Popup(func(panel ui.Element) {
		d := v.data.Peek()
		if d == nil {
			return
		}
		panel.Scrollbars(false).Style(menuPanel, s.Width(220))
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
	v.open("accountsManageTagsDialogTitle", func(d *sheet) {
		id := e.ID
		tags := ui.NewSignalFunc(slices.Clone(e.Tags), slices.Equal[[]string])
		query, note := ui.NewSignal(""), ui.NewSignal(value(e.CustomNote))
		kit.Heading(v.Mask(e.Profile.Email))
		ui.TokenField(tags, func() []string { return v.data.Get().tags }).Query(query).Label(v.T("accountsCurrentTagsLabel")).Placeholder(v.T("accountsQuickAddTagPlaceholder"))
		ui.Show(func() bool { return len(v.data.Get().tags) > 0 }, func() {
			kit.Muted(v.T("accountsAvailableTagsLabel"))
			ui.MultiSelect(tags, func() []string { return v.data.Get().tags }).Label(v.T("accountsTagFilter"))
		})
		ui.Text(v.T("accountsCustomNoteLabel"))
		save := func() {
			selected := append([]string{}, tags.Peek()...)
			if extra := strings.TrimSpace(query.Peek()); extra != "" && !slices.Contains(selected, extra) {
				selected = append(selected, extra)
			}
			v.saveNote(e, strings.TrimSpace(note.Peek()), selected, d.close)
		}
		ui.TextArea(note).Placeholder(v.T("accountsNoteInputPlaceholder")).Lines(3, 6).OnSubmit(save).Scrollbars(false)
		kit.Muted(v.T("accountsNoteShortcutHint"))
		d.footer(v.T("commonSave"), func() bool { return v.Busy("tags:" + id) }, save)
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
		v.Confirm(v.T("accountsNoteDeleteAction"), v.Mask(email), commit)
	} else {
		commit()
	}
}

const noteUndoToast = "account-note-undo"

func (v *page) noteUndo(id, email, old string) {
	c, svc := ui.Current(), v.Svc
	c.CloseToast(noteUndoToast)
	// MyGo 默认在悬浮或聚焦时暂停倒计时，撤销窗口按旧版固定为五秒。
	cancel := c.After(5*time.Second, func() { c.CloseToast(noteUndoToast) })
	c.AddToast(ui.Toast{
		ID: noteUndoToast, Title: kit.SafeMessage(v.T("accountsNoteDeletedNotice", "email", v.Mask(email))),
		Timeout: -1, OnClose: cancel, Action: v.T("accountsNoteUndoAction"), OnAction: func() {
			v.Do("tags:"+id, func() error { return service.UpdateConfirmedAccountNote(svc, id, email, "", old, nil) }, func() {
				v.reload()
				v.Toast(v.T("accountsNoteRestoredNotice", "email", v.Mask(email)))
			})
		},
	})
}

func (v *page) manageTags() {
	v.open("accountsTagManage", func(d *sheet) {
		svc := v.Svc
		kit.Muted(v.T("accountsTagManageDesc"))
		before, text := ui.NewSignal(""), ui.NewSignal("")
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
		kit.Toolbar(func() {
			ui.TextInput(text).Placeholder(v.T("accountsTagPlaceholder")).OnSubmit(submit).Style(stretch)
			ui.Show(func() bool { return before.Get() != "" }, func() { ui.Button(v.T("commonCancel")).OnClick(reset) })
			ui.PrimaryButton(func() string {
				if before.Get() == "" {
					return v.T("accountsTagAdd")
				}
				return v.T("accountsTagRename")
			}).Disabled(func() bool { return v.Busy("tag") || strings.TrimSpace(text.Get()) == "" }).OnClick(submit)
		})
		ui.Dynamic(func() {
			snap := v.data.Get()
			if len(snap.tags) == 0 {
				kit.Muted(v.T("accountsTagEmptyList"))
			}
			for _, tag := range snap.tags {
				count := strconv.Itoa(snap.tagCounts[tag])
				ui.Row().Style(line).Children(func() {
					ui.Text(tag).Style(stretch, short)
					ui.Badge(count)
					ui.Button(v.T("accountsTagRename")).OnClick(func() { before.Set(tag); text.Set(tag) })
					ui.Button(v.T("commonDelete")).Style(s.TextColor(s.Palette.Danger)).OnClick(func() {
						v.Confirm(v.T("accountsTagDelete"), v.T("accountsTagDeleteConfirm", "tag", tag, "count", count), func() {
							v.Do("tag", func() error { return svc.DeleteCustomTag(tag) }, func() {
								if before.Peek() == tag {
									reset()
								}
								v.reload()
								v.Toast(v.T("accountsTagDeleteSuccess"))
							})
						})
					})
				})
			}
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
	v.open("accountsSwitchDialogTitle", func(d *sheet) {
		kit.Heading(v.Mask(e.Profile.Email))
		if e.NeedsAICodeReauth || e.issue == "accountsBadgeExpired" {
			if e.NeedsAICodeReauth {
				ui.Text(v.T("accountsAICodeHint"))
			} else {
				ui.Text(v.T("accountsAnomalyExpiredSuggestion"))
			}
			kit.Toolbar(func() {
				ui.Button(v.T("accountsSyncHostAuth")).Disabled(func() bool { return v.Busy("sync:" + e.ID) }).OnClick(func() { v.syncAuth(e, d) })
				ui.PrimaryButton(v.T("accountsBrowserReauth")).OnClick(func() { v.authorize(e, false) })
			})
			return
		}
		d.restartOptions(e)
	})
}

func (d *sheet) restartOptions(e *entry) {
	svc := d.Svc
	scan := ui.NewSignal[*hostScan](nil)
	refresh := func() {
		scan.Set(nil)
		var next *hostScan
		d.Load("switch-hosts", func() error { next = scanHosts(svc.RefreshHosts()); return nil }, func(err error) {
			if d.current() {
				scan.Set(next)
			}
		})
	}
	kit.Muted(d.T("accountsSwitchHotReloadHint"))
	kit.Toolbar(func() {
		ui.Text(d.T("accountsSwitchRestartTitle")).Style(stretch)
		ui.Button(d.T("accountsSwitchRefreshHosts")).Disabled(func() bool { return scan.Get() == nil || d.Busy("switch") }).OnClick(refresh)
	})
	ui.Dynamic(func() {
		state := scan.Get()
		if state == nil {
			kit.Muted(d.T("accountsSwitchCheckingHosts"))
			return
		}
		if state.uncertain {
			ui.Text(d.T("accountsSwitchHostCheckFailed")).Style(s.TextColor(s.Palette.Warning))
		}
		ide, app, code := ui.NewSignal(false), ui.NewSignal(false), ui.NewSignal(false)
		var count int
		for i, key := range []string{model.HostTypeIDE, model.HostTypeApp, model.HostTypeVSCode} {
			if state.running[key] {
				ui.Checkbox([]*ui.Signal[bool]{ide, app, code}[i], model.HostDisplayName(key))
				count++
			}
		}
		if count > 0 {
			kit.Muted(d.T("accountsSwitchAutoRestartNotice"))
		} else if !state.uncertain && !state.running[model.HostTypeCLI] {
			kit.Muted(d.T("accountsSwitchNoRunningApps"))
		}
		if state.running[model.HostTypeCLI] {
			kit.Muted(d.T("accountsSwitchCliManualRestart"))
		}
		ui.Show(code, func() { ui.Text(d.T("accountsSwitchVsCodeRestartNotice")).Style(s.TextColor(s.Palette.Warning)) })
		restart := func() bool { return ide.Get() || app.Get() || code.Get() }
		ui.Row().Style(line, s.Justify(s.End)).Children(func() {
			ui.Button(d.T("commonCancel")).OnClick(d.close)
			ui.PrimaryButton(func() string {
				if d.Busy("switch") {
					return d.T("accountsSwitching")
				}
				if restart() {
					return d.T("accountsSwitchConfirmRestart")
				}
				return d.T("accountsSwitchConfirm")
			}).Disabled(func() bool { return d.Busy("switch") }).OnClick(func() {
				req := model.AccountSwitchRequest{TargetAccountID: e.ID, ApplyToIDE: true, ApplyToAppCli: true, RestartIDE: ide.Peek(), RestartApp: app.Peek(), RestartVSCode: code.Peek()}
				if req.RestartApp || req.RestartIDE || req.RestartVSCode {
					d.Confirm(d.T("accountsSwitchConfirmRestart"), d.T("accountsSwitchAutoRestartNotice"), func() { d.runSwitch(req) })
				} else {
					d.runSwitch(req)
				}
			})
		})
	})
	refresh()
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
		if report.OverallStatus == model.SwitchOverallSuccess && report.PrimaryAccountUpdated {
			d.close()
			d.report(req.TargetAccountID, d.T("accountsHostSwitchSuccess"), good, true)
			d.Toast(d.T("accountsHostSwitchSuccess"))
			return
		}
		msg := d.T("noticeSwitchPartial")
		if !report.PrimaryAccountUpdated {
			msg = d.T("accountsSwitchPrimaryNotUpdated")
		}
		d.report(req.TargetAccountID, msg, warn, true)
		if !d.current() {
			d.Toast(msg)
			return
		}
		d.open("accountsSwitchDialogTitle", func(r *sheet) {
			ui.Text(msg).Style(s.TextColor(s.Palette.Warning))
			for _, key := range []string{"shared_file", "system", model.HostTypeIDE, model.HostTypeApp, model.HostTypeCLI, model.HostTypeExtension} {
				status := report.Targets[key].Status
				if status != model.SwitchTargetFailed && status != model.SwitchTargetPendingRestart {
					continue
				}
				if key == "system" || key == "shared_file" {
					ui.Text(d.T("accountsSwitchSharedFailed"))
					continue
				}
				text := d.T("accountsHostSwitchFailed")
				if status == model.SwitchTargetPendingRestart {
					text = d.T("hostRestartRequiredLabel")
				}
				ui.Text(model.HostDisplayName(key) + " · " + text)
			}
			ui.Button(r.T("commonClose")).OnClick(r.close)
		})
	})
}
