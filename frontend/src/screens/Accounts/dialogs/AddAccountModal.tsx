import React, { useEffect, useMemo, useRef, useState } from 'react';
import { Key } from 'lucide-react';
import { StudioApi } from '../../../ipc/bindings';
import { StudioEvents } from '../../../ipc/events';
import { translateMessage, useTranslation } from '../../../i18n';
import { useThemeStore } from '../../../stores/useThemeStore';
import { useBrowserProfileStore } from '../../../stores/useBrowserProfileStore';
import { COPY_FEEDBACK_MS, useCopyFeedback } from '../../../hooks/useCopyFeedback';
import { readErrorMessage } from '../../../utils/errorMessage';
import { notify } from '../../../stores/useNotificationStore';
import type { BrowserLaunchTarget } from '../../../types/ipc';
import { resolveEffectiveTarget } from '../../../domain/browser/targetDisplay';
import { StudioDialogScaffold } from '../../../components/ui/StudioDialogScaffold';
import { StudioButton } from '../../../components/ui/StudioButton';
import { mergeCredentialFiles, parseRefreshTokenInput } from '../lib/refreshTokenParser';
import {
  type AddAccountMode,
  renderAuthorization,
  renderCredentialImport,
  renderModePicker,
} from './AddAccountModalSections';

interface AddAccountModalProps {
  isOpen: boolean;
  reauthAccountId?: string;
  onClose: () => void;
  onSuccess: () => void;
}

export const AddAccountModal: React.FC<AddAccountModalProps> = (props) => {
  const { isOpen } = props;

  const accountEntryDraftState = useAccountEntryDraft(props);
  const { t, handleClose, isAuthorizing, isSubmittingManual, mode } = accountEntryDraftState;
  const authorizationFlowState = useAuthorizationFlow(props, accountEntryDraftState);
  const credentialImportState = useCredentialImport(props, accountEntryDraftState);

  if (!isOpen) return null;

  const importPreviewState = importPreview(accountEntryDraftState);

  return (
    <StudioDialogScaffold
      title={t(props.reauthAccountId ? 'accountsAnomalyReauthAction' : 'accountsAddDialogTitle')}
      subtitle={props.reauthAccountId ? t('accountsAICodeRequired') : t('accountsSubtitle')}
      icon={<Key size={18} style={{ color: 'var(--md-sys-color-primary)' }} />}
      maxWidth={560}
      onDismiss={handleClose}
      disableBackdropClose={isAuthorizing || isSubmittingManual}
      actions={
        <div className="flex items-center justify-end gap-2.5">
          <StudioButton
            type="button"
            variant="outlined"
            size="sm"
            disabled={isSubmittingManual}
            onClick={handleClose}
          >
            {t('commonCancel')}
          </StudioButton>
        </div>
      }
    >
      <div className="space-y-4 pt-1">
        {!props.reauthAccountId && renderModePicker(accountEntryDraftState)}

        {mode === 'BROWSER_OAUTH' && (
          renderAuthorization(accountEntryDraftState, authorizationFlowState)
        )}

        {mode === 'MANUAL_TOKEN' && (
          renderCredentialImport(accountEntryDraftState, credentialImportState, importPreviewState)
        )}
      </div>
    </StudioDialogScaffold>
  );
};

function useAccountEntryDraft(
  { onClose, reauthAccountId, isOpen }: AddAccountModalProps
) {
  const { t, language } = useTranslation();
  const browserSnapshot = useBrowserProfileStore((st) => st.snapshot);

  const [mode, setMode] = useState<AddAccountMode>('BROWSER_OAUTH');
  const [isAuthorizing, setIsAuthorizing] = useState(false);
  const [authUrl, setAuthUrl] = useState<string | null>(null);
  const { copiedKey, triggerCopy, clear: clearUrlCopied } = useCopyFeedback<'url'>(COPY_FEEDBACK_MS.extended);
  const urlCopied = copiedKey === 'url';
  const [manualCallback, setManualCallback] = useState('');
  const [isSubmittingCallback, setIsSubmittingCallback] = useState(false);

  const [tokenInput, setTokenInput] = useState('');
  const [isSubmittingManual, setIsSubmittingManual] = useState(false);
  const [oauthBrowserTarget, setOAuthBrowserTarget] = useState<BrowserLaunchTarget>(() =>
    resolveEffectiveTarget(browserSnapshot, reauthAccountId),
  );
  const [autoBindOAuthBrowser, setAutoBindOAuthBrowser] = useState(true);
  const [browserTargetTouched, setBrowserTargetTouched] = useState(false);

  const fileInputRef = useRef<HTMLInputElement | null>(null);

  useEffect(() => {
    if (!isOpen) return;
    void useBrowserProfileStore.getState().ensureLoaded();
  }, [isOpen]);

  useEffect(() => {
    if (!isOpen || browserTargetTouched) return;
    setOAuthBrowserTarget(resolveEffectiveTarget(browserSnapshot, reauthAccountId));
  }, [isOpen, browserSnapshot, reauthAccountId, browserTargetTouched]);

  const handleSelectOAuthBrowserTarget = (next: BrowserLaunchTarget) => {
    setBrowserTargetTouched(true);
    setOAuthBrowserTarget(next);
  };

  const { entries: parsedEntries, error: tokenInputError } = useMemo(
    () => parseRefreshTokenInput(tokenInput, language),
    [tokenInput, language],
  );
  const recognizedCount = parsedEntries.length;

  const resetAll = () => {
    if (isAuthorizing || authUrl) {
      StudioApi.cancelOAuthFlow().catch(() => { });
    }
    setMode('BROWSER_OAUTH');
    setIsAuthorizing(false);
    setAuthUrl(null);
    clearUrlCopied();
    setManualCallback('');
    setIsSubmittingCallback(false);
    setTokenInput('');
    setIsSubmittingManual(false);
    setBrowserTargetTouched(false);
    setAutoBindOAuthBrowser(true);
  };

  const handleClose = () => {
    if (isSubmittingManual) return;
    resetAll();
    onClose();
  };
  return {
    setIsAuthorizing, setAuthUrl, triggerUrlCopy: triggerCopy, t, language, authUrl, manualCallback,
    setIsSubmittingCallback, resetAll, recognizedCount, isSubmittingManual, setIsSubmittingManual,
    tokenInput, setTokenInput, parsedEntries, handleClose, isAuthorizing, setMode, mode, urlCopied,
    setManualCallback, isSubmittingCallback, fileInputRef, tokenInputError,
    isReauth: Boolean(reauthAccountId),
    oauthBrowserTarget,
    setOAuthBrowserTarget: handleSelectOAuthBrowserTarget,
    autoBindOAuthBrowser,
    setAutoBindOAuthBrowser,
  };
}

function awaitOAuthCompletion(
  t: ReturnType<typeof useTranslation>['t'],
  setIsAuthorizing: (v: boolean) => void,
  onSuccess: () => void,
  onClose: () => void,
) {
  StudioApi.waitForOAuthResult(180)
    .then((acc) => {
      if (!acc) return;
      notify.success(t('accountsAuthSuccess'));
      setIsAuthorizing(false);
      void useBrowserProfileStore.getState().refresh();
      onSuccess();
      onClose();
    })
    .catch((waitErr: unknown) => {
      const msg = typeof waitErr === 'string' ? waitErr : (readErrorMessage(waitErr) || '');
      if (/取消|cancel/i.test(msg)) return;
      setIsAuthorizing(false);
      if (msg) {
        notify.error(t('accountsAddAuthIncomplete', { error: msg }));
      } else {
        console.warn('[AddAccountModal] waitForOAuthResult error:', waitErr);
      }
    });
}

function useAuthorizationFlow(
  { isOpen, onSuccess, onClose, reauthAccountId }: AddAccountModalProps,
  { setIsAuthorizing, setAuthUrl, triggerUrlCopy, t, authUrl, manualCallback,
    setIsSubmittingCallback, resetAll, oauthBrowserTarget, autoBindOAuthBrowser }: ReturnType<typeof useAccountEntryDraft>
) {
  useOAuthCompletion(isOpen, onSuccess, onClose, setIsAuthorizing);

  const startOAuth = async (openBrowser: boolean) => {
    try {
      const opts = {
        // 统一由前端经 useBrowserProfileStore.openExternalUrl 打开，确保失效回退与认证代理跳过提示完整触达用户。
        open_browser: false,
        target: oauthBrowserTarget,
        auto_bind_account: !reauthAccountId && autoBindOAuthBrowser && oauthBrowserTarget.mode !== 'system_default',
      };
      const res = reauthAccountId
        ? await StudioApi.startAccountReauthorizationWithOptions(reauthAccountId, opts)
        : await StudioApi.startGoogleOAuthWithOptions(opts);
      if (!res || !res.auth_url) {
        notify.error(t('accountsAuthFailed'));
        return;
      }
      setAuthUrl(res.auth_url);
      setIsAuthorizing(true);

      if (openBrowser) {
        void useBrowserProfileStore.getState().openExternalUrl(res.auth_url, {
          accountId: reauthAccountId,
          overrideTarget: oauthBrowserTarget,
          silentSuccess: true,
        });
      } else if (await triggerUrlCopy('url', res.auth_url)) {
        notify.success(t('noticeAuthLinkCopiedBrowser'));
      } else {
        notify.info(t('accountsAddAuthLinkReady'));
      }
      awaitOAuthCompletion(t, setIsAuthorizing, onSuccess, onClose);
    } catch (err: unknown) {
      notify.error(t('accountsAddErrorDetail', {
        summary: t('accountsAuthFailed'), error: readErrorMessage(err) || t('commonUnknownError'),
      }));
    }
  };

  const handleCopyAuthUrl = async () => {
    if (authUrl && authUrl.trim() !== '') {
      if (await triggerUrlCopy('url', authUrl)) {
        notify.success(t('noticeAuthLinkCopied'));
      } else {
        notify.error(t('accountsAddCopyFailed'));
      }
    } else {
      await startOAuth(false);
    }
  };

  const handleCancelAuth = async () => {
    try {
      await StudioApi.cancelOAuthFlow();
    } catch { }
    setIsAuthorizing(false);
  };

  const submitManualCallback = async () => {
    if (manualCallback.trim() === '') return;
    setIsSubmittingCallback(true);
    try {
      await StudioApi.submitOAuthCode(manualCallback.trim());
      notify.success(t('accountsAddAuthorized'));
      void useBrowserProfileStore.getState().refresh();
      resetAll();
      onSuccess();
      onClose();
    } catch (err: unknown) {
      notify.error(t('accountsAddCodeInvalid', { error: readErrorMessage(err) || t('accountsAddCheckCallback') }));
    } finally {
      setIsSubmittingCallback(false);
    }
  };
  return { startOAuth, handleCopyAuthUrl, handleCancelAuth, submitManualCallback };
}

function useCredentialImport(
  { onSuccess, onClose }: AddAccountModalProps,
  { recognizedCount, isSubmittingManual, setIsSubmittingManual, tokenInput, resetAll, setTokenInput, t, language }: ReturnType<typeof useAccountEntryDraft>
) {
  const handleImportTokens = async () => {
    if (recognizedCount === 0 || isSubmittingManual) return;
    setIsSubmittingManual(true);
    try {
      const res = await StudioApi.importBatchInput(tokenInput);
      if (res && res.success_count > 0 && res.failed_count === 0) {
        notify.success(t('accountsAddImported', { count: res.success_count }));
        resetAll();
        onSuccess();
        onClose();
      } else if (res && res.success_count > 0 && res.failed_count > 0) {
        notify.success(t('accountsAddImportedPartial', { success: res.success_count, failed: res.failed_count }));
        resetAll();
        onSuccess();
        onClose();
      } else if (res && res.failed_count > 0) {
        const summary = t('accountsAddImportRejected');
        notify.error(res.errors?.length ? t('accountsAddErrorDetail', { summary, error: res.errors[0] }) : summary);
      } else {
        notify.error(t('accountsAddNoCredentials'));
      }
    } catch (err: unknown) {
      notify.error(t('accountsAddImportFailed', { error: readErrorMessage(err) || t('accountsAddCheckToken') }));
    } finally {
      setIsSubmittingManual(false);
    }
  };

  const handlePickJsonFiles = async (files: File[]) => {
    try {
      const content = files.length === 1 ? await files[0].text() : await mergeCredentialFiles(files, language);
      if (content.trim() !== '') {
        setTokenInput(content);
        notify.success(t('accountsImportFilesLoadedNotice', { count: files.length }));
      }
    } catch (error) {
      notify.error(t('accountsImportReadFailedNotice', { error: error instanceof Error ? error.message : String(error) }));
    }
  };

  const handlePasteFromClipboard = async () => {
    try {
      const text = await navigator.clipboard.readText();
      if (text && text.trim() !== '') {
        setTokenInput(text);
      } else {
        notify.info(t('accountsAddClipboardEmpty'));
      }
    } catch {
      notify.error(t('accountsAddClipboardFailed'));
    }
  };
  return { handlePasteFromClipboard, handlePickJsonFiles, handleImportTokens };
}

function importPreview(
  { parsedEntries, recognizedCount, t }: ReturnType<typeof useAccountEntryDraft>
) {
  const emails = parsedEntries
    .map((e) => e.email)
    .filter((e): e is string => !!e && e.trim() !== '');

  const previewText =
    emails.length > 0
      ? ` (${emails.slice(0, 2).join(', ')}${recognizedCount > 2 ? ` ${t('accountsAddMore')}` : ''})`
      : '';
  return { previewText };
}

function useOAuthCompletion(isOpen: boolean, onSuccess: () => void, onClose: () => void, setIsAuthorizing: (value: boolean) => void) {
  useEffect(() => {
    if (!isOpen) return;

    const unlisten = StudioEvents.onOAuthCompleted((event) => {
      const language = useThemeStore.getState().language;
      if (event.success) {
        notify.success(translateMessage(language, 'accountsAddCompleted'));
        setIsAuthorizing(false);
        onSuccess();
        onClose();
      } else if (event.error) {
        notify.error(translateMessage(language, 'accountsAddAuthIncomplete', { error: event.error }));
        setIsAuthorizing(false);
      }
    });

    return () => {
      unlisten();
    };
  }, [isOpen, onSuccess, onClose]);
}
