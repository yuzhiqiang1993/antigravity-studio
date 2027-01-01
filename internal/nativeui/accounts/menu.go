package accounts

import (
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

var (
	menuPanel = s.Of(popoverStyle, s.Radius(12), s.Gap(0), s.Padding(6), s.MaxWidth(s.Percent(96)), s.MaxHeight(s.Percent(90)), s.Overflow(s.Scroll))
	menuItem  = s.Of(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Justify(s.Start), s.Padding(5, 10), s.MinHeight(28), s.Radius(8), s.FontSize(12), s.FontWeight(s.Medium),
		s.Focused(s.Background(s.Palette.Text.Alpha(.06))), s.Disabled(s.Opacity(.45)), s.Cursor(s.CursorPointer), feedback)
	destructive = s.Of(s.TextColor(bad), s.Focused(s.Background(bad.Alpha(.1))))

	cardMenuGood   = s.Palette.Success
	cardMenuWarn   = s.Palette.Warning
	cardMenuDanger = s.Palette.Danger
	cardMenuOnCTA  = s.LightDark(s.Hex("#ffffff"), s.Hex("#07131f"))

	cardMenuPanel = s.Of(popoverStyle, s.Radius(15), s.Padding(7), s.Gap(5), s.Width(376), s.MaxWidth(s.Percent(96)), s.MaxHeight(s.Percent(90)),
		s.Overflow(s.Clip), s.Background(cardMenuBg), s.BorderWidth(1),
		s.BorderColor(s.LightDark(s.RGBA(15, 23, 42, .11), s.RGBA(255, 255, 255, .12))),
		s.Shadow(
			s.BoxShadow{Y: 16, Blur: 36, Spread: -10, Color: s.LightDark(s.RGBA(15, 23, 42, .18), s.RGBA(0, 0, 0, .62))},
			s.BoxShadow{Y: 4, Blur: 10, Spread: -4, Color: s.LightDark(s.RGBA(15, 23, 42, .08), s.RGBA(0, 0, 0, .34))},
		))
	cardMenuBodyWrap = s.Of(s.Width(s.Fill), s.MinHeight(0), s.Shrink(1), s.Overflow(s.Clip))
	cardMenuBody     = s.Of(s.Width(s.Fill), s.Gap(5), s.MinHeight(0), s.Shrink(1), s.Overflow(s.Scroll))
	cardMenuSurface  = s.Of(s.Width(s.Fill), s.Radius(10), s.Padding(5), s.Gap(2), s.NoShrink(true),
		s.Background(s.LightDark(s.RGBA(15, 23, 42, .038), s.RGBA(255, 255, 255, .052))))
	cardMenuColSurface = s.Of(stretch, s.Radius(10), s.Padding(5), s.Gap(2),
		s.Background(s.LightDark(s.RGBA(15, 23, 42, .038), s.RGBA(255, 255, 255, .052))))
	cardMenuGrid = s.Of(s.Width(s.Fill), s.Columns(s.Repeat(2, s.Fr(1))), s.GapX(16), s.GapY(1))
	cardMenuRow  = s.Of(s.Width(s.Fill), s.Gap(7), s.Align(s.Center), s.Justify(s.Start), s.Padding(2.5, 8), s.MinHeight(26), s.Radius(7),
		s.FontSize(12), s.FontWeight(s.Medium), s.NoShrink(true),
		s.Focused(
			s.Background(s.LightDark(s.Hex("#ffffff"), s.RGBA(255, 255, 255, .11))),
			s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: s.LightDark(s.RGBA(15, 23, 42, .07), s.RGBA(0, 0, 0, .24))}),
		),
		s.When(kit.MotionEnabled, s.Pressed(s.Scale(.985))),
		s.Disabled(s.Opacity(.42)), s.Cursor(s.CursorPointer), feedback)
	cardMenuIconSlot = s.Of(s.Width(15), s.Height(15), s.Align(s.Center), s.Justify(s.Center), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
	cardMenuReauth   = s.Of(s.Width(s.Fill), s.Gap(9), s.Align(s.Center), s.Justify(s.Start), s.Padding(6, 9), s.MinHeight(44), s.Radius(10),
		s.NoShrink(true), s.Background(s.Palette.Accent.Alpha(.08)),
		s.Focused(s.Background(s.Palette.Accent.Alpha(.15))),
		s.When(kit.MotionEnabled, s.Pressed(s.Scale(.988))), s.Cursor(s.CursorPointer), feedback)
	cardMenuDeleteBtn = s.Of(s.Width(s.Fill), s.Gap(7), s.Align(s.Center), s.Justify(s.Start), s.Padding(4, 13), s.MinHeight(28), s.Radius(9),
		s.NoShrink(true), s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(bad),
		s.Focused(s.Background(bad.Alpha(.09))), s.When(kit.MotionEnabled, s.Pressed(s.Scale(.988))),
		s.Disabled(s.Opacity(.42)), s.Cursor(s.CursorPointer), feedback)
)

func cardMenuBg() s.Color {
	if ui.Current().Theme().Dark {
		return kit.Colors().High
	}
	return kit.Colors().Card.Mix(kit.Colors().Lowest, .82)
}

func cardMenuFade(top bool) ui.LinearGradient {
	bg := cardMenuBg()
	if top {
		return ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{{Color: bg}, {At: .55, Color: bg.Alpha(.72)}, {At: 1, Color: s.Transparent}}}
	}
	return ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{{Color: s.Transparent}, {At: .45, Color: bg.Alpha(.82)}, {At: 1, Color: bg}}}
}

func sectionTitle(title string) {
	ui.Text(title).Style(s.Padding(6, 10, 3, 10), s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted))
}

func cardMenuGroup(title string, body func()) {
	ui.Column().Style(cardMenuSurface).Children(func() {
		ui.Text(title).Style(s.Padding(2, 8, 2, 8), s.FontSize(10.5), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted))
		body()
	})
}

func (v *page) item(m *ui.MenuParts, key string, icon func(), click func()) ui.Element {
	label := v.T(key)
	return m.Item().Group().Label(label).Style(menuItem).OnClick(click).Children(func() {
		ui.Box().Style(cardMenuIconSlot).Children(icon)
		ui.Text(label).Style(stretch, s.MaxLines(2))
	})
}

func (v *page) cardAction(m *ui.MenuParts, key string, icon func(), click func()) ui.Element {
	label := v.T(key)
	return m.Item().Group().Label(label).Style(cardMenuRow).OnClick(click).Children(func() {
		ui.Box().Style(cardMenuIconSlot).Children(icon)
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
		panel.Scrollbars(false).Style(menuPanel, kit.PopoverMotion(), s.Width(260))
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
		v.item(m, "accountsAddTabTokenImport", func() { kit.Icon("key-round", 16) }, func() { v.authorize(nil, true) })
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
		panel.Scrollbars(false).Style(cardMenuPanel, kit.PopoverMotion())
		v.cardMenuHeader(m, e)
		sc := ui.NewScrollState()
		ui.Box().Style(cardMenuBodyWrap).Children(func() {
			ui.Column().Scrollbars(false).TrackScroll(sc).Style(cardMenuBody).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Stretch), s.NoShrink(true)).Children(func() {
					ui.Column().Style(cardMenuColSurface).Children(func() {
						ui.Text(v.T("accountsMenuManage")).Style(s.Padding(2, 8, 2, 8), s.FontSize(10.5), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted))
						v.managementItems(m, e)
					})
					ui.Column().Style(cardMenuColSurface).Children(func() {
						ui.Text(v.T("accountsMenuBrowser")).Style(s.Padding(2, 8, 2, 8), s.FontSize(10.5), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted))
						v.browserItems(m, e)
					})
				})
				cardMenuGroup(v.T("accountsMenuQuota"), func() { v.quotaItems(m, e) })
			})
			ui.Dynamic(func() {
				if sc.Y() > 2 {
					ui.Box().IgnoreInput(true).AccessHidden(true).Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Height(18),
						ui.GradientFill(cardMenuFade(true)))
				}
				if sc.MaxY() > 2 && sc.Y() < sc.MaxY()-2 {
					ui.Box().IgnoreInput(true).AccessHidden(true).Style(s.Position(s.Absolute), s.Bottom(0), s.Left(0), s.Right(0), s.Height(26),
						s.Align(s.Center), s.Justify(s.End), s.Padding(0, 0, 2, 0), ui.GradientFill(cardMenuFade(false))).Children(func() {
						kit.Icon("chevron-down", 13).Style(s.TextColor(s.Palette.Text.Alpha(.58)))
					})
				}
			})
		})
		v.cardMenuDelete(m, e)
	}, ui.Placement{Align: s.End, Offset: 6, EdgeMargin: 12})
}

func (v *page) cardMenuIssueBadge(e *entry) (string, s.Color) {
	switch e.issue {
	case "accountsBadgeExpired", "accountsBadgeSuspendedAccount":
		return v.T(e.issue), cardMenuDanger
	case "":
		if e.NeedsAICodeReauth {
			return v.T("accountsBadgeExpired"), cardMenuDanger
		}
		return "", s.Color{}
	default:
		return v.T(e.issue), cardMenuWarn
	}
}

func (v *page) cardMenuHeader(m *ui.MenuParts, e *entry) {
	urgent := e.issue == "accountsBadgeExpired" || e.NeedsAICodeReauth
	issueText, issueColor := v.cardMenuIssueBadge(e)
	email := v.Mask(e.Profile.Email)
	item := m.Item().Group().Label(v.T("accountsBrowserReauth")).OnClick(func() { v.authorize(e, false) }).Style(
		cardMenuReauth,
		s.When(urgent, s.Background(s.Palette.Accent.Alpha(.12))),
	)
	item.Children(func() {
		ui.Dynamic(func() {
			target := v.browserFor(e.ID)
			running := target.running != ""
			subtitle := email
			if target.browser != "" && target.browser != target.name {
				subtitle = target.browser
			}
			ui.Box().Style(s.Width(32), s.Height(32), s.Radius(8), s.Align(s.Center), s.Justify(s.Center),
				s.Background(s.Palette.Accent.Alpha(.14)), s.NoShrink(true)).Children(func() {
				kit.Icon("globe", 15).Style(s.TextColor(kit.TitleColor))
			})
			ui.Column().Style(stretch, s.Gap(2)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Gap(5), s.Align(s.Center)).Children(func() {
					ui.Text(target.name).Style(s.Shrink(1), s.MinWidth(0), s.SingleLine(true), s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text)).TruncateMiddle().TooltipTruncated()
					if issueText != "" {
						ui.Text(issueText).Style(s.Padding(1, 6), s.Radius(999), s.FontSize(10), s.FontWeight(s.Semibold),
							s.TextColor(issueColor), s.Background(issueColor.Alpha(.15)), s.SingleLine(true), s.NoShrink(true))
					} else if running {
						ui.Text(v.T("browserRunningBadge")).Style(s.Padding(1, 6), s.Radius(999), s.FontSize(10), s.FontWeight(s.Semibold),
							s.TextColor(cardMenuGood), s.Background(cardMenuGood.Alpha(.15)), s.SingleLine(true), s.NoShrink(true))
					}
				})
				ui.Row().Style(s.Width(s.Fill), s.Gap(5), s.Align(s.Center)).Children(func() {
					if subtitle != "" && subtitle != target.name {
						ui.Text(subtitle).Style(s.Shrink(1), s.MinWidth(0), s.SingleLine(true), s.FontSize(11), s.TextColor(s.Palette.TextMuted)).TruncateMiddle().TooltipTruncated()
					}
					if issueText != "" && running {
						ui.Text("· "+v.T("browserRunningBadge")).Style(s.FontSize(10.5), s.FontWeight(s.Medium), s.TextColor(cardMenuGood), s.SingleLine(true), s.NoShrink(true))
					}
				})
			})
			pillBg := s.Palette.Accent.Alpha(.14)
			pillText := s.TextColor(kit.TitleColor)
			if urgent {
				pillBg = s.Palette.Accent
				pillText = s.TextColor(cardMenuOnCTA)
			}
			ui.Row().Style(s.Gap(3), s.Align(s.Center), s.Padding(5, 9), s.Radius(8), s.Background(pillBg), pillText, s.NoShrink(true)).Children(func() {
				ui.Text(v.T("accountsBrowserReauth")).Style(s.FontSize(11.5), s.FontWeight(s.Semibold), s.SingleLine(true))
				kit.Icon("arrow-up-right", 13)
			})
		})
	})
}

func (v *page) managementItems(m *ui.MenuParts, e *entry) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(1)).Children(func() {
		pin := "accountsPinAccount"
		if e.IsPinned {
			pin = "accountsUnpinAccount"
		}
		v.cardAction(m, pin, func() {
			icon := kit.Icon("pin", 14)
			if e.IsPinned {
				icon.Style(s.TextColor(s.Palette.Accent))
			}
		}, func() {
			svc, id := v.Svc, e.ID
			v.Do("pin:"+id, func() error { return svc.TogglePinAccount(id) }, func() { v.reload(); v.Toast(v.T("noticePinUpdated")) })
		})
		if !v.Private {
			v.cardAction(m, "accountsTagManage", func() { kit.Icon("tag", 14) }, func() { v.editTags(e) })
		}
		v.cardAction(m, "accountsCopyToken", func() { kit.Icon("key", 14) }, func() { v.copyToken(e) }).Disabled(!e.HasRefreshToken && !e.HasUsableCredential)
		if !v.Private {
			key := "accountsNoteAddAction"
			if value(e.CustomNote) != "" {
				key = "accountsNoteEditAction"
			}
			v.cardAction(m, key, func() { kit.Icon("square-pen", 14) }, func() { v.editTags(e) })
			if value(e.CustomNote) != "" {
				v.cardAction(m, "accountsNoteDeleteAction", func() { kit.Icon("trash-2", 14).Style(s.TextColor(bad.Alpha(.85))) }, func() { v.deleteNote(e) })
			}
		}
		v.cardAction(m, "accountsSwitchDialogTitle", func() { kit.Icon("repeat", 14) }, func() { v.switchAccount(e) }).Disabled(func() bool { return v.Busy("switch") })
		action := "accountsDisabledDisable"
		if e.Disabled {
			action = "accountsDisabledEnable"
		}
		v.cardAction(m, action, func() { kit.Icon("power", 14).Style(s.TextColor(warn), s.When(e.Disabled, s.TextColor(good))) }, func() {
			v.setDisabled(e, !e.Disabled)
		}).Disabled(func() bool { return v.Busy("disabled:" + e.ID) })
		v.cardAction(m, "accountsResetRTAction", func() { kit.Icon("rotate-ccw", 14).Style(s.TextColor(bad.Alpha(.85))) }, func() {
			v.resetRT(e)
		}).Disabled(func() bool { return v.Busy("revoke:" + e.ID) })
	})
}

func (v *page) browserItems(m *ui.MenuParts, e *entry) {
	ui.Dynamic(func() {
		target := v.browserFor(e.ID)
		ui.Column().Style(s.Width(s.Fill), s.Gap(1)).Children(func() {
			v.cardAction(m, "browserActionOpenBrowser", func() { kit.Icon("external-link", 14) }, func() { v.openURL("", e.ID, nil) }).Disabled(func() bool { return v.Busy("browser-open") })
			if target.isRunning() {
				v.cardAction(m, "browserActionCloseBrowser", func() { kit.Icon("power", 14).Style(s.TextColor(warn)) }, func() {
					if current := v.browserFor(e.ID); current.isRunning() {
						v.toggleBrowser(e, current)
					}
				}).Disabled(func() bool { return v.Busy("browser-open") })
			}
			v.cardAction(m, "accountsQuickLinksMenu", func() { kit.Icon("link-2", 14) }, func() { v.links(e) })
			v.cardAction(m, "browserAccountMenuLabel", func() { kit.Icon("globe", 14) }, func() { v.binding(e) })
			v.cardAction(m, "vaultTitle", func() { kit.Icon("key-round", 14) }, func() {
				v.vaultHost.Open(v.Page, e.AccountInfo, func(opened func()) {
					v.openThen("", e.ID, nil, opened)
				})
			})
			v.cardAction(m, "accountsProxyConfigTitle", func() { kit.Icon("network", 14) }, func() { v.proxy(e) }).Disabled(v.Private)
		})
	})
}

func (v *page) quotaItems(m *ui.MenuParts, e *entry) {
	ui.Dynamic(func() {
		bound := v.boundSessions(e, []string{gemini, claude}[v.tab.Get()])
		ui.Box().Style(cardMenuGrid).Children(func() {
			v.cardAction(m, "accountsCheckAvailabilityMenuLabel", func() { kit.Icon("shield-check", 14) }, func() { v.check(e) }).Disabled(func() bool { return v.Busy("refresh:"+e.ID) || v.refreshing.Get()[e.ID].IsRefreshing })
			v.cardAction(m, "accountsWakeMenuLabel", func() { kit.Icon("zap", 14) }, func() { v.wakeOne(e) })
			if e.quota != nil && len(e.quota.BankedResets) > 0 {
				v.cardAction(m, "accountsBankedResetAction", func() { kit.Icon("ticket", 14) }, func() { v.tickets(e) })
			}
			if e.ultra() {
				v.ultraTierSubmenu(m, e)
			}
			if d := v.data.Peek(); d != nil && d.developer {
				v.cardAction(m, "accountsDebugApiMenu", func() { kit.Icon("braces", 14) }, func() { v.debug(e) })
			}
			v.cardAction(m, "accountsAnomalyViewDetails", func() {
				icon := kit.Icon("info", 14)
				if e.issue != "" {
					icon.Style(s.TextColor(warn))
				}
			}, func() {
				if e.issue != "" {
					v.anomalyDialog(e)
					return
				}
				v.details(e, v.tab.Peek())
			})
			v.cardAction(m, "accountsCompare", func() { kit.Icon("columns-2", 14) }, func() { v.compare([]*entry{e}) }).Disabled(func() bool { return len(v.data.Get().accounts) < 2 })
			if len(bound) > 0 {
				v.cardAction(m, "accountsClickToViewSession", func() { kit.Icon("message-circle", 14) }, func() { v.OpenSession(bound[0].id) })
			}
		})
	})
}

func (v *page) ultraTierSubmenu(m *ui.MenuParts, e *entry) {
	sub := m.Submenu()
	sub.Trigger.Style(cardMenuRow).Label(v.T("accountsUltraTierMenuTitle")).Children(func() {
		ui.Box().Style(cardMenuIconSlot).Children(func() { kit.Icon("sparkles", 14) })
		ui.Text(v.T("accountsUltraTierMenuTitle")).Style(stretch, s.MaxLines(2))
		kit.Icon("chevron-right", 13).Style(s.TextColor(s.Palette.Text.Alpha(.68)), s.MarginRight(2), s.NoShrink(true))
	})
	sub.Popup(func(box ui.Element) {
		box.Scrollbars(false).Style(menuPanel, kit.PopoverMotion(), s.Width(224))
		for i, tier := range []string{model.UltraTier5x, model.UltraTier20x, model.UltraTierAuto} {
			key := []string{"accountsUltraTier5xOption", "accountsUltraTier20xOption", "accountsUltraTierAutoOption"}[i]
			v.item(sub, key, func() { kit.Icon("check", 14).Style(s.When(e.UltraTier != tier, s.Opacity(0))) }, func() { v.applyUltra(e, tier) })
		}
	})
}

func (v *page) cardMenuDelete(m *ui.MenuParts, e *entry) {
	label := v.T("accountsDeleteThisTooltip")
	m.Item().Group().Label(label).Style(cardMenuDeleteBtn).Disabled(func() bool { return v.Busy("switch") }).OnClick(func() { v.remove(e) }).Children(func() {
		ui.Box().Style(cardMenuIconSlot, s.TextColor(bad)).Children(func() { kit.Icon("trash-2", 14) })
		ui.Text(label).Style(stretch, s.SingleLine(true)).TruncateMiddle().TooltipTruncated()
	})
}

func menuOption(m *ui.MenuParts, label string, selected bool, choose func()) ui.Element {
	return m.Item().Label(label).Checked(selected).Style(menuItem, s.TextColor(s.Palette.Text), s.When(selected, s.Background(s.Palette.Accent.Alpha(.1)), s.TextColor(s.Palette.Accent), s.FontWeight(s.Semibold))).OnClick(choose).Children(func() {
		kit.Icon("check", 13).Style(s.When(!selected, s.Opacity(0)))
		ui.Text(label).Style(stretch, s.SingleLine(true)).TruncateMiddle().TooltipTruncated()
	})
}
