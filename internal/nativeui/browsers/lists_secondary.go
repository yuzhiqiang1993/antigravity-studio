package browsers

import (
	"cmp"
	"fmt"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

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
	ui.Row().Style(s.Gap(8), s.Radius(10), s.Padding(8, 12), s.Background(s.Palette.Accent.Alpha(.06))).Children(func() {
		kit.Icon("info", 13).Style(s.TextColor(kit.TitleColor))
		ui.Text(b.T("browserSystemReadOnlyHint")).Style(caption, flex, s.FontSize(11.5))
	})
	for _, id := range order {
		items := groups[id]
		ui.Column().Style(tableCardStyle).Children(func() {
			ui.Row().Style(tableHeaderStyle, s.Padding(0, 16), s.Gap(8)).Children(func() {
				b.brand(id, items[0].Engine, 13, false)
				ui.Text(b.kernelName(e, id)).Style(subtle, s.FontSize(12), s.FontWeight(s.Semibold))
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
	ui.Row().Style(rowStyle, s.Wrap(true), s.Align(s.Center)).Children(func() {
		ui.Column().Style(flex, s.MinWidth(220), s.Gap(2)).Children(func() {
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
				ui.Text(email).Style(mono).TruncateMiddle().Tooltip(join(email, b.boundNames(e, bound)))
			}
		})
		ui.Row().Style(s.Gap(6), s.Wrap(true), s.Align(s.Center)).Children(func() {
			if sp.IsRunning {
				action(b.T("browserActionCloseInstance"), outlined, func() { kit.Icon("power", 12) }).Style(xs).Disabled(b.busy).OnClick(func() { b.closeTarget(t, b.targetName(e, t)) })
			}
			if match != "" && e.binding(match) != t {
				label := b.T("browserActionQuickBindAccount", "email", b.accountName(e, match))
				action(label, tonal, func() { kit.Icon("link-2", 11) }).Style(xs, s.MaxWidth(171)).Tooltip(label).Disabled(b.busy).OnClick(func() { b.saveBinding(e, match, t, nil) })
			}
			action(b.T("browserActionOpen"), outlined, func() { kit.Icon("external-link", 12) }).Style(xs).Disabled(b.busy).OnClick(func() { b.launch("", &t, "") })
			if len(e.ids) > 0 {
				action(b.T("browserActionBindAccount"), outlined, nil).Style(xs).Disabled(b.busy).OnClick(func() { b.picker.Set(e.bindingRequest(t)) })
			}
			if t != e.DefaultTarget {
				tool(b.T("browserActionSetDefault"), 26, func() { kit.Icon("star", 13) }).Style(s.Hover(s.TextColor(s.Palette.Accent), s.Background(quietHover))).Disabled(b.busy).OnClick(func() { b.setDefault(t, nil) })
			}
		})
	})
}

func (b *screen) accountList(e *environment, query string) {
	var ids []string
	for _, id := range e.ids {
		bound := e.binding(id)
		if matches(query, b.accountName(e, id), b.targetName(e, e.effective(bound, id))) {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		b.empty(accountTab, query)
		return
	}
	cols := s.Of(s.Width(s.Fill), s.Columns(s.Tracks(s.Fr(1.18), s.Fr(1.15), s.Fr(1.05), s.Fixed(204))), s.GapX(14), s.Align(s.Center), s.Padding(0, 16))
	ui.Column().Style(tableCardStyle).Children(func() {
		ui.Box().Style(tableHeaderStyle, cols).Children(func() {
			headerText(b.T("quotaValueSamplesAccount"), false)
			headerText(b.T("browserAnomalyEnvLabel"), false)
			headerText(b.T("browserAccountSpecProxy"), false)
			ui.Box()
		})
		for _, id := range ids {
			b.accountRow(e, id, e.binding(id), cols)
		}
	})
}

func (b *screen) accountLoginMismatch(e *environment, id string, bound target) (msg string, severe bool) {
	expected := e.accounts[id].email
	if expected == "" {
		return "", false
	}
	actual := e.effective(bound, id)
	var detected string
	if i, ok := e.profiles[actual.ProfileID]; ok && e.ManagedProfiles[i].BrowserEngine == model.BrowserEngineChromium {
		detected = strings.TrimSpace(e.ManagedProfiles[i].DetectedEmail)
	} else if i, ok := e.system[confirmed(actual)]; ok && actual.ProfileDirectory != "" && e.SystemProfiles[i].Engine == model.BrowserEngineChromium {
		detected = strings.TrimSpace(e.SystemProfiles[i].DetectedEmail)
	}
	if detected != "" && !strings.EqualFold(expected, detected) {
		return b.T("browserLoginWarningMismatch", "detected", b.email(detected)), true
	}
	return b.loginWarning(e, id, bound), false
}

func (b *screen) accountRow(e *environment, id string, bound target, cols s.Attr) {
	actual := e.effective(bound, id)
	name := b.targetName(e, actual)
	idx, managed := e.profiles[actual.ProfileID]
	if managed {
		name = b.managedName(e, e.ManagedProfiles[idx])
	}
	running := e.targetRunning(actual)
	following := bound.Mode == model.BrowserTargetSystemDefault
	ui.Box().Style(
		cols, s.MinHeight(56), s.PaddingY(7), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border.Alpha(.34)),
		s.When(running, s.Background(statusOK.Alpha(.045))),
		s.Hover(s.Background(s.Palette.Accent.Alpha(.035))), s.When(motionAllowed, feedback),
	).Children(func() {
		if running {
			ui.Box().IgnoreInput(true).AccessHidden(true).Style(
				s.Position(s.Absolute), s.Left(0), s.Top(0), s.Bottom(0), s.Width(3), s.Background(statusOK),
			)
		}
		ui.Column().Style(s.MinWidth(0), s.Gap(3)).Children(func() {
			ui.Text(b.accountName(e, id)).Style(s.MaxLines(2), s.FontWeight(s.Semibold), s.FontSize(12.5), s.LineHeight(1.35)).TruncateMiddle().TooltipTruncated()
			if bound.NeedsConfirmation {
				badge(b.T("backupBrowserReview"), statusWarning)
			}
			if msg, severe := b.accountLoginMismatch(e, id, bound); severe {
				ui.Text(msg).Style(line, warning, s.FontSize(11)).TooltipTruncated()
			}
		})
		b.accountTargetCell(e, actual, name, following, managed, idx, running)
		b.accountStatusCell(e, id, bound, managed, idx)
		b.accountActionsCell(e, id, bound, actual, managed, idx, running)
	})
}

func (b *screen) accountTargetCell(e *environment, actual target, name string, following, managed bool, idx int, running bool) {
	ui.Row().Style(s.MinWidth(0), s.Gap(8), s.Align(s.Center)).Children(func() {
		if managed {
			m := e.ManagedProfiles[idx]
			b.brand(m.BrowserID, m.BrowserEngine, 13, false)
		} else if i, ok := e.kernels[actual.BrowserID]; ok {
			b.brand(actual.BrowserID, e.Browsers[i].Engine, 13, false)
		} else {
			kit.Icon("globe", 13).Style(s.TextColor(s.Palette.TextMuted))
		}
		ui.Column().Style(flex, s.Gap(2)).Children(func() {
			ui.Text(name).Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(s.Palette.Text),
				s.When(following, s.TextColor(s.Palette.TextMuted)), s.SingleLine(true), s.MinWidth(0)).TruncateMiddle().Tooltip(b.targetName(e, actual))
			if following {
				ui.Text(b.T("browserFollowGlobal")).Style(s.FontSize(10.5), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
			} else if running {
				ui.Text(b.T("browserRunningBadge")).Style(s.FontSize(10.5), s.FontWeight(s.Medium), s.TextColor(statusOK), s.SingleLine(true))
			}
		})
	})
}

func (b *screen) accountStatusCell(e *environment, id string, bound target, managed bool, idx int) {
	if managed {
		b.managedProxyCell(e.ManagedProfiles[idx])
		return
	}
	msg, _ := b.accountLoginMismatch(e, id, bound)
	ui.Row().Style(s.MinWidth(0), s.Gap(5), s.Align(s.Center)).Tooltip(msg).Children(func() {
		ui.Text("—").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Opacity(.55))
	})
}

func (b *screen) accountActionsCell(e *environment, id string, bound, actual target, managed bool, idx int, running bool) {
	ui.Row().Style(s.Gap(4), s.Justify(s.End), s.Align(s.Center)).Children(func() {
		if running {
			closeName := b.targetName(e, actual)
			action(b.T("browserActionCloseInstance"), outlined, func() { kit.Icon("power", 12).Style(s.TextColor(statusWarning)) }).
				Style(xs, s.BorderColor(statusWarning.Alpha(.48)), s.TextColor(statusWarning), s.Hover(s.Background(statusWarning.Alpha(.10)))).
				Disabled(b.busy).OnClick(func() { b.closeTarget(actual, closeName) })
		} else {
			action(b.T("browserActionOpen"), outlined, func() { kit.Icon("external-link", 12).Style(s.TextColor(kit.TitleColor)) }).
				Style(xs, s.TextColor(kit.TitleColor), s.Hover(s.Background(s.Palette.Accent.Alpha(.09)), s.BorderColor(s.Palette.Accent.Alpha(.42)))).
				Disabled(func() bool { return actual.NeedsConfirmation || b.busy() }).OnClick(func() { b.launch(id, nil, "") })
		}
		action(b.T("browserAnomalyEnvSwitch"), textAction, nil).Style(xs, s.TextColor(s.Palette.TextMuted),
			s.Hover(s.Background(quietHover), s.TextColor(s.Palette.Text))).Disabled(b.busy).OnClick(func() { b.picker.Set(&pickRequest{accountID: id}) })
		b.more(func(menu *ui.Menu) {
			if running {
				menu.Item(b.T("browserActionOpen")).Disabled(actual.NeedsConfirmation).OnClick(func() { b.launch(id, nil, "") })
			}
			menu.Item(b.T("browserAccountActionCreateBind")).OnClick(func() { b.editor.Set(&editRequest{accountID: id}) })
			if managed {
				menu.Item(b.T("browserAccountSpecEdit")).OnClick(func() { b.editor.Set(&editRequest{profile: e.ManagedProfiles[idx]}) })
			}
			if bound.Mode != model.BrowserTargetSystemDefault {
				menu.Item(b.T("backupBrowserUnbindLocal")).Danger().OnClick(func() { b.saveBinding(e, id, target{Mode: model.BrowserTargetSystemDefault}, nil) })
			}
		})
	})
}
