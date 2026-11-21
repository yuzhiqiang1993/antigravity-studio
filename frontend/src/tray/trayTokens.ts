import type React from 'react';
import type { AccountPoolRelayConfig } from '../types/ipc';
import { formatCount } from '../domain/usage/usageNumberFormatter';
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

function trimTrailingZeros(formatted: string): string {
  return formatted.replace(/\.0+$/, '').replace(/(\.\d*[1-9])0+$/, '$1');
}

/**
 * 紧凑 K/M/B Token 缩写（如 176M、42.8K、1.25B、0）。
 */
export function compactTokens(value: number): string {
  const safe = Number.isFinite(value) ? Math.max(0, Math.floor(value)) : 0;
  if (safe === 0) return '0';
  if (safe >= 1_000_000_000) {
    const b = safe / 1_000_000_000;
    return b >= 100 ? `${Math.round(b)}B` : `${trimTrailingZeros(b.toFixed(2))}B`;
  }
  if (safe >= 1_000_000) {
    const m = safe / 1_000_000;
    return m >= 100 ? `${Math.round(m)}M` : `${trimTrailingZeros(m.toFixed(1))}M`;
  }
  if (safe >= 1_000) {
    const k = safe / 1_000;
    return k >= 100 ? `${Math.round(k)}K` : `${trimTrailingZeros(k.toFixed(1))}K`;
  }
  return String(safe);
}

/**
 * 金额固定保留 2 位小数并带千分位（如 198.34、1,240.50、0.00）。
 */
export function formatCurrencyTwoDecimals(value: number): string {
  const safe = Number.isFinite(value) ? Math.max(0, value) : 0;
  const roundedCents = Math.round(safe * 100);
  const whole = Math.floor(roundedCents / 100);
  const cents = String(roundedCents % 100).padStart(2, '0');
  return `${formatCount(whole)}.${cents}`;
}

/**
 * 美元副标题金额：常规保留 2 位小数带千分位；非零但不足 1 美分时最多保留 4 位小数避免误显 0.00。
 */
export function formatUsdSubtitle(value: number): string {
  const safe = Number.isFinite(value) ? Math.max(0, value) : 0;
  if (safe > 0 && safe < 0.01) {
    return trimTrailingZeros(safe.toFixed(4));
  }
  return formatCurrencyTwoDecimals(safe);
}

/**
 * 趋势图 Y 轴紧凑金额刻度（如 ¥0、¥0.50、¥18.5、¥240、¥1.2K）。
 */
export function formatCompactCnyAxis(value: number): string {
  const safe = Number.isFinite(value) ? Math.max(0, value) : 0;
  if (safe <= 0) return '¥0';
  if (safe >= 10_000) {
    return `¥${trimTrailingZeros((safe / 1_000).toFixed(0))}K`;
  }
  if (safe >= 1_000) {
    return `¥${trimTrailingZeros((safe / 1_000).toFixed(1))}K`;
  }
  if (safe >= 100) {
    return `¥${Math.round(safe)}`;
  }
  if (safe >= 1) {
    return `¥${trimTrailingZeros(safe.toFixed(1))}`;
  }
  return `¥${safe.toFixed(2)}`;
}
