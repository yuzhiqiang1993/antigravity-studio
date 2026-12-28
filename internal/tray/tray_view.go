package tray

import (
	"fmt"
	"math"
	"net/url"
	"path"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

type trayAppearance struct {
	lang, mode, palette   string
	private, reduceMotion bool
}

func (c *Controller) appearance() trayAppearance {
	var cfg model.AppConfig
	if st := c.deps.ConfigStore; st != nil {
		if snapshot := st.ReadOnlySnapshot(); snapshot != nil {
			cfg = *snapshot
		}
	}
	return trayAppearance{cfg.Language, cfg.ThemeMode, cfg.ThemePalette, c.isPrivate(), cfg.ReduceMotion}
}

// 整个视图只在语言、隐私或主题改变时重建。普通数据更新仅通知依赖该数据的控件。
func (c *Controller) nativeView(menu bool) {
	ctx := ui.Current()
	appearance := ui.NewSignal(c.appearance())
	ui.Watch(ctx.WindowHidden().Get, func(hidden, _ bool) {
		if !hidden {
			appearance.Set(c.appearance())
		}
	})
	ui.Watch(func() float64 { return float64(ctx.Preferences().TextScale) }, func(scale, _ float64) {
		ctx.SetZoom(float32(normalizeTrayTextScale(scale)))
	})
	ui.Effect(func() {
		a := appearance.Get()
		kit.ApplyTheme(model.AppConfig{ThemeMode: a.mode, ThemePalette: a.palette, ReduceMotion: a.reduceMotion})
	})
	kit.MountToasts(func() string { return appearance.Get().lang })
	kit.MountTooltips()
	ui.DynamicOn(appearance.Get, func(a trayAppearance) {
		p := kit.NewPage(c.deps.StudioService, c.deps.EventBus, a.lang, a.private, nil)
		v := newTrayView(c, p, menu)
		p.On("config_updated global_shortcuts_updated privacy_changed proxy_status_changed account_list_updated account_quota_updated host_active_emails_changed account_pool_serving_changed", func() {
			if next := c.appearance(); next != a {
				appearance.Set(next)
			} else {
				v.loadSummary()
			}
		})
		v.mount()
	})
}

type trayData struct {
	model.SystemSummaryDTO
	loaded         bool
	revision       int64
	relay          model.AccountPoolRelayConfig
	lightweight    bool
	windowShortcut string
	trayShortcut   string
	accounts       []model.AccountInfo
	quotas         map[string]model.AccountQuotaSnapshot
	emails         map[string]string
	pool           *model.ComposerHUDPoolQuota
}

type trayView struct {
	*kit.Page
	ctrl           *Controller
	hidden         ui.Reader[bool]
	menu           bool
	data           *ui.Signal[*trayData]
	active         *ui.Signal[int]
	tab, period    *ui.Signal[int]
	update         *ui.Signal[*model.UpdateSnapshot]
	logs, sessions *ui.Signal[[]dispatchItem]
	startedAt      map[string]int64
	sessionVersion uint64
	incoming       []dispatchItem
	loadingLogs    bool
	usage          *ui.Signal[usageResult]
}

func newTrayView(c *Controller, p *kit.Page, menu bool) *trayView {
	d := &trayData{lightweight: c.isLightweightPreferred()}
	if c.deps.IsWindowVisible != nil {
		d.WindowVisible = c.deps.IsWindowVisible()
	}
	return &trayView{
		Page: p, ctrl: c, menu: menu, hidden: ui.Current().WindowHidden(), data: ui.NewSignal(d), active: ui.NewSignal(0),
		tab: ui.NewSignal(int(c.activeTab.Load())), period: ui.NewSignal(0),
		update: ui.NewSignal[*model.UpdateSnapshot](nil), usage: ui.NewSignal(usageResult{}),
		logs: ui.NewSignalFunc([]dispatchItem(nil), nil), sessions: ui.NewSignalFunc([]dispatchItem(nil), nil),
	}
}

func (v *trayView) mount() {
	if v.Svc != nil {
		v.OnSessions(func(rows []model.ActiveSessionNodeState) {
			v.sessionVersion++
			v.applySessions(rows)
		})
		v.loadSummary()
		if !v.menu {
			v.observePanel()
		}
	}
	// 由布局给出缩放前的内容边界，FitContent 按窗口当前缩放量测。
	ui.Current().Root().Style(s.Background(s.Transparent))
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(traySurfaceColor), s.TextColor(trayText), s.FontSize(12),
		s.Radius(18), s.BorderWidth(1), s.BorderColor(trayBorder.Alpha(.6)), s.Overflow(s.Clip), s.When(v.menu, s.Radius(16)),
		s.When(v.menu, s.MinWidth(trayContextMenuWidth), s.MaxWidth(trayMenuMaxWidth), s.MinHeight(trayContextMenuMinHeight), s.MaxHeight(trayContextMenuMaxHeight))).Children(func() {
		ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Left(0), s.Right(0)).PassThrough(true).Draw(drawAmbient)
		v.header()
		if v.menu {
			v.contextMenu()
		} else {
			// 工作区过矮时让整个内容区滚动，避免放大文本后挤掉记录列表。
			size := ui.Current().Size()
			ui.TabPanels(v.tab, v.dispatchPanel, v.usagePanel).Scrollbars(false).Style(kit.TabMotion(v.tab.Get), s.Padding(0, 14, 9), s.Gap(8),
				s.When(func() bool { return size.Get().Height < 480 }, s.Overflow(s.Scroll)))
		}
		v.footer()
	})
}

func (v *trayView) loadSummary() {
	if v.Svc == nil || v.hidden.Peek() {
		return
	}
	var d trayData
	var active []model.ActiveSessionNodeState
	version := v.sessionVersion
	proxy := v.ctrl.deps.ProxyServer
	v.Load("summary", func() error {
		cfg := v.Svc.GetConfig()
		d.relay, d.revision, d.lightweight = cfg.AccountPoolRelayConfig, cfg.ConfigRevision, cfg.LightweightMode
		d.windowShortcut, d.trayShortcut = cfg.GlobalShowWindowShortcut, cfg.GlobalToggleTrayShortcut
		d.SystemSummaryDTO = v.Svc.GetSummary()
		d.loaded = true
		if proxy != nil && proxy.GetInFlightRegistry() != nil {
			active = proxy.GetInFlightRegistry().GetActiveSessions()
		}
		if !v.menu {
			d.accounts, d.quotas, d.emails = v.Svc.GetAccounts(), v.Svc.GetQuotas(), v.Svc.GetHostActiveEmails()
			if d.relay.Enabled {
				d.pool = service.DesktopPoolQuota(v.Svc)
			}
		}
		return nil
	}, func(error) {
		if d.revision < v.data.Peek().revision {
			return
		}
		v.data.Set(&d)
		// 较晚抵达的摘要不覆盖已经收到的流式会话事件。
		if version == v.sessionVersion {
			if proxy != nil && proxy.GetInFlightRegistry() != nil {
				v.applySessions(active)
			} else {
				v.active.Set(d.ActiveReqs)
			}
		}
	})
}

func (v *trayView) observePanel() {
	ctx := ui.Current()
	hidden := v.hidden
	var cancel func()
	stop := func() {
		if cancel != nil {
			cancel()
			cancel = nil
		}
	}
	ui.OnCleanup(stop)
	ui.Watch(hidden.Get, func(hide, _ bool) {
		if !hide {
			v.loadLogs()
		}
	})
	ui.Watch(func() int {
		if hidden.Get() || v.tab.Get() != 1 {
			return -1
		}
		return v.period.Get()
	}, func(period, _ int) {
		stop()
		if period >= 0 {
			v.loadUsage()
		}
	})
	v.OnActivity(func(log model.ActivityLog) {
		if hidden.Peek() || log.ID == "" || log.StatusCode == 0 {
			return
		}
		row := completedDispatch(log)
		if v.loadingLogs {
			v.incoming = mergeDispatch(v.incoming, []dispatchItem{row})
		}
		v.logs.Set(mergeDispatch(v.logs.Peek(), []dispatchItem{row}))
		if v.tab.Peek() == 1 && cancel == nil {
			cancel = ctx.After(700*time.Millisecond, func() {
				cancel = nil
				v.loadUsage()
			})
		}
	})
	refresh := func() {
		if hidden.Peek() {
			return
		}
		var state model.UpdateSnapshot
		v.Load("update", func() error { state = v.Svc.GetUpdateSnapshot(); return nil }, func(error) { v.update.Set(&state) })
	}
	v.On("update_available update_download_progress", refresh)
	refresh()
}

func (v *trayView) updateButton() {
	state := v.update.Get()
	if state == nil || state.Release == nil || !state.Release.HasUpdate {
		return
	}
	r, d := state.Release, state.DownloadState
	version, asset := r.LatestVersion, r.AssetName
	if u, err := url.Parse(r.DownloadURL); asset == "" && err == nil && u.Path != "" {
		asset = path.Base(u.Path)
	}
	label := "v" + version
	tip := v.T("trayFooterUpdateAvailableTooltip", "version", version)
	icon, tone := "circle-arrow-up", s.Palette.Accent
	switch {
	case d.Status == "downloading":
		icon = "download"
		label, tip = v.T("trayFooterUpdateDownloading"), v.T("trayFooterUpdateDownloadingTooltip", "version", version)
		if d.TotalBytes > 0 && d.ProgressRatio >= 0 {
			pct := fmt.Sprint(int(math.Round(min(1, d.ProgressRatio) * 100)))
			label, tip = pct+"%", v.T("trayFooterUpdateDownloadingPctTooltip", "version", version, "pct", pct)
		}
	case d.Status == "completed" && asset != "" && path.Base(strings.ReplaceAll(d.FilePath, `\`, "/")) == asset:
		icon = "circle-check"
		label, tip = v.T("trayFooterUpdateReady"), v.T("trayFooterUpdateReadyTooltip", "version", version)
		if r.CanAutoInstall && v.active.Get() > 0 {
			icon, tone = "clock", s.Palette.Warning
		}
	case r.Enforcement == "required":
		icon, tone = "triangle-alert", s.Palette.Danger
	case r.Enforcement == "recommended":
		tone = s.Palette.Warning
	}
	v.action(label, v.Svc.OpenUpdateDialog, icon).Tooltip(tip).Style(trayMono, s.FontSize(11), s.FontWeight(s.Bold), s.Height(20), s.Padding(0, 8), s.Radius(10), s.TextColor(tone), s.Background(tone.Alpha(.1)), s.MaxWidth(112), s.Pressed(s.Scale(.95)))
}
