import React, { useEffect, useMemo, useState } from 'react';
import { AlertTriangle, ChevronDown, ExternalLink, Globe, Info, Sparkles } from 'lucide-react';
import type {
  AccountInfo,
  BrowserEnvironmentSnapshot,
  BrowserLaunchTarget,
  DetectedBrowser,
  SystemBrowserProfile,
} from '../../types/ipc';
import { useTranslation } from '../../i18n';
import { useBrowserProfileStore } from '../../stores/useBrowserProfileStore';
import { notify } from '../../stores/useNotificationStore';
import { readErrorMessage } from '../../utils/errorMessage';
import { StudioDialogScaffold } from '../ui/StudioDialogScaffold';
import { StudioButton } from '../ui/StudioButton';
import { StudioSegmented } from '../ui/StudioSegmented';
import { StudioTextField } from '../ui/StudioTextField';
import { StudioDropdownMenu, StudioDropdownMenuItem } from '../ui/StudioMenu';
import {
  SYSTEM_DEFAULT_TARGET,
  findEmailMatchedSystemProfile,
  resolveAccountBindingTarget,
  resolveTargetDisplay,
  suggestProfileNameFromEmail,
  type BrowserProxyMode,
} from '../../domain/browser/targetDisplay';
import { BrowserBrandIcon } from './BrowserBrandIcon';
import { BrowserTargetPicker } from './BrowserTargetPicker';

type BindingModeTab = 'global' | 'existing' | 'create';

interface AccountBrowserBindingDialogProps {
  account: AccountInfo;
  onDismiss: () => void;
  onManageProfiles?: () => void;
}

const TEST_URL = 'https://accounts.google.com/';

function ExistingTargetSection({
  snapshot,
  email,
  selectedTarget,
  matchedSys,
  onSelect,
}: {
  snapshot: BrowserEnvironmentSnapshot | null;
  email: string;
  selectedTarget: BrowserLaunchTarget;
  matchedSys: SystemBrowserProfile | null;
  onSelect: (target: BrowserLaunchTarget) => void;
}) {
  const { s } = useTranslation();
  return (
    <div
      className="flex flex-col gap-3 rounded-xl border p-3.5"
      style={{
        backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 36%, transparent)',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 55%, transparent)',
      }}
    >
      <BrowserTargetPicker
        snapshot={snapshot}
        value={selectedTarget}
        onChange={onSelect}
        matchEmail={email}
        includeSystemDefault={false}
      />
      {matchedSys && (
        <div className="flex items-center justify-between gap-2 rounded-lg bg-black/5 px-2.5 py-2 text-[11.5px] dark:bg-white/6">
          <span className="flex min-w-0 items-center gap-1.5 text-[var(--studio-text-secondary)]">
            <Sparkles size={13} className="shrink-0 text-[var(--studio-text-accent)]" />
            <span className="truncate">
              {s.browserEmailMatchBadge}: {matchedSys.browser_name} · {matchedSys.display_name}
            </span>
          </span>
          <StudioButton
            type="button"
            size="xs"
            variant="tonal"
            onClick={() =>
              onSelect({
                mode: 'system_profile',
                browser_id: matchedSys.browser_id,
                profile_directory: matchedSys.profile_directory,
              })
            }
          >
            {s.browserActionBindAccount}
          </StudioButton>
        </div>
      )}
    </div>
  );
}

function BrowserKernelSelectButton({
  profileBrowsers,
  effectiveBrowserId,
  selectedBrowser,
  onBrowserChange,
}: {
  profileBrowsers: DetectedBrowser[];
  effectiveBrowserId: string;
  selectedBrowser: DetectedBrowser | null;
  onBrowserChange: (id: string) => void;
}) {
  const [menuOpen, setMenuOpen] = useState(false);
  return (
    <div className="relative">
      <button
        type="button"
        onClick={() => setMenuOpen((v) => !v)}
        className="flex h-[34px] w-full cursor-pointer items-center justify-between gap-2 rounded-lg border px-2.5 text-[12px] font-medium"
        style={{
          backgroundColor: 'var(--md-sys-color-surface)',
          borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 70%, transparent)',
          color: 'var(--studio-text-primary)',
        }}
      >
        <span className="flex min-w-0 items-center gap-1.5">
          <BrowserBrandIcon browserId={selectedBrowser?.id} engine={selectedBrowser?.engine} size={13} />
          <span className="truncate">{selectedBrowser?.name || '-'}</span>
        </span>
        <ChevronDown size={13} className="shrink-0 text-[var(--studio-text-muted)]" />
      </button>
      <StudioDropdownMenu open={menuOpen} onClose={() => setMenuOpen(false)} minWidth={210}>
        {profileBrowsers.map((b) => (
          <StudioDropdownMenuItem
            key={b.id}
            text={b.name}
            leadingIcon={<BrowserBrandIcon browserId={b.id} engine={b.engine} size={14} />}
            isSelected={b.id === effectiveBrowserId}
            showCheckSlot
            onClick={() => { onBrowserChange(b.id); setMenuOpen(false); }}
          />
        ))}
      </StudioDropdownMenu>
    </div>
  );
}

function CreateIsolatedSection({
  profileBrowsers,
  effectiveBrowserId,
  newName,
  newProxyMode,
  hasAuthAccountProxy,
  onNameChange,
  onBrowserChange,
  onProxyModeChange,
}: {
  profileBrowsers: DetectedBrowser[];
  effectiveBrowserId: string;
  newName: string;
  newProxyMode: BrowserProxyMode;
  hasAuthAccountProxy: boolean;
  onNameChange: (v: string) => void;
  onBrowserChange: (id: string) => void;
  onProxyModeChange: (m: BrowserProxyMode) => void;
}) {
  const { s } = useTranslation();
  const selectedBrowser = profileBrowsers.find((b) => b.id === effectiveBrowserId) ?? null;

  return (
    <div
      className="flex flex-col gap-3 rounded-xl border p-3.5"
      style={{
        backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 36%, transparent)',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 55%, transparent)',
      }}
    >
      {profileBrowsers.length === 0 ? (
        <div className="flex items-start gap-2 text-[12px] text-[var(--studio-status-warning)]">
          <AlertTriangle size={14} className="mt-0.5 shrink-0" />
          <span>{s.browserNoSupportedBrowsers}</span>
        </div>
      ) : (
        <>
          <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
            <div className="flex flex-col gap-1">
              <label className="text-[11px] font-medium text-[var(--studio-text-secondary)]">{s.browserFieldName}</label>
              <StudioTextField value={newName} onValueChange={onNameChange} placeholder={s.browserFieldNamePlaceholder} height={34} fontSize={12} />
            </div>
            <div className="flex flex-col gap-1">
              <label className="text-[11px] font-medium text-[var(--studio-text-secondary)]">{s.browserFieldBrowser}</label>
              <BrowserKernelSelectButton
                profileBrowsers={profileBrowsers}
                effectiveBrowserId={effectiveBrowserId}
                selectedBrowser={selectedBrowser}
                onBrowserChange={onBrowserChange}
              />
            </div>
          </div>

          <div className="flex flex-col gap-1.5">
            <label className="text-[11px] font-medium text-[var(--studio-text-secondary)]">{s.browserFieldProxyMode}</label>
            <StudioSegmented<BrowserProxyMode>
              value={newProxyMode}
              onChange={onProxyModeChange}
              size="sm"
              height={30}
              equalWidth
              className="w-full"
              options={[
                { value: 'system', label: s.browserProxyModeSystem },
                { value: 'account', label: s.browserProxyModeAccount },
                { value: 'global', label: s.browserProxyModeGlobal },
              ]}
            />
            <span className="flex items-start gap-1 text-[11px] text-[var(--studio-text-muted)]">
              <Info size={12} className="mt-0.5 shrink-0" />
              <span>{selectedBrowser?.engine === 'gecko' ? s.browserProxyGeckoHint : s.browserProxyAccountHint}</span>
            </span>
            {hasAuthAccountProxy && (
              <span className="flex items-start gap-1 text-[11px] text-[var(--studio-status-warning)]">
                <AlertTriangle size={12} className="mt-0.5 shrink-0" />
                <span>{s.browserProxyAuthWarning}</span>
              </span>
            )}
          </div>
        </>
      )}
    </div>
  );
}

function FollowGlobalCard({ globalLabel }: { globalLabel: string }) {
  const { s, t } = useTranslation();
  return (
    <div
      className="flex items-center gap-3 rounded-xl border px-3.5 py-3"
      style={{
        backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 42%, transparent)',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 55%, transparent)',
      }}
    >
      <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-full" style={{ backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary) 10%, transparent)' }}>
        <Globe size={18} style={{ color: 'var(--md-sys-color-primary)' }} />
      </span>
      <div className="min-w-0">
        <div className="text-[13px] font-semibold text-[var(--studio-text-primary)]">{s.browserFollowGlobal}</div>
        <div className="text-[12px] text-[var(--studio-text-secondary)]">{t('browserFollowGlobalDesc', { target: globalLabel })}</div>
      </div>
    </div>
  );
}

function useAccountBindingDraft(account: AccountInfo, onDismiss: () => void) {
  const { s, t } = useTranslation();
  const snapshot = useBrowserProfileStore((st) => st.snapshot);
  const ensureLoaded = useBrowserProfileStore((st) => st.ensureLoaded);
  const bindAccountTarget = useBrowserProfileStore((st) => st.bindAccountTarget);
  const createManagedProfile = useBrowserProfileStore((st) => st.createManagedProfile);

  useEffect(() => {
    void ensureLoaded();
  }, [ensureLoaded]);

  const email = (account.profile?.email || '').trim() || account.id;
  const currentBinding = resolveAccountBindingTarget(snapshot, account.id);
  const globalDisplay = resolveTargetDisplay(snapshot, snapshot?.default_target, s.browserSystemDefault);
  const matchedSys = useMemo(() => findEmailMatchedSystemProfile(snapshot, email), [snapshot, email]);
  const profileBrowsers = useMemo(() => (snapshot?.browsers ?? []).filter((b) => b.available && b.supports_profiles), [snapshot]);

  const [mode, setMode] = useState<BindingModeTab>(currentBinding ? 'existing' : 'global');
  const [selectedTarget, setSelectedTarget] = useState<BrowserLaunchTarget>(
    currentBinding ??
      (matchedSys
        ? { mode: 'system_profile', browser_id: matchedSys.browser_id, profile_directory: matchedSys.profile_directory }
        : SYSTEM_DEFAULT_TARGET),
  );
  const [newName, setNewName] = useState(() => suggestProfileNameFromEmail(email));
  const [newBrowserId, setNewBrowserId] = useState('');
  const [newProxyMode, setNewProxyMode] = useState<BrowserProxyMode>('account');
  const [saving, setSaving] = useState(false);

  const effectiveBrowserId = newBrowserId || profileBrowsers[0]?.id || '';
  const hasAuthAccountProxy = Boolean(
    mode === 'create' &&
      newProxyMode === 'account' &&
      account.proxy_config?.enabled &&
      (account.proxy_config.username?.trim() || account.proxy_config.password),
  );
  const canSave =
    !saving &&
    (mode === 'global' ||
      (mode === 'existing' && selectedTarget.mode !== 'system_default') ||
      (mode === 'create' && newName.trim().length > 0 && effectiveBrowserId.length > 0));

  const save = async () => {
    if (!canSave) return;
    setSaving(true);
    try {
      if (mode === 'global') {
        await bindAccountTarget(account.id, SYSTEM_DEFAULT_TARGET);
        notify.success(s.browserToastBound);
      } else if (mode === 'existing') {
        await bindAccountTarget(account.id, selectedTarget);
        notify.success(s.browserToastBound);
      } else {
        const created = await createManagedProfile({
          name: newName.trim(),
          browser_id: effectiveBrowserId,
          proxy_mode: newProxyMode,
          bind_account_id: account.id,
        });
        notify.success(t('browserToastCreated', { name: created.name }));
      }
      onDismiss();
    } catch (err: unknown) {
      notify.error(t('browserToastActionFailed', { error: readErrorMessage(err) || s.commonUnknownError }));
    } finally {
      setSaving(false);
    }
  };

  return {
    snapshot, email, globalDisplay, matchedSys, profileBrowsers, mode, setMode,
    selectedTarget, setSelectedTarget, newName, setNewName, setNewBrowserId,
    newProxyMode, setNewProxyMode, effectiveBrowserId, hasAuthAccountProxy, canSave, saving, save,
  };
}

export const AccountBrowserBindingDialog: React.FC<AccountBrowserBindingDialogProps> = ({
  account,
  onDismiss,
  onManageProfiles,
}) => {
  const { s } = useTranslation();
  const openExternalUrl = useBrowserProfileStore((st) => st.openExternalUrl);
  const d = useAccountBindingDraft(account, onDismiss);

  return (
    <StudioDialogScaffold
      title={d.email}
      subtitle={s.browserAccountDialogSubtitle}
      icon={<Globe size={18} />}
      maxWidth={500}
      onDismiss={onDismiss}
      actionsClassName="justify-between"
      actions={
        <>
          <div className="flex items-center gap-1.5">
            {d.mode !== 'create' && (
              <StudioButton
                type="button"
                variant="outlined"
                size="sm"
                icon={<ExternalLink size={13} />}
                onClick={() => {
                  const target = d.mode === 'existing' ? d.selectedTarget : d.snapshot?.default_target ?? SYSTEM_DEFAULT_TARGET;
                  void openExternalUrl(TEST_URL, { accountId: account.id, overrideTarget: target });
                }}
              >
                {s.browserSettingsTestOpen}
              </StudioButton>
            )}
            {onManageProfiles && (
              <StudioButton type="button" variant="text" size="sm" onClick={() => { onDismiss(); onManageProfiles(); }}>
                {s.browserSettingsManageBtn}
              </StudioButton>
            )}
          </div>
          <div className="flex items-center gap-2">
            <StudioButton type="button" variant="outlined" size="sm" onClick={onDismiss}>{s.commonCancel}</StudioButton>
            <StudioButton type="button" variant="primary" size="sm" loading={d.saving} disabled={!d.canSave} onClick={() => void d.save()}>
              {s.browserActionSave}
            </StudioButton>
          </div>
        </>
      }
    >
      <div className="flex flex-col gap-3.5 py-1">
        <StudioSegmented<BindingModeTab>
          value={d.mode}
          onChange={d.setMode}
          size="md"
          height={34}
          equalWidth
          className="w-full"
          options={[
            { value: 'global', label: s.browserAccountTabGlobal },
            { value: 'existing', label: s.browserAccountTabExisting },
            { value: 'create', label: s.browserAccountTabCreate },
          ]}
        />
        {d.mode === 'global' && <FollowGlobalCard globalLabel={d.globalDisplay.label} />}
        {d.mode === 'existing' && (
          <ExistingTargetSection snapshot={d.snapshot} email={d.email} selectedTarget={d.selectedTarget} matchedSys={d.matchedSys} onSelect={d.setSelectedTarget} />
        )}
        {d.mode === 'create' && (
          <CreateIsolatedSection
            profileBrowsers={d.profileBrowsers}
            effectiveBrowserId={d.effectiveBrowserId}
            newName={d.newName}
            newProxyMode={d.newProxyMode}
            hasAuthAccountProxy={d.hasAuthAccountProxy}
            onNameChange={d.setNewName}
            onBrowserChange={d.setNewBrowserId}
            onProxyModeChange={d.setNewProxyMode}
          />
        )}
      </div>
    </StudioDialogScaffold>
  );
};
