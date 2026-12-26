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
import { OAuthBrowserTargetBar } from '../../../components/browser/OAuthBrowserTargetBar';
import type { BrowserLaunchTarget } from '../../../types/ipc';
import type { TranslationContext } from '../../../i18n/types';

export type AddAccountMode = 'BROWSER_OAUTH' | 'MANUAL_TOKEN';

interface AddAccountDraftViewProps {
  t: TranslationContext['t'];
  mode: AddAccountMode;
  setMode: (mode: AddAccountMode) => void;
  isAuthorizing: boolean;
  starting: boolean;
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
  reauthAccountId?: string;
  oauthBrowserTarget: BrowserLaunchTarget;
  setOAuthBrowserTarget: (target: BrowserLaunchTarget) => void;
  autoBindOAuthBrowser: boolean;
  setAutoBindOAuthBrowser: (checked: boolean) => void;
}

interface AddAccountAuthFlowViewProps {
  startOAuth: (openBrowser: boolean) => Promise<void>;
  handleCopyAuthUrl: () => Promise<void>;
  handleCancelAuth: () => Promise<void>;
  submitManualCallback: () => Promise<void>;
}

interface AddAccountCredentialImportViewProps {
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
        backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-container-high) 85%, transparent)',
        borderColor: 'var(--md-sys-color-outline-variant)',
      }}
    >
      <button
        type="button"
        onClick={() => setMode('BROWSER_OAUTH')}
        className={`flex flex-1 cursor-pointer items-center justify-center gap-1.5 rounded-lg py-2 text-xs transition-all ${mode === 'BROWSER_OAUTH'
            ? 'bg-[var(--md-sys-color-surface)] text-[var(--studio-text-primary)] font-semibold shadow-xs'
            : 'text-[var(--studio-text-secondary)] dark:text-[var(--studio-text-secondary)] hover:text-[var(--md-sys-color-on-surface)] font-medium'
          }`}
      >
        <Globe size={14} />
        <span>{t('accountsAddTabOAuth')}</span>
      </button>

      <button
        type="button"
        onClick={() => setMode('MANUAL_TOKEN')}
        className={`flex flex-1 cursor-pointer items-center justify-center gap-1.5 rounded-lg py-2 text-xs transition-all ${mode === 'MANUAL_TOKEN'
            ? 'bg-[var(--md-sys-color-surface)] text-[var(--studio-text-primary)] font-semibold shadow-xs'
            : 'text-[var(--studio-text-secondary)] dark:text-[var(--studio-text-secondary)] hover:text-[var(--md-sys-color-on-surface)] font-medium'
          }`}
      >
        <Key size={14} />
        <span>{t('accountsAddTabTokenImport')}</span>
      </button>
    </div>
  );
}

function renderManualCallbackBox(
  t: TranslationContext['t'],
  manualCallback: string,
  setManualCallback: (value: string) => void,
  isSubmittingCallback: boolean,
  submitManualCallback: () => Promise<void>,
) {
  return (
    <div
      className="rounded-xl border p-3.5 space-y-2.5"
      style={{
        backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 38%, transparent)',
        borderColor: 'var(--md-sys-color-outline-variant)',
      }}
    >
      <label className="text-[11px] font-medium text-[var(--studio-text-secondary)] block">
        {t('accountsAddFallbackManualHint')}
      </label>
      <div className="flex items-center gap-2">
        <input
          type="text"
          placeholder={t('accountsAddFallbackManualPlaceholder')}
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
          {isSubmittingCallback ? t('accountsAddSubmitting') : t('accountsAddSubmit')}
        </StudioButton>
      </div>
    </div>
  );
}

export function renderAuthorization(
  { t, isAuthorizing, starting, urlCopied, manualCallback, setManualCallback, isSubmittingCallback,
    reauthAccountId, oauthBrowserTarget, setOAuthBrowserTarget, autoBindOAuthBrowser, setAutoBindOAuthBrowser }: AddAccountDraftViewProps,
  { startOAuth, handleCopyAuthUrl, handleCancelAuth, submitManualCallback }: AddAccountAuthFlowViewProps,
) {
  return (
    <div className="space-y-4 pt-1">
      <p className="text-xs text-[var(--studio-text-secondary)] dark:text-[var(--studio-text-secondary)] leading-relaxed">
        {t('accountsAddDialogBrowserDesc')}
      </p>

      <OAuthBrowserTargetBar
        reauthAccountId={reauthAccountId}
        bindingLocked={isAuthorizing}
        disabled={starting || isSubmittingCallback}
        target={oauthBrowserTarget}
        onTargetChange={setOAuthBrowserTarget}
        autoBind={autoBindOAuthBrowser}
        onAutoBindChange={setAutoBindOAuthBrowser}
      />

      <div className="flex items-center gap-2.5">
        <StudioButton
          type="button"
          size="md"
          disabled={starting || isSubmittingCallback}
          onClick={() => startOAuth(true)}
          className="flex-[1.3]"
          icon={<Globe size={15} />}
        >
          <span>{isAuthorizing ? t('accountsAddReopenBrowser') : t('accountsAddOpenBrowser')}</span>
        </StudioButton>

        <StudioButton
          type="button"
          variant="outlined"
          size="md"
          disabled={starting || isSubmittingCallback}
          onClick={handleCopyAuthUrl}
          className="flex-1"
          icon={urlCopied ? <Check size={14} className="text-[var(--studio-status-success)]" /> : <Copy size={14} />}
        >
          <span>{urlCopied ? t('accountsAddLinkCopied') : t('accountsAddCopyAuthUrl')}</span>
        </StudioButton>
      </div>

      {isAuthorizing && (
        <div
          className="flex items-center justify-between rounded-xl px-3.5 py-2.5 border transition-all animate-fadeIn"
          style={{
            backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary) 10%, transparent)',
            borderColor: 'color-mix(in srgb, var(--md-sys-color-primary) 28%, transparent)',
          }}
        >
          <div className="flex items-center gap-2.5">
            <Loader2 size={16} className="text-[var(--studio-text-accent)] animate-spin" />
            <span className="text-xs font-bold text-[var(--studio-text-accent)]">
              {t('accountsWaitingBrowserAuth')}
            </span>
          </div>

          <button
            type="button"
            onClick={handleCancelAuth}
            className="px-2.5 py-1 text-xs text-[var(--studio-text-secondary)] hover:text-[var(--studio-text-primary)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_10%,transparent)] rounded-lg transition-colors cursor-pointer"
          >
            {t('accountsAddCancelAuth')}
          </button>
        </div>
      )}

      {renderManualCallbackBox(t, manualCallback, setManualCallback, isSubmittingCallback || starting, submitManualCallback)}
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
        {t('accountsAddTokenBatchDesc')}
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
            <span>{t('accountsAddImportJsonFile')}</span>
          </StudioButton>

          <StudioButton
            type="button"
            variant="outlined"
            size="sm"
            icon={<ClipboardPaste size={14} />}
            onClick={handlePasteFromClipboard}
          >
            <span>{t('accountsAddPasteClipboard')}</span>
          </StudioButton>
        </div>

        {tokenInput && (
          <button
            type="button"
            onClick={() => setTokenInput('')}
            className="flex items-center gap-1 px-2.5 py-1 text-xs text-[var(--studio-text-muted)] hover:text-[var(--studio-status-error)] transition-colors cursor-pointer"
          >
            <X size={14} />
            <span>{t('commonClear')}</span>
          </button>
        )}
      </div>

      <textarea
        rows={7}
        placeholder={t('accountsAddTokenPlaceholder')}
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
                {t('accountsAddRecognized', { count: recognizedCount })}{previewText}
              </span>
            </div>
          ) : (
            <div className="flex items-center gap-1.5 text-xs font-semibold text-[var(--studio-text-error)]">
              <AlertTriangle size={15} />
              <span>{tokenInputError || t('accountsAddUnrecognizedTokens')}</span>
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
          {t(recognizedCount > 0 ? 'accountsAddConfirmSelection' : 'accountsAddConfirmImport', { count: recognizedCount })}
        </span>
      </StudioButton>
    </div>
  );
}
