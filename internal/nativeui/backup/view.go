// Package backup 提供同步目标、双向差异与离线备份的原生工作区。
package backup

import (
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

const (
	saveScopeKey  = "backup.scope"
	saveTargetKey = "backup.target"
	testKey       = "backup.test"
	syncKey       = "backup.sync"
	exportKey     = "backup.export"
	importKey     = "backup.import"
)

type workspace struct {
	*kit.Page
	data                 *ui.Signal[*assets]
	plan                 *ui.Signal[*model.SyncPreviewResult]
	review               *ui.Signal[*service.DesktopSyncPreview]
	checking, loading    *ui.Signal[bool]
	loadError, planError *ui.Signal[string]
	target               *ui.Signal[string]
	exporting            *ui.Signal[bool]
	importing            *ui.Signal[*restoreForm]
	tab, filter          *ui.Signal[int]
	byokScroll           *ui.ScrollState
	query                *ui.Signal[string]
	revision             int
}

func newWorkspace(p *kit.Page) *workspace {
	return &workspace{
		Page: p, data: ui.NewSignal[*assets](nil), byokScroll: ui.NewScrollState(),
		plan: ui.NewSignal[*model.SyncPreviewResult](nil), review: ui.NewSignal[*service.DesktopSyncPreview](nil),
		checking: ui.NewSignal(false), loading: ui.NewSignal(false),
		loadError: ui.NewSignal(""), planError: ui.NewSignal(""), target: ui.NewSignal(""),
		exporting: ui.NewSignal(false), importing: ui.NewSignal[*restoreForm](nil),
		tab: ui.NewSignal(0), filter: ui.NewSignal(0), query: ui.NewSignal(""),
	}
}

func View(p *kit.Page) { newWorkspace(p).mount() }

func (w *workspace) mount() {
	p := w.Page
	p.RebindPrivacy = func(next *kit.Page) {
		n := newWorkspace(next)
		n.byokScroll = w.byokScroll
		n.data, n.tab = ui.NewSignal(w.data.Peek()), ui.NewSignal(w.tab.Peek())
		n.mount()
	}
	w.render()
	p.On("desktop_refresh account_list_updated config_updated", w.refresh)
	p.On("account_quota_updated", w.reloadAccounts)
	// 写入中途失败也可能已合入部分账号或策略，重新读取本机真实结果。
	ui.Watch(w.writing, func(active, was bool) {
		if was && !active {
			w.load()
		}
	})
	p.Post(w.load)
}

func (w *workspace) writing() bool {
	return w.Busy(syncKey) || w.Busy(importKey) || w.Busy(saveScopeKey) || w.Busy(saveTargetKey)
}

func (w *workspace) busy() bool {
	return w.checking.Get() || w.writing() || w.Busy(testKey) || w.Busy(exportKey)
}

func (w *workspace) blocked() bool { return w.busy() || w.loadError.Get() != "" }

func (w *workspace) invalidate() {
	w.revision++
	w.plan.Set(nil)
	w.review.Set(nil)
	w.planError.Set("")
	w.filter.Set(0)
}

func (w *workspace) refresh() {
	w.invalidate()
	if f := w.importing.Peek(); f != nil && f.preview.Peek() != nil {
		f.reset()
		f.issue.Set(w.T("backupPreviewFailed", "error", w.T("commonRetry")))
	}
	w.load()
}

// 配额事件仅影响套餐展示，无需为每个账号重新计算备份摘要和文件差异。
func (w *workspace) reloadAccounts() {
	current := w.data.Peek()
	if current == nil || w.loading.Peek() {
		return
	}
	svc := w.Svc
	var rows []accountRow
	w.Load("backup.tiers", func() error {
		rows = accountRows(svc.GetAccounts(), svc.GetQuotas(), svc.GetConfig().ExternalBrowser)
		return nil
	}, func(err error) {
		if err != nil || w.data.Peek() != current || slices.Equal(current.accounts, rows) {
			return
		}
		next := *current
		next.accounts = rows
		w.data.Set(&next)
	})
}

func (w *workspace) load() {
	w.loading.Set(true)
	svc := w.Svc
	var next *assets
	w.Load("backup.local", func() error {
		status, err := svc.GetSyncStatus()
		if err != nil {
			return err
		}
		next = projectAssets(status, svc.GetAccounts(), svc.GetQuotas(), svc.GetConfig())
		return nil
	}, func(err error) {
		w.loading.Set(false)
		if err != nil {
			w.loadError.Set(w.failure("backupLoadFailed", err))
			w.invalidate()
			return
		}
		w.loadError.Set("")
		w.data.Set(next)
	})
}

func (w *workspace) status() model.SyncTargetStatus {
	if data := w.data.Peek(); data != nil {
		return data.status
	}
	return model.SyncTargetStatus{Config: model.SyncTargetConfig{Scope: model.DefaultSyncScopeConfig()}}
}

func (w *workspace) acceptStatus(status model.SyncTargetStatus) {
	w.invalidate()
	if data := w.data.Peek(); data != nil {
		next := *data
		next.status = status
		w.data.Set(&next)
	}
}

func (w *workspace) render() {
	w.Header("backupPageTitle", w.subtitle, w.primaryActions)
	ui.Row().Style(s.Grow(1), s.MinHeight(0), s.Align(s.Stretch), s.FontSize(13), s.MarginTop(-12),
		s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border.Alpha(.7))).Children(func() {
		ui.ScrollView().Scrollbars(false).Style(s.Width(s.Percent(40)), s.MinWidth(208), s.MaxWidth(288), s.NoShrink(true),
			s.Background(low), s.BorderWidth(0, 1, 0, 0), s.BorderColor(s.Palette.Border.Alpha(.7))).Children(func() {
			ui.Column().Style(s.MinHeight(s.Fill), s.Padding(16, 16, 14, 16), s.Justify(s.SpaceBetween), s.Gap(16)).Children(w.rail)
		})
		ui.Column().Style(cell(1), s.Gap(0), s.Background(surface)).Children(func() {
			ui.Dynamic(func() {
				if msg := w.loadError.Get(); msg != "" {
					ui.Row().Style(s.Gap(8), s.Padding(12, 24, 0, 24)).Children(func() {
						ui.Column().Style(cell(1)).Children(func() { problem(msg) })
						button(w.T("commonRetry"), false, nil, w.refresh).Disabled(w.loading)
					})
				} else if msg := w.planError.Get(); msg != "" {
					ui.Column().Style(s.Padding(12, 24, 0, 24)).Children(func() { problem(msg) })
				}
			})
			ui.Show(func() bool { return w.data.Get() != nil }, w.ledger, func() {
				ui.Show(w.loading, func() {
					ui.Row().Style(s.Padding(24), s.Gap(8), s.Justify(s.Center)).Children(func() {
						loadingIcon()
						kit.Muted(w.T("commonLoading"))
					})
				})
			})
		})
	})
	ui.DialogFor(w.target, w.targetDialog)
	ui.DialogFor(w.review, w.reviewDialog)
	ui.Dialog(w.exporting, w.exportDialog)
	ui.DialogFor(w.importing, w.importDialog)
	// 系统选择器和写任务尚未返回时，Esc 或点遮罩也不应丢掉表单。
	ui.Watch(w.target.Get, func(now, previous string) {
		if now == "" && previous != "" && (w.Busy(saveTargetKey) || w.Busy(testKey) || w.Busy("backup.directory")) {
			w.target.Set(previous)
		}
	})
	ui.Watch(w.exporting.Get, func(now, previous bool) {
		if !now && previous && w.Busy(exportKey) {
			w.exporting.Set(true)
		}
	})
	ui.Watch(w.importing.Get, func(now, previous *restoreForm) {
		if now == nil && previous != nil && (w.Busy(importKey) || w.Busy("backup.pick") || previous.inspecting.Peek()) {
			w.importing.Set(previous)
		}
	})
}
