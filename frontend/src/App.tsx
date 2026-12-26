import { memo, useCallback, useEffect, useState } from 'react';
import { useTranslation } from './i18n';
import { Sidebar } from './components/layout/Sidebar';
import { OverviewScreen } from './screens/Overview/OverviewScreen';
import { AccountsScreen } from './screens/Accounts/AccountsScreen';
import { ModelsScreen } from './screens/Models/ModelsScreen';
import { SessionScreen } from './screens/Sessions/SessionScreen';
import { UsageScreen } from './screens/Usage/UsageScreen';
import { createUsageRuntime } from './screens/Usage/hooks/useUsageQuery';
import { ActivityScreen } from './screens/Activity/ActivityScreen';
import { BackupScreen } from './screens/Backup/BackupScreen';
import { CustomizeScreen } from './screens/Customize/CustomizeScreen';
import { AnnouncementsScreen } from './screens/Announcements/AnnouncementsScreen';
import { SettingsScreen } from './screens/Settings/SettingsScreen';
import type { SettingsSectionId } from './screens/Settings/components/SettingsSection';
import type { NavTab } from './types';
import { useSessionStore } from './stores/useSessionStore';
import { useUsageStore } from './stores/useUsageStore';
import type { QuotaValueFamilyKey, QuotaValueTierKey } from './domain/usage/quotaValueLogic';

// 全局 UI 基础设施
import { StudioAmbientBackground } from './components/layout/StudioAmbientBackground';
import { AnnouncementHubDialog } from './components/announcements/AnnouncementHubDialog';
import { AppSnackbarHost } from './components/layout/AppSnackbarHost';
import { ConfirmDialogHost } from './components/layout/ConfirmDialogHost';
import { ErrorBoundary } from './components/layout/ErrorBoundary';
import { createDisplayClocks, DisplayClocks } from './hooks/useDisplayClocks';
import { useAppRuntime } from './hooks/useAppRuntime';
import { UpdateDialogHost } from './components/update/UpdateDialogHost';
import { NodeCheckDialogHost } from './components/network/NodeCheckDialogHost';
import { WelcomeGuideHost } from './components/onboarding/WelcomeGuideHost';

// 屏幕全部静态导入：本地内嵌资源没有网络往返，多解析约 500KB 只值几十毫秒，
// 换来的是切 Tab 无骨架、无加载过程。真正的重型弹窗仍按需加载。

export default function App() {
  const { s } = useTranslation();
  const [clocks] = useState(createDisplayClocks);
  const [usage] = useState(createUsageRuntime);
  useEffect(() => () => usage.controller.dispose(), [usage]);
  const [currentTab, setCurrentTab] = useState<NavTab>('overview');
  const [settingsInitialSection, setSettingsInitialSection] = useState<SettingsSectionId | undefined>();
  const [settingsSectionNonce, setSettingsSectionNonce] = useState(0);
  const [isSidebarCollapsed, setIsSidebarCollapsed] = useState(false);
  const [welcomeGuideOpen, setWelcomeGuideOpen] = useState(false);
  const loadData = useAppRuntime({
    currentTab, setCurrentTab, setIsSidebarCollapsed, preloadDefaultUsageStats: usage.preload,
  });

  const openNetworkSettings = useCallback(() => {
    setSettingsInitialSection('network');
    setSettingsSectionNonce((n) => n + 1);
    setCurrentTab('settings');
  }, []);

  const openDataSettings = useCallback(() => {
    setSettingsInitialSection('data');
    setSettingsSectionNonce((n) => n + 1);
    setCurrentTab('settings');
  }, []);

  const openQuotaValueView = useCallback((opts?: { family?: QuotaValueFamilyKey; tier?: QuotaValueTierKey }) => {
    useUsageStore.getState().openQuotaValueView(opts);
    setCurrentTab('usage');
  }, []);

  return (
    <div className="h-screen w-screen overflow-hidden text-[var(--md-sys-color-on-background)] select-none font-sans">
      <StudioAmbientBackground className={isSidebarCollapsed ? '[--studio-sidebar-width:92px]' : '[--studio-sidebar-width:228px]'}>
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
          <main className="studio-workspace flex-1 overflow-hidden relative">
            {/* 页面切换导航动效（180ms） */}
            <div key={currentTab} className="studio-navigation-enter h-full">
              {/* 错误边界保留：兑住渲染异常与弹窗 chunk 拉取失败（白屏）。
                  重试走整页重载：lazy 的 rejected promise 会被 React 缓存，原地重试无法恢复，
                  重载可重新拉取 index.html 与最新 hash 分包（升级后旧缓存引用的典型场景）。 */}
              <ErrorBoundary fallbackTitle={s.pageLoadFailed} labels={s} onReset={() => window.location.reload()}>
                <DisplayClocks value={clocks}>
                  <ActiveScreen
                    usageController={usage.controller}
                    currentTab={currentTab}
                    onRefresh={loadData}
                    onNavigateTab={setCurrentTab}
                    onOpenNetworkSettings={openNetworkSettings}
                    onOpenDataSettings={openDataSettings}
                    onOpenQuotaValue={openQuotaValueView}
                    settingsInitialSection={settingsInitialSection}
                    settingsSectionNonce={settingsSectionNonce}
                  />
                </DisplayClocks>
              </ErrorBoundary>
            </div>
          </main>
        </div>

        {/* 全局 UI 基础设施宿主（提示条、确认弹窗、更新弹窗、线路体检弹窗、首次上手引导） */}
        <AppSnackbarHost />
        <ConfirmDialogHost />
        <UpdateDialogHost />
        <AnnouncementHubDialog currentTab={currentTab} onNavigateTab={setCurrentTab} />
        <NodeCheckDialogHost />
        <WelcomeGuideHost
          manualOpen={welcomeGuideOpen}
          onCloseManual={() => setWelcomeGuideOpen(false)}
        />
      </StudioAmbientBackground>
    </div>
  );
}

interface ActiveScreenProps {
  usageController: ReturnType<typeof createUsageRuntime>['controller'];
  currentTab: NavTab;
  onRefresh: () => void;
  onNavigateTab: (tab: NavTab) => void;
  onOpenNetworkSettings: () => void;
  onOpenDataSettings: () => void;
  onOpenQuotaValue: (opts?: { family?: QuotaValueFamilyKey; tier?: QuotaValueTierKey }) => void;
  settingsInitialSection?: SettingsSectionId;
  settingsSectionNonce: number;
}

// 折叠侧栏或打开引导时，保留当前页和列表的渲染结果。
const ActiveScreen = memo(function ActiveScreen({
  currentTab, usageController, onRefresh, onNavigateTab, onOpenNetworkSettings, onOpenDataSettings, onOpenQuotaValue, settingsInitialSection, settingsSectionNonce,
}: ActiveScreenProps) {
  const { s } = useTranslation();
  const onNavigateToSession = useCallback((sessionId: string) => {
    useSessionStore.getState().setSearchQuery(sessionId);
    onNavigateTab('sessions');
  }, [onNavigateTab]);

  switch (currentTab) {
    case 'overview':
      return (
        <OverviewScreen
          onRefresh={onRefresh}
          onNavigateTab={onNavigateTab}
          onOpenNetworkSettings={onOpenNetworkSettings}
        />
      );
    case 'accounts':
      return (
        <AccountsScreen
          onRefresh={onRefresh}
          onNavigateToSession={onNavigateToSession}
          onOpenQuotaValue={onOpenQuotaValue}
        />
      );
    case 'models':
      return (
        <ModelsScreen
          onNavigateToAccounts={() => onNavigateTab('accounts')}
          onOpenNetworkSettings={onOpenNetworkSettings}
        />
      );
    case 'sessions':
      return <SessionScreen />;
    case 'usage':
      return (
        <ErrorBoundary fallbackTitle={s.usagePageLoadFailed} labels={s}>
          <UsageScreen
            controller={usageController}
            onNavigateToSession={onNavigateToSession}
            onOpenDataSettings={onOpenDataSettings}
          />
        </ErrorBoundary>
      );
    case 'activity':
      return <ActivityScreen onOpenNetworkSettings={onOpenNetworkSettings} />;
    case 'backup':
      return <BackupScreen />;
    case 'customize':
      return <CustomizeScreen onRefresh={onRefresh} />;
    case 'announcements':
      return <AnnouncementsScreen onNavigateTab={onNavigateTab} />;
    case 'settings':
      return (
        <SettingsScreen
          onRefresh={onRefresh}
          initialSection={settingsInitialSection}
          initialSectionNonce={settingsSectionNonce}
        />
      );
  }
});
