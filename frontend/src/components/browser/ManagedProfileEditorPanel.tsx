import React, { useMemo, useState } from 'react';
import { AlertTriangle, ArrowLeft, ChevronDown, ExternalLink, Info, Lock } from 'lucide-react';
import type {
  AccountInfo,
  DetectedBrowser,
  ManagedBrowserProfileView,
} from '../../types/ipc';
import { useTranslation } from '../../i18n';
import { StudioButton } from '../ui/StudioButton';
import { StudioSegmented } from '../ui/StudioSegmented';
import { StudioTextField } from '../ui/StudioTextField';
import { StudioDropdownMenu, StudioDropdownMenuItem } from '../ui/StudioMenu';
import { suggestProfileNameFromEmail, type BrowserProxyMode } from '../../domain/browser/targetDisplay';
import { BrowserBrandIcon } from './BrowserBrandIcon';

interface ManagedProfileEditorPanelProps {
  mode: 'create' | 'edit';
  editingProfile?: ManagedBrowserProfileView | null;
  browsers: DetectedBrowser[];
  accounts: AccountInfo[];
  initialAccountId?: string;
  submitting: boolean;
  onCancel: () => void;
  onSubmit: (payload: {
    name: string;
    browserId: string;
    proxyMode: BrowserProxyMode;
    note: string;
    bindAccountId: string;
    openImmediately: boolean;
  }) => void | Promise<void>;
}

function BrowserKernelField({
  mode,
  browserId,
  selectedBrowser,
  fallbackName,
  profileBrowsers,
  onSelect,
}: {
  mode: 'create' | 'edit';
  browserId: string;
  selectedBrowser: DetectedBrowser | null;
  fallbackName?: string;
  profileBrowsers: DetectedBrowser[];
  onSelect: (id: string) => void;
}) {
  const { s } = useTranslation();
  const [open, setOpen] = useState(false);

  return (
    <div className="flex flex-col gap-1.5">
      <label className="text-[11.5px] font-medium text-[var(--studio-text-secondary)]">{s.browserFieldBrowser}</label>
      <div className="relative">
        <button
          type="button"
          disabled={mode === 'edit' || profileBrowsers.length === 0}
          onClick={() => setOpen((v) => !v)}
          className={`flex h-9 w-full items-center justify-between gap-2 rounded-lg border px-3 text-[12px] font-medium ${
            mode === 'edit' ? 'cursor-not-allowed opacity-75' : 'cursor-pointer hover:border-[var(--md-sys-color-outline)]'
          }`}
          style={{
            backgroundColor: 'var(--md-sys-color-surface)',
            borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 70%, transparent)',
            color: 'var(--studio-text-primary)',
          }}
        >
          <span className="flex min-w-0 items-center gap-2">
            <BrowserBrandIcon browserId={selectedBrowser?.id || browserId} engine={selectedBrowser?.engine} size={14} />
            <span className="truncate">{selectedBrowser?.name || fallbackName || browserId || '-'}</span>
          </span>
          {mode === 'edit' ? (
            <Lock size={12} className="shrink-0 text-[var(--studio-text-muted)]" />
          ) : (
            <ChevronDown size={13} className="shrink-0 text-[var(--studio-text-muted)]" />
          )}
        </button>
        <StudioDropdownMenu open={open} onClose={() => setOpen(false)} minWidth={240}>
          {profileBrowsers.map((b) => (
            <StudioDropdownMenuItem
              key={b.id}
              text={b.name}
              leadingIcon={<BrowserBrandIcon browserId={b.id} engine={b.engine} size={14} />}
              trailingText={b.engine === 'gecko' ? 'Gecko' : 'Chromium'}
              isSelected={b.id === browserId}
              showCheckSlot
              onClick={() => {
                onSelect(b.id);
                setOpen(false);
              }}
            />
          ))}
        </StudioDropdownMenu>
      </div>
      {mode === 'edit' && <span className="text-[11px] text-[var(--studio-text-muted)]">{s.browserFieldBrowserLockedHint}</span>}
    </div>
  );
}

function AccountBindingField({
  accounts,
  bindAccountId,
  selectedAccount,
  onSelect,
}: {
  accounts: AccountInfo[];
  bindAccountId: string;
  selectedAccount: AccountInfo | null;
  onSelect: (id: string, email: string) => void;
}) {
  const { s } = useTranslation();
  const [open, setOpen] = useState(false);

  return (
    <div className="flex flex-col gap-1.5">
      <label className="text-[11.5px] font-medium text-[var(--studio-text-secondary)]">{s.browserFieldBindAccount}</label>
      <div className="relative">
        <button
          type="button"
          onClick={() => setOpen((v) => !v)}
          className="flex h-9 w-full cursor-pointer items-center justify-between gap-2 rounded-lg border px-3 text-[12px] font-medium hover:border-[var(--md-sys-color-outline)]"
          style={{
            backgroundColor: 'var(--md-sys-color-surface)',
            borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 70%, transparent)',
            color: 'var(--studio-text-primary)',
          }}
        >
          <span className="truncate">
            {selectedAccount ? selectedAccount.profile?.email || selectedAccount.id : s.browserFieldBindAccountNone}
          </span>
          <ChevronDown size={13} className="shrink-0 text-[var(--studio-text-muted)]" />
        </button>
        <StudioDropdownMenu open={open} onClose={() => setOpen(false)} minWidth={300} maxHeight={260}>
          <StudioDropdownMenuItem
            text={s.browserFieldBindAccountNone}
            isSelected={bindAccountId === ''}
            showCheckSlot
            onClick={() => {
              onSelect('', '');
              setOpen(false);
            }}
          />
          {accounts.map((acc) => {
            const email = acc.profile?.email || acc.id;
            return (
              <StudioDropdownMenuItem
                key={acc.id}
                text={email}
                isSelected={bindAccountId === acc.id}
                showCheckSlot
                onClick={() => {
                  onSelect(acc.id, email);
                  setOpen(false);
                }}
              />
            );
          })}
        </StudioDropdownMenu>
      </div>
    </div>
  );
}

function ProxyModeField({
  proxyMode,
  isGecko,
  hasAuthAccountProxy,
  onChange,
}: {
  proxyMode: BrowserProxyMode;
  isGecko: boolean;
  hasAuthAccountProxy: boolean;
  onChange: (mode: BrowserProxyMode) => void;
}) {
  const { s } = useTranslation();
  return (
    <div className="flex flex-col gap-1.5">
      <label className="text-[11.5px] font-medium text-[var(--studio-text-secondary)]">{s.browserFieldProxyMode}</label>
      <StudioSegmented<BrowserProxyMode>
        value={proxyMode}
        onChange={onChange}
        size="sm"
        height={32}
        equalWidth
        className="w-full"
        options={[
          { value: 'system', label: s.browserProxyModeSystem },
          { value: 'account', label: s.browserProxyModeAccount },
          { value: 'global', label: s.browserProxyModeGlobal },
        ]}
      />
      <span className="flex items-start gap-1.5 text-[11px] leading-snug text-[var(--studio-text-muted)]">
        <Info size={12} className="mt-0.5 shrink-0" />
        <span>{isGecko ? s.browserProxyGeckoHint : s.browserProxyAccountHint}</span>
      </span>
      {hasAuthAccountProxy && (
        <span
          className="flex items-start gap-1.5 rounded-lg px-2.5 py-1.5 text-[11px]"
          style={{ backgroundColor: 'color-mix(in srgb, var(--studio-status-warning-container) 45%, transparent)', color: 'var(--studio-status-warning)' }}
        >
          <AlertTriangle size={12} className="mt-0.5 shrink-0" />
          <span>{s.browserProxyAuthWarning}</span>
        </span>
      )}
    </div>
  );
}

function EditorFooterActions({
  mode,
  submitting,
  canSubmit,
  onCancel,
  onSubmit,
}: {
  mode: 'create' | 'edit';
  submitting: boolean;
  canSubmit: boolean;
  onCancel: () => void;
  onSubmit: (openImmediately: boolean) => void;
}) {
  const { s } = useTranslation();
  return (
    <div className="flex items-center justify-end gap-2 pt-1">
      <StudioButton type="button" variant="outlined" size="sm" onClick={onCancel}>{s.commonCancel}</StudioButton>
      {mode === 'create' ? (
        <>
          <StudioButton type="button" variant="neutral" size="sm" loading={submitting} disabled={!canSubmit} onClick={() => onSubmit(false)}>
            {s.browserActionCreate}
          </StudioButton>
          <StudioButton type="button" variant="primary" size="sm" loading={submitting} disabled={!canSubmit} icon={<ExternalLink size={13} />} onClick={() => onSubmit(true)}>
            {s.browserActionCreateAndOpen}
          </StudioButton>
        </>
      ) : (
        <StudioButton type="button" variant="primary" size="sm" loading={submitting} disabled={!canSubmit} onClick={() => onSubmit(false)}>
          {s.browserActionSave}
        </StudioButton>
      )}
    </div>
  );
}

function EditorHeaderAndWarning({
  mode,
  hasSupportedBrowsers,
  onCancel,
}: {
  mode: 'create' | 'edit';
  hasSupportedBrowsers: boolean;
  onCancel: () => void;
}) {
  const { s } = useTranslation();
  return (
    <>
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
      {mode === 'create' && !hasSupportedBrowsers && (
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
    </>
  );
}

export const ManagedProfileEditorPanel: React.FC<ManagedProfileEditorPanelProps> = ({
  mode,
  editingProfile,
  browsers,
  accounts,
  initialAccountId = '',
  submitting,
  onCancel,
  onSubmit,
}) => {
  const { s } = useTranslation();
  const profileBrowsers = useMemo(() => browsers.filter((b) => b.available && b.supports_profiles), [browsers]);
  const initialAcc = accounts.find((a) => a.id === initialAccountId);
  const [name, setName] = useState(
    mode === 'edit' ? (editingProfile?.name ?? '') : suggestProfileNameFromEmail(initialAcc?.profile?.email),
  );
  const [browserId, setBrowserId] = useState(
    mode === 'edit' ? (editingProfile?.browser_id ?? '') : (profileBrowsers[0]?.id ?? ''),
  );
  const [bindAccountId, setBindAccountId] = useState(
    mode === 'edit' ? (editingProfile?.bound_account_ids?.[0] ?? '') : initialAccountId,
  );
  const [proxyMode, setProxyMode] = useState<BrowserProxyMode>(
    mode === 'edit' ? ((editingProfile?.proxy_mode as BrowserProxyMode) || 'account') : 'account',
  );
  const [note, setNote] = useState(mode === 'edit' ? (editingProfile?.note ?? '') : '');

  const selectedBrowser = useMemo(() => browsers.find((b) => b.id === browserId) ?? null, [browsers, browserId]);
  const selectedAccount = useMemo(() => accounts.find((a) => a.id === bindAccountId) ?? null, [accounts, bindAccountId]);
  const hasAuthAccountProxy = Boolean(
    proxyMode === 'account' &&
      selectedAccount?.proxy_config?.enabled &&
      (selectedAccount.proxy_config.username?.trim() || selectedAccount.proxy_config.password),
  );
  const canSubmit = !submitting && name.trim().length > 0 && (mode === 'edit' || (browserId.trim().length > 0 && profileBrowsers.length > 0));

  const triggerSubmit = (openImmediately: boolean) => {
    if (!canSubmit) return;
    void onSubmit({ name: name.trim(), browserId, proxyMode, note: note.trim(), bindAccountId, openImmediately });
  };

  return (
    <div className="flex flex-col gap-4 py-1">
      <EditorHeaderAndWarning mode={mode} hasSupportedBrowsers={profileBrowsers.length > 0} onCancel={onCancel} />
      <div
        className="flex flex-col gap-3.5 rounded-2xl border p-4"
        style={{
          backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 34%, transparent)',
          borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 55%, transparent)',
        }}
      >
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div className="flex flex-col gap-1.5">
            <label className="text-[11.5px] font-medium text-[var(--studio-text-secondary)]">{s.browserFieldName}</label>
            <StudioTextField value={name} onValueChange={setName} placeholder={s.browserFieldNamePlaceholder} height={36} fontSize={12} />
          </div>
          <BrowserKernelField
            mode={mode}
            browserId={browserId}
            selectedBrowser={selectedBrowser}
            fallbackName={editingProfile?.browser_name}
            profileBrowsers={profileBrowsers}
            onSelect={setBrowserId}
          />
        </div>
        <AccountBindingField
          accounts={accounts}
          bindAccountId={bindAccountId}
          selectedAccount={selectedAccount}
          onSelect={(id, email) => {
            setBindAccountId(id);
            if (mode === 'create' && !name.trim() && email) setName(suggestProfileNameFromEmail(email));
          }}
        />
        <ProxyModeField proxyMode={proxyMode} isGecko={selectedBrowser?.engine === 'gecko'} hasAuthAccountProxy={hasAuthAccountProxy} onChange={setProxyMode} />
        <div className="flex flex-col gap-1.5">
          <label className="text-[11.5px] font-medium text-[var(--studio-text-secondary)]">{s.browserFieldNote}</label>
          <StudioTextField value={note} onValueChange={setNote} placeholder={s.browserFieldNotePlaceholder} height={34} fontSize={12} />
        </div>
      </div>
      <EditorFooterActions mode={mode} submitting={submitting} canSubmit={canSubmit} onCancel={onCancel} onSubmit={triggerSubmit} />
    </div>
  );
};
