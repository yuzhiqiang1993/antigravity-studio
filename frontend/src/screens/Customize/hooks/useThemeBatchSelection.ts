import { useCallback, useEffect, useMemo, useState } from 'react';
import type { CommunityThemeItem, ThemePackSummary } from '../../../types';
import type { BatchInstallTarget } from '../workbench/hooks/useThemeBatchActions';

export type BatchViewMode = 'installed' | 'discover' | 'local';

export function packBatchKey(pack: ThemePackSummary): string {
  return `${pack.source}:${pack.pack_id}`;
}

export function communityBatchKey(item: CommunityThemeItem): string {
  return `community:${item.uid || item.id}`;
}

export interface UseThemeBatchSelectionOptions {
  view: BatchViewMode;
  visibleInstalled: ThemePackSummary[];
  visibleLocal: ThemePackSummary[];
  visibleBuiltin: ThemePackSummary[];
  visibleCommunity: CommunityThemeItem[];
  selectedAuthorId: string | null;
  communityByUid: Map<string, CommunityThemeItem>;
}

function collectSelectableKeys(
  view: BatchViewMode,
  discoverBuiltin: ThemePackSummary[],
  visibleCommunity: CommunityThemeItem[],
  visibleInstalled: ThemePackSummary[],
  visibleLocal: ThemePackSummary[],
): string[] {
  if (view === 'discover') {
    return [...discoverBuiltin.map(packBatchKey), ...visibleCommunity.map(communityBatchKey)];
  }
  const list = view === 'local' ? visibleLocal : visibleInstalled;
  return list.filter((p) => p.can_uninstall).map(packBatchKey);
}

function collectInstallableDiscoverKeys(
  view: BatchViewMode,
  discoverBuiltin: ThemePackSummary[],
  visibleCommunity: CommunityThemeItem[],
): string[] {
  if (view !== 'discover') return [];
  const keys: string[] = [];
  for (const p of discoverBuiltin) {
    if (!p.installed_in_app || p.has_update) keys.push(packBatchKey(p));
  }
  for (const item of visibleCommunity) {
    if (!item.installed_in_app || item.has_update) keys.push(communityBatchKey(item));
  }
  return keys;
}

function resolveDiscoverTargets(
  view: BatchViewMode,
  selected: Set<string>,
  discoverBuiltin: ThemePackSummary[],
  visibleCommunity: CommunityThemeItem[],
): BatchInstallTarget[] {
  if (view !== 'discover') return [];
  const out: BatchInstallTarget[] = [];
  for (const pack of discoverBuiltin) {
    if (selected.has(packBatchKey(pack))) out.push({ kind: 'preset', pack });
  }
  for (const item of visibleCommunity) {
    if (selected.has(communityBatchKey(item))) out.push({ kind: 'community', item });
  }
  return out;
}

function resolveUpdatableTargets(
  view: BatchViewMode,
  selected: Set<string>,
  visibleInstalled: ThemePackSummary[],
  communityByUid: Map<string, CommunityThemeItem>,
): BatchInstallTarget[] {
  if (view !== 'installed') return [];
  const out: BatchInstallTarget[] = [];
  for (const pack of visibleInstalled) {
    if (!selected.has(packBatchKey(pack))) continue;
    const matched =
      (pack.uid && communityByUid.get(pack.uid.toLowerCase())) ||
      communityByUid.get(pack.pack_id.toLowerCase());
    if (matched?.has_update) out.push({ kind: 'community', item: matched });
  }
  return out;
}

/**
 * 宿主主题批量多选状态管理：按当前视图维护勾选集，切换视角自动清空，并提供批量安装/更新/卸载目标解析。
 */
export function useThemeBatchSelection(opts: UseThemeBatchSelectionOptions) {
  const { view, visibleInstalled, visibleLocal, visibleBuiltin, visibleCommunity, selectedAuthorId, communityByUid } = opts;
  const [batchMode, setBatchMode] = useState(false);
  const [selectedKeys, setSelectedKeys] = useState<Set<string>>(() => new Set());

  useEffect(() => {
    setSelectedKeys(new Set());
  }, [view]);

  const discoverBuiltin = useMemo(() => (selectedAuthorId ? [] : visibleBuiltin), [selectedAuthorId, visibleBuiltin]);

  const selectableKeys = useMemo(
    () => collectSelectableKeys(view, discoverBuiltin, visibleCommunity, visibleInstalled, visibleLocal),
    [discoverBuiltin, view, visibleCommunity, visibleInstalled, visibleLocal],
  );

  const installableDiscoverKeys = useMemo(
    () => collectInstallableDiscoverKeys(view, discoverBuiltin, visibleCommunity),
    [discoverBuiltin, view, visibleCommunity],
  );

  const activeSelectedKeys = useMemo(() => {
    const allowed = new Set(selectableKeys);
    return new Set([...selectedKeys].filter((k) => allowed.has(k)));
  }, [selectableKeys, selectedKeys]);

  const toggleSelect = useCallback((key: string) => {
    setSelectedKeys((prev) => {
      const next = new Set(prev);
      if (next.has(key)) next.delete(key);
      else next.add(key);
      return next;
    });
  }, []);

  const toggleSelectAll = useCallback(() => {
    setSelectedKeys((prev) => {
      const allowed = new Set(selectableKeys);
      const curCount = [...prev].filter((k) => allowed.has(k)).length;
      return curCount === selectableKeys.length && selectableKeys.length > 0 ? new Set() : new Set(selectableKeys);
    });
  }, [selectableKeys]);

  const selectInstallable = useCallback(() => setSelectedKeys(new Set(installableDiscoverKeys)), [installableDiscoverKeys]);
  const clearSelection = useCallback(() => setSelectedKeys(new Set()), []);
  const toggleBatchMode = useCallback(() => {
    setBatchMode((prev) => {
      if (prev) setSelectedKeys(new Set());
      return !prev;
    });
  }, []);
  const exitBatchMode = useCallback(() => {
    setBatchMode(false);
    setSelectedKeys(new Set());
  }, []);

  const selectedDiscoverTargets = useMemo(
    () => resolveDiscoverTargets(view, activeSelectedKeys, discoverBuiltin, visibleCommunity),
    [activeSelectedKeys, discoverBuiltin, view, visibleCommunity],
  );
  const selectedRemovablePacks = useMemo(() => {
    if (view === 'discover') return [];
    const list = view === 'local' ? visibleLocal : visibleInstalled;
    return list.filter((p) => p.can_uninstall && activeSelectedKeys.has(packBatchKey(p)));
  }, [activeSelectedKeys, view, visibleInstalled, visibleLocal]);
  const selectedUpdatableTargets = useMemo(
    () => resolveUpdatableTargets(view, activeSelectedKeys, visibleInstalled, communityByUid),
    [activeSelectedKeys, communityByUid, view, visibleInstalled],
  );

  return {
    batchMode,
    selectedKeys: activeSelectedKeys,
    totalSelectable: selectableKeys.length,
    installableCount: installableDiscoverKeys.length,
    allSelected: selectableKeys.length > 0 && activeSelectedKeys.size === selectableKeys.length,
    selectedDiscoverTargets,
    selectedRemovablePacks,
    selectedUpdatableTargets,
    toggleSelect,
    toggleSelectAll,
    selectInstallable,
    clearSelection,
    toggleBatchMode,
    exitBatchMode,
  };
}
