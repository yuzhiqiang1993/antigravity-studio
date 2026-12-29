package kit

import (
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

var (
	logMetricText = s.Of(dispatchMono, s.FontSize(13), s.SingleLine(true), s.TextAlign(s.End), s.FontWeight(s.Semibold))
	logFeedback   = s.Of(s.Cursor(s.CursorPointer), ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 150 * time.Millisecond, Ease: dispatchFastOut}}))
)

const LogGroupLimit = 5

// LogTableLayout 描述中枢最近调度记录与调用日志共用的 CSS Grid 列表布局与响应式断点。
type LogTableLayout struct {
	Cluster, Date, Grid, Route, Subagent, HasStatus bool
	Tier, Carrier                                   int
	RouteKey                                        string
}

// LogRowMetrics 为统一布局测算提供每行的最小特征。
type LogRowMetrics struct {
	Official, Subagent, HasStatus bool
	TargetName                    string
	HasTier                       bool
}

// LogRowData 描述一行统一日志表格所需的全部渲染数据与可选扩展插槽。
type LogRowData struct {
	Pending, Failed, Cancelled       bool
	StatusColor                      s.Color
	Clock                            string
	ActionLabel, ToolName, Kind      string
	Subagent                         bool
	Retries                          int
	Checkpoint, StatusTag            string
	HostKey, HostShort, SessionTitle string
	RenderSession                    func()
	ModelDisplay, ResponseModel      string
	Official, ShowBYOKTag            bool
	TargetText                       string
	OwnerWidth                       float32
	Tier                             func() string
	Highlight                        func(string) ui.Element
	SearchTerm                       string
	Metrics                          LogMetrics

	Updates        ui.Reader[LogMetrics]
	Summary        func(LogMetrics) DispatchSummary
	Failure        string
	Elapsed        ui.Reader[int64] // 在途耗时（毫秒），同时驱动状态点。
	ContextDetails func()
}

// LogGroupHeaderSpec 描述按会话分组卡片头部的统一渲染参数。
type LogGroupHeaderSpec struct {
	HostKey, HostName, Title, SessionID string
	Count                               int
	Subagent                            bool
	Closed                              func() bool
	OnToggle                            func()
	RenderWorkspace                     func()
	RenderTitle                         func()
	RenderActions                       func()
}

func logCarrierWidth(name string) float32 {
	var w float32
	for _, ch := range name {
		if ch > 127 {
			w += 1.7
		} else {
			w++
		}
	}
	return w
}

// ComputeLogTableLayout 按实际容器宽度与行集合计算中枢与调用日志共用的表格列布局。
func ComputeLogTableLayout(rows []LogRowMetrics, cluster, withDate bool, width int) LogTableLayout {
	l := LogTableLayout{Cluster: cluster, Date: withDate, RouteKey: "activityColAccount"}
	var provider, official bool
	var accountW, providerW float32
	for _, r := range rows {
		if r.Subagent {
			l.Subagent = true
		}
		if r.HasStatus {
			l.HasStatus = true
		}
		if r.Official {
			official = true
			if r.TargetName != "" {
				w := logCarrierWidth(r.TargetName)
				if r.HasTier {
					w += 5
				}
				accountW = max(accountW, w)
			}
		} else {
			provider = true
			providerW = max(providerW, logCarrierWidth(r.TargetName))
		}
	}
	if provider {
		l.RouteKey = "activityColProvider"
		if official {
			l.RouteKey = "activityColRouteTarget"
			if providerW > 0 {
				providerW += 6
			}
		}
	}
	if best := max(accountW, providerW); best > 22 {
		l.Carrier = 2
	} else if best > 12.5 || best == 0 && official {
		l.Carrier = 1
	}
	eff := width
	if withDate {
		eff -= 60
	}
	steps := [3]int{1120, 1340, 1560}
	l.Grid, l.Route = eff >= 660, eff >= 900
	if cluster {
		steps = [3]int{1020, 1280, 1520}
		l.Grid, l.Route = eff >= 820, eff >= 820
	}
	for _, step := range steps {
		if eff >= step {
			l.Tier++
		}
	}
	return l
}

// 列布局和首帧邮箱测宽共用同一组固定尺寸。
func (l LogTableLayout) widths() (gap, action, session float32) {
	i := l.Tier
	gap = [4]float32{8, 10, 14, 16}[i]
	if l.Cluster {
		gap = [4]float32{8, 12, 14, 16}[i]
	} else {
		session = [4]float32{.96, 1.08, 1.22, 1.36}[i]
	}
	action = [4]float32{102, 108, 114, 120}[i]
	if l.HasStatus {
		action = [4]float32{148, 152, 158, 164}[i]
	}
	if l.Subagent {
		action += 26
	}
	return
}

// Columns 返回中枢与调用日志共用的网格轨道样式。
func (l LogTableLayout) Columns() s.Attr {
	i := l.Tier
	tm := float32(LogTimeWidth(i, l.Cluster, l.Date))
	gap, action, session := l.widths()
	tracks := []s.Track{s.Fixed(tm), s.Fixed(action)}
	if !l.Cluster {
		tracks = append(tracks, s.Fr(session))
	}
	if l.Route {
		mdl, acc := l.routeTracks(i)
		tracks = append(tracks, mdl, acc)
	}
	for _, width := range LogMetricWidths(i) {
		tracks = append(tracks, s.Fixed(float32(width)))
	}
	return s.Of(s.Width(s.Fill), s.Columns(s.Tracks(tracks...)), s.GapX(gap), s.Align(s.Center), s.PaddingX(14))
}

func (l LogTableLayout) routeWeights(i int) (float32, float32) {
	var modelW, accountW [4]float32
	if l.Cluster {
		modelW = [3][4]float32{{1, 1, 1, 1}, {1.22, 1.32, 1, 1}, {1, 1.08, 1.12, 1.16}}[l.Carrier]
		accountW = [3][4]float32{{108, 118, 128, 144}, {.85, .86, 210, 232}, {1.08, 1.08, 1.18, 1.2}}[l.Carrier]
	} else {
		modelW = [3][4]float32{{1.12, 1.18, 1.15, 1.18}, {1.2, 1.2, 1.14, 1.1}, {1.26, 1.2, 1.12, 1.1}}[l.Carrier]
		accountW = [3][4]float32{{108, 118, 128, 140}, {.9, .92, 198, 220}, {1.05, 1.12, 1.12, 1.18}}[l.Carrier]
	}
	return modelW[i], accountW[i]
}

func (l LogTableLayout) routeTracks(i int) (s.Track, s.Track) {
	modelW, accountW := l.routeWeights(i)
	acc := s.Fr(accountW)
	if accountW > 2 {
		acc = s.Fixed(accountW)
	}
	return s.Fr(modelW), acc
}

// OwnerWidth 根据表格容器宽度在首帧布局前预估账号列精确像素宽度，避免在途行刷新或虚拟列表重建时先闪完整邮箱再截断。
func (l LogTableLayout) OwnerWidth(tableWidth float32) float32 {
	if tableWidth <= 0 || !l.Route || !l.Grid {
		return 0
	}
	i := l.Tier
	modelW, accW := l.routeWeights(i)
	if accW > 2 {
		return accW
	}
	gap, action, session := l.widths()
	fixed := float32(LogTimeWidth(i, l.Cluster, l.Date)) + action
	for _, mw := range LogMetricWidths(i) {
		fixed += float32(mw)
	}
	cols, frSum := 9, modelW+accW
	if !l.Cluster {
		cols = 10
		frSum += session
	}
	rem := tableWidth - 28 - gap*float32(cols-1) - fixed
	if rem <= 0 || frSum <= 0 {
		return 0
	}
	return rem * accW / frSum
}

func logSurfaceVariant(fraction float32) func() s.Color {
	return func() s.Color { c := Colors(); return c.Surface.Mix(c.Variant, fraction) }
}

// LogHostIcon 统一渲染四宿主对应图标。
func LogHostIcon(hostKey string, size int) ui.Element {
	switch model.NormalizeCoreHostType(hostKey) {
	case model.HostTypeApp:
		return Icon("app-window", size)
	case model.HostTypeCLI:
		return Icon("terminal", size)
	case model.HostTypeExtension:
		return Icon("braces", size)
	default:
		return Icon("code-xml", size)
	}
}

// LogTableHeader 渲染中枢与调用日志共用的列表表头。
func LogTableHeader(p *Page, l LogTableLayout) {
	ui.Box().Style(l.Columns(), s.Height(29), s.FontSize(12), s.FontWeight(s.Semibold), s.Background(logSurfaceVariant(.34)),
		s.TextColor(s.Palette.TextMuted), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border.Alpha(.45))).Children(func() {
		for _, key := range []string{"activityColTime", "activityColAction", "activityColSession", "activityColModel", l.RouteKey} {
			if l.Cluster && key == "activityColSession" || !l.Route && (key == "activityColModel" || key == l.RouteKey) {
				continue
			}
			ui.Text(p.T(key)).Style(s.SingleLine(true)).TooltipTruncated()
		}
		for _, key := range []string{"activityColTtft", "activityColDuration", "activityColRate", "activityColCache", "activityColContext"} {
			ui.Text(p.T(key)).Style(s.TextAlign(s.End), s.SingleLine(true)).TooltipTruncated()
		}
	})
}

// LogGroupHeader 渲染按会话分组卡片的统一标题栏。
func LogGroupHeader(p *Page, spec LogGroupHeaderSpec) {
	many := spec.Count > 1
	closed := spec.Closed
	if closed == nil {
		closed = func() bool { return false }
	}
	bar := ui.Row().Group().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.FontSize(13), s.Height(39), s.PaddingX(14),
		s.Background(logSurfaceVariant(.34)), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border.Alpha(.45)),
		s.When(closed, s.BorderWidth(0)), logFeedback)
	if many && spec.OnToggle != nil {
		bar.Style(s.Hover(s.Background(s.Palette.Border.Alpha(.19)))).OnClick(spec.OnToggle)
	}
	bar.Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(6), s.FontWeight(s.Semibold), s.FontSize(12.5), s.TextColor(dispatchSecondary), s.MaxWidth(230)).Children(func() {
			LogHostIcon(spec.HostKey, 13)
			ui.Text(spec.HostName).Style(s.SingleLine(true)).TooltipTruncated()
		})
		if spec.RenderWorkspace != nil {
			spec.RenderWorkspace()
		}
		ui.Text("·").Style(s.TextColor(s.Palette.TextMuted), s.FontWeight(s.Bold))
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(6)).Children(func() {
			if spec.RenderTitle != nil {
				spec.RenderTitle()
			} else {
				LogSessionTitle(p, spec.SessionID, spec.Title, true, SessionActions{})
			}
		})
		if spec.RenderActions != nil {
			spec.RenderActions()
		}
		if spec.Subagent {
			ui.Row().Style(dispatchAccentBadge(), s.Height(20), s.PaddingX(6), s.NoShrink(true)).Children(func() {
				Icon("bot", 11)
				ui.Text(p.T("topologySubagentBadge")).Style(s.SingleLine(true))
			})
		}
		if many {
			label := p.T("activityClusterCount", "count", strconv.Itoa(spec.Count))
			btn := ui.ButtonBase().Label(label).Style(dispatchMono, s.Height(22), s.NoShrink(true), s.Radius(11), s.PaddingX(10), s.Gap(4),
				s.FontSize(12), s.TextColor(dispatchSecondary), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.65)),
				s.Background(logSurfaceVariant(0)), logFeedback)
			if spec.OnToggle != nil {
				btn.OnClick(spec.OnToggle)
			}
			btn.Children(func() {
				ui.Text(label).Style(s.FontWeight(s.Semibold))
				Icon("chevron-down", 12).Style(s.When(closed, s.Rotate(-90)), logFeedback)
			})
		}
	})
}

// LogExpandButton 渲染分组底部统一的「展开其余 N 条 / 收起」按钮。
func LogExpandButton(p *Page, expanded func() bool, hiddenCount func() int, visibleLimit int, onClick func()) {
	label := func() string {
		if expanded() {
			return p.T("activityClusterCollapse", "count", strconv.Itoa(visibleLimit))
		}
		return p.T("activityClusterExpand", "count", strconv.Itoa(hiddenCount()))
	}
	ui.ButtonBase().Label(label).Style(s.Width(s.Fill), s.Height(36), s.Radius(0), s.Gap(6), s.Align(s.Center), s.Justify(s.Center),
		s.FontWeight(s.Semibold), s.FontSize(12.5), s.TextColor(dispatchSecondary), s.BorderWidth(1, 0, 0, 0),
		s.BorderColor(s.Palette.Border.Alpha(.42)), s.Background(logSurfaceVariant(.20)),
		s.Hover(s.Background(s.Palette.Border.Alpha(.2)), s.TextColor(s.Palette.Accent)), logFeedback).OnClick(onClick).Children(func() {
		Icon("chevron-down", 12).Style(s.When(expanded, s.Rotate(180)), logFeedback)
		ui.Text(label)
	})
}

// LogFrame 同一组记录在中枢整体绘制，在调用日志中按虚拟列表的首尾行分段绘制。
func LogFrame(top, bottom bool) s.Attr {
	var a, b float32
	if top {
		a = 1
	}
	if bottom {
		b = 1
	}
	return s.Of(s.Width(s.Fill), s.Overflow(s.Clip), s.Radius(12*a, 12*a, 12*b, 12*b),
		s.BorderWidth(a, 1, b, 1), s.BorderColor(s.Palette.Border.Alpha(.65)), s.Background(logSurfaceVariant(0)))
}

// LogRowButtonStyle 返回统一的数据行容器样式。
func LogRowButtonStyle(pending, failed, cancelled, topBorder bool, selected func() bool) s.Attr {
	attrs := []s.Attr{
		s.Width(s.Fill), s.MinHeight(46), s.Direction(s.Vertical), s.Align(s.Stretch), s.FontSize(13), s.TextColor(s.Palette.Text),
		s.Hover(s.Background(s.Palette.Border.Alpha(.18))), s.Pressed(s.Background(s.Palette.Accent.Alpha(.11))), logFeedback,
	}
	if topBorder {
		attrs = append(attrs, s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border.Alpha(.42)))
	}
	if pending {
		attrs = append(attrs, s.Background(s.Palette.Accent.Alpha(.05)), s.Hover(s.Background(s.Palette.Accent.Alpha(.09))))
	} else if failed && !cancelled {
		attrs = append(attrs, s.Background(s.Palette.Danger.Alpha(.045)), s.Hover(s.Background(s.Palette.Danger.Alpha(.075))))
	}
	if selected != nil {
		attrs = append(attrs, s.When(selected, s.Background(s.Palette.Accent.Alpha(.10))))
	}
	return s.Of(attrs...)
}

// LogTimelineLine 绘制按会话分组行左侧的时间线竖线。
func LogTimelineLine(p *ui.Painter, b ui.Rect, first, last bool) {
	if first && last {
		return
	}
	center := b.Y + 23
	start, end := b.Y, b.Y+b.H
	if first {
		start = center
	}
	if last {
		end = center
	}
	p.Line(b.X+19.5, start, b.X+19.5, end, 1.5, s.Palette.Border.Alpha(.8))
}
