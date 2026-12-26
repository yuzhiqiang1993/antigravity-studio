import React, { useEffect, useMemo } from 'react';
import { clsx } from 'clsx';
import { ChevronRight, Megaphone } from 'lucide-react';
import { isMyGo } from 'mygo-runtime';
import { useShallow } from 'zustand/react/shallow';
import { useTranslation } from '../../i18n';
import { useAnnouncementStore } from '../../stores/useAnnouncementStore';
import {
  announcementReadToken,
  countUnreadAnnouncements,
} from '../../domain/announcements/announcementLogic';
import { noDragStyle } from '../../utils/windowControls';
import { StudioTooltip } from '../ui/StudioTooltip';

const INITIAL_FETCH_DELAY_MS = 1500;
const VISIBLE_POLL_INTERVAL_MS = 30 * 60 * 1000;

interface SidebarAnnouncementEntryProps {
  isCollapsed: boolean;
  isActive: boolean;
  onOpen: () => void;
}

function useAnnouncementAutoSync(language: string, loadFeed: (force?: boolean) => Promise<void>) {
  useEffect(() => {
    if (!isMyGo()) return;
    let active = true;
    const { loaded, loading } = useAnnouncementStore.getState();
    const initTimer = window.setTimeout(() => {
      if (active) void loadFeed(false);
    }, loaded || loading ? 0 : INITIAL_FETCH_DELAY_MS);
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
  active,
  hasUnread,
  title,
  tooltip,
  onOpen,
}: {
  highlight: boolean;
  active: boolean;
  hasUnread: boolean;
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
          'relative flex h-[36px] w-full cursor-pointer items-center justify-center rounded-[10px] transition-colors duration-150 active:scale-95',
          active
            ? 'bg-[var(--md-sys-color-primary-container)] text-[var(--md-sys-color-on-primary-container)]'
            : highlight
              ? 'bg-[color-mix(in_srgb,var(--md-sys-color-primary)_12%,transparent)] text-[var(--studio-text-accent)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_18%,transparent)]'
              : 'bg-transparent text-[var(--studio-text-secondary)] hover:bg-[var(--md-sys-color-surface-container)]/60 hover:text-[var(--studio-text-primary)]',
        )}
      >
        <Megaphone size={15} />
        {hasUnread && (
          <span
            aria-hidden="true"
            className="absolute right-2.5 top-2 h-2 w-2 rounded-full bg-rose-600 ring-2 ring-[var(--md-sys-color-surface)] dark:bg-rose-400"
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
          'flex w-full cursor-pointer flex-col gap-1 rounded-[10px] px-3 py-2 text-left transition-colors duration-150 active:scale-[0.99]',
          'bg-[color-mix(in_srgb,var(--md-sys-color-primary)_9%,transparent)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_14%,transparent)]',
        )}
      >
        <div className="flex items-center justify-between gap-2">
          <span className="flex min-w-0 items-center gap-3 text-[13px] font-semibold text-[var(--studio-text-accent)]">
            <span className="flex w-[22px] shrink-0 items-center justify-center">
              <Megaphone size={16} />
            </span>
            <span className="truncate leading-none">{title}</span>
          </span>
          <span className="inline-flex shrink-0 items-center gap-1.5">
            <span aria-hidden="true" className="h-2 w-2 rounded-full bg-rose-600 dark:bg-rose-400" />
            <span className="text-[11px] font-semibold tabular-nums leading-none text-rose-600 dark:text-rose-400">
              {unreadCount}
            </span>
          </span>
        </div>
        <div className="flex items-center justify-between gap-1 pl-[34px] text-[11.5px] font-medium text-[var(--studio-text-secondary)]">
          <span className="line-clamp-2 wrap-anywhere leading-snug" title={subtitle}>{subtitle}</span>
          <ChevronRight size={13} className="shrink-0 opacity-55" />
        </div>
      </button>
    </StudioTooltip>
  );
}

/**
 * 侧栏底部公共「动态与公告」入口：
 * 与下方「AI 助手与指南」「网络状态槽」统一为无框通透单行，有未读时以柔和面块轻显。
 */
export const SidebarAnnouncementEntry: React.FC<SidebarAnnouncementEntryProps> = ({
  isCollapsed,
  isActive,
  onOpen,
}) => {
  const { s, t, language } = useTranslation();
  const { items, readTokens, quietSidebar, loadFeed } = useAnnouncementStore(
    useShallow((st) => ({
      items: st.items,
      readTokens: st.readTokens,
      quietSidebar: st.quietSidebar,
      loadFeed: st.loadFeed,
    })),
  );

  useAnnouncementAutoSync(language, loadFeed);

  const readSet = useMemo(() => new Set(readTokens), [readTokens]);
  const unreadCount = useMemo(
    () => countUnreadAnnouncements(items, readSet),
    [items, readSet],
  );
  const highlight = unreadCount > 0 && !quietSidebar && !isActive;

  const subtitle = useMemo(() => {
    const firstUnread = items.find((item) => !readSet.has(announcementReadToken(item)));
    if (firstUnread?.title?.trim()) return firstUnread.title.trim();
    return t('announcementEntryUnreadSub', { count: unreadCount });
  }, [items, readSet, unreadCount, t]);

  const hasUnread = unreadCount > 0;

  if (isCollapsed) {
    return (
      <CollapsedEntryButton
        highlight={highlight}
        active={isActive}
        hasUnread={hasUnread}
        title={s.announcementEntryTitle}
        tooltip={s.announcementEntryTooltip}
        onOpen={onOpen}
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
        onOpen={onOpen}
      />
    );
  }
  return (
    <StudioTooltip text={s.announcementEntryTooltip} position="right" delay={420} className="w-full">
      <button
        type="button"
        onClick={onOpen}
        aria-current={isActive ? 'page' : undefined}
        data-app-region="no-drag"
        style={noDragStyle}
        className={clsx(
          'flex h-[36px] w-full cursor-pointer items-center justify-between gap-2 rounded-[10px] px-3 text-[13px] transition-colors duration-150 active:scale-[0.99]',
          isActive
            ? 'bg-[var(--md-sys-color-primary-container)] font-semibold text-[var(--md-sys-color-on-primary-container)] shadow-xs'
            : 'bg-transparent font-medium text-[var(--studio-text-secondary)] hover:bg-[var(--md-sys-color-surface-container)]/60 hover:text-[var(--studio-text-primary)]',
        )}
      >
        <span className="flex min-w-0 items-center gap-3">
          <span className="flex w-[22px] shrink-0 items-center justify-center">
            <Megaphone size={16} />
          </span>
          <span className="truncate leading-none">{s.announcementEntryTitle}</span>
        </span>
        <span className="inline-flex shrink-0 items-center gap-1.5">
          {hasUnread && (
            <span
              aria-hidden="true"
              className="h-2 w-2 rounded-full bg-rose-600 dark:bg-rose-400"
            />
          )}
          <ChevronRight
            size={13}
            className={clsx('shrink-0 opacity-50 transition-transform duration-150', isActive && 'translate-x-0.5 opacity-90')}
          />
        </span>
      </button>
    </StudioTooltip>
  );
};
