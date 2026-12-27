package accounts

import (
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

var (
	menuPanel = s.Of(popoverStyle, s.Radius(12), s.Gap(0), s.Padding(6, 4), s.MaxWidth(s.Percent(96)), s.MaxHeight(s.Percent(90)), s.Overflow(s.Scroll), s.Origin(1, 0),
		s.Enter(s.Scale(.97), s.Y(0), s.Opacity(0)), ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 150 * time.Millisecond, Ease: cssEaseOut}}))
	menuItem = s.Of(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Justify(s.Start), s.Padding(5, 10), s.MinHeight(28), s.Radius(8), s.FontSize(12), s.FontWeight(s.Medium),
		s.Focused(s.Background(s.Palette.Text.Alpha(.06))), s.Disabled(s.Opacity(.45)), s.Cursor(s.CursorPointer), feedback)
	destructive = s.Of(s.TextColor(bad), s.Focused(s.Background(bad.Alpha(.1))))
)

func sectionTitle(title string) {
	ui.Text(title).Style(s.Padding(6, 10, 3, 10), s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted))
}

func (v *page) item(m *ui.MenuParts, key string, icon func(), click func()) ui.Element {
	label := v.T(key)
	return m.Item().Group().Label(label).Style(menuItem).OnClick(click).Children(func() {
		ui.Box().Style(s.TextColor(s.Palette.TextMuted), s.NoShrink(true)).Children(icon)
		ui.Text(label).Style(stretch, s.MaxLines(2))
	})
}

func (v *page) more(trigger ui.Element) {
	open := ui.NewSignal(false)
	m := trigger.Style(s.When(open, s.TextColor(s.Palette.Accent))).MenuBase(open)
	m.Popup(func(panel ui.Element) {
		d := v.data.Peek()
		if d == nil {
			return
		}
		panel.Scrollbars(false).Style(menuPanel, s.Width(260))
		v.item(m, "accountsWakeTitle", func() { kit.Icon("zap", 16).Style(s.TextColor(s.Palette.Accent)) }, func() { v.jobDialog(false) }).Disabled(len(d.accounts) == 0)
		v.item(m, "claudeScreeningTitle", func() { kit.Icon("shield-check", 16) }, func() { v.jobDialog(true) }).Disabled(len(d.accounts) == 0)
		ui.Divider()
		sectionTitle(v.T("accountsExportSectionHeader"))
		v.item(m, "accountsExportCopyToClipboard", func() { kit.Icon("copy", 16) }, func() { v.export(true) }).Disabled(d.exportable == 0).Children(func() {
			if d.exportable > 0 {
				ui.Text(v.T("accountsExportCountBadge", "count", strconv.Itoa(d.exportable))).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			}
		})
		v.item(m, "accountsExportSaveJson", func() { kit.Icon("folder-open", 16) }, func() { v.export(false) }).Disabled(d.exportable == 0)
		ui.Divider()
		v.item(m, "accountsAddTabTokenImport", func() { kit.Icon("folder-input", 16) }, func() { v.authorize(nil, true) })
		v.item(m, "accountsTagManage", func() { kit.Icon("tag", 16) }, v.manageTags).Disabled(v.Private)
		v.item(m, "browserTopMenuManage", func() { kit.Icon("globe", 16) }, func() { v.Navigate("browsers") })
		ui.Show(func() bool { return v.profiles.Get().managed > 0 }, func() {
			v.item(m, "browserTopMenuCloseAll", func() { kit.Icon("power", 16).Style(s.TextColor(warn)) }, v.closeBrowsers).Disabled(v.closeBrowsersDisabled).Children(func() {
				ui.Show(func() bool { return v.profiles.Get().running > 0 }, func() { ui.Text(func() string { return strconv.Itoa(v.profiles.Get().running) }) })
			})
		})
		v.item(m, "accountsQuickLinksMenu", func() { kit.Icon("link-2", 16) }, func() { v.links(nil) })
		v.item(m, "accountsPoolQuotaViewEstimatesLink", func() { kit.Icon("gauge", 16) }, func() { v.OpenQuotaValue([]string{gemini, claude}[v.tab.Peek()], v.quotaTier) })
		ui.Divider()
		v.item(m, "accountsCleanInvalidMenu", func() { kit.Icon("trash-2", 16).Style(s.TextColor(bad)) }, v.clean).Disabled(len(d.accounts) == 0).Style(destructive)
	}, ui.Placement{Align: s.End, Offset: 6})
}

// 按钮和右键菜单共用同一套操作，键盘导航、焦点恢复及菜单关闭由 MyGo 处理。
func (v *page) cardMenu(m *ui.MenuParts, e *entry) {
	m.Popup(func(panel ui.Element) {
		panel.Scrollbars(false).Style(menuPanel, s.Width(392))
		m.Item().Style(menuItem, s.MinHeight(44), s.Background(s.Palette.Accent.Alpha(.07)), s.Focused(s.Background(s.Palette.Accent.Alpha(.14)))).Label(v.T("accountsBrowserReauth")).OnClick(func() { v.authorize(e, false) }).Children(func() {
			kit.Icon("globe", 21)
			ui.Text(func() string { return v.browserFor(e.ID).name }).Style(stretch, s.SingleLine(true), s.FontWeight(s.Semibold))
			ui.Text(v.T("accountsBrowserReauth")).Style(s.MaxWidth(s.Percent(48)), s.MaxLines(2), s.FontWeight(s.Semibold), s.TextColor(kit.TitleColor))
			kit.Icon("arrow-up-right", 14).Style(s.TextColor(kit.TitleColor))
		})
		ui.Row().Style(line, s.Align(s.Start)).Children(func() {
			ui.Column().Style(stretch).Children(func() { v.managementItems(m, e) })
			ui.Column().Style(stretch).Children(func() { v.browserItems(m, e) })
		})
		sectionTitle(v.T("accountsMenuQuota"))
		v.item(m, "accountsCheckAvailabilityMenuLabel", func() { kit.Icon("shield-check", 14) }, func() { v.check(e) }).Disabled(func() bool { return v.Busy("refresh:"+e.ID) || v.refreshing.Get()[e.ID].IsRefreshing })
		v.item(m, "accountsWakeMenuLabel", func() { kit.Icon("zap", 14) }, func() { v.wakeOne(e) })
		if e.quota != nil && len(e.quota.BankedResets) > 0 {
			v.item(m, "accountsBankedResetAction", func() { kit.Icon("ticket", 14) }, func() { v.tickets(e) })
		}
		if e.ultra() {
			sub := m.Submenu()
			sub.Trigger.Style(menuItem).Label(v.T("accountsUltraTierMenuTitle")).Children(func() {
				kit.Icon("sparkles", 14)
				ui.Text(v.T("accountsUltraTierMenuTitle")).Style(stretch)
				kit.Icon("chevron-right", 12)
			})
			sub.Popup(func(box ui.Element) {
				box.Scrollbars(false).Style(menuPanel, s.Width(224))
				for i, tier := range []string{model.UltraTier5x, model.UltraTier20x, model.UltraTierAuto} {
					key := []string{"accountsUltraTier5xOption", "accountsUltraTier20xOption", "accountsUltraTierAutoOption"}[i]
					v.item(sub, key, func() { kit.Icon("check", 14).Style(s.When(e.UltraTier != tier, s.Opacity(0))) }, func() { v.applyUltra(e, tier) })
				}
			})
		}
		if d := v.data.Peek(); d != nil && d.developer {
			v.item(m, "accountsDebugApiMenu", func() { kit.Icon("braces", 14) }, func() { v.debug(e) })
		}
		v.item(m, "accountsAnomalyViewDetails", func() { kit.Icon("info", 14) }, func() {
			if e.issue != "" {
				v.anomalyDialog(e)
				return
			}
			v.details(e, v.tab.Peek())
		})
		ui.Dynamic(func() {
			if bound := v.boundSessions(e, []string{gemini, claude}[v.tab.Get()]); len(bound) > 0 {
				v.item(m, "accountsClickToViewSession", func() { kit.Icon("message-circle", 14) }, func() { v.OpenSession(bound[0].id) })
			}
		})
		ui.Divider()
		v.item(m, "accountsDeleteThisTooltip", func() { kit.Icon("trash-2", 14).Style(s.TextColor(bad)) }, func() { v.remove(e) }).Style(destructive).Disabled(func() bool { return v.Busy("switch") })
	}, ui.Placement{Align: s.End, Offset: 6})
}

func (v *page) managementItems(m *ui.MenuParts, e *entry) {
	sectionTitle(v.T("accountsMenuManage"))
	pin := "accountsPinAccount"
	if e.IsPinned {
		pin = "accountsUnpinAccount"
	}
	v.item(m, pin, func() { kit.Icon("pin", 14) }, func() {
		svc, id := v.Svc, e.ID
		v.Do("pin:"+id, func() error { return svc.TogglePinAccount(id) }, func() { v.reload(); v.Toast(v.T("noticePinUpdated")) })
	})
	if !v.Private {
		v.item(m, "accountsTagManage", func() { kit.Icon("tag", 14) }, func() { v.editTags(e) })
	}
	v.item(m, "accountsCopyToken", func() { kit.Icon("key", 14) }, func() { v.copyToken(e) }).Disabled(!e.HasRefreshToken && !e.HasUsableCredential)
	if !v.Private {
		key := "accountsNoteAddAction"
		if value(e.CustomNote) != "" {
			key = "accountsNoteEditAction"
		}
		v.item(m, key, func() { kit.Icon("square-pen", 14) }, func() { v.editTags(e) })
		if value(e.CustomNote) != "" {
			v.item(m, "accountsNoteDeleteAction", func() { kit.Icon("trash-2", 14) }, func() { v.deleteNote(e) })
		}
	}
	v.item(m, "accountsSwitchDialogTitle", func() { kit.Icon("repeat", 14) }, func() { v.switchAccount(e) }).Disabled(func() bool { return v.Busy("switch") })
	v.item(m, "accountsSyncHostAuth", func() { kit.Icon("refresh-cw", 14) }, func() { v.syncAuth(e, nil) })
}

func (v *page) browserItems(m *ui.MenuParts, e *entry) {
	sectionTitle(v.T("accountsMenuBrowser"))
	v.item(m, "browserActionOpenBrowser", func() { kit.Icon("external-link", 14) }, func() { v.openURL("", e.ID, nil) }).Disabled(func() bool { return v.Busy("browser-open") })
	ui.Show(func() bool { return v.browserFor(e.ID).running != "" }, func() {
		v.item(m, "browserActionCloseBrowser", func() { kit.Icon("power", 14) }, func() {
			if target := v.browserFor(e.ID); target.running != "" {
				v.toggleBrowser(e, target)
			}
		}).Disabled(func() bool { return v.Busy("browser-open") })
	})
	v.item(m, "accountsQuickLinksMenu", func() { kit.Icon("link-2", 14) }, func() { v.links(e) })
	v.item(m, "browserAccountMenuLabel", func() { kit.Icon("globe", 14) }, func() { v.binding(e) })
	v.item(m, "accountsProxyConfigTitle", func() { kit.Icon("network", 14) }, func() { v.proxy(e) }).Disabled(v.Private)
}

func menuOption(m *ui.MenuParts, label string, selected bool, choose func()) ui.Element {
	return m.Item().Label(label).Checked(selected).Style(menuItem, s.When(selected, s.Background(s.Palette.Accent.Alpha(.1)), s.TextColor(s.Palette.Accent), s.FontWeight(s.Semibold))).OnClick(choose).Children(func() {
		kit.Icon("check", 13).Style(s.When(!selected, s.Opacity(0)))
		ui.Text(label).Style(stretch, s.SingleLine(true))
	})
}
