import type React from 'react';
import { translateMessage } from '../i18n/lookup';
import type { I18nKey } from '../i18n/types';
import {
  accountPoolStrategyLabel,
  normalizeAccountPoolStrategy,
  type AccountPoolRelayStrategy,
} from '../domain/quota/accountPoolStrategy';

export type TrayMainTab = 'dispatch' | 'usage';
export type TrayTimeRange = 'today' | '7d' | '30d';
export type TrayTrendMetric = 'tokens' | 'calls' | 'cost';
export type TrayLanguage = 'zh-CN' | 'en-US';

export const TRAY_ACTIVE_TAB_STORAGE_KEY = 'studio.tray.activeTab';

export type TrayCopy = ReturnType<typeof getTrayCopy>;

const STRATEGY_SUMMARY_KEYS: Record<AccountPoolRelayStrategy, I18nKey> = {
  FAILOVER_RELAY: 'trayStrategySummaryFailoverRelay',
  RESET_FIRST: 'trayStrategySummaryResetFirst',
  STICKY_SESSION: 'trayStrategySummaryStickySession',
  ROUND_ROBIN: 'trayStrategySummaryRoundRobin',
};

export function resolvePoolStrategyDisplay(
  strategy: string | null | undefined,
  language: TrayLanguage
): { label: string; summary: string } {
  const normalized = normalizeAccountPoolStrategy(strategy);
  const label = accountPoolStrategyLabel(normalized, undefined, language);
  return {
    label,
    summary: translateMessage(language, STRATEGY_SUMMARY_KEYS[normalized]),
  };
}

export function getTrayCopy(language: TrayLanguage) {
  const t = (key: I18nKey, params?: Record<string, string | number>) =>
    translateMessage(language, key, params);
  return {
    isEn: language === 'en-US',
    mainTabs: [
      { value: 'dispatch', label: t('trayTabDispatch') },
      { value: 'usage', label: t('trayTabUsage') },
    ] satisfies Array<{ value: TrayMainTab; label: string }>,
    timeRanges: [
      { value: 'today', label: t('trayRangeToday') },
      { value: '7d', label: t('trayRange7d') },
      { value: '30d', label: t('trayRange30d') },
    ] satisfies Array<{ value: TrayTimeRange; label: string }>,
    trendMetrics: [
      { value: 'tokens', label: t('trayMetricTokens') },
      { value: 'calls', label: t('trayMetricCalls') },
      { value: 'cost', label: t('trayMetricCost') },
    ] satisfies Array<{ value: TrayTrendMetric; label: string }>,
    header: {
      offline: t('trayHeaderOffline'),
      gatewayTooltip: (port: number, inFlight: number) =>
        inFlight > 0
          ? t('trayHeaderGatewayActiveTooltip', { port, inFlight })
          : t('trayHeaderGatewayOnlineTooltip', { port }),
      mainViewSwitchAria: t('trayHeaderMainViewSwitchAria'),
    },
    usage: {
      timeRangeAria: t('trayUsageTimeRangeAria'),
      trendMetricAria: t('trayUsageTrendMetricAria'),
      loadingTrend: t('trayUsageLoadingTrend'),
      refreshFailed: t('usageRefreshFailedNotice'),
      unpriced: t('usageCostUnavailable'),
      emptyTrend: t('trayUsageEmptyTrend'),
      hoverCalls: (val: string) => t('trayUsageHoverCalls', { val }),
    },
    dispatch: {
      schedulingTitle: t('trayDispatchSchedulingTitle'),
      poolCountLabel: (count: number) => t('trayDispatchPoolCountLabel', { count }),
      thresholdBadge: (pct: number) => t('trayDispatchThresholdBadge', { pct }),
      disabledBadge: t('trayDispatchDisabledBadge'),
      disabledSummary: t('trayDispatchDisabledSummary'),
      noHostAccount: t('trayDispatchNoHostAccount'),
      fiveHourPrefix: t('trayDispatchFiveHourPrefix'),
      weeklyPrefix: t('trayDispatchWeeklyPrefix'),
      strategyNoteToggle: t('trayDispatchStrategyNoteToggle'),
      recentLogsTitle: t('trayDispatchRecentLogsTitle'),
      filterAll: (n: number) => t('trayDispatchFilterAll', { count: n }),
      filterErrors: (n: number) => t('trayDispatchFilterErrors', { count: n }),
      subagentBadge: t('trayDispatchSubagentBadge'),
      thirdPartyService: t('trayDispatchThirdPartyService'),
      strategyUnrecorded: t('trayDispatchStrategyUnrecorded'),
      inFlightStatus: t('trayDispatchInFlightStatus'),
      cacheBadge: (pct: number) => t('trayDispatchCacheBadge', { pct }),
      emptyLogs: t('trayDispatchEmptyLogs'),
      emptyErrorLogs: t('trayDispatchEmptyErrorLogs'),
      credentialExpired: t('trayDispatchCredentialExpired'),
      forbidden403: t('trayDispatchForbidden403'),
      pendingFetch: t('trayDispatchPendingFetch'),
      fetchError: t('trayDispatchFetchError'),
      detailHost: t('trayDispatchDetailHost'),
      detailServing: t('trayDispatchDetailServing'),
    },
    footer: {
      lightweightMode: t('trayFooterLightweightMode'),
      lightweightHint: t('trayFooterLightweightHint'),
      quit: t('trayFooterQuit'),
      updateReady: t('trayFooterUpdateReady'),
      updateDownloading: t('trayFooterUpdateDownloading'),
      updateAvailableTooltip: (version: string) => t('trayFooterUpdateAvailableTooltip', { version }),
      updateReadyTooltip: (version: string) => t('trayFooterUpdateReadyTooltip', { version }),
      updateDownloadingTooltip: (version: string, pct: number | null) =>
        pct !== null
          ? t('trayFooterUpdateDownloadingPctTooltip', { version, pct })
          : t('trayFooterUpdateDownloadingTooltip', { version }),
    },
    contextMenu: {
      schedulingTitle: t('trayMenuSchedulingTitle'),
      primaryOnly: t('trayMenuPrimaryOnly'),
      needMoreAccountsTooltip: (count: number, reason?: string | null) => {
        if (reason === 'empty_pool') return t('trayMenuNeedMoreEmptyPool');
        if (reason === 'host_only_pool') return t('trayMenuNeedMoreHostOnlyPool');
        return count === 1
          ? t('trayMenuNeedMoreSingleAccount')
          : t('trayMenuNeedMoreNoAccounts');
      },
      openTrayPanel: t('trayMenuOpenTrayPanel'),
      openMainWindow: t('trayMenuOpenMainWindow'),
      hideMainWindow: t('trayMenuHideMainWindow'),
      quitApp: t('trayMenuQuitApp'),
    },
  };
}

/**
 * Bento 卡片与顶部态势容器的主题着色表面样式（随白曜/赤霞/绿岚/蓝海 × 浅色/深色自动切换）。
 */
export function getTrayBentoCardStyle(isDark: boolean): React.CSSProperties {
  return {
    background: isDark
      ? 'color-mix(in srgb, var(--md-sys-color-surface-container-high) 58%, var(--md-sys-color-surface-container))'
      : 'color-mix(in srgb, var(--md-sys-color-surface-variant) 56%, var(--md-sys-color-surface))',
    border: '1px solid color-mix(in srgb, var(--md-sys-color-outline-variant) 48%, transparent)',
  };
}

/**
 * 单一规整账本列表容器表面样式（高对比清晰底色 + 1px 边框，内部配合 divide-y 分割行）。
 */
export function getTrayLedgerContainerStyle(isDark: boolean): React.CSSProperties {
  return {
    background: isDark
      ? 'color-mix(in srgb, var(--md-sys-color-surface-container) 78%, var(--md-sys-color-surface))'
      : 'color-mix(in srgb, var(--md-sys-color-surface) 94%, var(--md-sys-color-surface-variant))',
    border: '1px solid color-mix(in srgb, var(--md-sys-color-outline-variant) 55%, transparent)',
  };
}
