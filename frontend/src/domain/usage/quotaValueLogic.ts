import type {
  QuotaAccountWindowSample,
  QuotaCommunityWindowEstimate,
  QuotaTierValueEstimate,
  QuotaValueEstimateReport,
  QuotaValueFamilyReport,
  QuotaValueTokenBreakdown,
  QuotaWindowLiveSnapshot,
  QuotaWindowValueEstimate,
} from '../../types/ipc';
import {
  resolveAccountTierBadge,
  type AccountTierBadgeMeta,
} from '../quota/tierBadgeStyle.ts';
import {
  DEFAULT_CNY_RATE,
  formatTokens,
} from './usageNumberFormatter.ts';
import {
  formatCurrencyAmount,
  type UsageCurrency,
} from './usageWorkbench.ts';

export const QUOTA_VALUE_TIER_ORDER = ['FREE', 'PRO', 'ULTRA_5X', 'ULTRA_20X'] as const;
export const QUOTA_VALUE_OWNED_TIER_ORDER = ['ULTRA_20X', 'ULTRA_5X', 'PRO', 'FREE'] as const;

export type QuotaValueTierKey = (typeof QUOTA_VALUE_TIER_ORDER)[number];
export type QuotaValueFamilyKey = 'gemini' | 'claude';
export type QuotaValueWindowKey = 'five_hour' | 'weekly';

export interface AccountFamilyLiveWindows {
  fiveHour?: QuotaWindowLiveSnapshot;
  weekly?: QuotaWindowLiveSnapshot;
}

export interface TierLiveActivitySummary {
  pending?: QuotaWindowLiveSnapshot['pending'];
  activeAccountCount: number;
  totalObservedCostUsd: number;
  totalObservedTokens: number;
}

export type HeroSpectrumKey = 'input' | 'cache' | 'output';

export interface HeroSpectrumSegment {
  key: HeroSpectrumKey;
  tokens: number;
  ratio: number;
  percentInt: number;
}

export interface HeroThreeSegmentBreakdown {
  hasData: boolean;
  totalAttributed: number;
  segments: readonly [HeroSpectrumSegment, HeroSpectrumSegment, HeroSpectrumSegment];
  cacheRead: number;
  cacheWrite: number;
  outputDirect: number;
  reasoning: number;
}

export interface WeeklyToFiveHourRatio {
  costRatio: number;
  costRatioLabel: string;
  tokenRatio: number | null;
  tokenRatioLabel: string | null;
}

export interface CommunityRulerLayout {
  leftPct: number;
  widthPct: number;
  rightPct: number;
  minUsd: number;
  midUsd: number;
  maxUsd: number;
  midPct: number;
  isSinglePoint: boolean;
  showMidTick: boolean;
  mineUsd: number | null;
  minePct: number | null;
}

interface RulerSlot {
  left: number;
  width: number;
}

const FIVE_HOUR_RULER_SLOTS: Record<QuotaValueTierKey, RulerSlot> = {
  FREE: { left: 5, width: 44 },
  PRO: { left: 6, width: 60 },
  ULTRA_5X: { left: 17, width: 61 },
  ULTRA_20X: { left: 31, width: 63 },
};

const WEEKLY_RULER_SLOTS: Record<QuotaValueTierKey, RulerSlot> = {
  FREE: { left: 5, width: 43 },
  PRO: { left: 15, width: 52 },
  ULTRA_5X: { left: 27, width: 54 },
  ULTRA_20X: { left: 40, width: 54 },
};

export function resolveReportCnyRate(report: QuotaValueEstimateReport | null | undefined): number {
  return report?.cny_rate && report.cny_rate > 0 ? report.cny_rate : DEFAULT_CNY_RATE;
}

export function isLocalWindowReady(win?: QuotaWindowValueEstimate | null): boolean {
  return Boolean(win && (win.status === 'ready' || win.status === 'low_sample'));
}

export function isCommunityWindowReady(
  win?: QuotaCommunityWindowEstimate | null,
): boolean {
  return Boolean(win && win.status === 'ready');
}

export function shouldShowCommunityThresholdProgress(
  contributorCount: number | undefined,
  minContributors: number | undefined,
): boolean {
  const current = contributorCount ?? 0;
  const min = Math.max(1, minContributors ?? 1);
  return min > 1 && current > 0;
}

export function formatQuotaRatioCount(ratio: number): string {
  const rounded = Math.round(ratio * 10) / 10;
  return Number.isInteger(rounded) ? String(rounded) : rounded.toFixed(1);
}

export function computeWeeklyToFiveHourRatio(params: {
  fiveHourSupported: boolean;
  fiveHourCostUsd?: number | null;
  weeklyCostUsd?: number | null;
  fiveHourTokens?: number | null;
  weeklyTokens?: number | null;
}): WeeklyToFiveHourRatio | null {
  const { fiveHourSupported, fiveHourCostUsd, weeklyCostUsd, fiveHourTokens, weeklyTokens } = params;
  if (!fiveHourSupported) return null;
  if (
    fiveHourCostUsd == null ||
    weeklyCostUsd == null ||
    !Number.isFinite(fiveHourCostUsd) ||
    !Number.isFinite(weeklyCostUsd) ||
    fiveHourCostUsd <= 0 ||
    weeklyCostUsd <= 0
  ) {
    return null;
  }
  const costRatio = weeklyCostUsd / fiveHourCostUsd;
  if (!Number.isFinite(costRatio) || Math.round(costRatio * 10) < 1) return null;

  let tokenRatio: number | null = null;
  let tokenRatioLabel: string | null = null;
  if (
    fiveHourTokens != null &&
    weeklyTokens != null &&
    Number.isFinite(fiveHourTokens) &&
    Number.isFinite(weeklyTokens) &&
    fiveHourTokens > 0 &&
    weeklyTokens > 0
  ) {
    const raw = weeklyTokens / fiveHourTokens;
    if (Number.isFinite(raw) && Math.round(raw * 10) >= 1) {
      tokenRatio = raw;
      tokenRatioLabel = formatQuotaRatioCount(raw);
    }
  }

  return {
    costRatio,
    costRatioLabel: formatQuotaRatioCount(costRatio),
    tokenRatio,
    tokenRatioLabel,
  };
}

export function formatQuotaValueMoney(
  usd: number,
  currency: UsageCurrency,
  cnyRate: number,
): string {
  const safeUsd = Number.isFinite(usd) ? Math.max(0, usd) : 0;
  const amount = currency === 'cny' ? safeUsd * cnyRate : safeUsd;
  return formatCurrencyAmount(amount, currency);
}

export function tierKeyToBadgeMeta(tierKey: string, isDark: boolean): AccountTierBadgeMeta {
  switch (tierKey) {
    case 'ULTRA_20X':
      return resolveAccountTierBadge(null, 'ULTRA', isDark, '20x');
    case 'ULTRA_5X':
      return resolveAccountTierBadge(null, 'ULTRA', isDark, '5x');
    case 'PRO':
      return resolveAccountTierBadge(null, 'PRO', isDark);
    default:
      return resolveAccountTierBadge(null, 'FREE', isDark);
  }
}

export function normalizeTierList(
  familyReport: QuotaValueFamilyReport | undefined,
): QuotaTierValueEstimate[] {
  const byKey = new Map<string, QuotaTierValueEstimate>();
  for (const tier of familyReport?.tiers ?? []) {
    byKey.set(tier.tier_key, tier);
  }
  return QUOTA_VALUE_TIER_ORDER.map(
    (tierKey) =>
      byKey.get(tierKey) ?? {
        tier_key: tierKey,
        account_count: 0,
        five_hour_supported: true,
        five_hour: {},
        weekly: {},
        accounts: [],
      },
  );
}

export function listOwnedTiers(
  tiers: readonly QuotaTierValueEstimate[],
): QuotaTierValueEstimate[] {
  const rank = new Map<string, number>(
    QUOTA_VALUE_OWNED_TIER_ORDER.map((key, idx) => [key, idx]),
  );
  return tiers
    .filter((tier) => tier.account_count > 0)
    .sort((a, b) => (rank.get(a.tier_key) ?? 99) - (rank.get(b.tier_key) ?? 99));
}

function localWindowScore(win?: QuotaWindowValueEstimate): number {
  if (!win) return 0;
  const statusBonus =
    win.status === 'ready' ? 10_000 : win.status === 'low_sample' ? 1_000 : 0;
  return statusBonus + (win.sample_window_count ?? 0) * 10;
}

function tierPreferenceBonus(tierKey: string): number {
  switch (tierKey) {
    case 'PRO': return 4;
    case 'ULTRA_5X': return 3;
    case 'ULTRA_20X': return 2;
    default: return 1;
  }
}

export function pickDefaultQuotaTier(
  familyReport: QuotaValueFamilyReport | undefined,
): QuotaValueTierKey {
  const tiers = normalizeTierList(familyReport);
  const owned = listOwnedTiers(tiers);
  const candidates = owned.length > 0 ? owned : tiers;
  let bestKey: QuotaValueTierKey =
    owned.length > 0 ? (owned[0].tier_key as QuotaValueTierKey) : 'PRO';
  let bestScore = -1;

  for (const tier of candidates) {
    const fiveScore = tier.five_hour_supported ? localWindowScore(tier.five_hour.local) : 0;
    const weeklyScore = localWindowScore(tier.weekly.local);
    const liveAccounts = (tier.accounts ?? []).filter(
      (acc) =>
        (acc.current_five_hour?.observed_tokens ?? 0) > 0 ||
        (acc.current_weekly?.observed_tokens ?? 0) > 0,
    ).length;
    const score =
      fiveScore +
      weeklyScore +
      liveAccounts * 50 +
      Math.min(tier.account_count, 20) * 5 +
      tierPreferenceBonus(tier.tier_key);
    if (score > bestScore) {
      bestScore = score;
      bestKey = tier.tier_key as QuotaValueTierKey;
    }
  }
  return bestKey;
}

export function summarizeTierWindowLiveActivity(
  accounts: readonly QuotaAccountWindowSample[],
  windowKey: QuotaValueWindowKey,
): TierLiveActivitySummary | null {
  let activeAccountCount = 0;
  let totalObservedCostUsd = 0;
  let totalObservedTokens = 0;
  let pending: QuotaWindowLiveSnapshot['pending'];
  let unmatched: QuotaWindowLiveSnapshot['pending'];
  let bestProgress = -1;
  for (const acc of accounts) {
    const snap = windowKey === 'five_hour' ? acc.current_five_hour : acc.current_weekly;
    if (!snap) continue;
    if (snap.observed_tokens <= 0) {
      if (snap.consumed_percent > 0) unmatched ??= snap.pending;
      continue;
    }
    activeAccountCount += 1;
    totalObservedCostUsd += snap.observed_cost_usd;
    totalObservedTokens += snap.observed_tokens;
    // 金额与 Token 可以汇总。进度只展示一个账号，保留它对应的门槛。
    if (snap.pending) {
      const { percent, required_percent: required } = snap.pending;
      const progress = required > 0 ? percent / required : 0;
      if (progress > bestProgress) {
        bestProgress = progress;
        pending = snap.pending;
      }
    }
  }
  if (activeAccountCount === 0) {
    if (!unmatched) return null;
    pending = unmatched;
  }
  return { activeAccountCount, totalObservedCostUsd, totalObservedTokens, pending };
}

function allocatePercentIntegers(ratios: readonly number[], rawValues: readonly number[]): number[] {
  const exact = ratios.map((r) => Math.max(0, r * 100));
  const floors = exact.map((val, idx) => (rawValues[idx] > 0 && val < 1 ? 1 : Math.floor(val)));
  let remainder = 100 - floors.reduce((sum, n) => sum + n, 0);

  if (remainder > 0) {
    const order = exact
      .map((val, idx) => ({ idx, frac: val - Math.floor(val), positive: rawValues[idx] > 0 }))
      .sort((a, b) => Number(b.positive) - Number(a.positive) || b.frac - a.frac);
    for (let i = 0; i < order.length && remainder > 0; i += 1) {
      floors[order[i].idx] += 1;
      remainder -= 1;
    }
  } else if (remainder < 0) {
    const order = floors
      .map((val, idx) => ({ idx, val }))
      .sort((a, b) => b.val - a.val);
    for (let i = 0; i < order.length && remainder < 0; i += 1) {
      const idx = order[i].idx;
      if (floors[idx] > 1) {
        floors[idx] -= 1;
        remainder += 1;
      }
    }
  }
  return floors;
}

export function computeHeroThreeSegmentBreakdown(
  breakdown?: QuotaValueTokenBreakdown | null,
): HeroThreeSegmentBreakdown {
  const input = Math.max(0, breakdown?.input ?? 0);
  const cacheRead = Math.max(0, breakdown?.cache_read ?? 0);
  const cacheWrite = Math.max(0, breakdown?.cache_write ?? 0);
  const outputDirect = Math.max(0, breakdown?.output ?? 0);
  const reasoning = Math.max(0, breakdown?.reasoning ?? 0);
  const cache = cacheRead + cacheWrite;
  const output = outputDirect + reasoning;
  const totalAttributed = input + cache + output;

  if (totalAttributed <= 0) {
    return {
      hasData: false,
      totalAttributed: 0,
      segments: [
        { key: 'input', tokens: 0, ratio: 0, percentInt: 0 },
        { key: 'cache', tokens: 0, ratio: 0, percentInt: 0 },
        { key: 'output', tokens: 0, ratio: 0, percentInt: 0 },
      ],
      cacheRead,
      cacheWrite,
      outputDirect,
      reasoning,
    };
  }

  const rawValues = [input, cache, output] as const;
  const ratios = rawValues.map((v) => v / totalAttributed);
  const percents = allocatePercentIntegers(ratios, rawValues);
  const keys: readonly HeroSpectrumKey[] = ['input', 'cache', 'output'];

  return {
    hasData: true,
    totalAttributed,
    segments: [
      { key: keys[0], tokens: rawValues[0], ratio: ratios[0], percentInt: percents[0] },
      { key: keys[1], tokens: rawValues[1], ratio: ratios[1], percentInt: percents[1] },
      { key: keys[2], tokens: rawValues[2], ratio: ratios[2], percentInt: percents[2] },
    ],
    cacheRead,
    cacheWrite,
    outputDirect,
    reasoning,
  };
}

function clampPercent(value: number, min: number, max: number): number {
  return Math.max(min, Math.min(max, value));
}

function resolveMinePosition(
  mineUsd: number | null,
  safeMin: number,
  safeMax: number,
  leftPct: number,
  widthPct: number,
  isSinglePoint: boolean,
): number | null {
  if (mineUsd == null) return null;
  const rightPct = leftPct + widthPct;
  const centerPct = leftPct + widthPct / 2;
  if (isSinglePoint) {
    if (Math.abs(mineUsd - safeMin) <= 1e-6) return centerPct;
    return mineUsd < safeMin
      ? clampPercent(centerPct - 12, 5, 95)
      : clampPercent(centerPct + 12, 5, 95);
  }
  const span = Math.max(1e-9, safeMax - safeMin);
  const rawRatio = (mineUsd - safeMin) / span;
  if (rawRatio < 0) return clampPercent(leftPct - 3, 2, 98);
  if (rawRatio > 1) return clampPercent(rightPct + 3, 2, 98);
  return leftPct + rawRatio * widthPct;
}

export function computeCommunityRulerLayout(params: {
  tierKey: QuotaValueTierKey;
  windowKey: QuotaValueWindowKey;
  community: QuotaCommunityWindowEstimate;
  local?: QuotaWindowValueEstimate | null;
  currency: UsageCurrency;
  cnyRate: number;
}): CommunityRulerLayout {
  const { tierKey, windowKey, community, local, currency, cnyRate } = params;
  const slot = (windowKey === 'five_hour' ? FIVE_HOUR_RULER_SLOTS : WEEKLY_RULER_SLOTS)[tierKey];
  const rawMid = Math.max(0, community.cost_usd_p50 ?? 0);

  const { cost_usd_min: min, cost_usd_max: max } = community;
  const supportsBounds = min != null && max != null && min > 0 && min <= rawMid && rawMid <= max;
  const minUsd = supportsBounds ? min : rawMid;
  const maxUsd = supportsBounds ? max : rawMid;
  const midUsd = rawMid;

  const minLabel = formatQuotaValueMoney(minUsd, currency, cnyRate);
  const maxLabel = formatQuotaValueMoney(maxUsd, currency, cnyRate);
  const isSinglePoint = maxUsd - minUsd <= 1e-6 || minLabel === maxLabel;

  const leftPct = slot.left;
  const widthPct = slot.width;
  const rightPct = leftPct + widthPct;
  const midPct = isSinglePoint
    ? leftPct + widthPct / 2
    : leftPct + ((midUsd - minUsd) / Math.max(1e-9, maxUsd - minUsd)) * widthPct;

  // 防止中位刻度文字与左/右端点刻度碰撞重叠
  const minEdgeClearance = 19;
  const showMidTick =
    !isSinglePoint &&
    midPct - leftPct >= minEdgeClearance &&
    rightPct - midPct >= minEdgeClearance;

  const mineUsd =
    supportsBounds && isLocalWindowReady(local) && local && Number.isFinite(local.estimated_cost_usd)
      ? Math.max(0, local.estimated_cost_usd)
      : null;
  const minePct = resolveMinePosition(
    mineUsd,
    minUsd,
    maxUsd,
    leftPct,
    widthPct,
    isSinglePoint,
  );

  return {
    leftPct,
    widthPct,
    rightPct,
    minUsd,
    midUsd,
    maxUsd,
    midPct,
    isSinglePoint,
    showMidTick,
    mineUsd,
    minePct,
  };
}

export function formatAccountLiveTooltipLine(
  snap: QuotaWindowLiveSnapshot | undefined,
  currency: UsageCurrency,
  cnyRate: number,
  isEnglish: boolean,
  labels: {
    observed: (tokens: string, cost: string) => string;
    projectedSuffix: (fullCost: string) => string;
  },
): string | null {
  if (!snap || !(snap.observed_tokens > 0)) return null;
  const tokensText = formatTokens(snap.observed_tokens, isEnglish);
  const costText = formatQuotaValueMoney(snap.observed_cost_usd, currency, cnyRate);
  let line = labels.observed(tokensText, costText);
  if (snap.projected_full_cost_usd && snap.projected_full_cost_usd > 0) {
    const fullText = formatQuotaValueMoney(snap.projected_full_cost_usd, currency, cnyRate);
    line += labels.projectedSuffix(fullText);
  }
  return line;
}

export function findAccountLiveWindow(
  report: QuotaValueEstimateReport | null,
  accountId: string,
  family: QuotaValueFamilyKey,
): AccountFamilyLiveWindows | null {
  if (!report || !accountId) return null;
  const familyReport = (report.families ?? []).find((f) => f.family === family);
  if (!familyReport) return null;
  for (const tier of familyReport.tiers ?? []) {
    for (const acc of tier.accounts ?? []) {
      if (acc.account_id === accountId) {
        if (!acc.current_five_hour && !acc.current_weekly) return null;
        return { fiveHour: acc.current_five_hour, weekly: acc.current_weekly };
      }
    }
  }
  return null;
}
