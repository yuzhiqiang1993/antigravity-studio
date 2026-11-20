import type React from 'react';
import type { AccountPoolRelayConfig } from '../mygo';
import { formatCount } from '../screens/Usage/lib/usageNumberFormatter';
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

/**
 * 100% 对齐 zh_CN.ts / en_US.ts 中 relayDialogStrategy*Tooltip 的标准策略说明，绝不使用历史文案。
 */
const STRATEGY_SUMMARIES: Record<
  AccountPoolRelayStrategy,
  { zh: string; en: string }
> = {
  FAILOVER_RELAY: {
    zh: '优先用主号，限流或低额时切备用号',
    en: 'Uses primary first; switches to standby on limit or low quota',
  },
  RESET_FIRST: {
    zh: '按周额度重置时间排序，先重置的先用',
    en: 'Prioritizes accounts whose weekly quota resets soonest',
  },
  STICKY_SESSION: {
    zh: '同一对话固定账号，保持缓存命中',
    en: 'Pins one account per conversation for cache hits',
  },
  ROUND_ROBIN: {
    zh: '在可用账号间轮流分配，分摊额度消耗',
    en: 'Rotates requests across available accounts',
  },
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
  const entry = STRATEGY_SUMMARIES[normalized];
  return {
    label,
    summary: language === 'en-US' ? entry.en : entry.zh,
  };
}

const ZH_COPY: TrayCopy = {
  isEn: false,
  mainTabs: [
    { value: 'dispatch', label: '调度' },
    { value: 'usage', label: '用量' },
  ],
  timeRanges: [
    { value: 'today', label: '当天' },
    { value: '7d', label: '近 7 天' },
    { value: '30d', label: '近 30 天' },
  ],
  trendMetrics: [
    { value: 'tokens', label: 'Tokens' },
    { value: 'calls', label: '请求' },
    { value: 'cost', label: '成本' },
  ],
  header: {
    inFlight: (n) => `会话 ${n}`,
    offline: '离线',
    gatewayTooltip: (port, inFlight) =>
      `Antigravity 本地网关 :${port}${inFlight > 0 ? ` · 当前 ${inFlight} 个会话` : ' · 运行中'}`,
    refreshTitle: '刷新',
    openSettingsTitle: '打开主窗口',
    mainViewSwitchAria: '切换视图',
  },
  usage: {
    timeRangeAria: '时间范围',
    trendMetricAria: '趋势指标',
    totalCost: '总成本',
    approxUsd: (val) => `约 $${val}`,
    totalCalls: '总请求数',
    conversations: (val) => `会话 ${val}`,
    realTokens: '真实消耗 Tokens',
    inputOutput: (inp, out) => `输入 ${inp} · 输出 ${out}`,
    cacheHitRate: '缓存命中率',
    cacheCreateRead: (write, read) => `创建 ${write} · 命中 ${read}`,
    trendTitle: (rangeLabel) => `使用趋势 · ${rangeLabel}`,
    loadingTrend: '加载中…',
    emptyTrend: '暂无趋势数据',
    hoverCalls: (val) => `${val} 次`,
  },
  dispatch: {
    schedulingTitle: '账号池调度',
    poolCountLabel: (count) => `${count} 个账号`,
    thresholdBadge: (pct) => `阈值 ${pct}%`,
    disabledBadge: '调度已关闭',
    disabledSummary: '直接使用各应用当前登录的账号',
    hostAccountLabel: '宿主账号',
    noHostAccount: '未登录账号',
    noPoolQuota: '暂无额度数据',
    fiveHourPrefix: '5h',
    weeklyPrefix: '周',
    argonPrefix: 'Argon',
    strategyNoteToggle: '点击切换策略说明',
    recentLogsTitle: '最近调度记录',
    filterAll: (n) => `全部 (${n})`,
    filterErrors: (n) => `异常 (${n})`,
    subagentBadge: '子代理',
    thirdPartyService: '第三方服务',
    strategyUnrecorded: '策略未记录',
    inFlightStatus: '处理中',
    cacheBadge: (pct) => `缓存 ${pct}%`,
    emptyLogs: '暂无调度记录',
    emptyErrorLogs: '暂无异常记录',
    credentialExpired: '凭据失效',
    forbidden403: '403 受限',
    pendingFetch: '额度待确认',
    fetchError: '拉取异常',
    detailHost: '宿主账号',
    detailServing: '调度账号',
    detailRequested: '请求模型',
    detailResponse: '实际响应',
    detailTokens: '消耗 Token',
    detailDuration: '响应耗时',
  },
  footer: {
    lightweightMode: '轻量模式',
    lightweightHint: '关闭主窗口释放内存，后台代理与账号调度保持运行',
    openMainWindow: '打开主窗口',
    quit: '退出',
    updateReady: '升级就绪',
    updateDownloading: '下载中',
    updateAvailableTooltip: (version) => `发现新版本 v${version}，点击打开更新详情`,
    updateReadyTooltip: (version) => `v${version} 更新包已就绪，点击打开主窗口安装`,
    updateDownloadingTooltip: (version, pct) =>
      pct !== null ? `正在下载 v${version}（${pct}%），点击查看详情` : `正在下载 v${version}，点击查看详情`,
  },
  contextMenu: {
    schedulingTitle: '账号调度',
    primaryOnly: '仅主账号',
    needMoreAccountsTooltip: (count, reason) => {
      if (reason === 'empty_pool') {
        return '账号池暂无可用账号，请在调度配置中保留有效成员或新增账号后再开启调度';
      }
      if (reason === 'host_only_pool') {
        return '账号池中只有当前宿主自己的账号，请至少再保留或新增 1 个其他账号后再开启调度';
      }
      return count === 1
        ? '账号池仅 1 个账号，需要新增账号到账号池才能开启调度'
        : '账号池暂无账号，需要新增账号到账号池（至少 2 个账号）才能开启调度';
    },
    openTrayPanel: '打开托盘面板',
    openMainWindow: '打开主窗口',
    hideMainWindow: '隐藏主窗口',
    modelDispatchTitle: '模型优先账号',
    modelDispatchTooltip: '开关优先级高于调度策略：指定模型优先使用选定账号',
    modelDispatchNeedsConfigHint: '需先给模型选定优先账号，点击开启后将打开配置窗口',
    quitApp: '退出 Antigravity Studio',
  },
};

const EN_COPY: TrayCopy = {
  isEn: true,
  mainTabs: [
    { value: 'dispatch', label: 'Dispatch' },
    { value: 'usage', label: 'Usage' },
  ],
  timeRanges: [
    { value: 'today', label: 'Today' },
    { value: '7d', label: '7D' },
    { value: '30d', label: '30D' },
  ],
  trendMetrics: [
    { value: 'tokens', label: 'Tokens' },
    { value: 'calls', label: 'Calls' },
    { value: 'cost', label: 'Cost' },
  ],
  header: {
    inFlight: (n) => `${n} active`,
    offline: 'Offline',
    gatewayTooltip: (port, inFlight) =>
      `Antigravity Gateway :${port}${inFlight > 0 ? ` · ${inFlight} active session(s)` : ' · Online'}`,
    refreshTitle: 'Refresh',
    openSettingsTitle: 'Open Studio',
    mainViewSwitchAria: 'Switch view',
  },
  usage: {
    timeRangeAria: 'Time range',
    trendMetricAria: 'Metric',
    totalCost: 'Total Cost',
    approxUsd: (val) => `≈ $${val}`,
    totalCalls: 'Total Requests',
    conversations: (val) => `Sessions ${val}`,
    realTokens: 'Real Tokens',
    inputOutput: (inp, out) => `In ${inp} · Out ${out}`,
    cacheHitRate: 'Cache Hit Rate',
    cacheCreateRead: (write, read) => `Write ${write} · Hit ${read}`,
    trendTitle: (rangeLabel) => `Usage Trend · ${rangeLabel}`,
    loadingTrend: 'Loading…',
    emptyTrend: 'No trend data',
    hoverCalls: (val) => `${val} reqs`,
  },
  dispatch: {
    schedulingTitle: 'Pool Scheduling',
    poolCountLabel: (count) => `${count} accounts`,
    thresholdBadge: (pct) => `Min ${pct}%`,
    disabledBadge: 'Off',
    disabledSummary: 'Uses the signed-in app account directly',
    hostAccountLabel: 'Host Account',
    noHostAccount: 'Not signed in',
    noPoolQuota: 'No quota data',
    fiveHourPrefix: '5h',
    weeklyPrefix: 'Wk',
    argonPrefix: 'Argon',
    strategyNoteToggle: 'Click to toggle strategy note',
    recentLogsTitle: 'Recent Dispatches',
    filterAll: (n) => `All (${n})`,
    filterErrors: (n) => `Errors (${n})`,
    subagentBadge: 'Subagent',
    thirdPartyService: 'Third-party',
    strategyUnrecorded: 'Strategy not recorded',
    inFlightStatus: 'In flight',
    cacheBadge: (pct) => `Cache ${pct}%`,
    emptyLogs: 'No dispatches yet',
    emptyErrorLogs: 'No errors',
    credentialExpired: 'Expired',
    forbidden403: '403 Restricted',
    pendingFetch: 'Quota unconfirmed',
    fetchError: 'Fetch error',
    detailHost: 'Host Account',
    detailServing: 'Serving Account',
    detailRequested: 'Requested Model',
    detailResponse: 'Response Model',
    detailTokens: 'Tokens',
    detailDuration: 'Duration',
  },
  footer: {
    lightweightMode: 'Lightweight Mode',
    lightweightHint: 'Closes main window to free memory while keeping proxy and scheduling active',
    openMainWindow: 'Open Studio',
    quit: 'Quit',
    updateReady: 'Ready',
    updateDownloading: 'Downloading',
    updateAvailableTooltip: (version) => `Update v${version} available — open details`,
    updateReadyTooltip: (version) => `v${version} ready — open main window to install`,
    updateDownloadingTooltip: (version, pct) =>
      pct !== null ? `Downloading v${version} (${pct}%) — click for details` : `Downloading v${version} — click for details`,
  },
  contextMenu: {
    schedulingTitle: 'Pool Dispatch',
    primaryOnly: 'Primary',
    needMoreAccountsTooltip: (count, reason) => {
      if (reason === 'empty_pool') {
        return 'No available accounts in the pool. Include eligible members or add accounts to enable dispatch.';
      }
      if (reason === 'host_only_pool') {
        return 'Only the active host account is in the pool. Keep or add at least one other account to enable dispatch.';
      }
      return count === 1
        ? 'Only 1 account in the pool. Add another account to the pool to enable dispatch.'
        : 'No accounts in the pool. Add at least 2 accounts to the pool to enable dispatch.';
    },
    openTrayPanel: 'Open Tray Panel',
    openMainWindow: 'Open Main Window',
    hideMainWindow: 'Hide Main Window',
    modelDispatchTitle: 'Model Priority',
    modelDispatchTooltip: 'Higher priority than strategy: routes configured models to preferred accounts first',
    modelDispatchNeedsConfigHint: 'Set preferred accounts for at least one model first; toggling on opens setup',
    quitApp: 'Quit Antigravity Studio',
  },
};

export function getTrayCopy(language: TrayLanguage): TrayCopy {
  return language === 'en-US' ? EN_COPY : ZH_COPY;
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
