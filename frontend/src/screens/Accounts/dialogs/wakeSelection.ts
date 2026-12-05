import type { AccountInfo, AccountQuotaSnapshot } from '../../../types';
import { useTranslation } from '../../../i18n';
import type { TierFilterOption, TierFilterValue } from '../components/TierFilterChips';
import { resolveTierGroup, type TierGroup } from '../../../domain/quota/tierResolver';
import { appendVisibleTierGroups, computeTierGroupCounts } from '../lib/tierFilterGroups';

export type WakeTranslator = ReturnType<typeof useTranslation>['t'];

/** 统计各账号层级下的账号数量。 */
export function computeWakeTierCounts(
  accounts: AccountInfo[],
  quotas: Record<string, AccountQuotaSnapshot>,
): Record<TierGroup, number> {
  return computeTierGroupCounts(accounts, quotas);
}

/** 构造唤醒选择步的层级筛选选项。 */
export function buildWakeTierFilterOptions(
  t: WakeTranslator,
  totalCount: number,
  tierCounts: Record<TierGroup, number>,
): TierFilterOption[] {
  const options: TierFilterOption[] = [
    { value: 'ALL', label: t('accountsTierFilterAll'), count: totalCount },
  ];
  appendVisibleTierGroups(options, t, tierCounts);
  return options;
}

/** 收集可用标签及其账号计数。 */
export function collectWakeTagStats(accounts: AccountInfo[]): {
  allAvailableTags: string[];
  tagCounts: Record<string, number>;
} {
  const counts: Record<string, number> = {};
  const set = new Set<string>();
  accounts.forEach((acc) => {
    (acc.tags || []).forEach((tag) => {
      const trimmed = tag.trim();
      if (trimmed) {
        set.add(trimmed);
        counts[trimmed] = (counts[trimmed] || 0) + 1;
      }
    });
  });
  return { allAvailableTags: Array.from(set).sort(), tagCounts: counts };
}

/** 按层级、标签与关键字筛选可唤醒账号。 */
export function filterWakeAccounts(
  accounts: AccountInfo[],
  quotas: Record<string, AccountQuotaSnapshot>,
  tierFilter: TierFilterValue,
  selectedTagFilter: string | null,
  searchQuery: string,
): AccountInfo[] {
  const query = searchQuery.trim().toLowerCase();
  return accounts.filter((acc) => {
    const matchTier =
      tierFilter === 'ALL' || resolveTierGroup(quotas[acc.id], acc.status) === tierFilter;
    const matchTag =
      selectedTagFilter == null || (acc.tags || []).includes(selectedTagFilter);
    if (query === '') return matchTier && matchTag;
    const email = (acc.profile?.email || '').toLowerCase();
    const name = (acc.profile?.name || '').toLowerCase();
    const note = (acc.custom_note || '').toLowerCase();
    const tags = (acc.tags || []).join(' ').toLowerCase();
    const matchSearch =
      email.includes(query) || name.includes(query) || note.includes(query) || tags.includes(query);
    return matchTier && matchTag && matchSearch;
  });
}
