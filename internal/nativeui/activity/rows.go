package activity

import (
	"cmp"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

var (
	badge        = s.Of(s.Align(s.Center), s.Gap(4), s.Radius(5), s.FontWeight(s.Semibold), s.FontSize(11.5), s.Height(22), s.PaddingX(6), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.82)), s.Background(surfaceVariant(.78)), s.TextColor(secondary))
	infoBadge    = s.Of(s.TextColor(info), s.Background(s.LightDark(s.Hex("#ebf5fb"), s.Hex("#112e42"))), s.BorderColor(info.Alpha(.28)))
	warningBadge = s.Of(s.TextColor(warning), s.Background(s.LightDark(s.Hex("#fbf2de"), s.Hex("#331c08"))), s.BorderColor(warning.Alpha(.30)))
	metricStyle  = s.Of(mono, s.FontSize(13), s.SingleLine(true), s.TextAlign(s.End), s.FontWeight(s.Semibold))
)

func compactDuration(value string) string { return strings.ReplaceAll(value, " ", "") }
func hasCheckpoint(r *record) bool {
	return text(r.CompressionState) == "compression_task" && r.CheckpointIndex != nil
}
func cancelled(l *model.ActivityLog) bool {
	return l.StatusCode == model.StatusClientClosedRequest || text(l.ErrorSource) == model.ErrorSourceRequestCancelled
}
func showStatus(r *record) bool {
	if pending(r.ActivityLog) || r.StatusCode == 200 && !failed(r.ActivityLog) {
		return false
	}
	return text(r.ErrorMessage) == "" || !cancelled(r.ActivityLog) && r.StatusCode >= 400 && r.StatusCode <= 999
}

func statusColor(l *model.ActivityLog) s.Color {
	switch {
	case pending(l):
		return s.Palette.Accent
	case cancelled(l):
		return s.Palette.TextMuted
	case failed(l):
		return negative
	default:
		return success
	}
}

func (a *screen) logRow(row listRow) ui.Element {
	r := row.record
	l, t := r.ActivityLog, row.layout
	selected := func() bool { sel := a.selected.Get(); return sel != nil && sel.ID == l.ID }
	label := strings.Join([]string{a.T("activityDetailTitle"), stamp(r.Timestamp, true), a.Mask(clean(r.name())), a.status(l)}, "  ")
	el := ui.ButtonBase().Label(label).OnClick(func() { a.selected.Set(l) }).Style(s.Width(s.Fill), s.MinHeight(46), s.Direction(s.Vertical), s.Align(s.Stretch), s.FontSize(13), s.TextColor(s.Palette.Text),
		s.Hover(s.Background(s.Palette.Border.Alpha(.18))), s.Pressed(s.Background(s.Palette.Accent.Alpha(.11))), feedback,
		s.When(!row.first, s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border.Alpha(.42))),
		s.When(pending(l), s.Background(s.Palette.Accent.Alpha(.05)), s.Hover(s.Background(s.Palette.Accent.Alpha(.09)))),
		s.When(failed(l) && !cancelled(l), s.Background(s.Palette.Danger.Alpha(.045)), s.Hover(s.Background(s.Palette.Danger.Alpha(.075)))),
		s.When(selected, s.Background(s.Palette.Accent.Alpha(.10))))
	if t.cluster && !(row.first && row.last) {
		el.Draw(func(p *ui.Painter, b ui.Rect) {
			center := b.Y + 23
			start, end := b.Y, b.Y+b.H
			if row.first {
				start = center
			}
			if row.last {
				end = center
			}
			p.Line(b.X+19.5, start, b.X+19.5, end, 1.5, s.Palette.Border.Alpha(.8))
		})
	}
	el.Children(func() {
		if t.detailed {
			a.detailedRow(row)
		} else {
			a.compactRow(row)
		}
		if failed(l) {
			a.failureBanner(l)
		}
	})
	return el
}

func (a *screen) compactRow(row listRow) {
	r, t := row.record, row.layout
	box := ui.Box().Style(s.MinHeight(46), s.Padding(10, 14))
	if t.grid {
		box.Style(t.columns())
	} else {
		box.Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Wrap(true), s.GapX(8), s.GapY(6))
	}
	box.Children(func() {
		a.timeCell(row)
		a.actionCell(r, t.cluster)
		if !t.cluster && t.grid {
			a.sessionCell(r)
		}
		if t.route {
			a.modelCell(r)
			a.routeCell(r, t.routeKey)
		}
		a.performance(r, false)
		if !t.cluster && !t.grid {
			a.sessionCell(r).Style(s.Width(s.Fill))
		}
	})
	if !t.route {
		ui.Row().Style(line, s.Padding(0, 14, 10, 14), s.FontSize(12.5)).Children(func() {
			a.modelCell(r).Style(s.MaxWidth(s.Percent(57)))
			ui.Text("·").Style(kit.MutedStyle)
			a.routeCell(r, t.routeKey).Style(s.Grow(1))
		})
	}
}

func (a *screen) detailedRow(row listRow) {
	r, t := row.record, row.layout
	ui.Column().Style(s.Width(s.Fill), s.Padding(10, 14), s.Gap(6)).Children(func() {
		ui.Row().Style(line, s.Wrap(true), s.GapY(4)).Children(func() {
			a.timeCell(row)
			a.actionCell(r, t.cluster)
			if t.cluster {
				a.modelCell(r).Style(s.Grow(1), s.MaxWidth(300))
			} else {
				a.sessionCell(r).Style(s.MaxWidth(260))
			}
			kit.Spacer()
			a.performance(r, true)
		})
		ui.Row().Style(line, s.Wrap(true), s.FontSize(12.5), s.Gap(6)).Children(func() {
			if !t.cluster {
				a.modelCell(r).Style(s.MaxWidth(230))
				ui.Text("·").Style(kit.MutedStyle)
			}
			a.routeCell(r, "activityColRouteTarget").Style(s.MaxWidth(260))
			if step := r.meta.Step; step != nil {
				kit.Muted(a.T("activityDetailStepNumber", "step", strconv.Itoa(*step)))
			}
			ui.Text(clean(r.Method)+" "+a.path(r.Path)).Style(kit.MutedStyle, s.Grow(1), s.SingleLine(true), s.MaxWidth(230)).TooltipTruncated()
			kit.Spacer()
			for _, pair := range []struct{ key, value string }{{"topologyTickerInput", tokens(r.InputTokens)}, {"topologyTickerOutput", tokens(r.OutputTokens)}, {"activityDetailTotalTokens", r.total()}, {"activityColCache", r.cacheHit()}, {"activityCostLabel", r.cost()}} {
				if pair.value == "" || pair.value == missing {
					continue
				}
				ui.Row().Style(s.Gap(3), s.Align(s.Center)).Children(func() {
					kit.Muted(a.T(pair.key))
					ui.Text(pair.value).Style(mono, s.FontWeight(s.Semibold))
				})
			}
		})
	})
}

func (a *screen) failureBanner(l *model.ActivityLog) {
	tone := negative
	if cancelled(l) {
		tone = s.Palette.TextMuted
	}
	reason := a.T(failureKey(l))
	if !a.Private && text(l.ErrorMessage) != "" {
		reason += " · " + short(clean(text(l.ErrorMessage)), 280)
	}
	ui.Text(reason).Style(mono, s.FontSize(12.5), s.FontWeight(s.Medium), s.BreakAll(true), s.MaxLines(2), s.Margin(0, 14, 10, 14), s.Padding(6, 12), s.Radius(6), s.BorderWidth(1), s.TextColor(tone), s.BorderColor(tone.Alpha(.22)), s.Background(tone.Alpha(.045)))
}

func (a *screen) timeCell(row listRow) {
	r := row.record
	when := stamp(r.Timestamp, false)
	if row.layout.date && r.Timestamp > 0 {
		when = time.UnixMilli(r.Timestamp).Format("01-02 15:04:05")
	}
	ui.Row().Style(s.MinWidth(0), s.Gap(8), s.Align(s.Center), s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(secondary)).Tooltip(stamp(r.Timestamp, true) + " · " + a.status(r.ActivityLog)).Children(func() {
		if row.layout.cluster || row.layout.detailed && !row.layout.timeline {
			if pending(r.ActivityLog) {
				gentleDot(10, true)
			} else {
				ui.Box().Style(s.Width(10), s.Height(10), s.Radius(5), s.NoShrink(true), s.BorderWidth(2), s.Background(surfaceVariant(0)), s.BorderColor(statusColor(r.ActivityLog)),
					s.When(failed(r.ActivityLog) && !cancelled(r.ActivityLog), s.Background(s.Palette.Danger), s.BorderColor(s.Palette.Danger)))
			}
		}
		ui.Text(when).Style(mono, s.SingleLine(true), s.When(pending(r.ActivityLog) || failed(r.ActivityLog), s.TextColor(statusColor(r.ActivityLog)), s.FontWeight(s.Semibold)))
	})
}

func (a *screen) actionCell(r *record, cluster bool) {
	label := a.action(r)
	tip := label + " · " + a.status(r.ActivityLog)
	if !a.Private && len(r.meta.ToolCalls) > 0 {
		if target := clean(r.meta.ToolCalls[0].Target); target != "" {
			tip += "\n" + short(target, 240)
		}
	}
	ui.Row().Style(s.Gap(4), s.Align(s.Center), s.MinWidth(0), s.Overflow(s.Clip)).Children(func() {
		mark := ui.Row().Style(badge, s.MinWidth(26), s.FontSize(12), s.PaddingX(8), s.Radius(6), s.Overflow(s.Clip), s.When(r.RetryCount > 0 || r.IsSubagent, s.PaddingX(4), s.Gap(2))).Tooltip(tip)
		mark.Children(func() {
			actionIcon(r, mark)
			ui.Text(label).Style(s.SingleLine(true))
		})
		if r.RetryCount > 0 {
			ui.Row().Style(badge, warningBadge, s.MinWidth(26), s.NoShrink(true), s.MaxWidth(76), s.FontSize(11), s.Radius(4), s.PaddingX(3), s.Gap(2)).Tooltip(a.T("activityRetryCount")).Children(func() {
				kit.Icon("refresh-cw", 11)
				ui.Text(a.T("activityRetryBadge", "count", strconv.Itoa(r.RetryCount))).Style(s.SingleLine(true)).TooltipTruncated()
			})
		}
		if hasCheckpoint(r) {
			ui.Text("#"+tokens(r.CheckpointIndex)).Style(badge, infoBadge, mono, s.NoShrink(true)).Tooltip(a.T("activityCheckpointIndex", "index", tokens(r.CheckpointIndex)))
		}
		if pending(r.ActivityLog) && !cluster {
			pendingDot()
		}
		if showStatus(r) && label != a.status(r.ActivityLog) {
			color := statusColor(r.ActivityLog)
			ui.Text(a.status(r.ActivityLog)).Style(badge, mono, s.MaxWidth(58), s.SingleLine(true), s.TextColor(color), s.BorderColor(color.Alpha(.3)), s.Background(color.Alpha(.07))).TooltipTruncated()
		}
		if cluster && r.IsSubagent {
			a.subagentBadge(true)
		}
	})
}

func actionIcon(r *record, mark ui.Element) {
	tool := text(r.ToolCallName)
	if tool == "" && len(r.meta.ToolCalls) > 0 {
		tool = r.meta.ToolCalls[0].Name
	}
	switch tool {
	case "run_command", "send_command_input", "run_in_terminal":
		kit.Icon("terminal", 12)
	case "write_file", "edit_file", "write_to_file", "replace_file_content", "multi_replace_file_content":
		kit.Icon("pencil", 12)
	case "read_file", "view_file", "view_code_item":
		kit.Icon("file-text", 12)
	case "grep_search", "list_dir", "find_by_name", "search_web", "codebase_search":
		kit.Icon("search", 12)
	case "invoke_subagent", "send_message":
		mark.Style(infoBadge)
		kit.Icon("bot", 12)
	default:
		switch text(r.CompressionState) {
		case "compression_task":
			mark.Style(infoBadge)
			kit.Icon("minimize-2", 12)
		case "prompt_prediction":
			mark.Style(infoBadge)
			kit.Icon("message-square-plus", 12)
		case "prompt_optimize", "title_generation":
			if text(r.CompressionState) == "prompt_optimize" {
				mark.Style(infoBadge)
			}
			kit.Icon("wand-sparkles", 12)
		case "chapter_title":
			kit.Icon("bookmark", 12)
		case "image_generation":
			mark.Style(infoBadge)
			kit.Icon("image", 12)
		case "terminal_classifier":
			kit.Icon("braces", 12)
		case "agent_monitoring", "agent_review":
			mark.Style(s.TextColor(success), s.Background(success.Alpha(.07)), s.BorderColor(success.Alpha(.28)))
			kit.Icon("shield-check", 12)
		case "web_search":
			mark.Style(infoBadge)
			kit.Icon("globe", 12)
		default:
			if tool != "" {
				kit.Icon("puzzle", 12)
			} else if r.name() != missing {
				mark.Style(active)
				kit.Icon("message-square", 12)
			} else {
				kit.Icon("globe", 12)
			}
		}
	}
}

func (a *screen) subagentBadge(compact bool) {
	key := "activityBadgeSubagent"
	if compact {
		key = "activitySubagentShort"
	}
	ui.Row().Style(badge, infoBadge, s.MinWidth(23), s.MaxWidth(64), s.NoShrink(true), s.Gap(2), s.PaddingX(3), s.FontSize(11), s.Height(20)).Tooltip(a.T("activityBadgeSubagentTitle")).Children(func() {
		kit.Icon("bot", 11)
		ui.Text(a.T(key)).Style(s.SingleLine(true))
	})
}

func (a *screen) sessionCell(r *record) ui.Element {
	return ui.Row().Style(s.MinWidth(0), s.Gap(5), s.Align(s.Center), s.Overflow(s.Clip)).Children(func() {
		a.hostBadge(a.host(text(r.ClientSource)), true)
		if id := r.root(); id != "" {
			ui.Text("·").Style(kit.MutedStyle)
			a.sessionTitle(id, text(r.SessionTitle), false)
		}
		if r.IsSubagent {
			a.subagentBadge(true)
		}
	})
}

func (a *screen) modelCell(r *record) ui.Element {
	name := a.Mask(clean(r.name()))
	response := a.Mask(clean(cmp.Or(text(r.identity.ResponseModelID), r.meta.Response)))
	tip := name
	if response != "" && response != name {
		tip += "\n" + a.T("modelsRouteResponse") + "  " + response
	}
	box := ui.Row().Style(s.MinWidth(0), s.Gap(4), s.Align(s.Center), s.Overflow(s.Clip)).Tooltip(tip)
	box.Children(func() {
		a.highlight(name).Style(mono, s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(kit.TitleColor), s.SingleLine(true))
		if response != "" && response != name {
			size := box.Size()
			ui.Text("→ "+response).Style(mono, kit.MutedStyle, s.SingleLine(true)).Hidden(func() bool { return size.Get().Width < 256 })
		}
	})
	return box
}

func (a *screen) routeCell(r *record, key string) ui.Element {
	name := a.target(r.ActivityLog)
	return ui.Row().Style(s.MinWidth(0), s.Align(s.Center), s.Gap(6), s.Overflow(s.Clip)).Tooltip(name).Children(func() {
		if r.IsRelayed {
			kit.Icon("arrow-right", 12).Style(s.TextColor(warning)).Tooltip(a.T("activityDetailStatusRelayed"))
		}
		a.highlight(name).Style(s.SingleLine(true), s.FontSize(13), s.TextColor(secondary), s.When(byok(r), mono, s.TextColor(success), s.FontWeight(s.Semibold)))
		if byok(r) && key == "activityColRouteTarget" {
			ui.Text("BYOK").Style(badge, s.NoShrink(true), s.Height(17), s.FontSize(10))
		}
		a.tierBadge(r)
	})
}

func timingColor(ms int64, first bool) s.Color {
	if ms <= 0 {
		return s.Palette.TextMuted
	}
	if first && ms <= 3000 {
		return success
	}
	if first && ms <= 8000 || !first && ms <= 6000 {
		return s.Palette.Text
	}
	if first && ms <= 15000 || !first && ms <= 18000 {
		return warning
	}
	return negative
}

func cacheDisplay(r *record) (string, s.Color) {
	p := r.cachePercent()
	if p == nil {
		return missing, s.Palette.TextMuted
	}
	switch {
	case *p >= 70:
		return fmt.Sprintf("%.0f%%", math.Round(*p)), success
	case *p >= 30:
		return fmt.Sprintf("%.0f%%", math.Round(*p)), s.Palette.Text
	case *p >= 10:
		return fmt.Sprintf("%.0f%%", math.Round(*p)), warning
	case *p > 0:
		return fmt.Sprintf("%.1f%%", *p), warning
	default:
		return "0%", s.Palette.TextMuted
	}
}

func (a *screen) performance(r *record, detailed bool) {
	v, approx := r.speed()
	speed := rate(v, approx)
	tip := a.T("activityDetailFirstToken") + "  " + duration(float64(r.first())) + "\n" + a.T("activityDetailDuration") + "  " + duration(float64(r.DurationMs)) + "\n" + a.T("activityDetailTps") + "  " + speed
	if reason := speedKeys[text(r.SpeedUnmeasurableReason)]; reason != "" {
		tip += "\n" + a.T(reason)
	}
	if v > 0 {
		speed = fmt.Sprintf("%.0f t/s", math.Round(v))
		if approx {
			speed = "≈" + speed
		}
	}
	cache, color := cacheDisplay(r)
	for i, metric := range []struct {
		key, val string
		color    s.Color
	}{
		{"activityColTtft", compactDuration(duration(float64(r.first()))), timingColor(r.first(), true)},
		{"activityColDuration", compactDuration(duration(float64(r.DurationMs))), timingColor(r.DurationMs, false)},
		{"activityColRate", speed, s.Palette.Text}, {"activityColCache", cache, color},
	} {
		if detailed && i == 3 {
			continue
		}
		if i == 3 {
			tip = a.T("activityMetricCacheHitTooltip")
		}
		ui.Row().Style(s.Gap(3), s.Align(s.Center), s.Justify(s.End), s.MinWidth(0)).Tooltip(tip).Children(func() {
			if detailed {
				kit.Muted(a.T(metric.key))
			}
			if i == 1 && pending(r.ActivityLog) {
				a.pendingTime(r)
				return
			}
			label := metric.val
			if label == missing {
				label = "—"
			}
			ui.Text(label).Style(metricStyle, s.TextColor(metric.color), s.When(metric.val == missing, s.TextColor(s.Palette.TextMuted), s.FontWeight(s.Regular)))
		})
	}
	a.contextCell(r)
}

// 只在可见且未完成的行内运行，回收、隐藏窗口或请求结束时一同停钟。
func (a *screen) pendingTime(r *record) {
	if r.Timestamp <= 0 {
		ui.Text(missing).Style(metricStyle)
		return
	}
	elapsed := func() string { return compactDuration(duration(float64(time.Now().UnixMilli() - r.Timestamp))) }
	label := ui.NewSignal(elapsed())
	window := ui.Current()
	hidden := window.WindowHidden()
	ui.Effect(func() {
		if hidden.Get() {
			return
		}
		var stop, tick func()
		tick = func() { stop = window.After(time.Second, func() { label.Set(elapsed()); tick() }) }
		tick()
		ui.OnCleanup(func() { stop() })
	})
	ui.Text(label).Style(metricStyle, s.TextColor(s.Palette.Accent)).Tooltip(a.T("activityPending"))
}

func (a *screen) contextCell(r *record) {
	n, limit := r.context()
	label := contextText(n, limit)
	tip := a.T("modelsContextUsage")
	pct := float32(0)
	if limit > 0 && n > 0 {
		pct = float32(n) / float32(limit)
		if pct >= .1 {
			label = fmt.Sprintf("%.0f%%", math.Round(float64(n)*100/float64(limit)))
		} else {
			label = fmt.Sprintf("%.1f%%", float64(pct)*100)
		}
		tip += "\n" + a.T("modelsContextUsed", "used", strconv.FormatInt(n, 10), "limit", strconv.FormatInt(limit, 10))
	} else if n <= 0 && value(r.TotalTokens) > 0 {
		label = contextText(int64(*r.TotalTokens), 0)
		tip = a.T("activityDetailTotalTokens") + "  " + r.total()
	}
	color := s.Palette.Text
	if pct >= .9 {
		color = negative
	} else if pct >= .75 {
		color = warning
	}
	anchor := ui.Row().Style(s.Align(s.Center), s.Justify(s.End), s.MinWidth(0), s.Gap(4), s.Padding(2, 4, 2, 0), s.Radius(8)).Tooltip(tip)
	if n > 0 {
		open := ui.NewSignal(false)
		anchor.Label(tip).Role(ui.RoleButton).Focusable().OnClick(func() { open.Set(!open.Peek()) }).Style(s.Hover(s.Background(s.Palette.Border.Alpha(.2))), s.When(open, s.Background(s.Palette.Border.Alpha(.3))), feedback)
		ui.Popover(anchor, open, func(panel ui.Element) {
			panel.Style(kit.PopoverMotion(), s.Width(336), s.MaxHeight(352), s.Gap(8), s.Padding(18), s.Radius(16), s.FontSize(12), s.Background(surfaceVariant(0)))
			ui.ScrollView().Scrollbars(false).Style(s.MinHeight(0), s.Gap(8)).Children(func() { a.contextBreakdown(r, n, limit) })
			kit.IconButton("x", a.T("commonClose"), func() { open.Set(false) }).Style(s.Width(22), s.Height(22), s.Position(s.Absolute), s.Top(14), s.Right(12))
		}, ui.Placement{Side: ui.SideBottom, Align: s.End, Offset: 8})
	}
	anchor.Children(func() {
		ui.Text(label).Style(metricStyle, s.FontWeight(s.Bold), s.FontSize(12.5), s.TextColor(color), s.When(label == missing, s.TextColor(s.Palette.TextMuted)))
		if n > 0 {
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
