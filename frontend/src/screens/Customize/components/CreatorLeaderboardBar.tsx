import React, { useMemo, useState } from 'react';
import { clsx } from 'clsx';
import { ArrowUpRight, ChevronRight, ShieldCheck, Trophy, X } from 'lucide-react';
import type { CommunityThemeContributor } from '../../../types';
import { useTranslation } from '../../../i18n';
import { partitionCreatorLeaderboard } from '../../../domain/theme/gallery';
import {
  AuthorAvatar,
  formatCompactCount,
  resolveThemeAuthorIdentity,
} from './AuthorAvatar';
import { CreatorLeaderboardDialog } from './CreatorLeaderboardDialog';

interface CreatorLeaderboardBarProps {
  contributors: CommunityThemeContributor[];
  selectedAuthorId: string | null;
  submitUrl: string;
  onSelectAuthor: (authorId: string | null) => void;
  onOpenExternal: (url: string) => void;
}

function rankTextTone(rank?: number): string {
  if (rank === 1) return 'text-amber-700 dark:text-amber-300';
  if (rank === 2) return 'text-slate-600 dark:text-slate-200';
  if (rank === 3) return 'text-orange-700 dark:text-orange-200';
  return 'text-[var(--studio-text-muted)]';
}

function CreatorInlineItem({
  contributor,
  active,
  maintainer = false,
  className,
  onToggle,
}: {
  contributor: CommunityThemeContributor;
  active: boolean;
  maintainer?: boolean;
  className?: string;
  onToggle: () => void;
}) {
  const { s, t } = useTranslation();
  const author = resolveThemeAuthorIdentity({
    authorName: contributor.name,
    authorGithub: contributor.github,
    authorUrl: contributor.url,
    authorAvatar: contributor.avatar_url,
  });
  const detailTip = t('hostThemeCreatorTooltip', {
    themes: String(contributor.theme_count),
    downloads: formatCompactCount(contributor.downloads),
    likes: formatCompactCount(contributor.likes),
    score: formatCompactCount(contributor.score),
  });
  const isChampion = !maintainer && contributor.community_rank === 1;
  const titlePrefix = maintainer
    ? `${s.hostThemeLeaderboardMaintainerBadge} · ${s.hostThemeFilterByAuthorHint}`
    : s.hostThemeFilterByAuthorHint;

  return (
    <button
      type="button"
      onClick={onToggle}
      aria-pressed={active}
      title={`${titlePrefix} · ${detailTip}`}
      className={clsx(
        'inline-flex h-7 min-w-0 shrink cursor-pointer items-center gap-1.5 rounded-lg px-1.5 text-left transition-[background-color,color,transform] duration-150 ease-out active:scale-[0.98]',
        active
          ? 'bg-[var(--md-sys-color-primary-container)] text-[var(--md-sys-color-on-primary-container)]'
          : 'text-[var(--studio-text-primary)] hover:bg-[var(--md-sys-color-surface-variant)]/90 dark:hover:bg-white/[0.07]',
        className,
      )}
    >
      {maintainer ? (
        <span className="inline-flex shrink-0 items-center gap-1 text-[12px] text-[var(--studio-text-secondary)]">
          <ShieldCheck
            size={13}
            className={clsx('shrink-0', active ? 'text-current' : 'text-[var(--studio-text-accent)]')}
          />
          <span className="hidden @[900px]:inline">{s.hostThemeLeaderboardMaintainerBadge}</span>
        </span>
      ) : (
        <span
          className={clsx(
            'shrink-0 text-[12px] font-semibold tabular-nums',
            active ? 'text-current' : rankTextTone(contributor.community_rank),
          )}
        >
          #{contributor.community_rank}
        </span>
      )}

      <AuthorAvatar
        name={author.githubHandle || author.displayName}
        avatarUrl={author.avatarUrl}
        size="xs"
        ringClassName={
          isChampion && !active
            ? 'ring-[1.5px] ring-amber-500/75 dark:ring-amber-300/80'
            : undefined
        }
      />

      <span
        className={clsx(
          'min-w-0 max-w-[148px] truncate text-[13px] leading-none',
          isChampion || active ? 'font-medium' : 'font-normal',
        )}
      >
        {author.displayName}
      </span>

      {active && <X size={12} className="shrink-0 opacity-80" />}
    </button>
  );
}

function LeaderboardBarCreators({
  groups,
  selectedAuthorId,
  hasSelectedInRest,
  onSelectAuthor,
  onOpenDialog,
}: {
  groups: ReturnType<typeof partitionCreatorLeaderboard>;
  selectedAuthorId: string | null;
  hasSelectedInRest: boolean;
  onSelectAuthor: (authorId: string | null) => void;
  onOpenDialog: () => void;
}) {
  const { s, t } = useTranslation();
  const visibleMaintainers = groups.maintainers.slice(0, 1);
  const hiddenCount = groups.restCommunity.length + Math.max(0, groups.maintainers.length - 1);

  return (
    <div className="flex min-w-0 flex-1 flex-nowrap items-center gap-1 overflow-hidden @[900px]:gap-1.5">
      {groups.topCommunity.map((c, idx) => {
        const active = selectedAuthorId === c.id;
        return (
          <CreatorInlineItem
            key={c.id}
            contributor={c}
            active={active}
            className={clsx(
              idx === 0 && 'shrink-0',
              idx === 2 && !active && 'hidden @[740px]:inline-flex',
            )}
            onToggle={() => onSelectAuthor(active ? null : c.id)}
          />
        );
      })}

      {hiddenCount > 0 && (
        <button
          type="button"
          onClick={onOpenDialog}
          title={s.hostThemeLeaderboardViewAll}
          className={clsx(
            'inline-flex h-6 shrink-0 cursor-pointer items-center rounded-md px-1.5 text-[12px] font-medium tabular-nums transition-[background-color,color,transform] duration-150 ease-out active:scale-[0.97]',
            hasSelectedInRest
              ? 'bg-[var(--md-sys-color-primary-container)] text-[var(--md-sys-color-on-primary-container)]'
              : 'bg-[var(--md-sys-color-surface-variant)]/85 text-[var(--studio-text-secondary)] hover:bg-[var(--md-sys-color-primary-container)]/70 hover:text-[var(--studio-text-accent)] dark:bg-white/[0.07]',
          )}
        >
          {t('hostThemeLeaderboardMoreCount', { count: String(hiddenCount) })}
        </button>
      )}

      {visibleMaintainers.length > 0 && (
        <>
          {groups.topCommunity.length > 0 && (
            <span
              aria-hidden="true"
              className="mx-0.5 hidden h-3.5 w-px shrink-0 bg-[var(--md-sys-color-outline-variant)]/65 @[640px]:inline-block @[900px]:mx-1"
            />
          )}
          {visibleMaintainers.map((m) => {
            const active = selectedAuthorId === m.id;
            return (
              <CreatorInlineItem
                key={m.id}
                contributor={m}
                active={active}
                maintainer
                className={!active ? 'hidden @[640px]:inline-flex' : undefined}
                onToggle={() => onSelectAuthor(active ? null : m.id)}
              />
            );
          })}
        </>
      )}
    </div>
  );
}

/**
 * 创作者排行榜无框单行荣誉条：
 * - 基于容器宽度自适应展示前 3 名、维护者与右侧固定投稿入口，避免窄屏全员压成短截断；
 * - 点击标题或 +N 弹出完整分层创作者榜弹窗，永不折行且绝不遮挡投稿入口。
 */
export const CreatorLeaderboardBar: React.FC<CreatorLeaderboardBarProps> = ({
  contributors,
  selectedAuthorId,
  submitUrl,
  onSelectAuthor,
  onOpenExternal,
}) => {
  const { s } = useTranslation();
  const [dialogOpen, setDialogOpen] = useState(false);

  const groups = useMemo(() => partitionCreatorLeaderboard(contributors), [contributors]);
  if (groups.totalCount === 0) return null;

  const hiddenMaintainers = groups.maintainers.slice(1);
  const hasSelectedInRest = Boolean(
    selectedAuthorId &&
      (groups.restCommunity.some((c) => c.id === selectedAuthorId) ||
        hiddenMaintainers.some((m) => m.id === selectedAuthorId)),
  );

  return (
    <>
      <div className="@container border-t border-[var(--md-sys-color-outline-variant)]/45 pt-2.5 pb-1">
        <div className="flex h-7 w-full flex-nowrap items-center gap-1.5">
          <button
            type="button"
            onClick={() => setDialogOpen(true)}
            title={s.hostThemeLeaderboardViewAll}
            className={clsx(
              'group inline-flex h-7 shrink-0 cursor-pointer items-center gap-1.5 rounded-lg px-1.5 text-[13px] font-medium transition-[background-color,color,transform] duration-150 ease-out active:scale-[0.98]',
              hasSelectedInRest
                ? 'bg-[var(--md-sys-color-primary-container)] text-[var(--md-sys-color-on-primary-container)]'
                : 'text-[var(--studio-text-primary)] hover:bg-[var(--md-sys-color-surface-variant)]/90 dark:hover:bg-white/[0.07]',
            )}
          >
            <Trophy
              size={13}
              className={clsx(
                'shrink-0',
                hasSelectedInRest ? 'text-current' : 'text-amber-600 dark:text-amber-300',
              )}
            />
            <span>{s.hostThemeLeaderboardTitle}</span>
            <span
              className={clsx(
                'text-[12px] font-normal tabular-nums',
                hasSelectedInRest ? 'opacity-85' : 'text-[var(--studio-text-muted)]',
              )}
            >
              {groups.totalCount}
            </span>
            <ChevronRight
              size={13}
              className={clsx(
                'shrink-0 transition-transform duration-150 ease-out group-hover:translate-x-0.5',
                hasSelectedInRest ? 'opacity-85' : 'text-[var(--studio-text-muted)]',
              )}
            />
          </button>

          <span
            aria-hidden="true"
            className="h-3.5 w-px shrink-0 bg-[var(--md-sys-color-outline-variant)]/65"
          />

          <LeaderboardBarCreators
            groups={groups}
            selectedAuthorId={selectedAuthorId}
            hasSelectedInRest={hasSelectedInRest}
            onSelectAuthor={onSelectAuthor}
            onOpenDialog={() => setDialogOpen(true)}
          />

          <button
            type="button"
            onClick={() => onOpenExternal(submitUrl)}
            className="group ml-auto inline-flex h-7 shrink-0 cursor-pointer items-center gap-1 rounded-lg bg-[var(--md-sys-color-primary-container)]/55 px-2.5 text-[12.5px] font-medium text-[var(--studio-text-accent)] transition-[background-color,color,transform] duration-150 ease-out hover:bg-[var(--md-sys-color-primary-container)] active:scale-[0.98]"
          >
            <span>{s.hostThemeLeaderboardJoin}</span>
            <ArrowUpRight
              size={13}
              className="shrink-0 transition-transform duration-150 ease-out group-hover:translate-x-0.5 group-hover:-translate-y-0.5"
            />
          </button>
        </div>
      </div>

      {dialogOpen && (
        <CreatorLeaderboardDialog
          contributors={contributors}
          selectedAuthorId={selectedAuthorId}
          submitUrl={submitUrl}
          onSelectAuthor={onSelectAuthor}
          onOpenExternal={onOpenExternal}
          onDismiss={() => setDialogOpen(false)}
        />
      )}
    </>
  );
};
