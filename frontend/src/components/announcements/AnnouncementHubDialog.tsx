import React, { useEffect, useMemo } from 'react';
import { Megaphone, RefreshCw } from 'lucide-react';
import { useShallow } from 'zustand/react/shallow';
import type { NavTab } from '../../types';
import type { StudioAnnouncement } from '../../types/ipc';
import { useTranslation } from '../../i18n';
import { StudioApi } from '../../ipc/bindings';
import { useAnnouncementStore } from '../../stores/useAnnouncementStore';
import { useAccountStore } from '../../stores/useAccountStore';
import { useConfigStore } from '../../stores/useConfigStore';
import { notify } from '../../stores/useNotificationStore';
import { formatErrorMessage } from '../../utils/errorMessage';
import { StudioDialogScaffold } from '../ui/StudioDialogScaffold';
import { StudioSwitch } from '../ui/StudioSwitch';
import { StudioTooltip } from '../ui/StudioTooltip';
import {
  announcementReadToken,
  buildDisplayAnnouncementItems,
  countUnreadAnnouncements,
  findPendingImportantAnnouncements,
  parseStudioDeepLink,
} from '../../domain/announcements/announcementLogic';
import { AnnouncementCard } from './AnnouncementCards';

interface AnnouncementHubDialogProps {
  onNavigateTab: (tab: NavTab) => void;
}

function useAnnouncementDialogData() {
  const store = useAnnouncementStore(
    useShallow((st) => ({
      dialogOpen: st.dialogOpen,
      items: st.items,
      loading: st.loading,
      readTokens: st.readTokens,
      autoPopupTokens: st.autoPopupTokens,
      quietSidebar: st.quietSidebar,
      openForImportantAutoPopup: st.openForImportantAutoPopup,
      closeDialog: st.closeDialog,
      loadFeed: st.loadFeed,
      markAllRead: st.markAllRead,
      markItemRead: st.markItemRead,
      setQuietSidebar: st.setQuietSidebar,
    })),
  );
  const onboardingDone = useConfigStore((st) => st.config?.has_completed_onboarding);
  const readSet = useMemo(() => new Set(store.readTokens), [store.readTokens]);
  const autoPopupSet = useMemo(() => new Set(store.autoPopupTokens), [store.autoPopupTokens]);
  const unreadCount = useMemo(() => countUnreadAnnouncements(store.items, readSet), [store.items, readSet]);
  const displayItems = useMemo(() => buildDisplayAnnouncementItems(store.items), [store.items]);

  // 存在未读且未自动弹过窗的重要公告（level === 'important'）时自动弹窗展示，避让首次欢迎引导。
  useEffect(() => {
    if (store.dialogOpen || onboardingDone === false) return;
    const tryAutoPopup = () => {
      if (document.visibilityState !== 'visible') return;
      const pending = findPendingImportantAnnouncements(store.items, readSet, autoPopupSet);
      if (pending.length === 0) return;
      store.openForImportantAutoPopup(pending.map((item) => announcementReadToken(item)));
    };
    tryAutoPopup();
    document.addEventListener('visibilitychange', tryAutoPopup);
    return () => document.removeEventListener('visibilitychange', tryAutoPopup);
  }, [store.dialogOpen, store.items, readSet, autoPopupSet, onboardingDone, store.openForImportantAutoPopup]);

  return { ...store, readSet, unreadCount, displayItems };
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
 * 居中单列「动态与公告」弹窗（620px 浮岛）：
 * 无多余分类 Tab，统一单列表混排不同样式 Item，点过即消左轨红点。
 */
export const AnnouncementHubDialog: React.FC<AnnouncementHubDialogProps> = ({ onNavigateTab }) => {
  const { s, t } = useTranslation();
  const data = useAnnouncementDialogData();
  const isRefreshingAll = useAccountStore((st) => st.isRefreshingAll);

  if (!data.dialogOpen) return null;

  const handleActivateItem = (item: StudioAnnouncement, targetUrl?: string) => {
    data.markItemRead(item);
    if (!targetUrl) return;
    const deepTab = parseStudioDeepLink(targetUrl);
    if (deepTab) {
      data.closeDialog();
      onNavigateTab(deepTab);
      return;
    }
    void StudioApi.openExternalURL(targetUrl);
  };

  const handleRefreshQuotas = (item: StudioAnnouncement) => {
    data.markItemRead(item);
    if (isRefreshingAll) return;
    void useAccountStore
      .getState()
      .refreshQuotas()
      .then(() => notify.success(s.announcementResetRefreshSuccess))
      .catch((err: unknown) => notify.error(t('announcementResetRefreshFailed', { error: formatErrorMessage(err) })));
  };

  return (
    <StudioDialogScaffold
      title={
        <div className="space-y-1">
          <div className="flex flex-wrap items-center gap-x-2 gap-y-0.5">
            <span className="font-semibold">{s.announcementDialogTitle}</span>
            {data.unreadCount > 0 && (
              <span className="whitespace-nowrap text-xs font-medium text-rose-600 dark:text-rose-400">
                {t('announcementUnreadCount', { count: data.unreadCount })}
              </span>
            )}
          </div>
          <p className="text-xs leading-snug text-[var(--studio-text-tertiary)]">{s.announcementDialogSubtitle}</p>
        </div>
      }
      icon={<Megaphone size={18} />}
      headerAccessory={
        <DialogHeaderActions
          unreadCount={data.unreadCount}
          loading={data.loading}
          onMarkAllRead={data.markAllRead}
          onRefresh={() => void data.loadFeed(true)}
        />
      }
      maxWidth={620}
      maxHeight="82vh"
      onDismiss={data.closeDialog}
      actionsClassName="justify-between"
      actions={
        <div className="flex w-full flex-wrap items-center justify-between gap-3 text-xs text-[var(--studio-text-tertiary)]">
          <StudioSwitch
            size="sm"
            checked={data.quietSidebar}
            onChange={data.setQuietSidebar}
            label={<span className="text-xs text-[var(--studio-text-secondary)]">{s.announcementQuietSidebarLabel}</span>}
          />
          <span>{s.announcementSyncIntervalHint}</span>
        </div>
      }
    >
      {data.displayItems.length === 0 ? (
        <DialogEmptyState />
      ) : (
        <div className="space-y-2.5">
          {data.displayItems.map((entry) => (
            <AnnouncementCard
              key={entry.announcement.id}
              item={entry.announcement}
              kind={entry.kind}
              isUnread={!data.readSet.has(announcementReadToken(entry.announcement))}
              isRefreshingQuotas={isRefreshingAll}
              onActivateItem={handleActivateItem}
              onOpenExternalOnly={(url) => void StudioApi.openExternalURL(url)}
              onRefreshQuotas={handleRefreshQuotas}
            />
          ))}
        </div>
      )}
    </StudioDialogScaffold>
  );
};
