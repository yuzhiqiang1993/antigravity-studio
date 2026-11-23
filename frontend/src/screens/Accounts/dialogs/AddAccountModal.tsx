import React, { useEffect, useMemo, useRef, useState } from 'react';
import { Key } from 'lucide-react';
import { StudioApi } from '../../../ipc/bindings';
import { StudioEvents } from '../../../ipc/events';
import { useTranslation } from '../../../i18n';
import { notify } from '../../../stores/useNotificationStore';
import { StudioDialogScaffold } from '../../../components/StudioDialogScaffold';
import { StudioButton } from '../../../components/StudioButton';
import { mergeCredentialFiles, parseRefreshTokenInput } from '../refreshTokenParser';
import {
  type AddAccountMode,
  renderAuthorization,
  renderCredentialImport,
  renderModePicker,
} from './AddAccountModalSections';

export interface AddAccountModalProps {
  isOpen: boolean;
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
      title={t('accountsAddDialogTitle') || '添加 Google 账号'}
      subtitle={t('accountsSubtitle') || '管理并调度您的 Google AI Pro 账号'}
      icon={<Key size={18} style={{ color: 'var(--md-sys-color-primary, #0284C7)' }} />}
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
            {t('commonCancel') || '取消'}
          </StudioButton>
        </div>
      }
    >
      <div className="space-y-4 pt-1">
        {renderModePicker(accountEntryDraftState)}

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
  { onClose }: AddAccountModalProps
) {
  const { t } = useTranslation();

  const [mode, setMode] = useState<AddAccountMode>('BROWSER_OAUTH');
  const [isAuthorizing, setIsAuthorizing] = useState(false);
  const [authUrl, setAuthUrl] = useState<string | null>(null);
  const [urlCopied, setUrlCopied] = useState(false);
  const urlCopyTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);

  useEffect(() => {
    return () => {
      if (urlCopyTimerRef.current !== null) {
        clearTimeout(urlCopyTimerRef.current);
        urlCopyTimerRef.current = null;
      }
    };
  }, []);
  const [manualCallback, setManualCallback] = useState('');
  const [isSubmittingCallback, setIsSubmittingCallback] = useState(false);

  const [tokenInput, setTokenInput] = useState('');
  const [isSubmittingManual, setIsSubmittingManual] = useState(false);

  const fileInputRef = useRef<HTMLInputElement | null>(null);

  const { entries: parsedEntries, error: tokenInputError } = useMemo(() => parseRefreshTokenInput(tokenInput), [tokenInput]);
  const recognizedCount = parsedEntries.length;

  const resetAll = () => {
    if (isAuthorizing || authUrl) {
      StudioApi.cancelOAuthFlow().catch(() => { });
    }
    setMode('BROWSER_OAUTH');
    setIsAuthorizing(false);
    setAuthUrl(null);
    setUrlCopied(false);
    setManualCallback('');
    setIsSubmittingCallback(false);
    setTokenInput('');
    setIsSubmittingManual(false);
  };

  const handleClose = () => {
    if (isSubmittingManual) return;
    resetAll();
    onClose();
  };
  return {
    setIsAuthorizing, setAuthUrl, setUrlCopied, urlCopyTimerRef, t, authUrl, manualCallback,
    setIsSubmittingCallback, resetAll, recognizedCount, isSubmittingManual, setIsSubmittingManual,
    tokenInput, setTokenInput, parsedEntries, handleClose, isAuthorizing, setMode, mode, urlCopied,
    setManualCallback, isSubmittingCallback, fileInputRef, tokenInputError
  };
}

function useAuthorizationFlow(
  { isOpen, onSuccess, onClose }: AddAccountModalProps,
  { setIsAuthorizing, setAuthUrl, setUrlCopied, urlCopyTimerRef, t, authUrl, manualCallback,
    setIsSubmittingCallback, resetAll }: ReturnType<typeof useAccountEntryDraft>
) {
  useOAuthCompletion(isOpen, onSuccess, onClose, setIsAuthorizing);

  const startOAuth = async (openBrowser: boolean) => {
    try {
      const res = await StudioApi.startGoogleOAuth(openBrowser);
      if (res && res.auth_url) {
        setAuthUrl(res.auth_url);
        setIsAuthorizing(true);

        if (!openBrowser) {
          try {
            await navigator.clipboard.writeText(res.auth_url);
            setUrlCopied(true);
            if (urlCopyTimerRef.current !== null) {
              clearTimeout(urlCopyTimerRef.current);
            }
            urlCopyTimerRef.current = setTimeout(() => {
              urlCopyTimerRef.current = null;
              setUrlCopied(false);
            }, 2000);
            notify.success(t('noticeAuthLinkCopiedBrowser') || '授权链接已复制到剪贴板，请在浏览器中打开');
          } catch {
            notify.info(t('noticeAuthLinkCopied') || '授权链接已生成，请点击复制');
          }
        }

        StudioApi.waitForOAuthResult(180)
          .then((acc) => {
            if (acc) {
              notify.success(t('accountsAuthSuccess') || '账号已添加');
              setIsAuthorizing(false);
              onSuccess();
              onClose();
            }
          })
          .catch((waitErr: any) => {
            const msg = typeof waitErr === 'string' ? waitErr : String(waitErr?.message || '');
            if (msg.includes('取消')) return;
            setIsAuthorizing(false);
            if (msg) {
              notify.error(`授权未完成: ${msg}`);
            } else {
              console.warn('[AddAccountModal] waitForOAuthResult error:', waitErr);
            }
          });
      } else {
        notify.error(t('accountsAuthFailed') || '启动 Google 授权失败');
      }
    } catch (err: any) {
      notify.error(`${t('accountsAuthFailed') || '启动授权失败'}: ${err?.message || '未知错误'}`);
    }
  };

  const handleCopyAuthUrl = async () => {
    if (authUrl && authUrl.trim() !== '') {
      try {
        await navigator.clipboard.writeText(authUrl);
        setUrlCopied(true);
        if (urlCopyTimerRef.current !== null) {
          clearTimeout(urlCopyTimerRef.current);
        }
        urlCopyTimerRef.current = setTimeout(() => {
          urlCopyTimerRef.current = null;
          setUrlCopied(false);
        }, 2000);
        notify.success('授权链接已复制到剪贴板');
      } catch {
        notify.error('复制失败，请手动选择复制');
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
      notify.success('账号已成功授权并入池');
      resetAll();
      onSuccess();
      onClose();
    } catch (err: any) {
      notify.error(`授权码无效: ${err?.message || '请确认粘贴了完整的回调 URL 或 code'}`);
    } finally {
      setIsSubmittingCallback(false);
    }
  };
  return { startOAuth, handleCopyAuthUrl, handleCancelAuth, submitManualCallback };
}

function useCredentialImport(
  { onSuccess, onClose }: AddAccountModalProps,
  { recognizedCount, isSubmittingManual, setIsSubmittingManual, tokenInput, resetAll, setTokenInput, t }: ReturnType<typeof useAccountEntryDraft>
) {
  const handleImportTokens = async () => {
    if (recognizedCount === 0 || isSubmittingManual) return;
    setIsSubmittingManual(true);
    try {
      const res = await StudioApi.importBatchInput(tokenInput);
      if (res && res.success_count > 0 && res.failed_count === 0) {
        notify.success(`成功导入 ${res.success_count} 个账号！`);
        resetAll();
        onSuccess();
        onClose();
      } else if (res && res.success_count > 0 && res.failed_count > 0) {
        notify.success(`部分导入成功（成功 ${res.success_count} 个，失败 ${res.failed_count} 个）`);
        resetAll();
        onSuccess();
        onClose();
      } else if (res && res.failed_count > 0) {
        const detail = res.errors && res.errors.length > 0 ? `: ${res.errors[0]}` : '';
        notify.error(`批量导入失败，凭据均无法兑换${detail}`);
      } else {
        notify.error('未能识别或兑换有效的账号凭据');
      }
    } catch (err: any) {
      notify.error(`导入失败: ${err?.message || '请检查 Token 有效性'}`);
    } finally {
      setIsSubmittingManual(false);
    }
  };

  const handlePickJsonFiles = async (files: File[]) => {
    try {
      const content = files.length === 1 ? await files[0].text() : await mergeCredentialFiles(files);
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
        notify.info('剪贴板中无有效文本内容');
      }
    } catch {
      notify.error('无法读取剪贴板，请直接在文本框中粘贴');
    }
  };
  return { handlePasteFromClipboard, handlePickJsonFiles, handleImportTokens };
}

function importPreview(
  { parsedEntries, recognizedCount }: ReturnType<typeof useAccountEntryDraft>
) {
  const emails = parsedEntries
    .map((e) => e.email)
    .filter((e): e is string => !!e && e.trim() !== '');

  const previewText =
    emails.length > 0
      ? ` (${emails.slice(0, 2).join(', ')}${recognizedCount > 2 ? ' 等' : ''})`
      : '';
  return { previewText };
}

function useOAuthCompletion(isOpen: boolean, onSuccess: () => void, onClose: () => void, setIsAuthorizing: (value: boolean) => void) {
  useEffect(() => {
    if (!isOpen) return;

    const unlisten = StudioEvents.onOAuthCompleted((event) => {
      if (event.success) {
        notify.success('账号已添加');
        setIsAuthorizing(false);
        onSuccess();
        onClose();
      } else if (event.error) {
        notify.error(`授权未完成: ${event.error}`);
        setIsAuthorizing(false);
      }
    });

    return () => {
      unlisten();
    };
  }, [isOpen, onSuccess, onClose]);
}
