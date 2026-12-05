import type { AccountInfo, AccountQuotaSnapshot } from '../../../types';
import type { TranslationContext } from '../../../i18n';
import { resolveTierGroup, type TierGroup } from '../../../domain/quota/tierResolver';
import type { TierFilterOption } from '../components/TierFilterChips';

const tierGroupLabelKeys: Array<[TierGroup, Parameters<TranslationContext['t']>[0]]> = [
  ['ULTRA', 'accountsTierGroupUltra'],
  ['PRO', 'accountsTierGroupPro'],
  ['FREE', 'accountsTierGroupFree'],
  ['UNAVAILABLE', 'accountsTierGroupUnavailable'],
  ['UNKNOWN', 'accountsTierGroupUnknown'],
];

/** 按账号当前额度快照统计各订阅层级的数量。 */
export function computeTierGroupCounts(
  accounts: readonly AccountInfo[],
  quotas: Record<string, AccountQuotaSnapshot>,
): Record<TierGroup, number> {
  const counts: Record<TierGroup, number> = {
    ULTRA: 0,
    PRO: 0,
    FREE: 0,
    UNAVAILABLE: 0,
    UNKNOWN: 0,
  };
  for (const account of accounts) {
    counts[resolveTierGroup(quotas[account.id], account.status)] += 1;
  }
  return counts;
}

/** 只追加数量大于 0 的层级筛选项，顺序固定为 Ultra、Pro、Free、不可用、未知。 */
export function appendVisibleTierGroups(
  options: TierFilterOption[],
  t: TranslationContext['t'],
  tierCounts: Record<TierGroup, number>,
): void {
  for (const [group, key] of tierGroupLabelKeys) {
    if (tierCounts[group] > 0) {
      options.push({ value: group, label: t(key), count: tierCounts[group] });
    }
  }
}
