// Package sessions 提供原生会话管理视图。
package sessions

import (
	"cmp"
	"maps"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const (
	editKey     = "sessions.edit"
	intervalKey = "sessions.interval"
)

var (
	line    = s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(8))
	muted   = s.Of(s.FontSize(13), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
	grow    = s.Of(s.Grow(1), s.MinWidth(0))
	divider = s.Of(s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border))
	flat    = s.Of(s.FontSize(13), s.Padding(3, 8), s.BorderWidth(0), s.Background(s.Palette.Surface), s.Hover(s.Background(s.Palette.SurfaceHover)))
)

type screen struct {
	*kit.Page
	data                   *ui.Signal[*catalog]
	shown                  *ui.Memo[*results]
	grouped                *ui.Memo[[]*group]
	workspace              ui.Signal[string]
	query, order           *ui.Signal[string]
	source, layout         ui.Signal[int]
	rule                   ui.Signal[cleanupRule]
	selected, collapsed    *ui.Set[string]
	batch, loading, failed ui.Signal[bool]
	editStatus             ui.Signal[string]
	interval               *ui.Signal[int]
	finished               ui.Signal[time.Time]
	live                   *ui.Signal[map[string]string]
	action                 ui.Signal[*dialog]
	trees                  ui.Signal[map[string]*treeState]
	area                   ui.Reader[ui.Size]
	revealed               bool
	deleting               ui.Signal[map[string]bool]
	progress               ui.Signal[model.SessionDeleteProgress]
	deleteTitle            string
	deletedCount           int
	lastSource             ui.Signal[string]
	now                    func() time.Time
}

type dialog struct {
	kind  string
	items []*entry
}

func View(p *kit.Page) {
	v := newScreen(p, &catalog{})
	v.mount()
	v.observe()
}

func newScreen(p *kit.Page, c *catalog) *screen {
	v := &screen{Page: p, now: ui.Current().Now, data: ui.NewSignal(c), order: ui.NewSignal(sortKeys[0]), interval: ui.NewSignal(60),
		query: ui.NewSignal(strings.TrimSpace(p.SessionID)), selected: ui.NewSet[string](), collapsed: ui.NewSet[string](), live: ui.NewSignalFunc(map[string]string{}, maps.Equal)}
	v.shown = ui.NewMemo(func() *results {
		f := v.filter()
		var active map[string]string
		if f.rule.active() && f.rule.protect {
			active = v.live.Get()
		}
		return f.apply(v.data.Get(), v.now().UnixMilli(), active)
	})
	v.grouped = ui.NewMemoFunc(func() []*group { return groups(v.shown.Get().items) }, nil)
	return v
}

func (v *screen) mount() {
	v.Header("sessionsTitle", v.badges, v.importButton)
	v.controls()
	v.status()
	ui.Show(&v.batch, v.batchBar, func() {
		ui.Show(func() bool { return v.rule.Get().active() && len(v.shown.Get().items) > 0 && !v.editing() }, v.cleanupBanner)
	})
	body := ui.Column().Style(grow, s.MinHeight(0), s.Width(s.Fill), s.Overflow(s.Clip))
	body.Children(func() {
		v.list(body)
		ui.Show(func() bool { return v.loading.Get() && !v.editing() && len(v.data.Get().items) > 0 }, func() {
			progressTrack(s.Palette.Accent, false)
		})
	})
	ui.DialogFor(&v.action, func(d *dialog, panel ui.Element) {
		panel.Style(s.FontSize(12), s.Gap(16), s.Padding(24), s.Radius(24), s.Background(high), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			s.Shadow(s.BoxShadow{Y: 25, Blur: 50, Spread: -12, Color: s.RGBA(0, 0, 0, .28)}),
			s.When(func() bool { return !ui.Current().Preferences().ReduceMotion }, s.Enter(s.Scale(.96), s.Opacity(0)), ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.CubicBezier(0, 0, .2, 1)}, Pose: true, Opacity: true})))
		switch d.kind {
		case "cleanup":
			v.cleanupDialog(panel)
		case "rename":
			v.renameDialog(panel, d)
		case "move":
			v.moveDialog(panel, d)
		case "handoff":
			v.handoffDialog(panel, d)
		case "import":
			v.importDialog(panel, d)
		case "messages":
			v.messageDialog(panel, d)
		}
	})
}

func (v *screen) observe() {
	win := ui.Current()
	hidden := win.WindowHidden()
	v.On("desktop_refresh config_updated", v.loadInterval)
	v.OnSessions(v.trackLive)
	v.OnSessionDelete(v.trackDelete)
	v.On("desktop_refresh", func() {
		if !hidden.Peek() && !v.editing() && !v.loading.Peek() {
			v.reload()
		}
	})
	v.loadInterval()
	v.loadImportSource()
	// 隐藏时暂停扫描。写锁释放和窗口恢复都需要重读，即使删除只完成了部分写入。
	ui.Watch(func() bool { return !hidden.Get() && !v.Busy(editKey) }, func(ready, _ bool) {
		if ready {
			v.refreshAfterWrite()
		} else if hidden.Peek() {
			v.live.Set(nil)
		}
	})
	ui.Effect(func() {
		seconds := v.interval.Get()
		if seconds <= 0 || hidden.Get() || v.loading.Get() || v.editing() || v.action.Get() != nil {
			return
		}
		end := v.finished.Get()
		if end.IsZero() {
			return
		}
		ui.OnCleanup(win.After(max(0, end.Add(time.Duration(seconds)*time.Second).Sub(v.now())), v.reload))
	})
}

func (v *screen) trackLive(nodes []model.ActiveSessionNodeState) {
	labels := make(map[string]string)
	for _, n := range nodes {
		id, _, _ := strings.Cut(n.SessionID, "::")
		if n.IsRetiring || id == "" {
			continue
		}
		switch n.FlowPhase {
		case model.PhaseCompleted, model.PhaseFinished, model.PhaseFailed, model.PhaseCancelled, model.PhaseInterrupted:
			continue
		}
		label := v.T("sessionsRunning")
		if !v.Private {
			label = cmp.Or(safeText(n.ActionLabel), label)
		}
		labels[id] = label
		if n.IsSubagent && n.ParentSessionID != "" && labels[n.ParentSessionID] == "" {
			labels[n.ParentSessionID] = v.T("sessionsRunning")
		}
	}
	v.live.Set(labels)
}

func (v *screen) loadInterval() {
	svc := v.Svc
	var seconds int
	v.Load("sessions.config", func() error { seconds = svc.GetConfig().SessionAutoRefreshSeconds; return nil }, func(err error) {
		if err != nil {
			v.Error(err)
			return
		}
		v.interval.Set(seconds)
	})
}

func (v *screen) reload() {
	svc := v.Svc
	v.loading.Set(true)
	var result *catalog
	v.Load("sessions.list", func() error {
		data, err := svc.GetSessionsWithStatus(model.SessionFilter{SortOrder: model.SessionSortOrderRecent})
		if err == nil {
			result = indexCatalog(data)
			seen := make(map[string]bool)
			var models []string
			for _, row := range result.items {
				if id := row.LastModelID; id != "" && !seen[id] {
					seen[id] = true
					models = append(models, id)
				}
			}
			profiles := svc.ResolveModelContextProfiles(models)
			for _, row := range result.items {
				if profile := profiles[row.LastModelID]; profile.WorkingLimit > 0 {
					row.limit, row.physical, row.limitKind = profile.WorkingLimit, profile.PhysicalLimit, profile.LimitKind
				}
			}
		}
		return err
	}, func(err error) { v.finishReload(result, err) })
}

func (v *screen) finishReload(result *catalog, err error) {
	v.loading.Set(false)
	v.finished.Set(v.now())
	v.failed.Set(err != nil)
	if p := v.progress.Peek(); p.Phase == model.SessionDeletePhaseDone {
		v.deleting.Set(nil)
		v.progress.Set(model.SessionDeleteProgress{})
		v.deleteTitle = ""
		if v.deletedCount > 0 {
			if p.Batch {
				v.selected.Clear()
				v.batch.Set(false)
			}
			v.Toast(v.count("sessionsDeleteSuccess", v.deletedCount))
			v.deletedCount = 0
		}
	}
	if err != nil {
		return
	}
	markUpdates(v.data.Peek(), result, v.now())
	v.data.Set(result)
	v.refreshTrees(result.items)
}

func (v *screen) filter() filter {
	return filter{query: v.query.Get(), workspace: v.workspace.Get(), source: v.source.Get(), order: v.order.Get(), rule: v.rule.Get()}
}

func (v *screen) count(key string, n int) string    { return v.T(key, "count", strconv.Itoa(n)) }
func (v *screen) close()                            { v.action.Set(nil) }
func (v *screen) open(kind string, items ...*entry) { v.action.Set(&dialog{kind: kind, items: items}) }
func (v *screen) dialogHeading(panel ui.Element, key string, width float32, subtitle string) {
	title := v.T(key)
	panel.Label(title).Style(s.Width(width), s.MaxWidth(s.Percent(92)), s.MaxHeight(s.Percent(92)))
	ui.Row().Style(line, s.NoShrink(true), s.Gap(12)).Children(func() {
		ui.Box().Style(s.Width(36), s.Height(36), s.Align(s.Center), s.Justify(s.Center), s.Radius(8), s.Background(s.Palette.Accent.Alpha(.1)), s.BorderColor(s.Palette.Accent.Alpha(.20)), s.BorderWidth(1), s.TextColor(kit.TitleColor)).Children(func() {
			switch key {
			case "sessionsRenameDialogTitle":
				kit.Icon("pencil", 20)
			case "sessionsImportWorkspaceTitle":
				kit.Icon("folder-plus", 20)
			case "sessionsCleanupRuleDialogTitle":
				kit.Icon("funnel", 20)
			case "sessionsBatchMove", "sessionsMoveWorkspace":
				kit.Icon("folder-input", 20)
			case "sessionsHandoffTitleToApp":
				kit.Icon("monitor-up", 19)
			case "sessionsHandoffTitleToCLI":
				kit.Icon("terminal", 19)
			default:
				kit.Icon("message-circle", 20)
			}
		})
		ui.Column().Style(grow, s.Gap(2)).Children(func() {
			ui.Text(title).Style(s.FontWeight(s.Bold), s.FontSize(16), s.SingleLine(true)).Tooltip(title)
			if subtitle != "" {
				ui.Text(subtitle).Style(s.FontSize(12), s.TextColor(tertiary), s.MaxLines(3)).Tooltip(subtitle)
			}
		})
		if key != "modelsContextMessages" {
			kit.IconButton("x", v.T("commonClose"), v.close).Disabled(v.editing)
		}
	})
}

var dialogButton = s.Of(s.Radius(8), s.Height(36), s.PaddingX(16), s.FontSize(12), s.FontWeight(s.Semibold), s.Pressed(s.Scale(.98)), feedback)

func (v *screen) hasCollapsed() bool {
	for _, g := range v.grouped.Get() {
		if v.collapsed.Has(g.key) {
			return true
		}
	}
	return false
}

func (v *screen) reset() {
	v.query.Set("")
	v.workspace.Set("")
	v.source.Set(0)
	v.rule.Set(cleanupRule{})
}
