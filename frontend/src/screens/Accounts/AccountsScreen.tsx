import React, { useEffect } from 'react';
import { maskEmail } from '../../domain/quota/types';
import { useUsageStore } from '../../stores/useUsageStore';
import { BROWSER_REFRESH_INTERVAL_MS, useBrowserProfileStore } from '../../stores/useBrowserProfileStore';
import { AccountsToolbarSection } from './components/AccountsToolbarSection';
import { AccountsGridSection } from './components/AccountsGridSection';
import { AccountsDialogsHost } from './dialogs/AccountsDialogsHost';
import { useAccountsDialogState } from './hooks/useAccountsDialogState';
import { useAccountSwitchAction } from './hooks/useAccountSwitchAction';
import {
  useAccountsView,
  useScreenRelay,
  useAccountList,
  useAccountCommands,
  useCardHandlers,
  type AccountsScreenProps,
} from './hooks/useAccountsScreenModel';

export type { AccountsScreenProps };

const AccountExportDialog = React.lazy(() =>
  import('./dialogs/AccountExportDialog').then((m) => ({ default: m.AccountExportDialog }))
);

const AccountAPIDebugDialog = React.lazy(() =>
  import('./dialogs/AccountAPIDebugDialog').then((m) => ({ default: m.AccountAPIDebugDialog }))
);

export const AccountsScreen: React.FC<AccountsScreenProps> = (props) => {
  const view = useAccountsView();
  const dialogActions = useAccountDialogActions(view);
  const relay = useScreenRelay(view, dialogActions);
  const list = useAccountList(view, relay);
  const commands = useAccountCommands(props, view, dialogActions, relay);
  const { stableHandlers } = useCardHandlers(props, dialogActions, commands);

  const { isDebugMode, accounts, isPrivacyMode } = view;
  const {
    exportAccountCount, handleAccountExport, handleRefreshAllQuotas, handleRefreshSingleAccount,
    handleSaveAccountNote, handleDeleteAccountNote,
  } = commands;
  const {
    exportMode, setExportMode, debugAccount, setDebugAccount,
    switchingAccountId, switchFeedbackByAccountId,
  } = dialogActions;

  useAccountsScreenLifecycle(dialogActions.showBrowserProfilesModal);

  return (
    <div className="flex flex-col h-full overflow-hidden bg-transparent select-none">
      <AccountsToolbarSection
        view={view}
        dialogs={dialogActions}
        relay={relay}
        list={list}
        commands={commands}
        exportAccountCount={exportAccountCount}
        onCopyAllAccounts={() => setExportMode('copy')}
        onExportAccountsToFile={() => setExportMode('file')}
        onOpenQuotaValue={props.onOpenQuotaValue}
      />

      <AccountsGridSection
        hasNavigateToSession={Boolean(props.onNavigateToSession)}
        view={view}
        relay={relay}
        list={list}
        switchingAccountId={switchingAccountId}
        switchFeedbackByAccountId={switchFeedbackByAccountId}
        stableHandlers={stableHandlers}
      />

      <React.Suspense fallback={null}>
        {exportMode && (
          <AccountExportDialog
            mode={exportMode}
            accountCount={exportAccountCount}
            onConfirm={handleAccountExport}
            onDismiss={() => setExportMode(null)}
          />
        )}
        {isDebugMode && debugAccount && accounts.some((acc) => acc.id === debugAccount.id) && (
          <AccountAPIDebugDialog
            key={debugAccount.id}
            accountId={debugAccount.id}
            accountEmail={isPrivacyMode ? maskEmail(debugAccount.email) : debugAccount.email}
            onDismiss={() => setDebugAccount(null)}
          />
        )}
        <AccountsDialogsHost
          view={view}
          list={list}
          dialogs={dialogActions}
          relay={relay}
          commands={{
            onRefresh: props.onRefresh ?? (() => {}),
            onRefreshAllQuotas: handleRefreshAllQuotas,
            onRefreshSingleAccount: handleRefreshSingleAccount,
            onSaveAccountNote: handleSaveAccountNote,
            onDeleteAccountNote: handleDeleteAccountNote,
          }}
        />
      </React.Suspense>
    </div>
  );
};

function useAccountsScreenLifecycle(browserDialogOpen: boolean) {
  const hasRunningBrowsers = useBrowserProfileStore(
    (st) => Boolean(st.snapshot?.managed_profiles.some((p) => p.is_running)),
  );

  useEffect(() => {
    const st = useUsageStore.getState();
    if (st.quotaValueReport === null && !st.quotaValueLoading) {
      void st.loadQuotaValueEstimates(false).catch(() => {});
    }
    void useBrowserProfileStore.getState().ensureLoaded();
  }, []);

  // 管理弹窗打开时由弹窗接管焦点刷新和轮询。
  useEffect(() => {
    if (browserDialogOpen) return;
    const onFocus = () => {
      const browserState = useBrowserProfileStore.getState();
      if (browserState.snapshot?.managed_profiles.length) {
        void browserState.refresh();
      }
    };
    window.addEventListener('focus', onFocus);
    return () => window.removeEventListener('focus', onFocus);
  }, [browserDialogOpen]);

  useEffect(() => {
    if (browserDialogOpen || !hasRunningBrowsers) return;
    const timer = window.setInterval(() => {
      if (!document.hidden) {
        void useBrowserProfileStore.getState().refresh();
      }
    }, BROWSER_REFRESH_INTERVAL_MS);
    return () => window.clearInterval(timer);
  }, [browserDialogOpen, hasRunningBrowsers]);
}

function useAccountDialogActions(
  { isDebugMode, t }: ReturnType<typeof useAccountsView>
) {
  const dialogState = useAccountsDialogState({ isDebugMode });
  const { setDebugAccount } = dialogState;

  useEffect(() => {
    if (!isDebugMode) setDebugAccount(null);
  }, [isDebugMode, setDebugAccount]);

  const switchAction = useAccountSwitchAction(t('accountsSwitching'));
  return { ...dialogState, ...switchAction };
}
