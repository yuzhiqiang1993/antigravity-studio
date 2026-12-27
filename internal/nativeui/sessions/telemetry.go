package sessions

import (
	"fmt"
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
)

var (
	warnText  = s.LightDark(s.Hex("#78350F"), s.Hex("#FDE68A"))
	warnFill  = s.LightDark(s.Hex("#FBF0D9"), s.Hex("#331C08"))
	errorText = s.LightDark(s.Hex("#7F1D1D"), s.Hex("#FECACA"))
	success   = s.LightDark(s.Hex("#065F46"), s.Hex("#10B981"))
	tertiary  = s.LightDark(s.Hex("#475569"), s.Hex("#94A3B8"))
	colEdge   = s.Of(s.BorderWidth(0, 1, 0, 0), s.BorderColor(s.Palette.Border.Alpha(.5)), s.Align(s.Center), s.Justify(s.End))
)

func (v *screen) telemetry(e *entry, narrow func() bool) {
	ui.Row().Style(s.Align(s.Center), s.NoShrink(true), s.FontSize(11.5), s.TextColor(s.Palette.TextMuted)).Children(func() {
		ui.Row().Style(colEdge, s.Height(18), s.PaddingRight(10), s.Gap(2), s.Width(108), s.Overflow(s.Clip), s.When(narrow, s.Width(s.Auto))).Tooltip(v.callInfo(e)).Children(func() { v.calls(e) })
		ui.Row().Style(colEdge, s.Height(18), s.Width(116), s.PaddingX(10), s.When(narrow, s.Width(s.Auto))).Children(func() {
			switch {
			case e.ContextTokens > 0:
				v.contextIndicator(e)
			case e.TotalTokens > 0:
				ui.Text(tokens(e.TotalTokens)+" "+v.T("quotaValueTokenUnit")).Style(mono, s.TextColor(secondary)).Tooltip(v.contextInfo(e))
			default:
				ui.Text("—").Style(s.Opacity(.6)).Tooltip(v.contextInfo(e))
			}
		})
		size, tip := "—", ""
		if e.SizeBytes > 0 {
			key := "sessionsStorage"
			if e.SizeBytes >= 50<<20 {
				key = "sessionsStorageLarge"
			}
			size = storage(e.SizeBytes)
			tip = v.T(key, "size", size, "limit", "50")
		}
		ui.Text(size).Style(mono, s.Width(78), s.PaddingLeft(10), s.TextAlign(s.End), s.When(narrow, s.Width(s.Auto)), s.When(e.SizeBytes <= 0, s.Opacity(.6)), s.When(e.SizeBytes >= 50<<20, s.TextColor(warnText), s.FontWeight(s.Semibold))).Tooltip(tip)
	})
}

func (v *screen) callInfo(e *entry) string {
	key := "sessionsNoTurns"
	switch {
	case e.StepCount > 0 && e.ModelCallCount > 0 && e.StepCount != e.ModelCallCount:
		key = "sessionsTurnsAndCalls"
	case e.StepCount > 0:
		key = "sessionsTurnsOnly"
	case e.ModelCallCount > 0:
		key = "sessionsCallsOnly"
	}
	return v.T(key, "steps", strconv.Itoa(e.StepCount), "calls", strconv.Itoa(e.ModelCallCount))
}

func (v *screen) calls(e *entry) {
	part := func(count int, unit string) {
		ui.Text(strconv.Itoa(count)).Style(mono, s.TextColor(secondary), s.FontWeight(s.Semibold))
		ui.Text(v.count(unit, count)).Style(s.SingleLine(true), s.MinWidth(0))
	}
	switch {
	case e.StepCount > 0 && e.ModelCallCount > 0 && e.StepCount != e.ModelCallCount:
		part(e.StepCount, "sessionsTurnAbbr")
		ui.Text("·").Style(s.MarginX(3), s.Opacity(.6))
		part(e.ModelCallCount, "sessionsCallAbbr")
	case e.StepCount > 0:
		part(e.StepCount, "sessionsTurnsUnit")
	case e.ModelCallCount > 0:
		part(e.ModelCallCount, "sessionsCallsUnit")
	default:
		ui.Text("—").Style(s.Opacity(.6))
	}
}

func (e *entry) ratio() float32 {
	if e.limit <= 0 {
		return 0
	}
	return float32(e.ContextTokens) / float32(e.limit)
}

func (v *screen) contextIndicator(e *entry) {
	open := ui.NewSignal(false)
	tip := v.T("modelsContextUnknownSummary", "used", compactCount(e.ContextTokens))
	if e.limit > 0 {
		key, left := "modelsContextRemainingSummary", e.limit-e.ContextTokens
		if left < 0 {
			key, left = "modelsContextOverSummary", -left
		}
		tip = v.T(key, "percent", fmt.Sprintf("%.1f", 100*e.ratio()), "used", compactCount(e.ContextTokens), "limit", compactCount(e.limit), "amount", compactCount(left))
		if e.physical > 0 && e.physical != e.limit {
			tip += " · " + v.T("modelsContextModelMax", "limit", compactCount(e.physical))
		}
	}
	text, stroke := secondary, tertiary
	switch ratio := e.ratio(); {
	case ratio >= .9:
		text, stroke = errorText, s.Palette.Danger
	case ratio >= .75:
		text, stroke = warnText, s.Palette.Warning
	}
	trigger := ui.ButtonBase().Label(tip).Tooltip(func() string {
		if open.Get() {
			return ""
		}
		return tip
	}).Style(s.Radius(6), s.Gap(4), s.Padding(2), s.TextColor(text), s.Hover(s.Background(s.Palette.SurfacePressed.Alpha(.55))), s.When(open, s.Background(s.Palette.SurfacePressed.Alpha(.55))), feedback).OnClick(func() { open.Set(!open.Peek()) }).Children(func() {
		ui.Text(v.T("trayDispatchContextShort")+" "+tokens(e.ContextTokens)).Style(mono, s.FontSize(11.5), s.When(e.ratio() >= .75, s.FontWeight(s.Semibold)))
		ui.Box().Style(s.Width(14), s.Height(14), s.Rotate(-90)).Draw(func(p *ui.Painter, r ui.Rect) {
			ring := (&ui.Path{}).Circle(r.X+r.W/2, r.Y+r.H/2, 5.25)
			p.StrokePath(ring, 1.63, s.Palette.Border)
			end := min(1, e.ratio())
			if d := p.Now().Sub(e.flash); d < 300*time.Millisecond && !p.ReduceMotion() {
				start := min(1, e.previousRatio)
				end = start + (end-start)*standard(float32(d)/float32(300*time.Millisecond))
				p.AnimationFrame()
			}
			if end > 0 {
				p.StrokePath(ring.Trim(0, end), 1.63, stroke)
			}
		})
	})
	ui.Popover(trigger, open, func(panel ui.Element) {
		panel.Style(kit.PopoverMotion(), s.Width(340), s.MaxWidth(s.Percent(95)), s.Padding(16), s.Gap(10), s.FontSize(12), s.Radius(16), s.Background(surface))
		ui.Row().Style(line).Children(func() {
			kit.Icon("sparkles", 14).Style(s.TextColor(kit.TitleColor))
			ui.Text(v.T("modelsContextUsage")).Style(s.MinWidth(0), s.SingleLine(true), s.FontSize(13), s.FontWeight(s.Semibold)).Tooltip(v.contextInfo(e))
			if e.limit > 0 {
				key := "modelsContextPhysicalLimit"
				switch e.limitKind {
				case "official_compression":
					key = "modelsContextAutoLimit"
				case "custom_compression":
					key = "modelsContextCustomLimit"
				}
				ui.Text(v.T(key)).Style(s.FontSize(10.5), s.Padding(2, 6), s.Radius(6), s.Background(s.Palette.Accent.Alpha(.10)), s.TextColor(kit.TitleColor), s.MaxWidth(150), s.SingleLine(true)).Tooltip(v.T(key+"Hint", "limit", compactCount(e.limit)))
			}
			kit.Spacer()
			kit.IconButton("x", v.T("commonClose"), func() { open.Set(false) }).Style(s.Width(22), s.Height(22))
		})
		ui.Row().Style(line, s.Wrap(true)).Children(func() {
			big := s.Of(mono, s.FontSize(28), s.FontWeight(s.Bold))
			if e.limit <= 0 {
				ui.Text(compactCount(e.ContextTokens)).Style(big)
				kit.Muted(v.T("modelsContextLimitUnknown"))
				return
			}
			ui.Text(fmt.Sprintf("%.1f%%", e.ratio()*100)).Style(big)
			ui.Text(v.T("modelsContextUsed", "used", compactCount(e.ContextTokens), "limit", compactCount(e.limit))).Style(mono)
		})
		if e.limit > 0 {
			key, left := "modelsContextRemaining", e.limit-e.ContextTokens
			if left < 0 {
				key, left = "modelsContextOver", -left
			}
			ui.Row().Style(kit.ToolbarStyle, s.FontSize(11.5)).Children(func() {
				ui.Text(v.T(key, "amount", compactCount(left))).Style(mono, s.TextColor(text))
				if e.physical > 0 && e.physical != e.limit {
					kit.Spacer()
					ui.Text(v.T("modelsContextModelMax", "limit", compactCount(e.physical))+fmt.Sprintf(" (%.1f%%)", 100*float64(e.ContextTokens)/float64(e.physical))).Style(mono, s.TextColor(s.Palette.TextMuted))
				}
			})
		}
		v.contextBreakdown(e)
	}, ui.Placement{Side: ui.SideTop, Align: s.End, Offset: 6})
}

func (v *screen) contextBreakdown(e *entry) {
	colors := []s.Color{s.Hex("#6366F1"), s.Hex("#10B981"), s.Hex("#F59E0B"), s.Hex("#8B5CF6"), s.Hex("#EC4899")}
	labels := []string{"modelsContextSystemPrompt", "modelsContextTools", "modelsContextMessages", "modelsContextMcp", "modelsContextSkills"}
	var values []int64
	if b := e.ContextBreakdown; b != nil && b.TotalTokens > 0 && max(b.SystemPromptTokens, b.ToolsTokens, b.MessagesTokens, b.McpTokens, b.SkillsTokens) > 0 {
		values = []int64{b.SystemPromptTokens, b.ToolsTokens, b.MessagesTokens, b.McpTokens, b.SkillsTokens}
	}
	ui.Row().Style(s.Width(s.Fill), s.Height(10), s.Align(s.Stretch), s.Background(variant), s.Radius(5), s.Overflow(s.Clip), s.Gap(1.5), s.Padding(1)).Hidden(len(values) == 0 && e.limit <= 0).Children(func() {
		if len(values) == 0 {
			ui.Box().Style(s.Width(s.Percent(max(1, 100*min(e.ratio(), 1)))), s.Background(s.Palette.Accent), s.Radius(4))
			return
		}
		for i, value := range values {
			if value > 0 {
				ui.Box().Style(s.Width(s.Percent(max(.5, float32(value)*100/float32(max(e.ContextTokens, e.limit))))), s.Background(colors[i]), s.NoShrink(true))
			}
		}
	})
	if len(values) == 0 {
		kit.Muted(v.T("modelsContextNoBreakdown"))
		return
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.PaddingTop(12), s.BorderWidth(1, 0, 0), s.BorderColor(s.Palette.Border.Alpha(.6))).Children(func() {
		ui.Row().Style(line, s.FontSize(10.5), s.TextColor(s.Palette.TextMuted)).Children(func() {
			ui.Text(v.T("modelsContextCategory")).Style(grow, s.SingleLine(true))
			ui.Text(v.T("modelsTokenUnit")).Style(mono)
			ui.Text(v.T("usageWbLedgerColShare")).Style(mono, s.MinWidth(44), s.TextAlign(s.End))
		})
		for i, value := range values {
			share := "—"
			if e.limit > 0 {
				share = fmt.Sprintf("%.1f%%", 100*float64(value)/float64(e.limit))
			}
			ui.Row().Style(line, s.Gap(10), s.PaddingY(4), s.Radius(8), s.Hover(s.Background(s.Palette.Border.Alpha(.12))), feedback).Tooltip(v.T("modelsTokenCount", "tokens", strconv.FormatInt(value, 10))).Children(func() {
				ui.Box().Style(s.Width(10), s.Height(10), s.Radius(5), s.Background(colors[i]))
				ui.Text(v.T(labels[i])).Style(grow, s.FontSize(12.5), s.TextColor(secondary), s.SingleLine(true))
				ui.Text(compactCount(value)).Style(mono, s.FontSize(11.5), s.TextColor(s.Palette.TextMuted))
				ui.Text(share).Style(mono, s.MinWidth(44), s.FontSize(12.5), s.TextAlign(s.End), s.FontWeight(s.Semibold))
			})
		}
	})
}
