package overview

import (
	"cmp"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type listView struct {
	mode  string
	group bool
}

// 保留已挂载的组与行。只给顶部新到的小批量记录做错峰动效，补全速率不应造成整组闪烁。
func (d *dashboard) history(groups *ui.Memo[[]cluster], v listView, size ui.Reader[ui.Size]) {
	body := ui.Column().Style(s.Width(s.Fill), s.When(v.group, s.Padding(10, 16), s.Gap(10)), s.Enter(s.Opacity(.78)), transition(160, power2))
	fade := ui.NewAnimated(1, ui.Animation{Duration: 180 * time.Millisecond, Ease: power2})
	body.Style(ui.LiveOpacity(fade))
	var enter []string
	initialized := false
	ui.WatchFunc(func() []string {
		var ids []string
		for _, g := range groups.Get() {
			for _, row := range g.rows {
				ids = append(ids, row.id)
			}
		}
		return ids
	}, func(ids, old []string) {
		enter = nil
		if !initialized {
			initialized = true
			return
		}
		if len(old) == 0 {
			if len(ids) > 0 {
				fade.Jump(.68)
				fade.Set(1)
			}
			return
		}
		for i, id := range ids {
			if !slices.Contains(old, id) {
				if i >= 4 {
					enter = nil
					return
				}
				enter = append(enter, id)
			}
		}
	}, slices.Equal)
	motion := func(id string) s.Attr {
		i := slices.Index(enter, id)
		if i < 0 {
			return s.Attr{}
		}
		return s.Of(ui.LiveOpacity(enterValue(.2, 1, 180, i*20)), ui.LivePose(ui.AnimatedPose{Y: enterValue(-4, 0, 180, i*20)}))
	}
	body.Children(func() {
		ui.Show(func() bool { return len(groups.Get()) == 0 && !d.logsFailed.Get() }, func() {
			key := "dispatchTableEmpty"
			if v.mode == "errors" {
				key = "dispatchTableNoErrors"
			}
			ui.Text(d.T(key)).Style(s.Padding(24, 12), s.TextAlign(s.Center), s.TextColor(s.Palette.TextMuted), s.FontSize(12))
		})
		if !v.group {
			rows := ui.NewMemoFunc(func() []record {
				if list := groups.Get(); len(list) > 0 {
					return list[0].rows
				}
				return nil
			}, slices.Equal)
			ui.Show(func() bool { return len(rows.Get()) > 0 }, func() {
				ui.Column().Style(kit.LogFrame(true, true)).Children(func() { d.historyRows(rows, v, size, motion) })
			})
			return
		}
		ui.ForStore(groups, func(g cluster) string { return g.key }, func(g *ui.Store[cluster]) {
			d.historyGroup(g, v, size, motion)
		})
	})
}

func (d *dashboard) historyGroup(g *ui.Store[cluster], v listView, size ui.Reader[ui.Size], motion func(string) s.Attr) {
	fold, more := ui.NewSignal(false), ui.NewSignal(false)
	rows := ui.NewMemoFunc(func() []record { return g.Get().rows }, slices.Equal)
	countRows := ui.NewMemo(func() int { return len(rows.Get()) })
	pending := func() bool { return slices.ContainsFunc(rows.Get(), func(r record) bool { return r.live }) }
	ui.Column().Style(kit.LogFrame(true, true), s.When(pending, s.BorderColor(s.Palette.Accent.Alpha(.40))), transition(150, fastOutSlowIn)).Children(func() {
		d.groupHeading(rows, countRows, fold)
		ui.Show(func() bool { return !fold.Get() || countRows.Get() <= 1 }, func() {
			const limit = kit.LogGroupLimit
			mustExpand := func() bool {
				return len(rows.Get()) > limit && slices.ContainsFunc(rows.Get()[limit:], func(r record) bool { return r.live })
			}
			visible := ui.NewMemoFunc(func() []record {
				all := rows.Get()
				if len(all) > limit && !more.Get() && !mustExpand() {
					return all[:limit]
				}
				return all
			}, slices.Equal)
			d.historyRows(visible, v, size, motion)
			ui.Show(func() bool { return countRows.Get() > limit && !mustExpand() }, func() {
				kit.LogExpandButton(d.Page, more.Get, func() int { return countRows.Get() - limit }, limit, func() { more.Set(!more.Peek()) })
			})
		})
	})
}

func (d *dashboard) groupHeading(rows *ui.Memo[[]record], total *ui.Memo[int], fold *ui.Signal[bool]) {
	type heading struct {
		host, client, title, session string
		sub                          bool
		count                        int
	}
	id := ui.NewMemo(func() heading {
		items := rows.Get()
		r := items[0]
		for _, one := range items {
			if !one.subagent && !model.IsComposerAuxiliaryAction(one.kind) {
				r = one
				if !one.live {
					break
				}
			}
		}
		if r.title == "" {
			for _, one := range items {
				if one.title != "" {
					r.title = one.title
					break
				}
			}
		}
		session, _, _ := strings.Cut(cmp.Or(r.parent, r.session), "::")
		return heading{r.host, kit.LogHost(d.Page, cmp.Or(r.host, r.source)), kit.LogSessionName(d.Page, r.title), session, r.subagent, total.Get()}
	})
	ui.DynamicOn(id.Get, func(h heading) {
		kit.LogGroupHeader(d.Page, kit.LogGroupHeaderSpec{
			HostKey: h.host, HostName: h.client, Title: h.title, SessionID: h.session, Count: h.count, Subagent: h.sub,
			Closed:   func() bool { return h.count > 1 && fold.Get() },
			OnToggle: func() { fold.Set(!fold.Peek()) },
		})
	})
}

func (d *dashboard) historyRows(rows *ui.Memo[[]record], v listView, size ui.Reader[ui.Size], motion func(string) s.Attr) {
	layout := ui.NewMemo(func() kit.LogTableLayout {
		list := rows.Get()
		metrics := make([]kit.LogRowMetrics, len(list))
		for i, r := range list {
			e := d.logEntry(r)
			metrics[i] = e.LayoutMetrics(d.Page)
		}
		w := int(size.Get().Width) - 2
		if v.group {
			w -= 34
		}
		return kit.ComputeLogTableLayout(metrics, v.group, false, w)
	})
	ui.Show(func() bool { return len(rows.Get()) > 0 && layout.Get().Grid }, func() {
		ui.DynamicOn(layout.Get, func(l kit.LogTableLayout) { kit.LogTableHeader(d.Page, l) })
	})
	firstID := ui.NewMemo(func() string {
		if list := rows.Get(); len(list) > 0 {
			return list[0].id
		}
		return ""
	})
	ui.ForStore(rows, func(r record) string { return r.id }, func(item *ui.Store[record]) {
		// 在途计时和 Token 更新只刷新指标。保留账号、动作、徽章和悬停锚点。
		entry := ui.NewMemo(func() kit.LogEntry {
			e := d.logEntry(item.Get())
			e.Metrics = kit.LogMetrics{}
			return e
		})
		metrics := ui.NewMemo(func() kit.LogMetrics {
			r := item.Get()
			m := d.logMetrics(r)
			if r.live {
				m.Duration = r.liveDuration(d.clock.Get())
			}
			return m
		})
		id := item.Peek().id
		button := ui.ButtonBase().Label(func() string {
			e := entry.Get()
			return d.T("activityDetailTitle") + "  " + kit.LogClock(e.At, false) + "  " + e.Action
		}).Style(s.Dynamic(func() s.Attr {
			e := entry.Get()
			return kit.LogRowButtonStyle(e.Pending, e.Failed, e.Cancelled, firstID.Get() != id, nil)
		}), motion(id))
		button.OnClick(func() { r := item.Peek(); d.inspect.Set(&r) })
		data := ui.NewMemoFunc(func() kit.LogRowData {
			e, l := entry.Get(), layout.Get()
			w := size.Peek().Width - 2
			if v.group {
				w -= 34
			}
			return e.Row(d.Page, l, w, d.accountTiers, metrics)
		}, nil)
		kit.BindLogRow(button, d.Page, data, layout.Get)
		if v.group {
			button.Draw(func(p *ui.Painter, b ui.Rect) {
				list := rows.Peek()
				r := item.Peek()
				if len(list) < 2 {
					return
				}
				kit.LogTimelineLine(p, b, list[0].id == r.id, list[len(list)-1].id == r.id)
			})
		}
	})
}
