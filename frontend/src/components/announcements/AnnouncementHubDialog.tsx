import React, { useMemo, useState } from 'react';
import { Megaphone, RefreshCw } from 'lucide-react';
import { useShallow } from 'zustand/react/shallow';
import type { NavTab } from '../../types';
import { useTranslation } from '../../i18n';
import { StudioApi } from '../../ipc/bindings';
import { useAnnouncementStore } from '../../stores/useAnnouncementStore';
import { useAccountStore } from '../../stores/useAccountStore';
import { notify } from '../../stores/useNotificationStore';
import { formatErrorMessage } from '../../utils/errorMessage';
import { StudioDialogScaffold } from '../ui/StudioDialogScaffold';
import { StudioSegmented, type StudioSegmentedOption } from '../ui/StudioSegmented';
import { StudioSwitch } from '../ui/StudioSwitch';
import { StudioTooltip } from '../ui/StudioTooltip';
import {
  announcementReadToken,
  buildDisplayAnnouncementItems,
  countUnreadAnnouncements,
  matchesAnnouncementFilter,
  parseStudioDeepLink,
  type AnnouncementFilterTab,
} from '../../domain/announcements/announcementLogic';
import { AnnouncementCard } from './AnnouncementCards';

interface AnnouncementHubDialogProps {
  onNavigateTab: (tab: NavTab) => void;
}

function useAnnouncementHubModel(filter: AnnouncementFilterTab) {
  const { s, t } = useTranslation();
  const store = useAnnouncementStore(
    useShallow((st) => ({
      dialogOpen: st.dialogOpen,
      items: st.items,
      resetSummary: st.resetSummary,
      loading: st.loading,
      readTokens: st.readTokens,
      quietSidebar: st.quietSidebar,
      closeDialog: st.closeDialog,
      loadFeed: st.loadFeed,
      markAllRead: st.markAllRead,
      setQuietSidebar: st.setQuietSidebar,
    })),
  );
  const readSet = useMemo(() => new Set(store.readTokens), [store.readTokens]);
  const unreadCount = useMemo(() => countUnreadAnnouncements(store.items, readSet), [store.items, readSet]);

  const displayItems = useMemo(() => {
    const days = store.resetSummary?.days_since_last ?? 0;
    const historyBody = days > 0 ? t('announcementResetHistoryBody', { days }) : s.announcementResetHistoryBodyToday;
    return buildDisplayAnnouncementItems(store.items, store.resetSummary, s.announcementResetHistoryTitle, historyBody);
  }, [store.items, store.resetSummary, s.announcementResetHistoryTitle, s.announcementResetHistoryBodyToday, t]);

  const tabOptions = useMemo<StudioSegmentedOption<AnnouncementFilterTab>[]>(() => [
    { value: 'all', label: s.announcementTabAll, count: displayItems.length },
    { value: 'gemini_reset', label: s.announcementTabReset, count: displayItems.filter((i) => i.kind === 'gemini_reset').length },
    { value: 'x_post', label: s.announcementTabXPost, count: displayItems.filter((i) => i.kind === 'x_post').length },
    { value: 'notice', label: s.announcementTabNotice, count: displayItems.filter((i) => i.kind === 'notice' || i.kind === 'release').length },
  ], [displayItems, s.announcementTabAll, s.announcementTabReset, s.announcementTabXPost, s.announcementTabNotice]);

  const visibleItems = useMemo(
    () => displayItems.filter((entry) => matchesAnnouncementFilter(entry.kind, filter)),
    [displayItems, filter],
  );

  return { ...store, readSet, unreadCount, tabOptions, visibleItems };
}

const DialogHeaderActions: React.FC<{
  unreadCount: number;
  loading: boolean;
  onMarkAllRead: () => void;
  onRefresh: () => void;
}> = ({ unreadCount, loading, onMarkAllRead, onRefresh }) => {
  const { s } = useTranslation();
  return (
    <div className="flex items-center gap-1.5">
      {unreadCount > 0 && (
        <button
          type="button"
          onClick={onMarkAllRead}
          className="cursor-pointer rounded-lg px-2.5 py-1 text-xs font-medium text-[var(--studio-text-secondary)] transition-colors hover:bg-[var(--md-sys-color-surface-container-high)] hover:text-[var(--studio-text-primary)]"
        >
          {s.announcementMarkAllRead}
        </button>
      )}
      <StudioTooltip text={s.announcementRefreshTooltip}>
        <button
          type="button"
          disabled={loading}
          onClick={onRefresh}
          aria-label={s.announcementRefreshTooltip}
          className="inline-flex h-7 w-7 cursor-pointer items-center justify-center rounded-lg text-[var(--studio-text-secondary)] transition-colors hover:bg-[var(--md-sys-color-surface-container-high)] hover:text-[var(--studio-text-primary)] disabled:opacity-50"
        >
          <RefreshCw size={14} className={loading ? 'animate-spin' : undefined} />
        </button>
      </StudioTooltip>
    </div>
  );
};

const DialogEmptyState: React.FC = () => {
  const { s } = useTranslation();
  return (
    <div className="flex flex-col items-center justify-center rounded-2xl bg-[var(--md-sys-color-surface-container-low)] px-6 py-12 text-center">
      <Megaphone size={24} className="mb-2 text-[var(--studio-text-muted)]" />
      <div className="text-sm font-semibold text-[var(--studio-text-primary)]">{s.announcementEmptyTitle}</div>
      <p className="mt-1 text-xs text-[var(--studio-text-tertiary)]">{s.announcementEmptyDesc}</p>
    </div>
  );
};

/**
 * 居中多形态「动态与公告中心」大弹窗（680px 浮岛）：
 * 汇总官方 Gemini 额度重置动态、作者 X 推文卡、版本图文与系统公告。
 */
export const AnnouncementHubDialog: React.FC<AnnouncementHubDialogProps> = ({ onNavigateTab }) => {
  const { s, t } = useTranslation();
  const [filter, setFilter] = useState<AnnouncementFilterTab>('all');
  const model = useAnnouncementHubModel(filter);
  const isRefreshingAll = useAccountStore((st) => st.isRefreshingAll);

  if (!model.dialogOpen) return null;

  const handleOpenLink = (targetUrl: string) => {
    const deepTab = parseStudioDeepLink(targetUrl);
    if (deepTab) {
      model.closeDialog();
      onNavigateTab(deepTab);
      return;
    }
    void StudioApi.openExternalURL(targetUrl);
  };

  const handleRefreshQuotas = () => {
    if (isRefreshingAll) return;
    void useAccountStore
      .getState()
      .refreshQuotas()
      .then(() => notify.success(s.announcementResetRefreshSuccess))
      .catch((err: unknown) => notify.error(t('announcementResetRefreshFailed', { error: formatErrorMessage(err) })));
  };

  return (
    <StudioDialogScaffold
      title={s.announcementDialogTitle}
      subtitle={s.announcementDialogSubtitle}
      icon={<Megaphone size={18} />}
      headerAccessory={
        <DialogHeaderActions
          unreadCount={model.unreadCount}
          loading={model.loading}
          onMarkAllRead={model.markAllRead}
          onRefresh={() => void model.loadFeed(true)}
        />
      }
      maxWidth={680}
      maxHeight="82vh"
      onDismiss={model.closeDialog}
      actionsClassName="justify-between"
      actions={
        <div className="flex w-full flex-wrap items-center justify-between gap-3 text-xs text-[var(--studio-text-tertiary)]">
          <StudioSwitch
            size="sm"
            checked={model.quietSidebar}
            onChange={model.setQuietSidebar}
            label={<span className="text-xs text-[var(--studio-text-secondary)]">{s.announcementQuietSidebarLabel}</span>}
          />
          <span>{s.announcementSyncIntervalHint}</span>
        </div>
      }
    >
      <div className="space-y-4">
        <div className="flex items-center justify-between gap-2">
          <StudioSegmented size="sm" options={model.tabOptions} value={filter} onChange={setFilter} aria-label={s.announcementDialogTitle} />
        </div>

        {model.visibleItems.length === 0 ? (
          <DialogEmptyState />
        ) : (
          <div className="space-y-3">
            {model.visibleItems.map((entry) => (
              <AnnouncementCard
                key={entry.announcement.id}
                item={entry.announcement}
                kind={entry.kind}
                isHistoricalSummary={entry.isHistoricalSummary}
                isUnread={!entry.isHistoricalSummary && !model.readSet.has(announcementReadToken(entry.announcement))}
                onOpenLink={handleOpenLink}
                onRefreshQuotas={handleRefreshQuotas}
                isRefreshingQuotas={isRefreshingAll}
              />
            ))}
          </div>
        )}
      </div>
    </StudioDialogScaffold>
  );
};
