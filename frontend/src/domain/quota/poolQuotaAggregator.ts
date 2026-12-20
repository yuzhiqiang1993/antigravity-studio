/**
 * Accounts 号池配额聚合与配额快照派生纯逻辑层
 *
 * - 统一号池成员资格、Pro 倍率加权（Free=0.25×、Pro/Enterprise=1×、Ultra=5×/20×）、
 *   周耗尽锁死 5h 修正、换号阈值受限统计与池内成员明细。
 */
import {
  isClaudeEligibleAccount,
  resolvePoolCapacity,
  type ResolvedTier,
  type UltraTier,
} from './tierResolver.ts';
import {
  createWindowAccumulator,
  finalizeWindow,
  recordWindowSample,
  resolveFutureResetSec,
  type PoolWindowQuota,
  type WindowAccumulator,
} from './poolQuotaWindows.ts';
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
  formatPoolCapacityNumber,
  formatPoolCapacityPercent,
  type PoolWindowQuota,
} from './poolQuotaWindows.ts';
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

export interface PoolTierBreakdown {
  ultra20x: number;
  ultra5x: number;
  pro: number;
  enterprise: number;
  free: number;
}

type PoolMemberQuotaStatus =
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
  /** 裸 5h 窗口加权汇总（未扣除周锁死与换号阈值保留区） */
  fiveHour: PoolWindowQuota | null;
  /** 真实净可调度 5h 窗口汇总（周耗尽/低于阈值时记 0，其余扣除每号阈值保留区） */
  effectiveFiveHour: PoolWindowQuota | null;
  /** 净可调度周窗口加权汇总（周耗尽/低于阈值时记 0，其余扣除每号阈值保留区） */
  weekly: PoolWindowQuota | null;
  /** 有效净可调度容量（优先有效 5h；仅含周窗口的账号按净周剩余计入） */
  effectiveCapacity: PoolWindowQuota | null;
  totalPoolMembers: number;
  /** 当前高于阈值且未被周额度锁死、可立即接力调度的成员数 */
  schedulableMembers: number;
  /** 入池成员按 1 Pro = 100% 累加的物理总容量上限百分比 */
  totalCapacityPercent: number;
  /** 扣除换号阈值保留区后的全池可调度容量上限百分比 */
  schedulableCapacityPercent: number;
  /** 本次聚合生效的换号阈值百分比（调度关闭时为 0） */
  effectiveThreshold: number;
  syncedMembers: number;
  unsyncedMembers: number;
  tierBreakdown: PoolTierBreakdown;
  members: PoolMemberQuotaItem[];
}

interface PoolQuotaCalculationOptions {
  candidateMinPercent?: number;
  /** 是否开启账号池调度；关闭时无换号阈值约束（按 0% 处理）。默认 true。 */
  relayEnabled?: boolean;
  nowEpochSeconds?: number;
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

function resolveLaterResetAt(a: number | null, b: number | null): number | null {
  if (a == null) return b;
  if (b == null) return a;
  return Math.max(a, b);
}

function classifyMemberStatus(m: MemberBucketMetrics): PoolMemberQuotaStatus {
  if (!m.hasValidFiveHour && !m.hasValidWeekly) return 'unsynced';
  if (m.isWeeklyBlocked && m.hasValidFiveHour && !m.isFiveHourExhausted) return 'weekly_locked';
  if (m.isWeeklyExhausted || m.isFiveHourExhausted) return 'exhausted';
  if (m.isFiveHourBelowThreshold || m.isWeeklyBelowThreshold) return 'below_threshold';
  return 'ready';
}

interface MemberBucketMetrics {
  fiveHourBucket: ModelQuotaInfo | null;
  weeklyBucket: ModelQuotaInfo | null;
  hasValidFiveHour: boolean;
  hasValidWeekly: boolean;
  isFiveHourExhausted: boolean;
  isWeeklyExhausted: boolean;
  isFiveHourBelowThreshold: boolean;
  isWeeklyBelowThreshold: boolean;
  isFiveHourBlocked: boolean;
  isWeeklyBlocked: boolean;
  fiveHourRaw: number;
  weeklyRaw: number;
  fiveHourResetAt: number | null;
  weeklyResetAt: number | null;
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
    belowThreshold: m.isFiveHourBelowThreshold,
    full: full5h,
    resetAt: m.fiveHourResetAt,
  });
  // 净可调度 5h：周耗尽或低于阈值时锁死归 0，5h 耗尽或低于阈值时归 0，其余扣除阈值保留区。
  const netFiveHour = m.isWeeklyBlocked || m.isFiveHourBlocked
    ? 0
    : Math.max(0, m.fiveHourRaw - threshold);
  const resetAt = m.isWeeklyBlocked
    ? (m.isFiveHourBlocked ? resolveLaterResetAt(m.fiveHourResetAt, m.weeklyResetAt) : m.weeklyResetAt)
    : m.fiveHourResetAt;
  recordWindowSample(effAcc, netFiveHour, weight, {
    weeklyLocked: m.isWeeklyBlocked && !m.isFiveHourExhausted,
    exhausted: m.isFiveHourExhausted,
    belowThreshold: !m.isWeeklyBlocked && m.isFiveHourBelowThreshold,
    full: !m.isWeeklyBlocked && !m.isFiveHourBlocked && full5h,
    resetAt,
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
    const netWeekly = m.isWeeklyBlocked ? 0 : Math.max(0, m.weeklyRaw - threshold);
    recordWindowSample(weeklyAcc, netWeekly, weight, {
      exhausted: m.isWeeklyExhausted,
      belowThreshold: m.isWeeklyBelowThreshold,
      full: !m.isWeeklyBlocked && isQuotaTrulyFull(m.weeklyBucket),
      resetAt: m.weeklyResetAt,
    });
  }
  if (!m.hasValidFiveHour && !m.hasValidWeekly) return;
  const capBlocked = m.isWeeklyBlocked || (m.hasValidFiveHour && m.isFiveHourBlocked);
  const capNet = capBlocked
    ? 0
    : Math.max(0, (m.hasValidFiveHour ? m.fiveHourRaw : m.weeklyRaw) - threshold);
  const capExhausted = m.isWeeklyExhausted || (m.hasValidFiveHour && m.isFiveHourExhausted);
  const capFull = !capBlocked && (
    m.hasValidFiveHour ? isQuotaTrulyFull(m.fiveHourBucket) : isQuotaTrulyFull(m.weeklyBucket)
  );
  const capResetAt = m.isWeeklyBlocked
    ? (m.hasValidFiveHour && m.isFiveHourBlocked
      ? resolveLaterResetAt(m.fiveHourResetAt, m.weeklyResetAt)
      : m.weeklyResetAt)
    : (m.hasValidFiveHour && m.isFiveHourBlocked ? m.fiveHourResetAt : m.weeklyResetAt);
  recordWindowSample(effCapAcc, capNet, weight, {
    weeklyLocked: m.isWeeklyBlocked && m.hasValidFiveHour && !m.isFiveHourExhausted,
    exhausted: capExhausted,
    belowThreshold: !capExhausted && (
      (m.hasValidFiveHour && !m.isWeeklyBlocked && m.isFiveHourBelowThreshold) ||
      (!m.hasValidFiveHour && m.isWeeklyBelowThreshold)
    ),
    full: capFull,
    resetAt: capResetAt,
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
  const isFiveHourExhausted = hasValidFiveHour && isQuotaTrulyExhausted(fiveHourBucket);
  const isWeeklyExhausted = hasValidWeekly && isQuotaTrulyExhausted(weeklyBucket);
  const fiveHourRaw = hasValidFiveHour ? resolveRawQuotaPercent(fiveHourBucket) : 0;
  const weeklyRaw = hasValidWeekly ? resolveRawQuotaPercent(weeklyBucket) : 0;
  const isFiveHourBelowThreshold = hasValidFiveHour && !isFiveHourExhausted && threshold > 0 && fiveHourRaw <= threshold;
  const isWeeklyBelowThreshold = hasValidWeekly && !isWeeklyExhausted && threshold > 0 && weeklyRaw <= threshold;
  const m: MemberBucketMetrics = {
    fiveHourBucket,
    weeklyBucket,
    hasValidFiveHour,
    hasValidWeekly,
    isFiveHourExhausted,
    isWeeklyExhausted,
    isFiveHourBelowThreshold,
    isWeeklyBelowThreshold,
    isFiveHourBlocked: isFiveHourExhausted || isFiveHourBelowThreshold,
    isWeeklyBlocked: isWeeklyExhausted || isWeeklyBelowThreshold,
    fiveHourRaw,
    weeklyRaw,
    fiveHourResetAt: resolveFutureResetSec(fiveHourBucket, nowSec),
    weeklyResetAt: resolveFutureResetSec(weeklyBucket, nowSec),
  };

  updateFiveHourAccumulators(m, weight, threshold, rawFiveHourAcc, effFiveHourAcc);
  updateWeeklyAndCapAccumulators(m, weight, threshold, weeklyAcc, effCapAcc);

  const fiveHourPct = hasValidFiveHour ? resolveQuotaPercent(fiveHourBucket) : null;
  const weeklyPct = hasValidWeekly ? resolveQuotaPercent(weeklyBucket) : null;
  const effectiveFiveHourPercent = !hasValidFiveHour
    ? null
    : m.isWeeklyBlocked || m.isFiveHourBlocked
      ? 0
      : threshold > 0
        ? clampQuotaPercent2(fiveHourRaw - threshold, { trulyFull: false, trulyExhausted: false })
        : fiveHourPct;
  return {
    accountId: account.id,
    email: account.profile?.email || account.id,
    tier,
    ultraTier,
    weight,
    fiveHourPercent: fiveHourPct,
    effectiveFiveHourPercent,
    weeklyPercent: weeklyPct,
    fiveHourResetAt: m.fiveHourResetAt,
    weeklyResetAt: m.weeklyResetAt,
    status: classifyMemberStatus(m),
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
  const rawFiveHourAcc = createWindowAccumulator();
  const effFiveHourAcc = createWindowAccumulator();
  const weeklyAcc = createWindowAccumulator();
  const effCapAcc = createWindowAccumulator();
  const tierBreakdown: PoolTierBreakdown = { ultra20x: 0, ultra5x: 0, pro: 0, enterprise: 0, free: 0 };
  const members: PoolMemberQuotaItem[] = [];

  let syncedMembers = 0;
  let schedulableMembers = 0;
  for (const entry of entries) {
    if (family === 'claude' && !isClaudeEligibleAccount(entry.account, entry.snapshot, entry.tier)) continue;
    addTierCount(tierBreakdown, entry.tier, entry.ultraTier);
    const member = accumulateMemberWindows(
      entry, family, threshold, nowSec, rawFiveHourAcc, effFiveHourAcc, weeklyAcc, effCapAcc,
    );
    members.push(member);
    if (member.status !== 'unsynced') syncedMembers += 1;
    if (member.status === 'ready') schedulableMembers += 1;
  }
  if (members.length === 0) return null;

  members.sort((a, b) => b.weight - a.weight || a.email.localeCompare(b.email));

  const unitCapacityPercent = 100 - threshold;
  const fiveHour = finalizeWindow(rawFiveHourAcc, 100);
  const effectiveFiveHour = finalizeWindow(effFiveHourAcc, unitCapacityPercent);
  const weekly = finalizeWindow(weeklyAcc, unitCapacityPercent);
  const effectiveCapacity = finalizeWindow(effCapAcc, unitCapacityPercent);
  if (!fiveHour && !weekly && !effectiveCapacity) return null;

  const totalWeightSum = members.reduce((sum, m) => sum + m.weight, 0);
  const totalCapacityPercent = Math.round(totalWeightSum * 100);
  const schedulableCapacityPercent = Math.round(totalWeightSum * unitCapacityPercent * 100) / 100;
  return {
    family,
    label,
    fiveHour,
    effectiveFiveHour,
    weekly,
    effectiveCapacity,
    totalPoolMembers: members.length,
    schedulableMembers,
    totalCapacityPercent,
    schedulableCapacityPercent,
    effectiveThreshold: threshold,
    syncedMembers,
    unsyncedMembers: members.length - syncedMembers,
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
  const relayEnabled = options?.relayEnabled !== false;
  const threshold =
    relayEnabled &&
    options?.candidateMinPercent != null &&
    Number.isFinite(options.candidateMinPercent) &&
    options.candidateMinPercent >= 1
      ? Math.min(options.candidateMinPercent, 99)
      : 0;
  const nowSec = options?.nowEpochSeconds ?? Math.floor(Date.now() / 1000);

  const entries: PoolMemberEntry[] = accounts
    .filter((acc) => isAccountPoolMember(acc, quotas[acc.id], excludedAccountIds))
    .map((acc) => {
      const snapshot = quotas[acc.id];
      return {
        account: acc,
        snapshot,
        groups: normalizedDisplayGroups(snapshot),
        ...resolvePoolCapacity(snapshot, acc.profile?.tier, acc.ultra_tier),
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

/** 选取用于展示的主 5h 指标：优先扣除周耗尽锁死后的真实可用 5h。 */
export function resolvePrimaryFiveHourQuota(
  summary?: PoolFamilyQuotaSummary | null,
): PoolWindowQuota | null {
  return summary?.effectiveFiveHour ?? summary?.fiveHour ?? null;
}
