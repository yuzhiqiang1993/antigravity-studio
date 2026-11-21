import React, { useEffect, useMemo, useRef, useState } from 'react';
import {
  Key,
  Globe,
  Copy,
  Check,
  ClipboardPaste,
  FileUp,
  X,
  CheckCircle2,
  AlertTriangle,
  Loader2,
} from 'lucide-react';
import { StudioApi } from '../../../ipc/bindings';
import { StudioEvents } from '../../../ipc/events';
import { useTranslation } from '../../../i18n';
import { notify } from '../../../stores/useNotificationStore';
import { StudioDialogScaffold } from '../../../components/StudioDialogScaffold';
import { StudioButton } from '../../../components/StudioButton';
import { mergeCredentialFiles, parseRefreshTokenInput } from '../refreshTokenParser';

type AddAccountMode = 'BROWSER_OAUTH' | 'MANUAL_TOKEN';

export interface AddAccountModalProps {
  isOpen: boolean;
  onClose: () => void;
  onSuccess: () => void;
}

export const AddAccountModal: React.FC<AddAccountModalProps> = (props) => {
  const { isOpen } = props;

  const accountEntryDraftState = useAccountEntryDraft(props);
  const { t, handleClose, isAuthorizing, isSubmittingManual, mode } = accountEntryDraftState;
  // 监听 OAuth 完成事件（无论是浏览器自动回调还是手动提交换票触发）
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
        {/* Mode Tabs (统一步调 12px) */}
        {renderModePicker(accountEntryDraftState)}

        {/* Tab 1: 浏览器官方 OAuth (1:1 对齐 CMP BrowserOAuthContent) */}
        {mode === 'BROWSER_OAUTH' && (
          renderAuthorization(accountEntryDraftState, authorizationFlowState)
        )}

        {/* Tab 2: Token 批量导入 (1:1 对齐 CMP ManualTokenContent) */}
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

        // 挂起等待浏览器回调完成（与事件监听形成双保险）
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
            // 用户主动取消或重新打开浏览器时旧流程会以“已取消”结束，无需提示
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

function renderModePicker(
  { setMode, mode, t }: ReturnType<typeof useAccountEntryDraft>
) {
  return (
    <div
      data-app-region="no-drag"
      className="flex w-full items-center gap-1 rounded-xl p-1 border select-none"
      style={{
        backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-container-high, #FFFFFF) 85%, transparent)',
        borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
      }}
    >
      <button
        type="button"
        onClick={() => setMode('BROWSER_OAUTH')}
        className={`flex flex-1 cursor-pointer items-center justify-center gap-1.5 rounded-lg py-2 text-xs transition-all ${mode === 'BROWSER_OAUTH'
            ? 'bg-[var(--md-sys-color-surface)] text-[var(--studio-text-primary)] font-semibold shadow-xs'
            : 'text-[var(--studio-text-secondary,#334155)] dark:text-[var(--studio-text-secondary,#CBD5E1)] hover:text-[var(--md-sys-color-on-surface)] font-medium'
          }`}
      >
        <Globe size={14} />
        <span>{t('accountsAddTabOAuth') || '浏览器官方授权'}</span>
      </button>

      <button
        type="button"
        onClick={() => setMode('MANUAL_TOKEN')}
        className={`flex flex-1 cursor-pointer items-center justify-center gap-1.5 rounded-lg py-2 text-xs transition-all ${mode === 'MANUAL_TOKEN'
            ? 'bg-[var(--md-sys-color-surface)] text-[var(--studio-text-primary)] font-semibold shadow-xs'
            : 'text-[var(--studio-text-secondary,#334155)] dark:text-[var(--studio-text-secondary,#CBD5E1)] hover:text-[var(--md-sys-color-on-surface)] font-medium'
          }`}
      >
        <Key size={14} />
        <span>{t('accountsAddTabTokenImport') || 'Token 批量导入'}</span>
      </button>
    </div>
  );
}

function renderAuthorization(
  { t, isAuthorizing, urlCopied, manualCallback, setManualCallback, isSubmittingCallback }: ReturnType<typeof useAccountEntryDraft>,
  { startOAuth, handleCopyAuthUrl, handleCancelAuth, submitManualCallback }: ReturnType<typeof useAuthorizationFlow>
) {
  return (
    <div className="space-y-4 pt-1">
      <p className="text-xs text-[var(--studio-text-secondary,#334155)] dark:text-[var(--studio-text-secondary,#CBD5E1)] leading-relaxed">
        {t('accountsAddDialogBrowserDesc') ||
          '点击下方按钮将在您的默认浏览器中打开 Google 授权页面。在浏览器中完成登录并同意授权后，账号将自动保存到 Antigravity Studio。'}
      </p>

      {/* 1. 顶部主操作按钮行：[🌐 打开浏览器授权] + [📋 复制授权链接] */}
      <div className="flex items-center gap-2.5">
        <StudioButton
          type="button"
          size="md"
          onClick={() => startOAuth(true)}
          className="flex-[1.3]"
          icon={<Globe size={15} />}
        >
          <span>
            {isAuthorizing
              ? t('accountsAddReopenBrowser') || '重新打开授权页面'
              : t('accountsAddOpenBrowser') || '在浏览器中打开授权'}
          </span>
        </StudioButton>

        <StudioButton
          type="button"
          variant="outlined"
          size="md"
          onClick={handleCopyAuthUrl}
          className="flex-1"
          icon={urlCopied ? <Check size={14} className="text-[var(--studio-status-success)]" /> : <Copy size={14} />}
        >
          <span>{urlCopied ? '已复制链接' : t('accountsAddCopyAuthUrl') || '复制授权链接'}</span>
        </StudioButton>
      </div>

      {/* 2. 等待授权返回微动画提示卡片 (1:1 对齐 CMP 动画条) */}
      {isAuthorizing && (
        <div
          className="flex items-center justify-between rounded-xl px-3.5 py-2.5 border transition-all animate-fadeIn"
          style={{
            backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 10%, transparent)',
            borderColor: 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 28%, transparent)',
          }}
        >
          <div className="flex items-center gap-2.5">
            <Loader2 size={16} className="text-[var(--studio-text-accent)] animate-spin" />
            <span className="text-xs font-bold text-[var(--studio-text-accent)]">
              {t('accountsWaitingBrowserAuth') || '等待浏览器完成授权并回调...'}
            </span>
          </div>

          <button
            type="button"
            onClick={handleCancelAuth}
            className="px-2.5 py-1 text-xs text-[var(--studio-text-secondary)] hover:text-[var(--studio-text-primary)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_10%,transparent)] rounded-lg transition-colors cursor-pointer"
          >
            {t('accountsAddCancelAuth') || '取消授权'}
          </button>
        </div>
      )}

      {/* 3. 手动回调 URL 容错录入区 (1:1 对齐 CMP) */}
      <div
        className="rounded-xl border p-3.5 space-y-2.5"
        style={{
          backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 38%, transparent)',
          borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
        }}
      >
        <label className="text-[11px] font-medium text-[var(--studio-text-secondary)] block">
          {t('accountsAddFallbackManualHint') ||
            '若浏览器无法自动跳转，可将浏览器地址栏中的完整 URL 或 code 粘贴到下方：'}
        </label>

        <div className="flex items-center gap-2">
          <input
            type="text"
            placeholder={
              t('accountsAddFallbackManualPlaceholder') ||
              'http://127.0.0.1:41321/oauth2callback?code=...'
            }
            value={manualCallback}
            onChange={(e) => setManualCallback(e.target.value)}
            className="flex-1 px-3 py-2 bg-[var(--md-sys-color-surface)] border border-[var(--md-sys-color-outline-variant)] rounded-lg text-xs text-[var(--studio-text-primary)] placeholder-[var(--studio-text-muted)] focus:outline-none focus:border-[var(--md-sys-color-primary)]"
          />
          <StudioButton
            type="button"
            size="sm"
            disabled={!manualCallback.trim() || isSubmittingCallback}
            onClick={submitManualCallback}
          >
            {isSubmittingCallback ? '提交中...' : t('accountsAddSubmit') || '提交'}
          </StudioButton>
        </div>
      </div>
    </div>
  );
}

function renderCredentialImport(
  { t, fileInputRef, tokenInput, setTokenInput, recognizedCount, tokenInputError, isSubmittingManual }: ReturnType<typeof useAccountEntryDraft>,
  { handlePasteFromClipboard, handlePickJsonFiles, handleImportTokens }: ReturnType<typeof useCredentialImport>,
  { previewText }: ReturnType<typeof importPreview>
) {
  return (
    <div className="space-y-3 pt-1">
      <p className="text-xs text-[var(--studio-text-secondary)] leading-relaxed">
        {t('accountsAddTokenBatchDesc') ||
          '支持粘贴纯 Refresh Token、多行 Token、email:token 格式、JSON 数组或完整 accounts.json 备份数据。'}
      </p>

      {/* 顶部操作工具条: [📁 导入 JSON 文件] [📋 从剪贴板粘贴] [清空] */}
      <div className="flex items-center justify-between">
        <div className="flex items-center gap-2">
          <StudioButton
            type="button"
            variant="outlined"
            size="sm"
            icon={<FileUp size={14} />}
            onClick={() => fileInputRef.current?.click()}
          >
            <span>{t('accountsAddImportJsonFile') || '导入 JSON 文件'}</span>
          </StudioButton>

          <StudioButton
            type="button"
            variant="outlined"
            size="sm"
            icon={<ClipboardPaste size={14} />}
            onClick={handlePasteFromClipboard}
          >
            <span>{t('accountsAddPasteClipboard') || '从剪贴板粘贴'}</span>
          </StudioButton>
        </div>

        {tokenInput && (
          <button
            type="button"
            onClick={() => setTokenInput('')}
            className="flex items-center gap-1 px-2.5 py-1 text-xs text-[var(--studio-text-muted)] hover:text-[var(--studio-status-error)] transition-colors cursor-pointer"
          >
            <X size={14} />
            <span>{t('commonClear') || '清空'}</span>
          </button>
        )}
      </div>

      {/* 多行输入框 */}
      <textarea
        rows={7}
        placeholder={
          t('accountsAddTokenPlaceholder') ||
          '支持以下格式：\n1. 纯 refresh_token（每行一个）\n2. 包含邮箱：demo002@lab.test----1//xxxx\n3. JSON 数组：[{"email": "...", "refresh_token": "..."}]\n4. accounts.v1.json 备份文件内容'
        }
        value={tokenInput}
        onChange={(e) => setTokenInput(e.target.value)}
        className="w-full p-3 font-mono text-[11px] bg-[var(--md-sys-color-surface)] border border-[var(--md-sys-color-outline-variant)] rounded-xl text-[var(--studio-text-primary)] placeholder-[var(--studio-text-muted)] focus:outline-none focus:border-[var(--md-sys-color-primary)] resize-none leading-relaxed"
      />

      <input
        ref={fileInputRef}
        type="file"
        accept=".json,.txt"
        multiple
        className="hidden"
        onChange={(e) => {
          const files = Array.from(e.target.files ?? []);
          if (files.length > 0) void handlePickJsonFiles(files);
          if (fileInputRef.current) fileInputRef.current.value = '';
        }}
      />

      {/* 实时识别状态提示 (1:1 对齐 CMP) */}
      {tokenInput.trim() !== '' && (
        <div className="pt-0.5">
          {recognizedCount > 0 ? (
            <div className="flex items-center gap-1.5 text-xs font-semibold text-[var(--studio-text-accent)]">
              <CheckCircle2 size={15} />
              <span>
                已成功识别 {recognizedCount} 个账号{previewText}
              </span>
            </div>
          ) : (
            <div className="flex items-center gap-1.5 text-xs font-semibold text-[var(--studio-text-error)]">
              <AlertTriangle size={15} />
              <span>{tokenInputError || t('accountsAddUnrecognizedTokens') || '未能识别出有效的 Refresh Token'}</span>
            </div>
          )}
        </div>
      )}

      {/* 底部确认导入主按钮 */}
      <StudioButton
        type="button"
        size="md"
        disabled={recognizedCount === 0 || isSubmittingManual}
        loading={isSubmittingManual}
        onClick={handleImportTokens}
        className="w-full h-10 mt-1"
      >
        <span>
          {recognizedCount > 0
            ? `确认导入 (${recognizedCount})`
            : t('accountsAddConfirmImport') || '确认导入'}
        </span>
      </StudioButton>
    </div>
  );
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
