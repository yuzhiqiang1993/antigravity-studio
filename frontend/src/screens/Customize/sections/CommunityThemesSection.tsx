import React from 'react';
import { ArrowUpRight, Plus, Sparkles, Star } from 'lucide-react';
import type { CommunityThemeContributor, CommunityThemeItem, ThemePackSummary } from '../../../types';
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
  installedByPackId: Map<string, ThemePackSummary>;
  contributors: CommunityThemeContributor[];
  selectedAuthorId: string | null;
  repoUrl: string;
  submitUrl: string;
  showSubmitInvite: boolean;
  isDark: boolean;
  hasAnyCommunity: boolean;
  loading: boolean;
  errorMsg: string;
  hasFilter: boolean;
  motionKey: string;
  batchMode: boolean;
  selectedKeys: Set<string>;
  controller: ThemeWorkbenchController;
  onToggleSelect: (key: string) => void;
  onSelectAuthor: (authorId: string | null) => void;
  onRetry: () => void;
  onResetFilters: () => void;
}

function CommunitySubmitInviteCard({
  repoUrl,
  submitUrl,
  isDark,
  onOpenExternal,
  onCreateNew,
}: {
  repoUrl: string;
  submitUrl: string;
  isDark: boolean;
  onOpenExternal: (url: string) => void;
  onCreateNew: (mode: 'dark' | 'light') => void;
}) {
  const { s } = useTranslation();
  return (
    <div className="flex flex-col justify-between gap-4 rounded-2xl border border-dashed border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface-container-low)]/45 p-5 transition-colors hover:border-[var(--md-sys-color-primary)]/60">
      <div className="space-y-2.5">
        <div className="inline-flex h-9 w-9 items-center justify-center rounded-xl bg-[var(--md-sys-color-primary-container)]/75 text-[var(--md-sys-color-on-primary-container)]">
          <Sparkles size={17} />
        </div>
        <div className="space-y-1">
          <h3 className="text-[14px] font-semibold text-[var(--studio-text-primary)]">
            {s.hostThemeSubmitCardTitle}
          </h3>
          <p className="text-[12px] leading-relaxed text-[var(--studio-text-secondary)]">
            {s.hostThemeSubmitCardDesc}
          </p>
        </div>
      </div>

      <div className="flex flex-wrap items-center gap-2">
        <StudioButton size="xs" variant="primary" icon={<ArrowUpRight size={12} />} onClick={() => onOpenExternal(submitUrl)}>
          {s.hostThemeSubmitCardAction}
        </StudioButton>
        <StudioButton size="xs" variant="outlined" icon={<Star size={12} className="fill-amber-400 text-amber-500" />} onClick={() => onOpenExternal(repoUrl)}>
          {s.hostThemeRepoStarAction}
        </StudioButton>
        <StudioButton size="xs" variant="outlined" icon={<Plus size={12} />} onClick={() => onCreateNew(isDark ? 'dark' : 'light')}>
          {s.hostThemeCreateBtn}
        </StudioButton>
      </div>
    </div>
  );
}

function LeaderboardSkeleton() {
  return (
    <div
      aria-hidden="true"
      className="border-t border-[var(--md-sys-color-outline-variant)]/45 pt-2.5 pb-1"
    >
      <div className="flex h-7 items-center justify-between gap-2">
        <div className="flex min-w-0 items-center gap-2.5 overflow-hidden">
          <div className="studio-skeleton-shimmer h-5 w-20 shrink-0 rounded-md" />
          <div className="studio-skeleton-shimmer h-5 w-28 shrink-0 rounded-md" />
          <div className="studio-skeleton-shimmer h-5 w-24 shrink-0 rounded-md" />
          <div className="studio-skeleton-shimmer h-5 w-24 shrink-0 rounded-md" />
        </div>
        <div className="studio-skeleton-shimmer h-6 w-20 shrink-0 rounded-lg" />
      </div>
    </div>
  );
}

function SkeletonCards() {
  return (
    <>
      {Array.from({ length: 6 }).map((_, idx) => (
        <div
          key={`skeleton-${idx}`}
          className="flex flex-col overflow-hidden rounded-2xl border border-[var(--md-sys-color-outline-variant)]/70 bg-[var(--md-sys-color-surface)] shadow-2xs"
        >
          <div className="relative h-[176px] w-full border-b border-[var(--md-sys-color-outline-variant)]/45">
            <div className="studio-skeleton-shimmer h-full w-full" />
            <div className="absolute right-4 bottom-3 left-4 flex items-end justify-between gap-3">
              <div className="space-y-1.5">
                <div className="h-4 w-28 rounded-md bg-black/10 dark:bg-white/10" />
                <div className="h-3 w-40 rounded-md bg-black/8 dark:bg-white/8" />
              </div>
              <div className="h-5 w-16 rounded-full bg-black/10 dark:bg-white/10" />
            </div>
          </div>
          <div className="flex flex-1 flex-col justify-between gap-3 px-3.5 py-2.5">
            <div className="space-y-1.5 pt-0.5">
              <div className="studio-skeleton-shimmer h-3 w-full rounded-md" />
              <div className="studio-skeleton-shimmer h-3 w-4/5 rounded-md" />
            </div>
            <div className="space-y-2.5">
              <div className="flex items-center justify-between gap-2">
                <div className="flex items-center gap-1.5">
                  <div className="studio-skeleton-shimmer h-6 w-6 rounded-full" />
                  <div className="studio-skeleton-shimmer h-3.5 w-24 rounded-md" />
                </div>
                <div className="flex items-center gap-1.5">
                  <div className="studio-skeleton-shimmer h-6 w-10 rounded-lg" />
                  <div className="studio-skeleton-shimmer h-6 w-10 rounded-lg" />
                </div>
              </div>
              <div className="flex items-center justify-between gap-2">
                <div className="studio-skeleton-shimmer h-3.5 w-16 rounded-md" />
                <div className="flex items-center gap-1.5">
                  <div className="studio-skeleton-shimmer h-7 w-18 rounded-lg" />
                  <div className="studio-skeleton-shimmer h-7 w-14 rounded-lg" />
                </div>
              </div>
            </div>
          </div>
        </div>
      ))}
    </>
  );
}

function DiscoverThemesGrid({
  orderedCommunity,
  installedByPackId,
  selectedAuthorId,
  repoUrl,
  submitUrl,
  showSubmitInvite,
  isDark,
  showSkeletons,
  motionKey,
  batchMode,
  selectedKeys,
  controller,
  onToggleSelect,
  onSelectAuthor,
}: {
  orderedCommunity: CommunityThemeItem[];
  installedByPackId: Map<string, ThemePackSummary>;
  selectedAuthorId: string | null;
  repoUrl: string;
  submitUrl: string;
  showSubmitInvite: boolean;
  isDark: boolean;
  showSkeletons: boolean;
  motionKey: string;
  batchMode: boolean;
  selectedKeys: Set<string>;
  controller: ThemeWorkbenchController;
  onToggleSelect: (key: string) => void;
  onSelectAuthor: (authorId: string | null) => void;
}) {
  const { language } = useTranslation();
  return (
    <div key={motionKey} className="grid grid-cols-[repeat(auto-fill,minmax(min(100%,308px),1fr))] gap-4">
      {orderedCommunity.map((item, idx) => {
        const selKey = communityBatchKey(item);
        const { displayName } = resolveLocalizedThemeText(item, language, item.id);
        const installedPack = item.installed_in_app && item.installed_pack_id
          ? installedByPackId.get(item.installed_pack_id.toLowerCase())
          : undefined;
        const removablePack = installedPack?.can_uninstall ? installedPack : undefined;
        return (
          <div
            key={item.uid || item.id}
            className="studio-gallery-item-enter flex flex-col"
            style={{ '--stagger-i': Math.min(idx, 11) } as React.CSSProperties}
          >
            <CommunityThemeCard
              item={item}
              busyKey={controller.busyKey}
              eager={idx < 6}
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
              onUninstall={removablePack ? () => controller.uninstallHostTheme(removablePack) : undefined}
              onOpenExternal={controller.openExternalUrl}
              onFilterByAuthor={(authorId) => onSelectAuthor(selectedAuthorId === authorId ? null : authorId)}
            />
          </div>
        );
      })}

      {showSubmitInvite && !batchMode && !showSkeletons && (
        <div
          className="studio-gallery-item-enter flex flex-col"
          style={{ '--stagger-i': Math.min(orderedCommunity.length, 11) } as React.CSSProperties}
        >
          <CommunitySubmitInviteCard
            repoUrl={repoUrl}
            submitUrl={submitUrl}
            isDark={isDark}
            onOpenExternal={controller.openExternalUrl}
            onCreateNew={controller.openBlankTheme}
          />
        </div>
      )}

      {showSkeletons && <SkeletonCards />}
    </div>
  );
}

/** 主题广场展示社区主题和创作者榜。 */
export const DiscoverThemesView: React.FC<DiscoverThemesViewProps> = (props) => {
  const {
    communityThemes, installedByPackId, contributors, selectedAuthorId,
    repoUrl, submitUrl, showSubmitInvite, isDark, hasAnyCommunity, loading, errorMsg, hasFilter, motionKey, batchMode, selectedKeys, controller,
    onToggleSelect, onSelectAuthor, onRetry, onResetFilters,
  } = props;
  const { s } = useTranslation();

  const showSkeletons = loading && !hasAnyCommunity;

  return (
    <div className="space-y-2.5">
      {!batchMode && (
        showSkeletons ? (
          <LeaderboardSkeleton />
        ) : (
          <CreatorLeaderboardBar
            contributors={contributors}
            selectedAuthorId={selectedAuthorId}
            submitUrl={submitUrl}
            onSelectAuthor={onSelectAuthor}
            onOpenExternal={controller.openExternalUrl}
          />
        )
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
          installedByPackId={installedByPackId}
          selectedAuthorId={selectedAuthorId}
          repoUrl={repoUrl}
          submitUrl={submitUrl}
          showSubmitInvite={showSubmitInvite}
          isDark={isDark}
          showSkeletons={showSkeletons}
          motionKey={motionKey}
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
