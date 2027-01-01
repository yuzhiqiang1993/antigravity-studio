package browsers

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 空请求编辑全局默认；账号或预选环境都表示账号绑定，保存前允许暂未选择账号。
type pickRequest struct {
	accountID string
	preset    target
}

func (r *pickRequest) isAccountBinding() bool { return r.accountID != "" || r.preset.Mode != "" }

func (e *environment) bindingRequest(t target) *pickRequest {
	r := &pickRequest{preset: t}
	for _, id := range e.ids {
		if confirmed(e.binding(id)) != confirmed(t) {
			continue
		}
		if r.accountID != "" {
			r.accountID = ""
			return r
		}
		r.accountID = id
	}
	return r
}

func (b *screen) targetDialog(req *pickRequest, panel ui.Element) {
	e := b.data.Peek()
	id, links := ui.NewSignal(req.accountID), ui.NewSignal(false)
	title := b.T("browserSettingsDefaultLabel")
	if req.isAccountBinding() {
		title = b.T("browserActionBindAccount")
	}
	kit.StyleDialogPanel(panel, title, 640, .88).Label(func() string {
		if links.Get() {
			return b.T("accountsQuickLinksTitle")
		}
		return title
	}).Style(kit.DialogInset, s.Gap(12), s.Height(s.Percent(86)), s.When(links, s.Width(680)))
	ui.Show(func() bool { return !links.Get() }, func() {
		sub := b.T("browserSettingsDefaultDesc")
		if req.isAccountBinding() {
			sub = b.T("browserAccountDialogSubtitle")
		}
		kit.DialogHeading(kit.DialogSpec{Title: title, Subtitle: sub, Icon: "globe", CloseLabel: b.T("commonClose"), OnClose: func() { b.picker.Set(nil) }})
		if req.isAccountBinding() {
			kit.DialogSelect(id, e.ids, func(value string) string {
				if value == "" {
					return b.T("browserAccountChoose")
				}
				return b.accountName(e, value)
			}).Style(s.Width(s.Fill)).Label(b.T("quotaValueSamplesAccount"))
		}
	})
	ui.DynamicOn(id.Get, func(accountID string) { b.targetPanel(e, req, accountID, links) })
}

func (b *screen) targetPanel(e *environment, req *pickRequest, id string, links *ui.Signal[bool]) {
	original := e.DefaultTarget
	if id != "" {
		original = e.binding(id)
	}
	initial := confirmed(original)
	if req.preset.Mode != "" {
		initial = req.preset
	}
	current := ui.NewSignal(initial)
	dir := ui.NewSignal(initial.ProfileDirectory)
	ui.Watch(dir.Get, func(value, _ string) {
		t := current.Peek()
		if e.manual(t) {
			t.ProfileDirectory = strings.TrimSpace(value)
			current.Set(t)
		}
	})
	query := ui.NewSignal("")
	options := ui.NewMemoFunc(func() []targetOption { return b.targetOptions(e, id, query.Get()) }, slices.Equal[[]targetOption])
	// 过滤不改动草稿。当前选择被隐藏时，不能误开或保存旧环境。
	visible := ui.NewMemo(func() bool {
		choice := current.Get()
		return strings.TrimSpace(query.Get()) == "" || slices.ContainsFunc(options.Get(), func(o targetOption) bool { return o.target == choice })
	})
	ui.Show(links, func() {
		b.quickLinks(e, id, current.Peek(), func() { links.Set(false) })
	}, func() {
		ui.ScrollView().Scrollbars(false).Style(s.Grow(1), s.MinHeight(0), s.Gap(10), s.Padding(2, 5, 2, 0)).Children(func() {
			if original.NeedsConfirmation {
				warningRow(b.T("backupBrowserConfirmLocal"))
			}
			var input ui.Element
			ui.Row().Style(s.Gap(8)).Children(func() {
				ui.SearchField(query).Password(b.Private).Placeholder(b.T("browserSearchPlaceholder")).Label(b.T("browserSearchPlaceholder")).Ref(&input).Style(fieldStyle, flex, s.Height(34), s.FontSize(12))
				ui.Shortcut(ui.Cmd, ui.KeyF, func() { input.Focus() })
				if id != "" {
					action(b.T("browserFormNewShort"), outlined, func() { kit.Icon("plus", 13).Style(s.TextColor(kit.TitleColor)) }).
						Style(s.TextColor(kit.TitleColor), s.Hover(s.Background(s.Palette.Accent.Alpha(.09)), s.BorderColor(s.Palette.Accent.Alpha(.40)))).
						Tooltip(b.T("browserAccountActionCreateBind")).Disabled(b.busy).OnClick(func() { b.picker.Set(nil); b.editor.Set(&editRequest{accountID: id}) })
				}
			})
			ui.ScrollView().Scrollbars(false).Style(s.MaxHeight(156), s.MinHeight(40), s.Padding(4), s.Radius(11), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.50)), s.Background(tableSurface(0))).Children(func() {
				ui.Dynamic(func() {
					rows := options.Get()
					if len(rows) == 0 {
						b.emptySearch("browserEmptySearch", query, input)
						return
					}
					b.targetRows(e, rows, current, func(t target) { dir.Set(t.ProfileDirectory) })
				})
			})
			ui.Show(func() bool { return e.manual(current.Get()) }, func() {
				ui.Row().Style(s.Gap(8)).Children(func() {
					ui.Text(b.T("browserAccountSpecSystemDir")).Style(caption)
					b.input(dir, "browserManualProfileToggle", "browserManualProfilePlaceholder").Style(flex)
					action(b.T("commonClear"), textAction, nil).Style(xs).OnClick(func() { dir.Set("") })
				})
			})
			ui.Show(visible.Get, func() { ui.DynamicOn(current.Get, func(t target) { b.choiceDetails(e, id, t) }) })
		})
		ui.DynamicOn(current.Get, func(t target) {
			needsAccount := req.isAccountBinding() && id == ""
			canOpen := !needsAccount && e.canPreview(id, t)
			blocked := func() bool { return !visible.Get() || !canOpen || b.busy() }
			ui.Row().Style(kit.DialogActions, s.PaddingTop(12)).Children(func() {
				b.previewActions(blocked, func() { links.Set(true) }, func() { b.launch(id, e.override(id, t), "") })
				kit.Spacer()
				kit.DialogOutlineButton(b.T("commonCancel"), "", func() { b.picker.Set(nil) })
				label := b.T("browserActionSetDefault")
				if req.isAccountBinding() {
					label = b.T("browserAccountActionSaveBind")
				}
				kit.DialogPrimaryButton(label, "check", func() {
					done := func() {
						if b.picker.Peek() == req {
							b.picker.Set(nil)
						}
					}
					if !req.isAccountBinding() {
						if b.data.Peek().DefaultTarget != original {
							b.Toast(b.T("accountsRelayConfigStale"))
							return
						}
						b.setDefault(t, done)
					} else if id != "" {
						b.saveBinding(e, id, t, done)
					}
				}).Disabled(func() bool { return !visible.Get() || needsAccount || original == t || !e.available(t) || b.busy() })
			})
		})
	})
}

func (b *screen) previewActions(blocked func() bool, links, launch func()) {
	size := ui.Current().Size()
	ui.DynamicOn(func() bool { return size.Get().Width < 660 }, func(compact bool) {
		if compact {
			kit.IconButton("link-2", b.T("browserActionQuickLinks"), links).Disabled(blocked)
			kit.IconButton("external-link", b.T("browserActionOpenBrowser"), launch).Disabled(blocked)
			return
		}
		kit.DialogQuietButton(b.T("browserActionQuickLinks"), "link-2", links).Disabled(blocked)
		kit.DialogQuietButton(b.T("browserActionOpenBrowser"), "external-link", launch).Disabled(blocked)
	})
}

func (e *environment) canPreview(id string, t target) bool {
	original := e.DefaultTarget
	if id != "" {
		original = e.binding(id)
	}
	actual := e.effective(t, id)
	return !(original.NeedsConfirmation && confirmed(original) == t) && !actual.NeedsConfirmation && e.available(actual)
}

// 试开已保存目标时不传覆盖值。未保存的「跟随全局」要跳过旧绑定。
func (e *environment) override(id string, t target) *target {
	if (id == "" && e.DefaultTarget == t) || (id != "" && e.binding(id) == t) {
		return nil
	}
	actual := e.effective(t, id)
	return &actual
}

func (e *environment) manual(t target) bool {
	i, ok := e.kernels[t.BrowserID]
	return ok && e.Browsers[i].SupportsProfiles && (t.Mode == model.BrowserTargetSystemProfile || t.Mode == model.BrowserTargetCustomBrowser)
}

func (e *environment) available(t target) bool {
	switch t.Mode {
	case model.BrowserTargetManagedProfile:
		i, ok := e.profiles[t.ProfileID]
		return ok && e.ManagedProfiles[i].BrowserAvailable
	case model.BrowserTargetSystemProfile, model.BrowserTargetCustomBrowser:
		i, ok := e.kernels[t.BrowserID]
		return ok && e.Browsers[i].Available
	}
	return t.Mode == model.BrowserTargetSystemDefault
}

var targetStyle = s.Of(s.Gap(8), s.FontSize(11.5), s.FontWeight(s.Medium), s.PaddingX(10), s.BorderColor(s.Palette.Border.Alpha(.7)), s.Background(func() s.Color { return kit.Colors().Surface.Alpha(.92) }))

func (b *screen) targetLabel(e *environment, t target) {
	name := b.targetName(e, t)
	m, managed := e.profiles[t.ProfileID]
	if managed {
		profile := e.ManagedProfiles[m]
		name = b.managedName(e, profile)
		b.brand(profile.BrowserID, profile.BrowserEngine, 13, false)
		if profile.IsRunning {
			ui.Box().Style(s.Size(6), s.Radius(3), s.Background(statusOK))
		}
	} else if i, ok := e.kernels[t.BrowserID]; ok {
		b.brand(t.BrowserID, e.Browsers[i].Engine, 13, false)
		if e.Browsers[i].IsRunning {
			ui.Box().Style(s.Size(6), s.Radius(3), s.Background(statusOK))
		}
	} else {
		kit.Icon("globe", 13).Style(s.TextColor(s.Palette.TextMuted))
		if e.DefaultTargetRunning {
			ui.Box().Style(s.Size(6), s.Radius(3), s.Background(statusOK))
		}
	}
	ui.Text(name).Style(flex, s.SingleLine(true)).TruncateMiddle().TooltipTruncated()
	if managed {
		badge(b.T("browserManagedBadge"), s.Palette.Accent).Style(s.FontSize(9.5), s.Padding(2, 4), s.MaxWidth(s.Percent(35)))
	}
	if !e.available(t) {
		badge(b.T("browserUnavailableBadge"), statusWarning).Style(s.FontSize(9.5), s.Padding(2, 4), s.MaxWidth(s.Percent(35)))
	}
}

type targetOption struct {
	target     target
	name, note string
}

func (b *screen) targetOptions(e *environment, id, query string) []targetOption {
	var rows []targetOption
	option := func(t target, name, note string) {
		if matches(query, name, note) {
			rows = append(rows, targetOption{t, name, note})
		}
	}
	name := b.T("browserSystemDefault")
	if id != "" {
		name = b.T("browserAccountSpecFollowGlobalOption", "target", b.targetName(e, e.DefaultTarget))
	}
	option(target{Mode: model.BrowserTargetSystemDefault}, name, "")
	for _, m := range e.ManagedProfiles {
		t := managedTarget(m.ID)
		note := b.T("browserManagedBadge")
		if m.IsRunning {
			note = b.T("browserRunningBadge")
		}
		bound, email := b.boundNames(e, m.BoundAccountIDs), b.email(m.DetectedEmail)
		if email == bound {
			email = ""
		}
		option(t, b.targetName(e, t), join(note, email, bound))
	}
	for _, sp := range e.SystemProfiles {
		t := systemTarget(sp)
		note := b.email(sp.DetectedEmail)
		if note != "" && strings.EqualFold(strings.TrimSpace(sp.DetectedEmail), e.accounts[id].email) {
			note = join(b.T("browserEmailMatchBadge"), note)
		}
		option(t, b.targetName(e, t), cmp.Or(note, b.visible(sp.ProfileDirectory, b.T("browserTabSystem"))))
	}
	for _, k := range e.Browsers {
		if k.Available {
			option(directTarget(k), b.kernelName(e, k.ID), b.T("browserTargetDefaultProfileHint"))
		}
	}
	return rows
}

func (b *screen) targetRows(e *environment, rows []targetOption, selected *ui.Signal[target], choose func(target)) {
	ui.RadioGroup(func() {
		for _, o := range rows {
			t, name, note := o.target, o.name, o.note
			available := e.available(t)
			if !available {
				note = b.T("browserUnavailableBadge")
			}
			ui.RadioBase(selected, t).Label(name).Disabled(!available).OnChange(func() { choose(t) }).Style(
				kit.DropdownOptionStyle(), s.Width(s.Fill), s.Padding(6, 10), s.MinHeight(32), s.Disabled(s.Opacity(.55)),
			).Children(func() {
				if i, ok := e.profiles[t.ProfileID]; ok {
					m := e.ManagedProfiles[i]
					b.brand(m.BrowserID, m.BrowserEngine, 14, false)
				} else if i, ok := e.kernels[t.BrowserID]; ok {
					b.brand(t.BrowserID, e.Browsers[i].Engine, 14, false)
				} else {
					kit.Icon("globe", 14)
				}
				ui.Column().Style(flex, s.Gap(2)).Children(func() {
					ui.Text(name).Style(line, s.FontSize(12)).TruncateMiddle().TooltipTruncated()
					if note != "" {
						ui.Text(note).Style(subtle, s.FontSize(11)).TruncateMiddle().TooltipTruncated()
					}
				})
				kit.Icon("check", 14).Style(s.Opacity(0), s.When(func() bool { return selected.Get() == t }, s.Opacity(1)))
			})
		}
	}).Label(b.T("browserAnomalyEnvLabel")).Style(s.Gap(2))
}

func (b *screen) choiceDetails(e *environment, id string, t target) {
	actual := e.effective(t, id)
	name := b.targetName(e, actual)
	if !e.available(actual) {
		name = join(name, b.T("browserUnavailableBadge"))
	}
	ui.Column().Style(sectionStyle, s.Padding(0), s.Gap(0), s.Overflow(s.Clip)).Children(func() {
		if i, ok := e.profiles[actual.ProfileID]; ok {
			m := e.ManagedProfiles[i]
			ui.Row().Style(s.Gap(8), s.Padding(8, 14), s.Background(func() s.Color { return kit.Colors().Variant.Alpha(.28) })).Children(func() {
				state := b.T("browserAccountIdleBadge")
				if m.NeedsBrowser {
					state = b.T("browserRelinkBadge")
				} else if m.IsRunning {
					state = b.T("browserRunningBadge")
				}
				ui.Box().Style(s.Size(8), s.Radius(4), s.Background(s.Palette.TextMuted.Alpha(.45)), s.When(m.IsRunning, s.Background(statusOK)))
				ui.Text(join(state, name)).Style(subtle, flex, s.FontSize(11.5)).TruncateMiddle().Tooltip(name)
				if m.IsExternalDir {
					badge(b.T("browserExternalDirBadge"), s.Palette.TextMuted)
				}
				action(b.T("browserAccountSpecEdit"), tonal, func() { kit.Icon("pencil", 11) }).Style(xs).Disabled(b.busy).OnClick(func() { b.picker.Set(nil); b.editor.Set(&editRequest{profile: m}) })
			})
			b.managedDetails(m)
		} else if i, ok := e.system[confirmed(actual)]; ok {
			sp := e.SystemProfiles[i]
			email := cmp.Or(b.email(sp.DetectedEmail), b.T("browserAccountSpecNotLogged"))
			b.spec("browserAccountSpecSystemDir", name, b.visible(sp.ProfileDirectory, ""), s.Palette.Text, func() { kit.Icon("folder-open", 13) }, nil)
			b.spec("browserAccountSpecDetectedLogin", email, "", s.Palette.Text, func() { kit.Icon("mail", 13) }, nil)
			separator()
			ui.Text(b.T("browserSystemReadOnlyHint")).Style(caption, s.Padding(8, 14))
		} else {
			ui.Row().Style(s.Gap(12), s.Padding(14, 16)).Children(func() {
				kit.Icon("globe", 18).Style(s.TextColor(kit.TitleColor))
				ui.Text(name).Style(strong, flex).Tooltip(name)
			})
		}
	})
	if msg := b.loginWarning(e, id, t); msg != "" {
		warningRow(msg)
	}
}

func (b *screen) spec(key, value, detail string, color s.Color, icon, tail func()) {
	if key != "browserAccountSpecSystemDir" {
		separator()
	}
	ui.Row().Style(s.Gap(10), s.Padding(7, 12), s.Align(s.Center)).Children(func() {
		ui.Row().Style(s.Width(86), s.MaxWidth(s.Percent(26)), s.Gap(6), s.Align(s.Center), s.TextColor(s.Palette.TextMuted)).Children(func() {
			icon()
			ui.Text(b.T(key)).Style(s.MinWidth(0), s.MaxLines(2), s.FontSize(11.5), s.FontWeight(s.Medium)).TooltipTruncated()
		})
		ui.Column().Style(flex, s.Gap(1)).Children(func() {
			ui.Text(value).Style(mono, s.FontSize(11.5), s.FontWeight(s.Medium), s.TextColor(color), s.LineHeight(1.35)).TruncateMiddle().TooltipTruncated()
			if detail != "" {
				ui.Text(detail).Style(subtle, s.FontSize(10.5), s.LineHeight(1.35)).TooltipTruncated()
			}
		})
		if tail != nil {
			tail()
		}
	})
}

func (b *screen) managedDetails(m model.ManagedBrowserProfileView) {
	proxy, tone := b.proxyMode(m.ProxyMode), s.Palette.Text
	if m.EffectiveProxy != "" {
		visible := b.visible(m.EffectiveProxy, "•••")
		if visible != "•••" {
			ep, proto := compactProxyEndpoint(visible)
			visible = join(proto, ep)
		}
		proxy, tone = visible, statusOK
	}
	issue := b.proxyWarning(m.EffectiveProxyStatus)
	if issue != "" {
		tone = statusWarning
	}
	b.spec("browserAccountSpecProxy", proxy, issue, tone, func() {
		if issue != "" {
			kit.Icon("triangle-alert", 13)
		} else {
			kit.Icon("network", 13)
		}
	}, func() {
		if issue != "" {
			badge(b.T("browserProxyStatusWarningBadge"), tone)
		} else if proxy != b.proxyMode(m.ProxyMode) {
			ui.Text(b.proxyMode(m.ProxyMode)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.MaxWidth(s.Percent(30))).TooltipTruncated()
		}
	})
	fp, detail, mode := b.T("browserFingerprintModeOff"), "", ""
	if m.FingerprintMode != model.BrowserFingerprintModeOff && m.BrowserEngine != model.BrowserEngineGecko {
		fp = cmp.Or(b.visible(m.FingerprintSummary, ""), b.T("browserFingerprintModeIsolated"))
		mode = b.T("browserFormFingerprintAutoBadge")
		if v := m.EffectiveFingerprint; v != nil && !b.Private {
			fp = join(fingerprintID(v.FingerprintID), b.visible(v.WebGLShortName, ""))
			detail = fmt.Sprintf("%dC / %dG · %d×%d", v.HardwareConcurrency, v.DeviceMemory, v.WindowWidth, v.WindowHeight)
			if v.IsCustomized {
				mode = b.T("browserFormFingerprintCustomizedBadge")
			}
		}
	}
	b.spec("browserAccountSpecFingerprint", fp, detail, s.Palette.Text, func() { kit.Icon("fingerprint-pattern", 13) }, func() {
		if mode != "" {
			ui.Text(mode).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.MaxWidth(s.Percent(30))).TooltipTruncated()
		}
	})
	locale := join(cmp.Or(b.visible(m.EffectiveTimezone, ""), b.T("browserTimezoneModeSystem")), b.visible(m.Language, ""))
	b.spec("browserAccountSpecLocale", locale, "", s.Palette.Text, func() { kit.Icon("globe", 13) }, func() {
		ui.Text(b.timezoneName(m.TimezoneMode)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.MaxWidth(s.Percent(30))).TooltipTruncated()
	})
	b.spec("browserAccountSpecDirectory", shortPath(b.visible(m.DirectoryPath, "•••")), sizeText(m.DiskBytes), s.Palette.Text, func() { kit.Icon("folder-open", 13) }, func() {
		if m.DirectoryPath != "" {
			action(b.T("browserFormRevealFolder"), textAction, func() { kit.Icon("external-link", 11) }).Style(xs, s.Height(24), s.MaxWidth(118)).OnClick(func() { b.reveal(m.DirectoryPath) })
		}
	})
}

// 配置邮箱仅来自本机 Profile 元数据，不能据此认定当前网页的登录身份。
func (b *screen) loginWarning(e *environment, id string, t target) string {
	expected := e.accounts[id].email
	if expected == "" {
		return ""
	}
	actual := e.effective(t, id)
	var detected string
	if actual.Mode == model.BrowserTargetSystemDefault {
		return b.T("browserLoginWarningUnbound")
	}
	if i, ok := e.profiles[actual.ProfileID]; ok && e.ManagedProfiles[i].BrowserEngine == model.BrowserEngineChromium {
		detected = e.ManagedProfiles[i].DetectedEmail
	} else if i, ok := e.system[confirmed(actual)]; ok && actual.ProfileDirectory != "" && e.SystemProfiles[i].Engine == model.BrowserEngineChromium {
		detected = e.SystemProfiles[i].DetectedEmail
	} else {
		return b.T("browserLoginWarningUnknown")
	}
	detected = strings.TrimSpace(detected)
	if detected == "" {
		return b.T("browserLoginWarningUnlogged", "email", b.email(expected))
	}
	if !strings.EqualFold(expected, detected) {
		return b.T("browserLoginWarningMismatch", "detected", b.email(detected))
	}
	return ""
}

func (b *screen) setDefault(t target, done func()) {
	svc := b.Svc
	b.write(func() error { return svc.SetDefaultExternalBrowser(t) }, func() {
		b.Toast(b.T("browserToastDefaultSaved"))
		if done != nil {
			done()
		}
	})
}

func (b *screen) saveBinding(e *environment, id string, t target, done func()) {
	save := func() {
		latest := b.data.Peek()
		if _, exists := latest.accounts[id]; !exists || latest.binding(id) != e.binding(id) || !latest.available(t) {
			b.Toast(b.T("accountsRelayConfigStale"))
			return
		}
		svc := b.Svc
		b.write(func() error { return svc.BindAccountBrowserProfile(id, t) }, func() {
			b.Toast(b.T("browserToastBound"))
			if done != nil {
				done()
			}
		})
	}
	old := e.binding(id)
	if old.Mode == model.BrowserTargetSystemDefault && !old.NeedsConfirmation {
		save()
		return
	}
	to := b.targetName(e, t)
	if t.Mode == model.BrowserTargetSystemDefault {
		to = b.T("browserFollowGlobal")
	}
	detail := b.accountName(e, id) + "\n" + b.targetName(e, old) + " → " + to
	if old.NeedsConfirmation {
		detail += "\n" + b.T("backupBrowserConfirmLocal")
	}
	b.Confirm(b.T("browserAccountActionSaveBind"), detail, save)
}
