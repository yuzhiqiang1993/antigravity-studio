import React from 'react';
import type { CommunityThemeContributor, CommunityThemeItem } from '../../../types';
import { useTranslation } from '../../../i18n';
import { StudioButton } from '../../../components/ui/StudioButton';
import { StudioInlineAlert } from '../../../components/ui/StudioInlineAlert';
import { resolveLocalizedThemeText } from '../../../domain/theme/locale';
import { CommunityThemeCard } from '../components/CommunityThemeCard';
import { CreatorLeaderboardBar } from '../components/CreatorLeaderboardBar';
import { communityBatchKey } from '../hooks/useThemeBatchSelection';
import type { ThemeWorkbenchController } from '../workbench/hooks/useThemeWorkbench';

interface DiscoverThemesViewProps {
  communityThemes: CommunityThemeItem[];
  contributors: CommunityThemeContributor[];
  selectedAuthorId: string | null;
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
  onRetry: () => void;
  onResetFilters: () => void;
}

function SkeletonCards() {
  return (
    <>
      {Array.from({ length: 6 }).map((_, idx) => (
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

function DiscoverThemesGrid({
  orderedCommunity,
  selectedAuthorId,
  showSkeletons,
  batchMode,
  selectedKeys,
  controller,
  onToggleSelect,
  onSelectAuthor,
}: {
  orderedCommunity: CommunityThemeItem[];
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

      {showSkeletons && <SkeletonCards />}
    </div>
  );
}

/** 主题广场展示社区主题和创作者榜。 */
export const DiscoverThemesView: React.FC<DiscoverThemesViewProps> = (props) => {
  const {
    communityThemes, contributors, selectedAuthorId,
    submitUrl, hasAnyCommunity, loading, errorMsg, hasFilter, batchMode, selectedKeys, controller,
    onToggleSelect, onSelectAuthor, onRetry, onResetFilters,
  } = props;
  const { s } = useTranslation();

  const showSkeletons = loading && !hasAnyCommunity;

  return (
    <div className="space-y-2.5">
      {!batchMode && (
        <CreatorLeaderboardBar
          contributors={contributors}
          selectedAuthorId={selectedAuthorId}
          submitUrl={submitUrl}
          onSelectAuthor={onSelectAuthor}
          onOpenExternal={controller.openExternalUrl}
        />
      )}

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

      {communityThemes.length > 0 || showSkeletons ? (
        <DiscoverThemesGrid
          orderedCommunity={communityThemes}
          selectedAuthorId={selectedAuthorId}
          showSkeletons={showSkeletons}
          batchMode={batchMode}
          selectedKeys={selectedKeys}
          controller={controller}
          onToggleSelect={onToggleSelect}
          onSelectAuthor={onSelectAuthor}
        />
      ) : errorMsg && !hasAnyCommunity ? null : (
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
