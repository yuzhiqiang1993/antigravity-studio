import React, { useCallback, useState, useRef } from "react";
import { useShallow } from "zustand/react/shallow";
import { Eye, EyeOff } from "lucide-react";
import type {
  AccountInfo,
  ActivityLog,
  HostDetailedStatus,
  SystemSummary,
  ActiveSessionTrack,
  AppConfig,
  NavTab,
} from "../../types";
import { StudioApi } from "../../ipc/bindings";
import { notify } from "../../stores/useNotificationStore";
import { dragRegionStyle, noDragStyle } from "../../utils/windowControls";
import { readErrorMessage } from "../../utils/errorMessage";
import { resolveGatewayPort } from "../../utils/gatewayPort";

import { OverviewTopologySection } from "./components/OverviewTopologySection";
import { HostDiscoveryDialog } from "./components/HostDiscoveryDialog";
import { ExternalEnvironmentNoticeBanner } from "./components/ExternalEnvironmentNoticeBanner";
import {
  HostComposerCdpDialog,
  HostComposerCdpHeaderControl,
} from "../../components/HostComposerCdpPanel";
import { UpstreamHealthHeaderControl } from "./components/UpstreamHealthHeaderControl";
import { HostLaunchPreflightDialog } from "./components/HostLaunchPreflightDialog";
import { HostRestartGuideDialog } from "./components/HostRestartGuideDialog";
import { useCustomHostPathDialog } from "../../components/CustomHostPathDialog";
import { useOverviewStore } from "../../stores/useOverviewStore";
import { useConfigStore } from "../../stores/useConfigStore";
import { usePrivacyStore } from "../../stores/usePrivacyStore";
import { useIsDarkTheme } from "../../hooks/useIsDarkTheme";
import { useTranslation } from "../../i18n";
import type { HostKey } from "../../domain/topology/types";

interface OverviewScreenProps {
  summary?: SystemSummary | null;
  accounts?: AccountInfo[];
  recentLogs?: ActivityLog[];
  hosts?: HostDetailedStatus[];
  activeSessions?: ActiveSessionTrack[];
  config?: AppConfig | null;
  onRefresh?: () => void;
  onNavigateTab?: (tab: NavTab) => void;
  onOpenNetworkSettings?: () => void;
}
import {
  useHostDetection,
  useHostOperations,
} from './useOverviewHostControls';

function OverviewHeader({ s, isPrivacyMode, togglePrivacyMode, onOpen, onOpenNetworkSettings, onNavigateTab }: {
  s: ReturnType<typeof useTranslation>['s'];
  isPrivacyMode: boolean;
  togglePrivacyMode: () => void;
  onOpen: () => void;
  onOpenNetworkSettings?: () => void;
  onNavigateTab?: (tab: NavTab) => void;
}) {
  return (
    <div
      className="shrink-0 px-8 pt-7 pb-3 z-20 cursor-default select-none app-region-drag"
      data-app-region="drag"
      style={dragRegionStyle}
    >
      <div className="flex items-center justify-between min-h-[36px]">
        <h1 className="text-2xl font-bold text-[var(--studio-text-accent)] tracking-tight select-none">{s.navOverview}</h1>
        <div
          className="flex items-center gap-2 app-region-no-drag"
          data-app-region="no-drag"
          style={noDragStyle}
        >
          <UpstreamHealthHeaderControl
            onOpenNetworkSettings={onOpenNetworkSettings}
            onNavigateToModels={onNavigateTab ? () => onNavigateTab('models') : undefined}
            onNavigateToAccounts={onNavigateTab ? () => onNavigateTab('accounts') : undefined}
          />
          <HostComposerCdpHeaderControl
            onOpenDialog={onOpen}
          />
          <button
            type="button"
            style={noDragStyle}
            onClick={togglePrivacyMode}
            className={`inline-flex h-[30px] items-center gap-1.5 rounded-lg border px-2.5 text-xs font-semibold transition-all cursor-pointer active:scale-95 ${
              isPrivacyMode
                ? 'bg-[var(--studio-badge-active-bg)] text-[var(--studio-badge-active-fg)] border-[var(--studio-badge-active-border)] shadow-2xs hover:bg-[var(--studio-badge-active-hover-bg)]'
                : 'border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface-container-low)] dark:bg-[var(--md-sys-color-surface-container)] text-[var(--studio-text-secondary)] hover:border-[var(--md-sys-color-outline)] hover:bg-[var(--md-sys-color-surface-container-high)] hover:text-[var(--studio-text-primary)]'
            }`}
            title={isPrivacyMode ? (s.privacyModeTooltipOn || '退出隐私模式（显示完整项目、会话与账号）') : (s.privacyModeTooltipOff || '开启隐私脱敏模式（脱敏项目、会话与账号，方便截图分享）')}
          >
            {isPrivacyMode ? <EyeOff size={14} className="text-[var(--studio-badge-active-fg)]" /> : <Eye size={14} />}
            <span>{isPrivacyMode ? (s.privacyModeOn || '隐私模式已开') : (s.privacyModeOff || '隐私模式')}</span>
          </button>
        </div>
      </div>
    </div>
  );
}

function OverviewDialogs({
  isDark,
  hosts,
  showComposerCdpDialog,
  onCloseComposerCdp,
  showDiscoveryDialog,
  onCloseDiscovery,
  configurePath,
  customPathDialog,
  hostOps,
  onOpenNetworkSettings,
  onNavigateTab,
}: {
  isDark: boolean;
  hosts: HostDetailedStatus[];
  showComposerCdpDialog: boolean;
  onCloseComposerCdp: () => void;
  showDiscoveryDialog: boolean;
  onCloseDiscovery: () => void;
  configurePath: (k: HostKey, title?: string) => void;
  customPathDialog: React.ReactNode;
  hostOps: ReturnType<typeof useHostOperations>;
  onOpenNetworkSettings?: () => void;
  onNavigateTab?: (tab: NavTab) => void;
}) {
  return (
    <>
      {showComposerCdpDialog && <HostComposerCdpDialog isDark={isDark} onDismiss={onCloseComposerCdp} />}
      {showDiscoveryDialog && (
        <HostDiscoveryDialog hosts={hosts} onDismiss={onCloseDiscovery} onConfigurePath={configurePath} />
      )}
      {customPathDialog}
      {hostOps.restartGuidePrompt && (
        <HostRestartGuideDialog
          hostKey={hostOps.restartGuidePrompt.hostKey}
          hostName={hostOps.restartGuidePrompt.hostTitle}
          mode={hostOps.restartGuidePrompt.mode}
          isRestarting={hostOps.isRestartingFromGuide}
          onRestartNow={() => { void hostOps.handleRestartFromGuide(); }}
          onDismiss={hostOps.dismissRestartGuide}
        />
      )}
      {hostOps.preflightPrompt && (
        <HostLaunchPreflightDialog
          hostName={hostOps.preflightPrompt.hostTitle}
          result={hostOps.preflightPrompt.result}
          isRetrying={hostOps.isRetryingPreflight}
          onRetryAndLaunch={() => { void hostOps.handleRetryPreflightAndLaunch(); }}
          onForceLaunch={() => { void hostOps.handleForceLaunchFromPreflight(); }}
          onOpenNetworkSettings={onOpenNetworkSettings}
          onOpenAccounts={onNavigateTab ? () => onNavigateTab('accounts') : undefined}
          onDismiss={hostOps.dismissPreflightPrompt}
        />
      )}
    </>
  );
}

function useOverviewConfigSlice() {
  return useConfigStore(
    useShallow((st) =>
      st.config
        ? {
            go_proxy_port: st.config.go_proxy_port,
            custom_host_paths: st.config.custom_host_paths,
            custom_host_launch_args: st.config.custom_host_launch_args,
          }
        : null
    )
  );
}

export const OverviewScreen: React.FC<OverviewScreenProps> = ({
  summary: propSummary,
  recentLogs: propRecentLogs,
  hosts: propHosts,
  activeSessions: propActiveSessions,
  config: propConfig,
  onRefresh = () => {},
  onNavigateTab,
  onOpenNetworkSettings,
}) => {
  const storeSummary = useOverviewStore((st) => st.summary);
  const storeHosts = useOverviewStore((st) => st.hosts);
  const storeConfig = useOverviewConfigSlice();

  const config = propConfig ?? storeConfig;
  const summary = propSummary ?? storeSummary;
  const hosts = propHosts ?? storeHosts;
  const translation = useTranslation();
  const { t, s } = translation;
  const isPrivacyMode = usePrivacyStore((state) => state.isPrivacyMode);
  const togglePrivacyMode = usePrivacyStore((state) => state.togglePrivacyMode);
  const isDark = useIsDarkTheme();

  const [tickerCollapsed, setTickerCollapsed] = useState(false);
  const [showDiscoveryDialog, setShowDiscoveryDialog] = useState(false);
  const [showComposerCdpDialog, setShowComposerCdpDialog] = useState(false);
  const contentRef = useRef<HTMLDivElement | null>(null);
  // 端口口径统一走 resolveGatewayPort：真实监听端口 > 配置端口 > Go 版默认端口
  const port = resolveGatewayPort(summary?.proxy_port, config?.go_proxy_port);
  const { hostMap, externalEndpoints, refreshingHost, handleRefreshHost } = useHostDetection(hosts, onRefresh, s);
  const hostOps = useHostOperations(translation);
  const { openHostPathDialog: configurePath, hostPathDialog: dialog } = useCustomHostPathDialog({ config, hostMap, onSaved: onRefresh });
  const handleMigrateEnvironment = async () => {
    try {
      await StudioApi.migrateSharedHostEnvironment();
      notify.success(t('overviewEnvMigratedSuccess'));
      onRefresh();
    } catch (err) {
      notify.error(t('overviewEnvMigrateFailed', { error: readErrorMessage(err) || s.commonUnknownError || "未知错误" }));
    }
  };

  const tRef = useRef(t);
  tRef.current = t;
  const handleCopyAddress = useCallback(() => {
    navigator.clipboard.writeText(`http://127.0.0.1:${port}`);
    notify.success(tRef.current('overviewProxyAddressCopied'));
  }, [port]);

  const handleOpenComposerDialog = useCallback(() => setShowComposerCdpDialog(true), []);
  const handleViewAllLogs = useCallback(() => onNavigateTab?.('activity'), [onNavigateTab]);

  return (
    <div className="flex flex-col h-full overflow-hidden bg-transparent text-[var(--md-sys-color-on-background)] select-none">
      {/* 顶部固定 Header 区域：页面标题（固定在顶部，不参与上下滚动） */}
      <OverviewHeader
        s={s}
        isPrivacyMode={isPrivacyMode}
        togglePrivacyMode={togglePrivacyMode}
        onOpen={handleOpenComposerDialog}
        onOpenNetworkSettings={onOpenNetworkSettings}
        onNavigateTab={onNavigateTab}
      />

      {/* 主体内容滚动容器 */}
      <div ref={contentRef} className="flex-1 min-h-0 overflow-y-auto px-8 pb-12 space-y-6">
        {/* 核心调度拓扑大盘：左侧宿主接驳通道 + 中央网关中枢 + 右侧目标模型 + 底部调度信息 */}
        <OverviewTopologySection
          hosts={hosts}
          activeSessions={propActiveSessions}
          summary={summary}
          recentLogs={propRecentLogs}
          isDark={isDark}
          isPrivacy={isPrivacyMode}
          isTickerCollapsed={tickerCollapsed}
          onTickerCollapseChange={setTickerCollapsed}
          onViewAllLogs={handleViewAllLogs}

          onCopyAddress={handleCopyAddress}
          actualPort={port}
          operatingHost={hostOps.operatingHost}
          refreshingHost={refreshingHost}
          onToggleProxy={hostOps.handleToggleProxy}
          onControlHost={hostOps.handleControlHost}
          onRefreshHost={handleRefreshHost}
          onConfigurePath={configurePath}
        />

        {/* 外部环境变量冲突预警条 */}
        {externalEndpoints.map((endpoint) => (
          <ExternalEnvironmentNoticeBanner
            key={endpoint}
            endpoint={endpoint}
            onMigrate={handleMigrateEnvironment}
            isDark={isDark}
          />
        ))}
      </div>

      <OverviewDialogs
        isDark={isDark}
        hosts={hosts}
        showComposerCdpDialog={showComposerCdpDialog}
        onCloseComposerCdp={() => setShowComposerCdpDialog(false)}
        showDiscoveryDialog={showDiscoveryDialog}
        onCloseDiscovery={() => setShowDiscoveryDialog(false)}
        configurePath={configurePath}
        customPathDialog={dialog}
        hostOps={hostOps}
        onOpenNetworkSettings={onOpenNetworkSettings}
        onNavigateTab={onNavigateTab}
      />
    </div>
  );
};
