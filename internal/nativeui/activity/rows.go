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
	infoBadge    = s.Of(s.TextColor(info), s.Background(s.LightDark(s.Hex("#ebf5fb"), s.Hex("#112e42"))), s.BorderColor(info.Alpha(.28)))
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
	data := ui.NewMemoFunc(func() kit.LogRowData { return a.logRowData(row, width) }, nil)
	kit.BindLogRow(el, a.Page, data, func() kit.LogTableLayout { return t })
	return el
}

// 只在可见且未完成的行内运行，回收、隐藏窗口或请求结束时一同停钟。
func (a *screen) pendingTime(r *record) {
	if r.Timestamp <= 0 {
		ui.Text(missing).Style(metricStyle)
		return
	}
	elapsed := func() string {
		ms := time.Now().UnixMilli() - r.Timestamp
		if ms < 0 {
			ms = 0
		}
		return compactDuration(duration(float64(ms)))
	}
	label := ui.NewSignal(elapsed())
	window := ui.Current()
	hidden := window.WindowHidden()
	ui.Effect(func() {
		if hidden.Get() {
			return
		}
		step := 40 * time.Millisecond
		if window.Preferences().ReduceMotion {
			step = time.Second
		}
		var stop, tick func()
		tick = func() { stop = window.After(step, func() { label.Set(elapsed()); tick() }) }
		tick()
		ui.OnCleanup(func() { stop() })
	})
	ui.Text(label).Style(metricStyle, s.TextColor(s.Palette.Accent)).Tooltip(a.T("activityPending"))
}
