import type React from 'react';
import type { AccountPoolRelayConfig } from '../types/ipc';
import { translateMessage } from '../i18n/lookup';
import type { I18nKey } from '../i18n/types';
import {
  DEFAULT_ACCOUNT_POOL_STRATEGY,
  accountPoolStrategyLabel,
  type AccountPoolRelayStrategy,
} from '../utils/accountPoolStrategy';

export const DEFAULT_RELAY_CONFIG: AccountPoolRelayConfig = {
  enabled: true,
  model_dispatch_enabled: false,
  strategy: DEFAULT_ACCOUNT_POOL_STRATEGY,
  excluded_account_ids: [],
  candidate_min_percent: 5,
  rate_limit_cooldown_seconds: 60,
};

export type TrayMainTab = 'dispatch' | 'usage';
export type TrayTimeRange = 'today' | '7d' | '30d';
export type TrayTrendMetric = 'tokens' | 'calls' | 'cost';
export type TrayLanguage = 'zh-CN' | 'en-US';

export const TRAY_ACTIVE_TAB_STORAGE_KEY = 'studio.tray.activeTab';

export interface TrayCopy {
  isEn: boolean;
  mainTabs: Array<{ value: TrayMainTab; label: string }>;
  timeRanges: Array<{ value: TrayTimeRange; label: string }>;
  trendMetrics: Array<{ value: TrayTrendMetric; label: string }>;
  header: {
    inFlight: (n: number) => string;
    offline: string;
    gatewayTooltip: (port: number, inFlight: number) => string;
    refreshTitle: string;
    openSettingsTitle: string;
    mainViewSwitchAria: string;
  };
  usage: {
    timeRangeAria: string;
    trendMetricAria: string;
    totalCost: string;
    approxUsd: (val: string) => string;
    totalCalls: string;
    conversations: (val: string) => string;
    realTokens: string;
    inputOutput: (inp: string, out: string) => string;
    cacheHitRate: string;
    cacheCreateRead: (write: string, read: string) => string;
    trendTitle: (rangeLabel: string) => string;
    loadingTrend: string;
    emptyTrend: string;
    hoverCalls: (val: string) => string;
  };
  dispatch: {
    schedulingTitle: string;
    poolCountLabel: (count: number) => string;
    thresholdBadge: (pct: number) => string;
    disabledBadge: string;
    disabledSummary: string;
    hostAccountLabel: string;
    noHostAccount: string;
    noPoolQuota: string;
    fiveHourPrefix: string;
    weeklyPrefix: string;
    argonPrefix: string;
    strategyNoteToggle: string;
    recentLogsTitle: string;
    filterAll: (n: number) => string;
    filterErrors: (n: number) => string;
    subagentBadge: string;
    thirdPartyService: string;
    strategyUnrecorded: string;
    inFlightStatus: string;
    cacheBadge: (pct: number) => string;
    emptyLogs: string;
    emptyErrorLogs: string;
    credentialExpired: string;
    forbidden403: string;
    pendingFetch: string;
    fetchError: string;
    detailHost: string;
    detailServing: string;
    detailRequested: string;
    detailResponse: string;
    detailTokens: string;
    detailDuration: string;
  };
  footer: {
    lightweightMode: string;
    lightweightHint: string;
    openMainWindow: string;
    quit: string;
    updateReady: string;
    updateDownloading: string;
    updateAvailableTooltip: (version: string) => string;
    updateReadyTooltip: (version: string) => string;
    updateDownloadingTooltip: (version: string, pct: number | null) => string;
  };
  contextMenu: {
    schedulingTitle: string;
    primaryOnly: string;
    needMoreAccountsTooltip: (count: number, reason?: string | null) => string;
    modelDispatchTitle: string;
    modelDispatchTooltip: string;
    modelDispatchNeedsConfigHint: string;
    openTrayPanel: string;
    openMainWindow: string;
    hideMainWindow: string;
    quitApp: string;
  };
}

const STRATEGY_SUMMARY_KEYS: Record<AccountPoolRelayStrategy, I18nKey> = {
  FAILOVER_RELAY: 'trayStrategySummaryFailoverRelay',
  RESET_FIRST: 'trayStrategySummaryResetFirst',
  STICKY_SESSION: 'trayStrategySummaryStickySession',
  ROUND_ROBIN: 'trayStrategySummaryRoundRobin',
};

export function normalizePoolStrategy(
  strategy: string | null | undefined
): AccountPoolRelayStrategy {
  const raw = (strategy ?? '').trim().toUpperCase();
  if (raw === 'SWRR' || raw === 'ROUND_ROBIN') return 'ROUND_ROBIN';
  if (raw === 'RESET_FIRST') return 'RESET_FIRST';
  if (raw === 'STICKY_SESSION') return 'STICKY_SESSION';
  if (raw === 'FAILOVER_RELAY') return 'FAILOVER_RELAY';
  return DEFAULT_ACCOUNT_POOL_STRATEGY;
}

export function resolvePoolStrategyDisplay(
  strategy: string | null | undefined,
  language: TrayLanguage
): { label: string; summary: string } {
  const normalized = normalizePoolStrategy(strategy);
  const label = accountPoolStrategyLabel(normalized, undefined, language);
  return {
    label,
    summary: translateMessage(language, STRATEGY_SUMMARY_KEYS[normalized]),
  };
}

export function getTrayCopy(language: TrayLanguage): TrayCopy {
  const t = (key: I18nKey, params?: Record<string, string | number>) =>
    translateMessage(language, key, params);
  return {
    isEn: language === 'en-US',
    mainTabs: [
      { value: 'dispatch', label: t('trayTabDispatch') },
      { value: 'usage', label: t('trayTabUsage') },
    ],
    timeRanges: [
      { value: 'today', label: t('trayRangeToday') },
      { value: '7d', label: t('trayRange7d') },
      { value: '30d', label: t('trayRange30d') },
    ],
    trendMetrics: [
      { value: 'tokens', label: t('trayMetricTokens') },
      { value: 'calls', label: t('trayMetricCalls') },
      { value: 'cost', label: t('trayMetricCost') },
    ],
    header: {
      inFlight: (n) => t('trayHeaderInFlight', { count: n }),
      offline: t('trayHeaderOffline'),
      gatewayTooltip: (port, inFlight) =>
        inFlight > 0
          ? t('trayHeaderGatewayActiveTooltip', { port, inFlight })
          : t('trayHeaderGatewayOnlineTooltip', { port }),
      refreshTitle: t('trayHeaderRefreshTitle'),
      openSettingsTitle: t('trayHeaderOpenSettingsTitle'),
      mainViewSwitchAria: t('trayHeaderMainViewSwitchAria'),
    },
    usage: {
      timeRangeAria: t('trayUsageTimeRangeAria'),
      trendMetricAria: t('trayUsageTrendMetricAria'),
      totalCost: t('trayUsageTotalCost'),
      approxUsd: (val) => t('trayUsageApproxUsd', { val }),
      totalCalls: t('trayUsageTotalCalls'),
      conversations: (val) => t('trayUsageConversations', { val }),
      realTokens: t('trayUsageRealTokens'),
      inputOutput: (inp, out) => t('trayUsageInputOutput', { inp, out }),
      cacheHitRate: t('trayUsageCacheHitRate'),
      cacheCreateRead: (write, read) => t('trayUsageCacheCreateRead', { write, read }),
      trendTitle: (rangeLabel) => t('trayUsageTrendTitle', { rangeLabel }),
      loadingTrend: t('trayUsageLoadingTrend'),
      emptyTrend: t('trayUsageEmptyTrend'),
      hoverCalls: (val) => t('trayUsageHoverCalls', { val }),
    },
    dispatch: {
      schedulingTitle: t('trayDispatchSchedulingTitle'),
      poolCountLabel: (count) => t('trayDispatchPoolCountLabel', { count }),
      thresholdBadge: (pct) => t('trayDispatchThresholdBadge', { pct }),
      disabledBadge: t('trayDispatchDisabledBadge'),
      disabledSummary: t('trayDispatchDisabledSummary'),
      hostAccountLabel: t('trayDispatchHostAccountLabel'),
      noHostAccount: t('trayDispatchNoHostAccount'),
      noPoolQuota: t('trayDispatchNoPoolQuota'),
      fiveHourPrefix: t('trayDispatchFiveHourPrefix'),
      weeklyPrefix: t('trayDispatchWeeklyPrefix'),
      argonPrefix: t('trayDispatchArgonPrefix'),
      strategyNoteToggle: t('trayDispatchStrategyNoteToggle'),
      recentLogsTitle: t('trayDispatchRecentLogsTitle'),
      filterAll: (n) => t('trayDispatchFilterAll', { count: n }),
      filterErrors: (n) => t('trayDispatchFilterErrors', { count: n }),
      subagentBadge: t('trayDispatchSubagentBadge'),
      thirdPartyService: t('trayDispatchThirdPartyService'),
      strategyUnrecorded: t('trayDispatchStrategyUnrecorded'),
      inFlightStatus: t('trayDispatchInFlightStatus'),
      cacheBadge: (pct) => t('trayDispatchCacheBadge', { pct }),
      emptyLogs: t('trayDispatchEmptyLogs'),
      emptyErrorLogs: t('trayDispatchEmptyErrorLogs'),
      credentialExpired: t('trayDispatchCredentialExpired'),
      forbidden403: t('trayDispatchForbidden403'),
      pendingFetch: t('trayDispatchPendingFetch'),
      fetchError: t('trayDispatchFetchError'),
      detailHost: t('trayDispatchDetailHost'),
      detailServing: t('trayDispatchDetailServing'),
      detailRequested: t('trayDispatchDetailRequested'),
      detailResponse: t('trayDispatchDetailResponse'),
      detailTokens: t('trayDispatchDetailTokens'),
      detailDuration: t('trayDispatchDetailDuration'),
    },
    footer: {
      lightweightMode: t('trayFooterLightweightMode'),
      lightweightHint: t('trayFooterLightweightHint'),
      openMainWindow: t('trayFooterOpenMainWindow'),
      quit: t('trayFooterQuit'),
      updateReady: t('trayFooterUpdateReady'),
      updateDownloading: t('trayFooterUpdateDownloading'),
      updateAvailableTooltip: (version) => t('trayFooterUpdateAvailableTooltip', { version }),
      updateReadyTooltip: (version) => t('trayFooterUpdateReadyTooltip', { version }),
      updateDownloadingTooltip: (version, pct) =>
        pct !== null
          ? t('trayFooterUpdateDownloadingPctTooltip', { version, pct })
          : t('trayFooterUpdateDownloadingTooltip', { version }),
    },
    contextMenu: {
      schedulingTitle: t('trayMenuSchedulingTitle'),
      primaryOnly: t('trayMenuPrimaryOnly'),
      needMoreAccountsTooltip: (count, reason) => {
        if (reason === 'empty_pool') return t('trayMenuNeedMoreEmptyPool');
        if (reason === 'host_only_pool') return t('trayMenuNeedMoreHostOnlyPool');
        return count === 1
          ? t('trayMenuNeedMoreSingleAccount')
          : t('trayMenuNeedMoreNoAccounts');
      },
      openTrayPanel: t('trayMenuOpenTrayPanel'),
      openMainWindow: t('trayMenuOpenMainWindow'),
      hideMainWindow: t('trayMenuHideMainWindow'),
      modelDispatchTitle: t('trayMenuModelDispatchTitle'),
      modelDispatchTooltip: t('trayMenuModelDispatchTooltip'),
      modelDispatchNeedsConfigHint: t('trayMenuModelDispatchNeedsConfigHint'),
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
