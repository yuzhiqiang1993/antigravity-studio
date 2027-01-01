package accounts

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func (v *page) isBatchSelected(id string) bool {
	return v.batch.Get() && v.selected.Get()[id]
}

func (v *page) toggleBatchSelect(id string) {
	next := maps.Clone(v.selected.Peek())
	if next == nil {
		next = make(map[string]bool)
	}
	if next[id] {
		delete(next, id)
	} else {
		next[id] = true
	}
	v.selected.Set(next)
}

func (v *page) exitBatchMode() {
	v.batch.Set(false)
	v.selected.Set(map[string]bool{})
}

func (v *page) selectedEntries() []*entry {
	chosen := v.selected.Peek()
	if len(chosen) == 0 {
		return nil
	}
	d := v.data.Peek()
	if d == nil {
		return nil
	}
	var out []*entry
	for _, e := range d.accounts {
		if chosen[e.ID] {
			out = append(out, e)
		}
	}
	return out
}

func (v *page) batchButton(expanded func() bool) {
	label := func() string {
		if v.batch.Get() {
			return v.T("accountsBatchModeExit")
		}
		return v.T("accountsBatchModeBtn")
	}
	ui.ButtonBase().Group().Style(
		toolStyle, s.Height(32), s.Padding(0), s.MinWidth(30), s.BorderWidth(1), s.BorderColor(s.Transparent),
		s.When(expanded, s.Padding(0, 8)),
		s.When(v.batch, s.TextColor(s.Palette.Accent), s.Background(s.Palette.Accent.Alpha(.12)), s.BorderColor(s.Palette.Accent.Alpha(.38))),
	).Label(label).Tooltip(label).Disabled(func() bool {
		d := v.data.Get()
		return v.Private || !v.batch.Get() && (d == nil || len(d.accounts) == 0)
	}).OnClick(func() {
		if v.batch.Peek() {
			v.exitBatchMode()
		} else {
			v.batch.Set(true)
			v.selected.Set(map[string]bool{})
		}
	}).Children(func() {
		ui.Show(v.batch, func() { kit.Icon("x", 15) }, func() { actionIcon(kit.Icon("list-checks", 15)) })
		ui.Show(expanded, func() { ui.Text(label).Style(s.SingleLine(true)) })
	})
}

func (v *page) batchCardCheck(e *entry, label string, text s.Attr) {
	checked := func() bool { return v.selected.Get()[e.ID] }
	ui.ButtonBase().Group().Role(ui.RoleCheckBox).Checked(checked).Label(label).Tooltip(label).
		Style(stretch, s.Height(26), s.Gap(6), s.Radius(6), s.Align(s.Center), s.Justify(s.Start), s.Cursor(s.CursorPointer),
			s.Hover(s.Background(s.Palette.Accent.Alpha(.08))), s.FocusVisible(s.Background(s.Palette.Accent.Alpha(.12)))).
		OnClick(func() { v.toggleBatchSelect(e.ID) }).Children(func() {
		kit.CheckMark(checked)
		accountAddress(label, text)
	})
}

// 筛选不清空勾选。展开时固定列表，取消勾选后仍能在原位恢复。
func (v *page) batchSummary(count func() int) {
	open := ui.NewSignal(false)
	label := func() string { return v.T("accountsBatchSelectedCount", "count", strconv.Itoa(count())) }
	trigger := ui.ButtonBase().Label(label).Expanded(open).Disabled(func() bool { return !open.Get() && count() == 0 }).DimDisabled(false).
		Style(toolStyle, s.Gap(5), s.TextColor(kit.TitleColor), s.FontWeight(s.Semibold)).OnClick(func() { open.Set(!open.Peek()) }).Children(func() {
		ui.Text(label).Style(s.SingleLine(true))
		kit.Icon("chevron-down", 12)
	})
	ui.Popover(trigger, open, func(panel ui.Element) {
		panel.Style(kit.PopupPanelStyle(), s.Width(350), s.MaxWidth(s.Percent(90)), s.MaxHeight(270), s.Overflow(s.Scroll), s.Gap(2)).Scrollbars(false)
		for _, e := range v.selectedEntries() {
			ui.Row().Style(line, s.Padding(1, 6)).Children(func() {
				v.batchCardCheck(e, v.Mask(e.Profile.Email), s.Of(short, s.MinWidth(0), s.Shrink(1)))
			})
		}
	}, ui.Placement{Align: s.Start, Offset: 5, SwallowOutside: true})
}

func (v *page) batchBar() {
	ui.Show(v.batch, func() {
		busy := func() bool { return v.Busy("batch") || v.Busy("account-pool") }
		type selection struct{ enabled, disabled int }
		chosen := ui.NewMemo(func() selection {
			var n selection
			selected := v.selected.Get()
			d := v.data.Get()
			if d == nil {
				return n
			}
			for _, e := range d.accounts {
				if selected[e.ID] {
					if e.Disabled {
						n.disabled++
					} else {
						n.enabled++
					}
				}
			}
			return n
		})
		count := func() int { n := chosen.Get(); return n.enabled + n.disabled }
		hasSel := func() bool { return count() > 0 && !busy() }
		ui.Row().Style(noticeStyle, s.Wrap(true), s.Gap(6), s.Padding(7, 10)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(2)).Children(func() {
				v.batchSummary(count)
				kit.DialogQuietButton(v.T("accountsBatchSelectAll"), "", v.selectAllVisible).Disabled(func() bool { return busy() || len(v.visible.Get()) == 0 }).Style(s.FontSize(12), s.TextColor(kit.TitleColor))
				kit.DialogQuietButton(v.T("accountsBatchClearSelection"), "", func() { v.selected.Set(nil) }).Disabled(func() bool { return !hasSel() }).Style(s.FontSize(12))
			})
			ui.Row().Style(s.Grow(1), s.MaxWidth(s.Fill), s.Align(s.Center), s.Justify(s.End), s.Wrap(true), s.Gap(6)).Children(func() {
				v.batchActionBtn("accountsCompare", "columns-2", func() bool { return hasSel() && count() <= 2 && len(v.data.Get().accounts) > 1 }, func() { v.compare(v.selectedEntries()) }).Style(s.When(func() bool { return count() == 2 }, s.BorderColor(s.Palette.Accent), s.Background(s.Palette.Accent.Alpha(.13)), s.FontWeight(s.Semibold)))
				v.batchActionBtn("accountsBatchRefreshAction", "refresh-cw", func() bool { return chosen.Get().enabled > 0 && !busy() }, v.batchRefresh)
				v.batchActionBtn("accountsBatchTagsAction", "tag", hasSel, v.batchTagsDialog)
				ui.Row().Style(s.Gap(4)).Children(func() {
					v.batchActionBtn("accountsBatchPoolAddAction", "plus", hasSel, func() { v.batchPoolMembership(true) })
					v.batchActionBtn("accountsBatchPoolRemoveAction", "minus", hasSel, func() { v.batchPoolMembership(false) })
				})
				ui.Row().Style(s.Gap(4)).Children(func() {
					v.batchActionBtn("accountsBatchEnableAction", "check", func() bool { return chosen.Get().disabled > 0 && !busy() }, func() { v.batchSetDisabled(false) })
					v.batchActionBtn("accountsBatchDisableAction", "ban", func() bool { return chosen.Get().enabled > 0 && !busy() }, func() { v.batchSetDisabled(true) }).Style(s.TextColor(bad), s.Hover(s.Background(bad.Alpha(.09)), s.BorderColor(bad.Alpha(.35))))
				})
			})
		})
	})
}

func (v *page) batchActionBtn(key, icon string, enabled func() bool, click func()) ui.Element {
	return kit.DialogOutlineButton(v.T(key), icon, click).Disabled(func() bool { return !enabled() }).Style(s.Height(28), s.Padding(0, 8), s.Radius(7), s.Gap(4), s.FontSize(12))
}

func (v *page) selectAllVisible() {
	rows := v.visible.Peek()
	next := make(map[string]bool, len(rows))
	for _, e := range rows {
		next[e.ID] = true
	}
	v.selected.Set(next)
}

func (v *page) batchRefresh() {
	items := v.selectedEntries()
	if len(items) == 0 {
		return
	}
	svc := v.Svc
	var okCount, skipFail int
	v.Do("batch", func() error {
		for _, e := range items {
			if e.Disabled {
				skipFail++
				continue
			}
			res, err := svc.RefreshAccountQuotaWithOptions(e.ID, false)
			if err != nil || res == nil || !res.Success || res.Skipped {
				skipFail++
				continue
			}
			okCount++
		}
		return nil
	}, func() {
		v.reload()
		v.Toast(v.T("accountsBatchResultToast", "success", strconv.Itoa(okCount), "failed", strconv.Itoa(skipFail)))
	})
}

func (v *page) batchSetDisabled(disabled bool) {
	items := v.selectedEntries()
	if len(items) == 0 {
		return
	}
	var targets []store.AccountTarget
	var names []string
	for _, e := range items {
		if e.Disabled != disabled {
			targets = append(targets, store.TargetForAccount(e.AccountInfo))
			names = append(names, v.Mask(e.Profile.Email))
		}
	}
	svc, selected := v.Svc, len(items)
	run := func() {
		var change store.AvailabilityChange
		v.Do("batch", func() error {
			var err error
			change, err = service.SetConfirmedAccountsDisabled(svc, targets, disabled)
			return err
		}, func() {
			v.reload()
			count := len(change.IDs())
			title := v.T("accountsBatchResultToast", "success", strconv.Itoa(count), "failed", strconv.Itoa(selected-count))
			if !disabled || count == 0 {
				v.Toast(title)
				return
			}
			v.undoToast("account-disable-undo", title, func() {
				var restored int
				v.Do("batch-undo", func() error {
					var err error
					restored, err = service.UndoAccountDisable(svc, change)
					return err
				}, func() {
					v.reload()
					v.Toast(v.T("accountsBatchUndoResult", "success", strconv.Itoa(restored), "skipped", strconv.Itoa(count-restored)))
				})
			})
		})
	}
	if disabled && len(targets) > 0 {
		body := v.T("accountsBatchDisableConfirm", "count", strconv.Itoa(len(targets))) + "\n" + v.T("accountsBatchUndoHint")
		v.confirmBatch(v.T("accountsDisabledDisable"), body, v.T("commonConfirm"), names, run)
		return
	}
	run()
}

func (v *page) confirmBatch(title, detail, label string, names []string, apply func()) {
	v.openDialog(sheetOptions{title: title, icon: "triangle-alert", iconColor: bad, width: 500, footer: func(d *sheet) {
		kit.DialogOutlineButton(v.T("commonCancel"), "", d.close).AutoFocus()
		kit.DialogDangerButton(label, "", func() {
			if d.current() {
				d.close()
				apply()
			}
		})
	}}, func(d *sheet) {
		ui.Text(detail).Style(s.FontSize(13), s.LineHeight(1.55))
		accountNames(names)
	})
}

func (v *page) batchPoolMembership(include bool) {
	items := v.selectedEntries()
	d := v.data.Peek()
	if len(items) == 0 || d == nil {
		return
	}
	excluded := make(map[string]bool, len(d.relay.ExcludedAccountIDs))
	for _, raw := range d.relay.ExcludedAccountIDs {
		if key := norm(raw); key != "" {
			excluded[key] = true
		}
	}
	var updated, skipped int
	var removed []string
	var expected []store.AccountTarget
	for _, e := range items {
		idKey, emailKey := norm(e.ID), norm(e.Profile.Email)
		if include {
			if e.Disabled || e.issue != "" {
				skipped++
				continue
			}
			if excluded[idKey] || excluded[emailKey] {
				delete(excluded, idKey)
				delete(excluded, emailKey)
				updated++
			} else {
				skipped++
			}
		} else {
			if !excluded[idKey] && !excluded[emailKey] {
				excluded[idKey] = true
				removed = append(removed, v.Mask(e.Profile.Email))
				expected = append(expected, store.TargetForAccount(e.AccountInfo))
				updated++
			} else {
				skipped++
			}
		}
	}
	if updated == 0 {
		v.Toast(v.T("accountsBatchResultToast", "success", "0", "failed", strconv.Itoa(skipped)))
		return
	}
	nextList := make([]string, 0, len(excluded))
	for k := range excluded {
		nextList = append(nextList, k)
	}
	slices.Sort(nextList)
	nextCfg := d.relay
	nextCfg.ExcludedAccountIDs = nextList
	apply := func() {
		// 移除账号本身不一定改变调度配置版本，确认时另行核对原名单。
		if len(expected) > 0 {
			live := v.data.Peek()
			seen := make(map[store.AccountTarget]bool)
			if live != nil {
				for _, a := range live.accounts {
					seen[store.TargetForAccount(a.AccountInfo)] = true
				}
			}
			for _, a := range expected {
				if !seen[a] {
					v.Toast(v.T("accountsRelayConfigStale"))
					return
				}
			}
		}
		v.savePool(d, nextCfg, func() {
			v.Toast(v.T("accountsBatchResultToast", "success", strconv.Itoa(updated), "failed", strconv.Itoa(skipped)))
		})
	}
	if !include {
		label := v.T("accountsBatchPoolRemoveAction")
		v.confirmBatch(label, v.T("accountsBatchSelectedCount", "count", strconv.Itoa(updated)), label, removed, apply)
		return
	}
	apply()
}

func (v *page) batchTagsDialog() {
	confirmed := make(map[string]string)
	for _, e := range v.selectedEntries() {
		confirmed[e.ID] = e.Profile.Email
	}
	if len(confirmed) == 0 {
		return
	}
	mode := ui.NewSignal(0) // 0=add, 1=remove
	tags := ui.NewSignalFunc([]string{}, slices.Equal[[]string])
	query := ui.NewSignal("")
	submit := func(d *sheet) {
		chosen := slices.Clone(tags.Peek())
		if extra := strings.TrimSpace(query.Peek()); extra != "" && !slices.Contains(chosen, extra) {
			chosen = append(chosen, extra)
		}
		if len(chosen) == 0 {
			return
		}
		svc, removing := v.Svc, mode.Peek() == 1
		var changed int
		d.Do("batch", func() error {
			var err error
			changed, err = svc.BatchUpdateAccountTags(confirmed, chosen, removing)
			return err
		}, func() {
			d.saved(v.T("accountsBatchResultToast", "success", strconv.Itoa(changed), "failed", strconv.Itoa(len(confirmed)-changed)))
		})
	}
	v.openDialog(sheetOptions{
		title:    v.T("accountsBatchTagsDialogTitle"),
		subtitle: v.T("accountsBatchSelectedCount", "count", strconv.Itoa(len(confirmed))),
		icon:     "tag",
		width:    480,
		footer: func(d *sheet) {
			kit.DialogOutlineButton(v.T("commonCancel"), "", d.close)
			kit.DialogPrimaryButton(v.T("commonSave"), "save", func() { submit(d) }).Disabled(func() bool {
				return d.Busy("batch") || len(tags.Get()) == 0 && strings.TrimSpace(query.Get()) == ""
			})
		},
	}, func(d *sheet) {
		bar := kit.Segmented(mode, v.T("accountsBatchTagsAddMode"), v.T("accountsBatchTagsRemoveMode")).FillEqually()
		bar.Style(s.Height(30), s.Padding(2))
		ui.Column().Style(kit.DialogCardStyle).Children(func() {
			ui.TokenField(tags, func() []string { return v.data.Get().tags }).Query(query).Label(v.T("accountsCurrentTagsLabel")).Placeholder(v.T("accountsQuickAddTagPlaceholder"))
			ui.Show(func() bool { return len(v.data.Get().tags) > 0 }, func() {
				kit.DialogMultiSelect(tags, func() []string { return v.data.Get().tags }, v.T("accountsTagFilter")).Label(v.T("accountsTagFilter")).Style(s.Width(s.Fill))
			})
		})
	})
}

func formatPoolUSD(usd float64) string {
	switch {
	case usd >= 100:
		return fmt.Sprintf("$%.0f", usd)
	case usd >= 10:
		return fmt.Sprintf("$%.1f", usd)
	default:
		return fmt.Sprintf("$%.2f", usd)
	}
}

func formatPoolETA(sec int64) string {
	if sec < 3600 {
		return fmt.Sprintf("~%dm", max(1, sec/60))
	}
	hours := sec / 3600
	mins := (sec % 3600) / 60
	if hours < 24 {
		if mins == 0 {
			return fmt.Sprintf("~%dh", hours)
		}
		return fmt.Sprintf("~%dh %dm", hours, mins)
	}
	days := hours / 24
	remHours := hours % 24
	if remHours == 0 {
		return fmt.Sprintf("~%dd", days)
	}
	return fmt.Sprintf("~%dd %dh", days, remHours)
}
