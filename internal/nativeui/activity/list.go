package activity

import (
	"cmp"
	"maps"
	"reflect"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type groupID struct{ host, root string }
type group struct {
	id                          groupID
	title                       string
	primary, subagent, inflight bool
	items                       []*record
}
type listRow struct {
	key, title                               string
	id                                       groupID
	record                                   *record
	layout                                   kit.LogTableLayout
	count                                    int
	timeline                                 bool
	toggle, header, top, bottom, first, last bool
	subagent, inflight                       bool
}

// 未开启本地保存时，临时事件只留在此视图内，不写盘、不混入历史聚合。
func (a *screen) temporary(log model.ActivityLog) {
	old := a.live.Peek()
	prev := slices.IndexFunc(old, func(l model.ActivityLog) bool { return l.ID == log.ID })
	if prev >= 0 && pending(&log) && !pending(&old[prev]) {
		return
	}
	rows := make([]model.ActivityLog, 0, len(old)+1)
	rows = append(rows, log)
	for i := range old {
		if i != prev {
			rows = append(rows, old[i])
		}
	}
	slices.SortStableFunc(rows, func(x, y model.ActivityLog) int { return cmp.Compare(y.Timestamp, x.Timestamp) })
	a.live.Set(rows[:min(100, len(rows))])
	if a.list != nil && rows[0].ID == log.ID && prev < 0 && a.following() && a.showLive() {
		a.scrollToTop(true)
	}
}

func (a *screen) showLive() bool {
	q := a.query.Get()
	return a.prefs.Get().transient && q.Page == 1 && (q.TimeRange == "all" || q.TimeRange == "today") && q.Search == "" && filterCount(q) == 0
}

func (a *screen) records(page *model.ActivityPage) []model.ActivityLog {
	if !a.showLive() || len(a.live.Get()) == 0 {
		return page.Items
	}
	q, now := a.query.Get(), time.Now()
	rows := make([]model.ActivityLog, 0, q.PageSize+len(page.Items))
	seen := make(map[string]bool)
	for _, log := range a.live.Get() {
		if q.TimeRange == "today" && time.UnixMilli(log.Timestamp).Format(time.DateOnly) != now.Format(time.DateOnly) {
			continue
		}
		if slices.Contains(q.ExcludeCompressionStates, text(log.CompressionState)) {
			continue
		}
		seen[log.ID] = true
		rows = append(rows, log)
		if len(rows) >= q.PageSize {
			break
		}
	}
	for _, l := range page.Items {
		if !seen[l.ID] {
			rows = append(rows, l)
		}
	}
	return rows
}

type logBatch struct {
	items    []*record
	byID     map[string]*record
	profiles map[string]model.EffectiveContextProfile
}

// 虚拟列表按值判断是否重建行。相同 ID 的日志补全后内容可能改变，
// 只在日志及上下文配置都没变时复用上一页的节点和悬停状态。
func (a *screen) logBatches() *ui.Memo[*logBatch] {
	var last *logBatch
	return ui.NewMemo(func() *logBatch {
		page := a.data.Get()
		if page == nil {
			last = nil
			return nil
		}
		logs, profiles := a.records(page), a.profiles.Get()
		var previous map[string]*record
		if last != nil && maps.Equal(last.profiles, profiles) {
			previous = last.byID
		}
		next := &logBatch{items: make([]*record, len(logs)), byID: make(map[string]*record, len(logs)), profiles: profiles}
		for i := range logs {
			log := &logs[i]
			r := previous[log.ID]
			if r == nil || !reflect.DeepEqual(r.ActivityLog, log) {
				// 单独持有这一条，避免一条复用的记录保留整页旧日志。
				r = parse(new(*log))
				r.resolveContext(profiles)
				r.entry = r.meta.Entry(a.Page, r.ActivityLog, &r.identity)
				r.layoutMetrics = r.entry.LayoutMetrics(a.Page)
			}
			next.byID[log.ID], next.items[i] = r, r
		}
		if last != nil && slices.Equal(last.items, next.items) {
			return last
		}
		last = next
		return next
	})
}

func (a *screen) groups(batch *logBatch) []group {
	if batch == nil || len(batch.items) == 0 {
		return nil
	}
	items := batch.items
	if a.timeline.Get() {
		return []group{{items: items}}
	}
	var groups []group
	indices := make(map[groupID]int)
	for _, r := range items {
		id := groupID{a.host(text(r.ClientSource)), r.root()}
		if id.root == "" {
			groups = append(groups, group{items: []*record{r}})
			continue
		}
		idx, ok := indices[id]
		if !ok {
			idx = len(groups)
			indices[id] = idx
			groups = append(groups, group{id: id})
		}
		g := &groups[idx]
		primary := !r.IsSubagent && text(r.SessionID) == id.root && !model.IsAuxiliaryCompressionState(text(r.CompressionState))
		if len(g.items) == 0 || !g.primary && primary {
			g.primary, g.subagent = primary, r.IsSubagent
			g.title = cmp.Or(text(r.SessionTitle), g.title)
		} else if g.title == "" {
			g.title = text(r.SessionTitle)
		}
		g.inflight = g.inflight || pending(r.ActivityLog)
		g.items = append(g.items, r)
	}
	return groups
}

func (a *screen) setFold(id groupID, state int) {
	m := maps.Clone(a.fold.Peek())
	if len(m) >= 200 {
		clear(m)
	}
	if state == 0 {
		delete(m, id)
	} else {
		m[id] = state
	}
	a.fold.Set(m)
}

func (a *screen) session(title, id string) string {
	if a.Private {
		return a.T("activityFilterSession") + "  •••"
	}
	return clean(cmp.Or(title, id, a.T("activityFilterUntitledSession")))
}

func (a *screen) bySession(id string) {
	q := *a.query.Peek()
	q.Sessions, q.Page = []string{id}, 1
	a.selected.Set(nil)
	a.apply(q)
}

func (a *screen) empty() {
	if a.failed.Get() {
		return
	}
	if a.loading.Get() && a.data.Get() == nil {
		a.skeleton()
		return
	}
	q := a.query.Get()
	filtering := q.Search != "" || filterCount(q) > 0
	title, desc := "activityTimeRangeEmpty", "activityTimeRangeEmptyDesc"
	if filtering {
		title = "activityNoMatchingLogs"
	} else if q.TimeRange == "all" {
		title, desc = "activityEmpty", "activityEmptyDesc"
	}
	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Justify(s.Center), s.Align(s.Center), s.Gap(8), s.BorderWidth(1), s.BorderStyle(s.Dashed), s.BorderColor(s.Palette.Border), s.Radius(16), s.Background(surfaceVariant(0)), s.Padding(8, 16), s.TextColor(secondary)).Children(func() {
		if filtering {
			kit.Icon("search-x", 36).Style(s.Opacity(.6))
		} else {
			kit.Icon("clock", 36).Style(s.Opacity(.6))
		}
		ui.Text(a.T(title)).Style(s.FontWeight(s.Medium), s.FontSize(14), s.TextAlign(s.Center))
		ui.Text(a.T(desc)).Style(kit.MutedStyle, s.TextAlign(s.Center))
		if filtering || q.TimeRange != "all" {
			ui.Row().Style(line, s.Justify(s.Center), s.Wrap(true)).Children(func() {
				if q.TimeRange != "all" {
					ui.Button(a.T("activityTimeAll")).Style(quiet, s.Padding(4, 8), s.TextColor(kit.TitleColor)).OnClick(func() { next := *q; next.Page, next.TimeRange, next.CustomRange = 1, "all", nil; a.apply(next) })
				}
				if filtering {
					ui.Button(a.T("activityFilterResetAll")).Style(quiet, s.Padding(4, 8), s.TextColor(kit.TitleColor)).OnClick(a.reset)
				}
			})
		}
	})
}

func (a *screen) retry(retry func()) {
	ui.Row().Role(ui.RoleAlert).Style(line, s.NoShrink(true), s.Padding(9, 12), s.FontSize(12), s.Radius(10), s.BorderWidth(1), s.BorderColor(s.Palette.Danger.Alpha(.30)), s.Background(s.Palette.Danger.Alpha(.07)), s.TextColor(negative)).Children(func() {
		kit.Icon("circle-alert", 14)
		ui.Text(a.T("activityLoadFailed")).Style(s.Grow(1), s.MinWidth(0))
		ui.Button(a.T("activityRetryQuery")).Style(quiet, s.TextColor(negative), s.FontWeight(s.Semibold), s.Hover(s.Background(s.Palette.Danger.Alpha(.10)))).OnClick(retry)
	})
}
