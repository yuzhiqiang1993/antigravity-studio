import React, { useMemo, useState } from 'react';
import { ChevronDown, ChevronRight, FolderOpen, Lock } from 'lucide-react';
import type {
  AccountInfo,
  DetectedBrowser,
  LocalProxyHint,
  ManagedBrowserProfileView,
} from '../../types/ipc';
import { StudioApi } from '../../ipc/bindings';
import { useTranslation } from '../../i18n';
import { useConfigStore } from '../../stores/useConfigStore';
import {
  previewFingerprintProfile,
  shortenLocalPath,
  suggestProfileNameFromEmail,
  type BrowserTimezoneMode,
} from '../../domain/browser/targetDisplay';
import { StudioButton } from '../ui/StudioButton';
import { StudioDropdownMenu, StudioDropdownMenuItem } from '../ui/StudioMenu';
import { StudioSegmented } from '../ui/StudioSegmented';
import { StudioTextField } from '../ui/StudioTextField';
import { BrowserBrandIcon } from './BrowserBrandIcon';
import { BrowserFingerprintSection } from './BrowserFingerprintSection';
import { BrowserProxySelector, resolveProxyPreview } from './BrowserProxySelector';
import {
  parseFingerprintOverrideDraft,
  type BrowserProfileFormDraft,
} from './profileFormDraft';

export {
  buildCreateProfileRequest,
  buildUpdateProfileRequest,
  createBrowserProfileFormDraft,
  isBrowserProfileDraftValid,
  type BrowserProfileFormDraft,
} from './profileFormDraft';

function BrowserKernelDropdown({
  locked,
  browserId,
  selectedBrowser,
  fallbackName,
  profileBrowsers,
  onSelect,
}: {
  locked: boolean;
  browserId: string;
  selectedBrowser: DetectedBrowser | null;
  fallbackName?: string;
  profileBrowsers: DetectedBrowser[];
  onSelect: (id: string) => void;
}) {
  const [open, setOpen] = useState(false);
  return (
    <div className="relative">
      <button
        type="button"
        disabled={locked || profileBrowsers.length === 0}
        onClick={() => setOpen((v) => !v)}
        className={`flex h-9 w-full items-center justify-between gap-2 rounded-lg border px-3 text-[12px] font-medium ${
          locked ? 'cursor-not-allowed opacity-75' : 'cursor-pointer hover:border-[var(--md-sys-color-outline)]'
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
        {locked ? (
          <Lock size={12} className="shrink-0 text-[var(--studio-text-muted)]" />
        ) : (
          <ChevronDown size={13} className="shrink-0 text-[var(--studio-text-muted)]" />
        )}
      </button>
      <StudioDropdownMenu open={open} onClose={() => setOpen(false)} minWidth={230}>
        {profileBrowsers.map((b) => (
          <StudioDropdownMenuItem
            key={b.id}
            text={b.name}
            leadingIcon={<BrowserBrandIcon browserId={b.id} engine={b.engine} size={14} />}
            trailingText={b.engine === 'gecko' ? 'Gecko' : 'Chromium'}
            isSelected={b.id === browserId}
            showCheckSlot
            onClick={() => { onSelect(b.id); setOpen(false); }}
          />
        ))}
      </StudioDropdownMenu>
    </div>
  );
}

function AccountPickerDropdown({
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
          onClick={() => { onSelect('', ''); setOpen(false); }}
        />
        {accounts.map((acc) => {
          const email = acc.profile?.email || acc.id;
          return (
            <StudioDropdownMenuItem
              key={acc.id}
              text={email}
              isSelected={bindAccountId === acc.id}
              showCheckSlot
              onClick={() => { onSelect(acc.id, email); setOpen(false); }}
            />
          );
        })}
      </StudioDropdownMenu>
    </div>
  );
}

function DirectoryAdvancedField({
  mode,
  draft,
  onChange,
}: {
  mode: 'create' | 'edit';
  draft: BrowserProfileFormDraft;
  onChange: (patch: Partial<BrowserProfileFormDraft>) => void;
}) {
  const { s } = useTranslation();
  const pickDir = async () => {
    try {
      const picked = await StudioApi.pickBrowserProfilesDirectory(s.browserFieldExternalDir);
      if (!picked) return;
      const patch: Partial<BrowserProfileFormDraft> = { directoryPath: picked };
      if (!draft.name.trim()) {
        const folder = picked.split(/[\\/]/).filter(Boolean).pop() ?? '';
        if (folder) patch.name = folder;
      }
      onChange(patch);
    } catch { /* cancelled */ }
  };

  return (
    <div className="flex flex-col gap-1">
      <label className="text-[11px] font-medium text-[var(--studio-text-secondary)]">
        {mode === 'create' ? s.browserFieldExternalDir : s.browserAccountSpecDirectory}
      </label>
      {mode === 'create' ? (
        <div className="flex items-center gap-1.5">
          <StudioTextField
            value={draft.directoryPath}
            onValueChange={(directoryPath) => onChange({ directoryPath })}
            placeholder={s.browserFormDirAutoHint}
            clearable
            onClear={() => onChange({ directoryPath: '' })}
            height={32}
            fontSize={11.5}
            className="flex-1"
          />
          <StudioButton type="button" size="sm" variant="outlined" icon={<FolderOpen size={12} />} onClick={() => void pickDir()}>
            {s.browserPickDirectory}
          </StudioButton>
        </div>
      ) : (
        <div className="flex items-center justify-between gap-2 rounded-lg border px-2.5 py-1.5 text-[11px]" style={{ borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 55%, transparent)' }}>
          <span className="truncate font-mono text-[var(--studio-text-secondary)]" title={draft.directoryPath}>
            {shortenLocalPath(draft.directoryPath)}
          </span>
          {draft.directoryPath && (
            <StudioButton type="button" size="xs" variant="text" onClick={() => void StudioApi.revealInFileManager(draft.directoryPath)}>
              {s.browserFormRevealFolder}
            </StudioButton>
          )}
        </div>
      )}
    </div>
  );
}

const REGION_QUICK_PRESETS: ReadonlyArray<{ code: string; timezone: string; language: string }> = [
  { code: 'US', timezone: 'America/New_York', language: 'en-US' },
  { code: 'US-West', timezone: 'America/Los_Angeles', language: 'en-US' },
  { code: 'JP', timezone: 'Asia/Tokyo', language: 'ja-JP' },
  { code: 'SG', timezone: 'Asia/Singapore', language: 'en-SG' },
  { code: 'GB', timezone: 'Europe/London', language: 'en-GB' },
  { code: 'DE', timezone: 'Europe/Berlin', language: 'de-DE' },
  { code: 'KR', timezone: 'Asia/Seoul', language: 'ko-KR' },
  { code: 'TW', timezone: 'Asia/Taipei', language: 'zh-TW' },
  { code: 'HK', timezone: 'Asia/Hong_Kong', language: 'zh-HK' },
];

function RegionQuickPresetRow({
  draft,
  onChange,
}: {
  draft: BrowserProfileFormDraft;
  onChange: (patch: Partial<BrowserProfileFormDraft>) => void;
}) {
  const { s } = useTranslation();
  return (
    <div className="flex flex-col gap-1.5">
      <label className="text-[11px] font-medium text-[var(--studio-text-secondary)]">{s.browserRegionQuickLabel}</label>
      <div className="flex flex-wrap gap-1">
        {REGION_QUICK_PRESETS.map((preset) => {
          const active =
            draft.timezoneMode === 'custom' &&
            draft.timezone === preset.timezone &&
            draft.language === preset.language;
          return (
            <button
              key={preset.code}
              type="button"
              onClick={() => onChange({ timezoneMode: 'custom', timezone: preset.timezone, language: preset.language })}
              className="cursor-pointer rounded-full border px-2 py-0.5 font-mono text-[10.5px] font-medium transition-colors"
              style={
                active
                  ? {
                      backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary) 13%, transparent)',
                      borderColor: 'color-mix(in srgb, var(--md-sys-color-primary) 40%, transparent)',
                      color: 'var(--md-sys-color-primary)',
                    }
                  : {
                      backgroundColor: 'var(--studio-bg-card)',
                      borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 55%, transparent)',
                      color: 'var(--studio-text-secondary)',
                    }
              }
            >
              {preset.code}
            </button>
          );
        })}
      </div>
    </div>
  );
}

function AdvancedProfileFields({
  mode,
  isGecko,
  draft,
  onChange,
}: {
  mode: 'create' | 'edit';
  isGecko: boolean;
  draft: BrowserProfileFormDraft;
  onChange: (patch: Partial<BrowserProfileFormDraft>) => void;
}) {
  const { s } = useTranslation();
  return (
    <div className="flex flex-col gap-2.5 pt-2">
      <DirectoryAdvancedField mode={mode} draft={draft} onChange={onChange} />
      {!isGecko && <RegionQuickPresetRow draft={draft} onChange={onChange} />}
      {!isGecko && (
        <div className="flex flex-col gap-1.5">
          <label className="text-[11px] font-medium text-[var(--studio-text-secondary)]">{s.browserFieldTimezoneMode}</label>
          <StudioSegmented<BrowserTimezoneMode>
            value={draft.timezoneMode}
            onChange={(timezoneMode) => onChange({ timezoneMode })}
            size="sm"
            height={28}
            equalWidth
            className="w-full"
            options={[
              { value: 'auto', label: s.browserTimezoneModeAuto },
              { value: 'system', label: s.browserTimezoneModeSystem },
              { value: 'custom', label: s.browserTimezoneModeCustom },
            ]}
          />
          {draft.timezoneMode === 'custom' && (
            <StudioTextField value={draft.timezone} onValueChange={(timezone) => onChange({ timezone })} placeholder={s.browserFieldTimezonePlaceholder} height={32} fontSize={11.5} />
          )}
        </div>
      )}
      <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
        {!isGecko && (
          <div className="flex flex-col gap-1">
            <label className="text-[11px] font-medium text-[var(--studio-text-secondary)]">{s.browserFieldLanguage}</label>
            <StudioTextField value={draft.language} onValueChange={(language) => onChange({ language })} placeholder={s.browserFieldLanguagePlaceholder} height={32} fontSize={11.5} />
          </div>
        )}
        <div className="flex flex-col gap-1">
          <label className="text-[11px] font-medium text-[var(--studio-text-secondary)]">{s.browserFieldNote}</label>
          <StudioTextField value={draft.note} onValueChange={(note) => onChange({ note })} placeholder={s.browserFieldNotePlaceholder} height={32} fontSize={11.5} />
        </div>
      </div>
      <div className="flex flex-col gap-1">
        <label className="text-[11px] font-medium text-[var(--studio-text-secondary)]">{s.browserFieldExtraArgs}</label>
        <StudioTextField value={draft.extraArgs} onValueChange={(extraArgs) => onChange({ extraArgs })} placeholder={s.browserFieldExtraArgsPlaceholder} height={32} fontSize={11.5} />
      </div>
    </div>
  );
}

function useProfileFormComputed(params: {
  draft: BrowserProfileFormDraft;
  editingProfile?: ManagedBrowserProfileView | null;
  browsers: DetectedBrowser[];
  accounts: AccountInfo[];
  fixedAccount: AccountInfo | null;
  localProxyHints: LocalProxyHint[];
}) {
  const { draft, editingProfile, browsers, accounts, fixedAccount, localProxyHints } = params;
  const { s } = useTranslation();
  const globalProxy = useConfigStore((st) => st.config?.outbound_proxy ?? null);
  const requiredEngine = editingProfile?.needs_browser ? editingProfile.browser_engine : '';
  const profileBrowsers = useMemo(() => browsers.filter((b) => b.available && b.supports_profiles &&
    (!requiredEngine || b.engine === requiredEngine)), [browsers, requiredEngine]);
  const selectedBrowser = useMemo(() => browsers.find((b) => b.id === draft.browserId) ?? null, [browsers, draft.browserId]);
  const selectedAccount = useMemo(
    () => fixedAccount ?? accounts.find((a) => a.id === draft.bindAccountId) ?? null,
    [fixedAccount, accounts, draft.bindAccountId],
  );
  const isGecko = selectedBrowser?.engine === 'gecko';
  const proxyPreview = useMemo(
    () => resolveProxyPreview({ proxyMode: draft.proxyMode, customDraft: draft.customProxyDraft, isGecko, selectedAccount, globalProxy, localProxyHints, s }),
    [draft.proxyMode, draft.customProxyDraft, isGecko, selectedAccount, globalProxy, localProxyHints, s],
  );
  const fpSeed =
    draft.fingerprintSeed.trim() ||
    selectedAccount?.profile?.email ||
    (draft.directoryPath ? draft.directoryPath.split(/[\\/]/).filter(Boolean).pop() ?? '' : '') ||
    editingProfile?.detected_email ||
    editingProfile?.id ||
    draft.name;
  const parsedOv = parseFingerprintOverrideDraft(draft.fingerprintOverride).value;
  const fpPreview = useMemo(() => previewFingerprintProfile(fpSeed, parsedOv), [fpSeed, parsedOv]);
  const tzLabel =
    draft.timezoneMode === 'custom'
      ? draft.timezone.trim() || s.browserTimezoneModeCustom
      : draft.timezoneMode === 'system'
        ? s.browserTimezoneModeSystem
        : proxyPreview.matchedHint?.timezone || editingProfile?.effective_timezone || s.browserTimezoneModeAuto;
  return { profileBrowsers, selectedBrowser, selectedAccount, isGecko, fpPreview, tzLabel };
}

function AdvancedOptionsDrawer(props: {
  mode: 'create' | 'edit';
  isGecko: boolean;
  draft: BrowserProfileFormDraft;
  tzLabel: string;
  open: boolean;
  onToggle: () => void;
  onChange: (patch: Partial<BrowserProfileFormDraft>) => void;
}) {
  const { mode, isGecko, draft, tzLabel, open, onToggle, onChange } = props;
  const { s } = useTranslation();
  const summary = [
    draft.directoryPath.trim() ? shortenLocalPath(draft.directoryPath) : '',
    tzLabel,
    draft.language.trim(),
  ]
    .filter(Boolean)
    .join(' · ');

  return (
    <div
      className="rounded-2xl border px-3.5 py-2.5"
      style={{
        backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 24%, transparent)',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 46%, transparent)',
      }}
    >
      <button
        type="button"
        onClick={onToggle}
        className="flex w-full cursor-pointer items-center justify-between gap-2 text-[11.5px] font-medium text-[var(--studio-text-secondary)]"
      >
        <span className="flex items-center gap-1.5">
          {open ? <ChevronDown size={13} /> : <ChevronRight size={13} />}
          <span>{s.browserFormAdvancedToggle}</span>
        </span>
        <span className="truncate font-mono text-[10.5px] text-[var(--studio-text-muted)]">
          {summary || s.browserFormAdvancedSummary}
        </span>
      </button>
      {open && <AdvancedProfileFields mode={mode} isGecko={isGecko} draft={draft} onChange={onChange} />}
    </div>
  );
}

/** 新建与编辑托管浏览器环境的统一极简表单：核心只留名称/内核、一行代理选择器、实时指纹开关条，其余收进单行折叠抽屉。 */
export const BrowserProfileConfigForm: React.FC<{
  mode: 'create' | 'edit';
  draft: BrowserProfileFormDraft;
  editingProfile?: ManagedBrowserProfileView | null;
  browsers: DetectedBrowser[];
  accounts: AccountInfo[];
  fixedAccount?: AccountInfo | null;
  localProxyHints: LocalProxyHint[];
  showAccountPicker?: boolean;
  onChange: (patch: Partial<BrowserProfileFormDraft>) => void;
}> = ({
  mode,
  draft,
  editingProfile,
  browsers,
  accounts,
  fixedAccount = null,
  localProxyHints,
  showAccountPicker = true,
  onChange,
}) => {
  const { s } = useTranslation();
  const [advancedOpen, setAdvancedOpen] = useState(() => Boolean(mode === 'create' && draft.directoryPath.trim()));
  const c = useProfileFormComputed({ draft, editingProfile, browsers, accounts, fixedAccount, localProxyHints });

  return (
    <div className="flex flex-col gap-3">
      <div
        className="flex flex-col gap-3 rounded-2xl border p-3.5"
        style={{
          backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 32%, transparent)',
          borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 48%, transparent)',
        }}
      >
        <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
          <div className="flex flex-col gap-1">
            <label className="text-[11px] font-medium text-[var(--studio-text-secondary)]">{s.browserFieldName}</label>
            <StudioTextField value={draft.name} onValueChange={(name) => onChange({ name })} placeholder={s.browserFieldNamePlaceholder} height={36} fontSize={12} />
          </div>
          <div className="flex flex-col gap-1">
            <label className="text-[11px] font-medium text-[var(--studio-text-secondary)]">{s.browserFieldBrowser}</label>
            <BrowserKernelDropdown locked={mode === 'edit' && !draft.needsBrowser} browserId={draft.browserId} selectedBrowser={c.selectedBrowser}
              fallbackName={draft.needsBrowser ? s.browserRelinkBadge : editingProfile?.browser_name}
              profileBrowsers={c.profileBrowsers} onSelect={(browserId) => onChange({ browserId })} />
          </div>
        </div>

        {draft.needsBrowser && !draft.browserId && (
          <p className="text-xs text-[var(--studio-badge-warning-fg)]">
            {c.profileBrowsers.length ? s.browserRelinkHint : s.browserRelinkMissing}
          </p>
        )}
        {showAccountPicker && (
          <div className="flex flex-col gap-1">
            <label className="text-[11px] font-medium text-[var(--studio-text-secondary)]">{s.browserFieldBindAccount}</label>
            <AccountPickerDropdown
              accounts={accounts}
              bindAccountId={draft.bindAccountId}
              selectedAccount={c.selectedAccount}
              onSelect={(id, email) => {
                const patch: Partial<BrowserProfileFormDraft> = { bindAccountId: id };
                if (mode === 'create' && !draft.name.trim() && email) patch.name = suggestProfileNameFromEmail(email);
                onChange(patch);
              }}
            />
          </div>
        )}

        <div className="flex flex-col gap-1">
          <label className="text-[11px] font-medium text-[var(--studio-text-secondary)]">{s.browserAccountSpecProxy}</label>
          <BrowserProxySelector
            proxyMode={draft.proxyMode}
            customDraft={draft.customProxyDraft}
            localProxyHints={localProxyHints}
            selectedAccount={c.selectedAccount}
            isGecko={c.isGecko}
            onChangeMode={(proxyMode) => onChange({ proxyMode })}
            onChangeCustomDraft={(customProxyDraft) => onChange({ customProxyDraft })}
          />
        </div>
      </div>

      {!c.isGecko && (
        <BrowserFingerprintSection
          enabled={draft.fingerprintMode !== 'off'}
          seed={draft.fingerprintSeed}
          override={draft.fingerprintOverride}
          preview={c.fpPreview}
          tzLabel={c.tzLabel}
          langLabel={draft.language.trim()}
          onToggle={(checked) => onChange({ fingerprintMode: checked ? 'isolated' : 'off' })}
          onChangeSeed={(fingerprintSeed) => onChange({ fingerprintSeed })}
          onChangeOverride={(fingerprintOverride) => onChange({ fingerprintOverride })}
        />
      )}

      <AdvancedOptionsDrawer
        mode={mode}
        isGecko={c.isGecko}
        draft={draft}
        tzLabel={c.tzLabel}
        open={advancedOpen}
        onToggle={() => setAdvancedOpen((v) => !v)}
        onChange={onChange}
      />
    </div>
  );
};
