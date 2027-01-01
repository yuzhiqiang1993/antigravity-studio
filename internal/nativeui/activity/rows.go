package activity

import (
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

var (
	badge        = s.Of(s.Align(s.Center), s.Gap(4), s.Radius(5), s.FontWeight(s.Semibold), s.FontSize(11.5), s.Height(22), s.PaddingX(6), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.82)), s.Background(surfaceVariant(.78)), s.TextColor(secondary))
	warningBadge = s.Of(s.TextColor(warning), s.Background(s.LightDark(s.Hex("#fbf2de"), s.Hex("#331c08"))), s.BorderColor(warning.Alpha(.30)))
	metricStyle  = s.Of(mono, s.FontSize(13), s.SingleLine(true), s.TextAlign(s.End), s.FontWeight(s.Semibold))
)

func compactDuration(value string) string { return strings.ReplaceAll(value, " ", "") }
func cancelled(l *model.ActivityLog) bool { return kit.LogCancelled(l) }
func statusColor(l *model.ActivityLog) s.Color {
	return kit.LogStatusColor(pending(l), failed(l), cancelled(l), text(l.CompressionState))
}

func (a *screen) logRow(row listRow, width float32) ui.Element {
	r := row.record
	l, t := r.ActivityLog, row.layout
	selected := func() bool { sel := a.selected.Get(); return sel != nil && sel.ID == l.ID }
	label := strings.Join([]string{a.T("activityDetailTitle"), stamp(r.Timestamp, true), a.Mask(clean(r.name())), a.status(l)}, "  ")
	el := ui.ButtonBase().Label(label).OnClick(func() { a.selected.Set(l) }).
		Style(kit.LogRowButtonStyle(pending(l), failed(l), cancelled(l), !row.first, selected))
	if t.Cluster && !(row.first && row.last) {
		el.Draw(func(p *ui.Painter, b ui.Rect) { kit.LogTimelineLine(p, b, row.first, row.last) })
	}
	var elapsed ui.Reader[int64]
	if pending(l) && l.Timestamp > 0 {
		elapsed = a.pendingDuration(el, l.Timestamp)
	}
	// 悬浮提示可能晚于虚拟行卸载。给它保留最后的快照，只在行存活时补全会话标题。
	build := func(title string) kit.LogRowData {
		d := a.logRowData(row, width, title)
		d.Elapsed = elapsed
		return d
	}
	data := ui.NewSignalFunc(build(r.entry.Title), nil)
	if id := r.root(); r.entry.Title == "" && id != "" && !a.Private {
		ui.Watch(func() string { return a.metadata.Get()[id].title }, func(title, prev string) {
			if title != prev {
				data.Set(build(title))
			}
		})
	}
	kit.BindLogRow(el, a.Page, data, func() kit.LogTableLayout { return t })
	return el
}

// 一个页面只运行一个耗时时钟。虚拟列表预加载的行尚未进入视口，不应唤醒窗口。
func (a *screen) runPendingClock() {
	ctx := ui.Current()
	hidden := ctx.WindowHidden()
	a.pendingRows = ui.NewSignal(0)
	a.pendingNow = ui.NewSignal(ctx.Now().UnixMilli())
	ui.Watch(func() time.Duration {
		if hidden.Get() || a.pendingRows.Get() == 0 {
			return 0
		}
		if ctx.Preferences().ReduceMotion {
			return time.Second
		}
		return time.Second / 30
	}, func(step, _ time.Duration) {
		if step == 0 {
			return
		}
		var tick, cancel func()
		tick = func() {
			a.pendingNow.Set(ctx.Now().UnixMilli())
			cancel = ctx.After(step, tick)
		}
		tick()
		ui.OnCleanup(func() { cancel() })
	})
}

func (a *screen) pendingDuration(el ui.Element, started int64) ui.Reader[int64] {
	ctx := ui.Current()
	visible := el.InView(ui.InViewOptions{})
	ui.Watch(visible.Get, func(on, _ bool) {
		if !on {
			return
		}
		a.pendingRows.Set(a.pendingRows.Peek() + 1)
		ui.OnCleanup(func() { a.pendingRows.Set(a.pendingRows.Peek() - 1) })
	})
	return ui.NewMemo(func() int64 {
		if !visible.Get() {
			return ctx.Now().UnixMilli() - started
		}
		return a.pendingNow.Get() - started
	})
}
