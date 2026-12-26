import React, { useEffect, useMemo } from 'react';
import { ArrowRight, Megaphone } from 'lucide-react';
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
import { AnnouncementDetailView } from './AnnouncementDetailView';
import {
  announcementReadToken,
  findPendingImportantAnnouncements,
  parseStudioDeepLink,
} from '../../domain/announcements/announcementLogic';

interface AnnouncementHubDialogProps {
  currentTab: NavTab;
  onNavigateTab: (tab: NavTab) => void;
}

function useImportantAnnouncementPopup(currentTab: NavTab) {
  const store = useAnnouncementStore(
    useShallow((st) => ({
      items: st.items,
      importantPopupId: st.importantPopupId,
      readTokens: st.readTokens,
      autoPopupTokens: st.autoPopupTokens,
      openForImportantAutoPopup: st.openForImportantAutoPopup,
      closeImportantPopup: st.closeImportantPopup,
      selectItem: st.selectItem,
      markItemRead: st.markItemRead,
    })),
  );
  const onboardingDone = useConfigStore((st) => st.config?.has_completed_onboarding);
  const readSet = useMemo(() => new Set(store.readTokens), [store.readTokens]);
  const autoPopupSet = useMemo(() => new Set(store.autoPopupTokens), [store.autoPopupTokens]);

  useEffect(() => {
    if (store.importantPopupId || onboardingDone === false || currentTab === 'announcements') return;
    const tryAutoPopup = () => {
      if (document.visibilityState !== 'visible') return;
      const pending = findPendingImportantAnnouncements(store.items, readSet, autoPopupSet);
      if (pending.length === 0) return;
      store.openForImportantAutoPopup(
        pending.map((item) => announcementReadToken(item)),
        pending[0].id,
      );
    };
    tryAutoPopup();
    document.addEventListener('visibilitychange', tryAutoPopup);
    return () => document.removeEventListener('visibilitychange', tryAutoPopup);
  }, [
    store.importantPopupId,
    store.items,
    readSet,
    autoPopupSet,
    onboardingDone,
    currentTab,
    store.openForImportantAutoPopup,
  ]);

  const activeItem = useMemo(
    () => (store.importantPopupId ? store.items.find((item) => item.id === store.importantPopupId) ?? null : null),
    [store.items, store.importantPopupId],
  );

  return { ...store, activeItem };
}

/**
 * 重要公告（level === 'important'）自动聚焦弹窗：
 * 仅在存在未读且未弹过窗的重要公告、窗口可见、避让首次欢迎引导且不在公告页时自动弹出，
 * 聚焦展示该条重要公告全文（支持自由划选复制与提示词一键复制）。
 */
export const AnnouncementHubDialog: React.FC<AnnouncementHubDialogProps> = ({
  currentTab,
  onNavigateTab,
}) => {
  const { s, t } = useTranslation();
  const { activeItem, markItemRead, selectItem, closeImportantPopup } = useImportantAnnouncementPopup(currentTab);
  const isRefreshingAll = useAccountStore((st) => st.isRefreshingAll);

  if (!activeItem) return null;

  const handleDismiss = () => {
    markItemRead(activeItem);
    closeImportantPopup();
  };

  const handleOpenAction = (url: string) => {
    markItemRead(activeItem);
    const deepTab = parseStudioDeepLink(url);
    if (deepTab) {
      closeImportantPopup();
      onNavigateTab(deepTab);
      return;
    }
    void StudioApi.openExternalURL(url);
  };

  const handleOpenAllAnnouncements = () => {
    markItemRead(activeItem);
    selectItem(activeItem.id);
    closeImportantPopup();
    onNavigateTab('announcements');
  };

  const handleRefreshQuotas = (item: StudioAnnouncement) => {
    markItemRead(item);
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
      icon={<Megaphone size={18} />}
      maxWidth={600}
      maxHeight="82vh"
      onDismiss={handleDismiss}
      actionsClassName="justify-between"
      actions={
        <div className="flex w-full items-center justify-between gap-3">
          <button
            type="button"
            onClick={handleOpenAllAnnouncements}
            className="inline-flex cursor-pointer items-center gap-1 text-xs font-medium text-[var(--studio-text-accent)] hover:underline"
          >
            <span>{s.announcementDialogTitle}</span>
            <ArrowRight size={13} />
          </button>
          <button
            type="button"
            onClick={handleDismiss}
            className="inline-flex h-8 cursor-pointer items-center rounded-lg bg-[var(--md-sys-color-primary)] px-4 text-xs font-medium text-[var(--md-sys-color-on-primary)] transition-opacity hover:opacity-90"
          >
            {s.commonGotIt}
          </button>
        </div>
      }
    >
      <AnnouncementDetailView
        item={activeItem}
        compact
        isRefreshingQuotas={isRefreshingAll}
        onOpenAction={handleOpenAction}
        onOpenExternalOnly={(url) => void StudioApi.openExternalURL(url)}
        onRefreshQuotas={handleRefreshQuotas}
      />
    </StudioDialogScaffold>
  );
};
