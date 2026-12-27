package usage

import (
	"cmp"
	"math"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const (
	groupModel = iota
	groupProject
	groupSession
	pageSize     = 15
	sessionLimit = 150
)

type entry struct {
	id, title, detail   string
	calls, tokens, last int64
	cost, saved         float64
	priced, lower, dim  bool
	parts               composition
	model               *model.UsageModelBucket
	project             *model.UsageProjectBucket
	session             *model.UsageSessionBucket
}

func (e entry) metric(order int) float64 {
	switch order {
	case byCost:
		return e.cost
	case byCalls:
		return float64(e.calls)
	}
	return float64(e.tokens)
}

func sorted(rows []entry, order int) []entry {
	slices.SortStableFunc(rows, func(a, b entry) int {
		if order == byCost {
			if a.priced != b.priced {
				if a.priced {
					return -1
				}
				return 1
			}
			if math.Abs(a.cost-b.cost) > 1e-9 {
				return cmp.Compare(b.cost, a.cost)
			}
		}
		if order == byCalls && a.calls != b.calls {
			return cmp.Compare(b.calls, a.calls)
		}
		if a.tokens != b.tokens {
			return cmp.Compare(b.tokens, a.tokens)
		}
		if order == byTokens && a.calls != b.calls {
			return cmp.Compare(b.calls, a.calls)
		}
		return cmp.Compare(b.last, a.last)
	})
	return rows
}

func stamp(epoch int64) string {
	if epoch <= 0 {
		return ""
	}
	return time.UnixMilli(epoch).Format("01-02 15:04")
}

func (d *dashboard) sessionEntry(b *model.UsageSessionBucket) entry {
	title, workspace := b.Title, b.WorkspaceName
	if title == "" {
		title = d.T("usageWbSessionUntitled")
	}
	if workspace == "" {
		workspace = d.T("usageWbProjectUnassigned")
	}
	if d.Private {
		title, workspace = d.T("usageWbLedgerColSession")+" •••", ""
	}
	detail := []string{workspace, d.sourceName(b.Source), stamp(b.LastActiveMs)}
	if b.PrimaryModelID != "" {
		detail = append(detail, d.modelName(b.PrimaryModelName, b.PrimaryModelID))
	}
	detail = slices.DeleteFunc(detail, func(value string) bool { return value == "" })
	return entry{id: b.ID, title: title, detail: strings.Join(detail, "  ·  "), last: b.LastActiveMs,
		calls: b.Calls, tokens: b.TotalTokens, cost: b.CostUsd, saved: b.SavingsUsd, priced: b.PricingMatched,
		lower: b.CostLowerBound || b.UnpricedCalls > 0, session: b,
		parts: composition{b.Input, b.CacheRead, b.CacheWrite, b.Output, b.Reasoning, b.Unattributed}}
}

func (d *dashboard) entries(v *snapshot, group int) []entry {
	var rows []entry
	switch group {
	case groupModel:
		seen := make(map[string]bool)
		for _, buckets := range [][]model.UsageModelBucket{v.ModelBuckets, v.allModels} {
			for i := range buckets {
				b := &buckets[i]
				if seen[b.ID] {
					continue
				}
				seen[b.ID] = true
				detail := ""
				if price, ok := lookupPrice(v.prices, b.PricingOverrideKey); ok {
					detail = d.priceDescription(price)
				} else if b.PricingMatchedKey != "" {
					detail = d.T("usagePricingCurrentMatch", "key", d.Mask(b.PricingMatchedKey))
				}
				rows = append(rows, entry{id: b.ID, title: d.modelName(b.DisplayName, b.ID), detail: detail, calls: b.Calls,
					tokens: b.TotalTokens, cost: b.CostUsd, saved: b.SavingsUsd, priced: modelPriced(*b), model: b,
					lower: b.CostLowerBound || b.PricingStatus == "partial" || b.UnpricedCalls > 0 || b.UncertainCalls > 0,
					dim:   len(v.models) > 0 && !slices.Contains(v.models, b.ID),
					parts: composition{b.Input, b.CacheRead, b.CacheWrite, b.Output, b.Reasoning, b.Unattributed}})
			}
		}
	case groupProject:
		for i := range v.ProjectBuckets {
			b := &v.ProjectBuckets[i]
			name := b.Name
			if name == "" || b.WorkspacePath == "" {
				name = d.T("usageWbProjectUnassigned")
			}
			if d.Private && b.WorkspacePath != "" {
				name = d.T("usageWbLedgerColProject") + " •••"
			}
			rows = append(rows, entry{id: cmp.Or(b.ID, b.WorkspacePath, "-"), title: name, last: b.LastActiveMs, detail: stamp(b.LastActiveMs),
				calls: b.Calls, tokens: b.TotalTokens, cost: b.CostUsd, saved: b.SavingsUsd, priced: b.PricingMatched,
				lower: b.CostLowerBound || b.UnpricedCalls > 0, project: b,
				parts: composition{b.Input, b.CacheRead, b.CacheWrite, b.Output, b.Reasoning, b.Unattributed}})
		}
	case groupSession:
		for i := range v.SessionBuckets {
			rows = append(rows, d.sessionEntry(&v.SessionBuckets[i]))
		}
	}
	return slices.DeleteFunc(rows, func(e entry) bool { return e.calls <= 0 && e.tokens <= 0 })
}

func (d *dashboard) ledger(v *snapshot, m currency) {
	ui.Column().Style(card(), s.Grow(1), s.MinHeight(0), s.Padding(0), s.Gap(0), s.Overflow(s.Clip)).Children(func() {
		models := d.entries(v, groupModel)
		hasPrices := slices.ContainsFunc(models, func(e entry) bool { return e.priced }) ||
			slices.ContainsFunc(v.ProjectBuckets, func(b model.UsageProjectBucket) bool { return b.PricingMatched }) ||
			slices.ContainsFunc(v.SessionBuckets, func(b model.UsageSessionBucket) bool { return b.PricingMatched })
		d.ledgerControls(v, models, hasPrices)
		motion := kit.TabMotion(d.group.Get)
		ui.Dynamic(func() {
			group, order := d.group.Get(), d.order.Get()
			rows := models
			if group != groupModel {
				rows = d.entries(v, group)
			}
			if order == byCost && !hasPrices {
				order = byTokens
			}
			sorted(rows, order)
			if len(rows) == 0 {
				ui.Box().Style(motion, s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					kit.Muted(d.T([...]string{"usageTopModelsEmpty", "usageWbProjectEmpty", "usageWbSessionEmpty"}[group]))
				})
				return
			}
			var largest float64
			for _, e := range rows {
				largest = max(largest, e.metric(order))
			}
			ui.Dynamic(func() {
				start := min(d.offset.Get(), (len(rows)-1)/pageSize*pageSize)
				end := min(len(rows), start+pageSize)
				ui.Column().Scrollbars(false).Style(motion, s.Overflow(s.ScrollX), s.Grow(1), s.MinHeight(0)).Children(func() {
					ui.Column().Style(s.MinWidth(s.Fill), s.Width(545), s.Grow(1), s.MinHeight(0)).Children(func() {
						d.columns(group)
						ui.ScrollView().Scrollbars(false).TrackScroll(d.ledgerScroll).Style(s.Grow(1), s.MinHeight(0)).Children(func() {
							for i := start; i < end; i++ {
								d.ledgerRow(v, m, rows[i], i, order, largest)
							}
						})
					})
				})
				ui.Row().Style(s.Padding(8, 16), s.Gap(6), muted, s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border.Alpha(.55))).Children(func() {
					hint := d.T([...]string{"usageWbLedgerFooterHint", "usageWbProjectFooterHint", "usageWbSessionFooterHint"}[group])
					if group == groupSession && len(rows) >= sessionLimit && int64(len(rows)) < v.TotalConversations {
						hint += " · " + d.T("usageWbSessionTruncatedHint", "shown", strconv.Itoa(len(rows)), "total", d.count(v.TotalConversations))
					}
					ui.Text(hint).Style(s.Grow(1), s.SingleLine(true)).Tooltip(hint)
					if len(rows) > pageSize {
						d.pager(start, end, len(rows))
					}
				})
			})
		})
	})
}

func (d *dashboard) ledgerControls(v *snapshot, models []entry, hasPrices bool) {
	ui.Row().Style(s.Gap(8), s.Padding(10, 14), s.Wrap(true), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border.Alpha(.55))).Children(func() {
		groups := kit.Segmented(d.group, d.T("usageWbLedgerTabModel"), d.T("usageWbLedgerTabProject"), d.T("usageWbLedgerTabSession"))
		groups.Style(s.Padding(2), s.Radius(12), s.Wrap(true)).Label(d.T("usageSubViewOverview")).OnChange(d.resetRows)
		sessions := len(v.SessionBuckets)
		if sessions >= sessionLimit {
			sessions = max(sessions, int(v.TotalConversations))
		}
		for i, n := range []int{len(models), len(v.ProjectBuckets), sessions} {
			groups.Choice(i).Style(s.Height(26), s.Gap(4), s.Padding(4, 10), s.FontSize(12), s.FontWeight(s.Semibold)).
				Children(func() { ui.Text(strconv.Itoa(n)).Style(mono, s.FontSize(11)) })
		}
		ui.DynamicOn(d.group.Get, func(group int) {
			if group == groupModel {
				d.modelFilterBadge(v, models)
			}
		})
		kit.Spacer()
		selected := ui.NewSignal(d.order.Peek())
		ui.Watch(d.order.Get, func(order, _ int) {
			if order == byCost && !hasPrices {
				order = byTokens
			}
			selected.Set(order)
		})
		selector := smallGroup(selected, d.metricNames()...)
		selector.Choice(byCost).Disabled(!hasPrices)
		selector.Label(d.T("usageWbLedgerColRank")).OnChange(func() { d.order.Set(selected.Peek()); d.resetRows() })
	})
}

func (d *dashboard) modelFilterBadge(v *snapshot, rows []entry) {
	missing := 0
	for _, e := range rows {
		if !e.priced {
			missing++
		}
	}
	if missing > 0 {
		ui.Text(d.T("usageWbUnpricedCountBadge", "count", strconv.Itoa(missing))).Style(s.FontSize(11), s.Radius(12), s.Padding(2, 8),
			s.TextColor(s.Palette.Warning), s.Background(s.Palette.Warning.Alpha(.1)), s.BorderWidth(1), s.BorderColor(s.Palette.Warning.Alpha(.24)))
	}
	if len(v.prices) > 0 {
		ui.Button(d.T("usagePricingOverridesCount", "count", strconv.Itoa(len(v.prices)))).Style(s.FontSize(11), s.Padding(3, 7)).
			Tooltip(d.T("usagePricingOverridesTitle")).OnClick(func() { d.rules.Set(v) })
	}
	if len(v.models) == 0 {
		return
	}
	ui.Button(d.T("usageWbModelFilteredBanner", "count", strconv.Itoa(len(v.models))) + " ×").Tooltip(d.T("usageWbModelResetFilter")).OnClick(func() {
		q := *d.selection.Peek()
		q.models = nil
		d.change(q)
	})
}

func (d *dashboard) pager(start, end, total int) {
	row(func() {
		kit.Spacer()
		kit.IconButton("chevron-left", d.T("hostThemePrevPage"), func() {
			d.ledgerScroll.ScrollTo(0, 0)
			d.offset.Set(max(0, start-pageSize))
			d.expanded.Set("")
		}).Disabled(start == 0).Style(s.Width(22), s.Height(22), s.TextColor(s.Palette.TextMuted))
		kit.Muted(strconv.Itoa(start+1) + "–" + strconv.Itoa(end) + " / " + strconv.Itoa(total))
		kit.IconButton("chevron-right", d.T("hostThemeNextPage"), func() {
			d.ledgerScroll.ScrollTo(0, 0)
			d.offset.Set(end)
			d.expanded.Set("")
		}).Disabled(end == total).Style(s.Width(22), s.Height(22), s.TextColor(s.Palette.TextMuted))
	})
}

func cell(text string, width int) ui.Element {
	return ui.Text(text).Style(s.Width(width), s.TextAlign(s.End), s.SingleLine(true)).Tooltip(text)
}

func (d *dashboard) modelActions(v *snapshot, b model.UsageModelBucket) {
	wrap(func() {
		if b.CacheRead > 0 {
			pct := float64(b.CacheRead) * 100 / float64(b.Input+b.CacheRead+b.CacheWrite)
			ui.Text(d.T("usageWbModelCacheInputShare", "pct", fixed(pct, 1))).Style(mono, s.FontSize(11), s.TextColor(s.Palette.Success),
				s.Underline(true)).Tooltip(d.T("usageWbModelCacheInputHint"))
		} else {
			ui.Text(d.tokens(b.TotalTokens) + " " + d.T("usageWbLedgerColTokens")).Style(muted)
		}
		kit.Spacer()
		active := len(v.models) == 1 && v.models[0] == b.ID
		title := d.T("usageWbFilterThisModel")
		if active {
			title = d.T("usageWbClearThisModel")
		}
		action(title, func() {
			q := *d.selection.Peek()
			q.models = nil
			if !active {
				q.models = []string{b.ID}
			}
			d.change(q)
		}).Disabled(b.ID == "").Style(s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.When(active, s.Background(s.Palette.Accent.Alpha(.1)))).Children(func() {
			if active {
				kit.Icon("rotate-ccw", 11)
			} else {
				kit.Icon("funnel", 11)
			}
			ui.Text(title)
		})
		configure := d.T("usagePricingConfigureBtn")
		action(configure, func() { d.openEditor(v, b) }).Tooltip(d.T("usagePricingEditTooltip")).Style(s.BorderWidth(1),
			s.BorderColor(s.Palette.Accent.Alpha(.35)), s.Background(s.Palette.Accent.Alpha(.08))).
			Children(func() { kit.Icon("sliders-horizontal", 11); ui.Text(configure) })
	})
}

func (d *dashboard) projectDetail(v *snapshot, m currency, path string, order int) {
	d.pathActions(path)
	var related []entry
	for i := range v.SessionBuckets {
		b := &v.SessionBuckets[i]
		if strings.EqualFold(path, b.WorkspacePath) {
			related = append(related, d.sessionEntry(b))
		}
	}
	if len(related) == 0 {
		return
	}
	kit.Muted(d.T("usageWbProjectTopSessions"))
	for _, e := range sorted(related, order)[:min(4, len(related))] {
		row(func() {
			ui.Text(e.title).Style(s.Grow(1), s.SingleLine(true)).Tooltip(e.title)
			kit.Muted(d.tokens(e.tokens) + " " + d.T("usageWbLedgerColTokens"))
			if e.priced {
				cell(m.cost(e.cost, e.lower), 108)
			}
			kit.IconButton("arrow-up-right", d.T("usageWbSessionOpenAction"), func() { d.OpenSession(e.id) })
		})
	}
}

func (d *dashboard) copy(text, successKey string) {
	if d.Private || text == "" {
		return
	}
	kit.WriteClipboardThen(ui.Current(), text, func(err error) {
		if err != nil {
			d.Toast(d.T("commonCopyFailed"))
			return
		}
		d.Toast(d.T(successKey))
	})
}

func (d *dashboard) pathActions(path string) {
	if path == "" {
		kit.Muted(d.T("usageWbProjectUnassignedHint"))
		return
	}
	if d.Private {
		return
	}
	title := d.T("usageWbProjectRevealLinux")
	switch runtime.GOOS {
	case "darwin":
		title = d.T("usageWbProjectRevealMac")
	case "windows":
		title = d.T("usageWbProjectRevealWindows")
	}
	row(func() {
		ui.Text(path).Style(s.Grow(1), s.SingleLine(true)).Tooltip(path)
		ui.Button(d.T("usageWbProjectCopyPath")).OnClick(func() { d.copy(path, "usageWbProjectPathCopied") })
		ui.Button(title).Disabled(func() bool { return d.Busy("usage.folder") }).OnClick(func() {
			reveal := d.Svc.RevealInFileManager
			d.Do("usage.folder", func() error { return reveal(path) }, nil)
		})
	})
}

func (d *dashboard) sessionActions(b model.UsageSessionBucket) {
	row(func() {
		kit.Muted(d.T("usageWbSessionModelCount", "count", strconv.Itoa(b.ModelCount)))
		if !d.Private && b.ID != "" {
			ui.Text(b.ID).Style(s.Grow(1), s.SingleLine(true)).Tooltip(b.ID)
			ui.Button(d.T("sessionsCopySessionId")).OnClick(func() { d.copy(b.ID, "sessionsIdCopied") })
		} else {
			kit.Spacer()
		}
		ui.Button(d.T("usageWbSessionOpenAction")).OnClick(func() { d.OpenSession(b.ID) })
	})
	d.pathActions(b.WorkspacePath)
}
