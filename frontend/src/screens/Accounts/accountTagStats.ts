import type { AccountInfo } from '../../types';

/**
 * 汇总全局自定义标签库与账号已绑定标签的有序列表和计数。
 */
export function computeAccountTagStats(
  accounts: readonly AccountInfo[],
  customTags: readonly string[],
): { allAvailableTags: string[]; tagCounts: Record<string, number> } {
  const tagCounts: Record<string, number> = {};
  const tagSet = new Set<string>();
  for (const tag of customTags || []) {
    const trimmed = tag.trim();
    if (trimmed) {
      tagSet.add(trimmed);
      tagCounts[trimmed] = tagCounts[trimmed] || 0;
    }
  }
  for (const acc of accounts) {
    for (const tag of acc.tags || []) {
      const trimmed = tag.trim();
      if (trimmed) {
        tagSet.add(trimmed);
        tagCounts[trimmed] = (tagCounts[trimmed] || 0) + 1;
      }
    }
  }
  return { allAvailableTags: Array.from(tagSet).sort(), tagCounts };
}
