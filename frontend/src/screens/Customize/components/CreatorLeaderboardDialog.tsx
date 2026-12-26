import React, { useEffect, useMemo, useRef, useState } from 'react';
import { clsx } from 'clsx';
import { ArrowUpRight, ExternalLink, Search, ShieldCheck, Trophy, X } from 'lucide-react';
import type { CommunityThemeContributor } from '../../../types';
import { useTranslation } from '../../../i18n';
import { partitionCreatorLeaderboard, type CreatorLeaderboardGroups } from '../../../domain/theme/gallery';
import { StudioButton } from '../../../components/ui/StudioButton';
import { StudioDialogScaffold } from '../../../components/ui/StudioDialogScaffold';
import {
  AuthorAvatar,
  formatCompactCount,
  resolveThemeAuthorIdentity,
} from './AuthorAvatar';

interface CreatorLeaderboardDialogProps {
  contributors: CommunityThemeContributor[];
  selectedAuthorId: string | null;
  submitUrl: string;
  onSelectAuthor: (authorId: string | null) => void;
  onOpenExternal: (url: string) => void;
  onDismiss: () => void;
}

function matchesCreatorQuery(c: CommunityThemeContributor, keyword: string): boolean {
  if (!keyword) return true;
  return `${c.name} ${c.github ?? ''} ${c.id}`.toLowerCase().includes(keyword);
}

function rankToneClass(rank?: number): string {
  if (rank === 1) return 'text-amber-700 dark:text-amber-300';
  if (rank === 2) return 'text-slate-600 dark:text-slate-200';
  if (rank === 3) return 'text-orange-700 dark:text-orange-200';
  return 'text-[var(--studio-text-muted)]';
}

function resolveContributorAuthor(c: CommunityThemeContributor) {
  return resolveThemeAuthorIdentity({
    authorName: c.name,
    authorGithub: c.github,
    authorUrl: c.url,
    authorAvatar: c.avatar_url,
  });
}

function useCreatorSummaryParts(contributor: CommunityThemeContributor, maxParts = 4): string {
  const { t } = useTranslation();
  const parts = [
    t('hostThemeCreatorCount', { count: String(contributor.theme_count) }),
    t('hostThemeLeaderboardStatInstalls', { count: formatCompactCount(contributor.downloads), rawCount: contributor.downloads ?? 0 }),
  ];
  if ((contributor.likes ?? 0) > 0) {
    parts.push(t('hostThemeLeaderboardStatLikes', { count: formatCompactCount(contributor.likes), rawCount: contributor.likes ?? 0 }));
  }
  if ((contributor.favorites ?? 0) > 0) {
    parts.push(t('hostThemeLeaderboardStatSaves', { count: formatCompactCount(contributor.favorites), rawCount: contributor.favorites ?? 0 }));
  }
  return parts.slice(0, maxParts).join(' · ');
}

function ProfileLinkButton({ url, title, active = false, onOpenExternal }: {
  url: string;
  title: string;
  active?: boolean;
  onOpenExternal: (url: string) => void;
}) {
  if (!url) return null;
  return (
    <div className="flex shrink-0 items-center border-l border-[var(--md-sys-color-outline-variant)]/40 pl-2">
      <button
        type="button"
        onClick={() => onOpenExternal(url)}
        title={title}
        aria-label={title}
        className={clsx(
          'inline-flex h-7 w-7 shrink-0 cursor-pointer items-center justify-center rounded-lg transition-[background-color,color,transform] duration-150 ease-out active:scale-95',
          active
            ? 'text-current opacity-80 hover:bg-black/10 hover:opacity-100 dark:hover:bg-white/15'
            : 'bg-black/[0.03] text-[var(--studio-text-muted)] hover:bg-black/[0.08] hover:text-[var(--studio-text-primary)] dark:bg-white/[0.05] dark:hover:bg-white/[0.12]',
        )}
      >
        <ExternalLink size={13} />
      </button>
    </div>
  );
}

function PodiumScoreColumn({ score, unit, featured, active }: {
  score: number;
  unit: string;
  featured: boolean;
  active: boolean;
}) {
  const numCls = featured
    ? active ? 'text-[22px] text-current' : 'text-[22px] text-amber-800 dark:text-amber-300'
    : 'text-[17px] text-[var(--studio-text-primary)]';
  return (
    <div className="shrink-0 pl-2 text-right">
      <div className={clsx('leading-none font-medium tracking-tight tabular-nums', numCls)}>
        {formatCompactCount(score)}
      </div>
      <div className={clsx('mt-1 leading-none', featured ? 'text-[12px]' : 'text-[11.5px]', active ? 'opacity-80' : 'text-[var(--studio-text-muted)]')}>
        {unit}
      </div>
    </div>
  );
}

function podiumSurfaceClass(rank: number | undefined, featured: boolean, active: boolean): string {
  if (active) {
    return 'bg-[var(--md-sys-color-primary-container)] text-[var(--md-sys-color-on-primary-container)]';
  }
  if (featured) {
    return 'bg-gradient-to-r from-amber-500/[0.10] via-amber-400/[0.06] to-amber-500/[0.03] ring-1 ring-inset ring-amber-500/18 hover:from-amber-500/[0.15] hover:via-amber-400/[0.09] dark:from-amber-400/[0.14] dark:via-orange-400/[0.08] dark:to-white/[0.03] dark:ring-amber-300/20 dark:hover:from-amber-400/[0.19]';
  }
  if (rank === 2) {
    return 'bg-[var(--md-sys-color-surface-variant)]/80 ring-1 ring-inset ring-slate-400/18 hover:bg-[var(--md-sys-color-surface-variant)] dark:bg-white/[0.06] dark:ring-slate-300/14 dark:hover:bg-white/[0.10]';
  }
  return 'bg-[var(--md-sys-color-surface-variant)]/70 ring-1 ring-inset ring-orange-500/15 hover:bg-[var(--md-sys-color-surface-variant)] dark:bg-white/[0.045] dark:ring-orange-300/14 dark:hover:bg-white/[0.085]';
}

function LeaderboardPodiumTile({ contributor, featured = false, active, onSelect, onOpenExternal }: {
  contributor: CommunityThemeContributor;
  featured?: boolean;
  active: boolean;
  onSelect: () => void;
  onOpenExternal: (url: string) => void;
}) {
  const { s } = useTranslation();
  const author = resolveContributorAuthor(contributor);
  const summary = useCreatorSummaryParts(contributor, featured ? 4 : 3);
  const avatarRing = featured
    ? active
      ? 'ring-2 ring-[var(--md-sys-color-primary)]'
      : 'ring-2 ring-amber-500/75 dark:ring-amber-300/80'
    : undefined;

  return (
    <div
      className={clsx(
        'flex items-center rounded-2xl transition-[background-color,box-shadow] duration-150 ease-out',
        featured ? 'gap-2.5 px-4 py-3.5' : 'gap-2 px-3.5 py-3',
        podiumSurfaceClass(contributor.community_rank, featured, active),
      )}
    >
      <button
        type="button"
        onClick={onSelect}
        title={s.hostThemeFilterByAuthorHint}
        className={clsx('flex min-w-0 flex-1 cursor-pointer items-center text-left', featured ? 'gap-3.5' : 'gap-2.5')}
      >
        <AuthorAvatar
          name={author.githubHandle || author.displayName}
          avatarUrl={author.avatarUrl}
          size={featured ? 'lg' : 'md'}
          ringClassName={avatarRing}
        />
        <div className="min-w-0 flex-1">
          <div className="flex items-center gap-1.5">
            <span
              className={clsx(
                'shrink-0 font-semibold tabular-nums',
                featured ? 'text-[13px]' : 'text-[12.5px]',
                active ? 'text-current' : rankToneClass(contributor.community_rank),
              )}
            >
              #{contributor.community_rank}
            </span>
            <span
              className={clsx(
                'min-w-0 truncate text-[var(--studio-text-primary)]',
                featured ? 'text-[15px] font-semibold tracking-tight' : 'text-[13.5px] font-medium',
              )}
            >
              {author.displayName}
            </span>
            {active && (
              <span className="shrink-0 text-[12px] font-medium text-[var(--studio-text-accent)]">
                · {s.hostThemeLeaderboardFilteringBadge}
              </span>
            )}
          </div>
          <p
            className={clsx(
              'mt-0.5 truncate tabular-nums',
              featured ? 'text-[12.5px]' : 'text-[12px]',
              active ? 'opacity-85' : 'text-[var(--studio-text-secondary)]',
            )}
          >
            {summary}
          </p>
        </div>
        <PodiumScoreColumn score={contributor.score} unit={s.hostThemeLeaderboardScoreUnit} featured={featured} active={active} />
      </button>

      <ProfileLinkButton url={author.profileUrl} title={s.hostThemeOpenAuthorProfile} active={active} onOpenExternal={onOpenExternal} />
    </div>
  );
}

function LeaderboardTableRow({ contributor, active, maintainer = false, onSelect, onOpenExternal }: {
  contributor: CommunityThemeContributor;
  active: boolean;
  maintainer?: boolean;
  onSelect: () => void;
  onOpenExternal: (url: string) => void;
}) {
  const { s } = useTranslation();
  const author = resolveContributorAuthor(contributor);
  const summary = useCreatorSummaryParts(contributor);

  return (
    <div
      className={clsx(
        'flex items-center gap-2 px-2 py-2.5 transition-[background-color] duration-150 ease-out first:rounded-t-xl last:rounded-b-xl',
        active
          ? 'bg-[var(--md-sys-color-primary-container)] text-[var(--md-sys-color-on-primary-container)]'
          : 'hover:bg-[var(--md-sys-color-surface-variant)]/75 dark:hover:bg-white/[0.055]',
      )}
    >
      <button
        type="button"
        onClick={onSelect}
        title={s.hostThemeFilterByAuthorHint}
        className="flex min-w-0 flex-1 cursor-pointer items-center gap-2.5 text-left"
      >
        <div className="flex w-8 shrink-0 items-center justify-center">
          {maintainer ? (
            <ShieldCheck
              size={14}
              aria-label={s.hostThemeLeaderboardMaintainerBadge}
              className={clsx('shrink-0', active ? 'text-current' : 'text-[var(--studio-text-accent)]')}
            />
          ) : (
            <span className={clsx('text-[12.5px] font-medium tabular-nums', active ? 'text-current' : rankToneClass(contributor.community_rank))}>
              #{contributor.community_rank}
            </span>
          )}
        </div>
        <AuthorAvatar name={author.githubHandle || author.displayName} avatarUrl={author.avatarUrl} size="sm" />
        <div className="flex min-w-0 flex-1 items-center gap-2">
          <span className="truncate text-[13px] font-medium text-[var(--studio-text-primary)]">{author.displayName}</span>
          {active && (
            <span className="shrink-0 text-[12px] font-medium text-[var(--studio-text-accent)]">
              · {s.hostThemeLeaderboardFilteringBadge}
            </span>
          )}
        </div>
        <span className={clsx('hidden shrink-0 text-[12px] tabular-nums sm:inline', active ? 'opacity-85' : 'text-[var(--studio-text-secondary)]')}>
          {summary}
        </span>
        <span className={clsx('ml-1 w-[74px] shrink-0 text-right text-[12.5px] tabular-nums', active ? 'font-medium text-current' : 'font-normal text-[var(--studio-text-secondary)]')}>
          <span className="font-medium text-[var(--studio-text-primary)]">{formatCompactCount(contributor.score)}</span>
          <span className={clsx('ml-1 text-[11.5px]', active ? 'opacity-80' : 'text-[var(--studio-text-muted)]')}>
            {s.hostThemeLeaderboardScoreUnit}
          </span>
        </span>
      </button>
      <ProfileLinkButton url={author.profileUrl} title={s.hostThemeOpenAuthorProfile} active={active} onOpenExternal={onOpenExternal} />
    </div>
  );
}

function SearchField({ value, placeholder, clearLabel, onChange }: {
  value: string;
  placeholder: string;
  clearLabel: string;
  onChange: (next: string) => void;
}) {
  return (
    <label className="flex h-9 w-full items-center gap-2 rounded-xl bg-[var(--md-sys-color-surface-variant)]/80 px-3 transition-[box-shadow,background-color] duration-150 focus-within:bg-[var(--md-sys-color-surface)] focus-within:ring-1 focus-within:ring-[var(--md-sys-color-primary)] dark:bg-white/[0.06] dark:focus-within:bg-white/[0.09]">
      <Search size={14} className="shrink-0 text-[var(--studio-text-muted)]" />
      <input
        type="text"
        value={value}
        onChange={(e) => onChange(e.target.value)}
        placeholder={placeholder}
        className="w-full min-w-0 bg-transparent text-[13px] text-[var(--studio-text-primary)] outline-none placeholder:text-[var(--studio-text-muted)]"
      />
      {value && (
        <button
          type="button"
          onClick={() => onChange('')}
          aria-label={clearLabel}
          className="shrink-0 cursor-pointer rounded-md p-0.5 text-[var(--studio-text-muted)] hover:text-[var(--studio-text-primary)]"
        >
          <X size={13} />
        </button>
      )}
    </label>
  );
}

function LeaderboardDialogSections({ groups, keyword, selectedAuthorId, onChooseAuthor, onOpenExternal }: {
  groups: CreatorLeaderboardGroups;
  keyword: string;
  selectedAuthorId: string | null;
  onChooseAuthor: (id: string) => void;
  onOpenExternal: (url: string) => void;
}) {
  const { s } = useTranslation();
  const filteredCommunity = useMemo(
    () => groups.community.filter((c) => matchesCreatorQuery(c, keyword)),
    [groups.community, keyword],
  );
  const filteredMaintainers = useMemo(
    () => groups.maintainers.filter((c) => matchesCreatorQuery(c, keyword)),
    [groups.maintainers, keyword],
  );

  if (filteredCommunity.length === 0 && filteredMaintainers.length === 0) {
    return (
      <div className="rounded-2xl bg-[var(--md-sys-color-surface-variant)]/55 py-10 text-center text-[13px] text-[var(--studio-text-muted)] dark:bg-white/[0.04]">
        {s.hostThemeLeaderboardEmptySearch}
      </div>
    );
  }

  const showPodium = !keyword && filteredCommunity.length > 0;
  const champion = showPodium ? filteredCommunity[0] : undefined;
  const runnersUp = showPodium ? filteredCommunity.slice(1, 3) : [];
  const listCommunity = showPodium ? filteredCommunity.slice(3) : filteredCommunity;

  return (
    <>
      {filteredCommunity.length > 0 && (
        <section className="space-y-2.5">
          <div className="flex items-center justify-between px-1 text-[12px] font-medium text-[var(--studio-text-secondary)]">
            <span>{s.hostThemeLeaderboardCommunitySection}</span>
            <span className="tabular-nums text-[var(--studio-text-muted)]">{filteredCommunity.length}</span>
          </div>
          {champion && (
            <LeaderboardPodiumTile
              contributor={champion}
              featured
              active={selectedAuthorId === champion.id}
              onSelect={() => onChooseAuthor(champion.id)}
              onOpenExternal={onOpenExternal}
            />
          )}
          {runnersUp.length > 0 && (
            <div className={clsx('grid gap-2.5', runnersUp.length === 1 ? 'grid-cols-1' : 'grid-cols-1 sm:grid-cols-2')}>
              {runnersUp.map((c) => (
                <LeaderboardPodiumTile
                  key={c.id}
                  contributor={c}
                  active={selectedAuthorId === c.id}
                  onSelect={() => onChooseAuthor(c.id)}
                  onOpenExternal={onOpenExternal}
                />
              ))}
            </div>
          )}
          {listCommunity.length > 0 && (
            <div className="divide-y divide-[var(--md-sys-color-outline-variant)]/45 pt-0.5">
              {listCommunity.map((c) => (
                <LeaderboardTableRow
                  key={c.id}
                  contributor={c}
                  active={selectedAuthorId === c.id}
                  onSelect={() => onChooseAuthor(c.id)}
                  onOpenExternal={onOpenExternal}
                />
              ))}
            </div>
          )}
        </section>
      )}

      {filteredMaintainers.length > 0 && (
        <section className="space-y-1.5">
          <div className="flex items-center justify-between px-1 text-[12px] font-medium text-[var(--studio-text-secondary)]">
            <span>{s.hostThemeLeaderboardMaintainerSection}</span>
            <span className="tabular-nums text-[var(--studio-text-muted)]">{filteredMaintainers.length}</span>
          </div>
          <div className="divide-y divide-[var(--md-sys-color-outline-variant)]/45">
            {filteredMaintainers.map((m) => (
              <LeaderboardTableRow
                key={m.id}
                contributor={m}
                active={selectedAuthorId === m.id}
                maintainer
                onSelect={() => onChooseAuthor(m.id)}
                onOpenExternal={onOpenExternal}
              />
            ))}
          </div>
        </section>
      )}
    </>
  );
}

function useScrollBottomHint(depKey: string) {
  const anchorRef = useRef<HTMLDivElement | null>(null);
  const [hasMoreBelow, setHasMoreBelow] = useState(false);

  useEffect(() => {
    const scroller = anchorRef.current?.parentElement;
    if (!scroller) return;
    const sync = () => {
      const remaining = scroller.scrollHeight - scroller.scrollTop - scroller.clientHeight;
      setHasMoreBelow(remaining > 8);
    };
    sync();
    scroller.addEventListener('scroll', sync, { passive: true });
    const ro = new ResizeObserver(sync);
    ro.observe(scroller);
    if (anchorRef.current) ro.observe(anchorRef.current);
    return () => {
      scroller.removeEventListener('scroll', sync);
      ro.disconnect();
    };
  }, [depKey]);

  return { anchorRef, hasMoreBelow };
}

/** 完整创作者榜弹窗：冠军通栏领衔 + 亚季军面块 + 极细分隔列表 + 维护者分区，零嵌套框线。 */
export const CreatorLeaderboardDialog: React.FC<CreatorLeaderboardDialogProps> = ({
  contributors,
  selectedAuthorId,
  submitUrl,
  onSelectAuthor,
  onOpenExternal,
  onDismiss,
}) => {
  const { s, t } = useTranslation();
  const [query, setQuery] = useState('');
  const groups = useMemo(() => partitionCreatorLeaderboard(contributors), [contributors]);
  const totalThemes = useMemo(
    () => contributors.reduce((acc, c) => acc + Math.max(0, c.theme_count || 0), 0),
    [contributors],
  );
  const subtitle = groups.maintainers.length > 0
    ? t('hostThemeLeaderboardModalSubtitle', {
        creators: String(groups.community.length),
        maintainers: String(groups.maintainers.length),
        themes: String(totalThemes),
      })
    : t('hostThemeLeaderboardModalCommunityOnly', {
        creators: String(groups.community.length),
        themes: String(totalThemes),
      });
  const { anchorRef, hasMoreBelow } = useScrollBottomHint(`${groups.totalCount}:${query}`);

  const handleChooseAuthor = (id: string) => {
    onSelectAuthor(selectedAuthorId === id ? null : id);
    onDismiss();
  };

  return (
    <StudioDialogScaffold
      title={s.hostThemeLeaderboardTitle}
      subtitle={subtitle}
      icon={<Trophy size={17} />}
      maxWidth={640}
      maxHeight="84vh"
      onDismiss={onDismiss}
      actionsClassName="justify-between border-t border-[var(--md-sys-color-outline-variant)]/45 pt-3.5 pb-5"
      actions={
        <>
          <span className="text-[12px] text-[var(--studio-text-muted)]">{s.hostThemeLeaderboardFooterHint}</span>
          <div className="flex shrink-0 items-center gap-2">
            {selectedAuthorId && (
              <StudioButton
                size="xs"
                variant="text"
                icon={<X size={12} />}
                onClick={() => {
                  onSelectAuthor(null);
                  onDismiss();
                }}
              >
                {s.hostThemeLeaderboardClearFilter}
              </StudioButton>
            )}
            <StudioButton size="xs" variant="primary" onClick={() => onOpenExternal(submitUrl)}>
              <span>{s.hostThemeLeaderboardJoin}</span>
              <ArrowUpRight size={13} className="shrink-0" />
            </StudioButton>
          </div>
        </>
      }
    >
      <div ref={anchorRef} className="relative space-y-5 pb-2">
        {groups.totalCount >= 8 && (
          <SearchField
            value={query}
            placeholder={s.hostThemeLeaderboardSearchPlaceholder}
            clearLabel={s.hostThemeClearFilterBtn}
            onChange={setQuery}
          />
        )}
        <LeaderboardDialogSections
          groups={groups}
          keyword={query.trim().toLowerCase()}
          selectedAuthorId={selectedAuthorId}
          onChooseAuthor={handleChooseAuthor}
          onOpenExternal={onOpenExternal}
        />
        {hasMoreBelow && (
          <div
            aria-hidden="true"
            className="pointer-events-none sticky -bottom-2 -mx-2 flex h-10 items-end justify-center pb-1"
            style={{
              background:
                'linear-gradient(180deg, transparent 0%, color-mix(in srgb, var(--md-sys-color-surface-container-high) 92%, transparent) 85%, var(--md-sys-color-surface-container-high) 100%)',
            }}
          >
            <span className="h-1 w-8 rounded-full bg-[var(--md-sys-color-outline-variant)]/75" />
          </div>
        )}
      </div>
    </StudioDialogScaffold>
  );
};
