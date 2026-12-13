/**
 * Accounts 号池配额聚合与配额快照派生纯逻辑层
 *
 * - 统一号池成员资格、Pro 倍率加权（Free=0.25×、Pro/Enterprise=1×、Ultra=5×/20×）、
 *   周耗尽锁死 5h 修正、换号阈值受限统计与池内成员明细。
 */
import {
  isPaidTier,
  resolveAccountQuotaWeight,
  resolveAccountTier,
  resolveUltraTier,
  type ResolvedTier,
  type UltraTier,
} from './tierResolver.ts';
import { representativeQuotaWindows } from './quotaBuckets.ts';
import {
  clampQuotaPercent2,
  isQuotaTrulyExhausted,
  isQuotaTrulyFull,
  isValidQuotaItem,
  resolveQuotaPercent,
  resolveRawQuotaPercent,
} from './quotaFormat.ts';
import type {
  AccountInfo,
  AccountQuotaSnapshot,
  ModelQuotaInfo,
  QuotaGroup,
} from '../../types';
import {
  extractAppealUrl,
  extractVerificationUrl,
  isCredentialFailureMessage,
  isSnapshotCredentialExpired,
  isSnapshotNetworkError,
  resolveAccountAnomaly,
  type AccountAnomaly,
  type AccountAnomalyKind,
  type AccountCardUiModel,
  type AccountProChannelTier,
} from './accountAnomaly.ts';
import { effectiveProChannelTier, normalizedDisplayGroups } from './quotaSnapshotGroups.ts';

export {
  effectiveProChannelTier,
  extractAppealUrl,
  extractVerificationUrl,
  isCredentialFailureMessage,
  isSnapshotCredentialExpired,
  isSnapshotNetworkError,
  normalizedDisplayGroups,
  resolveAccountAnomaly,
  type AccountAnomaly,
  type AccountAnomalyKind,
  type AccountCardUiModel,
  type AccountProChannelTier,
};

const DISPLAY_FAMILIES = [['gemini', 'Gemini'], ['claude', 'Claude']] as const;

export interface PoolWindowQuota {
  remainingSum: number;
  validAccounts: number;
  /** 按 Free=0.25×、Pro=1×、Ultra=5×/20× 折算后的剩余等效 Pro 容量 */
  remainingWeight: number;
  /** 按 Free=0.25×、Pro=1×、Ultra=5×/20× 折算后的总等效 Pro 容量 */
  totalWeight: number;
  /** 以 1 Pro = 100% 累加的剩余百分比（Free=25%、Pro=100%、Ultra=500%/2000%） */
  remainingCapacityPercent: number;
  /** 以 1 Pro = 100% 累加的总容量上限百分比（如 2300） */
  totalCapacityPercent: number;
  /** 高于换号阈值且未被周耗尽锁死的可调度账号数 */
  schedulableAccounts: number;
  /** 0 < 余量 <= 换号阈值 的受限账号数 */
  belowThresholdAccounts: number;
  /** 5h 尚有余量但因周耗尽而锁死的账号数 */
  weeklyLockedAccounts: number;
  /** 真正耗尽（0%）的账号数 */
  exhaustedAccounts: number;
  /** 受限/耗尽账号中最早的重置时间戳（Unix 秒） */
  earliestResetAt: number | null;
  overallPercentage: number;
}

export interface PoolTierBreakdown {
  ultra20x: number;
  ultra5x: number;
  pro: number;
  enterprise: number;
  free: number;
}

export type PoolMemberQuotaStatus =
  | 'ready'
  | 'below_threshold'
  | 'weekly_locked'
  | 'exhausted'
  | 'unsynced';

export interface PoolMemberQuotaItem {
  accountId: string;
  email: string;
  tier: ResolvedTier;
  ultraTier: UltraTier | null;
  weight: number;
  fiveHourPercent: number | null;
  effectiveFiveHourPercent: number | null;
  weeklyPercent: number | null;
  fiveHourResetAt: number | null;
  weeklyResetAt: number | null;
  status: PoolMemberQuotaStatus;
}

export interface PoolFamilyQuotaSummary {
  family: string;
  label: string;
  /** 裸 5h 窗口加权汇总（未扣除周耗尽锁死） */
  fiveHour: PoolWindowQuota | null;
  /** 真实可调度 5h 窗口汇总（周耗尽账号 5h 贡献记为 0） */
  effectiveFiveHour: PoolWindowQuota | null;
  /** 周窗口加权汇总 */
  weekly: PoolWindowQuota | null;
  /** 有效可调度容量（优先有效 5h；仅含周窗口的账号按真实周剩余计入） */
  effectiveCapacity: PoolWindowQuota | null;
  totalPoolMembers: number;
  /** 当前高于阈值且未被周耗尽锁死、可立即接力调度的成员数 */
  schedulableMembers: number;
  /** 入池成员按 1 Pro = 100% 累加的总容量上限百分比 */
  totalCapacityPercent: number;
  syncedMembers: number;
  unsyncedMembers: number;
  tierBreakdown: PoolTierBreakdown;
  members: PoolMemberQuotaItem[];
}

/**
 * 格式化 Pro 累加百分比数值（不含 `%` 符号，1 Pro = 100%）：
 * - 真正耗尽返回 "0"，真正满额返回上限整数（如 "2300"）；
 * - 微弱正余量（<1%）保留至多 2 位小数（最低 "0.01"），避免伪装成 "0%"；
 * - 未真正满额时四舍五入不越过上限（如 2299.6/2300 显示 "2299"），避免伪装成满额。
 */
export function formatPoolCapacityPercent(
  quota: Pick<PoolWindowQuota, 'remainingCapacityPercent' | 'totalCapacityPercent' | 'overallPercentage'>,
): string {
  const { remainingCapacityPercent: raw, totalCapacityPercent: total, overallPercentage } = quota;
  if (!Number.isFinite(raw) || raw <= 0 || overallPercentage <= 0) return '0';
  if (overallPercentage >= 100 || raw >= total) return String(Math.round(total));
  if (raw < 1) {
    const clamped = Math.max(0.01, Math.round(raw * 100) / 100);
    return clamped.toFixed(2).replace(/\.?0+$/, '');
  }
  const rounded = Math.round(raw);
  const maxNotFull = Math.max(1, Math.round(total) - 1);
  return String(Math.min(rounded, maxNotFull));
}

export interface PoolQuotaCalculationOptions {
  candidateMinPercent?: number;
  nowEpochSeconds?: number;
}

interface WindowAccumulator {
  weightedSum: number;
  validAccounts: number;
  totalWeight: number;
  schedulableAccounts: number;
  belowThresholdAccounts: number;
  weeklyLockedAccounts: number;
  exhaustedAccounts: number;
  fullAccounts: number;
  earliestResetAt: number | null;
}

function createWindowAccumulator(): WindowAccumulator {
  return {
    weightedSum: 0,
    validAccounts: 0,
    totalWeight: 0,
    schedulableAccounts: 0,
    belowThresholdAccounts: 0,
    weeklyLockedAccounts: 0,
    exhaustedAccounts: 0,
    fullAccounts: 0,
    earliestResetAt: null,
  };
}

function resolveFutureResetSec(bucket: ModelQuotaInfo | null, nowSec: number): number | null {
  if (!bucket) return null;
  const raw = Number.isFinite(bucket.resetTimeEpochSeconds)
    ? bucket.resetTimeEpochSeconds!
    : bucket.resetTimeIso
      ? Math.floor(Date.parse(bucket.resetTimeIso) / 1000)
      : NaN;
  return Number.isFinite(raw) && raw > nowSec ? raw : null;
}

function recordEarliestReset(acc: WindowAccumulator, resetAt: number | null) {
  if (resetAt == null) return;
  if (acc.earliestResetAt == null || resetAt < acc.earliestResetAt) {
    acc.earliestResetAt = resetAt;
  }
}

function finalizeWindow(acc: WindowAccumulator): PoolWindowQuota | null {
  if (acc.validAccounts <= 0 || acc.totalWeight <= 0) return null;
  const totalWeight = Math.round(acc.totalWeight * 100) / 100;
  const totalCapacityPercent = Math.round(totalWeight * 100);
  const remainingWeight = Math.round((acc.weightedSum / 100) * 100) / 100;
  const trulyFull = acc.fullAccounts === acc.validAccounts;
  const trulyExhausted = acc.exhaustedAccounts + acc.weeklyLockedAccounts === acc.validAccounts;
  const remainingCapacityPercent = trulyExhausted
    ? 0
    : trulyFull
      ? totalCapacityPercent
      : Math.min(totalCapacityPercent, Math.max(0, Math.round(acc.weightedSum * 100) / 100));
  return {
    remainingSum: Math.round(acc.weightedSum * 100) / 100,
    validAccounts: acc.validAccounts,
    remainingWeight: trulyExhausted ? 0 : Math.min(totalWeight, Math.max(0, remainingWeight)),
    totalWeight,
    remainingCapacityPercent,
    totalCapacityPercent,
    schedulableAccounts: acc.schedulableAccounts,
    belowThresholdAccounts: acc.belowThresholdAccounts,
    weeklyLockedAccounts: acc.weeklyLockedAccounts,
    exhaustedAccounts: acc.exhaustedAccounts,
    earliestResetAt: acc.earliestResetAt,
    overallPercentage: clampQuotaPercent2(acc.weightedSum / acc.totalWeight, {
      trulyFull,
      trulyExhausted,
    }),
  };
}

function resolveEffectiveMemberTier(
  account: AccountInfo,
  snapshot: AccountQuotaSnapshot | undefined,
): ResolvedTier {
  const resolved = resolveAccountTier(snapshot);
  if (resolved) return resolved;
  const fallback = String(account.profile?.tier || '').trim().toUpperCase();
  if (fallback === 'ULTRA') return 'ULTRA';
  if (fallback === 'ENTERPRISE') return 'ENTERPRISE';
  if (fallback === 'PRO') return 'PRO';
  return 'FREE';
}

function isEligibleForFamily(
  account: AccountInfo,
  snapshot: AccountQuotaSnapshot | undefined,
  family: 'gemini' | 'claude',
): boolean {
  if (family !== 'claude') return true;
  if (String(account.claude_status || '').toUpperCase() === 'RESTRICTED') return false;
  if (snapshot && !snapshot.isError) {
    const groups = snapshot.groups || [];
    const models = snapshot.models || [];
    return (
      groups.some((g) => (g.family || '').toLowerCase() === 'claude') ||
      models.some((m) => {
        const fam = (m.family || '').toLowerCase();
        const id = (m.id || '').toLowerCase();
        return fam === 'claude' || id.includes('claude');
      })
    );
  }
  const tier = resolveEffectiveMemberTier(account, snapshot);
  const tags = account.tags || [];
  return isPaidTier(tier) && !tags.some((t) => t.toLowerCase() === 'jio');
}

function addTierCount(breakdown: PoolTierBreakdown, tier: ResolvedTier, ultraTier: UltraTier | null) {
  if (tier === 'ULTRA') {
    if (ultraTier === '20x') breakdown.ultra20x += 1;
    else breakdown.ultra5x += 1;
  } else if (tier === 'ENTERPRISE') {
    breakdown.enterprise += 1;
  } else if (tier === 'PRO') {
    breakdown.pro += 1;
  } else {
    breakdown.free += 1;
  }
}

interface PoolMemberEntry {
  account: AccountInfo;
  snapshot: AccountQuotaSnapshot | undefined;
  groups: QuotaGroup[];
  tier: ResolvedTier;
  ultraTier: UltraTier | null;
  weight: number;
}

function classifyMemberStatus(params: {
  hasValidFiveHour: boolean;
  hasValidWeekly: boolean;
  isFiveHourExhausted: boolean;
  isWeeklyExhausted: boolean;
  fiveHourRaw: number;
  weeklyRaw: number;
  threshold: number;
}): PoolMemberQuotaStatus {
  const { hasValidFiveHour, hasValidWeekly, isFiveHourExhausted, isWeeklyExhausted, fiveHourRaw, weeklyRaw, threshold } = params;
  if (!hasValidFiveHour && !hasValidWeekly) return 'unsynced';
  if (isWeeklyExhausted && hasValidFiveHour && !isFiveHourExhausted) return 'weekly_locked';
  if (isWeeklyExhausted || isFiveHourExhausted) return 'exhausted';
  if ((hasValidFiveHour && fiveHourRaw <= threshold) || (hasValidWeekly && weeklyRaw <= threshold)) {
    return 'below_threshold';
  }
  return 'ready';
}

interface MemberBucketMetrics {
  fiveHourBucket: ModelQuotaInfo | null;
  weeklyBucket: ModelQuotaInfo | null;
  hasValidFiveHour: boolean;
  hasValidWeekly: boolean;
  isFiveHourExhausted: boolean;
  isWeeklyExhausted: boolean;
  fiveHourRaw: number;
  weeklyRaw: number;
  fiveHourResetAt: number | null;
  weeklyResetAt: number | null;
}

function recordWindowSample(
  acc: WindowAccumulator,
  rawPercent: number,
  weight: number,
  opts: {
    exhausted: boolean;
    weeklyLocked?: boolean;
    belowThreshold: boolean;
    full: boolean;
    resetAt: number | null;
  },
) {
  acc.weightedSum += rawPercent * weight;
  acc.validAccounts += 1;
  acc.totalWeight += weight;
  if (opts.weeklyLocked) {
    acc.weeklyLockedAccounts += 1;
    recordEarliestReset(acc, opts.resetAt);
  } else if (opts.exhausted) {
    acc.exhaustedAccounts += 1;
    recordEarliestReset(acc, opts.resetAt);
  } else if (opts.belowThreshold) {
    acc.belowThresholdAccounts += 1;
    recordEarliestReset(acc, opts.resetAt);
  } else {
    acc.schedulableAccounts += 1;
  }
  if (opts.full) acc.fullAccounts += 1;
}

function updateFiveHourAccumulators(
  m: MemberBucketMetrics,
  weight: number,
  threshold: number,
  rawAcc: WindowAccumulator,
  effAcc: WindowAccumulator,
) {
  if (!m.hasValidFiveHour) return;
  const full5h = isQuotaTrulyFull(m.fiveHourBucket);
  recordWindowSample(rawAcc, m.fiveHourRaw, weight, {
    exhausted: m.isFiveHourExhausted,
    belowThreshold: !m.isFiveHourExhausted && m.fiveHourRaw <= threshold,
    full: full5h,
    resetAt: m.fiveHourResetAt,
  });
  // 有效可调度 5h：周耗尽锁死时贡献归 0，恢复时间看周重置。
  recordWindowSample(effAcc, m.isWeeklyExhausted ? 0 : m.fiveHourRaw, weight, {
    weeklyLocked: m.isWeeklyExhausted && !m.isFiveHourExhausted,
    exhausted: m.isFiveHourExhausted,
    belowThreshold: !m.isWeeklyExhausted && !m.isFiveHourExhausted && m.fiveHourRaw <= threshold,
    full: !m.isWeeklyExhausted && full5h,
    resetAt: m.isWeeklyExhausted ? m.weeklyResetAt : m.fiveHourResetAt,
  });
}

function updateWeeklyAndCapAccumulators(
  m: MemberBucketMetrics,
  weight: number,
  threshold: number,
  weeklyAcc: WindowAccumulator,
  effCapAcc: WindowAccumulator,
) {
  if (m.hasValidWeekly) {
    recordWindowSample(weeklyAcc, m.weeklyRaw, weight, {
      exhausted: m.isWeeklyExhausted,
      belowThreshold: !m.isWeeklyExhausted && m.weeklyRaw <= threshold,
      full: isQuotaTrulyFull(m.weeklyBucket),
      resetAt: m.weeklyResetAt,
    });
  }
  if (!m.hasValidFiveHour && !m.hasValidWeekly) return;
  const capRaw = m.isWeeklyExhausted ? 0 : m.hasValidFiveHour ? m.fiveHourRaw : m.weeklyRaw;
  const capExhausted = m.isWeeklyExhausted || (m.hasValidFiveHour ? m.isFiveHourExhausted : m.isWeeklyExhausted);
  const capFull = !capExhausted && (m.hasValidFiveHour ? isQuotaTrulyFull(m.fiveHourBucket) : isQuotaTrulyFull(m.weeklyBucket));
  const use5hReset = m.hasValidFiveHour && (m.isFiveHourExhausted || m.fiveHourRaw <= threshold);
  recordWindowSample(effCapAcc, capRaw, weight, {
    weeklyLocked: m.isWeeklyExhausted && m.hasValidFiveHour && !m.isFiveHourExhausted,
    exhausted: capExhausted,
    belowThreshold: !capExhausted && (capRaw <= threshold || (m.hasValidWeekly && m.weeklyRaw <= threshold)),
    full: capFull,
    resetAt: m.isWeeklyExhausted ? m.weeklyResetAt : use5hReset ? m.fiveHourResetAt : m.weeklyResetAt,
  });
}

function accumulateMemberWindows(
  entry: PoolMemberEntry,
  family: string,
  threshold: number,
  nowSec: number,
  rawFiveHourAcc: WindowAccumulator,
  effFiveHourAcc: WindowAccumulator,
  weeklyAcc: WindowAccumulator,
  effCapAcc: WindowAccumulator,
): PoolMemberQuotaItem {
  const { account, groups, tier, ultraTier, weight } = entry;
  const { fiveHour: fiveHourBucket, weekly: weeklyBucket } = representativeQuotaWindows(groups, family);
  const hasValidFiveHour = isValidQuotaItem(fiveHourBucket);
  const hasValidWeekly = isValidQuotaItem(weeklyBucket);
  const m: MemberBucketMetrics = {
    fiveHourBucket,
    weeklyBucket,
    hasValidFiveHour,
    hasValidWeekly,
    isFiveHourExhausted: hasValidFiveHour && isQuotaTrulyExhausted(fiveHourBucket),
    isWeeklyExhausted: hasValidWeekly && isQuotaTrulyExhausted(weeklyBucket),
    fiveHourRaw: hasValidFiveHour ? resolveRawQuotaPercent(fiveHourBucket) : 0,
    weeklyRaw: hasValidWeekly ? resolveRawQuotaPercent(weeklyBucket) : 0,
    fiveHourResetAt: resolveFutureResetSec(fiveHourBucket, nowSec),
    weeklyResetAt: resolveFutureResetSec(weeklyBucket, nowSec),
  };

  updateFiveHourAccumulators(m, weight, threshold, rawFiveHourAcc, effFiveHourAcc);
  updateWeeklyAndCapAccumulators(m, weight, threshold, weeklyAcc, effCapAcc);

  const fiveHourPct = hasValidFiveHour ? resolveQuotaPercent(fiveHourBucket) : null;
  const weeklyPct = hasValidWeekly ? resolveQuotaPercent(weeklyBucket) : null;
  return {
    accountId: account.id,
    email: account.profile?.email || account.id,
    tier,
    ultraTier,
    weight,
    fiveHourPercent: fiveHourPct,
    effectiveFiveHourPercent: hasValidFiveHour ? (m.isWeeklyExhausted ? 0 : fiveHourPct) : null,
    weeklyPercent: weeklyPct,
    fiveHourResetAt: m.fiveHourResetAt,
    weeklyResetAt: m.weeklyResetAt,
    status: classifyMemberStatus({
      hasValidFiveHour,
      hasValidWeekly,
      isFiveHourExhausted: m.isFiveHourExhausted,
      isWeeklyExhausted: m.isWeeklyExhausted,
      fiveHourRaw: m.fiveHourRaw,
      weeklyRaw: m.weeklyRaw,
      threshold,
    }),
  };
}

/** 单模型族池配额聚合（按 Free=0.25×、Pro=1×、Ultra=5×/20× 倍率加权） */
function aggregateFamilyQuota(
  family: 'gemini' | 'claude',
  label: string,
  entries: PoolMemberEntry[],
  threshold: number,
  nowSec: number,
): PoolFamilyQuotaSummary | null {
  const familyEntries = entries.filter((e) => isEligibleForFamily(e.account, e.snapshot, family));
  if (familyEntries.length === 0) return null;

  const rawFiveHourAcc = createWindowAccumulator();
  const effFiveHourAcc = createWindowAccumulator();
  const weeklyAcc = createWindowAccumulator();
  const effCapAcc = createWindowAccumulator();
  const tierBreakdown: PoolTierBreakdown = { ultra20x: 0, ultra5x: 0, pro: 0, enterprise: 0, free: 0 };
  const members: PoolMemberQuotaItem[] = [];

  for (const entry of familyEntries) {
    addTierCount(tierBreakdown, entry.tier, entry.ultraTier);
    members.push(
      accumulateMemberWindows(entry, family, threshold, nowSec, rawFiveHourAcc, effFiveHourAcc, weeklyAcc, effCapAcc),
    );
  }

  members.sort((a, b) => b.weight - a.weight || a.email.localeCompare(b.email));

  const fiveHour = finalizeWindow(rawFiveHourAcc);
  const effectiveFiveHour = finalizeWindow(effFiveHourAcc);
  const weekly = finalizeWindow(weeklyAcc);
  const effectiveCapacity = finalizeWindow(effCapAcc);
  if (!fiveHour && !weekly && !effectiveCapacity) return null;

  const syncedMembers = members.filter((m) => m.status !== 'unsynced').length;
  const schedulableMembers = members.filter((m) => m.status === 'ready').length;
  const totalCapacityPercent = Math.round(members.reduce((sum, m) => sum + m.weight, 0) * 100);
  return {
    family,
    label,
    fiveHour,
    effectiveFiveHour,
    weekly,
    effectiveCapacity,
    totalPoolMembers: familyEntries.length,
    schedulableMembers,
    totalCapacityPercent,
    syncedMembers,
    unsyncedMembers: familyEntries.length - syncedMembers,
    tierBreakdown,
    members,
  };
}

/** 全池配额聚合（按 Free=0.25×、Pro=1×、Ultra=5×/20× 倍率加权计算，并产出构成与成员明细） */
export function calculatePoolQuotaSummaries(
  accounts: AccountInfo[],
  quotas: Record<string, AccountQuotaSnapshot>,
  excludedAccountIds: Set<string>,
  options?: PoolQuotaCalculationOptions,
): PoolFamilyQuotaSummary[] {
  const threshold =
    options?.candidateMinPercent != null && Number.isFinite(options.candidateMinPercent) && options.candidateMinPercent >= 1
      ? options.candidateMinPercent
      : 0;
  const nowSec = options?.nowEpochSeconds ?? Math.floor(Date.now() / 1000);

  const entries: PoolMemberEntry[] = accounts
    .filter((acc) => isAccountPoolMember(acc, quotas[acc.id], excludedAccountIds))
    .map((acc) => {
      const snapshot = quotas[acc.id];
      const tier = resolveEffectiveMemberTier(acc, snapshot);
      const ultraTier = tier === 'ULTRA' ? resolveUltraTier(snapshot, acc.ultra_tier).tier : null;
      return {
        account: acc,
        snapshot,
        groups: normalizedDisplayGroups(snapshot),
        tier,
        ultraTier,
        weight: resolveAccountQuotaWeight(snapshot, acc.profile?.tier, acc.ultra_tier),
      };
    });

  const result: PoolFamilyQuotaSummary[] = [];
  for (const [family, label] of DISPLAY_FAMILIES) {
    const summary = aggregateFamilyQuota(family, label, entries, threshold, nowSec);
    if (summary) result.push(summary);
  }
  return result;
}

/** 账号池成员判定（与 isConfiguredPoolAccount 对齐：排除无可用凭据、异常、封禁及手动排除账号） */
export function isAccountPoolMember(
  account: AccountInfo,
  snapshot: AccountQuotaSnapshot | null | undefined,
  excludedAccountIds?: ReadonlySet<string>,
): boolean {
  if (excludedAccountIds?.has(account.id)) return false;
  if (account.has_usable_credential === false) return false;
  const status = String(account.status || '').toUpperCase();
  if (status === 'EXPIRED' || status === 'ERROR') return false;
  if (!snapshot) return true;
  return !snapshot.isForbidden && !snapshot.isError;
}
