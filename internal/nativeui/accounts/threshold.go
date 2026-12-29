package accounts

import (
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func (v *page) thresholdLabel(t model.QuotaThresholds) string {
	return v.T("accountsPoolThresholdPair", "five", strconv.Itoa(t.FiveHour), "weekly", strconv.Itoa(t.Weekly))
}

func (v *page) thresholdButton() {
	open := ui.NewSignal(false)
	var requestClose func()
	closePanel := func() {
		requestClose = nil
		open.Set(false)
	}
	// Esc 和点击弹层外部与取消按钮走同一条路径，确认前保留当前草稿。
	ui.Watch(open.Get, func(on, _ bool) {
		if !on && requestClose != nil {
			open.Set(true)
			requestClose()
		}
	})
	label := func() string { return v.thresholdLabel(v.data.Get().relay.QuotaThresholds()) }
	title := v.T("accountsPoolThresholdPrefix")
	button := poolOption(title, label, v.T("accountsPoolThresholdSuffix")).Tooltip(v.T("accountsPoolThresholdTooltip")).
		Style(s.When(open, s.BorderColor(s.Palette.Accent.Alpha(.55)))).OnClick(func() {
		if requestClose != nil {
			requestClose()
			return
		}
		open.Set(true)
	})
	ui.Popover(button, open, func(panel ui.Element) {
		panel.Label(title).Scrollbars(false).Style(popoverStyle, kit.PopoverMotion(), s.Origin(0, 0),
			s.Width(294), s.MaxWidth(s.Percent(96)), s.MaxHeight(s.Percent(92)), s.Overflow(s.Scroll)).
			Disabled(func() bool { return v.Busy("account-pool") })
		base := ui.NewSignal(v.data.Peek())
		ui.DynamicOn(base.Get, func(d *snapshot) {
			requestClose = v.thresholdEditor(d, closePanel, func() { base.Set(v.data.Peek()) })
		})
	}, ui.Placement{Align: s.Start, Offset: 6, SwallowOutside: true})
}

// 打开时固定配置版本。刷新额度不覆盖正在编辑的值。
func (v *page) thresholdEditor(base *snapshot, closePanel, refresh func()) func() {
	current := base.relay.QuotaThresholds()
	five := ui.NewSignal(strconv.Itoa(current.FiveHour))
	week := ui.NewSignal(strconv.Itoa(current.Weekly))
	stale := func() bool { return v.data.Get().revision != base.revision }
	nextConfig := func() model.AccountPoolRelayConfig {
		next := base.relay
		kit.ApplyQuotaThresholds(&next, five, week)
		return next
	}
	cancel := func() {
		if v.Busy("account-pool") {
			return
		}
		if nextConfig().QuotaThresholds() != current {
			v.Confirm(v.T("providerDiscardConfirmTitle"), v.T("accountsRelayConfigTitle"), closePanel)
			return
		}
		closePanel()
	}
	ui.Column().Style(s.Gap(6)).Children(func() { v.QuotaThresholdFields(five, week) })
	ui.Show(stale, func() {
		ui.Text(v.T("accountsRelayConfigStale")).Role(ui.RoleAlert).Style(s.TextColor(s.Palette.Danger))
		kit.DialogOutlineButton(v.T("accountsRelayConfigRefreshDraft"), "", func() {
			v.Confirm(v.T("accountsRelayConfigRefreshDraft"), v.T("providerDiscardConfirmTitle"), refresh)
		})
	})
	ui.Row().Style(kit.DialogActions).Children(func() {
		kit.DialogOutlineButton(v.T("commonCancel"), "", cancel)
		kit.DialogPrimaryButton(v.T("accountsRelaySaveAction"), "", func() {
			next := nextConfig()
			if next.QuotaThresholds() == current {
				closePanel()
				return
			}
			v.savePool(base, next, func() {
				closePanel()
				v.Toast(v.T("accountsPoolThreshold", "thresholds", v.thresholdLabel(next.QuotaThresholds())))
			})
		}).Disabled(stale)
	})
	return cancel
}
