import type { AccountQuotaSnapshot, ModelQuotaInfo, QuotaGroup } from '../../types';

/** 与 Go pickLowestQuota 一致：耗尽视为零，最低实际余量优先，平局取更早重置。 */
export function lowestQuota(slots: ModelQuotaInfo[]): ModelQuotaInfo | null {
  return slots.reduce<ModelQuotaInfo | null>((best, slot) => {
    if (!best) return slot;
    const fraction = slot.isExhausted ? 0 : slot.remainingFraction;
    const bestFraction = best.isExhausted ? 0 : best.remainingFraction;
    return fraction < bestFraction || (fraction === bestFraction &&
      (slot.resetTimeEpochSeconds ?? Number.MAX_SAFE_INTEGER) < (best.resetTimeEpochSeconds ?? Number.MAX_SAFE_INTEGER))
      ? slot : best;
  }, null);
}

/** 同族可能有多个分组；卡片与评分必须查看全部真实窗口。 */
export function familyQuotaBuckets(groups: QuotaGroup[], family: string, window: '5h' | 'weekly'): ModelQuotaInfo[] {
  const buckets: ModelQuotaInfo[] = [];
  // 与 Go FamilyFiveHourQuotas 一致，同 ID 保留首项；weekly 不去重。
  const seen = window === '5h' ? new Set<string>() : null;
  for (const group of groups) {
    if ((group.family || '').toLowerCase() !== family) continue;
    for (const bucket of group.buckets || []) {
      if (bucket.disabled || bucket.window !== window || seen?.has(bucket.id)) continue;
      seen?.add(bucket.id);
      buckets.push(bucket);
    }
  }
  return buckets;
}

export function representativeQuotaWindows(groups: QuotaGroup[], family: string) {
  return {
    fiveHour: lowestQuota(familyQuotaBuckets(groups, family, '5h')),
    weekly: lowestQuota(familyQuotaBuckets(groups, family, 'weekly')),
  };
}

/** 卡片与本地到期时钟使用同一精度，保留旧快照 ISO 时间中的毫秒。 */
export function quotaResetSeconds(bucket: ModelQuotaInfo): number {
  return Number.isFinite(bucket.resetTimeEpochSeconds)
    ? bucket.resetTimeEpochSeconds!
    : bucket.resetTimeIso ? Date.parse(bucket.resetTimeIso) / 1000 : NaN;
}

export function didQuotaBoundaryCross(
  snap: AccountQuotaSnapshot | null,
  prevNow: number,
  nextNow: number,
): boolean {
  if (!snap || prevNow === nextNow) return false;
  const low = Math.min(prevNow, nextNow);
  const high = Math.max(prevNow, nextNow);
  const crossed = (bucket: ModelQuotaInfo) => {
    const resetSec = quotaResetSeconds(bucket);
    return Number.isFinite(resetSec) && resetSec > low && resetSec <= high;
  };
  if (snap.groups?.some((group) => group.buckets?.some(crossed))) return true;
  if (snap.models?.some(crossed)) return true;
  return false;
}
