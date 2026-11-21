import type { ModelQuotaInfo, QuotaGroup } from '../../types';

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
  const buckets = groups
    .filter((group) => (group.family || '').toLowerCase() === family)
    .flatMap((group) => group.buckets || [])
    .filter((bucket) => !bucket.disabled && bucket.window === window);
  if (window !== '5h') return buckets;
  // 与 Go FamilyFiveHourQuotas 一致，同 ID 保留首项；weekly 不去重。
  const seen = new Set<string>();
  return buckets.filter((bucket) => {
    if (seen.has(bucket.id)) return false;
    seen.add(bucket.id);
    return true;
  });
}
