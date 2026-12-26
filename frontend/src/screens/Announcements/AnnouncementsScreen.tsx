import React, { useEffect, useMemo, useState } from 'react';
import { clsx } from 'clsx';
import { ArrowLeft, CheckCheck, Megaphone, RefreshCw } from 'lucide-react';
import { useShallow } from 'zustand/react/shallow';
import type { NavTab } from '../../types';
import type { StudioAnnouncement } from '../../types/ipc';
import { useTranslation } from '../../i18n';
import { StudioApi } from '../../ipc/bindings';
import { useAnnouncementStore } from '../../stores/useAnnouncementStore';
import { useAccountStore } from '../../stores/useAccountStore';
import { notify } from '../../stores/useNotificationStore';
import { formatErrorMessage } from '../../utils/errorMessage';
import { dragRegionStyle, noDragStyle } from '../../utils/windowControls';
import { StudioSwitch } from '../../components/ui/StudioSwitch';
import { StudioTooltip } from '../../components/ui/StudioTooltip';
import {
  AnnouncementDetailView,
  resolveAnnouncementBadge,
} from '../../components/announcements/AnnouncementDetailView';
import {
  announcementReadToken,
  buildDisplayAnnouncementItems,
  countUnreadAnnouncements,
  formatShortDateTime,
  parseStudioDeepLink,
  resolveAnnouncementTimestamp,
  type DisplayAnnouncementItem,
} from '../../domain/announcements/announcementLogic';

interface AnnouncementsScreenProps {
  onNavigateTab: (tab: NavTab) => void;
}

function useAnnouncementsPageState() {
  const store = useAnnouncementStore(
    useShallow((st) => ({
      items: st.items,
      loading: st.loading,
      selectedId: st.selectedId,
      readTokens: st.readTokens,
      quietSidebar: st.quietSidebar,
      loadFeed: st.loadFeed,
      selectItem: st.selectItem,
      markAllRead: st.markAllRead,
      markItemRead: st.markItemRead,
      setQuietSidebar: st.setQuietSidebar,
    })),
  );
  const [mobileShowDetail, setMobileShowDetail] = useState(false);

  useEffect(() => {
    void store.loadFeed(false);
  }, [store.loadFeed]);

  const readSet = useMemo(() => new Set(store.readTokens), [store.readTokens]);
  const unreadCount = useMemo(() => countUnreadAnnouncements(store.items, readSet), [store.items, readSet]);
  const displayItems = useMemo(() => buildDisplayAnnouncementItems(store.items), [store.items]);

  const activeItem = useMemo(() => {
    if (store.items.length === 0) return null;
    if (store.selectedId) {
      const matched = store.items.find((item) => item.id === store.selectedId);
      if (matched) return matched;
    }
    return store.items.find((item) => !readSet.has(announcementReadToken(item))) ?? store.items[0];
  }, [store.items, store.selectedId, readSet]);

  // 初次进入页面或选中条目切换时，同步高亮并标记当前正在阅读的条目为已读。
  useEffect(() => {
    if (!activeItem) return;
    if (store.selectedId !== activeItem.id) {
      store.selectItem(activeItem.id);
    }
    store.markItemRead(activeItem);
  }, [activeItem, store.selectedId, store.selectItem, store.markItemRead]);

  const handleSelectRow = (item: StudioAnnouncement) => {
    store.selectItem(item.id);
    store.markItemRead(item);
    setMobileShowDetail(true);
  };

  return {
    ...store,
    readSet,
    unreadCount,
    displayItems,
    activeItem,
    mobileShowDetail,
    setMobileShowDetail,
    handleSelectRow,
  };
}

function AnnouncementsTopBar({
  unreadCount,
  loading,
  onMarkAllRead,
  onRefresh,
}: {
  unreadCount: number;
  loading: boolean;
  onMarkAllRead: () => void;
  onRefresh: () => void;
}) {
  const { s, t } = useTranslation();
  return (
    <header
      className="flex h-[60px] shrink-0 items-center justify-between gap-4 border-b titlebar-px-6 app-region-drag"
      data-app-region="drag"
      style={{
        ...dragRegionStyle,
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 65%, transparent)',
      }}
    >
      <div className="flex min-w-0 items-baseline gap-3">
        <h1 className="shrink-0 text-[20px] font-bold tracking-tight text-[var(--studio-text-accent)]">
          {s.announcementDialogTitle}
        </h1>
        {unreadCount > 0 ? (
          <span className="shrink-0 text-xs font-semibold tabular-nums text-rose-600 dark:text-rose-400">
            {t('announcementUnreadCount', { count: unreadCount })}
          </span>
        ) : (
          <span className="hidden truncate text-xs text-[var(--studio-text-tertiary)] sm:inline">
            {s.announcementDialogSubtitle}
          </span>
        )}
      </div>

      <div className="flex shrink-0 items-center gap-1.5 app-region-no-drag" data-app-region="no-drag" style={noDragStyle}>
        {unreadCount > 0 && (
          <button
            type="button"
            onClick={onMarkAllRead}
            className="inline-flex h-8 cursor-pointer items-center gap-1.5 rounded-lg px-2.5 text-xs font-medium text-[var(--studio-text-secondary)] transition-colors hover:bg-[var(--md-sys-color-surface-container)] hover:text-[var(--studio-text-primary)]"
          >
            <CheckCheck size={14} />
            <span>{s.announcementMarkAllRead}</span>
          </button>
        )}
        <StudioTooltip text={s.announcementRefreshTooltip} position="below">
          <button
            type="button"
            disabled={loading}
            onClick={onRefresh}
            aria-label={s.announcementRefreshTooltip}
            className="inline-flex h-8 w-8 cursor-pointer items-center justify-center rounded-lg text-[var(--studio-text-secondary)] transition-colors hover:bg-[var(--md-sys-color-surface-container)] hover:text-[var(--studio-text-primary)] disabled:opacity-50"
          >
            <RefreshCw size={15} className={loading ? 'animate-spin' : undefined} />
          </button>
        </StudioTooltip>
      </div>
    </header>
  );
}

function AnnouncementListRow({
  entry,
  selected,
  unread,
  onSelect,
}: {
  entry: DisplayAnnouncementItem;
  selected: boolean;
  unread: boolean;
  onSelect: () => void;
}) {
  const { s, language } = useTranslation();
  const { announcement: item, kind } = entry;
  const badge = resolveAnnouncementBadge(item, kind, s);
  const ts = resolveAnnouncementTimestamp(item, kind);
  const timeText = formatShortDateTime(ts, language);

  return (
    <button
      type="button"
      onClick={onSelect}
      className={clsx(
        'relative flex w-full cursor-pointer flex-col gap-1.5 border-b px-4 py-3.5 pl-6 text-left transition-colors duration-150',
        'border-[var(--md-sys-color-outline-variant)]/35',
        selected
          ? 'bg-[color-mix(in_srgb,var(--md-sys-color-primary-container)_52%,transparent)]'
          : 'bg-transparent hover:bg-[var(--md-sys-color-surface-container)]/55',
      )}
    >
      {selected && (
        <span
          aria-hidden="true"
          className="absolute bottom-2.5 left-0 top-2.5 w-[3px] rounded-r-full bg-[var(--md-sys-color-primary)]"
        />
      )}
      {unread && (
        <span
          aria-label={s.announcementUnread}
          className="pointer-events-none absolute left-[11px] top-[20px] h-[6px] w-[6px] rounded-full bg-rose-600 dark:bg-rose-400"
        />
      )}

      <div className="flex items-center justify-between gap-2 text-[11.5px]">
        <span className="truncate font-semibold" style={{ color: badge?.color ?? 'var(--studio-text-tertiary)' }}>
          {badge?.label ?? ''}
        </span>
        {timeText && (
          <span className="shrink-0 tabular-nums text-[var(--studio-text-tertiary)]">{timeText}</span>
        )}
      </div>

      <div
        className={clsx(
          'line-clamp-2 text-[13.5px] leading-snug',
          unread || selected
            ? 'font-semibold text-[var(--studio-text-primary)]'
            : 'font-medium text-[var(--studio-text-secondary)]',
        )}
      >
        {item.title}
      </div>
    </button>
  );
}

function AnnouncementEmptyState() {
  const { s } = useTranslation();
  return (
    <div className="flex flex-1 flex-col items-center justify-center px-6 py-16 text-center">
      <div className="mb-3 flex h-11 w-11 items-center justify-center rounded-2xl bg-[var(--md-sys-color-surface-container-low)] text-[var(--studio-text-muted)]">
        <Megaphone size={20} />
      </div>
      <div className="text-sm font-semibold text-[var(--studio-text-primary)]">{s.announcementEmptyTitle}</div>
      <p className="mt-1.5 max-w-[36ch] text-xs leading-relaxed text-[var(--studio-text-tertiary)]">
        {s.announcementEmptyDesc}
      </p>
    </div>
  );
}

function AnnouncementListRail({
  displayItems,
  activeId,
  readSet,
  quietSidebar,
  mobileHidden,
  onSelectRow,
  onToggleQuiet,
}: {
  displayItems: readonly DisplayAnnouncementItem[];
  activeId: string | null;
  readSet: ReadonlySet<string>;
  quietSidebar: boolean;
  mobileHidden: boolean;
  onSelectRow: (item: StudioAnnouncement) => void;
  onToggleQuiet: (next: boolean) => void;
}) {
  const { s } = useTranslation();
  return (
    <aside
      className={clsx(
        'min-h-0 flex-col border-r border-[var(--md-sys-color-outline-variant)]/55 bg-transparent',
        mobileHidden ? 'hidden md:flex' : 'flex',
        'w-full shrink-0 md:w-[296px] lg:w-[320px]',
      )}
    >
      <div className="min-h-0 flex-1 overflow-y-auto">
        {displayItems.map((entry) => (
          <AnnouncementListRow
            key={entry.announcement.id}
            entry={entry}
            selected={activeId === entry.announcement.id}
            unread={!readSet.has(announcementReadToken(entry.announcement))}
            onSelect={() => onSelectRow(entry.announcement)}
          />
        ))}
      </div>

      <div className="shrink-0 space-y-2 border-t border-[var(--md-sys-color-outline-variant)]/45 px-4 py-3 text-[11.5px] text-[var(--studio-text-tertiary)]">
        <StudioSwitch
          size="sm"
          checked={quietSidebar}
          onChange={onToggleQuiet}
          className="w-full"
          label={<span className="text-xs text-[var(--studio-text-secondary)]">{s.announcementQuietSidebarLabel}</span>}
        />
        <div>{s.announcementSyncIntervalHint}</div>
      </div>
    </aside>
  );
}

/**
 * 独立「动态与公告」全屏工作台页面（左列表扫读 + 右详情自由阅读与复制）：
 * 列表仅展示未读红点、轻语义标识、时间与标题，点击后在右侧宽敞阅读并自动消除红点。
 */
export const AnnouncementsScreen: React.FC<AnnouncementsScreenProps> = ({ onNavigateTab }) => {
  const { s, t } = useTranslation();
  const page = useAnnouncementsPageState();
  const isRefreshingAll = useAccountStore((st) => st.isRefreshingAll);

  const handleOpenAction = (url: string) => {
    const deepTab = parseStudioDeepLink(url);
    if (deepTab) {
      onNavigateTab(deepTab);
      return;
    }
    void StudioApi.openExternalURL(url);
  };

  const handleRefreshQuotas = (item: StudioAnnouncement) => {
    page.markItemRead(item);
    if (isRefreshingAll) return;
    void useAccountStore
      .getState()
      .refreshQuotas()
      .then(() => notify.success(s.announcementResetRefreshSuccess))
      .catch((err: unknown) => notify.error(t('announcementResetRefreshFailed', { error: formatErrorMessage(err) })));
  };

  return (
    <div className="flex h-full w-full flex-col overflow-hidden bg-transparent text-[var(--md-sys-color-on-background)] select-none">
      <AnnouncementsTopBar
        unreadCount={page.unreadCount}
        loading={page.loading}
        onMarkAllRead={page.markAllRead}
        onRefresh={() => void page.loadFeed(true)}
      />

      {page.displayItems.length === 0 ? (
        <AnnouncementEmptyState />
      ) : (
        <div className="flex min-h-0 flex-1 overflow-hidden">
          <AnnouncementListRail
            displayItems={page.displayItems}
            activeId={page.activeItem?.id ?? null}
            readSet={page.readSet}
            quietSidebar={page.quietSidebar}
            mobileHidden={page.mobileShowDetail}
            onSelectRow={page.handleSelectRow}
            onToggleQuiet={page.setQuietSidebar}
          />

          <section
            className={clsx(
              'min-h-0 min-w-0 flex-1 flex-col overflow-y-auto bg-[var(--md-sys-color-surface)]',
              page.mobileShowDetail ? 'flex' : 'hidden md:flex',
            )}
          >
            {page.activeItem && (
              <div className="mx-auto w-full max-w-[700px] px-6 py-6 sm:px-10 sm:py-8">
                <button
                  type="button"
                  onClick={() => page.setMobileShowDetail(false)}
                  className="mb-4 inline-flex cursor-pointer items-center gap-1.5 text-xs font-medium text-[var(--studio-text-accent)] md:hidden"
                >
                  <ArrowLeft size={14} />
                  <span>{s.announcementDialogTitle}</span>
                </button>

                <AnnouncementDetailView
                  key={page.activeItem.id}
                  item={page.activeItem}
                  isRefreshingQuotas={isRefreshingAll}
                  onOpenAction={handleOpenAction}
                  onOpenExternalOnly={(url) => void StudioApi.openExternalURL(url)}
                  onRefreshQuotas={handleRefreshQuotas}
                />
              </div>
            )}
          </section>
        </div>
      )}
    </div>
  );
};
