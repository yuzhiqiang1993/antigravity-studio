import { useState, useEffect, useCallback, useRef, lazy, Suspense } from 'react';
import { Sidebar } from './components/Sidebar';
import type { SettingsSectionId } from './screens/Settings/components/SettingsSection';
import type { NavTab } from './types';
import { useThemeStore } from './stores/useThemeStore';
import { useOverviewStore } from './stores/useOverviewStore';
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
import { useNotificationStore } from './stores/useNotificationStore';
import { useUpdateStore } from './stores/useUpdateStore';
import { UpdateDialogHost } from './components/UpdateDialogHost';

// 屏幕按需动态懒加载（提升冷启动性能，拆解单个 600KB+ 大包）
const OverviewScreen = lazy(() => import('./screens/Overview/OverviewScreen').then(m => ({ default: m.OverviewScreen })));
const AccountsScreen = lazy(() => import('./screens/Accounts/AccountsScreen').then(m => ({ default: m.AccountsScreen })));
const ModelsScreen = lazy(() => import('./screens/Models/ModelsScreen').then(m => ({ default: m.ModelsScreen })));
const SessionScreen = lazy(() => import('./screens/Sessions/SessionScreen').then(m => ({ default: m.SessionScreen })));
const UsageScreen = lazy(() => import('./screens/Usage/UsageScreen').then(m => ({ default: m.UsageScreen })));
const ActivityScreen = lazy(() => import('./screens/Activity/ActivityScreen').then(m => ({ default: m.ActivityScreen })));
const SettingsScreen = lazy(() => import('./screens/Settings/SettingsScreen').then(m => ({ default: m.SettingsScreen })));

export default function App() {
  const [currentTab, setCurrentTab] = useState<NavTab>('overview');
  const [settingsInitialSection, setSettingsInitialSection] = useState<SettingsSectionId | undefined>();
  const [isSidebarCollapsed, setIsSidebarCollapsed] = useState(false);

  // Initialize Material 3 theme & color scheme
  const initTheme = useThemeStore((state) => state.initTheme);

  // 细粒度原子选择器订阅，彻底杜绝根组件因在途会话或配额波动产生全局雪崩 Re-render
  const globalRefreshTick = useNotificationStore((s) => s.globalRefreshTick);
  const updateBadge = useUpdateStore((s) => s.hasNewVersionBadge);
  const autoCheckUpdate = useModelStore((s) => s.config?.auto_check_update);

  const loadData = useCallback(() => {
    useOverviewStore.getState().fetchSummary();
    useAccountStore.getState().fetchAccounts();
    useAccountStore.getState().fetchQuotas();
    useOverviewStore.getState().fetchRecentLogs(10);
    useOverviewStore.getState().fetchHosts();
    useModelStore.getState().fetchConfig();
  }, []);

  // 全局快捷键：Cmd/Ctrl + 1..7 切页、+B 折叠侧栏、+R 刷新（1:1 对齐 CMP AppKeyboardShortcuts）
  useAppKeyboardShortcuts({
    onSelectTab: setCurrentTab,
    onToggleSidebar: () => setIsSidebarCollapsed((v) => !v),
    onRefreshAll: loadData,
  });

  useEffect(() => {
    initTheme();
    loadData();

    // Bind the MyGo 'topology_event' event channel（直接注入 Store，不触碰 App 局部渲染态）
    const cancelTopology = StudioEvents.onTopologyEvent((event) => {
      useOverviewStore.getState().setLatestEvent(event);
    });

    // 在途会话节点状态：后端代理注册表实时广播，驱动拓扑图真实在途渲染
    const cancelActiveSessions = StudioEvents.onActiveSessions((sessions) => {
      if (Array.isArray(sessions)) useOverviewStore.getState().setActiveSessions(sessions as any);
    });

    const cancelQuota = StudioEvents.onQuotaUpdated(() => {
      useAccountStore.getState().fetchQuotas();
    });

    // 系统配置变更直接采用后端推送的最新快照
    const cancelConfig = StudioEvents.onConfigUpdated((nextConfig) => {
      if (nextConfig && typeof nextConfig === 'object') {
        useModelStore.getState().applyConfig(nextConfig as any);
      }
    });

    // 账号列表变更（OAuth 入库 / 切号 / 清理失效 / 标签修改）
    const cancelAccountList = StudioEvents.onAccountListUpdated((next) => {
      useAccountStore.getState().applyAccountList(next);
    });

    // 宿主活跃邮箱变更事件（实时推送 60s 宽限期结算后的真实宿主登录态）
    const cancelHostEmails = StudioEvents.onHostActiveEmailsChanged(() => {
      loadData();
    });

    // 宿主代理接管状态变更事件
    const cancelHostStatus = StudioEvents.onHostStatusChanged((event) => {
      useOverviewStore.getState().handleHostStatusChanged(event);
    });

    const cancelUpdate = StudioEvents.onUpdateAvailable((info) => {
      if (info?.has_update) {
        useUpdateStore.getState().applyEvent(info);
      }
    });

    const cancelUpdateDownload = StudioEvents.onUpdateDownloadProgress((state) => {
      useUpdateStore.getState().setDownloadState(state);
    });

    // 监听窗口重新获得焦点（1:1 对齐 CMP onWindowFocusGained）：即时增量感知宿主切号与活跃状态
    const handleWindowFocus = () => {
      StudioApi.syncHostAccounts().catch(() => {});
      StudioApi.getOverviewData().catch(() => {});
    };
    window.addEventListener('focus', handleWindowFocus);

    return () => {
      cancelTopology();
      cancelActiveSessions();
      cancelQuota();
      cancelConfig();
      cancelAccountList();
      cancelHostEmails();
      cancelHostStatus();
      cancelUpdate();
      cancelUpdateDownload();
      window.removeEventListener('focus', handleWindowFocus);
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
        startPolling();
      } else {
        stopPolling();
      }
    };

    document.addEventListener('visibilitychange', handleVisibilityChange);
    // 首次挂载已由 loadData 拉取全量数据，切回总览时才需要立即补一次快照。
    if (hasPolledRef.current) {
      useOverviewStore.getState().fetchSummary();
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

  // 全局刷新广播（1:1 对齐 CMP UiNotificationCenter.globalRefreshEvents）
  useEffect(() => {
    if (globalRefreshTick > 0) loadData();
  }, [globalRefreshTick, loadData]);

  return (
    <div className="h-screen w-screen overflow-hidden text-[var(--md-sys-color-on-background)] antialiased select-none font-sans">
      <StudioAmbientBackground>
        {/* Left Navigation Sidebar */}
        <Sidebar
          currentTab={currentTab}
          onSelectTab={setCurrentTab}
          isCollapsed={isSidebarCollapsed}
          onToggleCollapse={() => setIsSidebarCollapsed(!isSidebarCollapsed)}
          showUpdateBadge={updateBadge}
        />

        {/* Main Workspace Area (1:1 对齐 CMP 顶格沉浸式排布) */}
        <div className="flex flex-col flex-1 h-full min-w-0 overflow-hidden bg-transparent">
          <main className="flex-1 overflow-hidden relative">
            {/* 页面切换导航动效（1:1 对齐 CMP AppTokens.Motion.navigationEnter = 180ms） */}
            <div key={currentTab} className="studio-navigation-enter h-full">
              {/* 错误边界提到 Suspense 外层：同时兜住渲染异常与懒加载 chunk 拉取失败（白屏）。
                  重试走整页重载：lazy 的 rejected promise 会被 React 缓存，原地重试无法恢复，
                  重载可重新拉取 index.html 与最新 hash 分包（升级后旧缓存引用的典型场景）。 */}
              <ErrorBoundary fallbackTitle="页面加载异常" onReset={() => window.location.reload()}>
                <Suspense fallback={<div className="flex-1 h-full flex items-center justify-center text-slate-400" />}>
                  {currentTab === 'overview' && (
                    <OverviewScreen onRefresh={loadData} />
                  )}

                  {currentTab === 'accounts' && (
                    <AccountsScreen
                      onRefresh={loadData}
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
                </Suspense>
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
