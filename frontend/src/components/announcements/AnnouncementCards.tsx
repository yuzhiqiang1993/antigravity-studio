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

interface AnnouncementCardProps {
  item: StudioAnnouncement;
  kind: AnnouncementCardKind;
  isUnread: boolean;
  isRefreshingQuotas: boolean;
  onActivateItem: (item: StudioAnnouncement, targetUrl?: string) => void;
  onOpenExternalOnly: (url: string) => void;
  onRefreshQuotas: (item: StudioAnnouncement) => void;
}

export const AnnouncementCard: React.FC<AnnouncementCardProps> = (props) => {
  if (props.kind === 'gemini_reset') return <GeminiResetCard {...props} />;
  if (props.kind === 'x_post') return <XPostCard {...props} />;
  return <StandardNoticeCard {...props} />;
};

const UnreadRedDot: React.FC<{ visible: boolean; topClass?: string }> = ({ visible, topClass = 'top-[19px]' }) => {
  const { s } = useTranslation();
  if (!visible) return null;
  return (
    <span
      aria-label={s.announcementUnread}
      className={clsx(
        'pointer-events-none absolute left-[9px] h-[6px] w-[6px] rounded-full bg-rose-600 dark:bg-rose-400',
        topClass,
      )}
    />
  );
};

const ActionLabelLink: React.FC<{
  label: string;
  url: string;
  onClick?: (e: React.MouseEvent) => void;
}> = ({ label, url, onClick }) => {
  const isDeep = Boolean(parseStudioDeepLink(url));
  return (
    <span
      onClick={onClick}
      className="inline-flex min-w-0 max-w-full items-center gap-1 wrap-anywhere text-xs font-semibold text-[var(--studio-text-accent)] hover:underline"
    >
      <span>{label}</span>
      {isDeep ? <ArrowRight size={12} className="shrink-0" /> : <ExternalLink size={11} className="shrink-0" />}
    </span>
  );
};

const ResetCardFooter: React.FC<{
  item: StudioAnnouncement;
  avgDays?: number;
  attrText: string;
  attrURL: string;
  targetURL: string;
  ctaLabel: string;
  showRefreshQuota: boolean;
  isRefreshingQuotas: boolean;
  onActivateItem: (item: StudioAnnouncement, targetUrl?: string) => void;
  onOpenExternalOnly: (url: string) => void;
  onRefreshQuotas: (item: StudioAnnouncement) => void;
}> = ({
  item,
  avgDays,
  attrText,
  attrURL,
  targetURL,
  ctaLabel,
  showRefreshQuota,
  isRefreshingQuotas,
  onActivateItem,
  onOpenExternalOnly,
  onRefreshQuotas,
}) => {
  const { s, t, language } = useTranslation();
  const hasAvg = typeof avgDays === 'number' && avgDays > 0;
  const hasLeft = hasAvg || Boolean(attrText);
  const hasRight = Boolean(targetURL) || showRefreshQuota;
  if (!hasLeft && !hasRight) return null;

  return (
    <div className="flex flex-wrap items-center justify-between gap-2 border-t border-[var(--md-sys-color-outline-variant)]/45 pt-2">
      <div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1 text-xs text-[var(--studio-text-tertiary)]">
        {hasAvg && <span>{t('announcementResetAvgInterval', { days: avgDays.toLocaleString(language), rawCount: avgDays })}</span>}
        {hasAvg && attrText && <span>·</span>}
        {attrText && (
          attrURL ? (
            <button
              type="button"
              onClick={(e) => {
                e.stopPropagation();
                onOpenExternalOnly(attrURL);
              }}
              className="cursor-pointer font-medium text-[var(--studio-text-accent)] hover:underline"
            >
              {attrText}
            </button>
          ) : (
            <span>{attrText}</span>
          )
        )}
      </div>

      {hasRight && (
        <div className="flex flex-wrap items-center gap-2.5">
          {targetURL && (
            <button
              type="button"
              onClick={(e) => {
                e.stopPropagation();
                onActivateItem(item, targetURL);
              }}
              className="cursor-pointer"
            >
              <ActionLabelLink label={ctaLabel} url={targetURL} />
            </button>
          )}
          {showRefreshQuota && (
            <button
              type="button"
              disabled={isRefreshingQuotas}
              onClick={(e) => {
                e.stopPropagation();
                onRefreshQuotas(item);
              }}
              className="inline-flex h-7 shrink-0 cursor-pointer items-center gap-1.5 rounded-lg bg-[var(--md-sys-color-primary)] px-2.5 text-xs font-medium text-[var(--md-sys-color-on-primary)] transition-opacity hover:opacity-90 disabled:cursor-not-allowed disabled:opacity-60"
            >
              <RefreshCw size={12} className={isRefreshingQuotas ? 'animate-spin' : undefined} />
              <span>{isRefreshingQuotas ? s.announcementResetRefreshingBtn : s.announcementResetRefreshBtn}</span>
            </button>
          )}
        </div>
      )}
    </div>
  );
};

const GeminiResetCard: React.FC<AnnouncementCardProps> = ({
  item,
  isUnread,
  isRefreshingQuotas,
  onActivateItem,
  onOpenExternalOnly,
  onRefreshQuotas,
}) => {
  const { s, t, language } = useTranslation();
  const payload = item.payload;
  const isScheduled = payload?.event_kind === 'scheduled';
  const eventTs = payload?.scheduled_for || payload?.event_at || item.updated_at;
  const relTime = formatAnnouncementRelativeTime(eventTs, {
    justNow: s.announcementTimeJustNow,
    minutesAgo: (n) => t('announcementTimeMinutesAgo', { n }),
    hoursAgo: (n) => t('announcementTimeHoursAgo', { n }),
    daysAgo: (n) => t('announcementTimeDaysAgo', { n }),
  }, language);
  const shortTime = formatShortDateTime(eventTs, language);
  const timeDisplay = relTime && shortTime && relTime !== shortTime ? `${relTime} · ${shortTime}` : relTime || shortTime;
  const labelText = isScheduled ? s.announcementBadgeScheduled : s.announcementBadgeReset;
  const attrText = payload?.attribution_text?.trim() || '';
  const attrURL = payload?.attribution_url?.trim() || '';
  const targetURL = item.action_url?.trim() || '';
  const ctaLabel = item.action_label?.trim() || s.announcementOpenAction;
  const showRefreshQuota = payload?.show_refresh_quota === true;

  return (
    <article
      onClick={() => onActivateItem(item, targetURL || undefined)}
      className={clsx(
        'relative flex cursor-pointer flex-col wrap-anywhere gap-2 rounded-[14px] border py-3.5 pr-4 pl-[22px] transition-colors duration-150',
        isUnread
          ? 'border-[color-mix(in_srgb,var(--md-sys-color-primary)_32%,var(--md-sys-color-outline-variant))] bg-[color-mix(in_srgb,var(--md-sys-color-primary-container)_42%,var(--md-sys-color-surface-container-low))] hover:border-[var(--md-sys-color-primary)]/60'
          : 'border-[var(--md-sys-color-outline-variant)]/70 bg-[var(--md-sys-color-surface)] hover:border-[var(--md-sys-color-primary)]/40',
      )}
    >
      <UnreadRedDot visible={isUnread} />
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex min-w-0 items-center gap-2">
          <span className="shrink-0 text-xs font-semibold" style={{ color: 'var(--studio-text-success)' }}>
            {labelText}
          </span>
          <h4 className={clsx('text-sm', isUnread ? 'font-semibold text-[var(--studio-text-primary)]' : 'font-medium text-[var(--studio-text-secondary)]')}>
            {item.title}
          </h4>
        </div>
        {timeDisplay && <span className="shrink-0 text-xs text-[var(--studio-text-tertiary)]">{timeDisplay}</span>}
      </div>

      <p className="whitespace-pre-line text-[13px] leading-relaxed text-[var(--studio-text-secondary)]">{item.body}</p>

      <ResetCardFooter
        item={item}
        avgDays={payload?.avg_interval_days}
        attrText={attrText}
        attrURL={attrURL}
        targetURL={targetURL}
        ctaLabel={ctaLabel}
        showRefreshQuota={showRefreshQuota}
        isRefreshingQuotas={isRefreshingQuotas}
        onActivateItem={onActivateItem}
        onOpenExternalOnly={onOpenExternalOnly}
        onRefreshQuotas={onRefreshQuotas}
      />
    </article>
  );
};

const XPostMediaGrid: React.FC<{ urls: readonly string[] }> = ({ urls }) => {
  const [broken, setBroken] = useState<Record<string, boolean>>({});
  const visible = urls.filter((u) => u && !broken[u]).slice(0, 4);
  if (visible.length === 0) return null;
  return (
    <div className={clsx('grid gap-2', visible.length === 1 ? 'grid-cols-1' : 'grid-cols-2')}>
      {visible.map((url) => (
        <div key={url} className="overflow-hidden rounded-xl border border-[var(--md-sys-color-outline-variant)]/60 bg-[var(--md-sys-color-surface)]">
          <img
            src={url}
            alt=""
            loading="lazy"
            onError={() => setBroken((prev) => ({ ...prev, [url]: true }))}
            className={clsx('w-full object-cover', visible.length === 1 ? 'max-h-52' : 'h-32')}
          />
        </div>
      ))}
    </div>
  );
};

const XPostCard: React.FC<AnnouncementCardProps> = ({ item, isUnread, onActivateItem }) => {
  const { s, language } = useTranslation();
  const payload = item.payload;
  const postURL = item.action_url?.trim() || '';
  const timeText = formatShortDateTime(payload?.published_at || item.updated_at, language);
  const ctaLabel = item.action_label?.trim() || s.announcementOpenAction;
  const segments = splitHashtagSegments(item.body);

  return (
    <article
      onClick={() => onActivateItem(item, postURL || undefined)}
      className={clsx(
        'relative flex cursor-pointer flex-col wrap-anywhere gap-2 rounded-[14px] border py-3.5 pr-4 pl-[22px] transition-colors duration-150',
        isUnread
          ? 'border-transparent bg-[var(--md-sys-color-surface-container-low)] hover:border-[var(--md-sys-color-primary)]/40'
          : 'border-[var(--md-sys-color-outline-variant)]/70 bg-[var(--md-sys-color-surface)] hover:border-[var(--md-sys-color-primary)]/40',
      )}
    >
      <UnreadRedDot visible={isUnread} />
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex min-w-0 flex-wrap items-center gap-2">
          <span aria-hidden="true" className="shrink-0 text-xs font-bold text-[var(--studio-text-secondary)]">𝕏</span>
          <h4 className={clsx('text-sm', isUnread ? 'font-semibold text-[var(--studio-text-primary)]' : 'font-medium text-[var(--studio-text-secondary)]')}>
            {item.title}
          </h4>
          {timeText && <span className="shrink-0 text-xs text-[var(--studio-text-tertiary)]">{timeText}</span>}
        </div>
        {postURL && <ActionLabelLink label={ctaLabel} url={postURL} />}
      </div>

      <p className="whitespace-pre-line text-[13px] leading-relaxed text-[var(--studio-text-primary)]">
        {segments.map((seg, idx) =>
          seg.isTag ? (
            <span key={idx} className="font-medium text-[var(--studio-text-accent)]">{seg.text}</span>
          ) : (
            <React.Fragment key={idx}>{seg.text}</React.Fragment>
          ),
        )}
      </p>

      <XPostMediaGrid urls={payload?.media_urls ?? []} />
    </article>
  );
};

const StandardNoticeCard: React.FC<AnnouncementCardProps> = ({ item, kind, isUnread, onActivateItem }) => {
  const { s, language } = useTranslation();
  const [coverBroken, setCoverBroken] = useState(false);
  const coverURL = kind === 'release' && !coverBroken ? item.payload?.cover_image_url : '';
  const highlights = kind === 'release' ? (item.payload?.highlights ?? []).filter(Boolean) : [];
  const timeText = formatShortDateTime(item.updated_at, language);
  const targetURL = item.action_url || '';
  const ctaLabel = item.action_label?.trim() || s.announcementOpenAction;
  const tag = resolveNoticeTag(item, kind, s);

  const isImportant = item.level === 'important';

  return (
    <article
      onClick={() => onActivateItem(item, targetURL || undefined)}
      className={clsx(
        'relative flex cursor-pointer flex-col wrap-anywhere gap-2.5 rounded-[14px] border py-3.5 pr-4 pl-[22px] transition-colors duration-150',
        isUnread && isImportant
          ? 'border-rose-500/35 bg-rose-500/[0.06] hover:border-rose-500/55 dark:border-rose-400/35 dark:bg-rose-400/[0.08]'
          : isUnread
            ? 'border-transparent bg-[var(--md-sys-color-surface-container-low)] hover:border-[var(--md-sys-color-primary)]/40'
            : 'border-[var(--md-sys-color-outline-variant)]/70 bg-[var(--md-sys-color-surface)] hover:border-[var(--md-sys-color-primary)]/40',
      )}
    >
      <UnreadRedDot visible={isUnread} />
      {coverURL && (
        <div className="overflow-hidden rounded-xl border border-[var(--md-sys-color-outline-variant)]/50">
          <img
            src={coverURL}
            alt={item.title}
            loading="lazy"
            onError={() => setCoverBroken(true)}
            className="max-h-40 w-full object-cover"
          />
        </div>
      )}

      <div className="flex flex-wrap items-center justify-between gap-2.5">
        <div className="min-w-0 flex-[1_1_18rem] space-y-1">
          <div className="flex flex-wrap items-center gap-2">
            {tag && <span className="shrink-0 text-xs font-semibold" style={{ color: tag.color }}>{tag.label}</span>}
            <h4 className={clsx('text-sm', isUnread ? 'font-semibold text-[var(--studio-text-primary)]' : 'font-medium text-[var(--studio-text-secondary)]')}>
              {item.title}
            </h4>
            {timeText && <span className="text-xs text-[var(--studio-text-tertiary)]">{timeText}</span>}
          </div>
          <p className="whitespace-pre-line text-xs leading-relaxed text-[var(--studio-text-secondary)]">{item.body}</p>
          {highlights.length > 0 && (
            <ul className="list-disc space-y-0.5 pl-4 pt-0.5 text-xs text-[var(--studio-text-secondary)]">
              {highlights.map((line, idx) => (
                <li key={idx}>{line}</li>
              ))}
            </ul>
          )}
        </div>

        {targetURL && <ActionLabelLink label={ctaLabel} url={targetURL} />}
      </div>
    </article>
  );
};

function resolveNoticeTag(
  item: StudioAnnouncement,
  kind: AnnouncementCardKind,
  s: ReturnType<typeof useTranslation>['s'],
): { label: string; color: string } | null {
  if (item.level === 'important') return { label: s.announcementBadgeImportant, color: 'var(--studio-text-error)' };
  if (item.level === 'warning') return { label: s.announcementBadgeWarning, color: 'var(--studio-text-warning)' };
  if (item.pinned) return { label: s.announcementBadgePinned, color: 'var(--studio-text-warning)' };
  if (kind === 'release') return { label: s.announcementBadgeRelease, color: 'var(--studio-text-accent)' };
  return null;
}
