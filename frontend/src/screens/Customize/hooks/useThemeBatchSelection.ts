import { useCallback, useEffect, useMemo, useState } from 'react';
import type { CommunityThemeItem, ThemePackSummary } from '../../../types';
import type { ThemeView, themePage } from '../../../domain/theme/gallery';

export function packBatchKey(pack: ThemePackSummary): string {
  return `${pack.source}:${pack.pack_id}`;
}

export function communityBatchKey(item: CommunityThemeItem): string {
  return `community:${item.uid || item.id}`;
}

interface UseThemeBatchSelectionOptions {
  view: ThemeView;
  visiblePacks: ThemePackSummary[];
  visibleCommunity: CommunityThemeItem[];
  installedByPackId: Map<string, ThemePackSummary>;
  communityByInstalled: Map<string, CommunityThemeItem>;
  range: ReturnType<typeof themePage>;
}

/** 勾选跨页保留。快捷选择只操作当前页，执行时重新核对整个筛选集和卸载权限。 */
export function useThemeBatchSelection({
  view, visiblePacks, visibleCommunity, installedByPackId, communityByInstalled, range,
}: UseThemeBatchSelectionOptions) {
  const [batchMode, setBatchMode] = useState(false);
  const [selectedKeys, setSelectedKeys] = useState<Set<string>>(() => new Set());
  const clearSelection = useCallback(() => setSelectedKeys(new Set()), []);
  useEffect(clearSelection, [view, clearSelection]);

  const { start, end } = range;
  const discoverPage = visibleCommunity.slice(start, end);
  const pageKeys = view === 'discover'
    ? discoverPage.map(communityBatchKey)
    : visiblePacks.slice(start, end).filter((p) => p.can_uninstall).map(packBatchKey);
  const installable = discoverPage.filter((item) => !item.installed_in_app || item.has_update).map(communityBatchKey);
  const allSelected = pageKeys.length > 0 && pageKeys.every((key) => selectedKeys.has(key));

  const toggleSelect = useCallback((key: string) => {
    setSelectedKeys((prev) => {
      const next = new Set(prev);
      if (next.has(key)) next.delete(key);
      else next.add(key);
      return next;
    });
  }, []);

  const selectPage = (keys: string[]) => setSelectedKeys((prev) => {
    const next = new Set(prev);
    for (const key of pageKeys) next.delete(key);
    for (const key of keys) next.add(key);
    return next;
  });
  const exitBatchMode = useCallback(() => {
    setBatchMode(false);
    clearSelection();
  }, [clearSelection]);

  const selectedDiscoverTargets = useMemo(() => selectedKeys.size
    ? visibleCommunity.filter((item) => selectedKeys.has(communityBatchKey(item))) : [], [selectedKeys, visibleCommunity]);
  const selectedRemovablePacks = useMemo(() => {
    if (!selectedKeys.size) return [];
    if (view !== 'discover') {
      return visiblePacks.filter((p) => p.can_uninstall && selectedKeys.has(packBatchKey(p)));
    }
    const packs: ThemePackSummary[] = [];
    for (const item of selectedDiscoverTargets) {
      if (!item.installed_in_app || !item.installed_pack_id) continue;
      const pack = installedByPackId.get(item.installed_pack_id.toLowerCase());
      if (pack?.can_uninstall) packs.push(pack);
    }
    return packs;
  }, [installedByPackId, selectedDiscoverTargets, selectedKeys, view, visiblePacks]);
  const selectedUpdatableTargets = useMemo(() => {
    const targets: CommunityThemeItem[] = [];
    if (view !== 'installed') return targets;
    for (const pack of selectedRemovablePacks) {
      const matched = communityByInstalled.get(pack.pack_id.toLowerCase());
      if (matched?.has_update) targets.push(matched);
    }
    return targets;
  }, [communityByInstalled, selectedRemovablePacks, view]);

  return {
    batchMode,
    selectedKeys,
    selectedCount: view === 'discover' ? selectedDiscoverTargets.length : selectedRemovablePacks.length,
    totalSelectable: pageKeys.length,
    installableCount: installable.length,
    allSelected,
    selectedDiscoverTargets,
    selectedRemovablePacks,
    selectedUpdatableTargets,
    toggleSelect,
    toggleSelectAll: () => selectPage(allSelected ? [] : pageKeys),
    selectInstallable: () => selectPage(installable),
    clearSelection,
    enterBatchMode: () => setBatchMode(true),
    exitBatchMode,
  };
}
