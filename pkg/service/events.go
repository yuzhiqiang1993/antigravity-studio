package service

import (
	"sync"

	"github.com/egoist/mygo"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// 常量定义，保持兼容
const (
	EventTopology                = "topology_event"
	EventAccountQuotaUpdate      = "account_quota_updated"
	EventAccountListUpdate       = "account_list_updated"
	EventProxyStatusChanged      = "proxy_status_changed"
	EventHostStatusChanged       = "host_status_changed"
	EventHostActiveEmailsChanged = "host_active_emails_changed"
	EventActivityLogRecord       = "activity_log_recorded"
	EventUpdateAvailable         = "update_available"
	EventUpdateDownloadProgress  = "update_download_progress"
	EventModelCatalogUpdate      = "model_catalog_updated"
	EventOAuthCompleted          = "oauth_completed_event"
	EventClaudeScreeningProgress = "claude_screening_progress"
	EventAccountWakeProgress     = "account_wake_progress"
	EventAccountPoolServingChanged = "account_pool_serving_changed"
)

// MyGo 强类型桌面事件通道声明
var (
	MyGoEventTopology                = mygo.NewEvent[model.TopologyEvent]("topology_event")
	MyGoEventActiveSessions          = mygo.NewEvent[[]model.ActiveSessionNodeState]("active_sessions_event")
	MyGoEventAccountQuotaUpdate      = mygo.NewEvent[model.QuotaUpdateEvent]("account_quota_updated")
	MyGoEventAccountListUpdate       = mygo.NewEvent[[]model.AccountInfo]("account_list_updated")
	MyGoEventProxyStatusChanged      = mygo.NewEvent[model.ProxyStatusEvent]("proxy_status_changed")
	MyGoEventHostStatusChanged       = mygo.NewEvent[model.HostStatusEvent]("host_status_changed")
	MyGoEventHostActiveEmailsChanged = mygo.NewEvent[map[string]string]("host_active_emails_changed")
	MyGoEventActivityLogRecord       = mygo.NewEvent[model.ActivityLog]("activity_log_recorded")
	MyGoEventUpdateAvailable         = mygo.NewEvent[model.UpdateInfo]("update_available")
	MyGoEventUpdateDownloadProgress  = mygo.NewEvent[model.UpdateDownloadState]("update_download_progress")
	MyGoEventModelCatalogUpdate      = mygo.NewEvent[map[string]any]("model_catalog_updated")
	MyGoEventConfigChanged           = mygo.NewEvent[model.AppConfig]("config_updated")
	MyGoEventOAuthCompleted          = mygo.NewEvent[model.OAuthCompletedEvent]("oauth_completed_event")
	MyGoEventClaudeScreeningProgress = mygo.NewEvent[auth.ClaudeScreeningProgress]("claude_screening_progress")
	MyGoEventAccountWakeProgress     = mygo.NewEvent[model.AccountWakeProgress]("account_wake_progress")
	MyGoEventAccountPoolServingChanged = mygo.NewEvent[bool]("account_pool_serving_changed")
)

// EventBus 统一事件广播总线，通过 MyGo 的 Broadcast 方法向所有连接的前端页面广播
type EventBus struct {
	mu         sync.RWMutex
	quotaHooks []func(event model.QuotaUpdateEvent)
}

// NewEventBus 创建事件总线实例
func NewEventBus() *EventBus {
	return &EventBus{}
}

// RegisterQuotaUpdatedHook 注册内部配额更新回调（对齐 CMP 响应式监听）
func (eb *EventBus) RegisterQuotaUpdatedHook(hook func(event model.QuotaUpdateEvent)) {
	if hook == nil {
		return
	}
	eb.mu.Lock()
	defer eb.mu.Unlock()
	eb.quotaHooks = append(eb.quotaHooks, hook)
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

// EmitClaudeScreeningProgress 广播 Claude 筛查实时进度
func (eb *EventBus) EmitClaudeScreeningProgress(progress auth.ClaudeScreeningProgress) {
	_ = MyGoEventClaudeScreeningProgress.Broadcast(progress)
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
	eb.mu.RLock()
	hooks := make([]func(event model.QuotaUpdateEvent), len(eb.quotaHooks))
	copy(hooks, eb.quotaHooks)
	eb.mu.RUnlock()
	for _, h := range hooks {
		h(event)
	}
}

// EmitAccountListChanged 广播账号列表更新事件
func (eb *EventBus) EmitAccountListChanged(accounts []model.AccountInfo) {
	_ = MyGoEventAccountListUpdate.Broadcast(accounts)
}

// EmitProxyStatusChanged 广播本地反向代理端口、服务启动/停止事件
func (eb *EventBus) EmitProxyStatusChanged(event model.ProxyStatusEvent) {
	_ = MyGoEventProxyStatusChanged.Broadcast(event)
}

// EmitHostStatusChanged 广播宿主进程、环境变量接管状态事件
func (eb *EventBus) EmitHostStatusChanged(event model.HostStatusEvent) {
	_ = MyGoEventHostStatusChanged.Broadcast(event)
}

// EmitActivityLogRecord 广播实时日志产生事件
func (eb *EventBus) EmitActivityLogRecord(log model.ActivityLog) {
	_ = MyGoEventActivityLogRecord.Broadcast(log)
}

// EmitActivityLogRecorded 兼容旧版方法签名
func (eb *EventBus) EmitActivityLogRecorded(log model.ActivityLog) {
	eb.EmitActivityLogRecord(log)
}

// SetApp 兼容旧版 Wails App 引用设置（MyGo 无需持有 app 实例，Broadcast 为全局无状态单例）
func (eb *EventBus) SetApp(app any) {}

// EmitUpdateAvailable 广播版本更新提醒事件
func (eb *EventBus) EmitUpdateAvailable(info model.UpdateInfo) {
	_ = MyGoEventUpdateAvailable.Broadcast(info)
}

// EmitUpdateDownloadProgress 广播更新包下载状态，供 About/UpdateDialog 渲染。
func (eb *EventBus) EmitUpdateDownloadProgress(state model.UpdateDownloadState) {
	_ = MyGoEventUpdateDownloadProgress.Broadcast(state)
}

// EmitModelCatalogUpdated 广播模型目录全量同步完成事件
func (eb *EventBus) EmitModelCatalogUpdated(catalog map[string]any) {
	_ = MyGoEventModelCatalogUpdate.Broadcast(catalog)
}

// EmitConfigChanged 广播系统配置全量更新事件
func (eb *EventBus) EmitConfigChanged(cfg model.AppConfig) {
	_ = MyGoEventConfigChanged.Broadcast(cfg)
}

// EmitOAuthCompleted 广播 Google OAuth 授权完成事件
func (eb *EventBus) EmitOAuthCompleted(event model.OAuthCompletedEvent) {
	_ = MyGoEventOAuthCompleted.Broadcast(event)
}

// EmitAccountPoolServingChanged 广播调度池代跑服务接力状态变更事件（1:1 对齐 CMP StateFlow 触发 UI 响应式重算）
func (eb *EventBus) EmitAccountPoolServingChanged() {
	_ = MyGoEventAccountPoolServingChanged.Broadcast(true)
}
