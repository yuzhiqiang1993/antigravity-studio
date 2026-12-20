import React, { useMemo } from 'react';
import type { CommunityThemeContributor, CommunityThemeItem, ThemePackSummary } from '../../../types';
import { useTranslation } from '../../../i18n';
import { StudioButton } from '../../../components/ui/StudioButton';
import { StudioInlineAlert } from '../../../components/ui/StudioInlineAlert';
import { resolveLocalizedThemeText } from '../../../domain/theme/locale';
import { HostThemeCard } from '../components/HostThemeCard';
import { CommunityThemeCard } from '../components/CommunityThemeCard';
import { CreatorLeaderboardBar, type DiscoverSortMode } from '../components/CreatorLeaderboardBar';
import { communityBatchKey, packBatchKey } from '../hooks/useThemeBatchSelection';
import type { ThemeWorkbenchController } from '../workbench/hooks/useThemeWorkbench';

interface DiscoverThemesViewProps {
  builtinPacks: ThemePackSummary[];
  communityThemes: CommunityThemeItem[];
  liveDownloads: Record<string, number>;
  contributors: CommunityThemeContributor[];
  selectedAuthorId: string | null;
  sortMode: DiscoverSortMode;
  submitUrl: string;
  hasAnyCommunity: boolean;
  loading: boolean;
  errorMsg: string;
  hasFilter: boolean;
  batchMode: boolean;
  selectedKeys: Set<string>;
  controller: ThemeWorkbenchController;
  onToggleSelect: (key: string) => void;
  onSelectAuthor: (authorId: string | null) => void;
  onSortModeChange: (mode: DiscoverSortMode) => void;
  onRetry: () => void;
  onResetFilters: () => void;
}

function SkeletonCards({ count }: { count: number }) {
  return (
    <>
      {Array.from({ length: count }).map((_, idx) => (
        <div
          key={`skeleton-${idx}`}
          className="overflow-hidden rounded-2xl border border-[var(--md-sys-color-outline-variant)]/70 bg-[var(--md-sys-color-surface)]"
        >
          <div className="h-[140px] w-full animate-pulse bg-[var(--md-sys-color-surface-container)]" />
          <div className="space-y-2.5 p-3.5">
            <div className="h-3.5 w-3/4 animate-pulse rounded-md bg-[var(--md-sys-color-surface-container)]" />
            <div className="h-3 w-1/2 animate-pulse rounded-md bg-[var(--md-sys-color-surface-container)]" />
          </div>
        </div>
      ))}
    </>
  );
}

function sortCommunityThemes(themes: CommunityThemeItem[], sortMode: DiscoverSortMode): CommunityThemeItem[] {
  if (sortMode !== 'popular') return themes;
  return [...themes].sort((a, b) => {
    const dlDiff = (b.downloads ?? 0) - (a.downloads ?? 0);
    if (dlDiff !== 0) return dlDiff;
    const dualDiff = Number(b.has_light && b.has_dark) - Number(a.has_light && a.has_dark);
    if (dualDiff !== 0) return dualDiff;
    return (a.author_rank || 999) - (b.author_rank || 999);
  });
}

function DiscoverThemesGrid({
  showBuiltin,
  builtinPacks,
  orderedCommunity,
  liveDownloads,
  selectedAuthorId,
  showSkeletons,
  batchMode,
  selectedKeys,
  controller,
  onToggleSelect,
  onSelectAuthor,
}: {
  showBuiltin: boolean;
  builtinPacks: ThemePackSummary[];
  orderedCommunity: CommunityThemeItem[];
  liveDownloads: Record<string, number>;
  selectedAuthorId: string | null;
  showSkeletons: boolean;
  batchMode: boolean;
  selectedKeys: Set<string>;
  controller: ThemeWorkbenchController;
  onToggleSelect: (key: string) => void;
  onSelectAuthor: (authorId: string | null) => void;
}) {
  const { language } = useTranslation();
  return (
    <div className="grid grid-cols-[repeat(auto-fill,minmax(min(100%,308px),1fr))] gap-4">
      {showBuiltin &&
        builtinPacks.map((pack) => {
          const uidKey = (pack.uid || `yuzhiqiang1993/${pack.pack_id}`).toLowerCase();
          const selKey = packBatchKey(pack);
          const { displayName } = resolveLocalizedThemeText(pack, language, pack.pack_id);
          return (
            <HostThemeCard
              key={`${pack.source}:${pack.pack_id}`}
              pack={pack}
              downloads={liveDownloads[uidKey] ?? 0}
              busyKey={controller.busyKey}
              selectionMode={batchMode}
              selected={selectedKeys.has(selKey)}
              onToggleSelect={() => onToggleSelect(selKey)}
              onPreview={(p) => void controller.openPackInWorkbench(p)}
              onInstallToHost={(p) => void controller.installPackToHost(p)}
              onActivateHostTheme={(p, mode) =>
                void controller.activateHostTheme(
                  p.installed_in_app ? 'antigravity_plugin' : p.source,
                  p.pack_id,
                  displayName,
                  mode,
                )
              }
              onExportArchive={(p) => void controller.exportPackArchive(p)}
              onRevealDir={controller.revealDirectory}
              onUninstall={controller.uninstallHostTheme}
              onOpenExternal={controller.openExternalUrl}
            />
          );
        })}

      {orderedCommunity.map((item) => {
        const selKey = communityBatchKey(item);
        const { displayName } = resolveLocalizedThemeText(item, language, item.id);
        return (
          <CommunityThemeCard
            key={item.uid || item.id}
            item={item}
            busyKey={controller.busyKey}
            selectionMode={batchMode}
            selected={selectedKeys.has(selKey)}
            onToggleSelect={() => onToggleSelect(selKey)}
            onPreview={(target) => void controller.previewCommunityTheme(target)}
            onInstall={(target) => void controller.installCommunityTheme(target)}
            onActivate={(target, mode) =>
              void controller.activateHostTheme(
                'antigravity_plugin',
                target.installed_pack_id || target.id,
                displayName,
                mode,
              )
            }
            onOpenExternal={controller.openExternalUrl}
            onFilterByAuthor={(authorId) => onSelectAuthor(selectedAuthorId === authorId ? null : authorId)}
          />
        );
      })}

      {showSkeletons && <SkeletonCards count={Math.max(2, 6 - (showBuiltin ? builtinPacks.length : 0))} />}
    </div>
  );
}

/**
 * 主题广场视图：顶部紧凑创作者榜 + Studio 内置品牌主题置顶与 antigravity-themes 社区主题合并网格。
 */
export const DiscoverThemesView: React.FC<DiscoverThemesViewProps> = (props) => {
  const {
    builtinPacks, communityThemes, liveDownloads, contributors, selectedAuthorId, sortMode,
    submitUrl, hasAnyCommunity, loading, errorMsg, hasFilter, batchMode, selectedKeys, controller,
    onToggleSelect, onSelectAuthor, onSortModeChange, onRetry, onResetFilters,
  } = props;
  const { s } = useTranslation();

  const orderedCommunity = useMemo(() => sortCommunityThemes(communityThemes, sortMode), [communityThemes, sortMode]);
  const showBuiltin = !selectedAuthorId && builtinPacks.length > 0;
  const totalVisible = (showBuiltin ? builtinPacks.length : 0) + orderedCommunity.length;
  const showSkeletons = loading && !hasAnyCommunity;

  return (
    <div className="space-y-2.5">
      <CreatorLeaderboardBar
        contributors={contributors}
        selectedAuthorId={selectedAuthorId}
        sortMode={sortMode}
        submitUrl={submitUrl}
        onSelectAuthor={onSelectAuthor}
        onSortModeChange={onSortModeChange}
        onOpenExternal={controller.openExternalUrl}
      />

      {errorMsg && (
        <StudioInlineAlert
          variant={hasAnyCommunity ? 'warning' : 'error'}
          title={hasAnyCommunity ? s.hostThemeCommunityOfflineNotice : s.hostThemeCommunityLoadFailed}
          action={
            <StudioButton size="xs" variant="outlined" onClick={onRetry}>
              {s.hostThemeCommunityRetryBtn}
            </StudioButton>
          }
        >
          <span className="break-all opacity-90">{errorMsg}</span>
        </StudioInlineAlert>
      )}

      {totalVisible > 0 || showSkeletons ? (
        <DiscoverThemesGrid
          showBuiltin={showBuiltin}
          builtinPacks={builtinPacks}
          orderedCommunity={orderedCommunity}
          liveDownloads={liveDownloads}
          selectedAuthorId={selectedAuthorId}
          showSkeletons={showSkeletons}
          batchMode={batchMode}
          selectedKeys={selectedKeys}
          controller={controller}
          onToggleSelect={onToggleSelect}
          onSelectAuthor={onSelectAuthor}
        />
      ) : (
        <div className="flex flex-col items-center justify-center gap-3 rounded-2xl border border-dashed border-[var(--md-sys-color-outline-variant)] px-6 py-12 text-center">
          <p className="text-[13px] text-[var(--studio-text-muted)]">{s.hostThemeFilterEmpty}</p>
          {hasFilter && (
            <StudioButton size="xs" variant="outlined" onClick={onResetFilters}>
              {s.hostThemeClearFilterBtn}
            </StudioButton>
          )}
        </div>
      )}
    </div>
  );
};
