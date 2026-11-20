import { useState, useEffect, useLayoutEffect, useCallback, useRef } from 'react';
import { Sidebar } from './components/Sidebar';
import { OverviewScreen } from './screens/Overview/OverviewScreen';
import { AccountsScreen } from './screens/Accounts/AccountsScreen';
import { ModelsScreen } from './screens/Models/ModelsScreen';
import { SessionScreen } from './screens/Sessions/SessionScreen';
import { UsageScreen, preloadDefaultUsageStats } from './screens/Usage/UsageScreen';
import { ActivityScreen } from './screens/Activity/ActivityScreen';
import { SettingsScreen } from './screens/Settings/SettingsScreen';
import type { SettingsSectionId } from './screens/Settings/components/SettingsSection';
import type { NavTab } from './types';
import { useThemeStore } from './stores/useThemeStore';
import { useOverviewStore } from './stores/useOverviewStore';
import { useInFlightSessionStore } from './stores/useInFlightSessionStore';
import { useAccountStore } from './stores/useAccountStore';
import { useSessionStore } from './stores/useSessionStore';
import { useModelStore } from './stores/useModelStore';
import { StudioEvents } from './ipc/events';
import { StudioApi } from './ipc/bindings';

// 全局 UI 基础设施（1:1 对齐 CMP）
import { StudioAmbientBackground } from './components/StudioAmbientBackground';
import { AppSnackbarHost } from './components/AppSnackbarHost';
import { ConfirmDialogHost } from './components/ConfirmDialogHost';
import { ErrorBoundary } from './components/ErrorBoundary';
import { useAppKeyboardShortcuts } from './hooks/useAppKeyboardShortcuts';
import { useReducedMotion } from './hooks/useReducedMotion';
import { useUpdateStore } from './stores/useUpdateStore';
import { UpdateDialogHost } from './components/UpdateDialogHost';

// 屏幕全部静态导入：本地内嵌资源没有网络往返，多解析约 500KB 只值几十毫秒，
// 换来的是切 Tab 无骨架、无加载过程。真正的重型弹窗仍按需加载。

export default function App() {
  const [currentTab, setCurrentTab] = useState<NavTab>('overview');
  const [settingsInitialSection, setSettingsInitialSection] = useState<SettingsSectionId | undefined>();
  const [isSidebarCollapsed, setIsSidebarCollapsed] = useState(false);
  const [openRelayConfigRequest, setOpenRelayConfigRequest] = useState<{
    nonce: number;
    modelDispatchEnabled?: boolean;
    tab?: 'accounts' | 'pool';
    focusAccountId?: string | null;
  } | null>(null);
  const reducedMotion = useReducedMotion();

  // 放在 html 上，让 Portal 中的弹窗、菜单也使用同一动态偏好。
  useLayoutEffect(() => {
    document.documentElement.dataset.reducedMotion = String(reducedMotion);
    return () => { delete document.documentElement.dataset.reducedMotion; };
  }, [reducedMotion]);

  // Initialize Material 3 theme & color scheme
  const initTheme = useThemeStore((state) => state.initTheme);

  // 细粒度原子选择器订阅，彻底杜绝根组件因在途会话、配额或下载进度波动产生全局雪崩 Re-render
  const autoCheckUpdate = useModelStore((s) => s.config?.auto_check_update);

  const loadData = useCallback(() => {
    useOverviewStore.getState().fetchSummary();
    useAccountStore.getState().fetchAccounts();
    useAccountStore.getState().fetchCustomTags();
    useAccountStore.getState().fetchSuppressedHostSyncEmails();
    useAccountStore.getState().fetchQuotas();
    useOverviewStore.getState().fetchRecentLogs();
    useModelStore.getState().fetchConfig();
    void useModelStore.getState().fetchOfficialCatalog().catch(console.error);
  }, []);

  // 全局快捷键：Cmd/Ctrl + 1..7 切页、+B 折叠侧栏、+R 刷新（1:1 对齐 CMP AppKeyboardShortcuts）
  useAppKeyboardShortcuts({
    onSelectTab: setCurrentTab,
    onToggleSidebar: () => setIsSidebarCollapsed((v) => !v),
    onRefreshAll: loadData,
  });

  useEffect(() => {
    initTheme();

    // Bind the MyGo 'topology_event' event channel（直接注入独立流式 Store，不触碰 App 或 Overview 顶层渲染态）
    const cancelTopology = StudioEvents.onTopologyEvent((event) => {
      useInFlightSessionStore.getState().setLatestEvent(event);
    });

    // 在途会话节点状态：后端代理注册表实时广播，驱动拓扑图真实在途渲染
    const cancelActiveSessions = StudioEvents.onActiveSessions((sessions) => {
      if (Array.isArray(sessions)) useInFlightSessionStore.getState().setActiveSessions(sessions as any);
    });
    const cancelActivityLog = StudioEvents.onActivityLogAppended((log) => {
      useOverviewStore.getState().applyActivityLog(log);
    });

    const cancelQuota = StudioEvents.onQuotaUpdated((event) => {
      useAccountStore.getState().applyQuotaSnapshot(event.account_id, event.quota);
    });
    const cancelQuotaRefresh = StudioEvents.onQuotaRefreshState((state) => {
      useAccountStore.getState().applyQuotaRefreshState(state);
    });

    // 系统配置变更直接采用后端推送的最新快照
    const cancelConfig = StudioEvents.onConfigUpdated((nextConfig) => {
      if (nextConfig && typeof nextConfig === 'object') {
        useModelStore.getState().applyConfig(nextConfig as any);
      }
    });
    const cancelModelCatalog = StudioEvents.onModelCatalogUpdated(() => {
      void useModelStore.getState().fetchOfficialCatalog().catch(console.error);
    });

    // 账号列表变更（OAuth 入库 / 切号 / 清理失效 / 标签修改）
    const cancelAccountList = StudioEvents.onAccountListUpdated((next) => {
      useAccountStore.getState().applyAccountList(next);
      useAccountStore.getState().fetchCustomTags();
      useAccountStore.getState().fetchSuppressedHostSyncEmails();
    });

    // 宿主活跃邮箱变更事件（实时推送 60s 宽限期结算后的真实宿主登录态）
    const cancelHostEmails = StudioEvents.onHostActiveEmailsChanged(() => {
      useOverviewStore.getState().fetchSummary();
    });

    // 宿主代理接管状态变更事件
    const cancelHostStatus = StudioEvents.onHostStatusChanged((event) => {
      useOverviewStore.getState().handleHostStatusChanged(event);
    });

    // 本地网关代理运行态/端口变更事件
    const cancelProxyStatus = StudioEvents.onProxyStatusChanged(() => {
      useOverviewStore.getState().fetchSummary();
    });

    const cancelUpdate = StudioEvents.onUpdateAvailable((info) => {
      if (info) {
        useUpdateStore.getState().applyEvent(info);
      }
    });

    const cancelUpdateDownload = StudioEvents.onUpdateDownloadProgress((state) => {
      useUpdateStore.getState().setDownloadState(state);
    });

    const cancelOpenUpdateDialog = StudioEvents.onOpenUpdateDialog((open) => {
      if (!open) return;
      void StudioApi.consumePendingUpdateDialog();
      useUpdateStore.getState().openUpdateDialog();
    });

    const cancelOpenRelayConfigDialog = StudioEvents.onOpenRelayConfigDialog((targetMode) => {
      setCurrentTab('accounts');
      const normalizedMode = (targetMode ?? '').trim().toUpperCase();
      setOpenRelayConfigRequest({
        nonce: Date.now() + Math.random(),
        modelDispatchEnabled: normalizedMode === '' || normalizedMode === 'MODEL_DISPATCH',
        tab: 'accounts',
        focusAccountId: null,
      });
    });

    // 监听窗口重新获得焦点与可见性恢复（对齐 CMP onWindowFocusGained）：即时增量感知宿主切号、活跃状态及宿主安装/运行变化
    let lastFocusTrigger = 0;
    const handleWindowActive = () => {
      const now = Date.now();
      if (now - lastFocusTrigger < 800) return;
      lastFocusTrigger = now;
      StudioApi.syncHostAccounts().catch(() => {});
      void useAccountStore.getState().fetchQuotaRefreshStates();
      // 聚焦恢复时强制刷新宿主缓存与总览快照
      useOverviewStore.getState().fetchHosts(true).catch(() => {});
    };
    const handleVisibilityChange = () => {
      if (document.visibilityState === 'visible') {
        handleWindowActive();
      }
    };
    window.addEventListener('focus', handleWindowActive);
    document.addEventListener('visibilitychange', handleVisibilityChange);
    loadData();
    void (async () => {
      await useUpdateStore.getState().syncFromSnapshot();
      const pendingOpen = await StudioApi.consumePendingUpdateDialog();
      if (pendingOpen) {
        useUpdateStore.getState().openUpdateDialog();
      }
    })();
    const usagePreloadTimer = window.setTimeout(preloadDefaultUsageStats, 400);

    return () => {
      window.clearTimeout(usagePreloadTimer);
      cancelTopology();
      cancelActiveSessions();
      cancelActivityLog();
      cancelQuota();
      cancelQuotaRefresh();
      cancelConfig();
      cancelModelCatalog();
      cancelAccountList();
      cancelHostEmails();
      cancelHostStatus();
      cancelProxyStatus();
      cancelUpdate();
      cancelUpdateDownload();
      cancelOpenUpdateDialog();
      cancelOpenRelayConfigDialog();
      window.removeEventListener('focus', handleWindowActive);
      document.removeEventListener('visibilitychange', handleVisibilityChange);
    };
  }, [initTheme, loadData]);

  // 页面 + 视口感知心跳：仅当停留在「总览」页且窗口可见时才每 5s 刷新系统汇总。
  // summary / hosts / activeSessions 只被总览页消费，其它 Tab 停掉轮询可避免
  // 无谓的宿主探测（单次完整探测实测约 130ms）与 SQL 聚合。
  const hasPolledRef = useRef(false);
  useEffect(() => {
    if (currentTab !== 'overview') return undefined;

    let interval: any = null;
    const tick = () => {
      if (typeof document !== 'undefined' && document.visibilityState === 'visible') {
        useOverviewStore.getState().fetchSummary();
      }
    };
    const startPolling = () => {
      if (!interval) interval = setInterval(tick, 5000);
    };
    const stopPolling = () => {
      if (interval) {
        clearInterval(interval);
        interval = null;
      }
    };
    const handleVisibilityChange = () => {
      if (document.visibilityState === 'visible') {
        useOverviewStore.getState().fetchSummary();
        useOverviewStore.getState().fetchRecentLogs();
        startPolling();
      } else {
        stopPolling();
      }
    };

    document.addEventListener('visibilitychange', handleVisibilityChange);
    // 首次挂载已由 loadData 拉取全量数据，切回总览时才需要立即补一次快照。
    if (hasPolledRef.current) {
      useOverviewStore.getState().fetchSummary();
      useOverviewStore.getState().fetchRecentLogs();
    }
    hasPolledRef.current = true;
    startPolling();

    return () => {
      document.removeEventListener('visibilitychange', handleVisibilityChange);
      stopPolling();
    };
  }, [currentTab]);

  useEffect(() => {
    if (autoCheckUpdate) {
      void useUpdateStore.getState().checkForUpdatesOnStartup();
    }
  }, [autoCheckUpdate]);

  return (
    <div className="h-screen w-screen overflow-hidden text-[var(--md-sys-color-on-background)] select-none font-sans">
      <StudioAmbientBackground>
        {/* Left Navigation Sidebar */}
        <Sidebar
          currentTab={currentTab}
          onSelectTab={setCurrentTab}
          isCollapsed={isSidebarCollapsed}
          onToggleCollapse={() => setIsSidebarCollapsed(!isSidebarCollapsed)}
        />

        {/* Main Workspace Area (1:1 对齐 CMP 顶格沉浸式排布) */}
        <div className="flex flex-col flex-1 h-full min-w-0 overflow-hidden bg-transparent">
          <main className="flex-1 overflow-hidden relative">
            {/* 页面切换导航动效（1:1 对齐 CMP AppTokens.Motion.navigationEnter = 180ms） */}
            <div key={currentTab} className="studio-navigation-enter h-full">
              {/* 错误边界保留：兑住渲染异常与弹窗 chunk 拉取失败（白屏）。
                  重试走整页重载：lazy 的 rejected promise 会被 React 缓存，原地重试无法恢复，
                  重载可重新拉取 index.html 与最新 hash 分包（升级后旧缓存引用的典型场景）。 */}
              <ErrorBoundary fallbackTitle="页面加载异常" onReset={() => window.location.reload()}>
                {currentTab === 'overview' && (
                  <OverviewScreen onRefresh={loadData} onNavigateTab={setCurrentTab} />
                )}

                {currentTab === 'accounts' && (
                  <AccountsScreen
                    onRefresh={loadData}
                    openRelayConfigRequest={openRelayConfigRequest}
                    onConsumeOpenRelayConfigRequest={() => setOpenRelayConfigRequest(null)}
                    onNavigateToSession={(sessionId) => {
                      useSessionStore.getState().setSearchQuery(sessionId);
                      setCurrentTab('sessions');
                    }}
                  />
                )}

                {currentTab === 'models' && (
                  <ModelsScreen
                    onNavigateToAccounts={() => setCurrentTab('accounts')}
                  />
                )}

                {currentTab === 'sessions' && <SessionScreen />}

                {currentTab === 'usage' && (
                  <ErrorBoundary fallbackTitle="用量大盘加载异常">
                    <UsageScreen />
                  </ErrorBoundary>
                )}

                {currentTab === 'activity' && (
                  <ActivityScreen
                    onRefresh={loadData}
                    onOpenNetworkSettings={() => {
                      setSettingsInitialSection('network');
                      setCurrentTab('settings');
                    }}
                  />
                )}

                {currentTab === 'settings' && (
                  <SettingsScreen
                    onRefresh={loadData}
                    initialSection={settingsInitialSection}
                  />
                )}
              </ErrorBoundary>
            </div>
          </main>
        </div>

        {/* 全局 UI 基础设施宿主（1:1 对齐 CMP App.kt 的 AppSnackbarHost + ConfirmDialogHost） */}
        <AppSnackbarHost />
        <ConfirmDialogHost />
        <UpdateDialogHost />
      </StudioAmbientBackground>
    </div>
  );
}
