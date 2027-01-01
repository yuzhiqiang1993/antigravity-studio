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
	case accountTab:
		b.accountList(e, query)
	default:
		b.managedList(e, query)
	}
}

func managedCols(narrow bool) s.Attr {
	if narrow {
		return s.Of(s.Width(s.Fill), s.Columns(s.Tracks(s.Fr(1.36), s.Fr(.88), s.Fr(1.32), s.Fixed(152))), s.GapX(12), s.Align(s.Center), s.Padding(0, 14))
	}
	return s.Of(s.Width(s.Fill), s.Columns(s.Tracks(s.Fr(1.38), s.Fr(.90), s.Fr(1.34), s.Fixed(78), s.Fixed(162))), s.GapX(14), s.Align(s.Center), s.Padding(0, 16))
}

func (b *screen) managedList(e *environment, query string) {
	var items []model.ManagedBrowserProfileView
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
		items = append(items, m)
	}
	if len(items) == 0 {
		b.empty(managedTab, query)
		return
	}
	deleting := ui.NewSignal("")
	card := ui.Column().Style(tableCardStyle)
	size := b.BodySize(card)
	card.Children(func() {
		ui.DynamicOn(func() bool { w := size.Get().Width; return w > 0 && w < 900 }, func(narrow bool) {
			ui.Box().Style(tableHeaderStyle, managedCols(narrow)).Children(func() {
				headerText(b.T("browserFieldName"), false)
				headerText(b.T("browserAccountSpecProxy"), false)
				headerText(b.T("browserAccountSpecFingerprint")+" / "+b.T("browserAccountSpecLocale"), false)
				if !narrow {
					headerText(b.T("browserAccountSpecDirectory"), true)
				}
				ui.Box()
			})
			for _, m := range items {
				b.managedRow(e, m, narrow, deleting)
			}
		})
	})
}

func (b *screen) empty(tab int, query string) {
	ui.Column().Style(tableCardStyle, s.Gap(12), s.Padding(44, 24), s.Align(s.Center), s.TextAlign(s.Center)).Children(func() {
		if query != "" {
			key := "browserEmptySearch"
			if tab == accountTab {
				key = "accountsNoMatchingAccounts"
			}
			b.emptySearch(key, b.query, b.search)
			return
		}
		if tab == managedTab {
			ui.Box().Style(s.Width(40), s.Height(40), s.Align(s.Center), s.Justify(s.Center), s.Radius(12),
				s.Background(s.Palette.Accent.Alpha(.10)), s.TextColor(kit.TitleColor)).Children(func() { kit.Icon("folder-plus", 18) })
			ui.Column().Style(s.Gap(4), s.MaxWidth(420), s.Align(s.Center)).Children(func() {
				ui.Text(b.T("browserEmptyManagedTitle")).Style(s.FontWeight(s.Semibold), s.FontSize(13.5))
				ui.Text(b.T("browserEmptyManagedDesc")).Style(kit.MutedStyle, s.LineHeight(1.6))
			})
			action(b.T("browserCreateManagedBtn"), primary, func() { kit.Icon("folder-plus", 13) }).Disabled(b.busy).OnClick(b.create)
			return
		}
		switch {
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

func (b *screen) emptySearch(key string, query *ui.Signal[string], input ui.Element) {
	ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.PaddingY(10), s.Gap(6)).Children(func() {
		kit.Icon("search", 16).Style(s.TextColor(s.Palette.TextMuted))
		ui.Text(b.T(key)).Style(s.FontSize(13), s.FontWeight(s.Medium))
		kit.DialogQuietButton(b.T("commonClearInput"), "x", func() { query.Set(""); input.Focus() }).Style(s.TextColor(kit.TitleColor), s.FontSize(12))
	})
}

func (b *screen) title(name string, current bool, badges func()) {
	ui.Row().Style(s.Gap(4), s.Align(s.Center), s.MinWidth(0), s.Wrap(true)).Children(func() {
		ui.Text(name).Style(strong, s.LineHeight(1.4), s.MaxWidth(s.Fill), s.Shrink(1)).TruncateMiddle().TooltipTruncated()
		if badges != nil {
			badges()
		}
		if current {
			ui.Row().Style(s.Gap(2), s.Padding(1, 5), s.Radius(5), s.NoShrink(true), s.Background(s.Palette.Accent.Alpha(.12)), s.TextColor(kit.TitleColor)).Children(func() {
				kit.Icon("check", 10)
				ui.Text(b.T("browserActionIsDefault")).Style(s.FontWeight(s.Semibold), s.FontSize(10), s.SingleLine(true))
			})
		}
	})
}

func (b *screen) managedRow(e *environment, m model.ManagedBrowserProfileView, narrow bool, deleting *ui.Signal[string]) {
	t, name := managedTarget(m.ID), b.managedName(e, m)
	ui.Column().Style(s.Width(s.Fill), s.Gap(0), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border.Alpha(.34))).Children(func() {
		ui.Box().Group().Style(
			managedCols(narrow), s.MinHeight(60), s.PaddingY(7),
			s.When(m.IsRunning, s.Background(statusOK.Alpha(.045))),
			s.Hover(s.Background(s.Palette.Accent.Alpha(.038))), s.When(motionAllowed, feedback),
		).Children(func() {
			if m.IsRunning {
				ui.Box().IgnoreInput(true).AccessHidden(true).Style(
					s.Position(s.Absolute), s.Left(0), s.Top(0), s.Bottom(0), s.Width(3), s.Background(statusOK),
				)
			}
			b.managedIdentityCell(e, m, name, t)
			b.managedProxyCell(m)
			b.managedFingerprintCell(m, narrow)
			if !narrow {
				b.managedDiskCell(m)
			}
			ui.Row().Style(s.Gap(4), s.Justify(s.End), s.Align(s.Center)).Children(func() {
				b.managedActions(e, m, name, t, deleting)
			})
		})
		ui.Show(func() bool { return deleting.Get() == m.ID }, func() {
			ui.Box().Style(s.Width(s.Fill), s.Padding(0, 16, 10)).Children(func() {
				b.deleteBanner(m, name, deleting)
			})
		})
	})
}

func (b *screen) managedIdentityCell(e *environment, m model.ManagedBrowserProfileView, name string, t target) {
	ui.Row().Style(s.MinWidth(0), s.Gap(10), s.Align(s.Center)).Children(func() {
		ui.Box().Tooltip(b.kernelName(e, m.BrowserID)).Children(func() { b.brand(m.BrowserID, m.BrowserEngine, 15, m.IsRunning) })
		ui.Column().Style(flex, s.Gap(2)).Children(func() {
			b.title(name, t == e.DefaultTarget, func() {
				if m.IsExternalDir {
					tag(b.T("browserExternalDirBadge"), 110).Style(s.FontSize(10), s.NoShrink(true))
				}
				if msg := b.proxyWarning(m.EffectiveProxyStatus); msg != "" {
					badge(b.T("browserProxyStatusWarningBadge"), statusWarning).Style(s.NoShrink(true)).Tooltip(msg)
				}
				if m.NeedsBrowser {
					badge(b.T("browserRelinkBadge"), statusWarning).Style(s.NoShrink(true))
				} else if !m.BrowserAvailable {
					badge(b.T("browserUnavailableBadge"), statusWarning).Style(s.NoShrink(true))
				}
			})
			sub := join(cmp.Or(b.boundNames(e, m.BoundAccountIDs), b.email(m.DetectedEmail)), b.visible(m.Note, ""))
			if sub != "" {
				ui.Text(sub).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted), s.MaxLines(2), s.BreakAll(true), s.MinWidth(0)).TruncateMiddle().TooltipTruncated()
			}
		})
	})
}

func compactProxyEndpoint(raw string) (endpoint, proto string) {
	if addr, ok := strings.CutPrefix(raw, "http://"); ok {
		return addr, ""
	}
	if addr, ok := strings.CutPrefix(raw, "https://"); ok {
		return addr, "HTTPS"
	}
	if addr, ok := strings.CutPrefix(raw, "socks5://"); ok {
		return addr, "SOCKS5"
	}
	return raw, ""
}

func (b *screen) managedProxyCell(m model.ManagedBrowserProfileView) {
	modeLabel := b.proxyMode(m.ProxyMode)
	primaryText, subText := modeLabel, ""
	dotColor := s.Palette.TextMuted.Alpha(.55)
	textColor := s.Palette.TextMuted
	raw := m.EffectiveProxy
	if raw == "" && m.CustomProxy != nil && m.ProxyMode == model.BrowserProxyModeCustom {
		raw = fmt.Sprintf("%s://%s:%d", m.CustomProxy.Protocol, m.CustomProxy.Host, m.CustomProxy.Port)
	}
	if raw != "" {
		visible := b.visible(raw, modeLabel)
		if visible != modeLabel {
			endpoint, proto := compactProxyEndpoint(visible)
			primaryText = endpoint
			subText = join(proto, modeLabel)
		} else {
			primaryText = visible
		}
		dotColor, textColor = statusOK, s.Palette.Text
	}
	if warnMsg := b.proxyWarning(m.EffectiveProxyStatus); warnMsg != "" {
		dotColor, textColor = statusWarning, statusWarning
	}
	ui.Row().Style(s.MinWidth(0), s.Gap(7), s.Align(s.Center)).Children(func() {
		ui.Box().Style(s.Width(7), s.Height(7), s.Radius(4), s.NoShrink(true), s.Background(dotColor))
		ui.Column().Style(flex, s.Gap(1)).Children(func() {
			ui.Text(primaryText).Style(s.Font("monospace"), s.FontSize(11.5), s.FontWeight(s.Medium), s.TextColor(textColor), s.SingleLine(true), s.MinWidth(0)).TooltipTruncated()
			if subText != "" {
				ui.Text(subText).Style(s.FontSize(10.5), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.MinWidth(0)).TooltipTruncated()
			}
		})
	})
}

func (b *screen) managedFingerprintCell(m model.ManagedBrowserProfileView, showDisk bool) {
	fp := b.visible(m.FingerprintSummary, "")
	if fp == "" {
		fp = b.T("browserFingerprintModeNative")
	}
	locale := join(b.visible(m.EffectiveTimezone, ""), b.visible(m.Language, ""))
	ui.Column().Style(s.MinWidth(0), s.Gap(2)).Children(func() {
		ui.Row().Style(s.Gap(5), s.Align(s.Center), s.MinWidth(0)).Children(func() {
			kit.Icon("fingerprint-pattern", 11).Style(s.TextColor(s.Palette.TextMuted), s.Opacity(.72))
			ui.Text(fp).Style(s.Font("monospace"), s.FontSize(11.5), s.TextColor(s.Palette.Text), s.SingleLine(true), flex).TruncateMiddle().TooltipTruncated()
		})
		if locale != "" || showDisk {
			ui.Row().Style(s.Gap(6), s.Align(s.Center), s.MinWidth(0)).Children(func() {
				if locale != "" {
					kit.Icon("globe", 11).Style(s.TextColor(s.Palette.TextMuted), s.Opacity(.68))
					ui.Text(locale).Style(s.Font("monospace"), s.FontSize(10.5), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), flex).TooltipTruncated()
				}
				if showDisk {
					heavy := m.DiskBytes >= 500<<20
					ui.Text(sizeText(m.DiskBytes)).Style(
						s.Font("monospace"), s.FontSize(10.5), s.SingleLine(true), s.NoShrink(true),
						s.TextColor(s.Palette.TextMuted), s.When(heavy, s.TextColor(statusWarning), s.FontWeight(s.Semibold)),
					)
				}
			})
		}
	})
}

func (b *screen) managedDiskCell(m model.ManagedBrowserProfileView) {
	heavy := m.DiskBytes >= 500<<20
	ui.Text(sizeText(m.DiskBytes)).Style(
		s.Font("monospace"), s.FontSize(11.5), s.SingleLine(true), s.TextAlign(s.End), s.Width(s.Fill),
		s.TextColor(s.Palette.TextMuted), s.When(heavy, s.TextColor(statusWarning), s.FontWeight(s.Semibold)),
	)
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
		action(b.T("browserActionCloseInstance"), outlined, func() { kit.Icon("power", 12).Style(s.TextColor(statusWarning)) }).
			Style(xs, s.BorderColor(statusWarning.Alpha(.48)), s.TextColor(statusWarning), s.Hover(s.Background(statusWarning.Alpha(.10)))).
			Disabled(b.busy).OnClick(func() { b.closeProfile(m.ID, name) })
	} else {
		action(b.T("browserActionOpen"), outlined, func() { kit.Icon("external-link", 12).Style(s.TextColor(kit.TitleColor)) }).
			Style(xs, s.TextColor(kit.TitleColor), s.Hover(s.Background(s.Palette.Accent.Alpha(.09)), s.BorderColor(s.Palette.Accent.Alpha(.42)))).
			Disabled(func() bool { return !m.BrowserAvailable || b.busy() }).OnClick(open)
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
			ui.Text(label).Style(s.FontSize(12), s.MaxWidth(240), s.MinWidth(0), s.SingleLine(true)).TruncateMiddle().TooltipTruncated()
		})
	})
}

func (b *screen) more(build func(*ui.Menu)) {
	tool(b.T("accountsMoreActionsTooltip"), 26, func() { kit.Icon("ellipsis-vertical", 14) }).Disabled(b.busy).PopoverMenuButton(func(menu *ui.Menu) { kit.StyleMenu(menu); build(menu) }, kit.MenuOptions(176, 320, true))
}

func (b *screen) targetActions(menu *ui.Menu, e *environment, t target, available bool) {
	menuAction(menu, b.T("browserActionSetDefault"), func() { kit.Icon("star", 13) }).Disabled(!available || e.DefaultTarget == t).OnClick(func() { b.setDefault(t, nil) })
	menuAction(menu, b.T("browserActionBindAccount"), func() { kit.Icon("link-2", 13) }).Disabled(!available || len(e.ids) == 0).OnClick(func() {
		b.picker.Set(e.bindingRequest(t))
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
	b.ConfirmDanger(b.T("browserActionClearCache"), name, b.T("browserActionClearCache"), func() {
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
		if data := b.data.Get(); data != nil && data.DefaultTarget == managedTarget(m.ID) {
			text = join(text, b.T("browserActionIsDefault"))
		}
		return text
	}
	cancel := func() { deleting.Set("") }
	ui.Row().Role(ui.RoleAlert).Style(kit.DialogBannerStyle(s.Palette.Danger), s.Align(s.Center), s.Wrap(true), s.Padding(10, 12), s.Gap(8)).OnKey(func(k ui.KeyEvent) bool {
		if k.Key == ui.KeyEscape && k.Mods == 0 {
			cancel()
			return true
		}
		return false
	}).Children(func() {
		kit.Icon("triangle-alert", 16).Style(s.TextColor(s.Palette.Danger))
		ui.Column().Style(flex, s.MinWidth(s.Percent(40)), s.Gap(4)).Children(func() {
			ui.Text(title).Style(s.FontWeight(s.Semibold), s.FontSize(12.5), s.TextColor(s.Palette.Danger), s.LineHeight(1.4))
			ui.Text(detail).Style(caption)
		})
		ui.Show(func() bool { return !ready.Get() }, func() { kit.SpinIcon("refresh-cw", 14, s.TextColor(s.Palette.TextMuted)).Label(b.T("commonLoading")) })
		kit.DialogOutlineButton(b.T("commonCancel"), "", cancel).Style(s.Height(30), s.FontSize(12)).AutoFocus()
		if m.IsRunning {
			action(b.T("browserActionCloseInstance"), neutral, nil).Style(xs).Disabled(b.busy).OnClick(func() { b.closeProfile(m.ID, name) })
			return
		}
		label := b.T("browserActionDelete")
		if m.IsExternalDir {
			label = b.T("browserActionRemoveRef")
		}
		kit.DialogDangerButton(label, "trash-2", func() {
			if deleting.Peek() != m.ID || !ready.Peek() || b.busy() {
				return
			}
			svc, id := b.Svc, m.ID
			b.write(func() error { return svc.DeleteManagedBrowserProfile(id) }, func() { deleting.Set(""); b.Toast(b.T("browserToastDeleted", "name", name)) })
		}).Label(b.T("commonConfirm")).Style(s.Height(30), s.FontSize(12)).Disabled(func() bool { return !ready.Get() || b.busy() })
	})
}
