package network

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const (
	passed = iota
	failed
	pending
	unsupportedRegion
	unsupportedProtocol
	component
)

var groups = [...]string{"nodeCheckPassed", "nodeCheckMeasuredFailed", "nodeCheckPending", "nodeCheckRegionExcluded", "nodeCheckNotTested", "nodeCheckComponentIssue"}

var statuses = map[string]string{
	"passed": "nodeCheckPassed", "candidate": "nodeCheckCandidate", "region_unknown": "nodeCheckUnknownRegion",
	"unsupported": "nodeCheckUnsupported", "unreachable": "nodeCheckUnreachable", "rate_limited": "nodeCheckRateLimited",
	"insecure_transport": "nodeCheckInsecure", "certificate": "nodeCheckCertificate", "region_limited": "nodeCheckRegionLimited",
	"deferred": "nodeCheckDeferred", "unstable": "nodeCheckUnstable", "transfer": "nodeCheckTransfer", "busy": "nodeCheckBusy",
	"kernel": "nodeCheckKernelFailure", "unsupported_protocol": "nodeCheckProtocolUnsupported",
}

func group(status string) int {
	switch status {
	case "passed":
		return passed
	case "unreachable", "unstable", "transfer", "certificate":
		return failed
	case "unsupported":
		return unsupportedRegion
	case "unsupported_protocol", "insecure_transport":
		return unsupportedProtocol
	case "kernel":
		return component
	default:
		return pending
	}
}

func groupColor(g int) s.Color {
	switch g {
	case passed:
		return s.Palette.Success
	case failed:
		return s.Palette.Danger
	case component, unsupportedRegion:
		return s.Palette.Warning
	default:
		return s.Palette.TextMuted
	}
}

func (n *nodeCheck) resultStatus(status string) (string, s.Color) {
	return n.T(cmp.Or(statuses[status], "nodeCheckError")), groupColor(group(status))
}

type nodeReport struct {
	snapshot *model.NodeCheckSnapshot
	rows     []model.NodeCheckResult
	ranked   []int
	counts   [len(groups)]int
}

func positive(ms int64) int64 {
	if ms <= 0 {
		return math.MaxInt64
	}
	return ms
}

func compareRank(a, b model.NodeCheckResult) int {
	return cmp.Or(
		cmp.Compare(positive(int64(a.Rank)), positive(int64(b.Rank))),
		cmp.Compare(positive(a.WorstMS), positive(b.WorstMS)),
		cmp.Compare(b.BytesPerSec, a.BytesPerSec),
		cmp.Compare(positive(a.MeanMS), positive(b.MeanMS)),
		cmp.Compare(positive(a.LatencyMS), positive(b.LatencyMS)),
	)
}

func compareResults(a, b model.NodeCheckResult) int {
	g := group(a.Status)
	if delta := g - group(b.Status); delta != 0 {
		return delta
	}
	if g == passed {
		return compareRank(a, b)
	}
	if g == pending && (a.Status == "candidate") != (b.Status == "candidate") {
		if a.Status == "candidate" {
			return -1
		}
		return 1
	}
	aDeep, bDeep := a.Success > 0 || a.Transfers > 0, b.Success > 0 || b.Transfers > 0
	if aDeep != bDeep {
		if aDeep {
			return -1
		}
		return 1
	}
	return cmp.Compare(positive(a.LatencyMS), positive(b.LatencyMS))
}

// 不排序或改写服务共享的切片。旧报告中未标名次的通过项排在显式排名之后。
func summarize(snapshot *model.NodeCheckSnapshot) *nodeReport {
	r := &nodeReport{snapshot: snapshot, rows: slices.Clone(snapshot.Results)}
	slices.SortStableFunc(r.rows, compareResults)
	for i, item := range r.rows {
		r.counts[group(item.Status)]++
		if item.Rank > 0 || item.Status == "passed" {
			r.ranked = append(r.ranked, i)
		}
	}
	slices.SortStableFunc(r.ranked, func(i, j int) int { return compareRank(r.rows[i], r.rows[j]) })
	for i, index := range r.ranked {
		if r.rows[index].Rank <= 0 {
			r.rows[index].Rank = i + 1
		}
	}
	return r
}

func (n *nodeCheck) name(raw, protocol string, index int) string {
	if protocol == "direct" {
		return n.T("nodeCheckDirect")
	}
	if n.Private || sensitive.MatchString(raw) {
		return "••• #" + strconv.Itoa(index+1)
	}
	return cmp.Or(raw, n.T("commonUnknown"))
}

func (n *nodeCheck) source(provider, protocol, region string) string {
	if n.Private {
		provider, region = "•••", ""
	}
	if protocol == "direct" {
		return join(n.T("nodeCheckDirectProtocol"), region)
	}
	if sensitive.MatchString(provider) {
		provider = "•••"
	}
	return join(cmp.Or(provider, n.T("nodeCheckLocal")), region, protocol)
}

func (n *nodeCheck) copyButton(item model.NodeCheckResult, compact bool) {
	if n.Private || item.Protocol == "direct" || item.Name == "" || sensitive.MatchString(item.Name) {
		return
	}
	click := func() { copyText(n.Page, item.Name, "nodeCheckCopied") }
	if compact {
		kit.IconButton("copy", n.T("nodeCheckCopy"), click).Style(s.Size(24), s.TextColor(s.Palette.TextMuted))
		return
	}
	action("copy", n.T("nodeCheckCopy"), outline, click).Style(s.Padding(0, 10), s.FontSize(11))
}

func (n *nodeCheck) rankLabel(item model.NodeCheckResult) string {
	switch {
	case item.Protocol == "direct":
		return n.T("nodeCheckPassed")
	case item.Rank == 1:
		return n.T("nodeCheckMain")
	case item.Rank == 2 || item.Rank == 3:
		return n.T("nodeCheckBackup", "count", strconv.Itoa(item.Rank-1))
	default:
		return "#" + strconv.Itoa(item.Rank)
	}
}

func (n *nodeCheck) reportSummary(r *nodeReport) string {
	stamp := ""
	if at := clock(r.snapshot.CheckedAt); at != "" {
		stamp = n.T("nodeCheckLastCheckedAt", "time", at)
	}
	return join(stamp, n.T("nodeCheckTestedCount", "count", strconv.Itoa(len(r.rows))), n.counts(r.snapshot))
}

func (n *nodeCheck) summary(r *nodeReport) {
	ui.Text(n.reportSummary(r)).Style(hint)
	kit.Toolbar(func() {
		shown := 0
		for g, count := range r.counts {
			if count == 0 {
				continue
			}
			label := n.T(groups[g]) + "  " + strconv.Itoa(count)
			action("", label, tone(groupColor(g)), func() { n.openDefault(); n.reportFilter.Set(g) }).Style(s.Height(24), s.Padding(0, 8), s.Radius(12), s.FontSize(10.5), s.Hover(s.Opacity(.8)))
			shown++
			if shown == 4 {
				break
			}
		}
	})
	if len(r.ranked) == 0 {
		n.noRecommendation(r)
		return
	}
	n.recommendation(r, r.ranked[0], true, true)
	if len(r.ranked) > 1 {
		grid(360, 8, func() {
			for _, index := range r.ranked[1:min(3, len(r.ranked))] {
				n.recommendation(r, index, false, true)
			}
		})
	}
	if count := len(r.ranked) - 3; count > 0 {
		action("", n.T("nodeCheckMoreRanked", "count", strconv.Itoa(count)), outline, n.openDefault).Style(s.FontSize(11))
	}
}

func (n *nodeCheck) noRecommendation(r *nodeReport) {
	if len(r.rows) == 1 && r.rows[0].Protocol == "direct" {
		text, color := n.resultStatus(r.rows[0].Status)
		note("info", join(n.T("nodeCheckDirectUnavailable"), text), color)
		return
	}
	note("info", join(n.T("nodeCheckNoRecommendation"), n.T("nodeCheckNoRecommendationHelp")), s.Palette.TextMuted)
}

func (n *nodeCheck) recommendation(r *nodeReport, index int, first, compact bool) {
	item := r.rows[index]
	name := n.name(item.Name, item.Protocol, index)
	icon, label := "trophy", n.rankLabel(item)
	if item.Protocol == "direct" {
		name, icon = n.T("nodeCheckDirectPassed"), "circle-check"
	} else if first {
		label = "#" + strconv.Itoa(item.Rank) + " " + label
	}
	ui.Row().Style(tile, s.Align(s.Center), s.Padding(8, 10), s.When(first, s.BorderColor(s.Palette.Accent.Alpha(.40)), s.Padding(10, 14)), s.Background(func() s.Color {
		if first {
			return surface().Mix(kit.Colors().Container, .45)
		}
		return low()
	})).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
			ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				if first {
					ui.Row().Style(s.Padding(2, 8), s.Gap(4), s.Align(s.Center), kit.PrimarySolidStyle(), s.Radius(99), s.NoShrink(true)).Children(func() {
						kit.Icon(icon, 11)
						ui.Text(label).Style(s.FontSize(10.5), s.FontWeight(s.Semibold), s.SingleLine(true))
					})
				} else {
					ui.Text(label).Style(s.FontSize(10), s.FontWeight(s.Semibold), s.TextColor(kit.TitleColor), s.Padding(2, 6), s.Radius(6), s.Background(func() s.Color { return kit.Colors().Container }))
				}
				ui.Text(name).Style(smallTitle, s.MinWidth(0), s.Grow(1), s.SingleLine(true), s.When(first, s.FontSize(13), s.FontWeight(s.Bold))).TooltipTruncated()
			})
			meta := n.source(item.Provider, item.Protocol, item.Region)
			stats := n.measurements(item)
			if compact {
				if !first {
					meta = item.Region
					if n.Private {
						meta = ""
					}
				}
				stats = join(latency(cmp.Or(item.MeanMS, item.LatencyMS)), speed(item.BytesPerSec))
				if item.WorstMS > 0 {
					stats = join(stats, n.T("nodeCheckWorst", "count", strconv.FormatInt(item.WorstMS, 10)))
				}
			}
			exit := n.exit(r, index)
			if compact && item.ExitGroup == "" && !item.ExitChanged {
				exit = ""
			}
			text := join(meta, stats, exit)
			ui.Text(text).Style(hint, s.LineHeight(1.35), s.MaxLines(2)).TooltipTruncated()
			if item.Compatibility && !compact {
				ui.Text(n.T("nodeCheckCompatibilityHelp")).Style(hint)
			}
		})
		n.copyButton(item, compact && !first)
	})
}

func (n *nodeCheck) reportOverview(r *nodeReport) {
	ui.Column().Style(s.Gap(8), s.PaddingBottom(12), s.Width(s.Fill)).Children(func() {
		ui.Text(n.reportSummary(r)).Style(hint, s.MaxLines(2)).TooltipTruncated()
		if len(r.ranked) == 0 {
			n.noRecommendation(r)
			return
		}
		help := "nodeCheckRecommendationHelp"
		if len(r.ranked) == 1 && r.rows[r.ranked[0]].Protocol == "direct" {
			help = "nodeCheckDirectResultHelp"
		} else {
			kit.Toolbar(func() {
				kit.Icon("trophy", 13).Style(s.TextColor(kit.TitleColor))
				ui.Text(join(n.T("nodeCheckRankingTitle"), strconv.Itoa(len(r.ranked)))).Style(smallTitle)
			})
		}
		size := ui.Current().Size()
		ui.Text(n.T(help)).Style(caption, s.When(func() bool { return size.Get().Height < 620 }, s.MaxLines(1))).TooltipTruncated()
	})
}

func (n *nodeCheck) reportFilters(r *nodeReport, filter *ui.Signal[int]) {
	ui.Row().Style(s.Gap(6), s.Wrap(true), s.PaddingBottom(8)).Children(func() {
		chip := func(g int, key string, count int) {
			label := n.T(key) + "  " + strconv.Itoa(count)
			selected := func() bool { return filter.Get() == g }
			ui.ButtonBase().Label(label).Checked(selected).OnClick(func() { filter.Set(g) }).Style(
				outline, s.Gap(6), s.Radius(14), s.Padding(4, 10), s.FontSize(11), s.FontWeight(s.Semibold), feedback,
				s.Dynamic(func() s.Attr {
					c := kit.Colors()
					return s.Checked(s.Background(c.Container), s.TextColor(c.OnContainer), s.BorderColor(c.Primary))
				}),
			).Children(func() {
				if g >= 0 {
					dot(6, groupColor(g))
				}
				ui.Text(label)
			})
		}
		chip(-1, "nodeCheckFilterAll", len(r.rows))
		for g, count := range r.counts {
			if count > 0 {
				chip(g, groups[g], count)
			}
		}
	})
}

func (n *nodeCheck) results(r *nodeReport) {
	filter := n.reportFilter
	query := ui.NewSignal("")
	kit.Toolbar(func() {
		ui.Text(join(n.T("nodeCheckMore"), strconv.Itoa(len(r.rows)))).Style(smallTitle)
		search := ui.SearchField(query).Password(n.Private).Placeholder(n.T("nodeCheckSearchPlaceholder")).Label(n.T("nodeCheckSearchPlaceholder")).Style(field, s.Padding(0, 26, 0, 28), s.Basis(184), s.Grow(1), s.MaxWidth(310), s.MarginLeft(s.AutoMargin), s.FontSize(12), s.Radius(8))
		ui.Shortcut(ui.Cmd, ui.KeyF, func() { search.Focus() })
	})
	// 搜索框固定在列表外。排名逐行虚拟化，筛选时只保留命中的明细。
	const (
		filters   = -3
		overview  = -2
		empty     = -1
		firstRank = -4
	)
	type resultLine struct{ index, groupSize int }
	visible := ui.NewMemoFunc(func() []resultLine {
		g, term := filter.Get(), strings.ToLower(strings.TrimSpace(query.Get()))
		lines := []resultLine{{index: filters}}
		if g < 0 && term == "" {
			lines = append(lines, resultLine{index: overview})
			for pos := range r.ranked {
				lines = append(lines, resultLine{index: firstRank - pos})
			}
		}
		previous, first := -1, 0
		for i, item := range r.rows {
			kind := group(item.Status)
			if g >= 0 && g != kind {
				continue
			}
			if term != "" {
				match := n.name(item.Name, item.Protocol, i) + " " + n.source(item.Provider, item.Protocol, item.Region)
				if !strings.Contains(strings.ToLower(match), term) {
					continue
				}
			}
			if kind != previous {
				previous, first = kind, len(lines)
			}
			lines = append(lines, resultLine{index: i})
			lines[first].groupSize++
		}
		if len(lines) == 1 {
			lines = append(lines, resultLine{index: empty})
		}
		return lines
	}, slices.Equal[[]resultLine])
	list := ui.List(visible, func(line resultLine) int { return line.index }, func(line resultLine, _ ui.ListRow) {
		index := line.index
		switch index {
		case overview:
			n.reportOverview(r)
		case filters:
			n.reportFilters(r, filter)
		case empty:
			kit.Empty(n.T("nodeCheckSearchEmpty"), "")
		default:
			if index <= firstRank {
				pos := firstRank - index
				ui.Column().Style(s.Width(s.Fill), s.PaddingBottom(8)).Children(func() { n.recommendation(r, r.ranked[pos], pos == 0, false) })
				return
			}
			ui.Column().Style(s.Width(s.Fill), s.Background(low), s.Padding(4, 10)).Children(func() {
				if line.groupSize > 0 {
					g := group(r.rows[index].Status)
					ui.Row().Style(s.Padding(6, 2, 10), s.Align(s.Center), s.Gap(6)).Children(func() {
						dot(8, groupColor(g))
						ui.Text(join(n.T(groups[g]), strconv.Itoa(line.groupSize))).Style(smallTitle)
					})
					if g == unsupportedProtocol || g == component {
						ui.Text(n.T("nodeCheckNotTestedHelp")).Style(hint, s.PaddingBottom(6))
					}
				}
				n.resultRow(r, index)
			})
		}
	}).EstimatedRowHeight(84).RowLabel(func(line resultLine) string {
		index := line.index
		if index <= firstRank {
			index = r.ranked[firstRank-index]
		} else if index < 0 {
			return n.T("nodeCheckMore")
		}
		item := r.rows[index]
		return n.name(item.Name, item.Protocol, index)
	}).Label(n.T("nodeCheckMore")).Style(s.Grow(1), s.MinHeight(0), s.PaddingRight(5))
	list.Scrollbars(false)
	ui.Watch(query.Get, func(_, _ string) { list.ScrollTo(0, s.Start) })
	ui.Text(n.T("nodeCheckLimit")).Style(hint, s.MaxLines(2)).TooltipTruncated()
}

func (n *nodeCheck) resultRow(r *nodeReport, index int) {
	item := r.rows[index]
	ui.Column().Style(s.Padding(8, 12), s.Gap(4), s.Background(surface), s.Radius(8)).Children(func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			if item.Rank > 0 && item.Protocol != "direct" {
				badge("#"+strconv.Itoa(item.Rank), s.Palette.Accent)
			}
			name := n.name(item.Name, item.Protocol, index)
			ui.Text(name).Style(smallTitle, s.Grow(1), s.MinWidth(0), s.SingleLine(true)).TooltipTruncated()
			badge(n.resultStatus(item.Status))
			n.copyButton(item, true)
		})
		source := n.source(item.Provider, item.Protocol, item.Region)
		ui.Text(join(source, latency(item.LatencyMS), n.exit(r, index))).Style(hint)
		if item.Success > 0 || item.Transfers > 0 || item.Status == "unstable" || item.Status == "transfer" {
			ui.Text(n.measurements(item)).Style(hint, s.Font("monospace"))
		}
		if item.Compatibility {
			ui.Text(n.T("nodeCheckCompatibility")).Style(hint).Tooltip(n.T("nodeCheckCompatibilityHelp"))
		}
	})
}

func (n *nodeCheck) exit(r *nodeReport, index int) string {
	item := r.rows[index]
	if item.Protocol == "direct" || (item.ExitGroup == "" && item.Rank <= 0 && !item.ExitChanged) {
		return ""
	}
	label := ""
	if !n.Private {
		label = cmp.Or(item.ExitGroup, n.T("nodeCheckExitUnknown"))
	}
	if len(r.ranked) > 0 && index != r.ranked[0] && item.ExitGroup != "" {
		primary := r.rows[r.ranked[0]].ExitGroup
		if primary == item.ExitGroup {
			label = join(label, n.T("nodeCheckSameExit"))
		} else if primary != "" {
			label = join(label, n.T("nodeCheckOtherExit"))
		}
	}
	if item.ExitChanged {
		label = join(label, n.T("nodeCheckExitChanged"))
	}
	return label
}

func speed(bytes int64) string {
	if bytes <= 0 {
		return ""
	}
	return fmt.Sprintf("%.2f MiB/s", float64(bytes)/(1<<20))
}

func (n *nodeCheck) measurements(row model.NodeCheckResult) string {
	text := n.T("nodeCheckSuccess", "count", strconv.Itoa(row.Success), "total", strconv.Itoa(max(3, row.Success)))
	if row.MeanMS > 0 {
		text = join(text, n.T("nodeCheckMean", "count", strconv.FormatInt(row.MeanMS, 10)))
	}
	if row.WorstMS > 0 {
		text = join(text, n.T("nodeCheckWorst", "count", strconv.FormatInt(row.WorstMS, 10)))
	}
	return join(text, n.T("nodeCheckTransfers", "count", strconv.Itoa(row.Transfers)), speed(row.BytesPerSec))
}
