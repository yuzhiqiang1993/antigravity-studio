package browsers

import (
	"cmp"
	"fmt"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/browser"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func (b *screen) list(e *environment, tab int, query string) {
	switch tab {
	case systemTab:
		b.systemList(e, query)
	case kernelTab:
		b.kernelList(e, query)
	default:
		ui.Column().Style(s.Gap(8)).Children(func() {
			found := false
			if tab == accountTab {
				for _, id := range e.ids {
					bound := e.binding(id)
					if matches(query, b.accountName(e, id), b.targetName(e, e.effective(bound, id))) {
						found = true
						b.accountRow(e, id, bound)
					}
				}
			} else {
				deleting := ui.NewSignal("")
				for _, m := range e.ManagedProfiles {
					if query != "" {
						fields := []string{b.targetName(e, managedTarget(m.ID)), b.email(m.DetectedEmail), b.visible(m.Note, ""), b.summary(m)}
						for _, id := range m.BoundAccountIDs {
							fields = append(fields, b.accountName(e, id))
						}
						if !matches(query, fields...) {
							continue
						}
					}
					found = true
					b.managedRow(e, m, deleting)
				}
			}
			if !found {
				b.empty(tab, query)
			}
		})
	}
}

func (b *screen) empty(tab int, query string) {
	ui.Column().Style(s.Gap(12), s.Radius(16), s.Padding(40, 24), s.Align(s.Center), s.TextAlign(s.Center),
		s.Background(func() s.Color { return kit.Colors().Variant.Alpha(.34) })).Children(func() {
		if tab == managedTab {
			ui.Box().Style(s.Width(40), s.Height(40), s.Align(s.Center), s.Justify(s.Center), s.Radius(12),
				s.Background(s.Palette.Accent.Alpha(.12)), s.TextColor(kit.TitleColor)).Children(func() { kit.Icon("folder-plus", 18) })
			if query != "" {
				ui.Text(b.T("browserEmptySearch")).Style(strong)
				return
			}
			ui.Column().Style(s.Gap(4), s.MaxWidth(420), s.Align(s.Center)).Children(func() {
				ui.Text(b.T("browserEmptyManagedTitle")).Style(s.FontWeight(s.Semibold), s.FontSize(13))
				ui.Text(b.T("browserEmptyManagedDesc")).Style(kit.MutedStyle, s.LineHeight(1.625))
			})
			action(b.T("browserCreateManagedBtn"), primary, func() { kit.Icon("folder-plus", 13) }).Disabled(b.busy).OnClick(b.create)
			return
		}
		switch {
		case tab == accountTab && query != "":
			kit.Muted(b.T("accountsNoMatchingAccounts"))
		case query != "":
			kit.Muted(b.T("browserEmptySearch"))
		case tab == systemTab:
			kit.Muted(b.T("browserEmptySystem"))
		case tab == accountTab:
			kit.Muted(b.T("relayDialogCandidateEmptyList"))
			action(b.T("modelsGoToAccounts"), outlined, nil).OnClick(func() { b.Navigate("accounts") })
		default:
			kit.Muted(b.T("browserNoSupportedBrowsers"))
		}
	})
}

func row(info, actions func()) {
	ui.Row().Style(rowStyle, s.Wrap(true)).Children(func() {
		ui.Column().Style(flex, s.MinWidth(s.Percent(35)), s.Gap(2)).Children(info)
		ui.Row().Style(s.Gap(6), s.Wrap(true), s.MaxWidth(s.Fill)).Children(actions)
	})
}

func (b *screen) title(name string, current bool, badges func()) {
	ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
		ui.Text(name).Style(strong, s.LineHeight(1.5)).Tooltip(name)
		if badges != nil {
			badges()
		}
		if current {
			ui.Row().Style(s.Gap(2), s.Padding(2, 6), s.Radius(5), s.Background(s.Palette.Accent.Alpha(.13)), s.TextColor(kit.TitleColor)).Children(func() {
				kit.Icon("check", 10)
				ui.Text(b.T("browserActionIsDefault")).Style(s.FontWeight(s.Semibold), s.FontSize(10), s.SingleLine(true))
			})
		}
	})
}

func (b *screen) managedRow(e *environment, m model.ManagedBrowserProfileView, deleting *ui.Signal[string]) {
	t, name := managedTarget(m.ID), b.managedName(e, m)
	ui.Column().Style(rowStyle, s.Gap(8)).Children(func() {
		ui.Row().Style(s.Gap(12), s.Wrap(true)).Children(func() {
			ui.Row().Style(flex, s.MinWidth(s.Percent(40)), s.Gap(12)).Children(func() {
				ui.Box().Tooltip(b.kernelName(e, m.BrowserID)).Children(func() { b.brand(m.BrowserID, m.BrowserEngine, 15, m.IsRunning) })
				ui.Column().Style(flex, s.Gap(4)).Tooltip(join(b.email(m.DetectedEmail), b.visible(m.Note, ""))).Children(func() {
					b.title(name, t == e.DefaultTarget, func() {
						if bound := b.boundNames(e, m.BoundAccountIDs); bound != "" {
							tag(bound, 200)
						}
						if m.IsExternalDir {
							tag(b.T("browserExternalDirBadge"), 200).Style(s.FontSize(10))
						}
						if msg := b.proxyWarning(m.EffectiveProxyStatus); msg != "" {
							badge(b.T("browserProxyStatusWarningBadge"), statusWarning).Tooltip(msg)
						}
						if m.NeedsBrowser {
							badge(b.T("browserRelinkBadge"), statusWarning)
						} else if !m.BrowserAvailable {
							badge(b.T("browserUnavailableBadge"), statusWarning)
						}
					})
					b.managedSummary(m)
				})
			})
			ui.Row().Style(s.Gap(4)).Children(func() { b.managedActions(e, m, name, t, deleting) })
		})
		ui.Show(func() bool { return deleting.Get() == m.ID }, func() { b.deleteBanner(m, name, deleting) })
	})
}

func (b *screen) managedSummary(m model.ManagedBrowserProfileView) {
	proxy, tone := b.proxyMode(m.ProxyMode), s.Palette.TextMuted
	if m.EffectiveProxy != "" {
		proxy, tone = b.visible(m.EffectiveProxy, proxy), statusOK
	} else if cp := m.CustomProxy; cp != nil && m.ProxyMode == model.BrowserProxyModeCustom {
		proxy = b.visible(fmt.Sprintf("%s://%s:%d", cp.Protocol, cp.Host, cp.Port), proxy)
	}
	if b.proxyWarning(m.EffectiveProxyStatus) != "" {
		tone = statusWarning
	}
	ui.Row().Style(s.GapX(12), s.GapY(2), s.Wrap(true)).Tooltip(b.summary(m)).Children(func() {
		part := func(label string, color s.Color, icon func()) {
			if label == "" {
				return
			}
			ui.Row().Style(s.Gap(4), s.MaxWidth(s.Fill), s.TextColor(color)).Children(func() {
				icon()
				ui.Text(label).Style(mono, s.LineHeight(1.5), s.TextColor(color)).Tooltip(label)
			})
		}
		part(proxy, tone, func() { kit.Icon("network", 11).Style(s.Opacity(.85)) })
		part(b.visible(m.FingerprintSummary, ""), s.Palette.TextMuted, func() { kit.Icon("fingerprint-pattern", 11).Style(s.Opacity(.75)) })
		part(b.visible(m.EffectiveTimezone, ""), s.Palette.TextMuted, func() { kit.Icon("globe", 11).Style(s.Opacity(.75)) })
		part(sizeText(m.DiskBytes), s.Palette.TextMuted, func() { kit.Icon("hard-drive", 11).Style(s.Opacity(.7)) })
	})
}

func (b *screen) managedActions(e *environment, m model.ManagedBrowserProfileView, name string, t target, deleting *ui.Signal[string]) {
	open := func() {
		accountID := ""
		if len(m.BoundAccountIDs) > 0 {
			accountID = m.BoundAccountIDs[0]
		}
		b.launch(accountID, &t, "")
	}
	if m.IsRunning {
		action(b.T("browserActionCloseInstance"), outlined, func() { kit.Icon("power", 12).Style(s.TextColor(statusWarning)) }).Style(xs).Disabled(b.busy).OnClick(func() { b.closeProfile(m.ID, name) })
	} else {
		action(b.T("browserActionOpen"), tonal, func() { kit.Icon("external-link", 12) }).Style(xs).Disabled(func() bool { return !m.BrowserAvailable || b.busy() }).OnClick(open)
	}
	tool(b.T("browserActionEdit"), 26, func() { kit.Icon("pencil", 13) }).Disabled(b.busy).OnClick(func() { b.editor.Set(&editRequest{profile: m}) })
	b.more(func(menu *ui.Menu) {
		b.targetActions(menu, e, t, m.BrowserAvailable)
		if m.IsRunning {
			menu.Item(b.T("browserActionOpen")).Disabled(!m.BrowserAvailable).OnClick(open)
		}
		if m.DirectoryPath != "" {
			menuAction(menu, b.T("browserFormRevealFolder"), func() { kit.Icon("folder-open", 13) }).OnClick(func() { b.reveal(m.DirectoryPath) })
		}
		menuAction(menu, b.T("browserActionClearCache"), func() { kit.Icon("eraser", 13) }).Disabled(m.IsRunning || m.DirectoryPath == "").OnClick(func() { b.clearCache(m.ID, name) })
		menu.Separator()
		label := b.T("browserActionDelete")
		if m.IsExternalDir {
			label = b.T("browserActionRemoveRef")
		}
		menuAction(menu, label, func() { kit.Icon("trash-2", 13) }).Danger().OnClick(func() { deleting.Set(m.ID) })
	})
}

func menuAction(menu *ui.Menu, label string, icon func()) *ui.MenuItem {
	return menu.Item(label).Content(func(ui.MenuItemContent) {
		ui.Row().Group().Style(s.Gap(8), s.MinWidth(146)).Children(func() {
			ui.Box().Style(iconMotion).Children(icon)
			ui.Text(label).Style(s.FontSize(12), s.SingleLine(true))
		})
	})
}

func (b *screen) more(build func(*ui.Menu)) {
	tool(b.T("accountsMoreActionsTooltip"), 26, func() { kit.Icon("ellipsis-vertical", 14) }).Disabled(b.busy).PopoverMenuButton(func(menu *ui.Menu) { menuSurface(menu); build(menu) }, menuOptions(176, 320, true))
}

func (b *screen) targetActions(menu *ui.Menu, e *environment, t target, available bool) {
	menuAction(menu, b.T("browserActionSetDefault"), func() { kit.Icon("star", 13) }).Disabled(!available || e.DefaultTarget == t).OnClick(func() { b.setDefault(t, nil) })
	menuAction(menu, b.T("browserActionBindAccount"), func() { kit.Icon("link-2", 13) }).Disabled(!available || len(e.ids) == 0).OnClick(func() {
		b.picker.Set(&pickRequest{accountID: e.ids[0], preset: t})
	})
}

func (b *screen) closeProfile(id, name string) {
	b.Confirm(b.T("browserActionCloseInstance"), b.T("browserChipCloseTooltip", "target", name), func() {
		svc := b.Svc
		b.write(func() error { return svc.CloseManagedBrowserProfile(id) }, func() { b.Toast(b.T("browserToastClosed", "name", name)) })
	})
}

func (b *screen) closeTarget(t target, name string) {
	if t.Mode == model.BrowserTargetManagedProfile {
		b.closeProfile(t.ProfileID, name)
		return
	}
	body := b.T("browserChipCloseTooltip", "target", name) + "\n" + b.T("browserCloseAllIncludeDefaultHint", "target", name)
	b.Confirm(b.T("browserActionCloseInstance"), body, func() {
		svc := b.Svc
		b.write(func() error { return svc.CloseBrowserTarget(t) }, func() { b.Toast(b.T("browserToastClosed", "name", name)) })
	})
}

func (b *screen) clearCache(id, name string) {
	b.Confirm(b.T("browserActionClearCache"), name, func() {
		svc := b.Svc
		var bytes int64
		b.write(func() error {
			var err error
			bytes, err = svc.ClearManagedBrowserProfileCache(id)
			return err
		}, func() { b.Toast(b.T("browserToastCacheCleared", "size", sizeText(bytes))) })
	})
}

func (b *screen) deleteBanner(m model.ManagedBrowserProfileView, name string, deleting *ui.Signal[string]) {
	title := b.T("browserConfirmDeleteTitle", "name", name)
	recheck := !m.IsExternalDir && !m.IsRunning && ui.Current().Now().Sub(b.measuredAt) >= 5*time.Second
	ready := ui.NewSignal(!recheck)
	size := ui.NewSignal(m.DiskBytes)
	if m.IsExternalDir {
		title = join(b.T("browserActionRemoveRef"), name)
	} else if recheck {
		// 删除确认只复核选中目录，收起确认条或隐藏窗口即取消。
		ui.Watch(ui.Current().WindowHidden().Get, func(hidden, _ bool) {
			if hidden || ready.Peek() {
				return
			}
			scope := b.Child()
			var bytes int64
			scope.Load("delete-size", func() (err error) {
				bytes, err = browser.ComputeDirSizeContext(scope.Ctx, m.DirectoryPath)
				return err
			}, func(err error) {
				if err != nil {
					b.Error(err)
					return
				}
				size.Set(bytes)
				ready.Set(true)
			})
		})
	}
	detail := func() string {
		text := b.T("browserConfirmDeleteDesc", "size", sizeText(size.Get()))
		if m.IsExternalDir {
			text = b.T("browserConfirmRemoveExternalDesc")
		}
		if m.IsRunning {
			text = b.T("browserConfirmDeleteRunning")
		}
		if len(m.BoundAccountIDs) > 0 {
			text = join(text, b.T("browserBoundCount", "count", strconv.Itoa(len(m.BoundAccountIDs))))
		}
		return text
	}
	ui.Row().Style(s.Wrap(true), s.Gap(8), s.Padding(8, 12), s.Radius(8), s.BorderWidth(1), s.BorderColor(s.Palette.Danger.Alpha(.35)), s.Background(s.LightDark(s.Hex("#fdecec"), s.Hex("#3b1215")).Alpha(.36))).Children(func() {
		ui.Column().Style(flex, s.MinWidth(s.Percent(40)), s.Gap(2)).Children(func() {
			ui.Text(title).Style(s.FontWeight(s.Semibold), s.FontSize(11.5), s.TextColor(s.Palette.Danger), s.BreakAll(true))
			ui.Text(detail).Style(caption)
		})
		action(b.T("commonCancel"), outlined, nil).Style(xs).OnClick(func() { deleting.Set("") }).Focus()
		if m.IsRunning {
			action(b.T("browserActionCloseInstance"), neutral, nil).Style(xs).Disabled(b.busy).OnClick(func() { b.closeProfile(m.ID, name) })
			return
		}
		label := b.T("browserActionDelete")
		if m.IsExternalDir {
			label = b.T("browserActionRemoveRef")
		}
		action(label, kit.DangerFillStyle(), nil).Label(b.T("commonConfirm")).Style(xs).Disabled(func() bool { return !ready.Get() || b.busy() }).OnClick(func() {
			svc, id := b.Svc, m.ID
			b.write(func() error { return svc.DeleteManagedBrowserProfile(id) }, func() { deleting.Set(""); b.Toast(b.T("browserToastDeleted", "name", name)) })
		})
	})
}

func (b *screen) systemList(e *environment, query string) {
	var order []string
	groups := make(map[string][]model.SystemBrowserProfile)
	for _, sp := range e.SystemProfiles {
		if !matches(query, b.targetName(e, systemTarget(sp)), b.email(sp.DetectedEmail), b.visible(sp.ProfileDirectory, "")) {
			continue
		}
		if len(groups[sp.BrowserID]) == 0 {
			order = append(order, sp.BrowserID)
		}
		groups[sp.BrowserID] = append(groups[sp.BrowserID], sp)
	}
	if len(order) == 0 {
		b.empty(systemTab, query)
		return
	}
	ui.Row().Style(s.Gap(8), s.Radius(12), s.Padding(8, 12), s.Background(s.Palette.Accent.Alpha(.07))).Children(func() {
		kit.Icon("info", 13).Style(s.TextColor(kit.TitleColor))
		ui.Text(b.T("browserSystemReadOnlyHint")).Style(caption, flex, s.FontSize(11.5))
	})
	for _, id := range order {
		items := groups[id]
		ui.Column().Style(s.Gap(6)).Children(func() {
			ui.Row().Style(s.PaddingX(4), s.Gap(8)).Children(func() {
				b.brand(id, items[0].Engine, 13, false)
				ui.Text(b.kernelName(e, id)).Style(subtle, s.FontSize(11.5), s.FontWeight(s.Semibold))
				ui.Text(fmt.Sprintf("(%d)", len(items))).Style(mono)
			})
			for _, sp := range items {
				b.systemRow(e, sp)
			}
		})
	}
}

func (b *screen) systemRow(e *environment, sp model.SystemBrowserProfile) {
	t := systemTarget(sp)
	var match string
	var bound []string
	for _, id := range e.ids {
		if e.binding(id) == t {
			bound = append(bound, id)
		}
		if match == "" && strings.TrimSpace(sp.DetectedEmail) != "" && strings.EqualFold(e.accounts[id].email, strings.TrimSpace(sp.DetectedEmail)) {
			match = id
		}
	}
	row(func() {
		name := b.visible(cmp.Or(sp.DisplayName, sp.ProfileDirectory), fmt.Sprintf("#%d", e.system[t]+1))
		b.title(name, t == e.DefaultTarget, func() {
			if sp.IsRunning {
				badge(b.T("browserRunningBadge"), statusOK)
			}
			if dir := b.visible(sp.ProfileDirectory, ""); dir != "" {
				tag(dir, 180).Style(s.FontSize(10))
			}
			if len(bound) > 0 {
				badge(b.T("browserBoundCount", "count", strconv.Itoa(len(bound))), statusOK)
			}
		})
		if email := b.email(sp.DetectedEmail); email != "" {
			ui.Text(email).Style(mono).Tooltip(join(email, b.boundNames(e, bound)))
		}
	}, func() {
		if sp.IsRunning {
			action(b.T("browserActionCloseInstance"), outlined, func() { kit.Icon("power", 12) }).Style(xs).Disabled(b.busy).OnClick(func() { b.closeTarget(t, b.targetName(e, t)) })
		}
		if match != "" && e.binding(match) != t {
			label := b.T("browserActionQuickBindAccount", "email", b.accountName(e, match))
			action(label, tonal, func() { kit.Icon("link-2", 11) }).Style(xs, s.MaxWidth(171)).Tooltip(label).Disabled(b.busy).OnClick(func() { b.saveBinding(e, match, t, nil) })
		}
		action(b.T("browserActionOpen"), neutral, func() { kit.Icon("external-link", 12) }).Style(xs).Disabled(b.busy).OnClick(func() { b.launch("", &t, "") })
		if len(e.ids) > 0 {
			action(b.T("browserActionBindAccount"), outlined, nil).Style(xs).Disabled(b.busy).PopoverMenuButton(func(menu *ui.Menu) {
				menuSurface(menu)
				for _, id := range e.ids {
					menu.Item(b.accountName(e, id)).Radio(e.binding(id) == t).OnClick(func() { b.saveBinding(e, id, t, nil) })
				}
			}, menuOptions(240, 260, true))
		}
		if t != e.DefaultTarget {
			tool(b.T("browserActionSetDefault"), 26, func() { kit.Icon("star", 13) }).Style(s.Hover(s.TextColor(s.Palette.Accent), s.Background(quietHover))).Disabled(b.busy).OnClick(func() { b.setDefault(t, nil) })
		}
	})
}

func (b *screen) accountRow(e *environment, id string, bound target) {
	actual := e.effective(bound, id)
	name := b.targetName(e, actual)
	idx, managed := e.profiles[actual.ProfileID]
	running := e.targetRunning(actual)
	row(func() {
		b.title(b.accountName(e, id), false, func() {
			if bound.NeedsConfirmation {
				badge(b.T("backupBrowserReview"), statusWarning)
			}
			if running {
				badge(b.T("browserRunningBadge"), statusOK)
			}
		})
		if bound.Mode == model.BrowserTargetSystemDefault {
			name = b.T("browserFollowGlobalDesc", "target", name)
		}
		hint(name)
		if text := b.loginWarning(e, id, bound); text != "" {
			ui.Text(text).Style(line, warning, s.FontSize(11)).Tooltip(text)
		}
	}, func() {
		if running {
			closeName := b.targetName(e, actual)
			action(b.T("browserActionCloseInstance"), outlined, func() { kit.Icon("power", 12) }).Style(xs).Disabled(b.busy).OnClick(func() { b.closeTarget(actual, closeName) })
		}
		action(b.T("browserActionOpen"), tonal, func() { kit.Icon("external-link", 12) }).Style(xs).Disabled(func() bool { return actual.NeedsConfirmation || b.busy() }).OnClick(func() { b.launch(id, nil, "") })
		action(b.T("browserAnomalyEnvSwitch"), outlined, nil).Style(xs).Disabled(b.busy).OnClick(func() { b.picker.Set(&pickRequest{accountID: id}) })
		b.more(func(menu *ui.Menu) {
			menu.Item(b.T("browserAccountActionCreateBind")).OnClick(func() { b.editor.Set(&editRequest{accountID: id}) })
			if managed {
				menu.Item(b.T("browserAccountSpecEdit")).OnClick(func() { b.editor.Set(&editRequest{profile: e.ManagedProfiles[idx]}) })
			}
			if bound.Mode != model.BrowserTargetSystemDefault {
				menu.Item(b.T("backupBrowserUnbindLocal")).OnClick(func() { b.saveBinding(e, id, target{Mode: model.BrowserTargetSystemDefault}, nil) })
			}
		})
	})
}
