package browsers

import (
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type quickLink struct {
	label, url string
	icon       func()
}

var quickGroups = []struct {
	name  string
	links []quickLink
}{
	{"accountsQuickLinksGroupEligibility", []quickLink{
		{"accountsQuickLinkProBenefits", "https://me.developers.google.com/benefits", func() { kit.Icon("gift", 14) }},
		{"accountsQuickLinkCountryTerms", "https://policies.google.com/terms", func() { kit.Icon("map-pin", 14) }},
		{"accountsQuickLinkCountryAssociation", "https://policies.google.com/country-association-form", func() { kit.Icon("globe", 14) }},
		{"accountsQuickLinkLanguage", "https://myaccount.google.com/language", func() { kit.Icon("languages", 14) }},
		{"accountsQuickLinkAgeVerification", "https://myaccount.google.com/age-verification", func() { kit.Icon("shield-check", 14) }},
		{"accountsQuickLinkBirthday", "https://myaccount.google.com/birthday", func() { kit.Icon("calendar", 14) }},
	}},
	{"accountsQuickLinksGroupBilling", []quickLink{
		{"accountsQuickLinkGoogleOne", "https://one.google.com/settings", func() { kit.Icon("sparkles", 14) }},
		{"accountsQuickLinkAllSubscriptions", "https://myaccount.google.com/subscriptions", func() { kit.Icon("receipt", 14) }},
		{"accountsQuickLinkPlaySubscriptions", "https://play.google.com/store/account/subscriptions", func() { kit.Icon("shopping-bag", 14) }},
		{"accountsQuickLinkPaymentMethods", "https://payments.google.com/gp/w/home/paymentmethods", func() { kit.Icon("credit-card", 14) }},
		{"accountsQuickLinkPaymentProfile", "https://payments.google.com/gp/w/home/settings", func() { kit.Icon("wallet", 14) }},
		{"accountsQuickLinkFamilyGroup", "https://myaccount.google.com/family", func() { kit.Icon("users", 14) }},
	}},
	{"accountsQuickLinksGroupSecurity", []quickLink{
		{"accountsQuickLinkThirdPartyAccess", "https://myaccount.google.com/connections", func() { kit.Icon("key-round", 14) }},
		{"accountsQuickLinkTwoStepVerification", "https://myaccount.google.com/two-step-verification", func() { kit.Icon("shield", 14) }},
		{"accountsQuickLinkRecoveryEmail", "https://myaccount.google.com/recovery/email", func() { kit.Icon("mail", 14) }},
		{"accountsQuickLinkDeviceActivity", "https://myaccount.google.com/device-activity", func() { kit.Icon("smartphone", 14) }},
		{"accountsQuickLinkSecurityOverview", "https://myaccount.google.com/security", func() { kit.Icon("lock", 14) }},
		{"accountsQuickLinkDeleteServices", "https://myaccount.google.com/deleteservices", func() { kit.Icon("trash-2", 14) }},
	}},
}

func (b *screen) quickLinks(e *environment, id string, initial target, back func()) {
	search, copied := ui.NewSignal(""), ui.NewSignal("")
	copyLink := b.copyFeedback(copied)
	selected := ui.NewSignal(initial)
	blocked := func() bool { return b.busy() || !e.canPreview(id, selected.Get()) }
	open := func(raw string) { b.launch(id, e.override(id, selected.Peek()), raw) }
	openTip := ui.NewMemo(func() string {
		t := e.effective(selected.Get(), id)
		if t.Mode == model.BrowserTargetSystemDefault {
			return b.T("accountsQuickLinksOpenTooltip")
		}
		return b.T("browserQuickLinksOpenTooltipDynamic", "target", b.targetName(e, t))
	})
	ui.Row().Style(s.Gap(12)).Children(func() {
		ui.Box().Style(s.Size(36), s.Radius(8), s.Background(s.Palette.Accent.Alpha(.10)), s.BorderWidth(1), s.BorderColor(s.Palette.Accent.Alpha(.2)), s.Align(s.Center), s.Justify(s.Center)).Children(func() { kit.Icon("link-2", 18).Style(s.TextColor(kit.TitleColor)) })
		ui.Column().Style(flex, s.Gap(2)).Children(func() {
			ui.Text(b.T("accountsQuickLinksTitle")).Style(strong, s.FontSize(16), s.FontWeight(s.Bold))
			sub := b.T("accountsQuickLinksSubtitle")
			if id != "" {
				sub = b.T("browserQuickLinksFollowAccount", "email", b.accountName(e, id))
			}
			ui.Text(sub).Style(subtle, s.FontSize(12))
		})
		tool(b.T("commonClose"), 32, func() { kit.Icon("x", 16) }).OnClick(back)
	})
	ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
		ui.SearchField(search).Placeholder(b.T("accountsQuickLinksSearchPlaceholder")).Label(b.T("accountsQuickLinksTitle")).Style(fieldStyle, flex, s.MinWidth(180), s.Height(34), s.FontSize(12))
		b.quickTarget(e, id, selected)
	})
	ui.ScrollView().Scrollbars(false).Style(s.Grow(1), s.Gap(16)).Children(func() {
		ui.Dynamic(func() {
			t := selected.Get()
			if !e.canPreview(id, t) {
				warningRow(b.T("backupBrowserConfirmLocal"))
			} else if message := b.loginWarning(e, id, t); message != "" {
				warningRow(message)
			}
		})
		ui.Dynamic(func() {
			query := search.Get()
			found := false
			for _, group := range quickGroups {
				var items []quickLink
				for _, item := range group.links {
					if matches(query, b.T(item.label), b.T(item.label+"Desc"), item.url) {
						items = append(items, item)
					}
				}
				if len(items) == 0 {
					continue
				}
				found = true
				ui.Column().Style(s.Gap(8)).Children(func() {
					ui.Row().Style(s.PaddingX(2)).Children(func() {
						ui.Text(b.T(group.name)).Style(caption, s.FontWeight(s.Semibold), s.LetterSpacing(.275))
						kit.Spacer()
						ui.Text(strconv.Itoa(len(items))).Style(mono, s.FontSize(10))
					})
					columns(8, s.Repeat(2, s.Fr(1)), func() {
						for _, item := range items {
							b.quickCard(item, copied, copyLink, open, blocked, openTip)
						}
					})
				})
			}
			if !found {
				ui.Text(b.T("accountsQuickLinksEmpty")).Style(kit.MutedStyle, s.PaddingY(40), s.TextAlign(s.Center))
			}
		})
	})
	ui.Row().Style(s.Gap(8), s.PaddingTop(4)).Children(func() {
		ui.Text(b.T("accountsQuickLinksFooterHint")).Style(caption, flex, s.SingleLine(true))
		action(b.T("browserFormBack"), outlined, nil).OnClick(back)
	})
}

// 快捷链接的临时选择不写回上一级尚未保存的账号绑定。
func (b *screen) quickTarget(e *environment, id string, selected *ui.Signal[target]) {
	visible := ui.NewSignal(false)
	name := func() string { return b.targetName(e, e.effective(selected.Get(), id)) }
	label := b.T("browserQuickLinksEnvLabel")
	ui.Row().Style(s.Gap(6), s.MaxWidth(s.Fill)).Children(func() {
		ui.Text(label).Style(caption, s.SingleLine(true))
		anchor := ui.ButtonBase().Label(label).Tooltip(name).Expanded(visible).Style(interactive, outlined, small, s.Width(230), s.Shrink(1), targetStyle).OnClick(func() { visible.Set(!visible.Peek()) }).Children(func() {
			ui.DynamicOn(selected.Get, func(t target) { b.targetLabel(e, e.effective(t, id)) })
			kit.Icon("chevron-down", 13).Style(s.TextColor(s.Palette.TextMuted), s.When(visible, s.Rotate(180)), s.When(motionAllowed, feedback))
		})
		ui.Popover(anchor, visible, func(panel ui.Element) {
			panel.Style(s.Width(365), s.MaxWidth(s.Percent(88)), s.MaxHeight(310), s.Padding(8), s.Gap(6), s.Radius(12), s.Origin(1, 0), s.When(motionAllowed, s.Enter(s.Scale(.97), s.Opacity(0)), transition(150, ui.CubicBezier(0, 0, .58, 1))))
			query := ui.NewSignal("")
			ui.SearchField(query).Label(b.T("browserSearchPlaceholder")).Placeholder(b.T("browserSearchPlaceholder")).Style(fieldStyle, s.Width(s.Fill)).Focus()
			ui.ScrollView().Scrollbars(false).Style(s.MaxHeight(240)).Children(func() {
				ui.Dynamic(func() { b.targetOptions(e, id, query.Get(), selected, func(target) { visible.Set(false) }) })
			})
		}, ui.Placement{Align: s.End})
	})
}

// 复制结果只回写最后一次点击，页面退出后取消旧回调和成功提示计时器。
func (b *screen) copyFeedback(copied *ui.Signal[string]) func(quickLink) {
	c := ui.Current()
	var cancel func()
	seq := 0
	clear := func() {
		seq++
		if cancel != nil {
			cancel()
			cancel = nil
		}
	}
	ui.OnCleanup(clear)
	return func(item quickLink) {
		clear()
		request := seq
		c.WriteClipboardThen(item.url, func(err error) {
			if request != seq {
				return
			}
			if err != nil {
				copied.Set("")
				b.Toast(b.T("commonCopyFailed"))
				return
			}
			copied.Set(item.label)
			b.Toast(b.T("accountsQuickLinksCopied", "label", b.T(item.label)))
			cancel = c.After(1600*time.Millisecond, func() { copied.Set("") })
		})
	}
}

func (b *screen) quickCard(item quickLink, copied *ui.Signal[string], copyLink func(quickLink), open func(string), blocked func() bool, openTip *ui.Memo[string]) {
	label, desc := b.T(item.label), b.T(item.label+"Desc")
	success := func() bool { return copied.Get() == item.label }
	copyItem := func() { copyLink(item) }
	ui.Row().Style(s.Radius(12), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.65)), s.Background(s.Palette.Surface.Alpha(.65)),
		s.When(motionAllowed, feedback), s.When(success, s.BorderColor(statusOK))).Children(func() {
		ui.ButtonBase().Label(label).Tooltip(desc).Style(interactive, flex, s.Padding(10, 12), s.Align(s.Start), s.Gap(10), s.Radius(11, 0, 0, 11),
			s.Hover(s.Background(s.Palette.Text.Alpha(.04))), s.Pressed(s.Background(s.Palette.Text.Alpha(.08)))).OnClick(copyItem).Children(func() {
			ui.Box().Style(s.Size(28), s.MarginTop(2), s.Radius(8), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.TextColor(kit.TitleColor), s.Background(s.Palette.Accent.Alpha(.10)),
				s.When(item.label == "accountsQuickLinkDeleteServices", s.TextColor(s.Palette.Danger), s.Background(s.Palette.Danger.Alpha(.10)))).Children(item.icon)
			ui.Column().Style(flex).Children(func() {
				ui.Text(label).Style(strong, s.FontSize(12), s.LineHeight(1.34))
				ui.Text(desc).Style(subtle, s.FontSize(11), s.LineHeight(1.375), s.MarginTop(2))
				ui.Text(strings.TrimPrefix(item.url, "https://")).Style(mono, s.FontSize(10), s.LineHeight(1.5), s.MarginTop(4)).Tooltip(item.url)
			})
		})
		ui.Row().Style(s.Gap(2), s.PaddingRight(8)).Children(func() {
			tool(b.T("accountsQuickLinksCopyTooltip"), 28, func() {
				ui.Show(success, func() { kit.Icon("check", 14).Style(s.TextColor(statusOK)) }, func() { kit.Icon("copy", 14) })
			}).Label(join(b.T("accountsQuickLinksCopyTooltip"), label)).OnClick(copyItem)
			tool(b.T("browserActionOpen"), 28, func() { kit.Icon("external-link", 14) }).Label(func() string { return join(openTip.Get(), label) }).Tooltip(openTip).Disabled(blocked).OnClick(func() { open(item.url) })
		})
	})
}
