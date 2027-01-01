package accounts

import (
	"cmp"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

type comparison struct {
	pair [2]*entry
	tab  int
}

func (v *page) compare(items []*entry) {
	all := v.data.Peek().accounts
	if len(all) < 2 || len(items) == 0 || len(items) > 2 {
		return
	}
	left, right := items[0].ID, ""
	if len(items) == 2 {
		right = items[1].ID
	} else {
		for _, e := range all {
			if e.ID == left {
				continue
			}
			if right == "" || e.IsActive || e.login != "" {
				right = e.ID
			}
			if e.login != "" {
				break
			}
		}
	}
	v.openDialog(sheetOptions{title: v.T("accountsCompare"), subtitle: v.T("accountsLocalUsageHint"), icon: "columns-2", width: 760,
		footer: func(d *sheet) { kit.DialogOutlineButton(d.T("commonClose"), "", d.close) }}, func(d *sheet) {
		tab := ui.NewSignal(v.tab.Peek())
		a, b := ui.NewSignal(left), ui.NewSignal(right)
		kit.Segmented(tab, "Gemini", "Claude").FillEqually()
		ui.Dynamic(func() {
			snap := v.data.Get()
			if snap == nil {
				return
			}
			ids := make([]string, 0, len(snap.accounts))
			byID := make(map[string]*entry, len(snap.accounts))
			for _, e := range snap.accounts {
				byID[e.ID] = e
				ids = append(ids, e.ID)
			}
			ui.Row().Style(line).Children(func() {
				d.comparisonPicker(a, b, "1", ids, byID)
				kit.IconButton("arrow-left-right", d.T("accountsCompareSwap"), func() { left, right := a.Peek(), b.Peek(); a.Set(right); b.Set(left) })
				d.comparisonPicker(b, a, "2", ids, byID)
			})
			ui.Dynamic(func() {
				pair := [2]*entry{byID[a.Get()], byID[b.Get()]}
				if pair[0] == nil || pair[1] == nil || pair[0] == pair[1] {
					kit.Muted(d.T("browserAccountChoose"))
					return
				}
				c := comparison{pair: pair, tab: tab.Get()}
				d.comparisonSummary(c)
				d.comparisonWindows(c)
				d.comparisonModels(c)
			})
		})
		if v.Svc != nil {
			v.loadValues()
		}
	})
}

// 触发器只占半栏，弹层按邮箱和套餐留足宽度。键盘查找与读屏仍使用完整的脱敏显示名。
func (d *sheet) comparisonPicker(current, other *ui.Signal[string], num string, ids []string, byID map[string]*entry) {
	label := func(id string) string {
		if e := byID[id]; e != nil && e.Profile.Email != "" {
			return d.Mask(e.Profile.Email)
		}
		return d.T("browserAccountChoose")
	}
	selected := func() string { return label(current.Get()) }
	sel := ui.SelectBase(current)
	sel.Trigger.Label(d.T("activityTraceAccount", "n", num)).Value(selected).Tooltip(selected).Style(kit.SelectTriggerStyle(sel.Open), stretch).Children(func() {
		ui.Row().Style(stretch).Children(func() {
			ui.DynamicOn(selected, func(email string) { accountAddress(email, s.Of(short, s.Shrink(1), s.MinWidth(0), s.FontSize(12))) })
		})
		kit.SelectChevron(sel.Open)
	})
	sel.Popup(func(panel ui.Element) {
		panel.Style(kit.PopupPanelStyle(), s.Width(430), s.MaxWidth(s.Percent(90)), s.MaxHeight(266))
		choices := func() []string {
			excluded := other.Get()
			return slices.DeleteFunc(slices.Clone(ids), func(id string) bool { return id == excluded })
		}
		sel.Items(choices, func(id string, item ui.Element) {
			item.FocusRing(false).Style(kit.DropdownOptionStyle(), s.Gap(6)).Children(func() {
				ui.Row().Style(stretch).Tooltip(label(id)).Children(func() { accountAddress(label(id), s.Of(short, s.MinWidth(0), s.Shrink(1))) })
				if e := byID[id]; e.tierLabel != "" {
					kit.DrawTierBadge(d.Page, kit.ResolveAccountTierKey(e.AccountInfo, e.quota), true)
				}
				kit.Icon("check", 14).Style(s.TextColor(kit.TitleColor), s.Opacity(0), s.When(func() bool { return current.Get() == id }, s.Opacity(1)))
			})
		}).RowHeight(36).ItemLabel(label).Scrollbars(false)
	}, ui.Placement{Align: s.Start, Offset: 5, EdgeMargin: 10, SwallowOutside: true})
}

func compareCells(label string, cells func()) {
	ui.Row().Style(line, s.MinHeight(27), s.Padding(4, 0), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border.Alpha(.35)), s.FontSize(12)).Children(func() {
		ui.Text(label).Style(s.Width(s.Percent(31)), s.TextColor(s.Palette.TextMuted), s.MaxLines(2), s.BreakAll(true)).TooltipTruncated()
		cells()
	})
}

func compareRow(label string, values [2]string) {
	compareCells(label, func() {
		for _, v := range values {
			ui.Text(cmp.Or(v, "—")).Style(stretch, s.Basis(0), s.TextAlign(s.End), s.FontWeight(s.Medium), s.MaxLines(2), s.BreakAll(true)).TooltipTruncated().Selectable()
		}
	})
}

func (c comparison) values(read func(*entry) string) [2]string {
	return [2]string{read(c.pair[0]), read(c.pair[1])}
}

func (d *sheet) comparisonSummary(c comparison) {
	ui.Column().Style(kit.DialogCardStyle, s.Gap(1)).Children(func() {
		d.compareHeading(c, "quotaValueSamplesAccount")
		compareCells(d.T("accountsComparePlan"), func() {
			for _, e := range c.pair {
				ui.Row().Style(stretch, s.Basis(0), s.Justify(s.End)).Children(func() {
					if e.tierLabel == "" {
						kit.Muted(d.T(cmp.Or(e.tier, "commonUnknown")))
						return
					}
					kit.DrawTierBadge(d.Page, kit.ResolveAccountTierKey(e.AccountInfo, e.quota), true)
				})
			}
		})
		compareRow(d.T("accountsCompareStatus"), c.values(func(e *entry) string {
			if e.Disabled {
				return d.T("accountsDisabled")
			}
			if e.issue != "" {
				return d.T(e.issue)
			}
			if e.quota == nil {
				return d.T("accountsNoQuotaData")
			}
			return d.T("accountsCompareHealthy")
		}))
		compareRow(d.T("relayDialogHostAccount"), c.values(func(e *entry) string { return e.login }))
		compareRow(d.T("accountsPoolShortLabel"), c.values(func(e *entry) string {
			if !e.inPool {
				return d.T("relayDialogStandbyExcluded")
			}
			if !d.data.Peek().relay.Enabled {
				return d.T("accountsPoolQuotaStatusPaused")
			}
			return d.T("accountsPoolQuotaStatusActive")
		}))
		family := []string{gemini, claude}[c.tab]
		ui.Dynamic(func() {
			compareRow(d.T("accountsModelFamily", "label", []string{"Gemini", "Claude"}[c.tab]), c.values(func(e *entry) string {
				if text, _ := d.runtimeLabel(e, family); text != "" {
					return text
				}
				return d.providerLabel([]string{e.GeminiStatus, e.ClaudeStatus}[c.tab])
			}))
		})
	})
}

func (d *sheet) compareHeading(c comparison, label string) {
	ui.Row().Style(line, s.MarginBottom(4)).Children(func() {
		ui.Text(d.T(label)).Style(s.Width(s.Percent(31)), s.FontWeight(s.Semibold), s.FontSize(13)).TooltipTruncated()
		for i, e := range c.pair {
			email := d.Mask(e.Profile.Email)
			name, _, _ := strings.Cut(email, "@")
			ui.Text([]string{"① ", "② "}[i]+name).Style(stretch, s.Basis(0), s.TextAlign(s.End), s.FontSize(11), s.TextColor(kit.TitleColor), s.SingleLine(true)).TruncateMiddle().Tooltip(email)
		}
	})
}

func (d *sheet) comparisonWindows(c comparison) {
	family := []string{gemini, claude}[c.tab]
	for i, label := range []string{"accountsQuotaFiveHour", "accountsQuotaWeekly"} {
		window := func(e *entry) *model.ModelQuotaInfo {
			if i == 0 {
				return e.windows[c.tab].five
			}
			return e.windows[c.tab].week
		}
		ui.Column().Style(kit.DialogCardStyle, s.Gap(1)).Children(func() {
			d.compareHeading(c, label)
			compareCells(d.T("accountsCompareBalance"), func() {
				for _, e := range c.pair {
					value, tone := "—", s.Palette.TextMuted
					if q := window(e); q != nil {
						remaining := q.DisplayRemaining()
						value, tone = quotaPercent(remaining), quotaColor(remaining)
					}
					ui.Text(value).Style(stretch, s.TextAlign(s.End), s.Font("monospace"), s.FontWeight(s.Semibold), s.TextColor(tone), s.SingleLine(true)).TooltipTruncated().Selectable()
				}
			})
			compareRow(d.T("accountsCardViewResetTime"), c.values(func(e *entry) string {
				if at := window(e).ResetUnix(); at > 0 {
					return time.Unix(at, 0).Format("01/02 15:04")
				}
				return ""
			}))
			numbers := ui.NewMemo(func() [2]usageNumbers {
				now := d.clock.Get()
				var values [2]usageNumbers
				for j, e := range c.pair {
					q := window(e)
					if q.ResetUnix() <= now {
						q = nil
					}
					values[j] = d.usageNumbers(d.liveWindow(activityKey{e.ID, family}, q))
				}
				return values
			})
			ui.DynamicOn(numbers.Get, func(n [2]usageNumbers) {
				compareRow(d.T("accountsLocalRequests"), [2]string{n[0].requests, n[1].requests})
				compareRow(d.T("usageWbLedgerColTokens"), [2]string{n[0].tokens, n[1].tokens})
				compareRow(d.T("activityCostLabel"), [2]string{n[0].cost, n[1].cost})
			})
		})
	}
}

// 两边目录的并集保留具体型号，权限交给调度层匹配跨套餐别名。
func (d *sheet) comparisonModels(c comparison) {
	family := []string{gemini, claude}[c.tab]
	seen := map[string]bool{}
	var ids []string
	for _, e := range c.pair {
		if e.quota == nil {
			continue
		}
		ordered := slices.ContainsFunc(e.quota.Models, func(m model.ModelQuotaInfo) bool { return m.AgentSortOrder != nil })
		for _, m := range e.quota.Models {
			if !visibleFeatureModel(m, family, ordered) {
				continue
			}
			id := model.NormalizeModelID(cmp.Or(m.RuntimeModelID, m.ID))
			if m.Disabled {
				id = strings.TrimSuffix(id, "-disabled")
			}
			if id != "" && !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
	}
	slices.Sort(ids)
	svc := d.Svc
	access := ui.NewSignalFunc(map[string][2]bool(nil), nil)
	if svc != nil && len(ids) > 0 {
		values := make(map[string][2]bool, len(ids))
		alive := true
		ui.OnCleanup(func() { alive = false })
		d.Load("account-compare", func() error {
			for _, id := range ids {
				var allowed [2]bool
				for i, e := range c.pair {
					_, allowed[i] = service.ControlModelAccess(svc, e.ID, id)
				}
				values[id] = allowed
			}
			return nil
		}, func(err error) {
			if alive && err == nil {
				access.Set(values)
			}
		})
	}
	ui.Column().Style(kit.DialogCardStyle, s.Gap(4)).Children(func() {
		d.compareHeading(c, "accountsCompareAccess")
		kit.Muted(d.T("accountsCompareAccessHint"))
		ui.Dynamic(func() {
			if len(ids) == 0 {
				kit.Muted(d.T("accountsNoFeatureModels"))
				return
			}
			values := access.Get()
			for _, id := range ids {
				row := [2]string{}
				for i, e := range c.pair {
					switch {
					case e.quota == nil || e.quota.IsError || e.quota.IsForbidden:
						row[i] = d.T("accountsModelUnknown")
					case values == nil:
						row[i] = d.T("commonLoading")
					case values[id][i]:
						row[i] = d.T("accountsModelAvailable")
					default:
						row[i] = d.T("accountsModelDisabled")
					}
				}
				compareRow(d.Mask(id), row)
			}
		})
	})
}
