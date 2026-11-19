package service

import (
	"sync"

	"github.com/egoist/mygo"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// 常量定义，保持兼容
const (
	EventTopology                  = "topology_event"
	EventAccountQuotaUpdate        = "account_quota_updated"
	EventAccountListUpdate         = "account_list_updated"
	EventProxyStatusChanged        = "proxy_status_changed"
	EventHostStatusChanged         = "host_status_changed"
	EventHostActiveEmailsChanged   = "host_active_emails_changed"
	EventActivityLogRecord         = "activity_log_recorded"
	EventUpdateAvailable           = "update_available"
	EventUpdateDownloadProgress    = "update_download_progress"
	EventModelCatalogUpdate        = "model_catalog_updated"
	EventOAuthCompleted            = "oauth_completed_event"
	EventClaudeScreeningProgress   = "claude_screening_progress"
	EventAccountWakeProgress       = "account_wake_progress"
	EventAccountPoolServingChanged = "account_pool_serving_changed"
	EventOpenRelayConfigDialog     = "open_relay_config_dialog"
	EventOpenUpdateDialog          = "open_update_dialog"
	EventHostCDPStatusChanged      = "host_cdp_status_changed"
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
	MyGoEventModelCatalogUpdate        = mygo.NewEvent[map[string]any]("model_catalog_updated")
	MyGoEventConfigChanged             = mygo.NewEvent[model.AppConfig]("config_updated")
	MyGoEventOAuthCompleted            = mygo.NewEvent[model.OAuthCompletedEvent]("oauth_completed_event")
	MyGoEventClaudeScreeningProgress   = mygo.NewEvent[auth.ClaudeScreeningProgress]("claude_screening_progress")
	MyGoEventAccountWakeProgress       = mygo.NewEvent[model.AccountWakeProgress]("account_wake_progress")
	MyGoEventAccountPoolServingChanged = mygo.NewEvent[bool]("account_pool_serving_changed")
	MyGoEventOpenRelayConfigDialog     = mygo.NewEvent[string]("open_relay_config_dialog")
	MyGoEventOpenUpdateDialog          = mygo.NewEvent[bool]("open_update_dialog")
	MyGoEventHostCDPStatusChanged      = mygo.NewEvent[[]model.HostCDPStatus]("host_cdp_status_changed")
)

// EventBus 统一事件广播总线，通过 MyGo 的 Broadcast 方法向所有连接的前端页面广播
type EventBus struct {
	mu            sync.RWMutex
	nextSubID     uint64
	trayListeners map[uint64]func()
}

// NewEventBus 创建事件总线实例
func NewEventBus() *EventBus {
	return &EventBus{
		trayListeners: make(map[uint64]func()),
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

// Emit 兼容动态事件派发
func (eb *EventBus) Emit(eventName string, data any) {
	switch eventName {
	case EventModelCatalogUpdate:
		if m, ok := data.(map[string]any); ok {
			_ = MyGoEventModelCatalogUpdate.Broadcast(m)
		}
	case EventTopology:
		if sess, ok := data.([]model.ActiveSessionNodeState); ok {
			_ = MyGoEventActiveSessions.Broadcast(sess)
			eb.notifyTrayListeners()
		} else if top, ok := data.(model.TopologyEvent); ok {
			_ = MyGoEventTopology.Broadcast(top)
		}
	case EventHostActiveEmailsChanged:
		if emails, ok := data.(map[string]string); ok {
			_ = MyGoEventHostActiveEmailsChanged.Broadcast(emails)
		}
	case EventClaudeScreeningProgress:
		if prog, ok := data.(auth.ClaudeScreeningProgress); ok {
			_ = MyGoEventClaudeScreeningProgress.Broadcast(prog)
		}
	case EventAccountWakeProgress:
		if prog, ok := data.(model.AccountWakeProgress); ok {
			_ = MyGoEventAccountWakeProgress.Broadcast(prog)
		}
	}
}

// EmitAccountWakeProgress 广播账号批量唤醒实时进度。
func (eb *EventBus) EmitAccountWakeProgress(progress model.AccountWakeProgress) {
	_ = MyGoEventAccountWakeProgress.Broadcast(progress)
}

// EmitTopologyEvent 广播请求转发、思考与流式传输的拓扑光缆飞行事件
func (eb *EventBus) EmitTopologyEvent(event model.TopologyEvent) {
	_ = MyGoEventTopology.Broadcast(event)
}

// EmitQuotaUpdated 广播账号配额刷新与倒计时更新事件
func (eb *EventBus) EmitQuotaUpdated(event model.QuotaUpdateEvent) {
	_ = MyGoEventAccountQuotaUpdate.Broadcast(event)
	eb.notifyTrayListeners()
}

// EmitQuotaRefreshState 广播刷新开始与结束，包括失败后的下一次调度时间。
func (eb *EventBus) EmitQuotaRefreshState(state model.QuotaRefreshState) {
	_ = MyGoEventQuotaRefreshState.Broadcast(state)
	eb.notifyTrayListeners()
}

// EmitAccountListChanged 广播脱敏账号列表及当前凭据可用性，不修改输入账号。
func (eb *EventBus) EmitAccountListChanged(accounts []model.AccountInfo) {
	_ = MyGoEventAccountListUpdate.Broadcast(accountsForIPC(accounts))
	eb.notifyTrayListeners()
}

// EmitProxyStatusChanged 广播本地反向代理端口、服务启动/停止事件
func (eb *EventBus) EmitProxyStatusChanged(event model.ProxyStatusEvent) {
	_ = MyGoEventProxyStatusChanged.Broadcast(event)
	eb.notifyTrayListeners()
}

// EmitHostStatusChanged 广播宿主进程、环境变量接管状态事件
func (eb *EventBus) EmitHostStatusChanged(event model.HostStatusEvent) {
	_ = MyGoEventHostStatusChanged.Broadcast(event)
}

// EmitActivityLogRecord 广播实时日志产生事件
func (eb *EventBus) EmitActivityLogRecord(log model.ActivityLog) {
	_ = MyGoEventActivityLogRecord.Broadcast(log)
	eb.notifyTrayListeners()
}

// EmitUpdateAvailable 广播版本更新提醒事件
func (eb *EventBus) EmitUpdateAvailable(result model.UpdateCheckResult) {
	_ = MyGoEventUpdateAvailable.Broadcast(result)
}

// EmitUpdateDownloadProgress 广播更新包下载状态，供 About/UpdateDialog 渲染。
func (eb *EventBus) EmitUpdateDownloadProgress(state model.UpdateDownloadState) {
	_ = MyGoEventUpdateDownloadProgress.Broadcast(state)
}

// EmitConfigChanged 广播系统配置全量更新事件
func (eb *EventBus) EmitConfigChanged(cfg model.AppConfig) {
	_ = MyGoEventConfigChanged.Broadcast(cfg)
	eb.notifyTrayListeners()
}

// EmitOAuthCompleted 广播 Google OAuth 授权完成事件，账号沿用 IPC 脱敏投影。
func (eb *EventBus) EmitOAuthCompleted(event model.OAuthCompletedEvent) {
	if event.Account != nil {
		account := accountForIPC(*event.Account)
		event.Account = &account
	}
	_ = MyGoEventOAuthCompleted.Broadcast(event)
	eb.notifyTrayListeners()
}

// EmitAccountPoolServingChanged 广播调度池代跑服务接力状态变更事件（1:1 对齐 CMP StateFlow 触发 UI 响应式重算）
func (eb *EventBus) EmitAccountPoolServingChanged() {
	_ = MyGoEventAccountPoolServingChanged.Broadcast(true)
	eb.notifyTrayListeners()
}

// EmitOpenRelayConfigDialog 通知主窗口打开调度配置弹窗（可选目标标识，如 "model_dispatch"）。
func (eb *EventBus) EmitOpenRelayConfigDialog(targetMode string) {
	_ = MyGoEventOpenRelayConfigDialog.Broadcast(targetMode)
}

// EmitOpenUpdateDialog 通知主窗口直接打开版本更新详情弹窗。
func (eb *EventBus) EmitOpenUpdateDialog() {
	_ = MyGoEventOpenUpdateDialog.Broadcast(true)
}

// EmitHostCDPStatusChanged 广播宿主 CDP 注入状态变更事件。
func (eb *EventBus) EmitHostCDPStatusChanged(statuses []model.HostCDPStatus) {
	if statuses == nil {
		statuses = []model.HostCDPStatus{}
	}
	_ = MyGoEventHostCDPStatusChanged.Broadcast(statuses)
}
