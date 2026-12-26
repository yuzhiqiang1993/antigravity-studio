import { ArrowUpRight, Bookmark, ThumbsUp } from 'lucide-react';
import { StudioButton } from '../../../components/ui/StudioButton';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import { StudioIconButton } from '../../../components/ui/StudioIconButton';
import { themeAuthorKey, themeMarkKey, type ThemeMark } from '../../../domain/theme/gallery';
import { useTranslation } from '../../../i18n';
import { notify } from '../../../stores/useNotificationStore';
import { useThemeWorkbenchStore } from '../../../stores/useThemeWorkbenchStore';
import type { CommunityThemeItem, ThemePackSummary, ThemeReactionCounts } from '../../../types';
import { AuthorAvatar, CreatorRankBadge, formatCompactCount, resolveThemeAuthorIdentity } from './AuthorAvatar';

function ThemeMarkButtons({ themeKey, counts }: { themeKey: string; counts?: ThemeReactionCounts }) {
  const { s, t, language } = useTranslation();
  const flags = useThemeWorkbenchStore((st) => st.themeMarks[themeKey]);
  const toggle = useThemeWorkbenchStore((st) => st.toggleThemeMark);

  const button = (mark: ThemeMark) => {
    const liked = mark === 'liked';
    const Icon = liked ? ThumbsUp : Bookmark;
    const active = Boolean(flags?.[mark]);
    const pending = flags?.sync?.[mark] === 'pending';
    const count = liked ? counts?.likes : counts?.favorites;
    const action = liked
      ? active ? s.hostThemeUnlike : s.hostThemeLike
      : active ? s.hostThemeUnsave : s.hostThemeSave;
    const total = count === undefined ? '' : t(liked ? 'hostThemeLikeCount' : 'hostThemeFavoriteCount', {
      count: count.toLocaleString(language), rawCount: count,
    });
    const localOnly = count === undefined || (active && !flags?.sync?.[mark]);
    const status = pending ? s.hostThemeMarkPending : localOnly ? s.hostThemeMarkLocal : '';
    const label = [action, total, status].filter(Boolean).join(' · ');
    return (
      <StudioTooltip text={label}>
        <StudioButton
          size="xs"
          variant={active ? 'tonal' : 'text'}
          aria-pressed={active}
          aria-label={label}
          className={`min-w-[26px] px-1.5 tabular-nums ${active ? '' : 'text-[var(--studio-text-secondary)]'}`}
          icon={<Icon size={14} fill={active ? 'currentColor' : 'none'} />}
          onClick={() => {
            if (!toggle(themeKey, mark)) notify.error(s.hostThemeMarkSaveFailed);
          }}
        >
          {count !== undefined && formatCompactCount(count)}
          {pending && <span className="absolute top-0.5 right-0.5 size-1 rounded-full bg-amber-500" />}
        </StudioButton>
      </StudioTooltip>
    );
  };

  return (
    <div className="ml-auto flex shrink-0 items-center gap-0.5">
      {button('liked')}
      {button('saved')}
    </div>
  );
}

interface ThemeAuthorRowProps {
  theme: ThemePackSummary | CommunityThemeItem;
  community?: CommunityThemeItem;
  onOpenExternal?: (url: string) => void;
  onFilterByAuthor?: (authorId: string) => void;
}

export function ThemeAuthorRow({ theme, community, onOpenExternal, onFilterByAuthor }: ThemeAuthorRowProps) {
  const { s } = useTranslation();
  const item = 'id' in theme ? theme : community;
  const author = resolveThemeAuthorIdentity({
    authorName: theme.author_name || item?.author_name,
    authorGithub: item?.author_github,
    authorUrl: theme.author_url || item?.author_url,
    authorAvatar: item?.author_avatar,
    repository: theme.repository || item?.repository,
    uid: theme.uid || item?.uid,
  });
  const openProfile = author.profileUrl && onOpenExternal ? () => onOpenExternal(author.profileUrl) : undefined;
  const filter = item && onFilterByAuthor ? () => onFilterByAuthor(themeAuthorKey(item)) : undefined;
  const identity = author.displayName && (
    <>
      <AuthorAvatar name={author.githubHandle || author.displayName} avatarUrl={author.avatarUrl} size="xs" />
      <span className="truncate font-mono text-[11.5px] font-medium">{author.displayName}</span>
    </>
  );

  return (
    <div className="flex min-h-8 items-center gap-1.5 rounded-xl bg-[var(--md-sys-color-surface-container-low)]/70 py-0.5 pr-1.5 pl-2.5 text-[var(--studio-text-primary)]">
      {identity && (filter || openProfile ? (
        <button type="button" onClick={filter ?? openProfile}
          title={filter ? s.hostThemeFilterByAuthorHint : s.hostThemeOpenAuthorProfile}
          className="flex min-w-0 cursor-pointer items-center gap-1.5 py-1 hover:text-[var(--studio-text-accent)] hover:underline">
          {identity}
          {!filter && <ArrowUpRight size={12} className="shrink-0" />}
        </button>
      ) : <span className="flex min-w-0 items-center gap-1.5">{identity}</span>)}
      {'id' in theme && <CreatorRankBadge rank={theme.author_rank} compact />}
      {filter && openProfile && (
        <span className="inline-flex shrink-0">
          <StudioIconButton size="xs" icon={<ArrowUpRight size={13} />} tooltip={s.hostThemeOpenAuthorProfile} onClick={openProfile} />
        </span>
      )}
      <ThemeMarkButtons themeKey={themeMarkKey(item ?? theme)} counts={item?.reactions} />
    </div>
  );
}
