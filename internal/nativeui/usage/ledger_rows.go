package usage

import (
	"cmp"
	"math"
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
)

func (d *dashboard) columns(group int) {
	ui.Row().Style(s.Gap(8), s.Padding(8, 14), s.Background(kit.Colors().Low.Alpha(.8)), muted, s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(s.Palette.Border.Alpha(.55))).Children(func() {
		ui.Text(d.T("usageWbLedgerColRank")).Style(s.Width(36), s.SingleLine(true))
		ui.Text(d.T([...]string{"usageWbLedgerColModel", "usageWbLedgerColProject", "usageWbLedgerColSession"}[group])).Style(s.Grow(2.8), s.SingleLine(true))
		ui.Text(d.T("usageWbLedgerColShare")).Style(s.Grow(1), s.SingleLine(true))
		if group == groupProject {
			cell(d.T("usageWbLedgerColSessions"), 56)
		}
		cell(d.T("usageWbLedgerColCalls"), 46)
		cell(d.T("usageWbLedgerColTokens"), 80)
		cell(d.T("usageWbLedgerColCost"), 66)
		cell(d.T("usageWbLedgerColSavings"), 66)
		if group != groupProject {
			ui.Box().Style(s.Width(24))
		}
	})
}

func (d *dashboard) ledgerRow(v *snapshot, m currency, e entry, index, order int, largest float64) {
	id := cmp.Or(e.id, "#"+strconv.Itoa(index))
	open := func() bool { return d.expanded.Get() == id }
	ratio := 0.
	if largest > 0 && e.metric(order) > 0 {
		ratio = max(.08, e.metric(order)/largest)
	}
	item := ui.Row().Group().Style(s.Gap(8), s.Padding(8, 14), s.MinHeight(38), s.FontSize(12), s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(s.Palette.Border.Alpha(.42)), hover, s.Pressed(s.Scale(.995)), s.When(open, s.Background(s.Palette.Accent.Alpha(.055))), s.When(e.dim,
			s.Opacity(.5))).Role(ui.RoleButton).Focusable().Label(e.title).OnClick(func() {
		if d.expanded.Peek() == id {
			d.expanded.Set("")
		} else {
			d.expanded.Set(id)
		}
	})
	item.Children(func() {
		ui.Row().Style(s.Width(36), s.Gap(2), muted).Children(func() {
			kit.Icon("chevron-right", 12).Style(s.TextColor(s.Palette.TextMuted), s.GroupHover(s.TextColor(s.Palette.Accent)), s.When(open, s.Rotate(90)),
				ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.CubicBezier(.4, 0, .2, 1)}}))
			ui.Text(strconv.Itoa(index+1)).Style(mono, s.FontWeight(s.Bold), s.When(index < 3, s.TextColor(kit.TitleColor())))
		})
		ui.Column().Style(s.Grow(2.8), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Row().Style(s.Gap(6)).Children(func() {
				if e.project != nil {
					if e.project.WorkspacePath != "" {
						kit.Icon("folder-open", 13).Style(s.TextColor(kit.TitleColor()))
					} else {
						kit.Icon("folder", 13).Style(s.TextColor(s.Palette.TextMuted))
					}
				}
				if e.session != nil {
					sourceIcon(e.session.Source, 12).Style(s.TextColor(s.Palette.TextMuted))
				}
				ui.Text(e.title).Style(s.FontWeight(s.Semibold), s.SingleLine(true), s.TextColor(s.Palette.Text), s.GroupHover(s.TextColor(s.Palette.Accent)), hoverMotion).Tooltip(e.title)
				if e.model != nil {
					d.priceBadge(v, e)
				}
			})
			if e.session != nil {
				ui.Text(e.detail).Style(muted, s.PaddingLeft(18), s.SingleLine(true)).Tooltip(e.detail)
			}
		})
		d.ledgerMetrics(v, e, m, index, ratio)
	})
	ui.Dynamic(func() {
		if !open() {
			return
		}
		ui.Column().Style(s.Padding(10, 14), s.Margin(2, 12, 10, 12), s.Gap(8), s.Radius(12), s.Background(kit.Colors().Low), s.BorderWidth(1),
			s.BorderColor(s.Palette.Border.Alpha(.7)),
			s.Enter(s.Collapse(true), s.Opacity(0)), s.Exit(s.Collapse(true), s.Opacity(0)),
			ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: easeOut}})).Children(func() {
			if e.model != nil || e.session != nil {
				if e.session != nil || len([]rune(e.title)) > 18 {
					ui.Text(e.title).Style(s.FontWeight(s.Semibold))
				}
				if e.detail != "" {
					ui.Text(e.detail).Style(muted)
				}
			}
			switch {
			case e.model != nil:
				d.modelActions(v, *e.model)
			case e.project != nil:
				d.projectDetail(v, m, e.project.WorkspacePath, order)
			case e.session != nil:
				d.sessionActions(*e.session)
			}
			d.breakdown(e.parts, e.tokens)
		})
	})
}

func (d *dashboard) ledgerMetrics(v *snapshot, e entry, m currency, index int, ratio float64) {
	// 分页或排序后行号会复用，不能把上一个模型的金额过渡到另一个模型。
	slot := index % pageSize
	key := "row" + strconv.Itoa(slot)
	identity := strconv.Itoa(d.group.Peek()) + ":" + e.id
	if d.rows[slot] != identity {
		for _, suffix := range []string{"share", "Sessions", "Calls", "Tokens", "price", "saved"} {
			delete(d.values, key+suffix)
		}
		d.rows[slot] = identity
	}
	ink := kit.Colors().Primary.Alpha(.65)
	if index == 0 {
		ink = kit.Colors().Primary
	}
	fillBar(tween(d.values, key+"share", ratio, progressMotion), ink)
	count := func(n float64) string { return d.count(int64(math.Round(n))) }
	if e.project != nil {
		d.counter(key+"Sessions", float64(e.project.SessionCount), count).Style(s.Width(56), s.TextAlign(s.End))
	}
	d.counter(key+"Calls", float64(e.calls), count).Style(s.Width(46), s.TextAlign(s.End)).Tooltip(d.count(e.calls))
	d.tokenCounter(key+"Tokens", e.tokens).Style(s.Width(80), s.TextAlign(s.End)).Tooltip(d.count(e.tokens))
	if e.priced {
		d.counter(key+"price", m.convert(e.cost), func(n float64) string { return approx(e.lower) + m.amount(n) }).Style(s.Width(66), s.TextAlign(s.End),
			s.FontWeight(s.Semibold)).Tooltip(m.alternate(e.cost))
	} else if e.model != nil {
		text := d.T("usageCostUnavailable")
		action(text, func() { d.openEditor(v, *e.model) }).Style(s.Width(66), s.Padding(2, 4), s.Radius(6), s.TextColor(s.Palette.Accent), s.BorderWidth(1),
			s.BorderColor(s.Palette.Accent.Alpha(.35)), s.Background(s.Palette.Accent.Alpha(.1))).Tooltip(d.T("usagePricingConfigureBtn")).
			Children(func() { ui.Text(text).Style(s.SingleLine(true)) })
	} else {
		cell("—", 66).Style(muted)
	}
	if e.priced && e.saved > 0 && (!m.cny || m.convert(e.saved) >= .01) {
		d.counter(key+"saved", m.convert(e.saved), func(n float64) string { return "-" + m.amount(n) }).Style(s.Width(66), s.TextAlign(s.End),
			s.FontWeight(s.Semibold), s.TextColor(s.Palette.Success)).Tooltip(m.alternate(e.saved))
	} else {
		cell("—", 66).Style(muted)
	}
	if e.model != nil {
		kit.IconButton("sliders-horizontal", d.T("usagePricingEditTooltip"), func() { d.openEditor(v, *e.model) }).Style(s.Width(24), s.Height(22),
			s.TextColor(s.Palette.TextMuted), s.Opacity(.6), s.GroupHover(s.Opacity(1)), s.GroupFocusWithin(s.Opacity(1)))
	} else if e.session != nil {
		kit.IconButton("arrow-up-right", d.T("usageWbSessionOpenAction"), func() { d.OpenSession(e.id) }).Style(s.Width(24), s.Height(22),
			s.TextColor(s.Palette.TextMuted), s.Opacity(.6), s.GroupHover(s.Opacity(1)), s.GroupFocusWithin(s.Opacity(1)))
	}
}

func (d *dashboard) breakdown(c composition, total int64) {
	if c.total() == 0 {
		return
	}
	row(func() { d.tokenStrip(c, false) })
	ui.Row().Style(s.Wrap(true), s.GapX(16), s.GapY(4)).Children(func() {
		for i, n := range c {
			if n <= 0 {
				continue
			}
			label := d.T(dimKeys[i])
			hint := label + " · " + d.count(n) + " · " + share(float64(n)/float64(max(total, c.total())))
			if i == 5 {
				hint += " · " + d.T("usageUnattributedHint")
			}
			ui.Row().Style(s.Gap(4), s.FontSize(11)).Tooltip(hint).Children(func() {
				dot(dimColors[i], 7)
				ui.Text(label).Style(muted)
				ui.Text(d.tokens(n)).Style(mono, s.FontWeight(s.Semibold))
				ui.Text(share(float64(n)/float64(max(total, c.total())))).Style(mono, muted)
			})
		}
	})
}

func (d *dashboard) priceBadge(v *snapshot, e entry) {
	for _, key := range []string{e.model.PricingOverrideKey, e.model.PricingResponseKey, e.model.PricingTargetKey} {
		override, ok := lookupPrice(v.prices, key)
		if key == "" || !ok {
			continue
		}
		if override.Mode == "free" || override.Mode == "custom" {
			ui.Text(d.priceDescription(override)).Style(s.FontSize(11), s.FontWeight(s.Semibold), s.Radius(4), s.Padding(1, 6), s.TextColor(s.Palette.Accent),
				s.Background(s.Palette.Accent.Alpha(.11)), s.SingleLine(true))
		}
		return
	}
}
