import { useCallback } from 'react';
import { AlertTriangle } from 'lucide-react';
import type { AccountInfo } from '../../../types';
import type { AccountAvailabilityCheckResult, QuotaRefreshResult } from '../../../types/ipc';
import { StudioApi, type AccountExportFormat } from '../../../ipc/bindings';
import { useAccountStore } from '../../../stores/useAccountStore';
import { useAccountViewStore } from '../../../stores/useAccountViewStore';
import { readErrorMessage } from '../../../utils/errorMessage';
import { notify } from '../../../stores/useNotificationStore';
import { TranslationParams, I18nKey, useTranslation } from '../../../i18n';
import { copyTextToClipboard } from '../../../utils/clipboard';
import { configSaveErrorMessage } from '../../../utils/configSave';
import { resolveActiveHostNamesForAccount } from '../../../domain/quota/accountActivity';
import { skipBatchQuotaRefresh } from '../../../domain/quota/accountAnomaly';
import { maskEmail, type UltraTierPreference } from '../../../domain/quota/types';

interface UseAccountActionsParams {
  isPrivacyMode: boolean;
  exportMode: 'copy' | 'file' | null;
  exportAccountCount: number;
  resolvedHostEmails?: Record<string, string>;
  onRefresh: () => void;
}

/**
 * 封装账号主页的配额刷新、删除、置顶、失效清理、凭据复制与导出等业务操作。
 */
export function useAccountActions({
  isPrivacyMode,
  exportMode,
  exportAccountCount,
  resolvedHostEmails,
  onRefresh,
}: UseAccountActionsParams) {
  const { t, language } = useTranslation();

  const {
    handleRefreshAllQuotas,
    handleRefreshSingleAccount,
    handleCheckAccountAvailability,
  } = useQuotaRefreshActions(t, isPrivacyMode);

  const handleDeleteAccount = useDeleteAccountAction(isPrivacyMode, resolvedHostEmails, language, t, onRefresh);
  const { handleSaveAccountNote, handleDeleteAccountNote } = useAccountNoteActions(isPrivacyMode, t, onRefresh);

  const handleUpdateAccountUltraTier = useCallback(
    async (acc: AccountInfo, ultraTier: UltraTierPreference) => {
      const rawEmail = acc.profile?.email || acc.id;
      const email = isPrivacyMode ? maskEmail(rawEmail) : rawEmail;
      try {
        await StudioApi.updateAccountUltraTier(acc.id, ultraTier);
        await useAccountStore.getState().fetchAccounts();
        onRefresh();
        if (ultraTier === '') {
          notify.success(t('accountsUltraTierResetAutoNotice', { email }));
        } else {
          notify.success(t('accountsUltraTierSavedNotice', { email, tier: ultraTier === '20x' ? '20×' : '5×' }));
        }
      } catch (err: unknown) {
        notify.error(t('accountsUltraTierSaveFailedNotice', { error: readErrorMessage(err) || t('commonError') }));
      }
    },
    [isPrivacyMode, onRefresh, t],
  );

  const handleTogglePin = useCallback(
    async (accountId: string) => {
      try {
        await StudioApi.togglePinAccount(accountId);
        onRefresh();
        notify.success(t('noticePinUpdated'));
      } catch (err: unknown) {
        notify.error(readErrorMessage(err) || t('commonError'));
      }
    },
    [onRefresh, t]
  );

  const handleCleanInvalidAccounts = useCallback(async () => {
    try {
      const removed = await StudioApi.cleanInvalidAccounts();
      if (removed > 0) {
        notify.success(t('noticeCleanAccountsSuccess', { count: removed }));
      } else {
        notify.info(t('noticeCleanAccountsNone'));
      }
      onRefresh();
    } catch (err: unknown) {
      notify.error(readErrorMessage(err) || t('noticeCleanAccountsFailed', { error: t('commonError') }));
    }
  }, [onRefresh, t]);

  const { handleAccountExport, handleCopyToken } = useAccountExportActions(exportMode, exportAccountCount, t);

  return {
    handleRefreshAllQuotas,
    handleRefreshSingleAccount,
    handleCheckAccountAvailability,
    handleDeleteAccount,
    handleSaveAccountNote,
    handleDeleteAccountNote,
    handleUpdateAccountUltraTier,
    handleTogglePin,
    handleCleanInvalidAccounts,
    handleAccountExport,
    handleCopyToken,
  };
}

function useAccountExportActions(
  exportMode: UseAccountActionsParams['exportMode'],
  exportAccountCount: number,
  t: TranslateFn,
) {
  const handleAccountExport = useCallback(
    async (format: AccountExportFormat): Promise<boolean> => {
      if (!exportMode) return false;
      try {
        if (exportMode === 'file') {
          const title =
            format === 'cpa' && exportAccountCount > 1
              ? t('accountsExportDirectoryDialogTitle')
              : t('accountsExportDialogTitle');
          const path = await StudioApi.exportAccountsToFile(format, title);
          if (!path) return false;
          notify.success(t('accountsExportSuccessNotice', { filename: path }));
          return true;
        }
        const content = await StudioApi.exportAccountsForFormat(format);
        return await copyTextToClipboard(content, t('accountsExportCopiedNotice', { count: exportAccountCount }));
      } catch (error) {
        const key = exportMode === 'file' ? 'accountsExportFailedNotice' : 'accountsExportCopyFailedNotice';
        notify.error(t(key, { error: configSaveErrorMessage(error) }));
        return false;
      }
    },
    [exportAccountCount, exportMode, t]
  );

  const handleCopyToken = useCallback(
    async (acc: AccountInfo) => {
      try {
        const token = await StudioApi.getAccountToken(acc.id);
        await copyTextToClipboard(token, t('accountsExportCopiedNotice', { count: 1 }));
      } catch (error) {
        notify.error(t('accountsExportCopyFailedNotice', { error: configSaveErrorMessage(error) }));
      }
    },
    [t]
  );

  return { handleAccountExport, handleCopyToken };
}

function useAccountNoteActions(
  isPrivacyMode: boolean,
  t: TranslateFn,
  onRefresh: () => void,
) {
  const formatEmail = useCallback(
    (acc: AccountInfo) => {
      const raw = acc.profile?.email || acc.id;
      return isPrivacyMode ? maskEmail(raw) : raw;
    },
    [isPrivacyMode],
  );

  const handleSaveAccountNote = useCallback(
    async (acc: AccountInfo, note: string) => {
      const trimmed = note.trim();
      try {
        await StudioApi.updateAccountNote(acc.id, trimmed);
        await useAccountStore.getState().fetchAccounts();
        onRefresh();
        const isNoteHidden = useAccountViewStore.getState().cardViewConfig.noteMode === 'hidden';
        if (trimmed && isNoteHidden) {
          notify.info(t('accountsNoteSavedHiddenNotice', { email: formatEmail(acc) }));
        } else {
          notify.success(t('accountsNoteSavedNotice', { email: formatEmail(acc) }));
        }
      } catch (err: unknown) {
        notify.error(t('accountsNoteSaveFailedNotice', { error: readErrorMessage(err) || t('commonError') }));
        throw err;
      }
    },
    [formatEmail, onRefresh, t],
  );

  const handleDeleteAccountNote = useCallback(
    async (acc: AccountInfo) => {
      const previousNote = acc.custom_note?.trim() ?? '';
      if (!previousNote) return;
      const email = formatEmail(acc);
      try {
        await StudioApi.updateAccountNote(acc.id, '');
        await useAccountStore.getState().fetchAccounts();
        onRefresh();
        notify.info(t('accountsNoteDeletedNotice', { email }), 5000, {
          label: t('accountsNoteUndoAction'),
          onClick: async () => {
            try {
              await StudioApi.updateAccountNote(acc.id, previousNote);
              await useAccountStore.getState().fetchAccounts();
              onRefresh();
              notify.success(t('accountsNoteRestoredNotice', { email }));
            } catch (restoreErr: unknown) {
              notify.error(t('accountsNoteSaveFailedNotice', { error: readErrorMessage(restoreErr) || t('commonError') }));
            }
          },
        });
      } catch (err: unknown) {
        notify.error(t('accountsNoteSaveFailedNotice', { error: readErrorMessage(err) || t('commonError') }));
        throw err;
      }
    },
    [formatEmail, onRefresh, t],
  );

  return { handleSaveAccountNote, handleDeleteAccountNote };
}

type TranslateFn = (key: I18nKey, params?: TranslationParams) => string;

function formatBatchProbeSuffix(t: TranslateFn, results: QuotaRefreshResult[], checkAvailability: boolean): string {
  if (!checkAvailability) return '';
  const probed = results.filter((item) => !item.skipped && (item.probeExecuted || Boolean(item.probeStatus)));
  if (probed.length === 0) return '';
  let availableCount = 0;
  let suspendedCount = 0;
  let restrictedCount = 0;
  let inconclusiveCount = 0;
  for (const item of probed) {
    if (item.probeStatus === 'available') availableCount += 1;
    else if (item.probeStatus === 'suspended') suspendedCount += 1;
    else if (item.probeStatus === 'verification_required' || item.probeStatus === 'restricted') restrictedCount += 1;
    else if (item.probeStatus === 'inconclusive') inconclusiveCount += 1;
  }
  return t('accountsRefreshBatchProbeSummary', {
    availableCount,
    suspendedCount,
    restrictedCount,
    inconclusiveCount,
  });
}

function notifyBatchRefreshResult(
  t: TranslateFn,
  isPrivacyMode: boolean,
  results: QuotaRefreshResult[],
  checkAvailability: boolean,
) {
  const skipped = results.filter((result) => result.skipped);
  const failures = results.filter((result) => !result.skipped && !result.success);
  const attemptedCount = results.length - skipped.length;
  const successCount = attemptedCount - failures.length;
  const probeSuffix = formatBatchProbeSuffix(t, results, checkAvailability);
  if (failures.length > 0) {
    const message = skipped.length > 0
      ? t('noticeQuotasRefreshSummaryWithSkipped', {
          successCount,
          failedCount: failures.length,
          skippedCount: skipped.length,
        })
      : t('noticeQuotasRefreshSummary', {
          successCount,
          failedCount: failures.length,
        });
    const details = failures
      .map(
        (result) => `${isPrivacyMode ? maskEmail(result.email) : result.email || result.accountId}: ${result.message || t('commonError')}`
      )
      .join('\n');
    notify[failures.length === attemptedCount ? 'error' : 'warning'](`${message}${probeSuffix}\n${details}`);
    return;
  }
  if (attemptedCount > 0) {
    const base = skipped.length > 0
      ? t('noticeQuotasUpdatedWithSkipped', { successCount, skippedCount: skipped.length })
      : t('noticeQuotasUpdatedAll');
    const hasNewRestriction = checkAvailability && results.some(
      (item) => item.probeStatus === 'suspended' || item.probeStatus === 'verification_required' || item.probeStatus === 'restricted',
    );
    notify[hasNewRestriction ? 'warning' : 'success'](`${base}${probeSuffix}`);
    return;
  }
  if (skipped.length > 0) {
    notify.info(t('noticeQuotasRefreshAllSkipped', { skippedCount: skipped.length }));
    return;
  }
  notify.info(t('noticeQuotasRefreshEmpty'));
}

function notifySingleRefreshResult(t: TranslateFn, result: QuotaRefreshResult, checkAvailability?: boolean) {
  if (!result.success) {
    notify.error(t('noticeQuotaRefreshFailedSingle', { error: result.message || t('commonError') }));
    return;
  }
  if (checkAvailability) {
    if (result.probeStatus === 'suspended') {
      notify.error(t('accountsRefreshSingleProbeSuspendedNotice'));
      return;
    }
    if (result.probeStatus === 'verification_required') {
      notify.warning(t('accountsRefreshSingleProbeVerificationNotice'));
      return;
    }
    if (result.probeStatus === 'restricted') {
      notify.warning(t('accountsRefreshSingleProbeRestrictedNotice'));
      return;
    }
    if (result.probeStatus === 'inconclusive') {
      notify.info(t('accountsRefreshSingleProbeInconclusiveNotice', {
        detail: result.probeMessage || t('commonError'),
      }));
      return;
    }
  }
  notify.success(t('noticeQuotaRefreshedSingle'));
}

function notifyAvailabilityCheckResult(t: TranslateFn, isPrivacyMode: boolean, result: AccountAvailabilityCheckResult) {
  const rawEmail = result.email || result.accountId;
  const email = isPrivacyMode ? maskEmail(rawEmail) : rawEmail;
  if (result.status === 'available') {
    if (result.restoredFromSuspension) {
      notify.success(t('accountsAvailabilityRestoredNotice', { email }));
    } else {
      notify.success(t('accountsAvailabilityAvailableNotice', {
        email,
        modelId: result.modelId || 'streamGenerateContent',
      }));
    }
    return;
  }
  if (result.status === 'suspended') {
    notify.error(t('accountsAvailabilitySuspendedNotice', { email }));
    return;
  }
  if (result.status === 'verification_required') {
    notify.warning(t('accountsAvailabilityVerificationNotice', { email }));
    return;
  }
  if (result.status === 'restricted') {
    notify.warning(t('accountsAvailabilityRestrictedNotice', {
      email,
      detail: result.message || t('commonError'),
    }));
    return;
  }
  if (result.status === 'expired') {
    notify.warning(t('accountsAvailabilityExpiredNotice', { email }));
    return;
  }
  notify.info(t('accountsAvailabilityInconclusiveNotice', {
    email,
    detail: result.message || t('commonError'),
  }));
}

function useQuotaRefreshActions(t: TranslateFn, isPrivacyMode: boolean) {
  const handleRefreshAllQuotas = useCallback(async (checkAvailability?: boolean) => {
    const store = useAccountStore.getState();
    if (store.isRefreshingAll) return;
    const hasRefreshableAccount = store.accounts.some(
      (account) => !skipBatchQuotaRefresh(account, store.quotas[account.id])
    );
    if (hasRefreshableAccount) {
      notify.info(t('accountsRefreshingTooltip'));
    }
    try {
      const results = Object.values(await useAccountStore.getState().refreshQuotas(checkAvailability));
      notifyBatchRefreshResult(t, isPrivacyMode, results, checkAvailability === true);
    } catch (err: unknown) {
      notify.error(t('noticeQuotasUpdateFailedAll', { error: readErrorMessage(err) || t('commonError') }));
    }
  }, [isPrivacyMode, t]);

  const handleRefreshSingleAccount = useCallback(
    async (accountId: string, checkAvailability?: boolean) => {
      const state = useAccountStore.getState();
      if (state.singleRefreshingAccountIds.has(accountId) || state.checkingAvailabilityAccountIds.has(accountId)) {
        return;
      }
      try {
        const result = await state.refreshAccountQuota(accountId, checkAvailability);
        notifySingleRefreshResult(t, result, checkAvailability);
      } catch (err: unknown) {
        notify.error(t('noticeQuotaRefreshFailedSingle', { error: readErrorMessage(err) || t('commonError') }));
      }
    },
    [t]
  );

  const handleCheckAccountAvailability = useCallback(
    async (accountId: string) => {
      const state = useAccountStore.getState();
      if (state.singleRefreshingAccountIds.has(accountId) || state.checkingAvailabilityAccountIds.has(accountId)) {
        return;
      }
      notify.info(t('accountsAvailabilityCheckingNotice'));
      try {
        const result = await state.checkAccountAvailability(accountId);
        notifyAvailabilityCheckResult(t, isPrivacyMode, result);
      } catch (err: unknown) {
        notify.error(t('accountsAvailabilityCheckFailedNotice', { error: readErrorMessage(err) || t('commonError') }));
      }
    },
    [isPrivacyMode, t]
  );

  return { handleRefreshAllQuotas, handleRefreshSingleAccount, handleCheckAccountAvailability };
}

function useDeleteAccountAction(isPrivacyMode: boolean, resolvedHostEmails: Record<string, string> | undefined, language: string, t: (key: I18nKey, params?: TranslationParams) => string, onRefresh: () => void) {
  return useCallback(
    (acc: AccountInfo) => {
      const rawEmail = acc.profile?.email || acc.id;
      const email = isPrivacyMode ? maskEmail(rawEmail) : rawEmail;
      const activeHostNames = resolveActiveHostNamesForAccount(acc, resolvedHostEmails);
      const isHostLoggedIn = activeHostNames.length > 0;
      const hostList = activeHostNames.join(language === 'en-US' ? ', ' : '、');
      const template = t('accountsDeleteConfirmMsg');
      const parts = template.split('$email');

      notify.confirm({
        title: isHostLoggedIn
          ? t('accountsDeleteActiveHostTitle')
          : t('accountsDeleteConfirmTitle'),
        confirmLabel: isHostLoggedIn
          ? t('accountsDeleteActiveHostConfirmBtn')
          : t('accountsDeleteConfirmBtn'),
        message: (
          <div className="space-y-3">
            <div>
              {parts[0]}
              <span
                className="font-medium select-all"
                style={{ color: 'var(--studio-text-accent)' }}
              >
                {email}
              </span>
              {parts[1] ?? ''}
            </div>
            {isHostLoggedIn && (
              <div
                className="flex items-start gap-2 rounded-lg border px-3 py-2.5 text-xs leading-relaxed"
                style={{
                  backgroundColor: 'color-mix(in srgb, var(--studio-status-warning-container) 70%, transparent)',
                  borderColor: 'var(--studio-badge-warning-border)',
                  color: 'var(--studio-status-warning)',
                }}
              >
                <AlertTriangle size={15} className="mt-0.5 shrink-0" />
                <span>{t('accountsDeleteActiveHostWarning', { hosts: hostList })}</span>
              </div>
            )}
          </div>
        ),
        isDestructive: true,
        onConfirm: async () => {
          try {
            await StudioApi.deleteAccount(acc.id);
            if (acc.profile?.email) {
              useAccountStore.getState().markHostSyncSuppressed(acc.profile.email);
            }
            onRefresh();
            notify.success(t('noticeAccountRemoved'));
          } catch (err: unknown) {
            notify.error(readErrorMessage(err) || t('commonError'));
          }
        },
      });
    },
    [isPrivacyMode, language, onRefresh, resolvedHostEmails, t]
  );
}
