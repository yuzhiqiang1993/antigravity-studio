import { useCallback } from 'react';
import type { AccountInfo } from '../../../types';
import type { AccountSwitchReport } from '../../../types/ipc';
import { StudioApi } from '../../../ipc/bindings';
import { useTranslation } from '../../../i18n';
import { notify } from '../../../stores/useNotificationStore';
import { useAccountStore } from '../../../stores/useAccountStore';
import { useConfigStore } from '../../../stores/useConfigStore';
import { useOverviewStore } from '../../../stores/useOverviewStore';
import { maskEmail, type AccountProxyConfig } from '../../../domain/quota/types';
import type { buildSwitchConfirmPayload } from '../dialogs/AccountSwitchDialog';

type AccountSwitchConfirmPayload = ReturnType<typeof buildSwitchConfirmPayload>;

export interface AccountDialogMutationsParams {
  onRefresh: () => void;
  accountToSwitch: AccountInfo | null;
  setAccountToSwitch: (acc: AccountInfo | null) => void;
  setShowSwitchModal: (show: boolean) => void;
  switchingAccountId: string | null;
  setSwitchingAccountId: (id: string | null) => void;
  beginSwitchFeedback: (accountId: string) => number;
  finishSwitchFeedback: (
    accountId: string,
    feedbackId: number,
    summary: string,
    kind: 'SUCCESS' | 'WARNING' | 'ERROR',
  ) => void;
  refreshHostActiveEmails: () => Promise<void>;
  refreshServingState: () => Promise<void>;
  isPrivacyMode: boolean;
  accountForProxy: AccountInfo | null;
  setShowProxyModal: (show: boolean) => void;
  setAccountForProxy: (acc: AccountInfo | null) => void;
  accountForTags: AccountInfo | null;
  setShowTagsModal: (show: boolean) => void;
  setAccountForTags: (acc: AccountInfo | null) => void;
  selectedTag: string | null;
  setSelectedTag: (tag: string | null) => void;
}

async function syncPostSwitchState(
  report: AccountSwitchReport | null,
  refreshHostActiveEmails: () => Promise<void>,
  refreshServingState: () => Promise<void>,
  onRefresh: () => void,
) {
  await StudioApi.syncHostAccounts().catch(() => []);
  await Promise.all([
    useOverviewStore.getState().fetchHosts(),
    refreshHostActiveEmails().catch(() => {}),
    refreshServingState(),
  ]);
  if (
    report &&
    (report.ide.status === 'CONFIRMED' ||
      report.ide.status === 'PENDING_RESTART' ||
      report.appCli.status === 'CONFIRMED' ||
      report.appCli.status === 'PENDING_RESTART')
  ) {
    await StudioApi.syncOfficialModels().catch(() => {});
    await useConfigStore.getState().fetchConfig();
  } else if (report) {
    await useConfigStore.getState().fetchConfig();
  }
  onRefresh();
}

function useSwitchConfirmMutation(
  params: AccountDialogMutationsParams,
  t: ReturnType<typeof useTranslation>['t'],
) {
  const {
    accountToSwitch,
    switchingAccountId,
    beginSwitchFeedback,
    setSwitchingAccountId,
    setShowSwitchModal,
    setAccountToSwitch,
    finishSwitchFeedback,
    refreshHostActiveEmails,
    refreshServingState,
    isPrivacyMode,
    onRefresh,
  } = params;

  return useCallback(
    async (payload: AccountSwitchConfirmPayload) => {
      const acc = accountToSwitch;
      if (!acc || switchingAccountId !== null) return;

      const switchedAccountId = acc.id;
      const feedbackId = beginSwitchFeedback(switchedAccountId);
      setSwitchingAccountId(switchedAccountId);
      setShowSwitchModal(false);
      setAccountToSwitch(null);
      notify.info(
        t('accountsSwitchStarted', {
          email: isPrivacyMode ? maskEmail(acc.profile?.email || '') : acc.profile?.email || acc.id,
        }),
      );
      try {
        const report = await StudioApi.switchAccount({
          targetAccountId: acc.id,
          applyToIde: payload.applyToIde,
          applyToAppCli: payload.applyToAppCli,
          restartIde: payload.restartIde,
          restartApp: payload.restartApp,
          restartVsCode: payload.restartVsCode,
        });
        const hasFailedTarget = Object.values(report?.targets ?? {}).some(
          (target) => target.status === 'FAILED',
        );
        const switched = report?.primaryAccountUpdated && report.overallStatus !== 'ERROR';
        const kind = switched ? (hasFailedTarget ? 'WARNING' : 'SUCCESS') : 'ERROR';
        const summary = switched
          ? t(hasFailedTarget ? 'noticeSwitchPartial' : 'accountsHostSwitchSuccess')
          : t(
              report?.overallStatus === 'WARNING'
                ? 'accountsSwitchPrimaryNotUpdated'
                : 'accountsHostSwitchFailed',
            );
        if (kind === 'SUCCESS') notify.success(summary);
        else if (kind === 'WARNING') notify.warning(summary);
        else notify.error(summary);
        finishSwitchFeedback(switchedAccountId, feedbackId, summary, kind);
        await syncPostSwitchState(report, refreshHostActiveEmails, refreshServingState, onRefresh);
      } catch {
        const message = t('accountsHostSwitchFailed');
        notify.error(message);
        finishSwitchFeedback(switchedAccountId, feedbackId, message, 'ERROR');
        await syncPostSwitchState(null, refreshHostActiveEmails, refreshServingState, onRefresh);
      } finally {
        setSwitchingAccountId(null);
      }
    },
    [
      accountToSwitch,
      switchingAccountId,
      beginSwitchFeedback,
      setSwitchingAccountId,
      setShowSwitchModal,
      setAccountToSwitch,
      finishSwitchFeedback,
      refreshHostActiveEmails,
      refreshServingState,
      isPrivacyMode,
      onRefresh,
      t,
    ],
  );
}

function useTagDialogMutations(
  params: AccountDialogMutationsParams,
  t: ReturnType<typeof useTranslation>['t'],
) {
  const {
    accountForTags,
    setShowTagsModal,
    setAccountForTags,
    selectedTag,
    setSelectedTag,
    onRefresh,
  } = params;

  const saveAccountTags = useCallback(
    async (tags: string[], note: string | null) => {
      if (!accountForTags) return;
      for (const tag of tags) {
        await StudioApi.createCustomTag(tag).catch(() => {});
      }
      await StudioApi.updateAccountTags(accountForTags.id, tags, note || '');
      await useAccountStore.getState().fetchCustomTags();
      setShowTagsModal(false);
      setAccountForTags(null);
      notify.success(t('accountsTagSaveSuccess'));
      onRefresh();
    },
    [accountForTags, setShowTagsModal, setAccountForTags, onRefresh, t],
  );

  const createCustomTag = useCallback(
    async (tag: string) => {
      await StudioApi.createCustomTag(tag);
      await useAccountStore.getState().fetchCustomTags();
      onRefresh();
    },
    [onRefresh],
  );

  const renameCustomTag = useCallback(
    async (oldTag: string, newTag: string) => {
      await StudioApi.renameCustomTag(oldTag, newTag);
      if (selectedTag === oldTag) setSelectedTag(newTag.trim());
      await useAccountStore.getState().fetchCustomTags();
      onRefresh();
    },
    [selectedTag, setSelectedTag, onRefresh],
  );

  const deleteCustomTag = useCallback(
    async (tag: string) => {
      await StudioApi.deleteCustomTag(tag);
      if (selectedTag === tag) setSelectedTag(null);
      await useAccountStore.getState().fetchCustomTags();
      onRefresh();
    },
    [selectedTag, setSelectedTag, onRefresh],
  );

  return { saveAccountTags, createCustomTag, renameCustomTag, deleteCustomTag };
}

function useAccountSettingMutations(
  params: AccountDialogMutationsParams,
  t: ReturnType<typeof useTranslation>['t'],
) {
  const { accountForProxy, setShowProxyModal, setAccountForProxy, onRefresh } = params;

  const saveProxyConfig = useCallback(
    async (cfg: AccountProxyConfig | null) => {
      if (!accountForProxy) return;
      await StudioApi.updateAccountProxyConfig(accountForProxy.id, cfg);
      setShowProxyModal(false);
      setAccountForProxy(null);
      onRefresh();
    },
    [accountForProxy, setShowProxyModal, setAccountForProxy, onRefresh],
  );

  const testProxyConfig = useCallback(
    async (cfg: AccountProxyConfig) => {
      if (!accountForProxy) {
        return { success: false, latencyMs: 0, error: t('commonUnknown') };
      }
      const res = await StudioApi.testAccountProxy(accountForProxy.id, cfg);
      return {
        success: Boolean(res?.success),
        latencyMs: res?.latency_ms ?? 0,
        warning: res?.warning || null,
        error: res?.error || null,
      };
    },
    [accountForProxy, t],
  );

  const saveQuotaRefreshConfig = useCallback(
    async (cfg: {
      enabled: boolean;
      activeIntervalSeconds: number;
      backgroundIntervalSeconds: number;
    }) => {
      await StudioApi.updateQuotaRefreshConfig(
        cfg.enabled,
        cfg.activeIntervalSeconds,
        cfg.backgroundIntervalSeconds,
      );
      await useConfigStore.getState().fetchConfig();
      notify.success(t('accountsQuotaRefreshConfigSaved'));
    },
    [t],
  );

  const openExternalUrl = useCallback((url: string) => {
    void StudioApi.openExternalURL(url).catch(() => {});
  }, []);

  return { saveProxyConfig, testProxyConfig, saveQuotaRefreshConfig, openExternalUrl };
}

export function useAccountDialogMutations(params: AccountDialogMutationsParams) {
  const { t } = useTranslation();
  const confirmAccountSwitch = useSwitchConfirmMutation(params, t);
  const tagMutations = useTagDialogMutations(params, t);
  const settingMutations = useAccountSettingMutations(params, t);

  return {
    confirmAccountSwitch,
    ...tagMutations,
    ...settingMutations,
  };
}

export type AccountDialogMutations = ReturnType<typeof useAccountDialogMutations>;
