/**
 * Accounts 号池配额聚合与配额快照派生纯逻辑层
 *
 * - `presentation/PoolQuotaAggregator.kt`            —— 池配额聚合
 * - `AccountQuotaSnapshot.kt` 扩展属性               —— 配额快照派生与分桶
 * - `./accountAnomaly.ts`                            —— 卡片基础枚举与异常诊断（重导出保持兼容）
 */
import { isPaidTier, resolveAccountQuotaWeight, resolveAccountTier } from './tierResolver.ts';
import { representativeQuotaWindows } from './quotaBuckets.ts';
import {
  clampQuotaPercent2,
  isQuotaTrulyExhausted,
  isQuotaTrulyFull,
  isValidQuotaItem,
  resolveRawQuotaPercent,
} from './quotaFormat.ts';
import type {
  AccountInfo,
  AccountQuotaSnapshot,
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

export {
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
};

/** 渠道层级（快照权威优先，1:1 对齐 AccountQuotaSnapshot.effectiveProChannelTier） */
export function effectiveProChannelTier(
  snapshot?: AccountQuotaSnapshot | null,
): AccountProChannelTier | null {
  if (!snapshot) return null;
  const raw = String((snapshot as unknown as { proChannelTier?: string }).proChannelTier || '')
    .toUpperCase();
  if (raw === 'PROMO_GEMINI_ONLY') return 'PROMO_GEMINI_ONLY';
  if (raw === 'COMMERCIAL_PAID' || raw === 'PROMO_EXPIRING') return 'COMMERCIAL_PAID';
  // 快照未携带渠道层级时，用付费计划证据兜底（paidTier 才是订阅判据）。
  if (!isPaidTier(resolveAccountTier(snapshot))) return 'FREE';
  const groups = snapshot.groups || [];
  if (groups.length > 0 && !groups.some((g) => (g.family || '').toLowerCase() === 'claude')) {
    return 'PROMO_GEMINI_ONLY';
  }
  return 'COMMERCIAL_PAID';
}

const DISPLAY_FAMILIES = [['gemini', 'Gemini'], ['claude', 'Claude']] as const;

/**
 * 卡片与评分共用的模型族分组来源，不合成或改写额度窗口。
 * gemini / claude 按窗口优先使用 groups；缺失时仅从 models 补真实窗口。
 */
export function normalizedDisplayGroups(snapshot?: AccountQuotaSnapshot | null): QuotaGroup[] {
  if (!snapshot) return [];
  const groups = snapshot.groups || [];
  const result: QuotaGroup[] = groups
    .map((group) => ({
      ...group,
      buckets: (group.buckets || []).filter((bucket) => !bucket.disabled),
    }))
    .filter((group) => group.buckets.length > 0);
  const models = snapshot.models;
  if (!models?.length) return result;

  for (const [family, label] of DISPLAY_FAMILIES) {
    // 每个模型族只检查一次已有窗口，避免为每条模型记录重新扫描、去重整个分组。
    const windows = new Set<string>();
    for (const group of result) {
      if ((group.family || '').toLowerCase() !== family) continue;
      for (const bucket of group.buckets) windows.add(bucket.window);
    }
    if (windows.has('5h') && windows.has('weekly')) continue;
    const buckets = models.filter((model) => {
      if (model.disabled) return false;
      if (groups.length > 0 && (windows.has(model.window) || (model.window !== '5h' && model.window !== 'weekly'))) {
        return false;
      }
      return model.family
        ? model.family.toLowerCase() === family
        : (model.id || '').toLowerCase().includes(family);
    });
    if (buckets.length > 0) result.push({ family, label, displayName: label, buckets });
  }
  return result;
}

export interface PoolWindowQuota {
  remainingSum: number;
  validAccounts: number;
  /** 按 Pro=1×、Ultra=5×/20× 折算后的等效总容量（权重之和） */
  totalWeight: number;
  exhaustedAccounts: number;
  overallPercentage: number;
}

export interface PoolFamilyQuotaSummary {
  family: string;
  label: string;
  fiveHour: PoolWindowQuota | null;
  weekly: PoolWindowQuota | null;
  effectiveCapacity: PoolWindowQuota | null;
}

interface PoolQuotaMember {
  groups: QuotaGroup[];
  weight: number;
}

function summarizeWindow(
  weightedRemainingSum: number,
  validAccounts: number,
  totalWeight: number,
  exhaustedAccounts: number,
  fullAccounts: number,
): PoolWindowQuota | null {
  if (validAccounts <= 0 || totalWeight <= 0) return null;
  return {
    remainingSum: Math.round(weightedRemainingSum * 100) / 100,
    validAccounts,
    totalWeight,
    exhaustedAccounts,
    overallPercentage: clampQuotaPercent2(weightedRemainingSum / totalWeight, {
      trulyFull: fullAccounts === validAccounts,
      trulyExhausted: exhaustedAccounts === validAccounts,
    }),
  };
}

/** 单模型族池配额聚合（按账号容量倍率加权计算：Pro=1×，Ultra 5x=5×，Ultra 20x=20×） */
function aggregateFamilyQuota(
  family: string,
  label: string,
  members: PoolQuotaMember[],
): PoolFamilyQuotaSummary | null {
  let fiveHourRemainingSum = 0;
  let fiveHourValidAccounts = 0;
  let fiveHourTotalWeight = 0;
  let fiveHourExhaustedAccounts = 0;
  let fiveHourFullAccounts = 0;

  let weeklyRemainingSum = 0;
  let weeklyValidAccounts = 0;
  let weeklyTotalWeight = 0;
  let weeklyExhaustedAccounts = 0;
  let weeklyFullAccounts = 0;

  let effectiveRemainingSum = 0;
  let effectiveValidAccounts = 0;
  let effectiveTotalWeight = 0;
  let effectiveExhaustedAccounts = 0;
  let effectiveFullAccounts = 0;

  for (const { groups, weight } of members) {
    const { fiveHour: fiveHourBucket, weekly: weeklyBucket } = representativeQuotaWindows(groups, family);
    const hasValidFiveHour = isValidQuotaItem(fiveHourBucket);
    const hasValidWeekly = isValidQuotaItem(weeklyBucket);

    if (hasValidFiveHour) {
      fiveHourRemainingSum += resolveRawQuotaPercent(fiveHourBucket) * weight;
      fiveHourValidAccounts += 1;
      fiveHourTotalWeight += weight;
      if (isQuotaTrulyExhausted(fiveHourBucket)) fiveHourExhaustedAccounts += 1;
      if (isQuotaTrulyFull(fiveHourBucket)) fiveHourFullAccounts += 1;
    }

    if (hasValidWeekly) {
      weeklyRemainingSum += resolveRawQuotaPercent(weeklyBucket) * weight;
      weeklyValidAccounts += 1;
      weeklyTotalWeight += weight;
      if (isQuotaTrulyExhausted(weeklyBucket)) weeklyExhaustedAccounts += 1;
      if (isQuotaTrulyFull(weeklyBucket)) weeklyFullAccounts += 1;
    }

    // 有效可调度 5 小时容量：周额度耗尽的账号贡献为 0
    if (hasValidFiveHour || hasValidWeekly) {
      const isWeeklyExhausted = hasValidWeekly && isQuotaTrulyExhausted(weeklyBucket);
      const rawFiveHourPct = hasValidFiveHour ? resolveRawQuotaPercent(fiveHourBucket) : 100;
      const effectiveContribution = isWeeklyExhausted ? 0 : rawFiveHourPct;
      const isEffectiveExhausted =
        isWeeklyExhausted || (hasValidFiveHour && isQuotaTrulyExhausted(fiveHourBucket));
      const isEffectiveFull =
        !isEffectiveExhausted && (!hasValidFiveHour || isQuotaTrulyFull(fiveHourBucket));

      effectiveRemainingSum += effectiveContribution * weight;
      effectiveValidAccounts += 1;
      effectiveTotalWeight += weight;
      if (isEffectiveExhausted) effectiveExhaustedAccounts += 1;
      if (isEffectiveFull) effectiveFullAccounts += 1;
    }
  }

  const summary: PoolFamilyQuotaSummary = {
    family,
    label,
    fiveHour: summarizeWindow(
      fiveHourRemainingSum,
      fiveHourValidAccounts,
      fiveHourTotalWeight,
      fiveHourExhaustedAccounts,
      fiveHourFullAccounts,
    ),
    weekly: summarizeWindow(
      weeklyRemainingSum,
      weeklyValidAccounts,
      weeklyTotalWeight,
      weeklyExhaustedAccounts,
      weeklyFullAccounts,
    ),
    effectiveCapacity: summarizeWindow(
      effectiveRemainingSum,
      effectiveValidAccounts,
      effectiveTotalWeight,
      effectiveExhaustedAccounts,
      effectiveFullAccounts,
    ),
  };

  if (!summary.fiveHour && !summary.weekly && !summary.effectiveCapacity) return null;
  return summary;
}

/** 全池配额聚合（按 Pro=1×、Ultra=5×/20× 倍率加权计算） */
export function calculatePoolQuotaSummaries(
  accounts: AccountInfo[],
  quotas: Record<string, AccountQuotaSnapshot>,
  excludedAccountIds: Set<string>,
): PoolFamilyQuotaSummary[] {
  const members: PoolQuotaMember[] = accounts
    .filter((acc) => isAccountPoolMember(acc, quotas[acc.id], excludedAccountIds))
    .map((acc) => {
      const snapshot = quotas[acc.id];
      return {
        groups: normalizedDisplayGroups(snapshot),
        weight: resolveAccountQuotaWeight(snapshot, acc.profile?.tier, acc.ultra_tier),
      };
    });
  const result: PoolFamilyQuotaSummary[] = [];
  for (const [family, label] of DISPLAY_FAMILIES) {
    const summary = aggregateFamilyQuota(family, label, members);
    if (summary) result.push(summary);
  }
  return result;
}

/** 账号池成员判定（1:1 对齐 AccountPoolMembership.isMember） */
export function isAccountPoolMember(
  account: AccountInfo,
  snapshot: AccountQuotaSnapshot | null | undefined,
  excludedAccountIds?: ReadonlySet<string>,
): boolean {
  if (excludedAccountIds?.has(account.id)) return false;
  const status = String(account.status || '').toUpperCase();
  if (status === 'EXPIRED' || status === 'ERROR') return false;
  if (!snapshot) return true;
  return !snapshot.isForbidden && !snapshot.isError;
}
