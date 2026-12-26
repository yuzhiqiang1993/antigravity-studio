import React, { useMemo, useState } from 'react';
import { AlertTriangle, ArrowLeft, ExternalLink } from 'lucide-react';
import type {
  AccountInfo,
  DetectedBrowser,
  LocalProxyHint,
  ManagedBrowserProfileView,
} from '../../types/ipc';
import { useTranslation } from '../../i18n';
import { StudioButton } from '../ui/StudioButton';
import {
  BrowserProfileConfigForm,
  createBrowserProfileFormDraft,
  isBrowserProfileDraftValid,
  type BrowserProfileFormDraft,
} from './BrowserProfileConfigForm';

export interface ManagedProfileEditorSubmit {
  draft: BrowserProfileFormDraft;
  openImmediately: boolean;
}

interface ManagedProfileEditorPanelProps {
  mode: 'create' | 'edit';
  editingProfile?: ManagedBrowserProfileView | null;
  browsers: DetectedBrowser[];
  accounts: AccountInfo[];
  localProxyHints?: LocalProxyHint[];
  initialAccountId?: string;
  submitting: boolean;
  onCancel: () => void;
  onSubmit: (payload: ManagedProfileEditorSubmit) => void | Promise<void>;
}

/** 全局「浏览器与 Profile」管理弹窗内的新建/编辑子面板，复用统一极简 BrowserProfileConfigForm。 */
export const ManagedProfileEditorPanel: React.FC<ManagedProfileEditorPanelProps> = ({
  mode,
  editingProfile,
  browsers,
  accounts,
  localProxyHints = [],
  initialAccountId = '',
  submitting,
  onCancel,
  onSubmit,
}) => {
  const { s } = useTranslation();
  const profileBrowsers = useMemo(() => browsers.filter((b) => b.available && b.supports_profiles), [browsers]);
  const initialAccount = useMemo(() => accounts.find((a) => a.id === initialAccountId) ?? null, [accounts, initialAccountId]);
  const [draft, setDraft] = useState<BrowserProfileFormDraft>(() =>
    createBrowserProfileFormDraft({
      mode,
      editingProfile,
      defaultBrowserId: profileBrowsers[0]?.id ?? '',
      initialAccount,
    }),
  );

  const selectedBrowser = browsers.find((b) => b.id === draft.browserId) ?? null;
  const canSubmit =
    !submitting &&
    (mode === 'edit' || profileBrowsers.length > 0) &&
    isBrowserProfileDraftValid(mode, draft, selectedBrowser?.engine === 'gecko');

  const triggerSubmit = (openImmediately: boolean) => {
    if (!canSubmit) return;
    void onSubmit({ draft, openImmediately });
  };

  return (
    <div className="flex flex-col gap-3.5 py-1">
      <div className="flex items-center gap-2">
        <button
          type="button"
          onClick={onCancel}
          className="inline-flex h-7 w-7 cursor-pointer items-center justify-center rounded-lg border border-transparent text-[var(--studio-text-secondary)] transition-colors hover:bg-black/5 dark:hover:bg-white/10"
          aria-label={s.commonCancel}
        >
          <ArrowLeft size={15} />
        </button>
        <h3 className="text-[14px] font-semibold text-[var(--studio-text-primary)]">
          {mode === 'create' ? s.browserCreateManagedTitle : s.browserEditManagedTitle}
        </h3>
      </div>

      {mode === 'create' && profileBrowsers.length === 0 && (
        <div
          className="flex items-start gap-2 rounded-xl border px-3 py-2.5 text-[12px]"
          style={{
            backgroundColor: 'color-mix(in srgb, var(--studio-status-warning-container) 45%, transparent)',
            borderColor: 'color-mix(in srgb, var(--studio-status-warning) 35%, transparent)',
            color: 'var(--studio-status-warning)',
          }}
        >
          <AlertTriangle size={14} className="mt-0.5 shrink-0" />
          <span>{s.browserNoSupportedBrowsers}</span>
        </div>
      )}

      <BrowserProfileConfigForm
        mode={mode}
        draft={draft}
        editingProfile={editingProfile}
        browsers={browsers}
        accounts={accounts}
        localProxyHints={localProxyHints}
        showAccountPicker
        onChange={(patch) => setDraft((prev) => ({ ...prev, ...patch }))}
      />

      <div className="flex items-center justify-end gap-2 pt-1">
        <StudioButton type="button" variant="outlined" size="sm" onClick={onCancel}>
          {s.commonCancel}
        </StudioButton>
        {mode === 'create' ? (
          <>
            <StudioButton type="button" variant="neutral" size="sm" loading={submitting} disabled={!canSubmit} onClick={() => triggerSubmit(false)}>
              {s.browserActionCreate}
            </StudioButton>
            <StudioButton type="button" variant="primary" size="sm" loading={submitting} disabled={!canSubmit} icon={<ExternalLink size={13} />} onClick={() => triggerSubmit(true)}>
              {s.browserActionCreateAndOpen}
            </StudioButton>
          </>
        ) : (
          <StudioButton type="button" variant="primary" size="sm" loading={submitting} disabled={!canSubmit} onClick={() => triggerSubmit(false)}>
            {s.browserActionSave}
          </StudioButton>
        )}
      </div>
    </div>
  );
};
