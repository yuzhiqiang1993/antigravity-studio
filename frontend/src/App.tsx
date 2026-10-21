import { useState, useEffect, useCallback } from 'react';
import { Sidebar } from './components/Sidebar';
import { OverviewScreen } from './screens/Overview/OverviewScreen';
import { AccountsScreen } from './screens/Accounts/AccountsScreen';
import { ModelsScreen } from './screens/Models/ModelsScreen';
import { SessionScreen } from './screens/Sessions/SessionScreen';
import { UsageScreen } from './screens/Usage/UsageScreen';
import { ActivityScreen } from './screens/Activity/ActivityScreen';
import { SettingsScreen } from './screens/Settings/SettingsScreen';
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

export default function App() {
  const [currentTab, setCurrentTab] = useState<NavTab>('overview');
  const [settingsInitialSection, setSettingsInitialSection] = useState<SettingsSectionId | undefined>();
  const [isSidebarCollapsed, setIsSidebarCollapsed] = useState(false);

  // Initialize Material 3 theme & color scheme
  const initTheme = useThemeStore((state) => state.initTheme);

  // Domain Store States & Actions
  const {
    summary,
    hosts,
    recentLogs,
    latestEvent,
    activeSessions,
    fetchSummary,
    fetchHosts,
    fetchRecentLogs,
    setLatestEvent,
    setActiveSessions,
  } = useOverviewStore();

  const {
    accounts,
    quotas,
    fetchAccounts,
    fetchQuotas,
    applyAccountList,
  } = useAccountStore();

  const {
    config,
    fetchConfig,
    applyConfig,
  } = useModelStore();

  const globalRefreshTick = useNotificationStore((s) => s.globalRefreshTick);
  const updateBadge = useUpdateStore((s) => s.hasNewVersionBadge);

  const loadData = useCallback(() => {
    fetchSummary();
    fetchAccounts();
    fetchQuotas();
    fetchRecentLogs(10);
    fetchHosts();
    fetchConfig();
  }, [fetchSummary, fetchAccounts, fetchQuotas, fetchRecentLogs, fetchHosts, fetchConfig]);

  // 全局快捷键：Cmd/Ctrl + 1..7 切页、+B 折叠侧栏、+R 刷新（1:1 对齐 CMP AppKeyboardShortcuts）
  useAppKeyboardShortcuts({
    onSelectTab: setCurrentTab,
    onToggleSidebar: () => setIsSidebarCollapsed((v) => !v),
    onRefreshAll: loadData,
  });

  useEffect(() => {
    initTheme();
    loadData();

    // Bind real-time Wails v3 'topology_event' channel
    const cancelTopology = StudioEvents.onTopologyEvent((event) => {
      // Process incoming topology_event payload
      setLatestEvent(event);
    });

    // 在途会话节点状态：后端代理注册表实时广播，驱动拓扑图真实在途渲染
    const cancelActiveSessions = StudioEvents.onActiveSessions((sessions) => {
      if (Array.isArray(sessions)) setActiveSessions(sessions as any);
    });

    const cancelQuota = StudioEvents.onQuotaUpdated(() => {
      fetchQuotas();
    });

    // 系统配置变更（启用/禁用模型、压缩策略、服务商增删改等）由后端直接推送，
    // 避免前端再做一次 getConfig 往返，开关类操作可即时回显。
    const cancelConfig = StudioEvents.onConfigUpdated((nextConfig) => {
      if (nextConfig && typeof nextConfig === 'object') {
        applyConfig(nextConfig as any);
      }
    });

    // 账号列表变更（OAuth 入库 / 切号 / 清理失效 / 标签修改）直接采用后端推送的最新列表
    const cancelAccountList = StudioEvents.onAccountListUpdated((next) => {
      applyAccountList(next);
    });

    // 宿主活跃邮箱变更事件（实时推送 60s 宽限期结算后的真实宿主登录态）
    const cancelHostEmails = StudioEvents.onHostActiveEmailsChanged(() => {
      loadData();
    });

    // 宿主代理接管状态变更事件（实时推送宿主 MANAGED / DIRECT 状态变更）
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

    // 5-second polling for system summary heartbeat
    const interval = setInterval(() => {
      fetchSummary();
    }, 5000);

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
      clearInterval(interval);
    };
  }, [initTheme, loadData, setLatestEvent, setActiveSessions, fetchQuotas, fetchSummary, applyConfig, applyAccountList]);

  useEffect(() => {
    if (config?.auto_check_update) {
      void useUpdateStore.getState().checkForUpdatesOnStartup();
    }
  }, [config?.auto_check_update]);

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
              {currentTab === 'overview' && (
                <OverviewScreen
                  summary={summary}
                  accounts={accounts}
                  recentLogs={recentLogs}
                  hosts={hosts}
                  latestEvent={latestEvent}
                  activeSessions={activeSessions}
                  config={config}
                  onRefresh={loadData}
                />
              )}

              {currentTab === 'accounts' && (
                <AccountsScreen
                  accounts={accounts}
                  quotas={quotas}
                  onRefresh={loadData}
                  onNavigateToSession={(sessionId) => {
                    useSessionStore.getState().setSearchQuery(sessionId);
                    setCurrentTab('sessions');
                  }}
                />
              )}

              {currentTab === 'models' && (
                <ModelsScreen
                  config={config}
                  onSaveConfig={(cfg) => {
                    // 服务商/模型/策略的持久化已由 ModelsScreen 内的专用 RPC 完成，
                    // 此处只需采用最新配置快照，避免重复全量保存 + 全量刷新带来的延迟。
                    applyConfig(cfg);
                  }}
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
                  config={config}
                  summary={summary}
                  onRefresh={loadData}
                  initialSection={settingsInitialSection}
                />
              )}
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
