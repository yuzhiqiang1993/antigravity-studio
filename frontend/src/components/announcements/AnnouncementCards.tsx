import React, { useState } from 'react';
import { clsx } from 'clsx';
import { ArrowRight, ExternalLink, RefreshCw } from 'lucide-react';
import type { StudioAnnouncement } from '../../types/ipc';
import { useTranslation } from '../../i18n';
import {
  formatAnnouncementRelativeTime,
  formatShortDateTime,
  parseStudioDeepLink,
  splitHashtagSegments,
  type AnnouncementCardKind,
} from '../../domain/announcements/announcementLogic';

interface SharedCardHandlers {
  onOpenLink: (url: string) => void;
  onRefreshQuotas: () => void;
  isRefreshingQuotas: boolean;
}

interface AnnouncementCardProps extends SharedCardHandlers {
  item: StudioAnnouncement;
  kind: AnnouncementCardKind;
  isHistoricalSummary: boolean;
  isUnread: boolean;
}

export const AnnouncementCard: React.FC<AnnouncementCardProps> = ({
  item,
  kind,
  isHistoricalSummary,
  isUnread,
  onOpenLink,
  onRefreshQuotas,
  isRefreshingQuotas,
}) => {
  if (kind === 'gemini_reset') {
    return (
      <GeminiResetCard
        item={item}
        isHistoricalSummary={isHistoricalSummary}
        onOpenLink={onOpenLink}
        onRefreshQuotas={onRefreshQuotas}
        isRefreshingQuotas={isRefreshingQuotas}
      />
    );
  }
  if (kind === 'x_post') {
    return <XPostCard item={item} isUnread={isUnread} onOpenLink={onOpenLink} />;
  }
  return <StandardNoticeCard item={item} kind={kind} isUnread={isUnread} onOpenLink={onOpenLink} />;
};

const ResetCardFooter: React.FC<{
  avgDays?: number;
  attrURL: string;
  sourceURL?: string;
  isRefreshingQuotas: boolean;
  onOpenLink: (url: string) => void;
  onRefreshQuotas: () => void;
}> = ({ avgDays, attrURL, sourceURL, isRefreshingQuotas, onOpenLink, onRefreshQuotas }) => {
  const { s, t } = useTranslation();
  return (
    <div className="flex flex-wrap items-center justify-between gap-2.5 border-t border-[var(--md-sys-color-outline-variant)]/45 pt-2.5">
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-[var(--studio-text-tertiary)]">
        <span>{s.announcementResetScopeHint}</span>
        {avgDays !== undefined && avgDays > 0 && (
          <span>{t('announcementResetAvgInterval', { days: avgDays })}</span>
        )}
        <span className="inline-flex items-center gap-1.5">
          <span>Data from</span>
          <button
            type="button"
            onClick={() => onOpenLink(attrURL)}
            className="cursor-pointer font-medium text-[var(--studio-text-accent)] hover:underline"
          >
            Gemini Resets
          </button>
          {sourceURL && (
            <>
              <span>·</span>
              <button
                type="button"
                onClick={() => onOpenLink(sourceURL)}
                className="inline-flex cursor-pointer items-center gap-0.5 font-medium text-[var(--studio-text-accent)] hover:underline"
              >
                <span>{s.announcementViewSourcePost}</span>
                <ExternalLink size={11} />
              </button>
            </>
          )}
        </span>
      </div>

      <button
        type="button"
        disabled={isRefreshingQuotas}
        onClick={onRefreshQuotas}
        className="inline-flex h-[30px] shrink-0 cursor-pointer items-center gap-1.5 rounded-lg bg-[var(--md-sys-color-primary)] px-3 text-xs font-medium text-[var(--md-sys-color-on-primary)] transition-opacity hover:opacity-90 disabled:cursor-not-allowed disabled:opacity-60"
      >
        <RefreshCw size={12} className={isRefreshingQuotas ? 'animate-spin' : undefined} />
        <span>{isRefreshingQuotas ? s.announcementResetRefreshingBtn : s.announcementResetRefreshBtn}</span>
      </button>
    </div>
  );
};

const GeminiResetCard: React.FC<{
  item: StudioAnnouncement;
  isHistoricalSummary: boolean;
  onOpenLink: (url: string) => void;
  onRefreshQuotas: () => void;
  isRefreshingQuotas: boolean;
}> = ({ item, isHistoricalSummary, onOpenLink, onRefreshQuotas, isRefreshingQuotas }) => {
  const { s, t } = useTranslation();
  const payload = item.payload;
  const isScheduled = payload?.event_kind === 'scheduled';
  const eventTs = payload?.scheduled_for || payload?.event_at || item.updated_at;
  const relTime = formatAnnouncementRelativeTime(eventTs, {
    justNow: s.announcementTimeJustNow,
    minutesAgo: (n) => t('announcementTimeMinutesAgo', { n }),
    hoursAgo: (n) => t('announcementTimeHoursAgo', { n }),
    daysAgo: (n) => t('announcementTimeDaysAgo', { n }),
  });
  const shortTime = formatShortDateTime(eventTs);
  const timeDisplay = relTime && shortTime && relTime !== shortTime ? `${relTime} · ${shortTime}` : relTime || shortTime;
  const badgeLabel = isScheduled
    ? s.announcementBadgeScheduled
    : isHistoricalSummary
      ? s.announcementBadgeResetHistory
      : s.announcementBadgeReset;

  return (
    <article
      className={clsx(
        'flex flex-col gap-2.5 rounded-[14px] border p-4',
        isHistoricalSummary
          ? 'border-[var(--md-sys-color-outline-variant)]/70 bg-[var(--md-sys-color-surface-container-low)]'
          : 'border-[color-mix(in_srgb,var(--md-sys-color-primary)_30%,var(--md-sys-color-outline-variant))] bg-[color-mix(in_srgb,var(--md-sys-color-primary-container)_42%,var(--md-sys-color-surface-container-low))]',
      )}
    >
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex min-w-0 items-center gap-2">
          <span
            className="shrink-0 rounded-md px-2 py-0.5 text-xs font-medium"
            style={{
              backgroundColor: isHistoricalSummary ? 'var(--studio-badge-neutral-bg)' : 'var(--studio-badge-success-bg)',
              color: isHistoricalSummary ? 'var(--studio-badge-neutral-fg)' : 'var(--studio-badge-success-fg)',
            }}
          >
            {badgeLabel}
          </span>
          <h4 className="truncate text-sm font-semibold text-[var(--studio-text-primary)]">{item.title}</h4>
        </div>
        {timeDisplay && <span className="shrink-0 text-xs text-[var(--studio-text-tertiary)]">{timeDisplay}</span>}
      </div>

      <p className="whitespace-pre-line text-[13px] leading-relaxed text-[var(--studio-text-secondary)]">{item.body}</p>

      <ResetCardFooter
        avgDays={payload?.avg_interval_days}
        attrURL={payload?.attribution_url || item.action_url || 'https://gemini-resets.com/'}
        sourceURL={payload?.source_url}
        isRefreshingQuotas={isRefreshingQuotas}
        onOpenLink={onOpenLink}
        onRefreshQuotas={onRefreshQuotas}
      />
    </article>
  );
};

const XPostHeader: React.FC<{
  authorName: string;
  authorHandle: string;
  avatarURL?: string;
  timeText: string;
  isUnread: boolean;
  badgeText: string;
}> = ({ authorName, authorHandle, avatarURL, timeText, isUnread, badgeText }) => {
  const [avatarBroken, setAvatarBroken] = useState(false);
  return (
    <div className="flex items-center justify-between gap-2.5">
      <div className="flex min-w-0 items-center gap-2.5">
        {avatarURL && !avatarBroken ? (
          <img
            src={avatarURL}
            alt={authorName}
            onError={() => setAvatarBroken(true)}
            className="h-9 w-9 shrink-0 rounded-full border border-[var(--md-sys-color-outline-variant)]/60 object-cover"
          />
        ) : (
          <div
            aria-hidden="true"
            className="flex h-9 w-9 shrink-0 items-center justify-center rounded-full text-sm font-semibold text-white"
            style={{ background: 'linear-gradient(135deg, var(--md-sys-color-primary), var(--md-sys-color-tertiary))' }}
          >
            {authorName.slice(0, 1).toUpperCase()}
          </div>
        )}
        <div className="flex min-w-0 flex-wrap items-center gap-1.5">
          <span className="truncate text-[13px] font-semibold text-[var(--studio-text-primary)]">{authorName}</span>
          {authorHandle && <span className="truncate text-xs text-[var(--studio-text-tertiary)]">{authorHandle}</span>}
          {timeText && <span className="text-xs text-[var(--studio-text-tertiary)]">· {timeText}</span>}
          {isUnread && <span aria-hidden="true" className="h-1.5 w-1.5 rounded-full bg-[var(--md-sys-color-primary)]" />}
        </div>
      </div>

      <span className="inline-flex shrink-0 items-center gap-1 rounded-md bg-[var(--md-sys-color-surface-container-highest)]/70 px-2 py-0.5 text-xs text-[var(--studio-text-secondary)]">
        <span aria-hidden="true" className="font-bold">𝕏</span>
        <span>{badgeText}</span>
      </span>
    </div>
  );
};

const XPostMediaGrid: React.FC<{ urls: readonly string[]; postURL: string; onOpenLink: (url: string) => void }> = ({
  urls,
  postURL,
  onOpenLink,
}) => {
  const [broken, setBroken] = useState<Record<string, boolean>>({});
  const visible = urls.filter((u) => u && !broken[u]).slice(0, 4);
  if (visible.length === 0) return null;
  return (
    <div className={clsx('grid gap-2', visible.length === 1 ? 'grid-cols-1' : 'grid-cols-2')}>
      {visible.map((url) => (
        <button
          key={url}
          type="button"
          onClick={() => postURL && onOpenLink(postURL)}
          className="group overflow-hidden rounded-xl border border-[var(--md-sys-color-outline-variant)]/60 bg-[var(--md-sys-color-surface)] text-left"
        >
          <img
            src={url}
            alt=""
            loading="lazy"
            onError={() => setBroken((prev) => ({ ...prev, [url]: true }))}
            className={clsx(
              'w-full object-cover transition-transform duration-200 group-hover:scale-[1.01]',
              visible.length === 1 ? 'max-h-56' : 'h-32',
            )}
          />
        </button>
      ))}
    </div>
  );
};

const XPostCard: React.FC<{
  item: StudioAnnouncement;
  isUnread: boolean;
  onOpenLink: (url: string) => void;
}> = ({ item, isUnread, onOpenLink }) => {
  const { s } = useTranslation();
  const payload = item.payload;
  const postURL = payload?.tweet_url || item.action_url || '';
  const segments = splitHashtagSegments(item.body);

  return (
    <article className="flex flex-col gap-2.5 rounded-[14px] bg-[var(--md-sys-color-surface-container-low)] p-4">
      <XPostHeader
        authorName={payload?.author_name || item.title}
        authorHandle={payload?.author_handle || ''}
        avatarURL={payload?.author_avatar}
        timeText={formatShortDateTime(payload?.published_at || item.updated_at)}
        isUnread={isUnread}
        badgeText={s.announcementBadgeXPost}
      />

      <p className="whitespace-pre-line text-[13px] leading-relaxed text-[var(--studio-text-primary)]">
        {segments.map((seg, idx) =>
          seg.isTag ? (
            <span key={idx} className="font-medium text-[var(--studio-text-accent)]">{seg.text}</span>
          ) : (
            <React.Fragment key={idx}>{seg.text}</React.Fragment>
          ),
        )}
      </p>

      <XPostMediaGrid urls={payload?.media_urls ?? []} postURL={postURL} onOpenLink={onOpenLink} />

      <div className="flex flex-wrap items-center justify-between gap-2 pt-0.5 text-xs text-[var(--studio-text-tertiary)]">
        <span>{s.announcementXFooterHint}</span>
        {postURL && (
          <button
            type="button"
            onClick={() => onOpenLink(postURL)}
            className="inline-flex cursor-pointer items-center gap-1 font-medium text-[var(--studio-text-accent)] hover:underline"
          >
            <span>{item.action_label || s.announcementViewOnX}</span>
            <ExternalLink size={12} />
          </button>
        )}
      </div>
    </article>
  );
};

const StandardNoticeCard: React.FC<{
  item: StudioAnnouncement;
  kind: AnnouncementCardKind;
  isUnread: boolean;
  onOpenLink: (url: string) => void;
}> = ({ item, kind, isUnread, onOpenLink }) => {
  const { s } = useTranslation();
  const [coverBroken, setCoverBroken] = useState(false);
  const coverURL = kind === 'release' && !coverBroken ? item.payload?.cover_image_url : '';
  const highlights = kind === 'release' ? (item.payload?.highlights ?? []).filter(Boolean) : [];
  const isDeepLink = Boolean(parseStudioDeepLink(item.action_url));
  const timeText = formatShortDateTime(item.updated_at);
  const badge = resolveNoticeBadge(item, kind, s);

  return (
    <article className="flex flex-col gap-3 rounded-[14px] bg-[var(--md-sys-color-surface-container-low)] p-4">
      {coverURL && (
        <div className="overflow-hidden rounded-xl border border-[var(--md-sys-color-outline-variant)]/50">
          <img
            src={coverURL}
            alt={item.title}
            loading="lazy"
            onError={() => setCoverBroken(true)}
            className="max-h-44 w-full object-cover"
          />
        </div>
      )}

      <div className="flex flex-col justify-between gap-3 sm:flex-row sm:items-center">
        <div className="min-w-0 space-y-1">
          <div className="flex flex-wrap items-center gap-2">
            {badge && (
              <span className="rounded-md px-2 py-0.5 text-xs font-medium" style={{ backgroundColor: badge.bg, color: badge.fg }}>
                {badge.label}
              </span>
            )}
            <h4 className="text-sm font-semibold text-[var(--studio-text-primary)]">{item.title}</h4>
            {timeText && <span className="text-xs text-[var(--studio-text-tertiary)]">{timeText}</span>}
            {isUnread && <span aria-hidden="true" className="h-1.5 w-1.5 rounded-full bg-[var(--md-sys-color-primary)]" />}
          </div>
          <p className="whitespace-pre-line text-xs leading-relaxed text-[var(--studio-text-secondary)]">{item.body}</p>
          {highlights.length > 0 && (
            <ul className="list-disc space-y-0.5 pl-4 pt-1 text-xs text-[var(--studio-text-secondary)]">
              {highlights.map((line, idx) => (
                <li key={idx}>{line}</li>
              ))}
            </ul>
          )}
        </div>

        {item.action_url && (
          <button
            type="button"
            onClick={() => onOpenLink(item.action_url!)}
            className="inline-flex h-[30px] shrink-0 cursor-pointer items-center gap-1 rounded-lg border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] px-3 text-xs font-medium text-[var(--studio-text-primary)] transition-colors hover:border-[var(--md-sys-color-primary)] hover:text-[var(--studio-text-accent)]"
          >
            <span>{item.action_label || s.announcementOpenAction}</span>
            {isDeepLink ? <ArrowRight size={12} /> : <ExternalLink size={12} />}
          </button>
        )}
      </div>
    </article>
  );
};

function resolveNoticeBadge(
  item: StudioAnnouncement,
  kind: AnnouncementCardKind,
  s: ReturnType<typeof useTranslation>['s'],
): { label: string; bg: string; fg: string } | null {
  if (item.level === 'important') {
    return { label: s.announcementBadgeImportant, bg: 'var(--studio-badge-error-bg)', fg: 'var(--studio-badge-error-fg)' };
  }
  if (item.level === 'warning') {
    return { label: s.announcementBadgeWarning, bg: 'var(--studio-badge-warning-bg)', fg: 'var(--studio-badge-warning-fg)' };
  }
  if (item.pinned) {
    return { label: s.announcementBadgePinned, bg: 'var(--studio-badge-warning-bg)', fg: 'var(--studio-badge-warning-fg)' };
  }
  if (kind === 'release') {
    return { label: s.announcementBadgeRelease, bg: 'var(--studio-badge-active-bg)', fg: 'var(--studio-badge-active-fg)' };
  }
  return null;
}
