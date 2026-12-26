import React, { useEffect, useEffectEvent, useMemo, useRef, useState } from 'react';
import { Key } from 'lucide-react';
import { StudioApi } from '../../../ipc/bindings';
import { StudioEvents } from '../../../ipc/events';
import { translateMessage, useTranslation } from '../../../i18n';
import { useThemeStore } from '../../../stores/useThemeStore';
import { reportBrowserLaunchFeedback, useBrowserProfileStore } from '../../../stores/useBrowserProfileStore';
import { COPY_FEEDBACK_MS, useCopyFeedback } from '../../../hooks/useCopyFeedback';
import { readErrorMessage } from '../../../utils/errorMessage';
import { notify } from '../../../stores/useNotificationStore';
import type { BrowserLaunchTarget, OAuthURLResponse } from '../../../types/ipc';
import { resolveEffectiveTarget, sameBrowserTarget } from '../../../domain/browser/targetDisplay';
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
  reauthAccountLabel?: string;
  autoOpenBrowser?: boolean;
  onClose: () => void;
  onSuccess: () => void;
}

export const AddAccountModal: React.FC<AddAccountModalProps> = (props) => {
  const { isOpen, reauthAccountId, autoOpenBrowser } = props;

  const accountEntryDraftState = useAccountEntryDraft(props);
  const { t, handleClose, isAuthorizing, isSubmittingManual, mode } = accountEntryDraftState;
  const authorizationFlowState = useAuthorizationFlow(props, accountEntryDraftState);
  const credentialImportState = useCredentialImport(props, accountEntryDraftState);

  const launchReauth = useEffectEvent(() => { void authorizationFlowState.startOAuth(true); });
  useEffect(() => {
    if (!isOpen || !reauthAccountId || !autoOpenBrowser) return;
    // 等弹窗挂载稳定后再发起，避免 StrictMode 重放副作用时启动两轮授权。
    const timer = setTimeout(launchReauth, 0);
    return () => clearTimeout(timer);
  }, [isOpen, reauthAccountId, autoOpenBrowser]);

  if (!isOpen) return null;

  const importPreviewState = importPreview(accountEntryDraftState);

  return (
    <StudioDialogScaffold
      title={t(reauthAccountId ? 'accountsBrowserReauth' : 'accountsAddDialogTitle')}
      subtitle={reauthAccountId ? props.reauthAccountLabel : t('accountsSubtitle')}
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
        {!reauthAccountId && renderModePicker(accountEntryDraftState)}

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
  const [auth, setAuth] = useState<OAuthURLResponse | null>(null);
  const [starting, setStarting] = useState(false);
  const attempt = useRef(0);
  const { copiedKey, triggerCopy, clear: clearUrlCopied } = useCopyFeedback<'url'>(COPY_FEEDBACK_MS.extended);
  const urlCopied = copiedKey === 'url';
  const [manualCallback, setManualCallback] = useState('');
  const [isSubmittingCallback, setIsSubmittingCallback] = useState(false);

  const [tokenInput, setTokenInput] = useState('');
  const [isSubmittingManual, setIsSubmittingManual] = useState(false);
  const [browserOverride, setOAuthBrowserTarget] = useState<BrowserLaunchTarget | null>(null);
  const oauthBrowserTarget = resolveEffectiveTarget(browserSnapshot, reauthAccountId, browserOverride);
  const [autoBindOAuthBrowser, setAutoBindOAuthBrowser] = useState(true);

  const fileInputRef = useRef<HTMLInputElement | null>(null);

  useEffect(() => {
    if (!isOpen) return;
    void useBrowserProfileStore.getState().ensureLoaded();
    return () => { attempt.current++; };
  }, [isOpen]);

  const { entries: parsedEntries, error: tokenInputError } = useMemo(
    () => parseRefreshTokenInput(tokenInput, language),
    [tokenInput, language],
  );
  const recognizedCount = parsedEntries.length;

  const resetAll = () => {
    attempt.current++;
    if (isAuthorizing || starting || auth) {
      StudioApi.cancelOAuthFlow().catch(() => { });
    }
    setMode('BROWSER_OAUTH');
    setIsAuthorizing(false);
    setAuth(null);
    setStarting(false);
    clearUrlCopied();
    setManualCallback('');
    setIsSubmittingCallback(false);
    setTokenInput('');
    setIsSubmittingManual(false);
    setOAuthBrowserTarget(null);
    setAutoBindOAuthBrowser(true);
  };

  const cancelAuthorization = async () => {
    const id = ++attempt.current;
    setStarting(true);
    setIsAuthorizing(false);
    setAuth(null);
    clearUrlCopied();
    setManualCallback('');
    try {
      await StudioApi.cancelOAuthFlow();
    } finally {
      if (attempt.current === id) setStarting(false);
    }
  };
  const changeBrowser = (next: BrowserLaunchTarget) => {
    if (auth && !sameBrowserTarget(next, oauthBrowserTarget)) {
      void cancelAuthorization().catch(() => notify.error(t('accountsAuthFailed')));
    }
    setOAuthBrowserTarget(next);
  };

  const handleClose = () => {
    if (isSubmittingManual) return;
    resetAll();
    onClose();
  };
  return {
    setIsAuthorizing, setAuth, triggerUrlCopy: triggerCopy, t, language, auth, manualCallback,
    starting, setStarting, attempt, browserOverride, clearUrlCopied, cancelAuthorization,
    setIsSubmittingCallback, resetAll, recognizedCount, isSubmittingManual, setIsSubmittingManual,
    tokenInput, setTokenInput, parsedEntries, handleClose, isAuthorizing, setMode, mode, urlCopied,
    setManualCallback, isSubmittingCallback, fileInputRef, tokenInputError,
    reauthAccountId,
    oauthBrowserTarget,
    setOAuthBrowserTarget: changeBrowser,
    autoBindOAuthBrowser,
    setAutoBindOAuthBrowser,
  };
}

function awaitOAuthCompletion(
  t: ReturnType<typeof useTranslation>['t'],
  setIsAuthorizing: (v: boolean) => void,
  onSuccess: () => void,
  onClose: () => void,
  isCurrent: () => boolean,
) {
  StudioApi.waitForOAuthResult(180)
    .then((acc) => {
      if (!acc || !isCurrent()) return;
      notify.success(t('accountsAuthSuccess'));
      setIsAuthorizing(false);
      void useBrowserProfileStore.getState().refreshAfterWrite();
      onSuccess();
      onClose();
    })
    .catch((waitErr: unknown) => {
      if (!isCurrent()) return;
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
  { setIsAuthorizing, setAuth, triggerUrlCopy, t, auth, manualCallback, starting, setStarting,
    attempt, browserOverride, clearUrlCopied, cancelAuthorization, isSubmittingCallback, setIsSubmittingCallback, resetAll,
    oauthBrowserTarget, autoBindOAuthBrowser }: ReturnType<typeof useAccountEntryDraft>
) {
  useOAuthCompletion(isOpen, onSuccess, onClose, setIsAuthorizing);

  const startOAuth = async (openBrowser: boolean) => {
    if (starting) return;
    const id = ++attempt.current;
    const isCurrent = () => attempt.current === id;
    setStarting(true);
    clearUrlCopied();
    setAuth(null);
    try {
      const opts = {
        open_browser: openBrowser,
        target: browserOverride ?? undefined,
        auto_bind_account: openBrowser && !reauthAccountId && autoBindOAuthBrowser && oauthBrowserTarget.mode !== 'system_default',
      };
      const res = reauthAccountId
        ? await StudioApi.startAccountReauthorizationWithOptions(reauthAccountId, opts)
        : await StudioApi.startGoogleOAuthWithOptions(opts);
      if (!isCurrent()) return;
      if (!res?.auth_url) {
        setIsAuthorizing(false);
        notify.error(t('accountsAuthFailed'));
        return;
      }
      setAuth(res);
      setIsAuthorizing(true);
      awaitOAuthCompletion(t, setIsAuthorizing, onSuccess, onClose, isCurrent);
      if (openBrowser) {
        if (res.browser_open?.opened) {
          reportBrowserLaunchFeedback(res.browser_open, { silentSuccess: true });
        } else {
          notify.error(t('browserOAuthOpenFailed'));
        }
      } else if (await triggerUrlCopy('url', res.auth_url)) {
        notify.success(t(reauthAccountId ? 'noticeAuthLinkCopiedBrowser' : 'browserOAuthManualCopy'));
      } else {
        notify.info(t('accountsAddAuthLinkReady'));
      }
    } catch (err: unknown) {
      if (!isCurrent()) return;
      setIsAuthorizing(false);
      notify.error(t('accountsAddErrorDetail', {
        summary: t('accountsAuthFailed'), error: readErrorMessage(err) || t('commonUnknownError'),
      }));
    } finally {
      if (isCurrent()) setStarting(false);
    }
  };

  const handleCopyAuthUrl = async () => {
    if (starting) return;
    if (!auth?.auth_url) return startOAuth(false);
    const id = attempt.current;
    try {
      // 同一链接可能在别的浏览器中完成授权，复制前先撤销这一轮的自动绑定。
      if (!reauthAccountId && auth.browser_open?.opened && !auth.browser_open.used_fallback) {
        await StudioApi.skipOAuthBrowserBinding(auth.state);
      }
      if (id === attempt.current) {
        await triggerUrlCopy('url', auth.auth_url, t(reauthAccountId ? 'noticeAuthLinkCopied' : 'browserOAuthManualCopy'));
      }
    } catch {
      notify.error(t('accountsAddCopyFailed'));
    }
  };

  const handleCancelAuth = async () => {
    try {
      await cancelAuthorization();
    } catch {
      notify.error(t('accountsAuthFailed'));
    }
  };

  const submitManualCallback = async () => {
    if (manualCallback.trim() === '' || starting || isSubmittingCallback) return;
    setIsSubmittingCallback(true);
    try {
      await StudioApi.submitOAuthCode(manualCallback.trim());
      notify.success(t('accountsAddAuthorized'));
      void useBrowserProfileStore.getState().refreshAfterWrite();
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
