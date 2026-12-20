import React, { useEffect, useMemo, useRef, useState } from 'react';
import {
  Compass,
  ExternalLink,
  FolderArchive,
  FolderOpen,
  FolderPlus,
  HardDrive,
  PackageCheck,
  Plus,
  Radio,
  RefreshCw,
  Search,
  Upload,
  X,
} from 'lucide-react';
import type { CommunityThemeItem, ThemePackSummary } from '../../../types';
import { useTranslation } from '../../../i18n';
import { StudioApi } from '../../../ipc/bindings';
import { useIsDarkTheme } from '../../../hooks/useIsDarkTheme';
import { useThemeWorkbenchStore } from '../../../stores/useThemeWorkbenchStore';
import { StudioButton } from '../../../components/ui/StudioButton';
import { StudioIconButton } from '../../../components/ui/StudioIconButton';
import { StudioInlineAlert } from '../../../components/ui/StudioInlineAlert';
import { StudioSegmented, type StudioSegmentedOption } from '../../../components/ui/StudioSegmented';
import { HostThemeCard } from '../components/HostThemeCard';
import type { DiscoverSortMode } from '../components/CreatorLeaderboardBar';
import { DiscoverThemesView } from './CommunityThemesSection';
import type { ThemeWorkbenchController } from '../workbench/hooks/useThemeWorkbench';

type HostThemeViewId = 'installed' | 'discover' | 'local';
type ThemeModeFilter = 'all' | 'light' | 'dark';

function matchesMode(item: { has_light: boolean; has_dark: boolean }, filter: ThemeModeFilter): boolean {
  if (filter === 'light') return item.has_light;
  if (filter === 'dark') return item.has_dark;
  return true;
}

function matchesPackQuery(pack: ThemePackSummary, q: string): boolean {
  if (!q) return true;
  const hay = [pack.display_name, pack.pack_id, pack.uid, pack.slug, pack.description, pack.author_name, ...(pack.tags ?? [])]
    .filter(Boolean)
    .join(' ')
    .toLowerCase();
  return hay.includes(q);
}

function matchesCommunityQuery(item: CommunityThemeItem, q: string): boolean {
  if (!q) return true;
  const hay = [
    item.display_name,
    item.id,
    item.uid,
    item.slug,
    item.description,
    item.author_name,
    item.author_github,
    ...(item.tags ?? []),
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

interface CommandBarProps {
  view: HostThemeViewId;
  installedCount: number;
  discoverCount: number;
  localCount: number;
  query: string;
  modeFilter: ThemeModeFilter;
  loading: boolean;
  appPluginsDir: string;
  repoUrl: string;
  submitUrl: string;
  isDark: boolean;
  controller: ThemeWorkbenchController;
  onViewChange: (next: HostThemeViewId) => void;
  onQueryChange: (next: string) => void;
  onModeFilterChange: (next: ThemeModeFilter) => void;
  onRefresh: () => void;
}

function HostThemesFilterRow({
  view,
  query,
  modeFilter,
  repoUrl,
  submitUrl,
  onQueryChange,
  onModeFilterChange,
  onOpenExternal,
}: {
  view: HostThemeViewId;
  query: string;
  modeFilter: ThemeModeFilter;
  repoUrl: string;
  submitUrl: string;
  onQueryChange: (next: string) => void;
  onModeFilterChange: (next: ThemeModeFilter) => void;
  onOpenExternal: (url: string) => void;
}) {
  const { s } = useTranslation();
  return (
    <div className="flex flex-wrap items-center justify-between gap-2.5 border-t border-[var(--md-sys-color-outline-variant)]/55 pt-2.5">
      <div className="flex min-w-[220px] flex-1 flex-wrap items-center gap-2">
        <label className="flex h-8 min-w-[180px] flex-1 items-center gap-2 rounded-xl border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface-container-low)]/65 px-3 transition-colors duration-150 focus-within:border-[var(--md-sys-color-primary)]">
          <Search size={13} className="shrink-0 text-[var(--studio-text-muted)]" />
          <input
            type="text"
            value={query}
            onChange={(e) => onQueryChange(e.target.value)}
            placeholder={s.hostThemeSearchPlaceholder}
            className="w-full min-w-0 bg-transparent text-[12.5px] text-[var(--studio-text-primary)] outline-none placeholder:text-[var(--studio-text-muted)]/75"
          />
          {query && (
            <button
              type="button"
              onClick={() => onQueryChange('')}
              className="shrink-0 cursor-pointer rounded-md p-0.5 text-[var(--studio-text-muted)] hover:text-[var(--studio-text-primary)]"
              aria-label={s.hostThemeClearFilterBtn}
            >
              <X size={13} />
            </button>
          )}
        </label>

        <StudioSegmented<ThemeModeFilter>
          size="sm"
          value={modeFilter}
          onChange={onModeFilterChange}
          options={[
            { value: 'all', label: s.hostThemeFilterAll },
            { value: 'light', label: s.hostThemeModeLight },
            { value: 'dark', label: s.hostThemeModeDark },
          ]}
        />
      </div>

      {view === 'discover' ? (
        <div className="flex flex-wrap items-center gap-2">
          <button
            type="button"
            onClick={() => onOpenExternal(repoUrl)}
            className="inline-flex cursor-pointer items-center gap-1 text-[12px] font-medium text-[var(--studio-text-accent)] hover:opacity-80"
          >
            <span>{s.hostThemeCommunityRepoLink}</span>
            <ExternalLink size={11} />
          </button>
          <StudioButton size="xs" variant="outlined" icon={<Upload size={12} />} onClick={() => onOpenExternal(submitUrl)}>
            {s.hostThemeCommunitySubmitBtn}
          </StudioButton>
        </div>
      ) : (
        <p className="text-[11.5px] text-[var(--studio-text-muted)]">{s.hostThemeGuideDesc}</p>
      )}
    </div>
  );
}

function HostThemesCommandBar(props: CommandBarProps) {
  const { s } = useTranslation();
  const {
    view, installedCount, discoverCount, localCount, query, modeFilter, loading,
    appPluginsDir, repoUrl, submitUrl, isDark, controller,
    onViewChange, onQueryChange, onModeFilterChange, onRefresh,
  } = props;

  const viewOptions: StudioSegmentedOption<HostThemeViewId>[] = [
    { value: 'installed', label: s.hostThemeTabInstalled, icon: <PackageCheck size={13} />, count: installedCount },
    { value: 'discover', label: s.hostThemeTabDiscover, icon: <Compass size={13} />, count: discoverCount },
  ];
  if (localCount > 0) {
    viewOptions.push({ value: 'local', label: s.hostThemeTabLocal, icon: <HardDrive size={13} />, count: localCount });
  }

  return (
    <div className="space-y-3 rounded-2xl border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] p-3.5 shadow-2xs">
      <div className="flex flex-wrap items-center justify-between gap-2.5">
        <div className="max-w-full overflow-x-auto">
          <StudioSegmented<HostThemeViewId> size="sm" value={view} onChange={onViewChange} options={viewOptions} />
        </div>

        <div className="flex flex-wrap items-center gap-1.5">
          <StudioIconButton size="sm" icon={<Radio size={14} />} tooltip={s.themeWorkbenchWatchDirBtn} loading={controller.busyKey === 'watch-dir'} onClick={() => void controller.openWatchDirectory()} />
          <StudioIconButton
            size="sm"
            icon={<FolderPlus size={14} />}
            tooltip={s.hostThemeImportFolder}
            loading={controller.busyKey === 'import-folder'}
            onClick={() => void controller.importHostTheme(() => StudioApi.pickThemeDirectory(s.hostThemeImportFolder), 'import-folder')}
          />
          {appPluginsDir && (
            <StudioIconButton size="sm" icon={<FolderOpen size={14} />} tooltip={s.hostThemeOpenPluginsDir} onClick={() => controller.revealDirectory(appPluginsDir)} />
          )}
          <StudioIconButton size="sm" icon={<RefreshCw size={14} className={loading ? 'animate-spin' : ''} />} tooltip={s.commonRefresh} onClick={onRefresh} />
          <StudioButton
            size="sm"
            variant="outlined"
            icon={<FolderArchive size={14} />}
            loading={controller.busyKey === 'import-archive'}
            onClick={() => void controller.importHostTheme(() => StudioApi.pickThemeArchiveFile(s.hostThemeImportArchive), 'import-archive')}
          >
            {s.hostThemeImportArchive}
          </StudioButton>
          <StudioButton size="sm" variant="primary" icon={<Plus size={14} />} onClick={() => controller.openBlankTheme(isDark ? 'dark' : 'light')}>
            {s.hostThemeCreateBtn}
          </StudioButton>
        </div>
      </div>

      <HostThemesFilterRow
        view={view}
        query={query}
        modeFilter={modeFilter}
        repoUrl={repoUrl}
        submitUrl={submitUrl}
        onQueryChange={onQueryChange}
        onModeFilterChange={onModeFilterChange}
        onOpenExternal={controller.openExternalUrl}
      />
    </div>
  );
}

function PackGridView({
  packs,
  communityByUid,
  totalCount,
  isInstalledTab,
  hasFilter,
  isDark,
  controller,
  onGoDiscover,
  onResetFilters,
}: {
  packs: ThemePackSummary[];
  communityByUid: Map<string, CommunityThemeItem>;
  totalCount: number;
  isInstalledTab: boolean;
  hasFilter: boolean;
  isDark: boolean;
  controller: ThemeWorkbenchController;
  onGoDiscover: () => void;
  onResetFilters: () => void;
}) {
  const { s } = useTranslation();

  if (packs.length > 0) {
    return (
      <div className="grid grid-cols-1 gap-4 @2xl:grid-cols-2 @5xl:grid-cols-3">
        {packs.map((pack) => {
          const matchedCommunity =
            (pack.uid && communityByUid.get(pack.uid.toLowerCase())) ||
            communityByUid.get(pack.pack_id.toLowerCase());
          return (
            <HostThemeCard
              key={`${pack.source}:${pack.uid || pack.pack_id}`}
              pack={pack}
              communityUpdate={matchedCommunity}
              busyKey={controller.busyKey}
              onPreview={(p) => void controller.openPackInWorkbench(p)}
              onInstallToHost={(p) => void controller.installPackToHost(p)}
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
    },
    resetFilters: () => {
      setQuery('');
      setModeFilter('all');
      setSelectedAuthorId(null);
    },
  };
}

/**
 * Antigravity 宿主主题管理画廊：采用双视角（已安装 / 主题广场）与顶部紧凑命令栏，
 * 避免长页面竖向堆叠导致社区广场与高频动作被顶到折叠区以下。
 */
export const HostThemesSection: React.FC<{ controller: ThemeWorkbenchController }> = ({ controller }) => {
  const { t } = useTranslation();
  const isDark = useIsDarkTheme();
  const st = useHostThemesState();
  const repoUrl = st.communityCatalog?.repository || 'https://github.com/yuzhiqiang1993/antigravity-themes';
  const submitUrl =
    st.communityCatalog?.submit_url ||
    'https://github.com/yuzhiqiang1993/antigravity-themes/issues/new?template=submit-theme.yml';

  const communityByUid = useMemo(() => {
    const map = new Map<string, CommunityThemeItem>();
    for (const item of st.communityThemes) {
      if (item.uid) map.set(item.uid.toLowerCase(), item);
      map.set(item.id.toLowerCase(), item);
      if (item.legacy_id) map.set(item.legacy_id.toLowerCase(), item);
    }
    return map;
  }, [st.communityThemes]);

  const handleRefreshAll = () => {
    void st.fetchCatalog();
    void st.fetchCommunityCatalog(true);
  };

  return (
    <div className="flex w-full flex-col gap-4">
      <HostThemesCommandBar
        view={st.view}
        installedCount={st.installedPlugins.length}
        discoverCount={st.builtinPresets.length + st.communityThemes.length}
        localCount={st.legacyLocalPacks.length}
        query={st.query}
        modeFilter={st.modeFilter}
        loading={st.catalogLoading || st.communityLoading}
        appPluginsDir={st.catalog?.app_plugins_dir ?? ''}
        repoUrl={repoUrl}
        submitUrl={submitUrl}
        isDark={isDark}
        controller={controller}
        onViewChange={st.setView}
        onQueryChange={st.setQuery}
        onModeFilterChange={st.setModeFilter}
        onRefresh={handleRefreshAll}
      />

      {(st.catalog?.warnings?.length ?? 0) > 0 && (
        <StudioInlineAlert
          variant="warning"
          title={t('hostThemeWarningsTitle', { count: String(st.catalog?.warnings?.length ?? 0) })}
        >
          <ul className="list-disc space-y-0.5 pl-4 text-[12px]">
            {(st.catalog?.warnings ?? []).slice(0, 4).map((w, idx) => (
              <li key={idx}>{w}</li>
            ))}
          </ul>
        </StudioInlineAlert>
      )}

      {st.view === 'discover' ? (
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
          controller={controller}
          onSelectAuthor={st.setSelectedAuthorId}
          onSortModeChange={st.setSortMode}
          onRetry={() => void st.fetchCommunityCatalog(true)}
          onResetFilters={st.resetFilters}
        />
      ) : (
        <PackGridView
          packs={st.view === 'local' ? st.visibleLocal : st.visibleInstalled}
          communityByUid={communityByUid}
          totalCount={st.view === 'local' ? st.legacyLocalPacks.length : st.installedPlugins.length}
          isInstalledTab={st.view === 'installed'}
          hasFilter={st.hasFilter}
          isDark={isDark}
          controller={controller}
          onGoDiscover={() => st.setView('discover')}
          onResetFilters={st.resetFilters}
        />
      )}
    </div>
  );
};
