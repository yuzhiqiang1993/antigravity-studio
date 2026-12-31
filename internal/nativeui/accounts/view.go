// Package accounts 提供桌面端账号、授权和额度管理视图。
package accounts

import (
	"cmp"
	"maps"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/vault"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

var (
	line      = s.Of(s.Width(s.Fill), s.Gap(8), s.Align(s.Center))
	short     = s.Of(s.MaxLines(1), s.FontSize(13))
	secondary = s.Of(short, s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	stretch   = s.Of(s.Grow(1), s.Basis(0), s.MinWidth(0))
)

type page struct {
	toolsSize   ui.Reader[ui.Size]
	footerWidth float32
	changes     map[gaugeKey]gaugeChange
	browsers    *ui.Signal[map[string]browserStatus]
	profiles    *ui.Signal[browserCounts]
	estimates   *ui.Signal[*model.QuotaValueEstimateReport]
	quotaTier   string
	feedback    *ui.Signal[map[string]operation]
	clearReport map[string]func()
	switchID    *ui.Signal[string]
	*kit.Page
	data                  *ui.Signal[*snapshot]
	clock                 *ui.Signal[int64]
	refreshing            *ui.Signal[map[string]model.QuotaRefreshState]
	serving               *ui.Signal[*activity]
	active                *ui.Signal[map[activityKey][]accountSession]
	promoted              *ui.Signal[map[string]int]
	gridHovered           *ui.Signal[bool]
	live                  *ui.Signal[map[activityKey]model.QuotaAccountWindowSample]
	tab                   *ui.Signal[int]
	query, group, tag, by *ui.Signal[string]
	untagged, desc        *ui.Signal[bool]
	prefs                 *ui.Signal[preferences]
	visible               *ui.Memo[[]*entry]
	ordered               *ui.Signal[[]*entry]
	dialog                *ui.Signal[*sheet]
	jobs                  *ui.Signal[*jobStatus]
	vaultHost             *vault.PreviewHost
	batch                 *ui.Signal[bool]
	selected              *ui.Signal[map[string]bool]
}

type activityKey struct{ account, family string }

type activity struct {
	assignments []model.RelayServingAssignment
	cooldown    map[string][]string
	proxyRisk   map[string]int
}

func sameActivity(a, b *activity) bool {
	return slices.Equal(a.assignments, b.assignments) &&
		maps.EqualFunc(a.cooldown, b.cooldown, slices.Equal[[]string]) &&
		maps.Equal(a.proxyRisk, b.proxyRisk)
}

type sheetOptions struct {
	title         string
	subtitle      string
	icon          string
	iconColor     s.Color
	width         float32
	footerBetween bool
	footer        func(*sheet)
}

type sheet struct {
	*page
	title         string
	subtitle      string
	icon          string
	iconColor     s.Color
	width         float32
	footerBetween bool
	build         func(*sheet)
	footerView    func(*sheet)
}

func View(p *kit.Page) { newPage(p).mount() }

func (v *page) mount() {
	p := v.Page
	p.RebindPrivacy = func(next *kit.Page) {
		n := newPage(next)
		n.toolsSize, n.footerWidth = v.toolsSize, v.footerWidth
		// 不沿用环境名称、会话标题、备注操作提示或标签筛选。
		n.data, n.tab, n.group = ui.NewSignal(v.data.Peek()), ui.NewSignal(v.tab.Peek()), ui.NewSignal(v.group.Peek())
		n.by, n.desc = ui.NewSignal(v.by.Peek()), ui.NewSignal(v.desc.Peek())
		n.estimates, n.profiles = ui.NewSignal(v.estimates.Peek()), ui.NewSignal(v.profiles.Peek())
		n.live = ui.NewSignalFunc(v.live.Peek(), nil)
		n.refreshing = ui.NewSignalFunc(v.refreshing.Peek(), maps.Equal)
		n.serving = ui.NewSignalFunc(v.serving.Peek(), sameActivity)
		n.active = ui.NewSignalFunc(v.active.Peek(), sameSessions)
		n.mount()
	}
	p.OnPreferencesChanged(func() { v.prefs.Set(cardPreferences(p.Prefs.CardViewConfig)) })
	ui.Watch(v.prefs.Get, func(next, _ preferences) {
		if cfg := next.config(); cfg != p.Prefs.CardViewConfig {
			p.Prefs.CardViewConfig = cfg
			p.SavePreferences()
		}
	})
	v.render()
	const changes = "desktop_refresh account_list_updated account_quota_updated host_status_changed host_active_emails_changed config_updated oauth_completed_event"
	p.On(changes, v.reload)
	p.On("quota_refresh_state account_pool_serving_changed", v.runtime)
	p.On("account_wake_progress claude_screening_progress", v.loadJobs)
	p.OnSessions(v.sessions)
	v.reload()
	v.loadJobs()
	// 隐私切换只改变展示。已加载的估值快照继续使用，显式刷新和窗口恢复仍会重读。
	if v.estimates.Peek() == nil {
		v.loadValues()
	}
	p.On("desktop_refresh config_updated account_list_updated external_control_action", v.loadBrowsers)
	p.On("desktop_refresh", v.loadValues)
	v.watchCardUsage(v.loadValues)
	active := ui.Current().WindowActive()
	ui.Watch(active.Get, func(focused, _ bool) {
		if focused {
			v.loadBrowsers()
		}
	})
	if !active.Peek() {
		v.loadBrowsers()
	}
	ui.Watch(func() int64 {
		if v.profiles.Get().running == 0 {
			return 0
		}
		return v.clock.Get() / 5
	}, func(now, prev int64) {
		if now != 0 && prev != 0 {
			v.loadBrowsers()
		}
	})
}

func newPage(p *kit.Page) *page {
	v := &page{
		browsers: ui.NewSignalFunc(map[string]browserStatus{}, maps.Equal), feedback: ui.NewSignalFunc(map[string]operation{}, maps.Equal),
		clearReport: make(map[string]func()), switchID: ui.NewSignal(""),
		Page:        p,
		data:        ui.NewSignal[*snapshot](nil),
		clock:       ui.NewSignal(time.Now().Unix()),
		refreshing:  ui.NewSignalFunc(map[string]model.QuotaRefreshState{}, maps.Equal),
		serving:     ui.NewSignalFunc(&activity{}, sameActivity),
		profiles:    ui.NewSignal(browserCounts{}),
		estimates:   ui.NewSignal[*model.QuotaValueEstimateReport](nil),
		active:      ui.NewSignalFunc(map[activityKey][]accountSession{}, sameSessions),
		promoted:    ui.NewSignalFunc(map[string]int(nil), maps.Equal[map[string]int]),
		gridHovered: ui.NewSignal(false),
		live:        ui.NewSignalFunc(map[activityKey]model.QuotaAccountWindowSample{}, nil),
		tab:         ui.NewSignal(0), query: ui.NewSignal(""), group: ui.NewSignal(allTiers),
		tag: ui.NewSignal(""), by: ui.NewSignal(priority), untagged: ui.NewSignal(false), desc: ui.NewSignal(true),
		prefs: ui.NewSignal(cardPreferences(p.Prefs.CardViewConfig)), ordered: ui.NewSignalFunc([]*entry(nil), slices.Equal[[]*entry]),
		dialog: ui.NewSignal[*sheet](nil), jobs: ui.NewSignal(&jobStatus{}), vaultHost: vault.NewPreviewHost(),
		batch: ui.NewSignal(false), selected: ui.NewSignalFunc(map[string]bool{}, maps.Equal),
	}
	minute := ui.NewMemo(func() int64 { return v.clock.Get() / 60 })
	v.visible = ui.NewMemoFunc(func() []*entry {
		d := v.data.Get()
		if d == nil {
			return nil
		}
		f := v.filters()
		minute.Get()
		return applyActivePromotion(f.visible(d, v.clock.Peek()), v.promoted.Get(), f.tab)
	}, slices.Equal[[]*entry])
	return v
}

func (v *page) filters() filters {
	return filters{
		tab: v.tab.Get(), query: v.query.Get(), tag: v.tag.Get(), group: v.group.Get(),
		by: v.by.Get(), untagged: v.untagged.Get(), desc: v.desc.Get(),
	}
}

func (v *page) render() {
	v.startClock()
	v.trackPromotion()
	v.coalesceOrder()
	v.followQuotas()
	c := ui.Current()
	ui.OnCleanup(func() {
		c.CloseToast(noteUndoToast)
		for _, cancel := range v.clearReport {
			cancel()
		}
	})
	v.Header("navAccounts", v.tiers, v.headerActions)
	v.toolbar()
	ui.Show(func() bool { return v.data.Get() != nil }, func() {
		v.notices()
		v.results()
	}, v.loadingCards)
	v.dialogs()
	v.vaultHost.Mount(v.Page)
}

func (v *page) dialogs() {
	ui.DialogFor(v.dialog, func(d *sheet, panel ui.Element) {
		var foot func()
		if d.footerView != nil {
			foot = func() { d.footerView(d) }
		}
		kit.DialogScaffold(panel, kit.DialogSpec{
			Title:         d.title,
			Subtitle:      d.subtitle,
			Icon:          d.icon,
			IconColor:     d.iconColor,
			Width:         cmp.Or(d.width, float32(540)),
			CloseLabel:    v.T("commonClose"),
			OnClose:       d.close,
			FooterBetween: d.footerBetween,
		}, func() { d.build(d) }, foot)
	})
}

// 仅重绘本地倒计时。窗口隐藏或页面卸载时撤销计时器，不触发上游刷新。
func (v *page) startClock() {
	c := ui.Current()
	hidden := c.WindowHidden()
	ui.Effect(func() {
		if hidden.Get() {
			v.Page.Post(func() {
				if hidden.Peek() {
					v.active.Set(nil)
				}
			})
			return
		}
		var cancel, tick func()
		tick = func() {
			v.clock.Set(time.Now().Unix())
			cancel = c.After(time.Second, tick)
		}
		cancel = c.After(0, tick)
		ui.OnCleanup(func() { cancel() })
	})
}

func (v *page) reload() {
	v.loadAccounts()
	v.runtime()
}

func (v *page) loadAccounts() {
	svc, previous := v.Svc, v.data.Peek()
	var d *snapshot
	v.Load("accounts", func() error {
		d = readSnapshot(svc, previous)
		return nil
	}, func(err error) {
		if err != nil {
			v.Error(err)
			return
		}
		v.data.Set(d)
		if d.claudeCount == 0 && v.tab.Peek() == 1 {
			v.tab.Set(0)
			v.tabChanged()
		}
		if v.tag.Peek() != "" && !slices.Contains(d.tags, v.tag.Peek()) {
			v.tag.Set("")
		}
		v.normalizeGroup(d)
	})
}

func (v *page) runtime() {
	svc := v.Svc
	var states map[string]model.QuotaRefreshState
	var a activity
	v.Load("runtime", func() error {
		states = svc.GetQuotaRefreshStates()
		a.assignments = svc.GetActiveRelayAssignments()
		a.cooldown = svc.GetAccountPoolCooldownScopes()
		a.proxyRisk = svc.GetAccountProxyRisks()
		return nil
	}, func(err error) {
		if err != nil {
			v.Error(err)
			return
		}
		v.refreshing.Set(states)
		v.serving.Set(&a)
	})
}

type accountSession struct{ id, title, strategy, host string }

func sameSessions(a, b map[activityKey][]accountSession) bool {
	return maps.EqualFunc(a, b, slices.Equal[[]accountSession])
}

func emailKey(e *entry) string { return "email:" + norm(e.Profile.Email) }

func sessionKey(row model.ActiveSessionNodeState) (activityKey, bool) {
	key := activityKey{account: strings.TrimSpace(row.AccountID)}
	if key.account == "" {
		if email := norm(row.AccountEmail); email != "" {
			key.account = "email:" + email
		}
	}
	id := norm(cmp.Or(row.RuntimeModelID, row.RequestedModelID, row.ModelName))
	switch {
	case strings.Contains(id, claude):
		key.family = claude
	case strings.Contains(id, gemini):
		key.family = gemini
	}
	return key, key.account != "" && key.family != ""
}

func (v *page) sessions(rows []model.ActiveSessionNodeState) {
	active := map[activityKey][]accountSession{}
	for _, row := range rows {
		if !row.IsOfficial || row.IsRetiring || !(row.ExitAlpha >= .8 && row.ExitAlpha <= 1) {
			continue
		}
		switch row.FlowPhase {
		case model.PhaseDispatching, model.PhaseThinking, model.PhaseStreamingBack:
		default:
			continue
		}
		key, ok := sessionKey(row)
		if !ok {
			continue
		}
		item := accountSession{id: cmp.Or(row.SessionID, row.RequestID), strategy: strings.ToUpper(strings.TrimSpace(row.RoutingStrategy)), host: norm(row.HostAccountEmail)}
		if !v.Private && item.strategy == model.StrategyStickySession {
			item.title = oneLine(row.SessionTitle)
		}
		active[key] = append(active[key], item)
	}
	v.active.Set(active)
}

func (v *page) sessionCount(e *entry, family string) int {
	active := v.active.Get()
	return len(active[activityKey{e.ID, family}]) + len(active[activityKey{emailKey(e), family}])
}

func (v *page) sessionsFor(e *entry, family string) []accountSession {
	active := v.active.Get()
	primary, fallback := active[activityKey{e.ID, family}], active[activityKey{emailKey(e), family}]
	if len(primary) == 0 {
		return fallback
	}
	if len(fallback) == 0 {
		return primary
	}
	return slices.Concat(primary, fallback)
}

func (v *page) boundSessions(e *entry, family string) []accountSession {
	var bound []accountSession
	for _, row := range v.sessionsFor(e, family) {
		if row.strategy == model.StrategyStickySession && row.id != "" && !slices.ContainsFunc(bound, func(other accountSession) bool { return row.id == other.id }) {
			bound = append(bound, row)
		}
	}
	return bound
}

func (v *page) loadValues() {
	svc := v.Svc
	var report *model.QuotaValueEstimateReport
	values := map[activityKey]model.QuotaAccountWindowSample{}
	v.Load("live-values", func() error {
		var err error
		report, err = svc.GetQuotaValueEstimates(false)
		if err != nil || report == nil {
			return err
		}
		for _, family := range report.Families {
			for _, tier := range family.Tiers {
				for _, account := range tier.Accounts {
					if account.CurrentFiveHour != nil || account.CurrentWeekly != nil {
						account.Email = ""
						values[activityKey{account.AccountID, family.Family}] = account
					}
				}
			}
		}
		return nil
	}, func(err error) {
		if err == nil {
			v.live.Set(values)
			v.estimates.Set(report)
		}
	})
}

func (v *page) open(key string, build func(*sheet)) {
	v.openDialog(sheetOptions{title: v.T(key)}, build)
}

func (v *page) openDialog(opts sheetOptions, build func(*sheet)) {
	v.dialog.Set(&sheet{
		page: v, title: opts.title, subtitle: opts.subtitle, icon: opts.icon,
		iconColor: opts.iconColor, width: opts.width, footerBetween: opts.footerBetween,
		build: build, footerView: opts.footer,
	})
}
func (d *sheet) current() bool { return d.dialog.Peek() == d }
func (d *sheet) close() {
	if d.current() {
		d.dialog.Set(nil)
	}
}
func (d *sheet) saved(message string) { d.close(); d.reload(); d.Toast(message) }
func (d *sheet) footer(label string, disabled func() bool, submit func()) {
	ui.Row().Style(kit.DialogActions).Children(func() {
		kit.DialogOutlineButton(d.T("commonCancel"), "", d.close)
		kit.DialogPrimaryButton(label, "", submit).Disabled(disabled)
	})
}

func (v *page) normalizeGroup(d *snapshot) {
	key := v.group.Peek()
	if key == allTiers {
		return
	}
	counts := tierCounts(d, v.tab.Peek())
	if counts[key] == 0 || key == poolTier && (!poolSelection(d).enabled || counts[key] == counts[allTiers]) {
		v.group.Set(allTiers)
	}
}

func (v *page) tabChanged() {
	v.normalizeGroup(v.data.Peek())
	if v.by.Peek() == claudeOrder || v.by.Peek() == priority {
		v.by.Set(priority)
		v.desc.Set(true)
	}
}

func tierCounts(d *snapshot, tab int) map[string]int {
	counts := map[string]int{}
	if d == nil {
		return counts
	}
	for _, e := range d.accounts {
		if tab == 1 && !e.hasClaude {
			continue
		}
		counts[allTiers]++
		counts[e.tier]++
		if e.Disabled {
			counts[disabledKey]++
		}
		if e.inPool {
			counts[poolTier]++
		}
	}
	return counts
}

func (v *page) notices() {
	v.batchBar()
	ui.Show(func() bool { return v.data.Get() != nil && v.data.Get().unimported != "" }, func() {
		ui.Row().Style(noticeStyle).Children(func() {
			spinningRefresh(14)
			ui.Text(func() string {
				if d := v.data.Get(); d != nil {
					return v.T("accountsHostUnimportedNotice", "email", v.Mask(d.unimported))
				}
				return ""
			}).Style(stretch, s.SingleLine(true))
			ui.ButtonBase().Label(v.T("accountsAnomalyRetrySync")).Style(linkStyle).Disabled(func() bool { return v.Busy("host-sync") }).OnClick(func() {
				svc := v.Svc
				v.Do("host-sync", func() error { svc.SyncHostAccounts(); return nil }, v.reload)
			}).Children(func() { ui.Text(v.T("accountsAnomalyRetrySync")) })
		})
	})
	v.proxyRiskNotice()
	if !v.Private {
		v.hiddenMatches()
	}
}

func (v *page) empty() {
	ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(80, 0), s.Gap(12)).Children(func() {
		ui.Text(func() string {
			switch v.group.Get() {
			case allTiers:
				return v.T("accountsNoMatchingAccounts")
			case poolTier:
				return v.T("accountsPoolFilteredEmpty")
			default:
				return v.T("accountsTierFilteredEmpty")
			}
		}).Style(s.FontSize(14), s.TextColor(s.Palette.TextMuted))
		ui.ButtonBase().Style(linkStyle).Label(v.T("accountsTierClearFilters")).OnClick(func() {
			v.query.Set("")
			v.tag.Set("")
			v.untagged.Set(false)
			v.group.Set(allTiers)
		}).Children(func() { ui.Text(v.T("accountsTierClearFilters")) })
	})
}

func oneLine(text string) string { return strings.Join(strings.Fields(text), " ") }
