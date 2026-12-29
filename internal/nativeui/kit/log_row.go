package kit

import (
	"math"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// LogRowContent 渲染中枢与调用日志完全一致的标准日志行内容。
func LogRowContent(p *Page, r LogRowData, l LogTableLayout) {
	box := ui.Box().Style(s.MinHeight(46), s.Padding(10, 14))
	if l.Grid {
		box.Style(l.Columns())
	} else {
		box.Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Wrap(true), s.GapX(8), s.GapY(6))
	}
	box.Children(func() {
		logTimeCell(r, l.Cluster)
		logActionCell(p, r, l.Cluster)
		if !l.Cluster && l.Grid {
			logSessionCell(r)
		}
		if l.Route {
			logModelCell(r)
			logOwnerCell(p, r)
		}
		if r.Updates != nil {
			// 在途时钟每秒更新，只改变文本，不重新挂载其余指标。
			ui.DynamicOn(func() LogMetrics {
				m := r.Updates.Get()
				if r.Pending {
					m.Duration = 0
				}
				if m.Context > 0 {
					m.Total = 0
				}
				return m
			}, func(m LogMetrics) { r.Metrics = m; logMetricCells(p, r) })
		} else {
			logMetricCells(p, r)
		}
		if !l.Cluster && !l.Grid {
			logSessionCell(r).Style(s.Width(s.Fill))
		}
	})
	if !l.Route {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(0, 14, 10, 14), s.FontSize(12.5)).Children(func() {
			logModelCell(r).Style(s.MaxWidth(s.Percent(57)))
			ui.Text("·").Style(MutedStyle)
			logOwnerCell(p, r).Style(s.Grow(1))
		})
	}
}

func logTimeCell(r LogRowData, cluster bool) {
	ui.Row().Style(s.MinWidth(0), s.Gap(8), s.Align(s.Center), s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(dispatchSecondary)).Children(func() {
		if cluster {
			logStatusDot(r, 10, true)
		}
		ui.Text(r.Clock).Style(dispatchMono, s.SingleLine(true), s.When(r.Pending, s.TextColor(s.Palette.Accent), s.FontWeight(s.Semibold)), s.When(!r.Pending && r.Failed, s.TextColor(r.StatusColor), s.FontWeight(s.Semibold)))
	})
}

func logStatusDot(r LogRowData, size float32, ring bool) {
	if r.Pending {
		logPulseDot(size, ring, r.Elapsed)
		return
	}
	if !ring {
		ui.Box().Style(s.Width(size), s.Height(size), s.Radius(size/2), s.NoShrink(true), s.Background(r.StatusColor))
		return
	}
	ui.Box().Style(s.Width(size), s.Height(size), s.Radius(size/2), s.NoShrink(true), s.BorderWidth(2),
		s.Background(logSurfaceVariant(0)), s.BorderColor(r.StatusColor),
		s.When(r.Failed && !r.Cancelled, s.Background(s.Palette.Danger), s.BorderColor(s.Palette.Danger)))
}

func logPulseDot(size float32, ring bool, elapsed ui.Reader[int64]) {
	dot := ui.Box().Style(s.Width(size), s.Height(size), s.NoShrink(true))
	playing := WatchMotion(dot)
	if elapsed != nil {
		ui.Watch(elapsed.Get, func(_, _ int64) {
			if playing() {
				dot.Repaint()
			}
		})
	}
	dot.Draw(func(p *ui.Painter, b ui.Rect) {
		c := b.Center()
		accent := ui.Current().Theme().Accent
		alpha := float32(1)
		if playing() && !p.ReduceMotion() {
			t := float64(p.Now().UnixMilli()%2200) / 2200
			wave := float32(0.5 - 0.5*math.Cos(2*math.Pi*t))
			alpha = 1 - .55*wave
			if elapsed == nil {
				p.AnimationFrameRate(30)
			}
		}
		if ring {
			p.Fill(ui.Rect{X: c.X - size/2, Y: c.Y - size/2, W: size, H: size}, accent.Alpha(.18), size/2)
		}
		r := size * .32
		if !ring {
			r = size / 2
		}
		p.Fill(ui.Rect{X: c.X - r, Y: c.Y - r, W: r * 2, H: r * 2}, accent.Alpha(alpha), r)
	})
}

func logActionCell(p *Page, r LogRowData, cluster bool) {
	ui.Row().Style(s.Gap(4), s.Align(s.Center), s.MinWidth(0), s.Wrap(true), s.Overflow(s.Clip)).Children(func() {
		pillTone := dispatchBadge(r.StatusColor)
		if r.Pending && !r.Failed && !r.Cancelled && r.Kind != "retrying" {
			pillTone = dispatchAccentBadge()
		}
		ui.Row().Style(pillTone, s.Height(22), s.FontSize(12), s.PaddingX(8), s.Radius(6),
			s.MinWidth(26), s.NoShrink(true), s.MaxWidth(s.Fill), s.Overflow(s.Clip), s.When(r.Retries > 0, s.PaddingX(4), s.Gap(2))).Children(func() {
			logActionIcon(r)
			ui.Text(r.ActionLabel).Style(s.SingleLine(true))
		})
		if r.Retries > 0 {
			count := strconv.Itoa(r.Retries)
			label := p.T("activityRetryBadge", "count", count)
			text := label
			if r.Checkpoint != "" || r.StatusTag != "" && r.StatusTag != r.ActionLabel {
				text = count
			}
			ui.Row().Label(label).Style(dispatchBadge(s.Palette.Warning), s.Height(22), s.MinWidth(26), s.NoShrink(true), s.MaxWidth(76), s.FontSize(11), s.Radius(4), s.PaddingX(3), s.Gap(2)).Children(func() {
				Icon("refresh-cw", 11)
				ui.Text(text).Style(s.SingleLine(true))
			})
		}
		if r.Checkpoint != "" {
			ui.Text("#"+r.Checkpoint).Style(dispatchAccentBadge(), dispatchMono, s.Height(22), s.NoShrink(true))
		}
		if r.Pending && !cluster {
			logPulseDot(7, false, r.Elapsed)
		}
		if r.StatusTag != "" && r.StatusTag != r.ActionLabel {
			ui.Text(r.StatusTag).Style(dispatchBadge(r.StatusColor), dispatchMono, s.Height(22), s.NoShrink(true), s.PaddingX(3), s.MaxWidth(s.Fill), s.SingleLine(true))
		}
		if r.Subagent {
			SubagentMark(p)
		}
	})
}

func logActionIcon(r LogRowData) {
	switch {
	case r.Cancelled:
		Icon("ban", 12)
		return
	case r.Failed:
		Icon("circle-alert", 12)
		return
	case r.Kind == "retrying":
		Icon("refresh-cw", 12)
		return
	}
	switch r.ToolName {
	case "run_command", "send_command_input", "run_in_terminal":
		Icon("terminal", 12)
		return
	case "write_file", "edit_file", "write_to_file", "replace_file_content", "multi_replace_file_content":
		Icon("pencil", 12)
		return
	case "read_file", "view_file", "view_code_item":
		Icon("file-text", 12)
		return
	case "grep_search", "list_dir", "find_by_name", "search_web", "codebase_search":
		Icon("search", 12)
		return
	case "invoke_subagent", "send_message":
		Icon("bot", 12)
		return
	}
	switch r.Kind {
	case "compression_task":
		Icon("minimize-2", 12)
	case "prompt_prediction":
		Icon("message-square-plus", 12)
	case "prompt_optimize", "title_generation":
		Icon("wand-sparkles", 12)
	case "chapter_title":
		Icon("bookmark", 12)
	case "image_generation":
		Icon("image", 12)
	case "terminal_classifier":
		Icon("braces", 12)
	case "agent_monitoring", "agent_review":
		Icon("shield-check", 12)
	case "web_search":
		Icon("globe", 12)
	default:
		if r.ToolName != "" {
			Icon("puzzle", 12)
		} else if !r.Pending {
			Icon("circle-check", 12)
		} else {
			Icon("message-square", 12)
		}
	}
}

func logSessionCell(r LogRowData) ui.Element {
	return ui.Row().Style(s.MinWidth(0), s.Gap(5), s.Align(s.Center), s.Overflow(s.Clip)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(6), s.FontWeight(s.Semibold), s.FontSize(12.5), s.TextColor(dispatchSecondary), s.NoShrink(true)).Children(func() {
			LogHostIcon(r.HostKey, 13)
			ui.Text(r.HostShort).Style(s.SingleLine(true))
		})
		if r.RenderSession != nil {
			r.RenderSession()
		} else if r.SessionTitle != "" {
			ui.Text("·").Style(MutedStyle)
			ui.Text(r.SessionTitle).Style(s.SingleLine(true), s.MinWidth(0), s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(dispatchSecondary))
		}
	})
}

func logTextElement(r LogRowData, text string) ui.Element {
	if r.Highlight != nil {
		return r.Highlight(text)
	}
	return ui.Text(text)
}

func logModelCell(r LogRowData) ui.Element {
	box := ui.Row().Style(s.MinWidth(0), s.Gap(4), s.Align(s.Center), s.Overflow(s.Clip))
	box.Children(func() {
		logTextElement(r, r.ModelDisplay).Style(dispatchMono, s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(TitleColor), s.SingleLine(true)).TruncateMiddle()
		if r.ResponseModel != "" && r.ResponseModel != r.ModelDisplay {
			size := box.Size()
			ui.Text("→ "+r.ResponseModel).Style(dispatchMono, MutedStyle, s.SingleLine(true)).TruncateMiddle().Hidden(func() bool { return size.Get().Width < 256 })
		}
	})
	return box
}

func logOwnerCell(p *Page, r LogRowData) ui.Element {
	name := r.TargetText
	term := strings.ToLower(strings.TrimSpace(r.SearchTerm))
	_, canTrim := StripGmailDomain(name)
	canTrim = canTrim && r.Official && (term == "" || !strings.Contains("@gmail.com", term) && !strings.Contains(term, "@"))
	row := ui.Row().Style(s.MinWidth(0), s.Align(s.Center), s.Gap(6), s.Overflow(s.Clip))
	size, ctx := row.Size(), ui.Current()
	var fullW float32
	if canTrim {
		fullW = ctx.ShapeText(name, s.FontSize(13), 0).Width
	}
	label := func() string {
		if !canTrim {
			return name
		}
		avail := size.Get().Width
		if avail <= 0 {
			avail = r.OwnerWidth
		}
		var extra float32
		if r.Tier != nil {
			if tier := r.Tier(); tier != "" {
				extra += tierBadgeWidth(p, tier) + 6
			}
		}
		return FitAccountLabel(name, avail, fullW, extra)
	}
	textStyle := s.Of(s.SingleLine(true), s.FontSize(13), s.When(r.Official, s.TextColor(dispatchSuccess)), s.When(!r.Official, dispatchMono, s.TextColor(dispatchSecondary), s.FontWeight(s.Semibold)))
	row.Children(func() {
		if term == "" || r.Highlight == nil {
			ui.Text(label).Style(textStyle)
		} else {
			ui.DynamicOn(label, func(v string) { r.Highlight(v).Style(textStyle) })
		}
		if r.ShowBYOKTag {
			ui.Text("BYOK").Style(dispatchBadge(dispatchSecondary), s.NoShrink(true), s.Height(17), s.FontSize(10))
		}
		LogTierBadge(p, r.Tier)
	})
	return row
}

// LogTimingColor 统一按耗时快慢分级着色。
func LogTimingColor(ms int64, first bool) s.Color {
	if ms <= 0 {
		return s.Palette.TextMuted
	}
	if first && ms <= 3000 {
		return s.Palette.Success
	}
	if first && ms <= 8000 || !first && ms <= 6000 {
		return s.Palette.Text
	}
	if first && ms <= 15000 || !first && ms <= 18000 {
		return s.Palette.Warning
	}
	return s.Palette.Danger
}

// LogCacheColor 统一按缓存命中率分级着色。
func LogCacheColor(pct float64, has bool) s.Color {
	if !has {
		return s.Palette.TextMuted
	}
	switch {
	case pct >= 70:
		return s.Palette.Success
	case pct >= 30:
		return s.Palette.Text
	case pct > 0:
		return s.Palette.Warning
	default:
		return s.Palette.TextMuted
	}
}

func logMetricCells(p *Page, r LogRowData) {
	m := r.Metrics
	items := [4]struct {
		val   string
		color s.Color
	}{
		{logDuration(m.First), LogTimingColor(m.First, true)},
		{logDuration(m.Duration), LogTimingColor(m.Duration, false)},
		{m.RateLabel(true), s.Palette.Text},
		{m.CacheLabel(), LogCacheColor(m.Cache, m.HasCache)},
	}
	for i, item := range items {
		ui.Row().Style(s.Gap(3), s.Align(s.Center), s.Justify(s.End), s.MinWidth(0)).Children(func() {
			if i == 1 && r.Pending && r.Elapsed != nil {
				ui.Text(func() string { return logDuration(r.Elapsed.Get()) }).Style(logMetricText, s.TextColor(s.Palette.Accent)).Tooltip(p.T("activityPending"))
				return
			}
			if i == 1 && r.Pending && r.Updates != nil {
				ui.Text(func() string { return logDuration(r.Updates.Get().Duration) }).Style(logMetricText, s.TextColor(s.Palette.Accent),
					s.When(func() bool { return r.Updates.Get().Duration <= 0 }, s.TextColor(s.Palette.TextMuted), s.FontWeight(s.Regular)))
				return
			}
			val := item.val
			if val == "" || val == "--" {
				val = "—"
			}
			if i == 1 && r.Pending {
				ui.Text(val).Style(logMetricText, s.TextColor(TitleColor), s.When(val == "—", s.TextColor(s.Palette.TextMuted), s.FontWeight(s.Regular)))
				return
			}
			ui.Text(val).Style(logMetricText, s.TextColor(item.color), s.When(val == "—", s.TextColor(s.Palette.TextMuted), s.FontWeight(s.Regular)))
		})
	}
	logContextCell(p, r)
}

func logContextCell(p *Page, r LogRowData) {
	m := r.Metrics
	n, limit := m.Context, m.Limit
	label := FormatCompactTokens(p.Lang, n)
	if n <= 0 {
		label = "—"
	}
	tip := p.T("modelsContextUsage")
	pct := float32(0)
	if limit > 0 && n > 0 {
		pct = float32(n) / float32(limit)
		label = logPercent(float64(n) * 100 / float64(limit))
		tip += "\n" + p.T("modelsContextUsed", "used", FormatTokenWithCompact(p.Lang, n), "limit", FormatTokenWithCompact(p.Lang, limit))
	} else if n > 0 {
		tip += "\n" + FormatTokenWithCompact(p.Lang, n)
	} else if m.Total > 0 {
		label = FormatCompactTokens(p.Lang, m.Total)
		tip = p.T("activityDetailTotalTokens") + "  " + FormatTokenWithCompact(p.Lang, m.Total)
	}
	color := s.Palette.Text
	if pct >= .9 {
		color = s.Palette.Danger
	} else if pct >= .75 {
		color = s.Palette.Warning
	}
	anchor := ui.Row().Style(s.Align(s.Center), s.Justify(s.End), s.MinWidth(0), s.Gap(4), s.Padding(2, 4, 2, 0), s.Radius(8)).Tooltip(tip)
	if n > 0 && r.ContextDetails != nil {
		open := ui.NewSignal(false)
		anchor.Label(tip).Role(ui.RoleButton).Focusable().OnClick(func() { open.Set(!open.Peek()) }).Style(s.Hover(s.Background(s.Palette.Border.Alpha(.2))), s.When(open, s.Background(s.Palette.Border.Alpha(.3))), logFeedback)
		ui.Popover(anchor, open, func(panel ui.Element) {
			panel.Style(PopoverMotion(), s.Width(336), s.MaxHeight(352), s.Gap(8), s.Padding(18), s.Radius(16), s.FontSize(12), s.Background(logSurfaceVariant(0)))
			ui.ScrollView().Scrollbars(false).Style(s.MinHeight(0), s.Gap(8)).Children(r.ContextDetails)
			IconButton("x", p.T("commonClose"), func() { open.Set(false) }).Style(s.Width(22), s.Height(22), s.Position(s.Absolute), s.Top(14), s.Right(12))
		}, ui.Placement{Side: ui.SideBottom, Align: s.End, Offset: 8})
	}
	anchor.Children(func() {
		ui.Text(label).Style(s.FontFeatures("tnum"), s.SingleLine(true), s.TextAlign(s.End), s.FontWeight(s.Bold), s.FontSize(12.5), s.TextColor(color), s.When(label == "—", s.TextColor(s.Palette.TextMuted)))
		if n > 0 && limit > 0 {
			ui.Box().Style(s.Width(16), s.Height(16), s.NoShrink(true), s.Rotate(-90)).Draw(func(p *ui.Painter, b ui.Rect) {
				mid := b.Center()
				var ring ui.Path
				ring.Circle(mid.X, mid.Y, 6)
				p.StrokePath(&ring, 1.6, s.Palette.Border)
				if pct > 0 {
					p.StrokePath(ring.Trim(0, min(1, pct)), 1.6, color)
				}
			})
		}
	})
}
