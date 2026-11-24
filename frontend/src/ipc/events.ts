import { events } from '../mygo';
import type {
  AccountInfo,
  AccountWakeProgress,
  ActiveSessionNodeState,
  ActivityLog,
  AppConfig,
  ClaudeScreeningProgress,
  HostCDPStatus,
  HostStatusEvent,
  OAuthCompletedEvent,
  ProxyStatusEvent,
  QuotaRefreshState,
  QuotaUpdateEvent,
  TopologyEvent,
  UpdateCheckResult,
  UpdateDownloadState,
  UpstreamHealthStatus,
} from '../types/ipc';

export type EventCallback<T = unknown> = (data: T) => void;

type MyGoEventKey = keyof typeof events;

const DEFAULT_HOST_EMAILS: Record<string, string> = {
  ide: '',
  app: '',
  cli: '',
  vscode: '',
  app_cli: '',
};

/**
 * 统一事件绑定工厂：保留既有异常降级与无事件对象时的安全空释放语义。
 */
function bindEvent<TRaw, TOut = TRaw>(
  key: MyGoEventKey,
  callback: EventCallback<TOut>,
  transform?: (raw: TRaw) => TOut,
): () => void {
  try {
    const channel = events?.[key] as { on?: (cb: (payload: TRaw) => void) => () => void } | undefined;
    if (channel?.on) {
      return channel.on((payload) => {
        callback(transform ? transform(payload) : (payload as unknown as TOut));
      });
    }
    return () => {};
  } catch (e) {
    console.warn(`[Events] Failed to bind ${String(key)}:`, e);
    return () => {};
  }
}

/**
 * 强类型 MyGo 桌面事件监听器 (StudioEvents)
 */
export const StudioEvents = {
  onTopologyEvent: (cb: EventCallback<TopologyEvent>) => bindEvent('topologyEvent', cb),
  onActiveSessions: (cb: EventCallback<ActiveSessionNodeState[]>) => bindEvent('activeSessionsEvent', cb),
  onQuotaUpdated: (cb: EventCallback<QuotaUpdateEvent>) => bindEvent('accountQuotaUpdated', cb),
  onQuotaRefreshState: (cb: EventCallback<QuotaRefreshState>) => bindEvent('quotaRefreshState', cb),
  onAccountListUpdated: (cb: EventCallback<AccountInfo[]>) =>
    bindEvent<AccountInfo[] | null | undefined, AccountInfo[]>('accountListUpdated', cb, (list) => list ?? []),
  onProxyStatusChanged: (cb: EventCallback<ProxyStatusEvent>) => bindEvent('proxyStatusChanged', cb),
  onHostStatusChanged: (cb: EventCallback<HostStatusEvent>) => bindEvent('hostStatusChanged', cb),
  onHostActiveEmailsChanged: (cb: EventCallback<Record<string, string>>) =>
    bindEvent<Record<string, string> | null | undefined, Record<string, string>>(
      'hostActiveEmailsChanged',
      cb,
      (evt) => evt || { ...DEFAULT_HOST_EMAILS },
    ),
  onActivityLogAppended: (cb: EventCallback<ActivityLog>) => bindEvent('activityLogRecorded', cb),
  onConfigUpdated: (cb: EventCallback<AppConfig>) => bindEvent('configUpdated', cb),
  onModelCatalogUpdated: (cb: EventCallback<Record<string, unknown>>) => bindEvent('modelCatalogUpdated', cb),
  onUpdateAvailable: (cb: EventCallback<UpdateCheckResult>) => bindEvent('updateAvailable', cb),
  onUpdateDownloadProgress: (cb: EventCallback<UpdateDownloadState>) => bindEvent('updateDownloadProgress', cb),
  onClaudeScreeningProgress: (cb: EventCallback<ClaudeScreeningProgress>) => bindEvent('claudeScreeningProgress', cb),
  onAccountWakeProgress: (cb: EventCallback<AccountWakeProgress>) => bindEvent('accountWakeProgress', cb),
  onAccountPoolServingChanged: (cb: EventCallback<boolean>) => bindEvent('accountPoolServingChanged', cb),
  onOAuthCompleted: (cb: EventCallback<OAuthCompletedEvent>) => bindEvent('oauthCompletedEvent', cb),
  onOpenRelayConfigDialog: (cb: EventCallback<string>) =>
    bindEvent<string | null | undefined, string>('openRelayConfigDialog', cb, (mode) => mode ?? ''),
  onOpenUpdateDialog: (cb: EventCallback<boolean>) =>
    bindEvent<unknown, boolean>('openUpdateDialog', cb, (open) => Boolean(open)),
  onHostCDPStatusChanged: (cb: EventCallback<HostCDPStatus[]>) =>
    bindEvent<HostCDPStatus[] | null | undefined, HostCDPStatus[]>('hostCdpStatusChanged', cb, (list) =>
      Array.isArray(list) ? list : [],
    ),
  onUpstreamHealthChanged: (cb: EventCallback<UpstreamHealthStatus>) =>
    bindEvent('upstreamHealthChanged', cb),
};
