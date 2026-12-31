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
		return v.Private || d == nil || len(d.accounts) == 0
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

func (v *page) batchCardCheck(e *entry) {
	ui.Show(v.batch, func() {
		checked := func() bool { return v.selected.Get()[e.ID] }
		ui.ButtonBase().Role(ui.RoleCheckBox).Checked(checked).Label(v.Mask(e.Profile.Email)).
			Style(s.Size(20), s.Radius(6), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Hover(s.Background(s.Palette.Text.Alpha(.06)))).
			OnClick(func() { v.toggleBatchSelect(e.ID) }).Children(func() { kit.CheckMark(checked) })
	})
}

func (v *page) batchBar() {
	ui.Show(v.batch, func() {
		busy := func() bool { return v.Busy("batch") || v.Busy("account-pool") }
		count := func() int { return len(v.selected.Get()) }
		hasSel := func() bool { return count() > 0 && !busy() }
		ui.Row().Style(noticeStyle, s.Wrap(true), s.Gap(8), s.Padding(8, 12)).Children(func() {
			ui.Text(func() string {
				return v.T("accountsBatchSelectedCount", "count", strconv.Itoa(count()))
			}).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(kit.TitleColor))
			ui.ButtonBase().Style(linkStyle).Label(v.T("accountsBatchSelectAll")).Disabled(busy).OnClick(v.selectAllVisible).Children(func() {
				ui.Text(v.T("accountsBatchSelectAll"))
			})
			ui.ButtonBase().Style(linkStyle).Label(v.T("accountsBatchClearSelection")).Disabled(func() bool { return !hasSel() }).OnClick(func() {
				v.selected.Set(map[string]bool{})
			}).Children(func() { ui.Text(v.T("accountsBatchClearSelection")) })
			kit.Spacer()
			v.batchActionBtn("accountsCompare", "columns-2", func() bool { return hasSel() && count() <= 2 && len(v.data.Get().accounts) > 1 }, func() { v.compare(v.selectedEntries()) })
			v.batchActionBtn("accountsBatchRefreshAction", "refresh-cw", hasSel, v.batchRefresh)
			v.batchActionBtn("accountsBatchTagsAction", "tag", hasSel, v.batchTagsDialog)
			v.batchActionBtn("accountsBatchPoolAddAction", "plus", hasSel, func() { v.batchPoolMembership(true) })
			v.batchActionBtn("accountsBatchPoolRemoveAction", "minus", hasSel, func() { v.batchPoolMembership(false) })
			v.batchActionBtn("accountsBatchEnableAction", "check", hasSel, func() { v.batchSetDisabled(false) })
			v.batchActionBtn("accountsBatchDisableAction", "ban", hasSel, func() { v.batchSetDisabled(true) })
			ui.ButtonBase().Style(chipStyle, s.Height(26), s.Padding(0, 8), s.FontSize(11.5)).Label(v.T("accountsBatchModeExit")).Disabled(busy).OnClick(v.exitBatchMode).Children(func() {
				ui.Text(v.T("accountsBatchModeExit"))
			})
		})
	})
}

func (v *page) batchActionBtn(key, icon string, enabled func() bool, click func()) {
	label := v.T(key)
	ui.ButtonBase().Style(chipStyle, s.Height(26), s.Padding(0, 8), s.FontSize(11.5), s.Gap(4)).
		Label(label).Disabled(func() bool { return !enabled() }).OnClick(click).Children(func() {
		kit.Icon(icon, 12)
		ui.Text(label).Style(s.SingleLine(true))
	})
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
	for _, e := range items {
		if e.Disabled != disabled {
			targets = append(targets, store.TargetForAccount(e.AccountInfo))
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
		v.Confirm(v.T("accountsBatchDisableAction"), v.T("accountsBatchDisableConfirm", "count", strconv.Itoa(len(targets)))+"\n\n"+v.T("accountsBatchUndoHint"), run)
		return
	}
	run()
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
	v.savePool(d, nextCfg, func() {
		v.Toast(v.T("accountsBatchResultToast", "success", strconv.Itoa(updated), "failed", strconv.Itoa(skipped)))
	})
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
