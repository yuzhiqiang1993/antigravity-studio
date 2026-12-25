import { useCallback, useRef } from 'react';
import type { AccountInfo } from '../../../types';
import type { AccountSwitchReport } from '../../../types/ipc';
import { StudioApi } from '../../../ipc/bindings';
import { useTranslation } from '../../../i18n';
import { notify } from '../../../stores/useNotificationStore';
import { useAccountStore } from '../../../stores/useAccountStore';
import { useConfigStore } from '../../../stores/useConfigStore';
import { useBrowserProfileStore } from '../../../stores/useBrowserProfileStore';
import { useOverviewStore } from '../../../stores/useOverviewStore';
import { maskEmail, type AccountProxyConfig } from '../../../domain/quota/types';
import type { AccountSwitchConfirmPayload } from '../dialogs/AccountSwitchDialog';
import type { AccountSwitchBridge } from './useAccountSwitchFeedback';

interface AccountDialogMutationsParams extends AccountSwitchBridge {
  onRefresh: () => void;
  accountToSwitch: AccountInfo | null;
  setAccountToSwitch: (acc: AccountInfo | null) => void;
  setShowSwitchModal: (show: boolean) => void;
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
    refreshServingState().catch(() => {}),
  ]);
  if (
    report &&
    (report.ide.status === 'CONFIRMED' ||
      report.ide.status === 'PENDING_RESTART' ||
      report.appCli.status === 'CONFIRMED' ||
      report.appCli.status === 'PENDING_RESTART')
  ) {
    await StudioApi.syncOfficialModels().catch(() => {});
  }
  if (report) await useConfigStore.getState().fetchConfig();
  await onRefresh();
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

  const switchPending = useRef(false);
  return useCallback(
    async (payload: AccountSwitchConfirmPayload) => {
      const acc = accountToSwitch;
      if (!acc || switchingAccountId !== null || switchPending.current) return;
      switchPending.current = true;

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
        const report = await StudioApi.switchAccount({ ...payload, targetAccountId: acc.id }).catch(() => null);
        if (!report) {
          // 首次续期可能刚确认缺少权限。按后端脱敏状态展示修复入口，避免透出原始 RPC 错误。
          const accounts = await StudioApi.getAccounts().catch(() => []);
          const target = accounts.find((item) => item.id === acc.id);
          if (target?.needs_aicode_reauth) {
            finishSwitchFeedback(switchedAccountId, feedbackId, t('accountsAICodeRequired'), 'ERROR');
            setAccountToSwitch(target);
            setShowSwitchModal(true);
            return;
          }
        }
        const targets = report?.targets;
        const app = targets?.app;
        const kind = report?.primaryAccountUpdated ? report.overallStatus : 'ERROR';
        const isAppPending = kind === 'WARNING' && app?.status === 'PENDING_RESTART';
        let summary = t('accountsHostSwitchSuccess');
        if (targets?.shared_file?.status === 'FAILED' && targets.system?.status !== 'CONFIGURED') {
          summary = t('accountsSwitchSharedFailed');
        } else if (kind === 'ERROR') {
          summary = t(report?.overallStatus === 'WARNING' ? 'accountsSwitchPrimaryNotUpdated' : 'accountsHostSwitchFailed');
        } else if (kind === 'WARNING') {
          if (app?.status === 'FAILED' && app.actualEmail) summary = t('accountsSwitchAppMismatch');
          else if (isAppPending) summary = t('accountsSwitchAppPending');
          else summary = t('noticeSwitchPartial');
        }
        if (kind === 'SUCCESS') notify.success(summary);
        else if (kind === 'ERROR') notify.error(summary);
        else if (!isAppPending) notify.warning(summary);
        finishSwitchFeedback(switchedAccountId, feedbackId, summary, kind);
        // 宿主切换已经结束，后续刷新失败不能改写切换结果或再次触发同步。
        await syncPostSwitchState(report, refreshHostActiveEmails, refreshServingState, onRefresh).catch((error) => {
          console.warn('[AccountsScreen] post-switch refresh failed:', error);
        });
      } finally {
        switchPending.current = false;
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
      const targetId = accountForProxy.id;
      await StudioApi.updateAccountProxyConfig(targetId, cfg);
      setShowProxyModal(false);
      setAccountForProxy(null);
      await useAccountStore.getState().fetchAccounts();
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
        regionCode: res?.region_code || null,
        countryName: res?.country_name || null,
      };
    },
    [accountForProxy, t],
  );

  const saveQuotaRefreshConfig = useCallback(
    async (cfg: {
      enabled: boolean;
      backgroundEnabled: boolean;
      activeIntervalSeconds: number;
      backgroundIntervalSeconds: number;
    }) => {
      await StudioApi.updateQuotaRefreshConfig(
        cfg.enabled,
        cfg.activeIntervalSeconds,
        cfg.backgroundIntervalSeconds,
        cfg.backgroundEnabled,
      );
      await useConfigStore.getState().fetchConfig();
      notify.success(t('accountsQuotaRefreshConfigSaved'));
    },
    [t],
  );

  const openExternalUrl = useCallback((url: string) => {
    void useBrowserProfileStore.getState().openExternalUrl(url, { silentSuccess: true });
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
