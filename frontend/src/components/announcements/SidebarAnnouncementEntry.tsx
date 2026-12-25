import React, { useEffect, useMemo } from 'react';
import { clsx } from 'clsx';
import { ChevronRight, Megaphone } from 'lucide-react';
import { isMyGo } from 'mygo-runtime';
import { useShallow } from 'zustand/react/shallow';
import { useTranslation } from '../../i18n';
import { useAnnouncementStore } from '../../stores/useAnnouncementStore';
import {
  countUnreadAnnouncements,
  formatAnnouncementRelativeTime,
  normalizeAnnouncementKind,
} from '../../domain/announcements/announcementLogic';
import { noDragStyle } from '../../utils/windowControls';
import { StudioTooltip } from '../ui/StudioTooltip';

const INITIAL_FETCH_DELAY_MS = 1500;
const VISIBLE_POLL_INTERVAL_MS = 30 * 60 * 1000;

interface SidebarAnnouncementEntryProps {
  isCollapsed: boolean;
}

function useAnnouncementAutoSync(language: string, loadFeed: (force?: boolean) => Promise<void>) {
  useEffect(() => {
    if (!isMyGo()) return;
    let active = true;
    const initTimer = window.setTimeout(() => {
      if (active) void loadFeed(false);
    }, INITIAL_FETCH_DELAY_MS);
    const pollTimer = window.setInterval(() => {
      if (active && document.visibilityState === 'visible') void loadFeed(true);
    }, VISIBLE_POLL_INTERVAL_MS);
    const handleVisible = () => {
      if (active && document.visibilityState === 'visible') void loadFeed(false);
    };
    document.addEventListener('visibilitychange', handleVisible);
    return () => {
      active = false;
      window.clearTimeout(initTimer);
      window.clearInterval(pollTimer);
      document.removeEventListener('visibilitychange', handleVisible);
    };
  }, [language, loadFeed]);
}

function CollapsedEntryButton({
  highlight,
  title,
  tooltip,
  onOpen,
}: {
  highlight: boolean;
  title: string;
  tooltip: string;
  onOpen: () => void;
}) {
  return (
    <StudioTooltip text={tooltip} position="right" className="w-full">
      <button
        type="button"
        onClick={onOpen}
        data-app-region="no-drag"
        style={noDragStyle}
        aria-label={title}
        className={clsx(
          'relative mb-2 flex h-[38px] w-full cursor-pointer items-center justify-center rounded-[10px] border transition-colors duration-150',
          highlight
            ? 'border-[color-mix(in_srgb,var(--md-sys-color-primary)_34%,var(--md-sys-color-outline-variant))] bg-[color-mix(in_srgb,var(--md-sys-color-primary)_10%,var(--md-sys-color-surface-container-low))] text-[var(--studio-text-accent)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_16%,var(--md-sys-color-surface-container))]'
            : 'border-transparent bg-transparent text-[var(--studio-text-secondary)] hover:bg-[var(--md-sys-color-surface-container)]/60 hover:text-[var(--studio-text-primary)]',
        )}
      >
        <Megaphone size={16} />
        {highlight && (
          <span
            aria-hidden="true"
            className="absolute right-3 top-2 h-2 w-2 rounded-full bg-[var(--md-sys-color-primary)]"
          />
        )}
      </button>
    </StudioTooltip>
  );
}

function HighlightedEntryCard({
  title,
  subtitle,
  tooltip,
  unreadCount,
  onOpen,
}: {
  title: string;
  subtitle: string;
  tooltip: string;
  unreadCount: number;
  onOpen: () => void;
}) {
  return (
    <StudioTooltip text={tooltip} position="right" delay={420} className="w-full">
      <button
        type="button"
        onClick={onOpen}
        data-app-region="no-drag"
        style={noDragStyle}
        className={clsx(
          'mb-2 flex w-full cursor-pointer flex-col gap-1 rounded-[10px] border px-2.5 py-2 text-left transition-colors duration-150',
          'border-[color-mix(in_srgb,var(--md-sys-color-primary)_32%,var(--md-sys-color-outline-variant))]',
          'bg-[color-mix(in_srgb,var(--md-sys-color-primary)_9%,var(--md-sys-color-surface-container-low))]',
          'hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_14%,var(--md-sys-color-surface-container))]',
        )}
      >
        <div className="flex items-center justify-between gap-1.5">
          <span className="flex min-w-0 items-center gap-1.5 text-xs font-semibold text-[var(--studio-text-accent)]">
            <Megaphone size={13} className="shrink-0" />
            <span className="truncate leading-none">{title}</span>
          </span>
          <span className="inline-flex h-[18px] min-w-[18px] shrink-0 items-center justify-center rounded-full bg-[var(--md-sys-color-primary)] px-1.5 text-[11px] font-semibold leading-none text-[var(--md-sys-color-on-primary)]">
            {unreadCount}
          </span>
        </div>
        <div className="flex items-center justify-between gap-1 pl-[19px] text-[11.5px] text-[var(--studio-text-secondary)]">
          <span className="truncate">{subtitle}</span>
          <ChevronRight size={12} className="shrink-0 text-[var(--studio-text-accent)]" />
        </div>
      </button>
    </StudioTooltip>
  );
}

/**
 * 侧栏底部公共「动态与公告」入口：
 * 零挤压主工作区，有未读且未静默时柔和浅蓝高亮，其余状态退化为低调单行。
 */
export const SidebarAnnouncementEntry: React.FC<SidebarAnnouncementEntryProps> = ({ isCollapsed }) => {
  const { s, t, language } = useTranslation();
  const { items, readTokens, quietSidebar, loadFeed, openDialog } = useAnnouncementStore(
    useShallow((st) => ({
      items: st.items,
      readTokens: st.readTokens,
      quietSidebar: st.quietSidebar,
      loadFeed: st.loadFeed,
      openDialog: st.openDialog,
    })),
  );

  useAnnouncementAutoSync(language, loadFeed);

  const unreadCount = useMemo(
    () => countUnreadAnnouncements(items, new Set(readTokens)),
    [items, readTokens],
  );
  const highlight = unreadCount > 0 && !quietSidebar;

  const subtitle = useMemo(() => {
    const resetItem = items.find((item) => normalizeAnnouncementKind(item.kind) === 'gemini_reset');
    if (!resetItem) return t('announcementEntryUnreadSub', { count: unreadCount });
    const timeText = formatAnnouncementRelativeTime(
      resetItem.payload?.scheduled_for || resetItem.payload?.event_at || resetItem.updated_at,
      {
        justNow: s.announcementTimeJustNow,
        minutesAgo: (n) => t('announcementTimeMinutesAgo', { n }),
        hoursAgo: (n) => t('announcementTimeHoursAgo', { n }),
        daysAgo: (n) => t('announcementTimeDaysAgo', { n }),
      },
    );
    const key = resetItem.payload?.event_kind === 'scheduled'
      ? 'announcementEntryScheduledSub'
      : 'announcementEntryResetSub';
    return t(key, { time: timeText || s.announcementTimeJustNow });
  }, [items, unreadCount, s.announcementTimeJustNow, t]);

  if (isCollapsed) {
    return (
      <CollapsedEntryButton
        highlight={highlight}
        title={s.announcementEntryTitle}
        tooltip={s.announcementEntryTooltip}
        onOpen={openDialog}
      />
    );
  }
  if (highlight) {
    return (
      <HighlightedEntryCard
        title={s.announcementEntryTitle}
        subtitle={subtitle}
        tooltip={s.announcementEntryTooltip}
        unreadCount={unreadCount}
        onOpen={openDialog}
      />
    );
  }
  return (
    <StudioTooltip text={s.announcementEntryTooltip} position="right" delay={420} className="w-full">
      <button
        type="button"
        onClick={openDialog}
        data-app-region="no-drag"
        style={noDragStyle}
        className="mb-1.5 flex h-[34px] w-full cursor-pointer items-center justify-between rounded-[10px] px-2.5 text-xs font-medium text-[var(--studio-text-secondary)] transition-colors duration-150 hover:bg-[var(--md-sys-color-surface-container)]/60 hover:text-[var(--studio-text-primary)]"
      >
        <span className="flex min-w-0 items-center gap-2">
          <Megaphone size={14} className="shrink-0 opacity-85" />
          <span className="truncate leading-none">{s.announcementEntryTitle}</span>
        </span>
        <ChevronRight size={13} className="shrink-0 opacity-55" />
      </button>
    </StudioTooltip>
  );
};
