package accounts

import (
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

// 只有真实满额和耗尽才显示端点，四舍五入不影响阈值或评分。
func quotaPercent(left float64) string {
	if left == 1 || left == 0 {
		return fmt.Sprintf("%.0f%%", 100*left)
	}
	if !(left > 0 && left < 1) {
		return "—"
	}
	return fmt.Sprintf("%.2f%%", min(99.99, max(.01, math.Round(left*10000)/100)))
}

func (v *page) liveWindow(key activityKey, q *model.ModelQuotaInfo) *model.QuotaWindowLiveSnapshot {
	if q == nil || q.ResetUnix() <= v.clock.Peek() {
		return nil
	}
	sample := v.live.Get()[key]
	live := sample.CurrentFiveHour
	if q.Window == model.QuotaWindowWeekly {
		live = sample.CurrentWeekly
	}
	if live == nil || live.ResetAtEpochSec == nil || *live.ResetAtEpochSec != q.ResetUnix() || live.BucketID != "" && q.ID != "" && live.BucketID != q.ID {
		return nil
	}
	return live
}

type usageNumbers struct {
	requests, tokens, cost string
}

func (v *page) usageNumbers(live *model.QuotaWindowLiveSnapshot) usageNumbers {
	out := usageNumbers{"—", "—", "—"}
	if live == nil {
		return out
	}
	if live.ObservedRequests > 0 {
		out.requests = strconv.Itoa(live.ObservedRequests)
	}
	if live.ObservedTokens > 0 {
		out.tokens = kit.FormatCompactTokens(v.Lang, live.ObservedTokens)
	}
	if cost := live.ObservedCostUSD; cost > 0 && !math.IsInf(cost, 0) {
		switch {
		case live.PricingIncomplete:
			if cost >= .01 {
				out.cost = fmt.Sprintf("≥$%.2f", math.Floor(cost*100)/100)
			}
		case cost < .01:
			out.cost = "<$0.01"
		default:
			out.cost = fmt.Sprintf("≈$%.2f", cost)
		}
	}
	return out
}

func (v *page) windowValue(key activityKey, q *model.ModelQuotaInfo) string {
	live := v.liveWindow(key, q)
	if live == nil || live.ObservedTokens <= 0 && live.ObservedRequests <= 0 {
		return ""
	}
	n := v.usageNumbers(live)
	parts := []string{n.tokens + " " + v.T("usageWbLedgerColTokens")}
	if live.ObservedRequests > 0 {
		parts = append([]string{v.T("accountsLocalRequestCount", "count", n.requests)}, parts...)
	}
	text := v.T("accountsQuotaLiveObserved", "tokens", strings.Join(parts, " · "), "cost", n.cost)
	if projected := live.ProjectedFullCostUSD; projected != nil && *projected > 0 {
		text += v.T("accountsQuotaLiveProjectedSuffix", "cost", fmt.Sprintf("$%.2f", *projected))
	}
	return text
}

func quotaColor(fraction float64) s.Color {
	if fraction >= .7 {
		return good
	}
	if fraction >= .3 {
		return warn
	}
	return bad
}

// 快照替换会重建发生变化的行。只保留上一帧窗口余量，切换模型、滚动和首次展示均不从零重播。
type gaugeKey struct {
	id        string
	tab, slot int
}
type gaugeChange struct {
	from, to float32
	start    time.Time
}

func (v *page) followQuotas() {
	c := ui.Current()
	ui.Watch(v.data.Get, func(d, prev *snapshot) {
		if prev == nil || d == nil {
			v.changes = nil
			return
		}
		old := make(map[string]*entry, len(prev.accounts))
		for _, e := range prev.accounts {
			old[e.ID] = e
		}
		now := c.Now()
		next := make(map[gaugeKey]gaugeChange)
		for _, e := range d.accounts {
			before := old[e.ID]
			if before == nil {
				continue
			}
			for tab, w := range e.windows {
				for slot, q := range []*model.ModelQuotaInfo{w.five, w.week} {
					prior := []*model.ModelQuotaInfo{before.windows[tab].five, before.windows[tab].week}[slot]
					if q == nil || prior == nil {
						continue
					}
					key := gaugeKey{e.ID, tab, slot}
					from, to := float32(prior.DisplayRemaining()), float32(q.DisplayRemaining())
					change, ongoing := v.changes[key]
					if from == to {
						if ongoing && now.Sub(change.start) < 400*time.Millisecond {
							next[key] = change
						}
						continue
					}
					if ongoing {
						from = change.value(now, false)
					}
					next[key] = gaugeChange{from, to, now}
				}
			}
		}
		v.changes = next
	})
}

var barEase = ui.CubicBezier(.4, 0, .2, 1)

func (c gaugeChange) value(now time.Time, bar bool) float32 {
	duration, ease := 400*time.Millisecond, powerOut
	if bar {
		duration, ease = 300*time.Millisecond, barEase
	}
	t := float32(now.Sub(c.start)) / float32(duration)
	if t >= 1 {
		return c.to
	}
	return c.from + (c.to-c.from)*ease(max(0, t))
}

func (v *page) quotaMatrix(e *entry, tab int, pref preferences) {
	w := e.windows[tab]
	key := activityKey{e.ID, []string{gemini, claude}[tab]}
	for i, q := range []*model.ModelQuotaInfo{w.five, w.week} {
		title := []string{"accountsQuotaFiveHour", "accountsQuotaWeekly"}[i]
		if pref.bars {
			title += "Short"
		}
		var blocker *model.ModelQuotaInfo
		if i == 0 && w.week != nil && w.week.DisplayRemaining() == 0 {
			blocker = w.week
		}
		label := v.T(title)
		value, color := "--", s.Palette.TextMuted
		if q != nil {
			value = quotaPercent(q.DisplayRemaining())
			if blocker == nil {
				color = quotaColor(q.DisplayRemaining())
			}
		}
		reset := v.resetLabel(q, blocker)
		pace := v.windowPace(e, key, q)
		tip := func() string {
			if q == nil {
				return v.T("accountsNoQuotaData")
			}
			text := reset(true)
			if p := pace.Get(); p.valid {
				text += "\n" + v.paceText(p)
			}
			if observed := v.windowValue(key, q); observed != "" {
				text += "\n" + observed
			}
			return text
		}
		sub := func() string {
			if q == nil {
				if w.week == nil && w.five == nil && (v.Busy("refresh:"+e.ID) || v.refreshing.Get()[e.ID].IsRefreshing) {
					return v.T("accountsFetchingQuota")
				}
				return v.T("accountsNoQuotaData")
			}
			return reset(pref.reset == "accountsCardViewResetFull")
		}
		gauge := func() { v.gauge(gaugeKey{e.ID, tab, i}, float32(q.DisplayRemaining()), color, pref, label) }
		show := pref.reset != "accountsCardViewResetHidden"
		if pref.bars {
			ui.Column().Style(s.Gap(2), s.Width(s.Fill), s.Padding(1, 0)).Tooltip(tip).Children(func() {
				ui.Row().Style(line, s.Height(16), s.FontSize(11)).Children(func() {
					ui.Text(label).Style(s.Width(44), s.SingleLine(true), s.TextColor(s.Palette.TextMuted), s.FontWeight(s.Medium))
					gauge()
					ui.Text(value).Style(s.Font("monospace"), s.MinWidth(44), s.TextAlign(s.End), s.TextColor(color), s.FontWeight(s.Bold), s.NoShrink(true))
				})
				if show {
					ui.Text(sub).Style(s.FontSize(11), s.Padding(0, 0, 0, 52), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
				}
			})
			continue
		}
		ui.Row().Style(line, s.Gap(6), s.Height(44), s.When(pref.compact, s.Height(38)), s.When(!show, s.Height(28))).Tooltip(tip).Children(func() {
			ui.Column().Style(stretch, s.Gap(2), s.TextColor(func() s.Color { return kit.Colors().VariantText })).Children(func() {
				ui.Row().Style(s.Gap(4)).Children(func() {
					ui.Text(label).Style(s.FontSize(12), s.FontWeight(s.Medium), s.SingleLine(true))
					if blocker != nil && q != nil {
						ui.Text(v.T("accountsQuotaWeeklyExhaustedBadge")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.BorderColor(s.Palette.Border.Alpha(.5)), s.BorderWidth(1), s.Padding(0, 4), s.Radius(3), s.SingleLine(true))
					}
				})
				if show {
					ui.Text(sub).Style(s.FontSize(11), s.LineHeight(1.25), s.SingleLine(true), s.When(blocker != nil || q == nil, s.TextColor(s.Palette.TextMuted)))
				}
			})
			ui.Text(value).Style(s.Font("monospace"), s.FontSize(15.5), s.MinWidth(64), s.When(pref.compact, s.MinWidth(50), s.FontSize(13.5)), s.FontWeight(s.Bold), s.TextColor(color), s.TextAlign(s.End), s.NoShrink(true))
			gauge()
		})
	}
}

func (v *page) gauge(key gaugeKey, target float32, color s.Color, pref preferences, label string) {
	change, changed := v.changes[key]
	size, stroke := float32(24), float32(4)
	if pref.compact {
		size, stroke = 20, 3.4
	}
	box := ui.Box().Label(label)
	if pref.bars {
		box.Style(stretch, s.Height(6))
	} else {
		box.Style(s.Width(size), s.Height(size), s.NoShrink(true), s.Rotate(-90))
	}
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		fraction, ink := target, color
		if changed && !p.ReduceMotion() {
			now := p.Now()
			if age := now.Sub(change.start); age < 400*time.Millisecond {
				fraction = change.value(now, pref.bars)
				if age < 200*time.Millisecond && !pref.bars && color != s.Palette.TextMuted {
					prev := p.Theme().Resolve(quotaColor(float64(change.from)))
					ink = prev.Mix(p.Theme().Resolve(color), easeOut(max(0, float32(age)/float32(200*time.Millisecond))))
				}
				p.AnimationFrame()
			}
		}
		track := p.Theme().SurfacePressed
		if pref.bars {
			p.Fill(r, track, 3)
			r.W *= fraction
			if r.W > 0 {
				p.Fill(r, ink, 3)
			}
			return
		}
		var ring ui.Path
		ring.Circle(r.X+r.W/2, r.Y+r.H/2, (size-stroke)/2).Cap(ui.RoundCap)
		p.StrokePath(&ring, stroke, track)
		if fraction > 0 {
			p.StrokePath(ring.Trim(0, fraction), stroke, ink)
		}
	})
}

// 按每个额度桶的重置时刻计算剩余整分钟，最后一分钟与已到期必须区分。
func resetMinutes(at, now int64) int64 {
	if at <= now {
		return -1
	}
	return (at - now) / 60
}

// 卡片和悬浮提示共享同一读数。秒钟仍精确驱动到期切换，只有显示变化时才格式化文案。
func (v *page) resetLabel(q, blocker *model.ModelQuotaInfo) func(bool) string {
	at, weekly := q.ResetUnix(), blocker.ResetUnix()
	full := q.DisplayRemaining() == 1
	type countdown struct{ bucket, week int64 }
	left := ui.NewMemo(func() countdown {
		now := v.clock.Get()
		return countdown{resetMinutes(at, now), resetMinutes(weekly, now)}
	})
	return func(showDate bool) string {
		m := left.Get()
		if at <= 0 || m.bucket < 0 && full {
			if m.week >= 0 {
				return v.T("accountsQuotaWaitWeeklyReset", "countdown", kit.FormatCountdown(v.Page, m.week*60))
			}
			if blocker == nil && full {
				return v.T("accountsQuotaFull")
			}
			return v.T("accountsQuotaResetSoon")
		}
		text := v.T("accountsQuotaResetSoon")
		if m.bucket >= 0 {
			text = kit.FormatCountdown(v.Page, m.bucket*60) + v.T("accountsQuotaResetInSuffix")
		}
		if showDate {
			text += " (" + time.Unix(at, 0).Format("01/02 15:04") + ")"
		}
		return text
	}
}
