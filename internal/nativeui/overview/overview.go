// Package overview 展示宿主接入、网关在途会话及最近的调度结果。
package overview

import (
	"cmp"
	"errors"
	"net/url"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const recentLimit = 20

var (
	line    = s.Of(s.SingleLine(true), s.MinWidth(0), s.FontSize(13))
	muted   = s.Of(line, s.TextColor(s.Palette.TextMuted))
	strong  = s.Of(line, s.FontWeight(s.Semibold))
	compact = s.Of(s.FontSize(13), s.Padding(4, 8), s.MinHeight(26))
	node    = s.Of(s.Background(s.Palette.Surface), s.BorderColor(s.Palette.Border), s.BorderWidth(1), s.Radius(12))
)

type gateway struct {
	port              int
	running           bool
	today             int64
	latency, strategy string
}

type dashboard struct {
	*kit.Page
	hosts                *ui.Signal[map[string]model.HostDetailedStatus]
	hub                  *ui.Signal[gateway]
	live, recent, exits  *ui.Signal[[]record]
	feed                 *ui.Memo[[]record]
	failed, logsFailed   *ui.Signal[bool]
	catalog              *ui.Signal[*catalogState]
	cdp                  *ui.Signal[[]model.HostCDPStatus]
	cdpFailed            *ui.Signal[bool]
	showCatalog, showHUD *ui.Signal[bool]
	editPath             *ui.Signal[*pathSettings]
	preflight            *ui.Signal[*launchCheck]
	inspect              *ui.Signal[*record]
	pulse                *ui.Signal[flight]
	clock                *ui.Signal[int64]
	// 只在主线程递增。后台读完首屏时，更晚的事件可能已替换对应部分。
	sessionVersion, statsVersion uint64
	readingLogs, logsPending     bool
	starts                       map[string]int64
	now                          func() time.Time
}

func newDashboard(p *kit.Page) *dashboard {
	d := &dashboard{
		Page: p, hosts: ui.NewSignalFunc(map[string]model.HostDetailedStatus(nil), nil), hub: ui.NewSignal(gateway{}),
		live: ui.NewSignalFunc([]record(nil), slices.Equal), exits: ui.NewSignalFunc([]record(nil), slices.Equal), recent: ui.NewSignalFunc([]record(nil), slices.Equal),
		failed: ui.NewSignal(false), logsFailed: ui.NewSignal(false), catalog: ui.NewSignal[*catalogState](nil),
		cdp: ui.NewSignalFunc([]model.HostCDPStatus(nil), nil), cdpFailed: ui.NewSignal(false),
		showCatalog: ui.NewSignal(false), showHUD: ui.NewSignal(false), editPath: ui.NewSignal[*pathSettings](nil),
		preflight: ui.NewSignal[*launchCheck](nil), inspect: ui.NewSignal[*record](nil),
		pulse: ui.NewSignal(flight{}), clock: ui.NewSignal(int64(0)), starts: make(map[string]int64), now: ui.Current().Now,
	}
	d.feed = ui.NewMemoFunc(func() []record { return mergeRecords(d.live.Get(), d.recent.Get()) }, slices.Equal)
	return d
}

// 界面增强复用应用定制的编辑器，调度中枢只提供当前客户端状态与操作。
type settingsView func(p *kit.Page, open *ui.Signal[bool], hosts func(editPath func(string)), refresh func())

// View 把订阅、未完成任务和对话框的生命周期限定在当前页面内。
func View(p *kit.Page, settings settingsView) { newDashboard(p).mount(settings) }

func (d *dashboard) mount(settings settingsView) {
	p := d.Page
	p.RebindPrivacy = func(next *kit.Page) {
		n := newDashboard(next)
		n.hosts, n.hub = ui.NewSignalFunc(d.hosts.Peek(), nil), ui.NewSignal(d.hub.Peek())
		n.live, n.recent = ui.NewSignalFunc(d.live.Peek(), slices.Equal), ui.NewSignalFunc(d.recent.Peek(), slices.Equal)
		n.catalog, n.cdp = ui.NewSignal(d.catalog.Peek()), ui.NewSignalFunc(d.cdp.Peek(), nil)
		n.mount(settings)
	}
	d.render()
	ui.Show(d.showHUD, func() {
		settings(p.Child(), d.showHUD, d.hostEnhancements, func() {
			kit.DialogQuietButton(d.T("composerHudRefreshStatus"), "refresh-cw", d.loadCDP).Disabled(func() bool { return d.Busy("cdpAction") })
		})
	})
	p.OnSessions(d.receiveSessions)
	p.OnTopology(d.receiveTopology)
	p.On("desktop_refresh host_status_changed host_active_emails_changed config_updated proxy_status_changed", d.loadOverview)
	p.On("desktop_refresh model_catalog_updated upstream_health_changed account_list_updated account_quota_updated host_active_emails_changed config_updated host_status_changed", d.loadCatalog)
	p.On("host_cdp_status_changed host_status_changed", d.loadCDP)
	// 一次生成可能连续写入多条补全事件，限制本地数据库的读取频率。
	ctx := ui.Current()
	var cancel func()
	p.On("desktop_refresh activity_log_recorded", func() {
		if cancel == nil {
			cancel = ctx.After(180*time.Millisecond, func() {
				cancel = nil
				if !ctx.WindowHidden().Peek() {
					d.loadLogs(true)
				}
			})
		}
	})
	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
		}
	})
	// 和总览页原有节奏一致。只读取当前快照，不触发上游额度刷新。
	visibleOverview(ctx, d.loadOverview)
	d.loadOverview()
	d.loadLogs(false)
	d.loadCatalog()
	d.loadCDP()
}

func visibleOverview(ctx *ui.Context, read func()) {
	hidden := ctx.WindowHidden()
	ui.Effect(func() {
		if hidden.Get() {
			return
		}
		var cancel func()
		var tick func()
		tick = func() {
			cancel = ctx.After(5*time.Second, func() {
				if !hidden.Peek() {
					read()
					tick()
				}
			})
		}
		tick()
		ui.OnCleanup(func() { cancel() })
	})
}

func (d *dashboard) runLiveClock(ctx *ui.Context) {
	hidden := ctx.WindowHidden()
	hasLive := ui.NewMemo(func() bool { return len(d.live.Get()) > 0 })
	ui.Effect(func() {
		if hidden.Get() || !hasLive.Get() {
			return
		}
		step := 40 * time.Millisecond
		if ctx.Preferences().ReduceMotion {
			step = time.Second
		}
		var cancel func()
		var tick func()
		tick = func() {
			cancel = ctx.After(step, func() {
				if hidden.Peek() || !hasLive.Peek() {
					return
				}
				d.clock.Set(d.now().UnixMilli())
				tick()
			})
		}
		tick()
		ui.OnCleanup(func() {
			if cancel != nil {
				cancel()
			}
		})
	})
}

func (d *dashboard) render() {
	d.runLiveClock(ui.Current())
	d.Header("navOverview", nil, func() {
		d.catalogButton()
		d.composerButton()
		d.PrivacyButton()
	})
	root := ui.ScrollView().Scrollbars(false).TrackScroll(d.MainScroll).Style(s.Grow(1), s.MinHeight(0), s.Gap(24), s.Padding(0, 0, 48), s.FontSize(13))
	size := d.BodySize(root)
	root.Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Overflow(s.Clip), s.Radius(16), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.8)),
			s.Background(func() s.Color {
				if ui.Current().Theme().Dark {
					return kit.Colors().Card.Alpha(.88)
				}
				return kit.Colors().High.Alpha(.94)
			}), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: s.RGBA(0, 0, 0, .05)}), transition(300, fastOutSlowIn)).Children(func() {
			ui.Show(d.failed, func() { d.failure(d.loadOverview) })
			ui.DynamicOn(func() bool { w := size.Get().Width; return w > 0 && w < 700 }, d.topology)
			d.ticker()
			d.dispatches(size)
		})
		d.notices()
	})
	ui.DialogFor(d.preflight, d.preflightDialog)
	ui.DialogFor(d.editPath, d.pathDialog)
	ui.DialogFor(d.inspect, d.detailDialog)
}

func (d *dashboard) failure(retry func()) {
	kit.Toolbar(func() {
		ui.Text(d.T("commonError")).Style(s.TextColor(s.Palette.Danger))
		ui.Button(d.T("commonRetry")).OnClick(retry)
	})
}

func (d *dashboard) loadOverview() {
	svc := d.Svc
	var value *model.OverviewData
	sessions, stats := d.sessionVersion, d.statsVersion
	d.Load("overview", func() error {
		var err error
		value, err = svc.GetOverviewData()
		if value != nil && !model.ValidGoProxyPort(value.GatewayPort) {
			value.GatewayPort = svc.GetConfig().EffectiveGoProxyPort()
		}
		return err
	}, func(err error) {
		d.failed.Set(err != nil || value == nil)
		if err != nil || value == nil {
			d.Error(safeError(err))
			return
		}
		d.setHosts(value.Hosts)
		h := gateway{value.GatewayPort, value.IsGatewayRunning, value.TotalRequestsToday, value.AvgLatencyText, value.RoutingStrategyName}
		if stats != d.statsVersion {
			h.today, h.latency = d.hub.Peek().today, d.hub.Peek().latency
		}
		d.hub.Set(h)
		if sessions == d.sessionVersion {
			d.receiveSessions(value.TopologySessions)
		}
	})
}

func (d *dashboard) setHosts(rows []model.HostDetailedStatus) {
	hosts := make(map[string]model.HostDetailedStatus, 4)
	for _, row := range rows {
		if k := model.NormalizeCoreHostType(row.Type); k != "" {
			row.Type = k
			// 轮询时间不参与展示，保留服务端快照原值，只归一化本页的副本。
			row.LastCheckedAt = 0
			hosts[k] = row
		}
	}
	if !reflect.DeepEqual(d.hosts.Peek(), hosts) {
		d.hosts.Set(hosts)
	}
}

func (d *dashboard) loadLogs(withStats bool) {
	// 高并发下允许当前查询完成展示，再补读一次，避免连续通知使所有快照都变成过期结果。
	if d.readingLogs {
		d.logsPending = true
		return
	}
	d.readingLogs = true
	svc, lang := d.Svc, d.Lang
	var logs []record
	var summary model.SystemSummaryDTO
	d.Load("recent", func() error {
		rows, err := svc.GetRecentLogs(recentLimit)
		if withStats {
			summary = svc.GetSummary()
		}
		logs = make([]record, 0, len(rows))
		for _, row := range rows {
			if row.StatusCode != 0 && row.ID != "" {
				logs = append(logs, completedRecord(row, lang))
			}
		}
		return err
	}, func(err error) {
		if withStats {
			d.statsVersion++
			h := d.hub.Peek()
			h.today, h.latency = summary.TodayRequests, summary.AvgLatency
			d.hub.Set(h)
		}
		if err != nil && !d.logsFailed.Peek() {
			d.Error(safeError(err))
		}
		d.logsFailed.Set(err != nil)
		if err == nil {
			// 复用未变化的落库记录，避免后续补全导致相同的行重建。
			previous := d.recent.Peek()
			for i := range logs {
				for j := range previous {
					if logs[i].id == previous[j].id {
						if old := previous[j].entry; old != nil && *old == *logs[i].entry {
							logs[i].entry = old
						}
						break
					}
				}
			}
			d.recent.Set(logs)
		}
		d.readingLogs = false
		if d.logsPending {
			d.logsPending = false
			d.loadLogs(true)
		}
	})
}

func (d *dashboard) receiveSessions(rows []model.ActiveSessionNodeState) {
	d.sessionVersion++
	now := d.now().UnixMilli()
	next := make([]record, 0, len(rows))
	var exits []record
	for _, row := range rows {
		if row.RequestID == "" || row.IsRetiring && !(row.ExitAlpha > 0) {
			continue
		}
		start := d.starts[row.RequestID]
		if row.IsRetiring {
			exits = append(exits, liveRecord(row, start, d.Lang))
			continue
		}
		if row.StartedAtMs > 0 {
			start = row.StartedAtMs
			d.starts[row.RequestID] = start
		} else if start == 0 {
			start = now - int64(row.ElapsedSeconds)*1000
			if row.ActionStartedAtMs > 0 && (model.IsLocalExecutionActionKind(row.ActionKind) || row.ActionStartedAtMs < start) {
				start = row.ActionStartedAtMs
			}
			d.starts[row.RequestID] = start
		}
		r := liveRecord(row, start, d.Lang)
		if elapsed := now - start; elapsed > r.duration && (row.StartedAtMs > 0 || elapsed < r.duration+1000) {
			r.duration = elapsed
		}
		next = append(next, r)
	}
	// 允许 request_start 比首个会话快照早到，退场或漏收结束事件不会无限保留请求。
	if len(d.starts) > len(next)+32 {
		d.starts = make(map[string]int64, len(next))
		for _, r := range next {
			d.starts[r.id] = r.at
		}
	}
	slices.SortStableFunc(next, func(a, b record) int { return cmp.Or(cmp.Compare(b.at, a.at), strings.Compare(a.id, b.id)) })
	d.exits.Set(exits)
	d.live.Set(next)
}

func (d *dashboard) receiveTopology(e model.TopologyEvent) {
	if e.RequestID == "" {
		return
	}
	now := d.now()
	switch e.Type {
	case "request_start":
		if len(d.starts) < len(d.live.Peek())+64 && d.starts[e.RequestID] == 0 {
			d.starts[e.RequestID] = now.UnixMilli()
		}
	case "request_end":
		delete(d.starts, e.RequestID)
	case "token_chunk":
	default:
		return
	}
	d.pulse.Set(flight{e.RequestID, e.Type, now})
}

func (d *dashboard) checking() bool { return d.Busy("detect") || d.Busy("host") }

func (d *dashboard) refresh()       { d.detect(false) }
func (d *dashboard) checkVersions() { d.detect(true) }

func (d *dashboard) detect(versions bool) {
	svc := d.Svc
	var hosts []model.HostDetailedStatus
	d.Do("detect", func() error {
		if versions {
			hosts = svc.CheckHostVersions(true)
		} else {
			hosts = svc.RefreshHosts()
		}
		return nil
	}, func() {
		d.setHosts(hosts)
		d.loadOverview()
		d.loadCDP()
		d.loadLogs(false)
		d.loadCatalog()
	})
}

func (d *dashboard) copyText(text, message string) { d.copyThen(text, message, nil) }

func (d *dashboard) copyThen(text, message string, done func()) {
	kit.WriteClipboardThen(ui.Current(), text, func(err error) {
		if err != nil {
			d.Error(errors.New(d.T("commonCopyFailed")))
			return
		}
		d.Toast(d.T(message))
		if done != nil && d.Ctx.Err() == nil {
			done()
		}
	})
}

// 不把代理凭据、密钥参数或认证头放进错误提示、工具提示和可复制文本。
var sensitive = regexp.MustCompile(`(?i)(?:[a-z][\w+.-]*://[^\s/]+@|bearer\s+|(?:api[-_]?key|access[-_]?token|refresh[-_]?token|authorization|secret|password|token)\s*["'=:\s]|AIza[\w-]{20}|\bsk-[\w-]{10}|ya29\.)`)

func safeError(err error) error {
	if err != nil && sensitive.MatchString(err.Error()) {
		return errors.New("•••")
	}
	return err
}

func (d *dashboard) display(text string) string {
	if sensitive.MatchString(text) {
		return "•••"
	}
	return d.Mask(text)
}

func (d *dashboard) endpoint(text string) string {
	if !d.Private {
		if u, err := url.Parse(text); err == nil && u.Host != "" && (u.Scheme == "http" || u.Scheme == "https" || u.Scheme == "socks5") {
			return u.Scheme + "://" + u.Host
		}
	}
	return "•••"
}

func count(n int) string { return strconv.Itoa(n) }
