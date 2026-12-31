package activity

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
)

type traceEvent struct {
	at                           int64
	title, note, status, elapsed string
	phases                       string
	color                        s.Color
}

func traceTime(ms int64) string {
	if ms == 0 {
		return "0 ms"
	}
	return duration(float64(ms))
}

func (a *screen) traceTarget(r *record, step traceStep) string {
	if step.Slot == 0 {
		return a.target(r.ActivityLog)
	}
	if !a.Private {
		if email := a.traceEmails.Get()[step.accountID]; email != "" {
			return a.email(email)
		}
		if step.accountID == text(r.RoutedAccountID) && text(r.RoutedAccountEmail) != "" {
			return a.email(*r.RoutedAccountEmail)
		}
	}
	return a.T("activityTraceAccount", "n", strconv.Itoa(step.Slot))
}

func (a *screen) attemptEvent(r *record, step traceStep, n, prev int) traceEvent {
	title := a.T("activityTraceAttempt", "n", strconv.Itoa(n))
	if step.Project {
		title = a.T("activityTraceProject")
	}
	target := a.traceTarget(r, step)
	note := []string{}
	if step.Slot > 0 && prev > 0 && !step.Project {
		key := "activityTraceSame"
		if prev != step.Slot {
			key = "activityTraceSwitched"
		}
		note = append(note, a.T(key))
	}
	if key := retryKeys[step.Retry]; key != "" {
		note = append(note, a.T(key))
	}
	if key := traceFailureKeys[step.Failure]; key != "" {
		note = append(note, a.T(key))
	}
	if key := kit.LogReasonKey(step.Decision, ""); key != "" && prev == 0 {
		note = append(note, a.T(key, "target", target))
	} else if target != "" && target != missing {
		title += " · " + target
	}
	e := traceEvent{at: step.StartMs, title: title, note: strings.Join(note, " · "), elapsed: traceTime(step.WaitMs), color: s.Palette.Accent}
	if !step.Project {
		e.phases = a.networkTimes(step.Network)
	}
	if step.Status > 0 {
		e.status = "HTTP " + strconv.Itoa(step.Status)
	}
	if step.Failure != "" || step.Project || step.Status >= 400 || step.Status == 0 {
		e.color = warning
	}
	return e
}

func (a *screen) traceView(r *record, t *requestTimeline) {
	ui.Text(a.T("activityTraceNote")).Style(detailNote)
	prep, delivery, hint := a.traceSummary(r, t)
	if hint != "" {
		ui.Text(hint).Style(s.FontSize(12), s.TextColor(s.Palette.Accent), s.FontWeight(s.Semibold))
	}
	ui.Dynamic(func() {
		events := []traceEvent{{title: a.T("activityTraceReceived"), note: prep, color: s.Palette.TextMuted}}
		if t.SelectionMs != nil {
			events = append(events, traceEvent{at: t.SelectionAtMs, title: a.T("trayMenuSchedulingTitle"), elapsed: traceTime(*t.SelectionMs), color: info})
		}
		n, prev := 0, 0
		for _, step := range t.Attempts {
			if !step.Project {
				n++
			}
			events = append(events, a.attemptEvent(r, step, n, prev))
			prev = step.Slot
		}
		if first := value(r.FirstTokenMs); first > 0 {
			events = append(events, traceEvent{at: first, title: a.T("activityMetricFirstToken"), color: s.Palette.Accent})
		}
		last := a.T("topologyTickerSucceeded")
		if failed(r.ActivityLog) {
			last = a.T("activityFilterFailedStatus")
		}
		if cancelled(r.ActivityLog) {
			last = a.T("activityRequestCancelled")
		}
		events = append(events, traceEvent{at: r.DurationMs, title: last, note: delivery, status: a.status(r.ActivityLog), elapsed: traceTime(r.DurationMs), color: statusColor(r.ActivityLog)})
		slices.SortStableFunc(events, func(x, y traceEvent) int { return cmp.Compare(x.at, y.at) })
		ui.Column().Style(s.Width(s.Fill)).Children(func() {
			for i, e := range events {
				traceRow(e, i == 0, i == len(events)-1)
			}
		})
	})
	if t.Omitted > 0 {
		kit.Muted(a.T("activityTraceOmitted", "n", strconv.Itoa(t.Omitted)))
	}
}

func traceRow(e traceEvent, first, last bool) {
	row := ui.Row().Style(s.Width(s.Fill), s.Gap(9), s.MinHeight(34), s.Padding(7, 0, 7, 4), s.Align(s.Start), s.FontSize(12))
	row.Draw(func(p *ui.Painter, b ui.Rect) {
		y := b.Y + 15
		if !first {
			p.Line(b.X+8, b.Y, b.X+8, y, 1, s.Palette.Border)
		}
		if !last {
			p.Line(b.X+8, y, b.X+8, b.Y+b.H, 1, s.Palette.Border)
		}
	})
	row.Children(func() {
		ui.Box().Style(s.Width(8), s.Height(8), s.MarginTop(4), s.Radius(4), s.NoShrink(true), s.Background(e.color))
		ui.Text("+"+traceTime(e.at)).Style(mono, s.FontSize(11), s.Width(75), s.TextColor(secondary), s.NoShrink(true))
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
			ui.Text(e.title).Style(s.FontWeight(s.Semibold), s.BreakAll(true)).Selectable()
			if e.note != "" {
				ui.Text(e.note).Style(detailNote).Selectable()
			}
			if e.phases != "" {
				ui.Text(e.phases).Style(detailNote).Selectable()
			}
		})
		if e.status != "" {
			ui.Text(e.status).Style(mono, s.FontSize(11), s.NoShrink(true), s.TextColor(e.color))
		}
		if e.elapsed != "" {
			ui.Text(e.elapsed).Style(metricStyle, s.Width(77), s.FontSize(11), s.NoShrink(true))
		}
	})
}
