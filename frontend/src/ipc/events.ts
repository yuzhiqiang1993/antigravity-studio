import type { GoEvent } from 'mygo-runtime';
import { events } from '../mygo';
import type {
  AccountInfo,
  AccountWakeProgress,
  ActiveSessionNodeState,
  ActivityLog,
  AppConfig,
  ClaudeScreeningProgress,
  ExternalControlActionEvent,
  HostCDPStatus,
  HostStatusEvent,
  NodeCheckSnapshot,
  OAuthCompletedEvent,
  ProxyStatusEvent,
  QuotaRefreshState,
  QuotaUpdateEvent,
  SessionDeleteProgress,
  UpdateCheckResult,
  UpdateDownloadState,
  UpstreamHealthStatus,
} from '../types/ipc';
import type { TopologyEventPayload } from '../types';

type EventCallback<T = unknown> = (data: T) => void;

const DEFAULT_HOST_EMAILS: Record<string, string> = {
  ide: '',
  app: '',
  cli: '',
  vscode: '',
  app_cli: '',
};

/** 绑定生成的类型化事件；缺失通道或注册失败时仍可安全释放。 */
function bindEvent<T>(channel: GoEvent<T> | undefined, callback: EventCallback<T>): () => void {
  try {
    if (channel?.on) return channel.on(callback);
  } catch (e) {
    console.warn(`[Events] Failed to bind ${channel?.name}:`, e);
  }
  return () => {};
}

export const StudioEvents = {
  onTopologyEvent: (cb: EventCallback<TopologyEventPayload>) => bindEvent(events?.topologyEvent, cb),
  onActiveSessions: (cb: EventCallback<ActiveSessionNodeState[]>) => bindEvent(events?.activeSessionsEvent, cb),
  onQuotaUpdated: (cb: EventCallback<QuotaUpdateEvent>) => bindEvent(events?.accountQuotaUpdated, cb),
  onQuotaRefreshState: (cb: EventCallback<QuotaRefreshState>) => bindEvent(events?.quotaRefreshState, cb),
  onAccountListUpdated: (cb: EventCallback<AccountInfo[]>) =>
    bindEvent(events?.accountListUpdated, (list) => cb(list ?? [])),
  onProxyStatusChanged: (cb: EventCallback<ProxyStatusEvent>) => bindEvent(events?.proxyStatusChanged, cb),
  onHostStatusChanged: (cb: EventCallback<HostStatusEvent>) => bindEvent(events?.hostStatusChanged, cb),
  onHostActiveEmailsChanged: (cb: EventCallback<Record<string, string>>) =>
    bindEvent(events?.hostActiveEmailsChanged, (evt) => cb(evt || { ...DEFAULT_HOST_EMAILS })),
  onActivityLogAppended: (cb: EventCallback<ActivityLog>) => bindEvent(events?.activityLogRecorded, cb),
  onConfigUpdated: (cb: EventCallback<AppConfig>) => bindEvent(events?.configUpdated, cb),
  onModelCatalogUpdated: (cb: EventCallback<Record<string, unknown>>) => bindEvent(events?.modelCatalogUpdated, cb),
  onUpdateAvailable: (cb: EventCallback<UpdateCheckResult>) => bindEvent(events?.updateAvailable, cb),
  onUpdateDownloadProgress: (cb: EventCallback<UpdateDownloadState>) => bindEvent(events?.updateDownloadProgress, cb),
  onClaudeScreeningProgress: (cb: EventCallback<ClaudeScreeningProgress>) => bindEvent(events?.claudeScreeningProgress, cb),
  onAccountWakeProgress: (cb: EventCallback<AccountWakeProgress>) => bindEvent(events?.accountWakeProgress, cb),
  onNodeCheckProgress: (cb: EventCallback<NodeCheckSnapshot>) => bindEvent(events?.nodeCheckProgress, cb),
  onAccountPoolServingChanged: (cb: EventCallback<boolean>) => bindEvent(events?.accountPoolServingChanged, cb),
  onOAuthCompleted: (cb: EventCallback<OAuthCompletedEvent>) => bindEvent(events?.oauthCompletedEvent, cb),
  onOpenUpdateDialog: (cb: EventCallback<boolean>) =>
    bindEvent(events?.openUpdateDialog, (open) => cb(Boolean(open))),
  onHostCDPStatusChanged: (cb: EventCallback<HostCDPStatus[]>) =>
    bindEvent(events?.hostCdpStatusChanged, (list) => cb(Array.isArray(list) ? list : [])),
  onUpstreamHealthChanged: (cb: EventCallback<UpstreamHealthStatus>) =>
    bindEvent(events?.upstreamHealthChanged, cb),
  onExternalControlAction: (cb: EventCallback<ExternalControlActionEvent>) =>
    bindEvent(events?.externalControlAction, cb),
  onThemesUpdated: (cb: EventCallback<boolean>) =>
    bindEvent(events?.themesUpdated, (updated) => cb(Boolean(updated))),
  onSessionDeleteProgress: (cb: EventCallback<SessionDeleteProgress>) =>
    bindEvent(events?.sessionDeleteProgress, cb),
};
