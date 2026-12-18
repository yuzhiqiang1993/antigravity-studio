import { useState } from 'react';
import { useTranslation } from './i18n';
import { Sidebar } from './components/layout/Sidebar';
import { OverviewScreen } from './screens/Overview/OverviewScreen';
import { AccountsScreen } from './screens/Accounts/AccountsScreen';
import { ModelsScreen } from './screens/Models/ModelsScreen';
import { SessionScreen } from './screens/Sessions/SessionScreen';
import { UsageScreen } from './screens/Usage/UsageScreen';
import { preloadDefaultUsageStats } from './screens/Usage/hooks/useUsageQuery';
import { ActivityScreen } from './screens/Activity/ActivityScreen';
import { BackupScreen } from './screens/Backup/BackupScreen';
import { SettingsScreen } from './screens/Settings/SettingsScreen';
import type { SettingsSectionId } from './screens/Settings/components/SettingsSection';
import type { NavTab } from './types';
import { useSessionStore } from './stores/useSessionStore';

// 全局 UI 基础设施
import { StudioAmbientBackground } from './components/layout/StudioAmbientBackground';
import { AppSnackbarHost } from './components/layout/AppSnackbarHost';
import { ConfirmDialogHost } from './components/layout/ConfirmDialogHost';
import { ErrorBoundary } from './components/layout/ErrorBoundary';
import { useAppRuntime } from './hooks/useAppRuntime';
import { UpdateDialogHost } from './components/update/UpdateDialogHost';
import { NodeCheckDialogHost } from './components/network/NodeCheckDialogHost';
import { WelcomeGuideHost } from './components/onboarding/WelcomeGuideHost';

// 屏幕全部静态导入：本地内嵌资源没有网络往返，多解析约 500KB 只值几十毫秒，
// 换来的是切 Tab 无骨架、无加载过程。真正的重型弹窗仍按需加载。

export default function App() {
  const { s } = useTranslation();
  const [currentTab, setCurrentTab] = useState<NavTab>('overview');
  const [settingsInitialSection, setSettingsInitialSection] = useState<SettingsSectionId | undefined>();
  const [settingsSectionNonce, setSettingsSectionNonce] = useState(0);
  const [isSidebarCollapsed, setIsSidebarCollapsed] = useState(false);
  const [welcomeGuideOpen, setWelcomeGuideOpen] = useState(false);
  const loadData = useAppRuntime({
    currentTab, setCurrentTab, setIsSidebarCollapsed, preloadDefaultUsageStats,
  });

  const openNetworkSettings = () => {
    setSettingsInitialSection('network');
    setSettingsSectionNonce((n) => n + 1);
    setCurrentTab('settings');
  };

  const openGeneralSettings = () => {
    setSettingsInitialSection('general');
    setSettingsSectionNonce((n) => n + 1);
    setCurrentTab('settings');
  };

  return (
    <div className="h-screen w-screen overflow-hidden text-[var(--md-sys-color-on-background)] select-none font-sans">
      <StudioAmbientBackground>
        {/* Left Navigation Sidebar */}
        <Sidebar
          currentTab={currentTab}
          onSelectTab={(tab) => {
            if (tab === 'settings') {
              setSettingsInitialSection(undefined);
            }
            setCurrentTab(tab);
          }}
          onOpenNetworkSettings={openNetworkSettings}
          onOpenWelcomeGuide={() => setWelcomeGuideOpen(true)}
          isCollapsed={isSidebarCollapsed}
          onToggleCollapse={() => setIsSidebarCollapsed(!isSidebarCollapsed)}
        />

        {/* 主工作区：顶格沉浸式排布 */}
        <div className="flex flex-col flex-1 h-full min-w-0 overflow-hidden bg-transparent">
          <main className="flex-1 overflow-hidden relative">
            {/* 页面切换导航动效（180ms） */}
            <div key={currentTab} className="studio-navigation-enter h-full">
              {/* 错误边界保留：兑住渲染异常与弹窗 chunk 拉取失败（白屏）。
                  重试走整页重载：lazy 的 rejected promise 会被 React 缓存，原地重试无法恢复，
                  重载可重新拉取 index.html 与最新 hash 分包（升级后旧缓存引用的典型场景）。 */}
              <ErrorBoundary fallbackTitle={s.pageLoadFailed} labels={s} onReset={() => window.location.reload()}>
                {currentTab === 'overview' && (
                  <OverviewScreen
                    onRefresh={loadData}
                    onNavigateTab={setCurrentTab}
                    onOpenNetworkSettings={openNetworkSettings}
                  />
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
                    onOpenNetworkSettings={openNetworkSettings}
                  />
                )}

                {currentTab === 'sessions' && <SessionScreen />}

                {currentTab === 'usage' && (
                  <ErrorBoundary fallbackTitle={s.usagePageLoadFailed} labels={s}>
                    <UsageScreen
                      onNavigateToSession={(sessionId) => {
                        useSessionStore.getState().setSearchQuery(sessionId);
                        setCurrentTab('sessions');
                      }}
                    />
                  </ErrorBoundary>
                )}

                {currentTab === 'activity' && (
                  <ActivityScreen onOpenNetworkSettings={openNetworkSettings} />
                )}

                {currentTab === 'backup' && <BackupScreen />}

                {currentTab === 'settings' && (
                  <SettingsScreen
                    onRefresh={loadData}
                    initialSection={settingsInitialSection}
                    initialSectionNonce={settingsSectionNonce}
                  />
                )}
              </ErrorBoundary>
            </div>
          </main>
        </div>

        {/* 全局 UI 基础设施宿主（提示条、确认弹窗、更新弹窗、线路体检弹窗、首次上手引导） */}
        <AppSnackbarHost />
        <ConfirmDialogHost />
        <UpdateDialogHost />
        <NodeCheckDialogHost />
        <WelcomeGuideHost
          manualOpen={welcomeGuideOpen}
          onCloseManual={() => setWelcomeGuideOpen(false)}
          onOpenGeneralSettings={openGeneralSettings}
        />
      </StudioAmbientBackground>
    </div>
  );
}
