import React, { useEffect, useMemo, useRef, useState } from 'react';
import { Compass, Plus } from 'lucide-react';
import type { CommunityThemeItem, ThemePackSummary } from '../../../types';
import { useTranslation } from '../../../i18n';
import { useIsDarkTheme } from '../../../hooks/useIsDarkTheme';
import { useReducedMotion } from '../../../hooks/useReducedMotion';
import { notify } from '../../../stores/useNotificationStore';
import { useThemeWorkbenchStore } from '../../../stores/useThemeWorkbenchStore';
import { useTabContentTransition } from '../../../components/motion/motionPrimitives';
import { StudioButton } from '../../../components/ui/StudioButton';
import { StudioInlineAlert } from '../../../components/ui/StudioInlineAlert';
import { resolveLocalizedThemeText } from '../../../domain/theme/locale';
import { DEFAULT_THEME_FILTERS, filterThemes, themePage, type ThemeFilters, type ThemeView } from '../../../domain/theme/gallery';
import { THEMES_REPO_URL, THEMES_SUBMIT_URL } from '../../../domain/update/projectLinks';
import { HostThemeCard } from '../components/HostThemeCard';
import { HostThemesCommandBar } from '../components/HostThemesCommandBar';
import { ThemeBatchActionBar } from '../components/ThemeBatchActionBar';
import { ThemeGalleryTools, ThemePager } from '../components/ThemeGalleryTools';
import { packBatchKey, useThemeBatchSelection } from '../hooks/useThemeBatchSelection';
import { DiscoverThemesView } from './CommunityThemesSection';
import type { ThemeWorkbenchController } from '../workbench/hooks/useThemeWorkbench';

const THEME_VIEW_ORDER: readonly ThemeView[] = ['discover', 'installed', 'local'];
const COMMUNITY_SWR_STALE_MS = 3 * 60 * 1000;

function PackGridView({
  packs,
  communityByInstalled,
  totalCount,
  isInstalledTab,
  hasFilter,
  isDark,
  motionKey,
  batchMode,
  selectedKeys,
  controller,
  onToggleSelect,
  onGoDiscover,
  onResetFilters,
}: {
  packs: ThemePackSummary[];
  communityByInstalled: Map<string, CommunityThemeItem>;
  totalCount: number;
  isInstalledTab: boolean;
  hasFilter: boolean;
  isDark: boolean;
  motionKey: string;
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
      <div key={motionKey} className="grid grid-cols-[repeat(auto-fill,minmax(min(100%,308px),1fr))] gap-4">
        {packs.map((pack, idx) => {
          const matchedCommunity = isInstalledTab ? communityByInstalled.get(pack.pack_id.toLowerCase()) : undefined;
          const selKey = packBatchKey(pack);
          const { displayName } = resolveLocalizedThemeText(pack, language, pack.pack_id);
          return (
            <div
              key={selKey}
              className="studio-gallery-item-enter flex flex-col"
              style={{ '--stagger-i': Math.min(idx, 11) } as React.CSSProperties}
            >
              <HostThemeCard
                pack={pack}
                communityUpdate={matchedCommunity}
                busyKey={controller.busyKey}
                eager={idx < 6}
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
            </div>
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

/** 冷启动优先从本地快照秒开渲染，随后静默后台同步最新统计与安装态；超过 SWR 窗口时温和回刷。 */
function useCommunityCatalogSWR(language: string) {
  useEffect(() => {
    const store = useThemeWorkbenchStore.getState();
    if (store.communityCatalog === null) {
      store.hydrateCommunitySnapshot(language);
      void store.fetchCommunityCatalog(false);
      return;
    }
    const stale = store.communityHydratedFromSnapshot
      || (store.communityFetchedAt > 0 && Date.now() - store.communityFetchedAt > COMMUNITY_SWR_STALE_MS);
    if (stale && !store.communityRefreshing) {
      void store.fetchCommunityCatalog(false);
    }
  }, [language]);
}

function useHostThemesState() {
  const catalog = useThemeWorkbenchStore((st) => st.catalog);
  const catalogLoading = useThemeWorkbenchStore((st) => st.catalogLoading);
  const communityCatalog = useThemeWorkbenchStore((st) => st.communityCatalog);
  const communityLoading = useThemeWorkbenchStore((st) => st.communityLoading);
  const communityRefreshing = useThemeWorkbenchStore((st) => st.communityRefreshing);
  const fetchCatalog = useThemeWorkbenchStore((st) => st.fetchCatalog);
  const fetchCommunityCatalog = useThemeWorkbenchStore((st) => st.fetchCommunityCatalog);

  const { language } = useTranslation();
  const reducedMotion = useReducedMotion();
  const [view, setView] = useState<ThemeView>('discover');
  const [selectedFilters, setFilters] = useState(DEFAULT_THEME_FILTERS);
  const [page, setPage] = useState(1);
  const galleryRef = useRef<HTMLDivElement>(null);
  useCommunityCatalogSWR(language);

  const installedPlugins = useMemo(() => catalog?.packs?.filter((p) => p.source === 'antigravity_plugin') ?? [], [catalog]);
  const installedByPackId = useMemo(
    () => new Map(installedPlugins.map((p) => [p.pack_id.toLowerCase(), p])),
    [installedPlugins],
  );
  const legacyLocalPacks = useMemo(() => catalog?.packs?.filter((p) => p.source === 'pack') ?? [], [catalog]);
  const communityThemes = useMemo(() => communityCatalog?.themes ?? [], [communityCatalog]);
  const communityByInstalled = useMemo(() => buildCommunityByInstalledPack(communityThemes), [communityThemes]);
  const hasReactions = communityThemes.some((item) => item.reactions);
  const hasPets = communityThemes.some((item) => item.has_composer_pet);
  const filters = useMemo<ThemeFilters>(() => {
    if (view === 'discover') {
      if (selectedFilters.sort === 'default' || selectedFilters.sort === 'name') {
        return { ...selectedFilters, sort: 'popular' };
      }
      if (!hasReactions && (selectedFilters.sort === 'likes' || selectedFilters.sort === 'favorites')) {
        return { ...selectedFilters, sort: 'popular' };
      }
    }
    return selectedFilters;
  }, [view, selectedFilters, hasReactions]);
  const marks = useThemeWorkbenchStore((st) => filters.liked || filters.saved ? st.themeMarks : undefined);

  useEffect(() => {
    if (view === 'local' && legacyLocalPacks.length === 0) {
      setView('discover');
      setPage(1);
    }
  }, [view, legacyLocalPacks.length]);

  const packs = view === 'installed' ? installedPlugins : legacyLocalPacks;
  const visiblePacks = useMemo(
    () => view === 'discover' ? [] : filterThemes(packs, filters, language, communityByInstalled, marks),
    [view, packs, filters, language, communityByInstalled, marks],
  );
  const visibleCommunity = useMemo(
    () => view !== 'discover' ? [] : filterThemes(communityThemes, filters, language, communityByInstalled, marks),
    [view, communityThemes, filters, language, communityByInstalled, marks],
  );
  const range = themePage(view === 'discover' ? visibleCommunity.length : visiblePacks.length, page);
  useEffect(() => {
    if (range.page !== page) setPage(range.page);
  }, [range.page, page]);

  const changePage = (next: number) => {
    setPage(next);
    galleryRef.current?.scrollIntoView({ block: 'start', behavior: reducedMotion ? 'auto' : 'smooth' });
  };
  const changeFilters = (patch: Partial<ThemeFilters>) => {
    setFilters((prev) => ({ ...prev, ...patch }));
    setPage(1);
  };
  const motionKey = `${view}|${range.page}|${filters.sort}|${filters.status}|${filters.author ?? ''}|${Number(filters.liked)}${Number(filters.saved)}${Number(filters.petOnly)}|${filters.query.trim().toLowerCase()}`;

  return {
    catalog, catalogLoading, communityCatalog, communityLoading, communityRefreshing, fetchCatalog, fetchCommunityCatalog,
    view, filters, hasReactions, hasPets, range, galleryRef, motionKey, changePage, changeFilters,
    hasFilter: Boolean(filters.query.trim() || filters.author || filters.status !== 'all'
      || filters.liked || filters.saved || filters.petOnly),
    installedPlugins, installedByPackId, legacyLocalPacks, communityThemes, communityByInstalled, visiblePacks, visibleCommunity,
    setView: (next: ThemeView) => {
      if (next !== view) {
        setView(next);
        changeFilters({ author: null, status: 'all', petOnly: false, sort: 'default' });
      }
      if (next === 'discover' && !communityRefreshing && (communityCatalog === null || Boolean(communityCatalog.error))) {
        void fetchCommunityCatalog(Boolean(communityCatalog?.error));
      }
    },
    resetFilters: () => changeFilters({ ...DEFAULT_THEME_FILTERS, sort: filters.sort }),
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

function collectAllUpdatableTargets(communityThemes: CommunityThemeItem[]): CommunityThemeItem[] {
  return communityThemes.filter((item) => item.has_update);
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
  repoUrl,
  submitUrl,
  isDark,
  batchMode,
  selectedKeys,
  controller,
  onToggleSelect,
  onRetryCommunity,
}: {
  st: HostThemesState;
  repoUrl: string;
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
        communityThemes={st.visibleCommunity.slice(st.range.start, st.range.end)}
        installedByPackId={st.installedByPackId}
        contributors={st.communityCatalog?.contributors ?? []}
        selectedAuthorId={st.filters.author}
        repoUrl={repoUrl}
        submitUrl={submitUrl}
        showSubmitInvite={!st.hasFilter && st.range.page === st.range.pages}
        isDark={isDark}
        hasAnyCommunity={st.communityThemes.length > 0}
        loading={st.communityLoading}
        errorMsg={st.communityCatalog?.error || ''}
        hasFilter={st.hasFilter}
        motionKey={st.motionKey}
        batchMode={batchMode}
        selectedKeys={selectedKeys}
        controller={controller}
        onToggleSelect={onToggleSelect}
        onSelectAuthor={(author) => st.changeFilters({ author })}
        onRetry={onRetryCommunity}
        onResetFilters={st.resetFilters}
      />
    );
  }
  return (
    <PackGridView
      packs={st.visiblePacks.slice(st.range.start, st.range.end)}
      communityByInstalled={st.communityByInstalled}
      totalCount={st.view === 'local' ? st.legacyLocalPacks.length : st.installedPlugins.length}
      isInstalledTab={st.view === 'installed'}
      hasFilter={st.hasFilter}
      isDark={isDark}
      motionKey={st.motionKey}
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
    if (st.communityRefreshing || st.catalogLoading) return;
    const [, communitySnap] = await Promise.all([
      st.fetchCatalog({ syncCommunity: false, silent: true }),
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
    const totalDiscover = communitySnap.themes.length;
    const updatableTargets = collectAllUpdatableTargets(communitySnap.themes);
    if (updatableTargets.length > 0) {
      notify.success(
        t('hostThemeRefreshSuccessWithUpdates', {
          count: String(totalDiscover),
          updates: String(updatableTargets.length),
        }),
        6500,
        {
          label: s.hostThemeUpdateAllAction,
          onClick: () => {
            const latestTargets = collectAllUpdatableTargets(
              useThemeWorkbenchStore.getState().communityCatalog?.themes ?? updatableTargets,
            );
            if (latestTargets.length > 0) void controller.batchUpdateThemes(latestTargets);
          },
        },
      );
      return;
    }
    notify.success(t('hostThemeRefreshSuccess', { count: String(totalDiscover) }));
  };
}

/** 无占位 2px 顶部细流光刷新条：刷新已有列表时呈现流畅进出感，不挤压布局也不阻塞浏览。 */
function GalleryRefreshBar({ active }: { active: boolean }) {
  return (
    <div
      aria-hidden="true"
      className={`pointer-events-none relative -my-1.5 h-[2px] w-full overflow-hidden rounded-full transition-opacity duration-200 ${active ? 'opacity-100' : 'opacity-0'}`}
      style={{
        backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary) 14%, transparent)',
      }}
    >
      {active && (
        <div
          className="studio-progress-indeterminate h-full w-1/3 rounded-full"
          style={{
            background: 'linear-gradient(90deg, transparent, var(--md-sys-color-primary), transparent)',
          }}
        />
      )}
    </div>
  );
}

/**
 * Antigravity 宿主主题管理画廊：双视角（已安装 / 主题广场）+ 一键更新 + 批量多选安装/更新/卸载。
 */
export const HostThemesSection: React.FC<{ controller: ThemeWorkbenchController }> = ({ controller }) => {
  const isDark = useIsDarkTheme();
  const st = useHostThemesState();
  const handleRefreshAll = useRefreshThemesWithFeedback(st, controller);
  const viewTransitionRef = useTabContentTransition<HTMLDivElement>(st.view, THEME_VIEW_ORDER);
  const repoUrl = st.communityCatalog?.repository || THEMES_REPO_URL;
  const submitUrl = st.communityCatalog?.submit_url || THEMES_SUBMIT_URL;

  const allUpdatableTargets = useMemo(
    () => collectAllUpdatableTargets(st.communityThemes),
    [st.communityThemes],
  );
  const batch = useThemeBatchSelection(st);
  const isRefreshing = st.catalogLoading || st.communityRefreshing;
  const showInlineRefreshBar = isRefreshing && (st.view !== 'discover' || st.communityThemes.length > 0);

  return (
    <div ref={st.galleryRef} className="flex w-full scroll-mt-3.5 flex-col gap-3">
      {batch.batchMode ? (
        <ThemeBatchActionBar
          mode={st.view}
          totalSelectable={batch.totalSelectable}
          selectedCount={batch.selectedCount}
          allSelected={batch.allSelected}
          installableCount={batch.installableCount}
          updatableSelectedCount={batch.selectedUpdatableTargets.length}
          uninstallableSelectedCount={batch.selectedRemovablePacks.length}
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
          discoverCount={st.communityThemes.length}
          localCount={st.legacyLocalPacks.length}
          query={st.filters.query}
          loading={isRefreshing}
          updatableCount={allUpdatableTargets.length}
          appPluginsDir={st.catalog?.app_plugins_dir ?? ''}
          repoUrl={repoUrl}
          submitUrl={submitUrl}
          isDark={isDark}
          controller={controller}
          onViewChange={st.setView}
          onQueryChange={(query) => st.changeFilters({ query })}
          onToggleBatchMode={batch.enterBatchMode}
          onUpdateAll={() => void controller.batchUpdateThemes(allUpdatableTargets)}
          onRefresh={() => void handleRefreshAll()}
        />
      )}

      <ThemeGalleryTools
        view={st.view}
        filters={st.filters}
        hasFilter={st.hasFilter}
        hasReactions={st.hasReactions}
        hasPets={st.hasPets}
        batchMode={batch.batchMode}
        onChange={st.changeFilters}
        onReset={st.resetFilters}
        range={st.range}
        onPage={st.changePage}
      />
      <GalleryRefreshBar active={showInlineRefreshBar} />
      <HostThemesWarnings warnings={st.catalog?.warnings} />

      <div ref={viewTransitionRef}>
        <HostThemesGalleryBody
          st={st}
          repoUrl={repoUrl}
          submitUrl={submitUrl}
          isDark={isDark}
          batchMode={batch.batchMode}
          selectedKeys={batch.selectedKeys}
          controller={controller}
          onToggleSelect={batch.toggleSelect}
          onRetryCommunity={() => void handleRefreshAll()}
        />
      </div>
      {st.range.pages > 1 && (
        <div className="flex justify-center">
          <ThemePager range={st.range} onPage={st.changePage} />
        </div>
      )}
    </div>
  );
};
