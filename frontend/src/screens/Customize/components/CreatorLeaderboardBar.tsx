import React from 'react';
import { clsx } from 'clsx';
import { ArrowUpRight, Flame, Sparkles, Trophy, X } from 'lucide-react';
import type { CommunityThemeContributor } from '../../../types';
import { useTranslation } from '../../../i18n';
import { StudioSegmented } from '../../../components/ui/StudioSegmented';
import {
  AuthorAvatar,
  CreatorRankBadge,
  formatCompactCount,
  resolveThemeAuthorIdentity,
} from './AuthorAvatar';

export type DiscoverSortMode = 'featured' | 'popular';

interface CreatorLeaderboardBarProps {
  contributors: CommunityThemeContributor[];
  selectedAuthorId: string | null;
  sortMode: DiscoverSortMode;
  submitUrl: string;
  onSelectAuthor: (authorId: string | null) => void;
  onSortModeChange: (mode: DiscoverSortMode) => void;
  onOpenExternal: (url: string) => void;
}

function ContributorChip({
  contributor,
  active,
  onToggle,
  onOpenExternal,
}: {
  contributor: CommunityThemeContributor;
  active: boolean;
  onToggle: () => void;
  onOpenExternal: (url: string) => void;
}) {
  const { s, t } = useTranslation();
  const author = resolveThemeAuthorIdentity({
    authorName: contributor.name,
    authorGithub: contributor.github,
    authorUrl: contributor.url,
    authorAvatar: contributor.avatar_url,
  });
  const isOfficial = Boolean(contributor.is_official || author.isStudioCreator);
  const displayRank = isOfficial ? 0 : contributor.community_rank || contributor.rank;
  return (
    <div
      className={clsx(
        'inline-flex max-w-[280px] shrink-0 items-center rounded-full border py-0.5 pr-1 pl-1.5 transition-colors',
        active
          ? 'border-[var(--md-sys-color-primary)] bg-[var(--md-sys-color-primary-container)] text-[var(--md-sys-color-on-primary-container)]'
          : 'border-[var(--md-sys-color-outline-variant)]/80 bg-[var(--md-sys-color-surface-container-low)]/70 text-[var(--studio-text-primary)] hover:border-[var(--md-sys-color-outline)]',
      )}
    >
      <button
        type="button"
        onClick={onToggle}
        title={s.hostThemeFilterByAuthorHint}
        className="inline-flex min-w-0 cursor-pointer items-center gap-1.5 py-0.5 pr-1.5 text-left"
      >
        {isOfficial ? (
          <Sparkles size={11} className="shrink-0 text-amber-500" aria-label={s.hostThemeOfficialAuthorBadge} />
        ) : (
          <CreatorRankBadge rank={displayRank} compact />
        )}
        <AuthorAvatar name={author.githubHandle || author.displayName} avatarUrl={author.avatarUrl} size="xs" />
        <span className="truncate font-mono text-[11.5px] font-medium">{author.displayName}</span>
        <span className="shrink-0 font-mono text-[10.5px] opacity-75">
          {t('hostThemeCreatorCount', { count: String(contributor.theme_count) })}
          {(contributor.downloads ?? 0) > 0 ? ` · ${formatCompactCount(contributor.downloads)}` : ''}
        </span>
        {active && <X size={11} className="shrink-0 opacity-80" />}
      </button>
      {author.profileUrl && (
        <button
          type="button"
          onClick={() => onOpenExternal(author.profileUrl)}
          title={s.hostThemeOpenAuthorProfile}
          className="inline-flex h-5 w-5 shrink-0 cursor-pointer items-center justify-center rounded-full opacity-70 transition-colors hover:bg-black/10 hover:opacity-100 dark:hover:bg-white/10"
        >
          <ArrowUpRight size={11} />
        </button>
      )}
    </div>
  );
}

/**
 * 创作者排行榜横条：展示社区 Top 创作者头像、排名与作品数，点击可一键筛选该作者作品，并提供投稿上榜引导。
 */
export const CreatorLeaderboardBar: React.FC<CreatorLeaderboardBarProps> = ({
  contributors,
  selectedAuthorId,
  sortMode,
  submitUrl,
  onSelectAuthor,
  onSortModeChange,
  onOpenExternal,
}) => {
  const { s } = useTranslation();
  if (contributors.length === 0) return null;

  const orderedContributors = [
    ...contributors.filter((c) => !c.is_official && c.id.toLowerCase() !== 'yuzhiqiang1993'),
    ...contributors.filter((c) => c.is_official || c.id.toLowerCase() === 'yuzhiqiang1993'),
  ];

  return (
    <div className="flex items-center justify-between gap-2.5 py-0.5">
      <div className="flex min-w-0 flex-1 items-center gap-2">
        <div className="inline-flex shrink-0 items-center gap-1 text-[11.5px] font-semibold text-[var(--studio-text-secondary)]">
          <Trophy size={12} className="text-amber-500" />
          <span>{s.hostThemeLeaderboardTitle}</span>
        </div>

        <div className="flex min-w-0 flex-1 items-center gap-1.5 overflow-x-auto [scrollbar-width:none] [&::-webkit-scrollbar]:hidden">
          {orderedContributors.slice(0, 8).map((c) => {
            const active = selectedAuthorId === c.id;
            return (
              <ContributorChip
                key={c.id}
                contributor={c}
                active={active}
                onToggle={() => onSelectAuthor(active ? null : c.id)}
                onOpenExternal={onOpenExternal}
              />
            );
          })}

          <button
            type="button"
            onClick={() => onOpenExternal(submitUrl)}
            className="inline-flex shrink-0 cursor-pointer items-center gap-1 rounded-full border border-dashed border-[var(--md-sys-color-outline-variant)] px-2 py-0.5 text-[11px] font-medium text-[var(--studio-text-accent)] transition-colors hover:border-[var(--md-sys-color-primary)] hover:bg-[var(--md-sys-color-primary-container)]/35"
          >
            <span>{s.hostThemeLeaderboardJoin}</span>
            <ArrowUpRight size={11} />
          </button>
        </div>
      </div>

      <div className="shrink-0">
        <StudioSegmented<DiscoverSortMode>
          size="xs"
          value={sortMode}
          onChange={onSortModeChange}
          options={[
            { value: 'featured', label: s.hostThemeSortFeatured, icon: <Sparkles size={11} /> },
            { value: 'popular', label: s.hostThemeSortPopular, icon: <Flame size={11} /> },
          ]}
        />
      </div>
    </div>
  );
};
