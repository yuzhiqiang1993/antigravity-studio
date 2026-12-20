import React from 'react';
import { clsx } from 'clsx';
import { ArrowUpRight, Flame, Sparkles, Trophy, X } from 'lucide-react';
import type { CommunityThemeContributor } from '../../../types';
import { useTranslation } from '../../../i18n';
import { StudioSegmented } from '../../../components/ui/StudioSegmented';
import { AuthorAvatar, CreatorRankBadge, formatCompactCount } from './AuthorAvatar';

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
  const profileUrl = contributor.url || (contributor.github ? `https://github.com/${contributor.github}` : '');
  return (
    <div
      className={clsx(
        'inline-flex max-w-[260px] items-center rounded-full border py-0.5 pr-1 pl-1.5 transition-colors',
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
        <CreatorRankBadge rank={contributor.rank} compact />
        <AuthorAvatar name={contributor.name} avatarUrl={contributor.avatar_url} size="xs" />
        <span className="truncate text-[11.5px] font-medium">{contributor.name}</span>
        <span className="shrink-0 font-mono text-[10.5px] opacity-75">
          {t('hostThemeCreatorCount', { count: String(contributor.theme_count) })}
          {(contributor.downloads ?? 0) > 0 ? ` · ${formatCompactCount(contributor.downloads)}` : ''}
        </span>
        {active && <X size={11} className="shrink-0 opacity-80" />}
      </button>
      {profileUrl && (
        <button
          type="button"
          onClick={() => onOpenExternal(profileUrl)}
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

  return (
    <div className="flex flex-wrap items-center justify-between gap-2.5 rounded-2xl border border-[var(--md-sys-color-outline-variant)]/75 bg-[var(--md-sys-color-surface)] px-3.5 py-2.5 shadow-2xs">
      <div className="flex min-w-0 flex-1 flex-wrap items-center gap-2">
        <div className="inline-flex shrink-0 items-center gap-1.5 pr-1 text-[12px] font-semibold text-[var(--studio-text-primary)]">
          <Trophy size={13} className="text-amber-500" />
          <span>{s.hostThemeLeaderboardTitle}</span>
        </div>

        <div className="flex flex-wrap items-center gap-1.5">
          {contributors.slice(0, 8).map((c) => {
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
            className="inline-flex cursor-pointer items-center gap-1 rounded-full border border-dashed border-[var(--md-sys-color-outline-variant)] px-2.5 py-1 text-[11.5px] font-medium text-[var(--studio-text-accent)] transition-colors hover:border-[var(--md-sys-color-primary)] hover:bg-[var(--md-sys-color-primary-container)]/35"
          >
            <span>{s.hostThemeLeaderboardJoin}</span>
            <ArrowUpRight size={12} />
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
