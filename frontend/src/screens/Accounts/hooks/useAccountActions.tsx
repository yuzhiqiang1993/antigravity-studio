import { useCallback } from 'react';
import { AlertTriangle } from 'lucide-react';
import type { AccountInfo } from '../../../types';
import { StudioApi, type AccountExportFormat } from '../../../ipc/bindings';
import { useAccountStore } from '../../../stores/useAccountStore';
import { readErrorMessage } from '../../../utils/errorMessage';
import { notify } from '../../../stores/useNotificationStore';
import { TranslationParams, I18nKey, useTranslation } from '../../../i18n';
import { copyTextToClipboard } from '../../../utils/clipboard';
import { configSaveErrorMessage } from '../../../utils/configSave';
import { resolveActiveHostNamesForAccount } from '../../../domain/quota/accountActivity';
import { isAccountNeedsReauth } from '../../../domain/quota/accountAnomaly';
import { maskEmail } from '../../../domain/quota/types';

export interface UseAccountActionsParams {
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

  const { handleRefreshAllQuotas, handleRefreshSingleAccount } = useQuotaRefreshActions(t, isPrivacyMode);

  const handleDeleteAccount = useDeleteAccountAction(isPrivacyMode, resolvedHostEmails, language, t, onRefresh);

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

  const handleCopyEmail = useCallback((acc: AccountInfo) => {
    const email = acc.profile?.email || acc.id;
    void copyTextToClipboard(email, t('accountsEmailCopiedNotice'));
  }, [t]);

  return {
    handleRefreshAllQuotas,
    handleRefreshSingleAccount,
    handleDeleteAccount,
    handleTogglePin,
    handleCleanInvalidAccounts,
    handleAccountExport,
    handleCopyToken,
    handleCopyEmail,
  };
}

function useQuotaRefreshActions(t: (key: I18nKey, params?: TranslationParams) => string, isPrivacyMode: boolean) {
  const handleRefreshAllQuotas = useCallback(async () => {
    const store = useAccountStore.getState();
    if (store.isRefreshingAll) return;
    const hasRefreshableAccount = store.accounts.some(
      (account) => !isAccountNeedsReauth(account, store.quotas[account.id])
    );
    if (hasRefreshableAccount) {
      notify.info(t('accountsRefreshingTooltip'));
    }
    try {
      const results = Object.values(await useAccountStore.getState().refreshQuotas());
      const skipped = results.filter((result) => result.skipped);
      const failures = results.filter((result) => !result.skipped && !result.success);
      const attemptedCount = results.length - skipped.length;
      const successCount = attemptedCount - failures.length;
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
        notify[failures.length === attemptedCount ? 'error' : 'warning'](`${message}\n${details}`);
      } else if (attemptedCount > 0) {
        if (skipped.length > 0) {
          notify.success(t('noticeQuotasUpdatedWithSkipped', { successCount, skippedCount: skipped.length }));
        } else {
          notify.success(t('noticeQuotasUpdatedAll'));
        }
      } else if (skipped.length > 0) {
        notify.info(t('noticeQuotasRefreshAllSkipped', { skippedCount: skipped.length }));
      } else {
        notify.info(t('noticeQuotasRefreshEmpty'));
      }
    } catch (err: unknown) {
      notify.error(t('noticeQuotasUpdateFailedAll', { error: readErrorMessage(err) || t('commonError') }));
    }
  }, [isPrivacyMode, t]);

  const handleRefreshSingleAccount = useCallback(
    async (accountId: string) => {
      const state = useAccountStore.getState();
      if (state.singleRefreshingAccountIds.has(accountId)) return;
      try {
        const result = await state.refreshAccountQuota(accountId);
        if (!result.success) {
          notify.error(t('noticeQuotaRefreshFailedSingle', { error: result.message || t('commonError') }));
          return;
        }
        notify.success(t('noticeQuotaRefreshedSingle'));
      } catch (err: unknown) {
        notify.error(t('noticeQuotaRefreshFailedSingle', { error: readErrorMessage(err) || t('commonError') }));
      }
    },
    [t]
  );
  return { handleRefreshAllQuotas, handleRefreshSingleAccount };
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
                style={{ color: 'var(--studio-text-accent, #075985)' }}
              >
                {email}
              </span>
              {parts[1] ?? ''}
            </div>
            {isHostLoggedIn && (
              <div
                className="flex items-start gap-2 rounded-lg border px-3 py-2.5 text-xs leading-relaxed"
                style={{
                  backgroundColor: 'color-mix(in srgb, var(--studio-status-warning-container, #FBF0D9) 70%, transparent)',
                  borderColor: 'var(--studio-badge-warning-border, color-mix(in srgb, var(--studio-status-warning, #92400E) 30%, transparent))',
                  color: 'var(--studio-status-warning, #92400E)',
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
