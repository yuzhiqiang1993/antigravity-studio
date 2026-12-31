// Package activity 展示本机网关的实时调用与历史记录。
package activity

import (
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type preferences struct {
	auto, debug, transient bool
	retention, port        int
}

type screen struct {
	traceEmails   *ui.Signal[map[string]string]
	metadata      *ui.Signal[map[string]sessionInfo]
	plans         *ui.Signal[kit.AccountTiers]
	selectedGroup *ui.Memo[groupID]
	*kit.Page
	query                   *ui.Signal[*model.ActivityQuery]
	search                  *ui.Signal[string]
	prefs                   *ui.Signal[preferences]
	data                    *ui.Signal[*model.ActivityPage]
	live                    *ui.Signal[[]model.ActivityLog]
	profiles                *ui.Signal[map[string]model.EffectiveContextProfile]
	loading, failed         *ui.Signal[bool]
	filters, dates, latency *ui.Signal[bool]
	selected                *ui.Signal[*model.ActivityLog]
	timeline                *ui.Signal[bool]
	fold                    *ui.Signal[map[groupID]int]
	list                    *ui.ListElement[listRow, string]
	pendingRows             *ui.Signal[int]
	pendingNow              *ui.Signal[int64]
	refreshPending          bool
	headerMounted           bool
	copied                  *ui.Signal[string]
	cancelCopy              func()
}

func initialQuery(size int) *model.ActivityQuery {
	return &model.ActivityQuery{Page: 1, PageSize: size, TimeRange: "today", ExcludeCompressionStates: []string{"agent_monitoring"}}
}

func newScreen(p *kit.Page) *screen {
	a := &screen{
		traceEmails: ui.NewSignalFunc(map[string]string(nil), nil),
		metadata:    ui.NewSignalFunc(map[string]sessionInfo(nil), nil), plans: ui.NewSignalFunc(kit.AccountTiers(nil), nil),
		copied: ui.NewSignal(""),
		Page:   p, query: ui.NewSignal(initialQuery(50)), search: ui.NewSignal(""),
		prefs: ui.NewSignal(preferences{auto: true, port: model.DefaultGoProxyPort}),
		data:  ui.NewSignal[*model.ActivityPage](nil), loading: ui.NewSignal(true), failed: ui.NewSignal(false),
		filters: ui.NewSignal(false), dates: ui.NewSignal(false), latency: ui.NewSignal(false),
		selected: ui.NewSignal[*model.ActivityLog](nil), timeline: ui.NewSignal(p.Prefs.ActivityListMode == "timeline"),
		profiles: ui.NewSignalFunc(map[string]model.EffectiveContextProfile(nil), nil),
		fold:     ui.NewSignalFunc(map[groupID]int{}, nil), live: ui.NewSignalFunc([]model.ActivityLog(nil), nil),
	}
	a.selectedGroup = ui.NewMemo(func() groupID {
		if log := a.selected.Get(); log != nil {
			return groupID{a.host(text(log.ClientSource)), parse(log).root()}
		}
		return groupID{}
	})
	ui.OnCleanup(func() {
		if a.cancelCopy != nil {
			a.cancelCopy()
		}
	})
	return a
}

// View 挂载一次，查询快照发布后不再修改，供工作线程和统计弹窗共同读取。
func View(p *kit.Page) { newScreen(p).mount() }

func (a *screen) mount() {
	p := a.Page
	p.OnPreferencesChanged(func() { a.timeline.Set(p.Prefs.ActivityListMode == "timeline") })
	p.RebindPrivacy = func(next *kit.Page) {
		n := newScreen(next)
		// 搜索输入与会话筛选不跨越隐私边界，也不能把原查询的结果当成新查询展示。
		q := a.query.Peek()
		if q.Search == "" && len(q.Sessions) == 0 && len(q.Routes) == 0 {
			n.query, n.data = ui.NewSignal(q), ui.NewSignal(a.data.Peek())
			n.profiles = ui.NewSignalFunc(a.profiles.Peek(), nil)
			n.prefs, n.live = ui.NewSignal(a.prefs.Peek()), ui.NewSignalFunc(a.live.Peek(), nil)
		} else {
			n.MainScroll = ui.NewScrollState()
		}
		n.mount()
	}
	ui.Watch(a.query.Get, func(_, prev *model.ActivityQuery) {
		if prev != nil {
			a.fold.Set(map[groupID]int{})
			a.data.Set(nil)
		}
		a.load(a.data.Peek() == nil)
	})
	p.Header("activityPageTitle", a.headerInfo, func() {
		a.clearButton()
		p.PrivacyButton()
	})
	a.headerMounted = true
	a.toolbar()
	a.results()
	a.footer()
	ui.Dialog(a.filters, a.filterDialog)
	ui.Dialog(a.dates, a.dateDialog)
	ui.Dialog(a.latency, a.latencyDialog)
	ui.DialogFor(a.selected, a.detailDialog)
	a.readPreferences()
	a.readPlans()
	p.On("account_list_updated account_quota_updated", a.readPlans)
	if !p.Private {
		a.readSessions()
	}
	p.On("desktop_refresh config_updated model_catalog_updated", func() {
		a.readPreferences()
		a.refresh()
	})
	a.listen()
}

func (a *screen) readPreferences() {
	svc := a.Svc
	var prefs preferences
	a.Load("activity.preferences", func() error {
		cfg := svc.GetConfig()
		days := cfg.ActivityRetentionDays
		if days < 1 || days > 30 {
			days = 7
		}
		prefs = preferences{auto: cfg.ActivityAutoScroll, debug: cfg.DeveloperMode, transient: !cfg.ActivityPersistenceEnabled, retention: days, port: cfg.EffectiveGoProxyPort()}
		return nil
	}, func(err error) {
		if err == nil {
			a.prefs.Set(prefs)
			if !prefs.transient && len(a.live.Peek()) > 0 {
				a.live.Set(nil)
			}
		} else {
			a.Error(err)
		}
	})
}

func (a *screen) apply(q model.ActivityQuery) {
	q.ExcludeCompressionStates = nil
	if !slices.Contains(q.CompressionStates, "agent_monitoring") {
		q.ExcludeCompressionStates = []string{"agent_monitoring"}
	}
	a.query.Set(&q)
}

func (a *screen) reset() {
	a.search.Set("")
	a.query.Set(initialQuery(a.query.Peek().PageSize))
}

func (a *screen) page(n int) {
	q := *a.query.Peek()
	q.Page = max(1, n)
	if q.Page != a.query.Peek().Page {
		a.apply(q)
	}
}

func followsNow(q *model.ActivityQuery) bool {
	return q.TimeRange != "custom" || q.CustomRange == nil || q.CustomRange.FollowNow || q.CustomRange.EndDate == ""
}

func (a *screen) following() bool {
	q := a.query.Get()
	return followsNow(q) && q.Page == 1 && a.prefs.Get().auto
}

// 连续写入时先让在途查询落屏，再补查一次，防止慢查询一直被新通知淘汰。
func (a *screen) refresh() {
	if a.loading.Peek() {
		a.refreshPending = true
		return
	}
	a.load(false)
}

func (a *screen) load(reset bool) {
	q, svc := *a.query.Peek(), a.Svc
	a.refreshPending = false
	a.loading.Set(true)
	if reset {
		a.failed.Set(false)
	}
	var page *model.ActivityPage
	var profiles map[string]model.EffectiveContextProfile
	a.Load("activity.logs", func() error {
		var err error
		page, err = svc.GetActivityLogs(&q)
		if err == nil && page != nil {
			if ids := contextIDs(page.Items); len(ids) > 0 {
				profiles = svc.ResolveModelContextProfiles(ids)
			}
		}
		return err
	}, func(err error) {
		a.loading.Set(false)
		a.failed.Set(err != nil || page == nil)
		if err == nil && page != nil {
			if q.Page > max(page.TotalPages, 1) {
				a.page(max(1, page.TotalPages))
				return
			}
			prev := a.data.Peek()
			a.profiles.Set(profiles)
			a.data.Set(page)
			if selected := a.selected.Peek(); selected != nil {
				for i := range page.Items {
					if row := &page.Items[i]; row.ID == selected.ID && !pending(row) && changedDetail(selected, row) {
						a.selected.Set(row)
						break
					}
				}
			}
			changed := prev == nil || len(prev.Items) == 0 || len(page.Items) > 0 && prev.Items[0].ID != page.Items[0].ID
			if len(page.Items) > 0 && (reset || changed && a.following()) {
				a.scrollToTop(!reset)
			}
		}
		if a.refreshPending && !ui.Current().WindowHidden().Peek() {
			a.refresh()
		}
	})
}

// 标题补全、压缩续接和计价更新可能晚于请求终态。无关事件不重建详情弹窗。
func changedDetail(old, next *model.ActivityLog) bool {
	return old.StatusCode != next.StatusCode || old.HasPayload != next.HasPayload ||
		text(old.SessionTitle) != text(next.SessionTitle) || text(old.ExtraMetadataJSON) != text(next.ExtraMetadataJSON) ||
		text(old.ModelIdentityJSON) != text(next.ModelIdentityJSON) || text(old.ErrorSource) != text(next.ErrorSource) ||
		text(old.ErrorMessage) != text(next.ErrorMessage)
}

func (a *screen) listen() {
	window := ui.Current()
	hidden := window.WindowHidden()
	var cancel func()
	a.OnActivity(func(log model.ActivityLog) {
		q := a.query.Peek()
		if log.ID == "" || hidden.Peek() || slices.Contains(q.ExcludeCompressionStates, text(log.CompressionState)) {
			return
		}
		if sel := a.selected.Peek(); sel != nil && sel.ID == log.ID && pending(sel) && !pending(&log) {
			if log.SessionTitle == nil {
				log.SessionTitle = sel.SessionTitle
			}
			a.selected.Set(&log)
		}
		if prefs := a.prefs.Peek(); prefs.transient || prefs.retention == 0 {
			a.temporary(log)
			if prefs.transient {
				return
			}
		}
		if cancel == nil {
			cancel = window.After(400*time.Millisecond, func() {
				cancel = nil
				if !hidden.Peek() {
					a.refresh()
				}
			})
		}
	})
	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
		}
	})
	// 跨日和滚动时间窗即使没有新日志也会变化。暂停窗口或选中固定区间时停钟。
	ui.Effect(func() {
		if hidden.Get() || !followsNow(a.query.Get()) {
			return
		}
		var tick func()
		var stop func()
		tick = func() {
			stop = window.After(time.Minute, func() {
				if !a.loading.Peek() {
					a.refresh()
				}
				tick()
			})
		}
		tick()
		ui.OnCleanup(func() { stop() })
	})
}
