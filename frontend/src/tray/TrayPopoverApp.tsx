import React, { useCallback, useMemo, useState } from 'react';
import {
  AlertTriangle,
  ArrowUpCircle,
  CheckCircle2,
  Clock,
  Download,
  ExternalLink,
} from 'lucide-react';
import { StudioBrandMark } from '../components/ui/StudioBrandMark';
import { StudioSegmented } from '../components/ui/StudioSegmented';
import { StudioApi } from '../ipc/bindings';
import { usePrivacyStore } from '../stores/usePrivacyStore';
import { useAccountStore } from '../stores/useAccountStore';
import { useOverviewStore } from '../stores/useOverviewStore';
import { useInFlightSessionStore } from '../stores/useInFlightSessionStore';
import { normalizeTopologySessionsWithCache } from '../domain/topology/types';
import { useUpdateStore } from '../stores/useUpdateStore';
import {
  getDownloadProgressInfo,
  getUpdateEnforcement,
  updateAvailability,
} from '../domain/update/updatePresentation';
import { TrayDispatchView } from './TrayDispatchView';
import { TrayUsageView } from './TrayUsageView';
import {
  getTrayCopy,
  type TrayMainTab,
  type TrayCopy,
} from './trayTokens';
import {
  TrayAmbientGlow,
  TrayFooterBar,
  TrayGatewayStatusPill,
  trayFooterControls,
} from './TrayShellChrome';
import { useTrayFlyoutAutoSize } from './useTrayFlyoutAutoSize';
import { useTrayPopoverRuntime } from './useTrayPopoverRuntime';

const TRAY_POPOVER_BASE_WIDTH = 368;
const TRAY_POPOVER_BASE_HEIGHT = 600;

function useUpdatePill(copy: TrayCopy, inFlightCount: number) {
  const updateRelease = useUpdateStore((state) => state.activeRelease);
  const updateDownloadState = useUpdateStore((state) => state.downloadState);
  return useMemo(() => {
    if (!updateRelease?.has_update) return null;
    const version = updateRelease.latest_version;
    const { downloading, completed } = updateAvailability(updateRelease, updateDownloadState);

    if (downloading) {
      const progress = getDownloadProgressInfo(updateDownloadState);
      return {
        toneClass: 'studio-badge-active border hover:border-[var(--md-sys-color-primary)]',
        icon: <Download size={11} strokeWidth={2.2} className="shrink-0" />,
        label: progress.percent !== null ? `${progress.percent}%` : copy.footer.updateDownloading,
        title: copy.footer.updateDownloadingTooltip(version, progress.percent),
      };
    }

    if (completed) {
      const busy = inFlightCount > 0 && Boolean(updateRelease.can_auto_install);
      return {
        toneClass: busy
          ? 'studio-badge-warning border hover:border-[var(--studio-status-warning)]'
          : 'bg-[var(--md-sys-color-primary)] text-[var(--md-sys-color-on-primary)] border border-[var(--md-sys-color-primary)] hover:brightness-105',
        icon: busy ? (
          <Clock size={11} strokeWidth={2.2} className="shrink-0" />
        ) : (
          <CheckCircle2 size={11} strokeWidth={2.2} className="shrink-0" />
        ),
        label: copy.footer.updateReady,
        title: copy.footer.updateReadyTooltip(version),
      };
    }

    const enforcement = getUpdateEnforcement(updateRelease);
    const toneClass =
      enforcement === 'required'
        ? 'studio-badge-error border hover:border-[var(--studio-status-error)]'
        : enforcement === 'recommended'
          ? 'studio-badge-warning border hover:border-[var(--studio-status-warning)]'
          : 'studio-badge-active border hover:border-[var(--md-sys-color-primary)]';
    return {
      toneClass,
      icon:
        enforcement === 'required' ? (
          <AlertTriangle size={11} strokeWidth={2.2} className="shrink-0" />
        ) : (
          <ArrowUpCircle size={11} strokeWidth={2.2} className="shrink-0" />
        ),
      label: `v${version}`,
      title: copy.footer.updateAvailableTooltip(version),
    };
  }, [copy.footer, inFlightCount, updateDownloadState, updateRelease]);
}

function PopoverHeader({ copy, isOnline, proxyPort, inFlightCount, activeTab, handleTabChange }: {
  copy: TrayCopy; isOnline: boolean; proxyPort: number; inFlightCount: number;
  activeTab: TrayMainTab; handleTabChange: (tab: TrayMainTab) => void;
}) {
  return (
    <header className="relative z-10 px-3.5 pt-2.5 pb-2 flex items-center justify-between gap-2 shrink-0">
      <div className="flex items-center gap-2 min-w-0">
        <div className="flex items-center gap-1.5 min-w-0">
          <StudioBrandMark className="w-[18px] h-[18px] shrink-0" />
          <span className="text-[13.5px] font-semibold tracking-tight text-[var(--studio-text-primary)] truncate">
            Antigravity
          </span>
        </div>
        <TrayGatewayStatusPill
          isOnline={isOnline}
          proxyPort={proxyPort}
          inFlightCount={inFlightCount}
          offlineLabel={copy.header.offline}
          title={
            isOnline ? copy.header.gatewayTooltip(proxyPort, inFlightCount) : copy.header.offline
          }
        />
      </div>

      <div className="flex items-center justify-end shrink-0">
        <StudioSegmented<TrayMainTab>
          options={copy.mainTabs}
          value={activeTab}
          onChange={handleTabChange}
          size="xs"
          height={28}
          aria-label={copy.header.mainViewSwitchAria}
          className="rounded-lg shadow-2xs"
        />
      </div>
    </header>
  );
}

type PopoverRuntime = ReturnType<typeof useTrayPopoverRuntime>;

const DispatchPanel = React.memo(function DispatchPanel({
  copy, visible, language, isDark, relayConfig, appConfig,
}: Pick<PopoverRuntime, 'language' | 'isDark'> & Pick<PopoverRuntime['core'], 'relayConfig' | 'appConfig'> & {
  copy: TrayCopy;
  visible: boolean;
}) {
  const isPrivacyMode = usePrivacyStore((s) => visible && s.isPrivacyMode);
  const accounts = useAccountStore((state) => visible ? state.accounts : null);
  const quotas = useAccountStore((state) => visible ? state.quotas : null);
  const hostActiveEmails = useOverviewStore((state) => visible ? state.hostActiveEmails : null);
  const recentLogs = useOverviewStore((state) => visible ? state.recentLogs : null);
  // 切到用量页也要保留在途请求的起始时间，返回时不能重算会话耗时。
  const sessions = useInFlightSessionStore((state) => state.activeSessions);
  const [startedAt] = useState(() => new Map<string, number>());
  const activeSessions = useMemo(
    () => normalizeTopologySessionsWithCache(sessions, startedAt, appConfig),
    [sessions, startedAt, appConfig],
  );

  if (!visible || !accounts || !quotas || !hostActiveEmails || !recentLogs) return null;
  return (
    <TrayDispatchView
      copy={copy}
      language={language}
      isDark={isDark}
      isPrivacy={isPrivacyMode}
      relayEnabled={relayConfig.enabled}
      strategy={relayConfig.strategy}
      candidateMinPercent={relayConfig.candidate_min_percent}
      excludedAccountIds={relayConfig.excluded_account_ids}
      hostActiveEmails={hostActiveEmails}
      accounts={accounts}
      quotas={quotas}
      activeSessions={activeSessions}
      recentLogs={recentLogs}
      appConfig={appConfig}
    />
  );
});

export const TrayPopoverApp: React.FC = () => {
  const { language, isDark, activeTab, handleTabChange, core, usage } = useTrayPopoverRuntime();
  const { isOnline, proxyPort, inFlightCount, relayConfig, appConfig } = core;
  const { timeRange, setTimeRange, usageStats, loadFailed } = usage;
  const copy = useMemo(() => getTrayCopy(language), [language]);
  const handleOpenMainWindow = useCallback(() => {
    void StudioApi.showWindow();
  }, []);

  const handleOpenUpdateDialog = useCallback(() => {
    void StudioApi.openUpdateDialog().catch(() => {
      void StudioApi.showWindow();
    });
  }, []);

  const updatePill = useUpdatePill(copy, inFlightCount);
  const measurePopoverSize = useCallback(
    () => ({ width: TRAY_POPOVER_BASE_WIDTH, height: TRAY_POPOVER_BASE_HEIGHT }),
    []
  );
  useTrayFlyoutAutoSize({
    kind: 'panel',
    measure: measurePopoverSize,
  });

  return (
    <div className="tray-popover-root w-full h-screen min-w-0 overflow-hidden flex flex-col select-none rounded-[18px] relative bg-[var(--md-sys-color-surface)] text-[var(--studio-text-primary)] border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_60%,transparent)]">
      <TrayAmbientGlow roundedClass="rounded-[18px]" />

      {/* 1. 一体化精简顶栏 Header */}
      <PopoverHeader {...{ copy, isOnline, proxyPort, inFlightCount, activeTab, handleTabChange }} />

      {/* 2. 核心业务只读观测视图 */}
      <main className="relative z-10 flex-1 min-h-0 flex flex-col">
        <DispatchPanel visible={activeTab === 'dispatch'} {...{ copy, language, isDark, relayConfig, appConfig }} />
        {activeTab === 'usage' && (
          <TrayUsageView
            copy={copy}
            stats={usageStats}
            loadFailed={loadFailed}
            isDark={isDark}
            timeRange={timeRange}
            onTimeRangeChange={setTimeRange}
          />
        )}
      </main>

      {/* 3. 单行合并紧凑操作底栏 Footer */}
      <TrayFooterBar
        isDark={isDark}
        paddingClass="px-3.5"
        {...trayFooterControls(core, copy.footer)}
        extraActions={
          <>
            {updatePill && (
              <button
                type="button"
                onClick={handleOpenUpdateDialog}
                title={updatePill.title}
                aria-label={updatePill.title}
                className={`inline-flex h-5 max-w-[112px] items-center gap-1 rounded-full px-2 font-mono text-[11px] font-bold tabular-nums transition-all cursor-pointer active:scale-95 ${updatePill.toneClass}`}
              >
                {updatePill.icon}
                <span className="truncate">{updatePill.label}</span>
              </button>
            )}

            <button
              type="button"
              onClick={handleOpenMainWindow}
              className="inline-flex items-center gap-1 px-2 py-1 rounded-lg text-[11.5px] font-medium transition-colors cursor-pointer text-[var(--studio-text-secondary)] hover:text-[var(--studio-icon-hover)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_10%,transparent)] whitespace-nowrap"
            >
              <ExternalLink size={12.5} strokeWidth={1.9} />
              <span>{copy.isEn ? 'Studio' : '主窗口'}</span>
            </button>
          </>
        }
      />
    </div>
  );
};
