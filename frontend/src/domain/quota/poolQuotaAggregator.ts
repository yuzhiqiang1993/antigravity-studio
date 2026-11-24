/**
 * Accounts 号池配额聚合与配额快照派生纯逻辑层
 *
 * - `presentation/PoolQuotaAggregator.kt`            —— 池配额聚合
 * - `AccountQuotaSnapshot.kt` 扩展属性               —— 配额快照派生与分桶
 * - `./accountAnomaly.ts`                            —— 卡片基础枚举与异常诊断（重导出保持兼容）
 */
import { isPaidTier, resolveAccountTier } from './tierResolver.ts';
import { argonQuotaDisplay, isArgonQuota, standardQuotaGroups } from './argonQuota.ts';
import { familyQuotaBuckets, lowestQuota } from './quotaBuckets.ts';
import {
  clampQuotaPercent2,
  isQuotaTrulyExhausted,
  isQuotaTrulyFull,
  isValidQuotaItem,
  resolveRawQuotaPercent,
} from '../../utils/quotaFormat.ts';
import type {
  AccountInfo,
  AccountQuotaSnapshot,
  ModelQuotaInfo,
  QuotaGroup,
} from '../../types';
import {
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

/**
 * 卡片与评分共用的普通模型族分组来源，不合成或改写额度窗口。
 * 普通 gemini / claude 按窗口优先使用 groups；缺失时仅从 models 补真实窗口。
 * Argon 独立池由 argonQuotaDisplay 展示，不参与普通模型族指标。
 */
export function normalizedDisplayGroups(snapshot?: AccountQuotaSnapshot | null): QuotaGroup[] {
  if (!snapshot) return [];
  const groups = snapshot.groups || [];
  const result = standardQuotaGroups(groups);
  const models = (snapshot.models || []).filter((model) => !model.disabled && !isArgonQuota(model));
  const matchesFamily = (m: ModelQuotaInfo, family: string) =>
    (m.family || '').toLowerCase() === family ||
    (!m.family && (m.id || '').toLowerCase().includes(family));

  const fallbackModels = (family: string) =>
    models.filter(
      (model) =>
        matchesFamily(model, family) &&
        (groups.length === 0 ||
          ((model.window === '5h' || model.window === 'weekly') &&
            familyQuotaBuckets(result, family, model.window).length === 0)),
    );

  const geminiModels = fallbackModels('gemini');
  if (geminiModels.length > 0) {
    result.push({
      family: 'gemini',
      label: 'Gemini',
      displayName: 'Gemini',
      buckets: geminiModels,
    } as QuotaGroup);
  }

  const claudeModels = fallbackModels('claude');
  if (claudeModels.length > 0) {
    result.push({
      family: 'claude',
      label: 'Claude',
      displayName: 'Claude',
      buckets: claudeModels,
    } as QuotaGroup);
  }

  return result;
}

export interface PoolWindowQuota {
  remainingSum: number;
  validAccounts: number;
  exhaustedAccounts: number;
  overallPercentage: number;
}

export interface PoolFamilyQuotaSummary {
  family: string;
  label: string;
  fiveHour: PoolWindowQuota | null;
  weekly: PoolWindowQuota | null;
  effectiveCapacity: PoolWindowQuota | null;
  sharedAccounts?: number;
}

function summarizeWindow(
  remainingSum: number,
  validAccounts: number,
  exhaustedAccounts: number,
  fullAccounts: number,
): PoolWindowQuota | null {
  if (validAccounts <= 0) return null;
  return {
    remainingSum: Math.round(remainingSum * 100) / 100,
    validAccounts,
    exhaustedAccounts,
    overallPercentage: clampQuotaPercent2(remainingSum / validAccounts, {
      trulyFull: fullAccounts === validAccounts,
      trulyExhausted: exhaustedAccounts === validAccounts,
    }),
  };
}

/** 单模型族池配额聚合 */
export function aggregateFamilyQuota(
  family: string,
  label: string,
  accounts: AccountInfo[],
  quotas: Record<string, AccountQuotaSnapshot>,
): PoolFamilyQuotaSummary | null {
  let fiveHourRemainingSum = 0;
  let fiveHourValidAccounts = 0;
  let fiveHourExhaustedAccounts = 0;
  let fiveHourFullAccounts = 0;

  let weeklyRemainingSum = 0;
  let weeklyValidAccounts = 0;
  let weeklyExhaustedAccounts = 0;
  let weeklyFullAccounts = 0;

  let effectiveRemainingSum = 0;
  let effectiveValidAccounts = 0;
  let effectiveExhaustedAccounts = 0;
  let effectiveFullAccounts = 0;

  const targetFamily = family.toLowerCase();

  for (const acc of accounts) {
    const snapshot = quotas[acc.id];
    if (!snapshot || snapshot.isForbidden || snapshot.isError) continue;

    const groups = snapshot.groups || [];
    let fiveHourBucket: ModelQuotaInfo | null = null;
    let weeklyBucket: ModelQuotaInfo | null = null;

    if (groups.length > 0) {
      const stdGroups = standardQuotaGroups(groups);
      fiveHourBucket = lowestQuota(familyQuotaBuckets(stdGroups, targetFamily, '5h'));
      weeklyBucket = lowestQuota(familyQuotaBuckets(stdGroups, targetFamily, 'weekly'));
    } else {
      const familyModels = (snapshot.models || []).filter(
        (m) =>
          !m.disabled &&
          !isArgonQuota(m) &&
          ((m.family || '').toLowerCase() === targetFamily ||
            m.id.toLowerCase().includes(targetFamily)),
      );
      fiveHourBucket = lowestQuota(familyModels.filter((b) => b.window === '5h'));
      weeklyBucket = lowestQuota(familyModels.filter((b) => b.window === 'weekly'));
    }

    const hasValidFiveHour = isValidQuotaItem(fiveHourBucket);
    const hasValidWeekly = isValidQuotaItem(weeklyBucket);

    if (hasValidFiveHour) {
      fiveHourRemainingSum += resolveRawQuotaPercent(fiveHourBucket);
      fiveHourValidAccounts += 1;
      if (isQuotaTrulyExhausted(fiveHourBucket)) fiveHourExhaustedAccounts += 1;
      if (isQuotaTrulyFull(fiveHourBucket)) fiveHourFullAccounts += 1;
    }

    if (hasValidWeekly) {
      weeklyRemainingSum += resolveRawQuotaPercent(weeklyBucket);
      weeklyValidAccounts += 1;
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

      effectiveRemainingSum += effectiveContribution;
      effectiveValidAccounts += 1;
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
      fiveHourExhaustedAccounts,
      fiveHourFullAccounts,
    ),
    weekly: summarizeWindow(
      weeklyRemainingSum,
      weeklyValidAccounts,
      weeklyExhaustedAccounts,
      weeklyFullAccounts,
    ),
    effectiveCapacity: summarizeWindow(
      effectiveRemainingSum,
      effectiveValidAccounts,
      effectiveExhaustedAccounts,
      effectiveFullAccounts,
    ),
  };

  if (!summary.fiveHour && !summary.weekly && !summary.effectiveCapacity) return null;
  return summary;
}

function aggregateArgonQuota(
  accounts: AccountInfo[],
  quotas: Record<string, AccountQuotaSnapshot>,
): PoolFamilyQuotaSummary | null {
  let remainingSum = 0;
  let validAccounts = 0;
  let exhaustedAccounts = 0;
  let fullAccounts = 0;
  let sharedAccounts = 0;
  for (const account of accounts) {
    const display = argonQuotaDisplay(quotas[account.id]);
    if (display?.state === 'shared') {
      sharedAccounts += 1;
      continue;
    }
    const weekly = display?.state === 'independent' ? display.weekly : undefined;
    if (!isValidQuotaItem(weekly)) continue;
    remainingSum += resolveRawQuotaPercent(weekly);
    validAccounts += 1;
    if (isQuotaTrulyExhausted(weekly)) exhaustedAccounts += 1;
    if (isQuotaTrulyFull(weekly)) fullAccounts += 1;
  }
  if (validAccounts === 0 && sharedAccounts === 0) return null;
  return {
    family: 'gemini-argon',
    label: 'Argon',
    fiveHour: null,
    weekly: summarizeWindow(remainingSum, validAccounts, exhaustedAccounts, fullAccounts),
    effectiveCapacity: null,
    sharedAccounts,
  };
}

/** 全池配额聚合（1:1 对齐 PoolQuotaAggregator.calculate） */
export function calculatePoolQuotaSummaries(
  accounts: AccountInfo[],
  quotas: Record<string, AccountQuotaSnapshot>,
  excludedAccountIds: Set<string>,
): PoolFamilyQuotaSummary[] {
  const members = accounts.filter((acc) =>
    isAccountPoolMember(acc, quotas[acc.id], excludedAccountIds),
  );
  const result: PoolFamilyQuotaSummary[] = [];
  const gemini = aggregateFamilyQuota('gemini', 'Gemini', members, quotas);
  if (gemini) result.push(gemini);
  const claude = aggregateFamilyQuota('claude', 'Claude', members, quotas);
  if (claude) result.push(claude);
  const argon = aggregateArgonQuota(members, quotas);
  if (argon) result.push(argon);
  return result;
}

/** 账号池成员判定（1:1 对齐 AccountPoolMembership.isMember） */
export function isAccountPoolMember(
  account: AccountInfo,
  snapshot: AccountQuotaSnapshot | null | undefined,
  excludedAccountIds: Set<string>,
): boolean {
  if (excludedAccountIds.has(account.id)) return false;
  const status = String(account.status || '').toUpperCase();
  if (status === 'EXPIRED' || status === 'ERROR') return false;
  if (!snapshot) return true;
  return !snapshot.isForbidden && !snapshot.isError;
}
