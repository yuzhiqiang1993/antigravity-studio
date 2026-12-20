import React, { useEffect, useMemo, useRef, useState } from 'react';
import { Compass, Plus } from 'lucide-react';
import type { CommunityThemeItem, ThemePackSummary } from '../../../types';
import { useTranslation } from '../../../i18n';
import { useIsDarkTheme } from '../../../hooks/useIsDarkTheme';
import { notify } from '../../../stores/useNotificationStore';
import { useThemeWorkbenchStore } from '../../../stores/useThemeWorkbenchStore';
import { StudioButton } from '../../../components/ui/StudioButton';
import { StudioInlineAlert } from '../../../components/ui/StudioInlineAlert';
import { collectThemeSearchTexts, resolveLocalizedThemeText } from '../../../domain/theme/locale';
import { HostThemeCard } from '../components/HostThemeCard';
import {
  HostThemesCommandBar,
  type HostThemeViewId,
  type ThemeModeFilter,
} from '../components/HostThemesCommandBar';
import { ThemeBatchActionBar } from '../components/ThemeBatchActionBar';
import type { DiscoverSortMode } from '../components/CreatorLeaderboardBar';
import { packBatchKey, useThemeBatchSelection } from '../hooks/useThemeBatchSelection';
import { DiscoverThemesView } from './CommunityThemesSection';
import type { BatchInstallTarget } from '../workbench/hooks/useThemeBatchActions';
import type { ThemeWorkbenchController } from '../workbench/hooks/useThemeWorkbench';

function matchesMode(item: { has_light: boolean; has_dark: boolean }, filter: ThemeModeFilter): boolean {
  if (filter === 'light') return item.has_light;
  if (filter === 'dark') return item.has_dark;
  return true;
}

function matchesPackQuery(pack: ThemePackSummary, q: string): boolean {
  if (!q) return true;
  const hay = [
    ...collectThemeSearchTexts(pack),
    pack.pack_id,
    pack.uid,
    pack.slug,
    pack.author_name,
  ]
    .filter(Boolean)
    .join(' ')
    .toLowerCase();
  return hay.includes(q);
}

function matchesCommunityQuery(item: CommunityThemeItem, q: string): boolean {
  if (!q) return true;
  const hay = [
    ...collectThemeSearchTexts(item),
    item.id,
    item.uid,
    item.slug,
    item.author_name,
    item.author_github,
  ]
    .filter(Boolean)
    .join(' ')
    .toLowerCase();
  return hay.includes(q);
}

function matchesSelectedAuthor(item: CommunityThemeItem, authorId: string | null): boolean {
  if (!authorId) return true;
  const key = (item.author_key || item.author_github || item.author_name || 'community').toLowerCase();
  return key === authorId;
}

function PackGridView({
  packs,
  communityByUid,
  totalCount,
  isInstalledTab,
  hasFilter,
  isDark,
  batchMode,
  selectedKeys,
  controller,
  onToggleSelect,
  onGoDiscover,
  onResetFilters,
}: {
  packs: ThemePackSummary[];
  communityByUid: Map<string, CommunityThemeItem>;
  totalCount: number;
  isInstalledTab: boolean;
  hasFilter: boolean;
  isDark: boolean;
  batchMode: boolean;
  selectedKeys: Set<string>;
  controller: ThemeWorkbenchController;
  onToggleSelect: (key: string) => void;
  onGoDiscover: () => void;
  onResetFilters: () => void;
}) {
  const { s, language } = useTranslation();

  if (packs.length > 0) {
    return (
      <div className="grid grid-cols-[repeat(auto-fill,minmax(min(100%,308px),1fr))] gap-4">
        {packs.map((pack) => {
          const matchedCommunity = communityByUid.get(pack.pack_id.toLowerCase());
          const selKey = packBatchKey(pack);
          const { displayName } = resolveLocalizedThemeText(pack, language, pack.pack_id);
          return (
            <HostThemeCard
              key={`${pack.source}:${pack.uid || pack.pack_id}`}
              pack={pack}
              communityUpdate={matchedCommunity}
              busyKey={controller.busyKey}
              selectionMode={batchMode}
              selected={selectedKeys.has(selKey)}
              selectionDisabled={!pack.can_uninstall}
              onToggleSelect={() => onToggleSelect(selKey)}
              onPreview={(p) => void controller.openPackInWorkbench(p)}
              onInstallToHost={(p) => void controller.installPackToHost(p)}
              onActivateHostTheme={(p, mode) =>
                void controller.activateHostTheme(p.source, p.pack_id, displayName, mode)
              }
              onUpdateFromCommunity={(item) => void controller.installCommunityTheme(item)}
              onExportArchive={(p) => void controller.exportPackArchive(p)}
              onRevealDir={controller.revealDirectory}
              onUninstall={controller.uninstallHostTheme}
              onOpenExternal={controller.openExternalUrl}
            />
          );
        })}
      </div>
    );
  }

  if (totalCount === 0 && isInstalledTab) {
    return (
      <div className="flex flex-col items-center justify-center gap-3 rounded-2xl border border-dashed border-[var(--md-sys-color-outline-variant)] px-6 py-12 text-center">
        <p className="text-[13px] text-[var(--studio-text-muted)]">{s.hostThemeInstalledEmpty}</p>
        <div className="flex flex-wrap items-center gap-2">
          <StudioButton size="sm" variant="primary" icon={<Compass size={14} />} onClick={onGoDiscover}>
            {s.hostThemeGoDiscoverBtn}
          </StudioButton>
          <StudioButton size="sm" variant="outlined" icon={<Plus size={14} />} onClick={() => controller.openBlankTheme(isDark ? 'dark' : 'light')}>
            {s.hostThemeCreateBtn}
          </StudioButton>
        </div>
      </div>
    );
  }

  return (
    <div className="flex flex-col items-center justify-center gap-3 rounded-2xl border border-dashed border-[var(--md-sys-color-outline-variant)] px-6 py-12 text-center">
      <p className="text-[13px] text-[var(--studio-text-muted)]">{s.hostThemeFilterEmpty}</p>
      {hasFilter && (
        <StudioButton size="xs" variant="outlined" onClick={onResetFilters}>
          {s.hostThemeClearFilterBtn}
        </StudioButton>
      )}
    </div>
  );
}

function useHostThemesState() {
  const catalog = useThemeWorkbenchStore((st) => st.catalog);
  const catalogLoading = useThemeWorkbenchStore((st) => st.catalogLoading);
  const communityCatalog = useThemeWorkbenchStore((st) => st.communityCatalog);
  const communityLoading = useThemeWorkbenchStore((st) => st.communityLoading);
  const fetchCatalog = useThemeWorkbenchStore((st) => st.fetchCatalog);
  const fetchCommunityCatalog = useThemeWorkbenchStore((st) => st.fetchCommunityCatalog);

  const [view, setView] = useState<HostThemeViewId>('installed');
  const [query, setQuery] = useState('');
  const [modeFilter, setModeFilter] = useState<ThemeModeFilter>('all');
  const [selectedAuthorId, setSelectedAuthorId] = useState<string | null>(null);
  const [sortMode, setSortMode] = useState<DiscoverSortMode>('featured');
  const userTouchedViewRef = useRef(false);

  useEffect(() => {
    if (communityCatalog === null && !communityLoading) void fetchCommunityCatalog(false);
  }, [communityCatalog, communityLoading, fetchCommunityCatalog]);

  const packs = catalog?.packs ?? [];
  const installedPlugins = useMemo(() => packs.filter((p) => p.source === 'antigravity_plugin'), [packs]);
  const builtinPresets = useMemo(() => packs.filter((p) => p.source === 'preset'), [packs]);
  const legacyLocalPacks = useMemo(() => packs.filter((p) => p.source === 'pack'), [packs]);
  const communityThemes = communityCatalog?.themes ?? [];
  const contributors = communityCatalog?.contributors ?? [];

  useEffect(() => {
    if (catalog && !userTouchedViewRef.current && installedPlugins.length === 0) setView('discover');
  }, [catalog, installedPlugins.length]);

  useEffect(() => {
    if (view === 'local' && legacyLocalPacks.length === 0) setView('installed');
  }, [view, legacyLocalPacks.length]);

  const trimmedQuery = query.trim().toLowerCase();
  const visibleInstalled = useMemo(
    () => installedPlugins.filter((p) => matchesMode(p, modeFilter) && matchesPackQuery(p, trimmedQuery)),
    [installedPlugins, modeFilter, trimmedQuery],
  );
  const visibleBuiltin = useMemo(
    () => builtinPresets.filter((p) => matchesMode(p, modeFilter) && matchesPackQuery(p, trimmedQuery)),
    [builtinPresets, modeFilter, trimmedQuery],
  );
  const visibleCommunity = useMemo(
    () =>
      communityThemes.filter(
        (item) =>
          matchesMode(item, modeFilter) &&
          matchesCommunityQuery(item, trimmedQuery) &&
          matchesSelectedAuthor(item, selectedAuthorId),
      ),
    [communityThemes, modeFilter, selectedAuthorId, trimmedQuery],
  );
  const visibleLocal = useMemo(
    () => legacyLocalPacks.filter((p) => matchesMode(p, modeFilter) && matchesPackQuery(p, trimmedQuery)),
    [legacyLocalPacks, modeFilter, trimmedQuery],
  );

  return {
    catalog,
    catalogLoading,
    communityCatalog,
    communityLoading,
    fetchCatalog,
    fetchCommunityCatalog,
    view,
    query,
    modeFilter,
    selectedAuthorId,
    sortMode,
    hasFilter: trimmedQuery !== '' || modeFilter !== 'all' || selectedAuthorId !== null,
    installedPlugins,
    builtinPresets,
    legacyLocalPacks,
    communityThemes,
    contributors,
    visibleInstalled,
    visibleBuiltin,
    visibleCommunity,
    visibleLocal,
    setQuery,
    setModeFilter,
    setSelectedAuthorId,
    setSortMode,
    setView: (next: HostThemeViewId) => {
      userTouchedViewRef.current = true;
      setView(next);
      if (next === 'discover' && !communityLoading && (communityCatalog === null || Boolean(communityCatalog.error))) {
        void fetchCommunityCatalog(Boolean(communityCatalog?.error));
      }
    },
    resetFilters: () => {
      setQuery('');
      setModeFilter('all');
      setSelectedAuthorId(null);
    },
  };
}

function buildCommunityByInstalledPack(items: CommunityThemeItem[]): Map<string, CommunityThemeItem> {
  const map = new Map<string, CommunityThemeItem>();
  for (const item of items) {
    if (item.installed_in_app && item.installed_pack_id) {
      map.set(item.installed_pack_id.toLowerCase(), item);
    }
  }
  return map;
}

function collectAllUpdatableTargets(
  builtinPresets: ThemePackSummary[],
  communityThemes: CommunityThemeItem[],
): BatchInstallTarget[] {
  const targets: BatchInstallTarget[] = [];
  for (const pack of builtinPresets) {
    if (pack.installed_in_app && pack.has_update) {
      targets.push({ kind: 'preset', pack });
    }
  }
  for (const item of communityThemes) {
    if (item.has_update) {
      targets.push({ kind: 'community', item });
    }
  }
  return targets;
}

function HostThemesWarnings({ warnings }: { warnings?: string[] }) {
  const { t } = useTranslation();
  if (!warnings || warnings.length === 0) return null;
  return (
    <StudioInlineAlert variant="warning" title={t('hostThemeWarningsTitle', { count: String(warnings.length) })}>
      <ul className="list-disc space-y-0.5 pl-4 text-[12px]">
        {warnings.slice(0, 4).map((w, idx) => (
          <li key={idx}>{w}</li>
        ))}
      </ul>
    </StudioInlineAlert>
  );
}

type HostThemesState = ReturnType<typeof useHostThemesState>;

function HostThemesGalleryBody({
  st,
  communityByUid,
  submitUrl,
  isDark,
  batchMode,
  selectedKeys,
  controller,
  onToggleSelect,
  onRetryCommunity,
}: {
  st: HostThemesState;
  communityByUid: Map<string, CommunityThemeItem>;
  submitUrl: string;
  isDark: boolean;
  batchMode: boolean;
  selectedKeys: Set<string>;
  controller: ThemeWorkbenchController;
  onToggleSelect: (key: string) => void;
  onRetryCommunity: () => void;
}) {
  if (st.view === 'discover') {
    return (
      <DiscoverThemesView
        builtinPacks={st.visibleBuiltin}
        communityThemes={st.visibleCommunity}
        liveDownloads={st.communityCatalog?.live_downloads ?? {}}
        contributors={st.contributors}
        selectedAuthorId={st.selectedAuthorId}
        sortMode={st.sortMode}
        submitUrl={submitUrl}
        hasAnyCommunity={st.communityThemes.length > 0}
        loading={st.communityLoading}
        errorMsg={st.communityCatalog?.error || ''}
        hasFilter={st.hasFilter}
        batchMode={batchMode}
        selectedKeys={selectedKeys}
        controller={controller}
        onToggleSelect={onToggleSelect}
        onSelectAuthor={st.setSelectedAuthorId}
        onSortModeChange={st.setSortMode}
        onRetry={onRetryCommunity}
        onResetFilters={st.resetFilters}
      />
    );
  }
  return (
    <PackGridView
      packs={st.view === 'local' ? st.visibleLocal : st.visibleInstalled}
      communityByUid={communityByUid}
      totalCount={st.view === 'local' ? st.legacyLocalPacks.length : st.installedPlugins.length}
      isInstalledTab={st.view === 'installed'}
      hasFilter={st.hasFilter}
      isDark={isDark}
      batchMode={batchMode}
      selectedKeys={selectedKeys}
      controller={controller}
      onToggleSelect={onToggleSelect}
      onGoDiscover={() => st.setView('discover')}
      onResetFilters={st.resetFilters}
    />
  );
}

function useRefreshThemesWithFeedback(st: HostThemesState, controller: ThemeWorkbenchController) {
  const { s, t } = useTranslation();

  return async () => {
    if (st.communityLoading || st.catalogLoading) {
      notify.info(s.hostThemeRefreshingNotice, 15000);
      return;
    }
    notify.info(s.hostThemeRefreshingNotice, 15000);
    const [localSnap, communitySnap] = await Promise.all([
      st.fetchCatalog({ syncCommunity: false }),
      st.fetchCommunityCatalog(true),
    ]);
    if (!communitySnap) {
      notify.error(t('hostThemeRefreshFailed', { error: s.hostThemeCommunityLoadFailed }));
      return;
    }
    if (communitySnap.error) {
      if (communitySnap.themes.length > 0) {
        notify.warning(s.hostThemeRefreshFallbackNotice);
      } else {
        notify.error(t('hostThemeRefreshFailed', { error: communitySnap.error }));
      }
      return;
    }
    const presets = (localSnap?.packs ?? st.catalog?.packs ?? []).filter((p) => p.source === 'preset');
    const totalDiscover = presets.length + communitySnap.themes.length;
    const updatableTargets = collectAllUpdatableTargets(presets, communitySnap.themes);
    if (updatableTargets.length > 0) {
      notify.success(
        t('hostThemeRefreshSuccessWithUpdates', {
          count: String(totalDiscover),
          updates: String(updatableTargets.length),
        }),
        6500,
        {
          label: s.hostThemeUpdateAllAction,
          onClick: () => void controller.batchUpdateThemes(updatableTargets),
        },
      );
      return;
    }
    notify.success(t('hostThemeRefreshSuccess', { count: String(totalDiscover) }));
  };
}

/**
 * Antigravity 宿主主题管理画廊：双视角（已安装 / 主题广场）+ 一键更新 + 批量多选安装/更新/卸载。
 */
export const HostThemesSection: React.FC<{ controller: ThemeWorkbenchController }> = ({ controller }) => {
  const isDark = useIsDarkTheme();
  const st = useHostThemesState();
  const handleRefreshAll = useRefreshThemesWithFeedback(st, controller);
  const repoUrl = st.communityCatalog?.repository || 'https://github.com/yuzhiqiang1993/antigravity-themes';
  const submitUrl =
    st.communityCatalog?.submit_url ||
    'https://github.com/yuzhiqiang1993/antigravity-themes/issues/new?template=submit-theme.yml';

  const communityByInstalled = useMemo(
    () => buildCommunityByInstalledPack(st.communityThemes),
    [st.communityThemes],
  );
  const allUpdatableTargets = useMemo(
    () => collectAllUpdatableTargets(st.builtinPresets, st.communityThemes),
    [st.builtinPresets, st.communityThemes],
  );
  const batch = useThemeBatchSelection({
    view: st.view,
    visibleInstalled: st.visibleInstalled,
    visibleLocal: st.visibleLocal,
    visibleBuiltin: st.visibleBuiltin,
    visibleCommunity: st.visibleCommunity,
    selectedAuthorId: st.selectedAuthorId,
    communityByUid: communityByInstalled,
  });

  return (
    <div className="flex w-full flex-col gap-3">
      {batch.batchMode ? (
        <ThemeBatchActionBar
          mode={st.view}
          totalSelectable={batch.totalSelectable}
          selectedCount={batch.selectedKeys.size}
          allSelected={batch.allSelected}
          installableCount={batch.installableCount}
          updatableSelectedCount={batch.selectedUpdatableTargets.length}
          progress={controller.batchProgress}
          busy={Boolean(controller.busyKey)}
          onToggleSelectAll={batch.toggleSelectAll}
          onSelectInstallable={batch.selectInstallable}
          onClearSelection={batch.clearSelection}
          onExitBatch={batch.exitBatchMode}
          onBatchInstall={() => void controller.batchInstallThemes(batch.selectedDiscoverTargets, batch.exitBatchMode)}
          onBatchUpdate={() => void controller.batchUpdateThemes(batch.selectedUpdatableTargets, batch.clearSelection)}
          onBatchUninstall={() => controller.batchUninstallPacks(batch.selectedRemovablePacks, batch.exitBatchMode)}
        />
      ) : (
        <HostThemesCommandBar
          view={st.view}
          installedCount={st.installedPlugins.length}
          discoverCount={st.builtinPresets.length + st.communityThemes.length}
          localCount={st.legacyLocalPacks.length}
          query={st.query}
          modeFilter={st.modeFilter}
          loading={st.catalogLoading || st.communityLoading}
          updatableCount={allUpdatableTargets.length}
          appPluginsDir={st.catalog?.app_plugins_dir ?? ''}
          repoUrl={repoUrl}
          submitUrl={submitUrl}
          isDark={isDark}
          controller={controller}
          onViewChange={st.setView}
          onQueryChange={st.setQuery}
          onModeFilterChange={st.setModeFilter}
          onToggleBatchMode={batch.toggleBatchMode}
          onUpdateAll={() => void controller.batchUpdateThemes(allUpdatableTargets)}
          onRefresh={() => void handleRefreshAll()}
        />
      )}

      <HostThemesWarnings warnings={st.catalog?.warnings} />

      <HostThemesGalleryBody
        st={st}
        communityByUid={communityByInstalled}
        submitUrl={submitUrl}
        isDark={isDark}
        batchMode={batch.batchMode}
        selectedKeys={batch.selectedKeys}
        controller={controller}
        onToggleSelect={batch.toggleSelect}
        onRetryCommunity={() => void handleRefreshAll()}
      />
    </div>
  );
};
