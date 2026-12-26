import React, { useMemo, useState } from 'react';
import { clsx } from 'clsx';
import { ArrowRight, ExternalLink, RefreshCw } from 'lucide-react';
import type { StudioAnnouncement } from '../../types/ipc';
import { useTranslation } from '../../i18n';
import {
  formatAnnouncementRelativeTime,
  formatShortDateTime,
  normalizeAnnouncementKind,
  parseAnnouncementBodyBlocks,
  parseStudioDeepLink,
  resolveAnnouncementTimestamp,
  splitHashtagSegments,
  splitInlineCodeSegments,
  type AnnouncementBodyBlock,
  type AnnouncementCardKind,
} from '../../domain/announcements/announcementLogic';

interface AnnouncementDetailViewProps {
  item: StudioAnnouncement;
  isRefreshingQuotas: boolean;
  compact?: boolean;
  onOpenAction: (url: string) => void;
  onOpenExternalOnly: (url: string) => void;
  onRefreshQuotas: (item: StudioAnnouncement) => void;
}

export function resolveAnnouncementBadge(
  item: StudioAnnouncement,
  kind: AnnouncementCardKind,
  s: ReturnType<typeof useTranslation>['s'],
): { label: string; color: string } | null {
  if (kind === 'gemini_reset') {
    const isScheduled = item.payload?.event_kind === 'scheduled';
    return {
      label: isScheduled ? s.announcementBadgeScheduled : s.announcementBadgeReset,
      color: 'var(--studio-text-success)',
    };
  }
  if (kind === 'x_post') return { label: '𝕏', color: 'var(--studio-text-secondary)' };
  if (item.level === 'important') return { label: s.announcementBadgeImportant, color: 'var(--studio-text-error)' };
  if (item.level === 'warning') return { label: s.announcementBadgeWarning, color: 'var(--studio-text-warning)' };
  if (item.pinned) return { label: s.announcementBadgePinned, color: 'var(--studio-text-warning)' };
  if (kind === 'release') return { label: s.announcementBadgeRelease, color: 'var(--studio-text-accent)' };
  return null;
}

function InlineFormattedText({ text, highlightTags }: { text: string; highlightTags: boolean }) {
  const codeSegments = useMemo(() => splitInlineCodeSegments(text), [text]);
  return (
    <>
      {codeSegments.map((seg, idx) => {
        if (seg.isCode) {
          const isShortToken = seg.text.length <= 36;
          return (
            <code
              key={idx}
              className={clsx(
                'mx-0.5 rounded-[5px] px-1.5 py-0.5 font-mono text-[12.5px] font-medium',
                isShortToken ? 'whitespace-nowrap' : 'break-words',
              )}
              style={{
                backgroundColor: 'var(--md-sys-color-primary-container)',
                color: 'var(--md-sys-color-on-primary-container)',
              }}
            >
              {seg.text}
            </code>
          );
        }
        if (!highlightTags) return <React.Fragment key={idx}>{seg.text}</React.Fragment>;
        const tagSegments = splitHashtagSegments(seg.text);
        return (
          <React.Fragment key={idx}>
            {tagSegments.map((tSeg, tIdx) =>
              tSeg.isTag ? (
                <span key={tIdx} className="font-medium text-[var(--studio-text-accent)]">{tSeg.text}</span>
              ) : (
                <React.Fragment key={tIdx}>{tSeg.text}</React.Fragment>
              ),
            )}
          </React.Fragment>
        );
      })}
    </>
  );
}

function BodyBlockItem({ block, highlightTags }: { block: AnnouncementBodyBlock; highlightTags: boolean }) {
  if (block.kind === 'copyable') {
    return (
      <div className="rounded-xl border border-[var(--md-sys-color-outline-variant)]/55 bg-[var(--md-sys-color-surface-container-low)] px-4 py-3.5">
        <p className="whitespace-pre-line text-[13.5px] leading-[1.78] text-[var(--studio-text-primary)] select-text cursor-text">
          <InlineFormattedText text={block.text} highlightTags={false} />
        </p>
      </div>
    );
  }
  return (
    <p className="whitespace-pre-line text-[14px] leading-[1.78] text-[var(--studio-text-secondary)] select-text cursor-text">
      <InlineFormattedText text={block.text} highlightTags={highlightTags} />
    </p>
  );
}

function MediaGallery({ urls }: { urls: readonly string[] }) {
  const [broken, setBroken] = useState<Record<string, boolean>>({});
  const visible = urls.filter((u) => u && !broken[u]).slice(0, 4);
  if (visible.length === 0) return null;
  return (
    <div className={clsx('grid gap-2.5', visible.length === 1 ? 'grid-cols-1' : 'grid-cols-2')}>
      {visible.map((url) => (
        <div key={url} className="overflow-hidden rounded-xl border border-[var(--md-sys-color-outline-variant)]/55 bg-[var(--md-sys-color-surface-container-low)]">
          <img
            src={url}
            alt=""
            loading="lazy"
            onError={() => setBroken((prev) => ({ ...prev, [url]: true }))}
            className={clsx('w-full object-cover', visible.length === 1 ? 'max-h-64' : 'h-40')}
          />
        </div>
      ))}
    </div>
  );
}

function DetailActionFooter({
  item,
  kind,
  isRefreshingQuotas,
  onOpenAction,
  onOpenExternalOnly,
  onRefreshQuotas,
}: {
  item: StudioAnnouncement;
  kind: AnnouncementCardKind;
  isRefreshingQuotas: boolean;
  onOpenAction: (url: string) => void;
  onOpenExternalOnly: (url: string) => void;
  onRefreshQuotas: (item: StudioAnnouncement) => void;
}) {
  const { s, t, language } = useTranslation();
  const payload = item.payload;
  const avgDays = kind === 'gemini_reset' && typeof payload?.avg_interval_days === 'number' && payload.avg_interval_days > 0
    ? payload.avg_interval_days
    : undefined;
  const attrText = kind === 'gemini_reset' ? (payload?.attribution_text?.trim() || '') : '';
  const attrURL = kind === 'gemini_reset' ? (payload?.attribution_url?.trim() || '') : '';
  const targetURL = item.action_url?.trim() || '';
  const ctaLabel = item.action_label?.trim() || s.announcementOpenAction;
  const showRefreshQuota = kind === 'gemini_reset' && payload?.show_refresh_quota === true;
  const isDeep = Boolean(parseStudioDeepLink(targetURL));

  const hasLeft = avgDays !== undefined || Boolean(attrText);
  const hasRight = Boolean(targetURL) || showRefreshQuota;
  if (!hasLeft && !hasRight) return null;

  return (
    <div className="mt-6 flex flex-wrap items-center justify-between gap-3 border-t border-[var(--md-sys-color-outline-variant)]/50 pt-4 select-none">
      <div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1 text-xs text-[var(--studio-text-tertiary)]">
        {avgDays !== undefined && (
          <span>{t('announcementResetAvgInterval', { days: avgDays.toLocaleString(language), rawCount: avgDays })}</span>
        )}
        {avgDays !== undefined && attrText && <span>·</span>}
        {attrText && (
          attrURL ? (
            <button
              type="button"
              onClick={() => onOpenExternalOnly(attrURL)}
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
        <div className="flex shrink-0 flex-wrap items-center gap-2.5">
          {targetURL && (
            <button
              type="button"
              onClick={() => onOpenAction(targetURL)}
              className="inline-flex h-8 cursor-pointer items-center gap-1.5 rounded-lg border border-[var(--md-sys-color-outline-variant)]/80 bg-[var(--md-sys-color-surface-container-low)] px-3 text-xs font-semibold text-[var(--studio-text-accent)] transition-colors hover:border-[var(--md-sys-color-primary)]/50 hover:bg-[var(--md-sys-color-surface-container)]"
            >
              <span>{ctaLabel}</span>
              {isDeep ? <ArrowRight size={13} /> : <ExternalLink size={12} />}
            </button>
          )}
          {showRefreshQuota && (
            <button
              type="button"
              disabled={isRefreshingQuotas}
              onClick={() => onRefreshQuotas(item)}
              className="inline-flex h-8 cursor-pointer items-center gap-1.5 rounded-lg bg-[var(--md-sys-color-primary)] px-3 text-xs font-medium text-[var(--md-sys-color-on-primary)] transition-opacity hover:opacity-90 disabled:cursor-not-allowed disabled:opacity-60"
            >
              <RefreshCw size={13} className={isRefreshingQuotas ? 'animate-spin' : undefined} />
              <span>{isRefreshingQuotas ? s.announcementResetRefreshingBtn : s.announcementResetRefreshBtn}</span>
            </button>
          )}
        </div>
      )}
    </div>
  );
}

/**
 * 公告详情阅读视图（独立公告页右栏与重要公告自动弹窗共用）：
 * 全面支持鼠标自由划选复制（select-text），并自动识别行内代码与可一键复制的提示词/代码块。
 */
export const AnnouncementDetailView: React.FC<AnnouncementDetailViewProps> = ({
  item,
  isRefreshingQuotas,
  compact = false,
  onOpenAction,
  onOpenExternalOnly,
  onRefreshQuotas,
}) => {
  const { s, t, language } = useTranslation();
  const [coverBroken, setCoverBroken] = useState(false);
  const kind = normalizeAnnouncementKind(item.kind);
  const badge = resolveAnnouncementBadge(item, kind, s);
  const ts = resolveAnnouncementTimestamp(item, kind);
  const relTime = formatAnnouncementRelativeTime(ts, {
    justNow: s.announcementTimeJustNow,
    minutesAgo: (n) => t('announcementTimeMinutesAgo', { n }),
    hoursAgo: (n) => t('announcementTimeHoursAgo', { n }),
    daysAgo: (n) => t('announcementTimeDaysAgo', { n }),
  }, language);
  const shortTime = formatShortDateTime(ts, language);
  const timeText = relTime && shortTime && relTime !== shortTime ? `${relTime} · ${shortTime}` : relTime || shortTime;
  const blocks = useMemo(() => parseAnnouncementBodyBlocks(item.body), [item.body]);
  const coverURL = kind === 'release' && !coverBroken ? item.payload?.cover_image_url : '';
  const highlights = kind === 'release' ? (item.payload?.highlights ?? []).filter(Boolean) : [];

  return (
    <article className="select-text">
      {(badge || timeText) && (
        <div className="mb-2.5 flex flex-wrap items-center gap-2 text-xs">
          {badge && (
            <span className="font-semibold" style={{ color: badge.color }}>
              {badge.label}
            </span>
          )}
          {badge && timeText && <span className="text-[var(--studio-text-muted)]">·</span>}
          {timeText && (
            <span className="tabular-nums text-[var(--studio-text-tertiary)]">{timeText}</span>
          )}
        </div>
      )}

      <h2
        className={clsx(
          'font-bold tracking-tight text-[var(--studio-text-primary)] select-text cursor-text',
          compact ? 'text-[17px] leading-snug' : 'text-[20px] leading-snug',
        )}
      >
        {item.title}
      </h2>

      {coverURL && (
        <div className="mt-4 overflow-hidden rounded-xl border border-[var(--md-sys-color-outline-variant)]/50">
          <img
            src={coverURL}
            alt={item.title}
            loading="lazy"
            onError={() => setCoverBroken(true)}
            className="max-h-52 w-full object-cover"
          />
        </div>
      )}

      <div className="mt-4 space-y-3.5">
        {blocks.map((block, idx) => (
          <BodyBlockItem key={idx} block={block} highlightTags={kind === 'x_post'} />
        ))}
      </div>

      {highlights.length > 0 && (
        <ul className="mt-4 list-disc space-y-1.5 pl-5 text-[13.5px] leading-relaxed text-[var(--studio-text-secondary)] select-text cursor-text">
          {highlights.map((line, idx) => (
            <li key={idx}>{line}</li>
          ))}
        </ul>
      )}

      {kind === 'x_post' && (item.payload?.media_urls?.length ?? 0) > 0 && (
        <div className="mt-4">
          <MediaGallery urls={item.payload?.media_urls ?? []} />
        </div>
      )}

      <DetailActionFooter
        item={item}
        kind={kind}
        isRefreshingQuotas={isRefreshingQuotas}
        onOpenAction={onOpenAction}
        onOpenExternalOnly={onOpenExternalOnly}
        onRefreshQuotas={onRefreshQuotas}
      />
    </article>
  );
};
