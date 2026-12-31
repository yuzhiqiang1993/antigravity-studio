package service

import (
	"context"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// EventBus 向原生视图发布进程内通知，并驱动托盘状态更新。
type EventBus struct {
	mu               sync.RWMutex
	nextSubID        uint64
	trayListeners    map[uint64]func()
	desktop          []*DesktopEvents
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

func (eb *EventBus) changed(name string) {
	eb.notifyDesktop(func(sub *DesktopEvents) {
		if sub.Changed != nil {
			sub.Changed(name)
		}
	})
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

// EmitActiveSessions 仅在菜单栏计数变化时刷新托盘，避免 TPS 和时延更新触发重算。
func (eb *EventBus) EmitActiveSessions(sessions []model.ActiveSessionNodeState) {
	eb.notifyDesktop(func(sub *DesktopEvents) {
		if sub.Sessions != nil {
			sub.Sessions(sessions)
		}
	})
	eb.changed("active_sessions_event")
	inFlight := int64(model.TrayTitleSessionCount(sessions))
	if eb != nil && eb.lastTrayInFlight.Swap(inFlight) != inFlight {
		eb.notifyTrayListeners()
	}
}

func (eb *EventBus) EmitHostActiveEmailsChanged(emails map[string]string) {
	eb.changed("host_active_emails_changed")
}

func (eb *EventBus) EmitClaudeScreeningProgress(progress auth.ClaudeScreeningProgress) {
	eb.changed("claude_screening_progress")
}

func (eb *EventBus) EmitCatalogSource(count int, source string) {
	eb.changed("model_catalog_updated")
}

func (eb *EventBus) EmitCatalogSync(count int, projectID, host string) {
	eb.changed("model_catalog_updated")
}

// EmitAccountWakeProgress 向主窗口派发账号批量唤醒实时进度。
func (eb *EventBus) EmitAccountWakeProgress(progress model.AccountWakeProgress) {
	eb.changed("account_wake_progress")
}

// EmitTopologyEvent 派发请求转发、思考与流式传输的拓扑光缆飞行事件
func (eb *EventBus) EmitTopologyEvent(event model.TopologyEvent) {
	eb.notifyDesktop(func(sub *DesktopEvents) {
		if sub.Topology != nil {
			sub.Topology(event)
		}
	})
	eb.changed("topology_event")
}

// EmitQuotaUpdated 派发账号配额刷新与倒计时更新事件
func (eb *EventBus) EmitQuotaUpdated(event model.QuotaUpdateEvent) {
	eb.changed("account_quota_updated")
	eb.notifyTrayListeners()
}

// EmitQuotaRefreshState 保留既有调用签名。窗口在收到通知后读取当前状态。
func (eb *EventBus) EmitQuotaRefreshState(_ model.QuotaRefreshState) {
	eb.NotifyQuotaRefreshState()
}

// NotifyQuotaRefreshState 通知桌面和托盘刷新开始或结束。
func (eb *EventBus) NotifyQuotaRefreshState() {
	eb.changed("quota_refresh_state")
	eb.notifyTrayListeners()
}

// EmitAccountListChanged 保留已有调用签名，账号数据不随通知传递。
func (eb *EventBus) EmitAccountListChanged(_ []model.AccountInfo) {
	eb.NotifyAccountListChanged()
}

// NotifyAccountListChanged 通知界面按需重读账号列表。
func (eb *EventBus) NotifyAccountListChanged() {
	eb.changed("account_list_updated")
	eb.notifyTrayListeners()
}

// EmitProxyStatusChanged 派发本地反向代理端口、服务启动/停止事件
func (eb *EventBus) EmitProxyStatusChanged(event model.ProxyStatusEvent) {
	eb.changed("proxy_status_changed")
	eb.notifyTrayListeners()
}

// EmitHostStatusChanged 派发宿主进程、环境变量接管状态事件
func (eb *EventBus) EmitHostStatusChanged(event model.HostStatusEvent) {
	eb.changed("host_status_changed")
}

// EmitActivityLogRecord 派发实时日志产生事件
func (eb *EventBus) EmitActivityLogRecord(log model.ActivityLog) {
	eb.notifyDesktop(func(sub *DesktopEvents) {
		if sub.Activity != nil {
			sub.Activity(log)
		}
	})
	eb.changed("activity_log_recorded")
	eb.notifyTrayListeners()
}

// EmitUpdateAvailable 派发版本更新提醒事件
func (eb *EventBus) EmitUpdateAvailable(result model.UpdateCheckResult) {
	eb.changed("update_available")
}

// EmitUpdateDownloadProgress 派发更新包下载状态，供 About/UpdateDialog 渲染。
func (eb *EventBus) EmitUpdateDownloadProgress(state model.UpdateDownloadState) {
	eb.changed("update_download_progress")
}

// EmitConfigChanged 保留既有调用签名，配置内容不随通知传递。
func (eb *EventBus) EmitConfigChanged(_ model.AppConfig) {
	eb.NotifyConfigChanged()
}

// NotifyConfigChanged 通知界面重读最新配置。
func (eb *EventBus) NotifyConfigChanged() {
	eb.changed("config_updated")
	eb.notifyTrayListeners()
}

// EmitOAuthCompleted 通知界面授权已完成，不传递账号数据。
func (eb *EventBus) EmitOAuthCompleted(event model.OAuthCompletedEvent) {
	eb.changed("oauth_completed_event")
	eb.notifyTrayListeners()
}

// EmitAccountPoolServingChanged 派发调度池代跑服务接力状态变更事件
func (eb *EventBus) EmitAccountPoolServingChanged() {
	eb.changed("account_pool_serving_changed")
	eb.notifyTrayListeners()
}

// EmitOpenUpdateDialog 通知主窗口直接打开版本更新详情弹窗。
func (eb *EventBus) EmitOpenUpdateDialog() {
	eb.changed("open_update_dialog")
}

// EmitHostCDPStatusChanged 派发宿主 CDP 注入状态变更事件。
func (eb *EventBus) EmitHostCDPStatusChanged(statuses []model.HostCDPStatus) {
	eb.changed("host_cdp_status_changed")
}

// EmitUpstreamHealthChanged 派发上游代理节点与官方模型目录健康态变化事件。
func (eb *EventBus) EmitUpstreamHealthChanged(status model.UpstreamHealthStatus) {
	eb.changed("upstream_health_changed")
}

// EmitExternalControlAction 派发外部 AI / CLI 通过本地控制面完成写操作后的轻量提示事件。
func (eb *EventBus) EmitExternalControlAction(event model.ExternalControlActionEvent) {
	eb.notifyDesktop(func(sub *DesktopEvents) {
		if sub.ControlSummary != nil && event.Summary != "" {
			sub.ControlSummary(event.Summary)
		}
	})
	eb.changed("external_control_action")
}

// EmitThemesUpdated 派发主题库安装、卸载或导出后的刷新通知事件。
func (eb *EventBus) EmitThemesUpdated() {
	eb.changed("themes_updated")
}

// EmitGlobalShortcutsChanged 派发桌面全局快捷键注册状态变化（如 Wayland Portal 异步绑定或冲突更新）。
func (eb *EventBus) EmitGlobalShortcutsChanged() {
	eb.changed("global_shortcuts_updated")
	eb.notifyTrayListeners()
}

// EmitSessionDeleteProgress 向主窗口派发会话单条或批量删除实时进度。
func (eb *EventBus) EmitSessionDeleteProgress(progress model.SessionDeleteProgress) {
	eb.notifyDesktop(func(sub *DesktopEvents) {
		if sub.SessionDelete != nil {
			sub.SessionDelete(progress)
		}
	})
	eb.changed("session_delete_progress")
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
	eb.changed("desktop_refresh")
}

// NotifyDesktopPreferencesChanged 通知可见窗口按最新持久化偏好刷新。
func NotifyDesktopPreferencesChanged(s *StudioService) {
	if s != nil && s.eventBus != nil {
		s.eventBus.changed("desktop_preferences_updated")
	}
}

// NotifyPrivacyChanged 仅告知其他原生窗口重读内存中的隐私开关。
func (eb *EventBus) NotifyPrivacyChanged() {
	eb.changed("privacy_changed")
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
