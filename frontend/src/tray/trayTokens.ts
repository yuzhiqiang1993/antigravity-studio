import type React from 'react';
import { dictionaryFor, translateMessage } from '../i18n/lookup.ts';
import type { I18nKey, SupportedLanguage, TranslationContext } from '../i18n/types.ts';
import {
  accountPoolStrategyLabel,
  normalizeAccountPoolStrategy,
  type AccountPoolRelayStrategy,
} from '../domain/quota/accountPoolStrategy.ts';

export type TrayMainTab = 'dispatch' | 'usage';
export type TrayTimeRange = 'today' | '7d' | '30d';
export type TrayTrendMetric = 'tokens' | 'calls' | 'cost';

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
  language: SupportedLanguage
): { label: string; summary: string } {
  const normalized = normalizeAccountPoolStrategy(strategy);
  const label = accountPoolStrategyLabel(normalized, (key) => translateMessage(language, key));
  return {
    label,
    summary: translateMessage(language, STRATEGY_SUMMARY_KEYS[normalized]),
  };
}

export function getTrayCopy(language: SupportedLanguage) {
  const s = dictionaryFor(language);
  const t: TranslationContext['t'] = (key, params) => translateMessage(language, key, params);
  return {
    language,
    s,
    t,
    mainTabs: [
      { value: 'dispatch', label: s.trayTabDispatch },
      { value: 'usage', label: s.trayTabUsage },
    ] satisfies Array<{ value: TrayMainTab; label: string }>,
    timeRanges: [
      { value: 'today', label: s.trayRangeToday },
      { value: '7d', label: s.trayRange7d },
      { value: '30d', label: s.trayRange30d },
    ] satisfies Array<{ value: TrayTimeRange; label: string }>,
    trendMetrics: [
      { value: 'tokens', label: s.trayMetricTokens },
      { value: 'calls', label: s.trayMetricCalls },
      { value: 'cost', label: s.trayMetricCost },
    ] satisfies Array<{ value: TrayTrendMetric; label: string }>,
    header: {
      offline: s.trayHeaderOffline,
      gatewayTooltip: (port: number, inFlight: number) =>
        inFlight > 0
          ? t('trayHeaderGatewayActiveTooltip', { port, inFlight })
          : t('trayHeaderGatewayOnlineTooltip', { port }),
      mainViewSwitchAria: s.trayHeaderMainViewSwitchAria,
    },
    dispatch: {
      fiveHourPrefix: s.trayDispatchFiveHourPrefix,
      weeklyPrefix: s.trayDispatchWeeklyPrefix,
      credentialExpired: s.trayDispatchCredentialExpired,
      forbidden403: s.trayDispatchForbidden403,
      pendingFetch: s.trayDispatchPendingFetch,
      fetchError: s.trayDispatchFetchError,
    },
    footer: {
      lightweightMode: s.trayFooterLightweightMode,
      lightweightHint: s.trayFooterLightweightHint,
      quit: s.trayFooterQuit,
      updateReady: s.trayFooterUpdateReady,
      updateDownloading: s.trayFooterUpdateDownloading,
      updateAvailableTooltip: (version: string) => t('trayFooterUpdateAvailableTooltip', { version }),
      updateReadyTooltip: (version: string) => t('trayFooterUpdateReadyTooltip', { version }),
      updateDownloadingTooltip: (version: string, pct: number | null) =>
        pct !== null
          ? t('trayFooterUpdateDownloadingPctTooltip', { version, pct })
          : t('trayFooterUpdateDownloadingTooltip', { version }),
    },
    contextMenu: {
      schedulingTitle: s.trayMenuSchedulingTitle,
      primaryOnly: s.trayMenuPrimaryOnly,
      needMoreAccountsTooltip: (count: number, reason?: string | null) => {
        if (reason === 'empty_pool') return s.trayMenuNeedMoreEmptyPool;
        if (reason === 'host_only_pool') return s.trayMenuNeedMoreHostOnlyPool;
        return count === 1
          ? s.trayMenuNeedMoreSingleAccount
          : s.trayMenuNeedMoreNoAccounts;
      },
      openTrayPanel: s.trayMenuOpenTrayPanel,
      openMainWindow: s.trayMenuOpenMainWindow,
      hideMainWindow: s.trayMenuHideMainWindow,
      quitApp: s.trayMenuQuitApp,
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
