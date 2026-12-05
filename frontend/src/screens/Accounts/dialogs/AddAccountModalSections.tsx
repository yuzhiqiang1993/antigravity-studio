import React from 'react';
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
import { StudioButton } from '../../../components/ui/StudioButton';
import type { TranslationContext } from '../../../i18n/types';

export type AddAccountMode = 'BROWSER_OAUTH' | 'MANUAL_TOKEN';

export interface AddAccountDraftViewProps {
  t: TranslationContext['t'];
  mode: AddAccountMode;
  setMode: (mode: AddAccountMode) => void;
  isAuthorizing: boolean;
  urlCopied: boolean;
  manualCallback: string;
  setManualCallback: (value: string) => void;
  isSubmittingCallback: boolean;
  fileInputRef: React.RefObject<HTMLInputElement | null>;
  tokenInput: string;
  setTokenInput: (value: string) => void;
  recognizedCount: number;
  tokenInputError: string | null | undefined;
  isSubmittingManual: boolean;
}

export interface AddAccountAuthFlowViewProps {
  startOAuth: (openBrowser: boolean) => Promise<void>;
  handleCopyAuthUrl: () => Promise<void>;
  handleCancelAuth: () => Promise<void>;
  submitManualCallback: () => Promise<void>;
}

export interface AddAccountCredentialImportViewProps {
  handlePasteFromClipboard: () => Promise<void>;
  handlePickJsonFiles: (files: File[]) => Promise<void>;
  handleImportTokens: () => Promise<void>;
}

export function renderModePicker({ setMode, mode, t }: AddAccountDraftViewProps) {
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

export function renderAuthorization(
  { t, isAuthorizing, urlCopied, manualCallback, setManualCallback, isSubmittingCallback }: AddAccountDraftViewProps,
  { startOAuth, handleCopyAuthUrl, handleCancelAuth, submitManualCallback }: AddAccountAuthFlowViewProps,
) {
  return (
    <div className="space-y-4 pt-1">
      <p className="text-xs text-[var(--studio-text-secondary,#334155)] dark:text-[var(--studio-text-secondary,#CBD5E1)] leading-relaxed">
        {t('accountsAddDialogBrowserDesc') ||
          '点击下方按钮将在您的默认浏览器中打开 Google 授权页面。在浏览器中完成登录并同意授权后，账号将自动保存到 Antigravity Studio。'}
      </p>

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
              'http://localhost:.../auth/callback?code=...'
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

export function renderCredentialImport(
  { t, fileInputRef, tokenInput, setTokenInput, recognizedCount, tokenInputError, isSubmittingManual }: AddAccountDraftViewProps,
  { handlePasteFromClipboard, handlePickJsonFiles, handleImportTokens }: AddAccountCredentialImportViewProps,
  { previewText }: { previewText: string },
) {
  return (
    <div className="space-y-3 pt-1">
      <p className="text-xs text-[var(--studio-text-secondary)] leading-relaxed">
        {t('accountsAddTokenBatchDesc') ||
          '支持粘贴纯 Refresh Token、多行 Token、email:token 格式、JSON 数组或完整 accounts.json 备份数据。'}
      </p>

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

      <textarea
        rows={7}
        placeholder={
          t('accountsAddTokenPlaceholder') ||
          '支持以下格式：\n1. 纯 refresh_token（每行一个）\n2. 包含邮箱：user@example.com----1//xxxx\n3. JSON 数组：[{"email": "...", "refresh_token": "..."}]\n4. accounts.v1.json 备份文件内容'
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
