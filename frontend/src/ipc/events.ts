import { events } from '../mygo';
import type { TopologyEvent, ActivityLog, AccountInfo } from '../types';
import type { AccountWakeProgress, QuotaRefreshState, QuotaUpdateEvent, UpdateCheckResult } from '../mygo';

export type EventCallback<T = any> = (data: T) => void;

/**
 * 强类型 MyGo 桌面事件监听器 (StudioEvents)
 */
export const StudioEvents = {
  /**
   * 监听实时拓扑与在途会话流向事件
   */
  onTopologyEvent: (callback: EventCallback<TopologyEvent>): (() => void) => {
    try {
      if (events?.topologyEvent?.on) {
        return events.topologyEvent.on((event: any) => {
          callback(event);
        });
      }
      return () => {};
    } catch (e) {
      console.warn('[Events] Failed to bind topologyEvent:', e);
      return () => {};
    }
  },

  /**
   * 监听在途会话节点状态事件（后端 InFlightRegistry 广播）。
   *
   * 1:1 对齐 CMP `RouteTopologyViewModel` 消费的 active_sessions 流。
   */
  onActiveSessions: (callback: EventCallback<any[]>): (() => void) => {
    try {
      if ((events as any)?.activeSessionsEvent?.on) {
        return (events as any).activeSessionsEvent.on((event: any) => {
          callback(event);
        });
      }
      return () => {};
    } catch (e) {
      console.warn('[Events] Failed to bind activeSessionsEvent:', e);
      return () => {};
    }
  },

  /**
   * 监听配额刷新更新事件
   */
  onQuotaUpdated: (callback: EventCallback<QuotaUpdateEvent>): (() => void) => {
    try {
      if (events?.accountQuotaUpdated?.on) {
        return events.accountQuotaUpdated.on((event) => {
          callback(event);
        });
      }
      return () => {};
    } catch (e) {
      console.warn('[Events] Failed to bind accountQuotaUpdated:', e);
      return () => {};
    }
  },

  onQuotaRefreshState: (callback: EventCallback<QuotaRefreshState>): (() => void) => {
    try {
      return events.quotaRefreshState.on(callback);
    } catch (e) {
      console.warn('[Events] Failed to bind quotaRefreshState:', e);
      return () => {};
    }
  },

  /**
   * 监听账号列表变更（OAuth 入库、切号、清理失效、标签修改等）。
   * 回调携带后端最新账号列表，调用方可直接替换本地状态，无需再次拉取。
   */
  onAccountListUpdated: (callback: EventCallback<AccountInfo[]>): (() => void) => {
    try {
      if (events?.accountListUpdated?.on) {
        return events.accountListUpdated.on((accounts: AccountInfo[]) => {
          callback(accounts ?? []);
        });
      }
      return () => {};
    } catch (e) {
      console.warn('[Events] Failed to bind accountListUpdated:', e);
      return () => {};
    }
  },

  /**
   * 监听本地代理状态事件
   */
  onProxyStatusChanged: (
    callback: EventCallback<{ isRunning: boolean; port: number }>
  ): (() => void) => {
    try {
      if (events?.proxyStatusChanged?.on) {
        return events.proxyStatusChanged.on((event: any) => {
          callback(event);
        });
      }
      return () => {};
    } catch (e) {
      console.warn('[Events] Failed to bind proxyStatusChanged:', e);
      return () => {};
    }
  },

  /**
   * 监听宿主环境感知事件
   */
  onHostStatusChanged: (callback: EventCallback<any>): (() => void) => {
    try {
      if (events?.hostStatusChanged?.on) {
        return events.hostStatusChanged.on((event: any) => {
          callback(event);
        });
      }
      return () => {};
    } catch (e) {
      console.warn('[Events] Failed to bind hostStatusChanged:', e);
      return () => {};
    }
  },

  /**
   * 监听宿主真实登录邮箱变化（含宽限期防抖后的最终状态）。
   */
  onHostActiveEmailsChanged: (
    callback: EventCallback<Record<string, string>>
  ): (() => void) => {
    try {
      if (events?.hostActiveEmailsChanged?.on) {
        return events.hostActiveEmailsChanged.on((event) => {
          callback(event || { ide: '', app: '', cli: '', vscode: '', app_cli: '' });
        });
      }
      return () => {};
    } catch (e) {
      console.warn('[Events] Failed to bind hostActiveEmailsChanged:', e);
      return () => {};
    }
  },

  /**
   * 监听实时日志产生事件
   */
  onActivityLogAppended: (callback: EventCallback<ActivityLog>): (() => void) => {
    try {
      if (events?.activityLogRecorded?.on) {
        return events.activityLogRecorded.on((event: any) => {
          callback(event);
        });
      }
      return () => {};
    } catch (e) {
      console.warn('[Events] Failed to bind activityLogRecorded:', e);
      return () => {};
    }
  },

  /**
   * 监听系统配置变更
   */
  onConfigUpdated: (callback: EventCallback<any>): (() => void) => {
    try {
      if ((events as any)?.configUpdated?.on) {
        return (events as any).configUpdated.on((cfg: any) => {
          callback(cfg);
        });
      }
      return () => {};
    } catch (e) {
      console.warn('[Events] Failed to bind configUpdated:', e);
      return () => {};
    }
  },

  /**
   * 监听官方模型目录更新完成事件。
   */
  onModelCatalogUpdated: (callback: EventCallback<Record<string, unknown>>): (() => void) => {
    try {
      if ((events as any)?.modelCatalogUpdated?.on) {
        return (events as any).modelCatalogUpdated.on((evt: Record<string, unknown>) => {
          callback(evt);
        });
      }
      return () => {};
    } catch (e) {
      console.warn('[Events] Failed to bind modelCatalogUpdated:', e);
      return () => {};
    }
  },

  /**
   * 监听应用更新检查结果事件。
   */
  onUpdateAvailable: (callback: EventCallback<UpdateCheckResult>): (() => void) => {
    try {
      if ((events as any)?.updateAvailable?.on) {
        return (events as any).updateAvailable.on((info: UpdateCheckResult) => {
          callback(info);
        });
      }
      return () => {};
    } catch (e) {
      console.warn('[Events] Failed to bind updateAvailable:', e);
      return () => {};
    }
  },

  /**
   * 监听更新包下载进度。
   */
  onUpdateDownloadProgress: (callback: EventCallback<any>): (() => void) => {
    try {
      if ((events as any)?.updateDownloadProgress?.on) {
        return (events as any).updateDownloadProgress.on((state: any) => {
          callback(state);
        });
      }
      return () => {};
    } catch (e) {
      console.warn('[Events] Failed to bind updateDownloadProgress:', e);
      return () => {};
    }
  },

  /**
   * 监听 Claude 筛查进度广播
   */
  onClaudeScreeningProgress: (callback: EventCallback<any>): (() => void) => {
    try {
      if ((events as any)?.claudeScreeningProgress?.on) {
        return (events as any).claudeScreeningProgress.on((p: any) => {
          callback(p);
        });
      }
      return () => {};
    } catch (e) {
      console.warn('[Events] Failed to bind claudeScreeningProgress:', e);
      return () => {};
    }
  },

  /**
   * 监听账号批量唤醒实时进度广播。
   */
  onAccountWakeProgress: (callback: EventCallback<AccountWakeProgress>): (() => void) => {
    try {
      if ((events as any)?.accountWakeProgress?.on) {
        return (events as any).accountWakeProgress.on((p: AccountWakeProgress) => {
          callback(p);
        });
      }
      return () => {};
    } catch (e) {
      console.warn('[Events] Failed to bind accountWakeProgress:', e);
      return () => {};
    }
  },

  /**
   * 监听调度池服务账号接力状态变更事件（1:1 对齐 CMP AccountPoolManager.hostServingAccounts / activeRelayAssignments）。
   */
  onAccountPoolServingChanged: (callback: EventCallback<boolean>): (() => void) => {
    try {
      if ((events as any)?.accountPoolServingChanged?.on) {
        return (events as any).accountPoolServingChanged.on((changed: boolean) => {
          callback(changed);
        });
      }
      return () => {};
    } catch (e) {
      console.warn('[Events] Failed to bind accountPoolServingChanged:', e);
      return () => {};
    }
  },
};
