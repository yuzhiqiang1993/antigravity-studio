// Package network 提供 Studio 的原生网络状态、代理设置和节点筛选页。
package network

import (
	"fmt"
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

// 只保留网络相关配置，不把整份应用配置留在视图中。
type settings struct {
	proxy                model.OutboundProxyConfig
	inspection           model.OutboundProxyInspection
	port, configuredPort int
	running, forward     bool
}

// Monitor 随窗口保存当前探测、诊断和节点任务。代理配置及草稿只归挂载中的设置页持有。
type Monitor struct {
	*kit.Page
	section             *screen
	nodes               *nodeCheck
	current             *ui.Signal[*model.CurrentNetworkStatus]
	probing             *ui.Signal[bool]
	diag                *ui.Signal[*model.NetworkDiagnosis]
	diagnosing          *ui.Signal[bool]
	advice              *ui.Signal[string]
	diagID, probeID     int
	lastProbe, lastAuto time.Time
	egress              *ui.Signal[[]accountRegion]
	checkingAccounts    *ui.Signal[bool]
	accountRevision     int
}

type screen struct {
	*kit.Page
	*Monitor
	saved      *ui.Signal[*settings]
	gateway    *ui.Signal[string]
	proxy      *proxyForm
	health     *ui.Signal[model.UpstreamHealthStatus]
	egressOpen *ui.Signal[bool]
	loadFailed *ui.Signal[bool]
}

func newMonitor(p *kit.Page) *Monitor {
	current := p.Network
	if current == nil {
		current = ui.NewSignal[*model.CurrentNetworkStatus](nil)
	}
	m := &Monitor{
		Page: p, current: current, probing: ui.NewSignal(false), nodes: newNodeCheck(p),
		diag: ui.NewSignal[*model.NetworkDiagnosis](nil), diagnosing: ui.NewSignal(false), advice: ui.NewSignal(""),
		egress: ui.NewSignalFunc([]accountRegion(nil), nil), checkingAccounts: ui.NewSignal(false),
	}
	if cur := current.Peek(); cur != nil && cur.CheckedAt > 0 {
		m.lastProbe = time.UnixMilli(cur.CheckedAt)
	}
	return m
}

func (v *Monitor) subscribe() {
	v.On("node_check_progress", v.nodes.restore)
	v.On("account_list_updated", func() {
		v.accountRevision++
		v.egress.Set(nil)
	})
	v.nodes.restore()
	v.watchVisibility()
}

func (v *Monitor) form(p *kit.Page) *screen {
	return &screen{Page: p, Monitor: v, saved: ui.NewSignal[*settings](nil), gateway: ui.NewSignal(""), proxy: newProxyForm(), health: ui.NewSignal(model.UpstreamHealthStatus{}), egressOpen: ui.NewSignal(false), loadFailed: ui.NewSignal(false)}
}

func newScreen(p *kit.Page) *screen { return newMonitor(p).form(p) }

// View 也可在没有侧栏的独立窗口挂载。
func View(p *kit.Page) {
	v := newScreen(p)
	v.subscribe()
	v.mount()
}

// SettingsView 在设置页内保留未保存的表单。搜索、切换页签会释放子页订阅，离开设置后丢弃草稿。
func (m *Monitor) SettingsView(parent *kit.Page) func(*kit.Page) {
	var base *settings
	var form *proxyForm
	var port string
	var active *screen
	parent.BeforeLeave = func(leave func()) {
		if active != nil {
			base, form, port = active.saved.Peek(), active.proxy, active.gateway.Peek()
		}
		if base != nil && ((modes[form.mode.Peek()] == model.OutboundProxyModeManual && form.changed(base.proxy)) || port != strconv.Itoa(base.port)) {
			parent.ConfirmDiscard(parent.T("settingsNetwork"), leave)
			return
		}
		leave()
	}
	return func(p *kit.Page) {
		if m == nil || m.Ctx.Err() != nil || m.Private != p.Private || m.Lang != p.Lang {
			View(p)
			return
		}
		v := m.form(p)
		if base != nil {
			v.saved = ui.NewSignal(base)
			v.proxy = form
			v.gateway = ui.NewSignal(port)
		}
		active = v
		ui.OnCleanup(func() {
			active = nil
			base, form, port = v.saved.Peek(), v.proxy, v.gateway.Peek()
			form.clearTest()
		})
		v.mount()
	}
}

func (v *screen) mount() {
	v.section = v
	ui.OnCleanup(func() {
		if v.section == v {
			v.section = nil
		}
	})
	v.content()
	v.On("config_updated proxy_status_changed", v.reload)
	v.On("upstream_health_changed", v.readHealth)
	v.Post(v.reload)
	v.Post(v.readHealth)
}

func (v *screen) content() {
	ui.ScrollView().Scrollbars(false).Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Gap(16), s.Padding(4, 4, 48, 0), s.FontSize(13)).Children(func() {
		ui.Dynamic(v.healthWarning)
		grid(860, 16, func() {
			v.diagnosisCard()
			v.nodes.card()
		})
		ui.Show(func() bool { return v.saved.Get() != nil }, func() {
			v.proxyCard()
			v.gatewayCard()
		}, func() {
			ui.Show(v.loadFailed, func() {
				kit.Toolbar(func() {
					kit.Muted(v.T("storeConfigNotLoaded"))
					action("refresh-cw", v.T("commonRetry"), outline, v.reload)
				})
			}, func() { kit.Muted(v.T("commonLoading")) })
		})
	})
	if v.Page == v.Monitor.Page {
		v.nodes.dialog()
	}
	v.egressDialog()
}

func (v *screen) reload() {
	v.loadFailed.Set(false)
	svc := v.Svc
	var next settings
	v.Load("network.config", func() error {
		cfg, app := svc.GetConfig(), svc.GetAppInfo()
		next = settings{proxy: cfg.OutboundProxy, port: app.ProxyPort, configuredPort: cfg.EffectiveGoProxyPort(), running: app.IsProxyRunning, forward: cfg.IsHostLaunchProxyEnvEnabled()}
		if !model.ValidGoProxyPort(next.port) {
			next.port = cfg.EffectiveGoProxyPort()
		}
		route := next.proxy
		route.Auth = nil
		next.inspection = svc.InspectOutboundProxy(route)
		return nil
	}, func(err error) {
		if err != nil {
			v.loadFailed.Set(true)
			v.Error(err)
			return
		}
		v.applySettings(&next)
	})
}

func (v *screen) applySettings(next *settings) {
	old := v.saved.Peek()
	proxyChanged := old == nil || !old.proxy.Equal(next.proxy)
	portChanged := old == nil || old.port != next.port
	if proxyChanged {
		f := v.proxy
		// 遇到其他窗口更新，保留手动输入并禁止按新版本静默覆盖。
		if old != nil && modes[f.mode.Peek()] == model.OutboundProxyModeManual && f.changed(old.proxy) && f.changed(next.proxy) {
			f.stale.Set(true)
		} else {
			f.reset(next.proxy)
		}
	}
	if portChanged && (old == nil || parsePort(v.gateway.Peek()) == old.port) {
		v.gateway.Set(strconv.Itoa(next.port))
	}
	if old == nil || old.forward != next.forward {
		v.proxy.forward.Set(next.forward)
		v.proxy.clearVerification()
	}
	v.saved.Set(next)
	if old == nil {
		// 首次进入主动探测，复用侧栏在途请求，保留可继续查看的诊断。
		v.probe(resumed)
		return
	}
	if !proxyChanged && !portChanged && old.running == next.running && slices.Equal(old.inspection.EffectiveProxies, next.inspection.EffectiveProxies) {
		return
	}
	if v.nodes.showingSetup() {
		v.nodes.discover()
	}
	v.proxy.clearTest()
	v.clearDiagnosis()
	v.lastAuto, v.lastProbe = time.Time{}, time.Time{}
	v.current.Set(nil)
	v.probe(routeChanged)
}

func retryDelay(cur *model.CurrentNetworkStatus) time.Duration {
	if cur == nil {
		return 1500 * time.Millisecond
	}
	switch cur.Status {
	case model.CurrentNetworkAvailable:
		return 0
	case model.CurrentNetworkUnavailable, "":
		return 10 * time.Second
	default:
		return time.Minute
	}
}

func (v *Monitor) watchVisibility() {
	win := ui.Current()
	hidden := win.WindowHidden()
	ui.Watch(hidden.Get, func(off, wasOff bool) {
		if !off && wasOff {
			v.ProbeOnFocus()
		}
	})
	// 隐藏或已有在途请求时撤掉计时器，恢复时从上次完成时间计算剩余冷却。
	ui.Effect(func() {
		if hidden.Get() || v.probing.Get() {
			return
		}
		cur := v.current.Get()
		delay := retryDelay(cur)
		if delay == 0 {
			return
		}
		reason := followUp
		if cur == nil {
			reason = resumed
		} else if !v.lastProbe.IsZero() {
			delay = max(0, delay-win.Now().Sub(v.lastProbe))
		}
		ui.OnCleanup(win.After(delay, func() { v.probe(reason) }))
	})
}

func focusCooldown(cur *model.CurrentNetworkStatus) time.Duration {
	if cur != nil && cur.Status == model.CurrentNetworkAvailable {
		return 30 * time.Second
	}
	return 10 * time.Second
}

// ProbeOnFocus 与窗口可见性恢复、主动探测共享冷却和在途请求。
func (v *Monitor) ProbeOnFocus() {
	if v != nil && ui.Current().Now().Sub(v.lastProbe) >= focusCooldown(v.current.Peek()) {
		v.probe(resumed)
	}
}

// Refresh 只在显式重测时同步刷新地区名单及专属代理出口。
func (v *Monitor) Refresh() {
	if v == nil || v.Svc == nil || v.Ctx.Err() != nil || ui.Current().WindowHidden().Peek() {
		return
	}
	v.loadAccounts()
	v.probe(retest)
}

func reachable(cur *model.CurrentNetworkStatus) bool {
	return cur != nil && cur.GatewayOK && cur.AntigravityStatus == model.AntigravityReachable
}

type probeReason int

const (
	routeChanged probeReason = iota
	resumed
	retest
	followUp
)

// 同一路由共用一次在途探测，只有路由切换才允许替换旧请求。
func (v *Monitor) probe(reason probeReason) {
	if v.Svc == nil || v.Ctx.Err() != nil || (reason != routeChanged && v.probing.Peek()) {
		return
	}
	v.probeID++
	if ui.Current().WindowHidden().Peek() {
		v.probing.Set(false)
		return
	}
	v.probing.Set(true)
	svc, ctx, id, diagID := v.Svc, v.Ctx, v.probeID, v.diagID
	previousDiag := v.diag.Peek()
	section := v.section
	var route model.OutboundProxyConfig
	inspect := section != nil && section.saved.Peek() != nil
	if inspect {
		route = section.saved.Peek().proxy
		route.Auth = nil
	}
	var cur model.CurrentNetworkStatus
	var inspection model.OutboundProxyInspection
	v.Load("network.probe", func() error {
		if reason == retest {
			svc.GetAntigravityRegions(true)
			if ctx.Err() != nil {
				return ctx.Err()
			}
		}
		cur = svc.ProbeCurrentNetwork()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if inspect {
			inspection = svc.InspectOutboundProxy(route)
		}
		return nil
	}, func(err error) {
		if id != v.probeID {
			return
		}
		v.lastProbe = ui.Current().Now()
		v.probing.Set(false)
		if err != nil {
			v.Error(err)
			return
		}
		// 手动体检和配套的快速探测并发执行，后到的探测只能撤销它发起前已有的结论。
		outdated := v.discardStaleDiagnosis(previousDiag, &cur)
		v.current.Set(&cur)
		if inspect && v.section == section {
			updated := *section.saved.Peek()
			updated.inspection = inspection
			section.saved.Set(&updated)
		}
		if reason != followUp && (outdated || diagID == v.diagID) && cur.Status == model.CurrentNetworkUnavailable &&
			!v.diagnosing.Peek() && v.lastProbe.Sub(v.lastAuto) >= time.Minute && !ui.Current().WindowHidden().Peek() {
			v.lastAuto = v.lastProbe
			v.diagnose(true)
		}
	})
}

func (v *Monitor) discardStaleDiagnosis(before *model.NetworkDiagnosis, cur *model.CurrentNetworkStatus) bool {
	prev := v.current.Peek()
	changed := prev != nil && prev.OutboundEndpoint != cur.OutboundEndpoint
	if changed {
		if v.section != nil {
			v.section.proxy.clearTest()
		}
		v.lastAuto = time.Time{}
	}
	if before == nil || before != v.diag.Peek() || before.CheckedAt > cur.CheckedAt {
		return false
	}
	if changed || (reachable(cur) && before.Status != model.NetworkCheckOK) ||
		(cur.Status == model.CurrentNetworkUnavailable && before.Status == model.NetworkCheckOK) {
		v.clearDiagnosis()
		return true
	}
	return false
}

func clock(at int64) string {
	if at <= 0 {
		return ""
	}
	when := time.UnixMilli(at)
	now := time.Now()
	if when.Year() != now.Year() || when.YearDay() != now.YearDay() {
		return when.Format("01/02 15:04")
	}
	return when.Format("15:04:05")
}

func latency(ms int64) string {
	if ms <= 0 {
		return ""
	}
	if ms >= 1000 {
		return fmt.Sprintf("%.2f s", float64(ms)/1000)
	}
	return strconv.FormatInt(ms, 10) + " ms"
}

func join(parts ...string) string {
	var kept []string
	for _, part := range parts {
		if part != "" {
			kept = append(kept, part)
		}
	}
	return strings.Join(kept, " · ")
}

func emphasis(text string, color s.Color) {
	ui.Text(text).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(color))
}

func copyText(p *kit.Page, text, successKey string) {
	kit.WriteClipboardThen(ui.Current(), text, func(err error) {
		if err != nil {
			p.Toast(p.T("commonCopyFailed"))
			return
		}
		p.Toast(p.T(successKey))
	})
}

// 网络错误可能附带代理 URL 或上游回显。疑似凭据时整段丢弃，不展示截断后的秘密（统一委托 pkg/redact）。
var longOpaqueToken = regexp.MustCompile(`[\w-]{40,}`)

type networkCredentialMatcher struct{}

func (networkCredentialMatcher) MatchString(text string) bool {
	return kit.ContainsCredential(text) || strings.Contains(text, "@") || longOpaqueToken.MatchString(text)
}

var sensitive networkCredentialMatcher

func (v *Monitor) detail(text string) string {
	if v.Private || sensitive.MatchString(text) {
		return ""
	}
	return strings.TrimSpace(text)
}
