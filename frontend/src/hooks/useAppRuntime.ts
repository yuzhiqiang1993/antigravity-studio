import { useEffect, useCallback, useLayoutEffect, useRef, type Dispatch, type SetStateAction } from 'react';
import { isMyGo } from 'mygo-runtime';
import type { NavTab } from '../types';
import { useConfigStore } from '../stores/useConfigStore';
import { useOverviewStore } from '../stores/useOverviewStore';
import { useInFlightSessionStore } from '../stores/useInFlightSessionStore';
import { useAccountStore } from '../stores/useAccountStore';
import { useSessionStore } from '../stores/useSessionStore';
import { useModelStore } from '../stores/useModelStore';
import { useNetworkStatusStore } from '../stores/useNetworkStatusStore';
import { useNodeCheckStore } from '../stores/useNodeCheckStore';
import { useThemeStore } from '../stores/useThemeStore';
import { useThemeWorkbenchStore } from '../stores/useThemeWorkbenchStore';
import { useBrowserProfileStore } from '../stores/useBrowserProfileStore';
import { useUpstreamHealthStore } from '../stores/useUpstreamHealthStore';
import { bindHostCdpEvents, useHostCdpStore } from '../stores/useHostCdpStore';
import { notify } from '../stores/useNotificationStore';
import { StudioEvents } from '../ipc/events';
import { StudioApi } from '../ipc/bindings';
import { useAppKeyboardShortcuts } from './useAppKeyboardShortcuts';
import { useIsDarkTheme } from './useIsDarkTheme';
import { useReducedMotion } from './useReducedMotion';
import { useUpdateStore } from '../stores/useUpdateStore';
import { resolveThemeAppearance } from '../theme/applyTheme';
import { EN_DICT, ZH_DICT } from '../i18n';

const OVERVIEW_POLL_INTERVAL_MS = 5_000;
const WINDOW_FOCUS_DEBOUNCE_MS = 800;
const USAGE_PRELOAD_DELAY_MS = 400;

interface AppRuntimeOptions {
  preloadDefaultUsageStats: () => void;
  currentTab: NavTab;
  setCurrentTab: (tab: NavTab) => void;
  setIsSidebarCollapsed: Dispatch<SetStateAction<boolean>>;
}

function isDocumentHidden(): boolean {
  return typeof document !== 'undefined' && document.visibilityState === 'hidden';
}

function bindStreamEvents() {
  return [
    // Bind the MyGo 'topology_event' event channel（直接注入独立流式 Store，窗口隐藏时跳过高频重绘）
    StudioEvents.onTopologyEvent((event) => {
      if (isDocumentHidden()) return;
      useInFlightSessionStore.getState().setLatestEvent(event);
    }),

    // 在途会话节点状态：后端代理注册表实时广播，驱动拓扑图真实在途渲染（恢复可见时由 fetchSummary 补齐快照）
    StudioEvents.onActiveSessions((sessions) => {
      if (isDocumentHidden()) return;
      if (Array.isArray(sessions)) useInFlightSessionStore.getState().setActiveSessions(sessions);
    }),
    StudioEvents.onActivityLogAppended((log) => {
      if (isDocumentHidden()) return;
      useOverviewStore.getState().applyActivityLog(log);
    }),
  ];
}

function bindStoreEvents() {
  const subscriptions = [
    ...bindStreamEvents(),
    StudioEvents.onQuotaUpdated((event) => {
      useAccountStore.getState().applyQuotaSnapshot(event.account_id, event.quota);
    }),
    StudioEvents.onQuotaRefreshState((state) => {
      useAccountStore.getState().applyQuotaRefreshState(state);
    }),

    // 系统配置变更直接归并到唯一真源 useConfigStore（内部自动同步主题/语言与模型目录）
    StudioEvents.onConfigUpdated((nextConfig) => {
      if (nextConfig && typeof nextConfig === 'object') {
        useConfigStore.getState().applyConfig(nextConfig);
        if (!isDocumentHidden()) {
          void useUpstreamHealthStore.getState().fetchStatus().catch(() => {});
          const modelState = useModelStore.getState();
          if (!modelState.officialCatalog && !modelState.catalogSuspended) {
            void modelState.fetchOfficialCatalog().catch(() => {});
          }
        }
      }
    }),
    StudioEvents.onModelCatalogUpdated(() => {
      if (isDocumentHidden()) return;
      void useModelStore.getState().fetchOfficialCatalog().catch(console.error);
      void useUpstreamHealthStore.getState().fetchStatus().catch(() => {});
    }),

    // 账号列表变更（OAuth 入库 / 切号 / 清理失效 / 标签修改）
    StudioEvents.onAccountListUpdated((next) => {
      useAccountStore.getState().applyAccountList(next);
      if (isDocumentHidden()) return;
      useAccountStore.getState().fetchCustomTags();
      useAccountStore.getState().fetchSuppressedHostSyncEmails();
    }),

    // 宿主活跃邮箱变更事件（实时推送 60s 宽限期结算后的真实宿主登录态）
    StudioEvents.onHostActiveEmailsChanged((emails) => {
      useOverviewStore.getState().setHostActiveEmails(emails);
      if (isDocumentHidden()) return;
      useOverviewStore.getState().fetchSummary();
      void useUpstreamHealthStore.getState().fetchStatus().catch(() => {});
    }),

    // 宿主代理接管状态变更事件
    StudioEvents.onHostStatusChanged((event) => {
      if (isDocumentHidden()) return;
      useOverviewStore.getState().handleHostStatusChanged(event);
      void useOverviewStore.getState().fetchHostActiveEmails().catch(() => {});
      void useUpstreamHealthStore.getState().fetchStatus().catch(() => {});
    }),

    // 本地网关代理运行态/端口变更事件
    StudioEvents.onProxyStatusChanged(() => {
      if (isDocumentHidden()) return;
      useOverviewStore.getState().fetchSummary();
    }),

    StudioEvents.onUpdateAvailable((info) => {
      if (info) {
        useUpdateStore.getState().applyEvent(info);
      }
    }),

    StudioEvents.onUpdateDownloadProgress((state) => {
      useUpdateStore.getState().setDownloadState(state);
    }),

    StudioEvents.onUpstreamHealthChanged((status) => {
      useUpstreamHealthStore.getState().applyStatus(status);
    }),

    bindHostCdpEvents(),
    StudioEvents.onNodeCheckProgress((value) => useNodeCheckStore.getState().apply(value)),
    StudioEvents.onExternalControlAction((event) => {
      if (event?.summary) {
        notify.info(event.summary);
      }
      const action = event?.action ?? '';
      if (
        (action.startsWith('browser_') || action === 'account_proxy' || action === 'outbound_proxy') &&
        useBrowserProfileStore.getState().loaded
      ) {
        void useBrowserProfileStore.getState().refresh();
      }
    }),
    StudioEvents.onThemesUpdated(() => {
      void useThemeWorkbenchStore.getState().refreshCatalogIfLoaded();
    }),
    StudioEvents.onSessionDeleteProgress((progress) => {
      if (progress) useSessionStore.getState().applyDeleteProgress(progress);
    }),
  ];
  if (isMyGo()) void useNodeCheckStore.getState().restore();

  return () => {
    for (const unsubscribe of subscriptions) unsubscribe();
  };
}

// 从隐藏/最小化恢复可见时，用纯本地缓存快照补齐隐藏期间跳过的后端广播，不触发上游网络请求。
function syncSnapshotsAfterHidden() {
  void useAccountStore.getState().fetchAccounts().catch(() => {});
  void useAccountStore.getState().fetchQuotas().catch(() => {});
  void useConfigStore.getState().fetchConfig().catch(() => {});
  void useOverviewStore.getState().fetchRecentLogs().catch(() => {});
  void useUpdateStore.getState().syncFromSnapshot().catch(() => {});
  void useNodeCheckStore.getState().restore();
  const cdpStore = useHostCdpStore.getState();
  if (cdpStore.statusesLoaded) {
    void cdpStore.fetchStatus(true).catch(() => {});
  }
  void StudioApi.consumePendingUpdateDialog()
    .then((pendingOpen) => {
      if (pendingOpen) useUpdateStore.getState().openUpdateDialog();
    })
    .catch(() => {});
}

function bindWindowActivation(onVisibilityChanged?: (visible: boolean) => void) {
  // 监听窗口重新获得焦点与可见性恢复：即时增量感知宿主切号、活跃状态及宿主安装/运行变化
  let lastFocusTrigger = 0;
  let wasHidden = isDocumentHidden();

  const handleWindowActive = () => {
    const now = Date.now();
    if (now - lastFocusTrigger < WINDOW_FOCUS_DEBOUNCE_MS) return;
    lastFocusTrigger = now;
    StudioApi.syncHostAccounts().catch(() => {});
    void useAccountStore.getState().fetchQuotaRefreshStates();
    void useAccountStore.getState().fetchCustomTags();
    void useAccountStore.getState().fetchSuppressedHostSyncEmails();
    // 聚焦恢复时强制刷新宿主缓存、总览快照与目录来源状态
    useOverviewStore.getState().fetchSummary();
    useOverviewStore.getState().fetchHosts(true).catch(() => {});
    void useOverviewStore.getState().fetchHostActiveEmails().catch(() => {});
    void useModelStore.getState().fetchOfficialCatalog().catch(() => {});
    void useUpstreamHealthStore.getState().fetchStatus().catch(() => {});
    // 窗口回前台时按 30 分钟冷却静默复查更新（覆盖休眠唤醒与刚发版场景）；
    // 同时在已有更新或下载中时补齐一次本地下载状态快照，兜底最小化期间错过的终态广播。
    const updateState = useUpdateStore.getState();
    if (updateState.activeRelease?.has_update || updateState.downloadState.status === 'downloading') {
      void updateState.refreshDownloadState().catch(() => {});
    }
    const currentConfig = useConfigStore.getState().config;
    void updateState.maybeCheckForUpdatesOnFocus({
      autoCheckUpdate: currentConfig?.auto_check_update,
      lastCheckTimestamp: currentConfig?.last_check_update_timestamp,
    });
    // 窗口回前台或从隐藏恢复可见时，按冷却自动匿名探测当前节点 Antigravity 可用性与出口地区；
    // 检测到不可达时自动静默补跑分层网络体检定位根因。
    void useNetworkStatusStore
      .getState()
      .probeCurrentNetwork({ autoDiagnoseOnFailure: true })
      .catch(() => {});
    // 若当前处于代理节点异常态，窗口回前台时自动静默复检一次（10s 防抖），切好节点即可自动恢复
    void useUpstreamHealthStore
      .getState()
      .maybeAutoRetryOnFocus()
      .then((recovered) => {
        if (recovered) {
          const dict = useThemeStore.getState().language === 'en-US' ? EN_DICT : ZH_DICT;
          notify.success(dict.upstreamHealthRecoveredNotice);
        }
      })
      .catch(() => {});
  };
  const syncPageHiddenAttr = (hidden: boolean) => {
    if (typeof document !== 'undefined') {
      document.documentElement.dataset.pageHidden = String(hidden);
    }
  };
  syncPageHiddenAttr(wasHidden);

  const handleVisibilityChange = () => {
    if (document.visibilityState === 'hidden') {
      wasHidden = true;
      syncPageHiddenAttr(true);
      onVisibilityChanged?.(false);
      return;
    }
    if (document.visibilityState === 'visible') {
      syncPageHiddenAttr(false);
      if (wasHidden) {
        wasHidden = false;
        syncSnapshotsAfterHidden();
      }
      handleWindowActive();
      onVisibilityChanged?.(true);
    }
  };
  window.addEventListener('focus', handleWindowActive);
  document.addEventListener('visibilitychange', handleVisibilityChange);
  return () => {
    window.removeEventListener('focus', handleWindowActive);
    document.removeEventListener('visibilitychange', handleVisibilityChange);
    if (typeof document !== 'undefined') {
      delete document.documentElement.dataset.pageHidden;
    }
  };
}

function useOverviewPolling(
  currentTab: NavTab,
  visibilityHandlerRef: React.MutableRefObject<((visible: boolean) => void) | null>,
) {
  // 页面 + 视口感知心跳：仅当停留在「总览」页且窗口可见时才每 5s 刷新系统汇总。
  // summary / hosts / activeSessions 只被总览页消费，其它 Tab 停掉轮询可避免
  // 无谓的宿主探测（单次完整探测实测约 130ms）与 SQL 聚合。
  const hasPolledRef = useRef(false);
  useEffect(() => {
    if (currentTab !== 'overview') {
      visibilityHandlerRef.current = null;
      return undefined;
    }

    let interval: ReturnType<typeof setInterval> | null = null;
    const tick = () => {
      if (!isDocumentHidden()) {
        useOverviewStore.getState().fetchSummary();
      }
    };
    const startPolling = () => {
      if (interval === null) interval = setInterval(tick, OVERVIEW_POLL_INTERVAL_MS);
    };
    const stopPolling = () => {
      if (interval !== null) {
        clearInterval(interval);
        interval = null;
      }
    };
    // 窗口从隐藏恢复可见时，bindWindowActivation 已统一补齐 summary / recentLogs；此处仅联动启停轮询
    visibilityHandlerRef.current = (visible) => {
      if (visible) startPolling();
      else stopPolling();
    };

    // 首次挂载已由 loadData 拉取全量数据，切回总览时才需要立即补一次快照。
    if (hasPolledRef.current) {
      useOverviewStore.getState().fetchSummary();
      useOverviewStore.getState().fetchRecentLogs();
    }
    hasPolledRef.current = true;
    if (!isDocumentHidden()) startPolling();

    return () => {
      visibilityHandlerRef.current = null;
      stopPolling();
    };
  }, [currentTab, visibilityHandlerRef]);
}

function useWindowAppearance() {
  const reducedMotion = useReducedMotion();
  const isDark = useIsDarkTheme();
  const themeMode = useThemeStore((s) => s.themeMode);
  const palette = useThemeStore((s) => s.palette);

  // 仅主窗口同步原生窗口底色，避免托盘弹出面板/右键菜单误改主窗口背景。
  useEffect(() => {
    if (!isMyGo()) return;
    const { surfaceColor } = resolveThemeAppearance(themeMode, palette);
    void StudioApi.setWindowBackgroundColor(surfaceColor).catch((error) => {
      console.warn('[Theme] Failed to sync window background:', error);
    });
  }, [themeMode, palette, isDark]);

  // 放在 html 上，让 Portal 中的弹窗、菜单也使用同一动态偏好。
  useLayoutEffect(() => {
    document.documentElement.dataset.reducedMotion = String(reducedMotion);
    return () => { delete document.documentElement.dataset.reducedMotion; };
  }, [reducedMotion]);
}

export function useAppRuntime({
  currentTab, setCurrentTab, setIsSidebarCollapsed, preloadDefaultUsageStats,
}: AppRuntimeOptions) {
  useWindowAppearance();

  // 细粒度原子选择器订阅，彻底杜绝根组件因在途会话、配额或下载进度波动产生全局雪崩 Re-render
  const autoCheckUpdate = useConfigStore((s) => s.config?.auto_check_update);

  const loadData = useCallback(() => {
    useOverviewStore.getState().fetchSummary();
    void useOverviewStore.getState().fetchHostActiveEmails().catch(() => {});
    useAccountStore.getState().fetchAccounts();
    useAccountStore.getState().fetchCustomTags();
    useAccountStore.getState().fetchSuppressedHostSyncEmails();
    useAccountStore.getState().fetchQuotas();
    useOverviewStore.getState().fetchRecentLogs();
    // 配置读取唯一真源：applyConfig 内部自动同步 useThemeStore，彻底消除启动双发 getConfig RPC。
    void useConfigStore.getState().fetchConfig();
    void useModelStore.getState().fetchOfficialCatalog().catch(console.error);
    void useUpstreamHealthStore.getState().fetchStatus().catch(() => {});
    void useNetworkStatusStore
      .getState()
      .probeCurrentNetwork({ autoDiagnoseOnFailure: true })
      .catch(() => {});
  }, []);

  const overviewVisibilityRef = useRef<((visible: boolean) => void) | null>(null);
  const handleToggleSidebar = useCallback(
    () => setIsSidebarCollapsed((v) => !v),
    [setIsSidebarCollapsed],
  );
  const handleGlobalRefresh = useCallback(() => {
    // 先发起强制探测，让 loadData 复用这次请求。
    void useNetworkStatusStore
      .getState()
      .probeCurrentNetwork({ force: true, refreshRegions: true, autoDiagnoseOnFailure: true })
      .catch(() => {});
    loadData();
    void useOverviewStore.getState().checkHostVersions(true).catch(() => {});
  }, [loadData]);

  // 全局快捷键：Cmd/Ctrl + 1..7 切页、+B 折叠侧栏、+R 刷新
  useAppKeyboardShortcuts({
    onSelectTab: setCurrentTab,
    onToggleSidebar: handleToggleSidebar,
    onRefreshAll: handleGlobalRefresh,
  });

  useEffect(() => {
    // 主题与语言配置由 loadData 单次 fetchConfig 与 onConfigUpdated 统一同步，避免启动双发 getConfig RPC。
    const cancelStores = bindStoreEvents();

    const cancelOpenUpdateDialog = StudioEvents.onOpenUpdateDialog((open) => {
      if (!open) return;
      void StudioApi.consumePendingUpdateDialog();
      useUpdateStore.getState().openUpdateDialog();
    });

    const cancelWindowActivation = bindWindowActivation((visible) => {
      overviewVisibilityRef.current?.(visible);
    });
    loadData();
    void (async () => {
      await useUpdateStore.getState().syncFromSnapshot();
      const pendingOpen = await StudioApi.consumePendingUpdateDialog();
      if (pendingOpen) {
        useUpdateStore.getState().openUpdateDialog();
      }
    })();
    const usagePreloadTimer = window.setTimeout(preloadDefaultUsageStats, USAGE_PRELOAD_DELAY_MS);

    return () => {
      window.clearTimeout(usagePreloadTimer);
      cancelStores();
      cancelOpenUpdateDialog();
      cancelWindowActivation();
    };
  }, [loadData, preloadDefaultUsageStats]);

  useOverviewPolling(currentTab, overviewVisibilityRef);

  useEffect(() => {
    if (autoCheckUpdate) {
      void useUpdateStore.getState().checkForUpdatesOnStartup();
    }
  }, [autoCheckUpdate]);
  return loadData;
}
