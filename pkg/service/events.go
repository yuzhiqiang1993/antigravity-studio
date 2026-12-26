package service

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/egoist/mygo"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/accountmgr"
)

// MyGo 强类型桌面事件通道声明
var (
	MyGoEventTopology                  = mygo.NewEvent[model.TopologyEvent]("topology_event")
	MyGoEventActiveSessions            = mygo.NewEvent[[]model.ActiveSessionNodeState]("active_sessions_event")
	MyGoEventAccountQuotaUpdate        = mygo.NewEvent[model.QuotaUpdateEvent]("account_quota_updated")
	MyGoEventQuotaRefreshState         = mygo.NewEvent[model.QuotaRefreshState]("quota_refresh_state")
	MyGoEventAccountListUpdate         = mygo.NewEvent[[]model.AccountInfo]("account_list_updated")
	MyGoEventProxyStatusChanged        = mygo.NewEvent[model.ProxyStatusEvent]("proxy_status_changed")
	MyGoEventHostStatusChanged         = mygo.NewEvent[model.HostStatusEvent]("host_status_changed")
	MyGoEventHostActiveEmailsChanged   = mygo.NewEvent[map[string]string]("host_active_emails_changed")
	MyGoEventActivityLogRecord         = mygo.NewEvent[model.ActivityLog]("activity_log_recorded")
	MyGoEventUpdateAvailable           = mygo.NewEvent[model.UpdateCheckResult]("update_available")
	MyGoEventUpdateDownloadProgress    = mygo.NewEvent[model.UpdateDownloadState]("update_download_progress")
	MyGoEventModelCatalogUpdate        = mygo.NewEvent[map[string]json.RawMessage]("model_catalog_updated")
	MyGoEventConfigChanged             = mygo.NewEvent[model.AppConfig]("config_updated")
	MyGoEventOAuthCompleted            = mygo.NewEvent[model.OAuthCompletedEvent]("oauth_completed_event")
	MyGoEventClaudeScreeningProgress   = mygo.NewEvent[auth.ClaudeScreeningProgress]("claude_screening_progress")
	MyGoEventAccountWakeProgress       = mygo.NewEvent[model.AccountWakeProgress]("account_wake_progress")
	MyGoEventNodeCheckProgress         = mygo.NewEvent[model.NodeCheckSnapshot]("node_check_progress")
	MyGoEventAccountPoolServingChanged = mygo.NewEvent[bool]("account_pool_serving_changed")
	MyGoEventOpenUpdateDialog          = mygo.NewEvent[bool]("open_update_dialog")
	MyGoEventHostCDPStatusChanged      = mygo.NewEvent[[]model.HostCDPStatus]("host_cdp_status_changed")
	MyGoEventUpstreamHealthChanged     = mygo.NewEvent[model.UpstreamHealthStatus]("upstream_health_changed")
	MyGoEventExternalControlAction     = mygo.NewEvent[model.ExternalControlActionEvent]("external_control_action")
	MyGoEventThemesUpdated             = mygo.NewEvent[bool]("themes_updated")
	MyGoEventSessionDeleteProgress     = mygo.NewEvent[model.SessionDeleteProgress]("session_delete_progress")
)

// EventBus 统一事件广播总线，按窗口可见性向前端页面派发事件，并驱动进程内托盘状态更新。
type EventBus struct {
	mu               sync.RWMutex
	nextSubID        uint64
	trayListeners    map[uint64]func()
	desktop          []*DesktopEvents
	visibleWindowsFn func() []*mygo.Window
	mainWindowFn     func() *mygo.Window
	lastTrayInFlight atomic.Int64
}

// NewEventBus 创建事件总线实例
func NewEventBus() *EventBus {
	eb := &EventBus{
		trayListeners: make(map[uint64]func()),
	}
	eb.lastTrayInFlight.Store(-1)
	return eb
}

// SetWindowTargetResolver 注入当前可见窗口与主窗口解析器。
// 注入后常规事件仅派发至当前可见窗口，避免向隐藏窗口注入 JS 引发反复唤醒与挂起；
// 未注入时自动回退至 Broadcast，保持单元测试与无桌面宿主环境兼容。
func (eb *EventBus) SetWindowTargetResolver(visibleFn func() []*mygo.Window, mainFn func() *mygo.Window) {
	if eb == nil {
		return
	}
	eb.mu.Lock()
	eb.visibleWindowsFn = visibleFn
	eb.mainWindowFn = mainFn
	eb.mu.Unlock()
}

// 与派发策略一起约束载荷类型，避免登录和筛查进度误发到所有可见窗口。
type mainWindowPayload interface {
	auth.ClaudeScreeningProgress | model.AccountWakeProgress | model.NodeCheckSnapshot | model.OAuthCompletedEvent | model.SessionDeleteProgress | bool
}
type visibleWindowPayload interface {
	[]model.ActiveSessionNodeState | map[string]string | map[string]json.RawMessage | model.TopologyEvent |
		model.QuotaUpdateEvent | model.QuotaRefreshState | []model.AccountInfo | model.ProxyStatusEvent | model.HostStatusEvent |
		model.ActivityLog | model.UpdateCheckResult | model.UpdateDownloadState | model.AppConfig | bool | []model.HostCDPStatus |
		model.UpstreamHealthStatus | model.ExternalControlActionEvent
}

func emitToVisibleWindows[T visibleWindowPayload](eb *EventBus, event *mygo.Event[T], payload T) {
	emitToWindows(eb, event, payload, func(eb *EventBus) func() []*mygo.Window {
		return eb.visibleWindowsFn
	})
}

func emitToMainWindow[T mainWindowPayload](eb *EventBus, event *mygo.Event[T], payload T) {
	emitToWindows(eb, event, payload, func(eb *EventBus) func() []*mygo.Window {
		resolve := eb.mainWindowFn
		if resolve == nil {
			return nil
		}
		return func() []*mygo.Window {
			if window := resolve(); window != nil {
				return []*mygo.Window{window}
			}
			return nil
		}
	})
}

func emitToWindows[T visibleWindowPayload | mainWindowPayload](
	eb *EventBus,
	event *mygo.Event[T],
	payload T,
	resolver func(*EventBus) func() []*mygo.Window,
) {
	if event == nil {
		return
	}
	eb.notifyDesktop(func(sub *DesktopEvents) {
		if sub.Changed != nil {
			sub.Changed(event.Name())
		}
	})
	var resolve func() []*mygo.Window
	if eb != nil {
		eb.mu.RLock()
		resolve = resolver(eb)
		eb.mu.RUnlock()
	}
	if resolve == nil {
		_ = event.Broadcast(payload)
		return
	}
	for _, window := range resolve() {
		if window != nil && !window.IsDestroyed() && window.Page() != nil {
			_ = event.Emit(window, payload)
		}
	}
}

// SubscribeTrayState 注册进程内系统托盘状态观察者，返回幂等退订闭包。
func (eb *EventBus) SubscribeTrayState(fn func()) func() {
	if eb == nil || fn == nil {
		return func() {}
	}
	eb.mu.Lock()
	if eb.trayListeners == nil {
		eb.trayListeners = make(map[uint64]func())
	}
	eb.nextSubID++
	id := eb.nextSubID
	eb.trayListeners[id] = fn
	eb.mu.Unlock()

	var once sync.Once
	return func() {
		once.Do(func() {
			eb.mu.Lock()
			delete(eb.trayListeners, id)
			eb.mu.Unlock()
		})
	}
}

func (eb *EventBus) notifyTrayListeners() {
	if eb == nil {
		return
	}
	eb.mu.RLock()
	if len(eb.trayListeners) == 0 {
		eb.mu.RUnlock()
		return
	}
	listeners := make([]func(), 0, len(eb.trayListeners))
	for _, fn := range eb.trayListeners {
		if fn != nil {
			listeners = append(listeners, fn)
		}
	}
	eb.mu.RUnlock()

	for _, fn := range listeners {
		fn()
	}
}

// EmitActiveSessions 仅在网关在途会话数量变化时刷新托盘，避免 TPS 和时延更新触发重算。
func (eb *EventBus) EmitActiveSessions(sessions []model.ActiveSessionNodeState) {
	eb.notifyDesktop(func(sub *DesktopEvents) {
		if sub.Sessions != nil {
			sub.Sessions(sessions)
		}
	})
	emitToVisibleWindows(eb, MyGoEventActiveSessions, sessions)
	var inFlight int64
	for i := range sessions {
		sess := &sessions[i]
		if !sess.IsRetiring && sess.ActionKind != "local_tool" && !strings.HasPrefix(sess.RequestID, "local_step_") {
			inFlight++
		}
	}
	if eb != nil && eb.lastTrayInFlight.Swap(inFlight) != inFlight {
		eb.notifyTrayListeners()
	}
}

func (eb *EventBus) EmitHostActiveEmailsChanged(emails map[string]string) {
	emitToVisibleWindows(eb, MyGoEventHostActiveEmailsChanged, emails)
}

func (eb *EventBus) EmitClaudeScreeningProgress(progress auth.ClaudeScreeningProgress) {
	emitToMainWindow(eb, MyGoEventClaudeScreeningProgress, progress)
}

// 旧绑定对目录事件使用开放对象。缓存命中和在线同步分别保留原来的字段集合。
func (eb *EventBus) EmitCatalogSource(count int, source string) {
	emitToVisibleWindows(eb, MyGoEventModelCatalogUpdate, map[string]json.RawMessage{"count": jsonwire.Scalar(count), "source": jsonwire.Scalar(source)})
}

func (eb *EventBus) EmitCatalogSync(count int, projectID, host string) {
	emitToVisibleWindows(eb, MyGoEventModelCatalogUpdate, map[string]json.RawMessage{"count": jsonwire.Scalar(count), "project_id": jsonwire.Scalar(projectID), "host": jsonwire.Scalar(host)})
}

// EmitAccountWakeProgress 向主窗口派发账号批量唤醒实时进度。
func (eb *EventBus) EmitAccountWakeProgress(progress model.AccountWakeProgress) {
	emitToMainWindow(eb, MyGoEventAccountWakeProgress, progress)
}

// EmitTopologyEvent 派发请求转发、思考与流式传输的拓扑光缆飞行事件
func (eb *EventBus) EmitTopologyEvent(event model.TopologyEvent) {
	eb.notifyDesktop(func(sub *DesktopEvents) {
		if sub.Topology != nil {
			sub.Topology(event)
		}
	})
	emitToVisibleWindows(eb, MyGoEventTopology, event)
}

// EmitQuotaUpdated 派发账号配额刷新与倒计时更新事件
func (eb *EventBus) EmitQuotaUpdated(event model.QuotaUpdateEvent) {
	emitToVisibleWindows(eb, MyGoEventAccountQuotaUpdate, event)
	eb.notifyTrayListeners()
}

// EmitQuotaRefreshState 派发刷新开始与结束，包括失败后的下一次调度时间。
func (eb *EventBus) EmitQuotaRefreshState(state model.QuotaRefreshState) {
	emitToVisibleWindows(eb, MyGoEventQuotaRefreshState, state)
	eb.notifyTrayListeners()
}

// EmitAccountListChanged 派发脱敏账号列表及当前凭据可用性，不修改输入账号。
func (eb *EventBus) EmitAccountListChanged(accounts []model.AccountInfo) {
	emitToVisibleWindows(eb, MyGoEventAccountListUpdate, accountmgr.ListForIPC(accounts))
	eb.notifyTrayListeners()
}

// EmitProxyStatusChanged 派发本地反向代理端口、服务启动/停止事件
func (eb *EventBus) EmitProxyStatusChanged(event model.ProxyStatusEvent) {
	emitToVisibleWindows(eb, MyGoEventProxyStatusChanged, event)
	eb.notifyTrayListeners()
}

// EmitHostStatusChanged 派发宿主进程、环境变量接管状态事件
func (eb *EventBus) EmitHostStatusChanged(event model.HostStatusEvent) {
	emitToVisibleWindows(eb, MyGoEventHostStatusChanged, event)
}

// EmitActivityLogRecord 派发实时日志产生事件
func (eb *EventBus) EmitActivityLogRecord(log model.ActivityLog) {
	eb.notifyDesktop(func(sub *DesktopEvents) {
		if sub.Activity != nil {
			sub.Activity(log)
		}
	})
	emitToVisibleWindows(eb, MyGoEventActivityLogRecord, log)
	eb.notifyTrayListeners()
}

// EmitUpdateAvailable 派发版本更新提醒事件
func (eb *EventBus) EmitUpdateAvailable(result model.UpdateCheckResult) {
	emitToVisibleWindows(eb, MyGoEventUpdateAvailable, result)
}

// EmitUpdateDownloadProgress 派发更新包下载状态，供 About/UpdateDialog 渲染。
func (eb *EventBus) EmitUpdateDownloadProgress(state model.UpdateDownloadState) {
	emitToVisibleWindows(eb, MyGoEventUpdateDownloadProgress, state)
}

// EmitConfigChanged 派发系统配置全量更新事件
func (eb *EventBus) EmitConfigChanged(cfg model.AppConfig) {
	emitToVisibleWindows(eb, MyGoEventConfigChanged, cfg)
	eb.notifyTrayListeners()
}

// EmitOAuthCompleted 向主窗口派发 Google OAuth 授权完成事件，账号沿用 IPC 脱敏投影。
func (eb *EventBus) EmitOAuthCompleted(event model.OAuthCompletedEvent) {
	if event.Account != nil {
		account := accountmgr.ForIPC(*event.Account)
		event.Account = &account
	}
	emitToMainWindow(eb, MyGoEventOAuthCompleted, event)
	eb.notifyTrayListeners()
}

// EmitAccountPoolServingChanged 派发调度池代跑服务接力状态变更事件
func (eb *EventBus) EmitAccountPoolServingChanged() {
	emitToVisibleWindows(eb, MyGoEventAccountPoolServingChanged, true)
	eb.notifyTrayListeners()
}

// EmitOpenUpdateDialog 通知主窗口直接打开版本更新详情弹窗。
func (eb *EventBus) EmitOpenUpdateDialog() {
	emitToMainWindow(eb, MyGoEventOpenUpdateDialog, true)
}

// EmitHostCDPStatusChanged 派发宿主 CDP 注入状态变更事件。
func (eb *EventBus) EmitHostCDPStatusChanged(statuses []model.HostCDPStatus) {
	if statuses == nil {
		statuses = []model.HostCDPStatus{}
	}
	emitToVisibleWindows(eb, MyGoEventHostCDPStatusChanged, statuses)
}

// EmitUpstreamHealthChanged 派发上游代理节点与官方模型目录健康态变化事件。
func (eb *EventBus) EmitUpstreamHealthChanged(status model.UpstreamHealthStatus) {
	emitToVisibleWindows(eb, MyGoEventUpstreamHealthChanged, status)
}

// EmitExternalControlAction 派发外部 AI / CLI 通过本地控制面完成写操作后的轻量提示事件。
func (eb *EventBus) EmitExternalControlAction(event model.ExternalControlActionEvent) {
	eb.notifyDesktop(func(sub *DesktopEvents) {
		if sub.ControlSummary != nil && event.Summary != "" {
			sub.ControlSummary(event.Summary)
		}
	})
	emitToVisibleWindows(eb, MyGoEventExternalControlAction, event)
}

// EmitThemesUpdated 派发主题库安装、卸载或导出后的刷新通知事件。
func (eb *EventBus) EmitThemesUpdated() {
	emitToVisibleWindows(eb, MyGoEventThemesUpdated, true)
}

// EmitSessionDeleteProgress 向主窗口派发会话单条或批量删除实时进度。
func (eb *EventBus) EmitSessionDeleteProgress(progress model.SessionDeleteProgress) {
	eb.notifyDesktop(func(sub *DesktopEvents) {
		if sub.SessionDelete != nil {
			sub.SessionDelete(progress)
		}
	})
	emitToMainWindow(eb, MyGoEventSessionDeleteProgress, progress)
}

// DesktopEvents 给原生视图发送更新通知。高频流直接共享只读快照，不经 JSON 往返。
type DesktopEvents struct {
	ControlSummary func(string)
	SessionDelete  func(model.SessionDeleteProgress)
	Changed        func(string)
	Sessions       func([]model.ActiveSessionNodeState)
	Activity       func(model.ActivityLog)
	Topology       func(model.TopologyEvent)
}

// SubscribeDesktop 随视图挂载、卸载。回调只向窗口投递任务，不在业务线程执行界面逻辑。
func (eb *EventBus) SubscribeDesktop(sub DesktopEvents) func() {
	if eb == nil {
		return func() {}
	}
	// 广播远多于切页。只在订阅变化时复制，业务线程取不可变快照后在锁外调用。
	eb.mu.Lock()
	eb.desktop = append(slices.Clip(eb.desktop), &sub)
	eb.mu.Unlock()
	return sync.OnceFunc(func() {
		eb.mu.Lock()
		if i := slices.Index(eb.desktop, &sub); i >= 0 {
			eb.desktop = slices.Delete(slices.Clone(eb.desktop), i, i+1)
		}
		eb.mu.Unlock()
	})
}

func (eb *EventBus) notifyDesktop(send func(*DesktopEvents)) {
	if eb == nil {
		return
	}
	eb.mu.RLock()
	listeners := eb.desktop
	eb.mu.RUnlock()
	for _, sub := range listeners {
		send(sub)
	}
}

// NotifyDesktopRefresh 通知可见的原生视图重新读取本地状态。
func (eb *EventBus) NotifyDesktopRefresh() {
	eb.notifyDesktop(func(sub *DesktopEvents) {
		if sub.Changed != nil {
			sub.Changed("desktop_refresh")
		}
	})
}

// NotifyPrivacyChanged 仅告知其他原生窗口重读内存中的隐私开关。
func (eb *EventBus) NotifyPrivacyChanged() {
	eb.notifyDesktop(func(sub *DesktopEvents) {
		if sub.Changed != nil {
			sub.Changed("privacy_changed")
		}
	})
}

// RunDesktopTask 将视图工作纳入服务退出等待，窗口卸载后不再启动排队的调用。
func RunDesktopTask(s *StudioService, ctx context.Context, work func()) bool {
	if s == nil || ctx.Err() != nil {
		return false
	}
	return s.lifecycle.Spawn(false, true, func(owner context.Context) {
		if ctx.Err() == nil && owner.Err() == nil {
			work()
		}
	})
}
