package usage

import (
	"cmp"
	"math"
	"slices"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 合并宿主别名后计算四端占比，排除 Studio 内部来源。
func clientRows(v *snapshot) ([]entry, int, float64) {
	clients := func(buckets []model.UsageSourceBucket) map[string]entry {
		rows := make(map[string]entry)
		for _, b := range buckets {
			id := sourceID(b.ID)
			r := rows[id]
			r.calls += b.Calls
			r.cost += b.CostUsd
			r.tokens += b.TotalTokens
			rows[id] = r
		}
		return rows
	}
	rows, ref := clients(v.SourceBuckets), clients(v.allSources)
	var result []entry
	var sum [3]float64
	for _, id := range sources {
		r, ok := rows[id]
		r.dim = len(v.sources) > 0 && !slices.Contains(v.sources, id)
		if !ok && r.dim {
			r = ref[id]
			r.dim = true
		}
		r.id = id
		for i := range sum {
			sum[i] += r.metric(i)
		}
		result = append(result, r)
	}
	metric := byCost
	if matched, _ := coverage(v.UsageStats); sum[byCost] == 0 || !matched {
		metric = byTokens
	}
	if sum[metric] == 0 {
		metric = byCalls
	}
	slices.SortStableFunc(result, func(a, b entry) int {
		return cmp.Or(cmp.Compare(b.metric(metric), a.metric(metric)), cmp.Compare(b.tokens, a.tokens), cmp.Compare(b.calls, a.calls))
	})
	return result, metric, sum[metric]
}

func sourceIcon(id string, size int) ui.Element {
	switch sourceID(id) {
	case "ide":
		return kit.Icon("laptop", size)
	case "cli":
		return kit.Icon("terminal", size)
	case "vscode":
		return kit.Icon("code-xml", size)
	}
	return kit.Icon("monitor", size)
}

func (d *dashboard) sources(v *snapshot, m currency) {
	rows, metric, sum := clientRows(v)
	matched, lower := coverage(v.UsageStats)
	ui.Column().Style(card(), s.Gap(6)).Children(func() {
		ui.Row().Style(s.Gap(8), s.MinHeight(21), s.MarginBottom(2)).Children(func() {
			ui.Text(d.T("usageWbSourceSectionTitle")).Style(s.FontWeight(s.Semibold), s.FontSize(14), s.Grow(1), s.SingleLine(true))
			if len(v.sources) > 0 {
				label := d.T("usageWbSourceReset")
				action(label, func() { d.applyFilter("source", nil) }).Style(s.Padding(2, 8)).Children(func() { kit.Icon("rotate-ccw", 11); ui.Text(label) })
			} else {
				count := 0
				for _, e := range rows {
					if e.calls > 0 || e.tokens > 0 {
						count++
					}
				}
				ui.Text(d.T("usageWbSourceCount", "count", strconv.Itoa(count))).Style(mono, muted)
			}
		})
		if sum == 0 {
			ui.Text(d.T("usageWbSourceEmpty")).Style(s.PaddingY(24), s.TextAlign(s.Center), s.TextColor(s.Palette.TextMuted))
			return
		}
		for _, e := range rows {
			selected := len(v.sources) > 0 && !e.dim
			name := d.sourceName(e.id)
			tip := name + " · " + d.tokens(e.tokens) + " " + d.T("usageWbLedgerColTokens") + " · " + d.calls(e.calls) + " · " + d.T("usageWbSourceClickToFilter")
			ratio := e.metric(metric) / sum
			barWidth := ratio
			if barWidth > 0 {
				barWidth = max(.04, barWidth)
			}
			ui.ButtonBase().Label(name).Tooltip(tip).Checked(selected).OnClick(func() {
				if selected && len(v.sources) == 1 {
					d.applyFilter("source", nil)
				} else {
					d.applyFilter("source", []string{e.id})
				}
			}).Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Padding(6, 10), s.Height(30), s.Radius(12), s.BorderWidth(1),
				s.BorderColor(s.Transparent), s.TextColor(s.Palette.Text), hover, s.Pressed(s.Scale(.99)), s.When(e.dim, s.TextColor(s.Palette.TextMuted)),
				s.Checked(s.Background(s.Palette.Accent.Alpha(.1)), s.BorderColor(s.Palette.Accent.Alpha(.42)))).Children(func() {
				ui.Row().Style(s.Grow(1.25), s.Gap(8), s.MinWidth(0)).Children(func() {
					sourceIcon(e.id, 13).Style(s.TextColor(s.Palette.TextMuted), s.When(selected, s.TextColor(kit.TitleColor())))
					ui.Text(name).Style(s.SingleLine(true), s.FontSize(12), s.FontWeight(s.Medium), s.When(selected, s.TextColor(kit.TitleColor())))
				})
				ink := kit.Colors().Primary.Alpha(.72)
				if selected {
					ink = kit.Colors().Primary
				}
				if e.dim {
					ink = s.Palette.TextMuted.Alpha(.45)
				}
				fillBar(tween(d.values, e.id+"Bar", barWidth, progressMotion), ink)
				d.counter(e.id+"Pct", ratio*100, func(n float64) string { return fixed(n, 0) + "%" }).Style(muted, s.TextAlign(s.End), s.FontWeight(s.Semibold), s.Width(42))
				var value ui.Element
				if matched && e.cost > 0 {
					value = d.counter(e.id+"Money", m.convert(e.cost), func(n float64) string { return approx(lower) + m.amount(n) })
				} else if e.tokens > 0 {
					value = d.tokenCounter(e.id+"Tokens", e.tokens)
				} else {
					value = ui.Text("—")
				}
				value.Style(mono, s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextAlign(s.End), s.Width(66), s.SingleLine(true))
			})
		}
	})
}

func fillBar(ratio func() float64, ink s.Color) {
	ui.Box().Style(s.Grow(1), s.MinWidth(0), s.Height(8), s.Radius(4), s.Background(s.Palette.Text.Alpha(.07)), s.Overflow(s.Clip)).Children(func() {
		ui.Box().Style(s.Height(s.Fill), s.Radius(4), s.Background(ink), s.Width(func() s.Length { return s.Percent(float32(max(0, math.Min(1, ratio())) * 100)) }))
	})
}
