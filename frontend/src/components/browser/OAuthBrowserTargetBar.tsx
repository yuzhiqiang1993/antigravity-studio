import React, { useEffect, useMemo, useState } from 'react';
import { ChevronDown, FolderPlus, Plus } from 'lucide-react';
import type { BrowserLaunchTarget, DetectedBrowser } from '../../types/ipc';
import { useTranslation } from '../../i18n';
import { useBrowserProfileStore } from '../../stores/useBrowserProfileStore';
import { useAccountStore } from '../../stores/useAccountStore';
import { BrowserLoginWarningBanner } from './BrowserCustomProxyFields';
import { notify } from '../../stores/useNotificationStore';
import { readErrorMessage } from '../../utils/errorMessage';
import { StudioButton } from '../ui/StudioButton';
import { StudioCheckbox } from '../ui/StudioCheckbox';
import { StudioTextField } from '../ui/StudioTextField';
import { StudioDropdownMenu, StudioDropdownMenuItem } from '../ui/StudioMenu';
import { BrowserBrandIcon } from './BrowserBrandIcon';
import { BrowserTargetPicker } from './BrowserTargetPicker';

interface OAuthBrowserTargetBarProps {
  reauthAccountId?: string;
  target: BrowserLaunchTarget;
  onTargetChange: (target: BrowserLaunchTarget) => void;
  autoBind: boolean;
  onAutoBindChange: (checked: boolean) => void;
  bindingLocked?: boolean;
  disabled?: boolean;
}

function QuickCreateInlineRow({
  profileBrowsers,
  onCreated,
}: {
  profileBrowsers: DetectedBrowser[];
  onCreated: (profileId: string) => void;
}) {
  const { s, t } = useTranslation();
  const createManagedProfile = useBrowserProfileStore((st) => st.createManagedProfile);
  const [newName, setNewName] = useState('');
  const [newBrowserId, setNewBrowserId] = useState('');
  const [menuOpen, setMenuOpen] = useState(false);
  const [submitting, setSubmitting] = useState(false);

  const effectiveBrowserId = newBrowserId || profileBrowsers[0]?.id || '';
  const selectedBrowser = profileBrowsers.find((b) => b.id === effectiveBrowserId) ?? null;

  const handleCreate = async () => {
    const trimmed = newName.trim();
    if (!trimmed || !effectiveBrowserId || submitting) return;
    setSubmitting(true);
    try {
      const created = await createManagedProfile({
        name: trimmed,
        browser_id: effectiveBrowserId,
        proxy_mode: 'account',
      });
      notify.success(t('browserToastCreated', { name: created.name }));
      setNewName('');
      onCreated(created.id);
    } catch (err: unknown) {
      notify.error(t('browserToastActionFailed', { error: readErrorMessage(err) || s.commonUnknownError }));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="flex flex-wrap items-center gap-2 pt-0.5">
      <StudioTextField
        value={newName}
        onValueChange={setNewName}
        placeholder={s.browserFieldNamePlaceholder}
        height={30}
        fontSize={11.5}
        className="min-w-[140px] flex-1"
      />
      <div className="relative w-[145px] shrink-0">
        <button
          type="button"
          onClick={() => setMenuOpen((v) => !v)}
          className="flex h-[30px] w-full cursor-pointer items-center justify-between gap-1.5 rounded-lg border px-2 text-[11.5px] font-medium"
          style={{
            backgroundColor: 'var(--md-sys-color-surface)',
            borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 70%, transparent)',
            color: 'var(--studio-text-primary)',
          }}
        >
          <span className="flex min-w-0 items-center gap-1.5">
            <BrowserBrandIcon browserId={selectedBrowser?.id} engine={selectedBrowser?.engine} size={12} />
            <span className="truncate">{selectedBrowser?.name || '-'}</span>
          </span>
          <ChevronDown size={12} className="shrink-0 text-[var(--studio-text-muted)]" />
        </button>
        <StudioDropdownMenu open={menuOpen} onClose={() => setMenuOpen(false)} align="right" minWidth={190}>
          {profileBrowsers.map((b) => (
            <StudioDropdownMenuItem
              key={b.id}
              text={b.name}
              leadingIcon={<BrowserBrandIcon browserId={b.id} engine={b.engine} size={13} />}
              isSelected={b.id === effectiveBrowserId}
              showCheckSlot
              onClick={() => {
                setNewBrowserId(b.id);
                setMenuOpen(false);
              }}
            />
          ))}
        </StudioDropdownMenu>
      </div>
      <StudioButton
        type="button"
        size="xs"
        variant="primary"
        loading={submitting}
        disabled={!newName.trim()}
        icon={<Plus size={12} />}
        onClick={() => void handleCreate()}
      >
        {s.browserActionCreate}
      </StudioButton>
    </div>
  );
}

/** 嵌入添加账号 / 补授权弹窗的紧凑浏览器环境条。 */
export const OAuthBrowserTargetBar: React.FC<OAuthBrowserTargetBarProps> = ({
  reauthAccountId,
  target,
  onTargetChange,
  autoBind,
  onAutoBindChange,
  bindingLocked = false,
  disabled = false,
}) => {
  const { s } = useTranslation();
  const snapshot = useBrowserProfileStore((st) => st.snapshot);
  const ensureLoaded = useBrowserProfileStore((st) => st.ensureLoaded);
  const [creating, setCreating] = useState(false);
  const email = useAccountStore((st) => reauthAccountId ? st.accounts.find((a) => a.id === reauthAccountId)?.profile?.email : undefined);

  useEffect(() => {
    void ensureLoaded();
  }, [ensureLoaded]);

  const profileBrowsers = useMemo(
    () => (snapshot?.browsers ?? []).filter((b) => b.available && b.supports_profiles),
    [snapshot],
  );

  return (
    <div
      className="flex flex-col gap-2 rounded-xl border px-3 py-2.5"
      style={{
        backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 34%, transparent)',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 55%, transparent)',
      }}
    >
      <div className="flex flex-wrap items-center gap-2">
        <span className="shrink-0 text-[11.5px] font-medium text-[var(--studio-text-secondary)]">
          {s.browserOAuthEnvLabel}
        </span>
        <BrowserTargetPicker
          snapshot={snapshot}
          value={target}
          matchEmail={email}
          onChange={onTargetChange}
          size="sm"
          disabled={disabled}
          className="min-w-[200px] flex-1"
        />
        {profileBrowsers.length > 0 && (
          <StudioButton
            type="button"
            size="xs"
            variant={creating ? 'tonal' : 'outlined'}
            disabled={disabled}
            icon={<FolderPlus size={12} />}
            onClick={() => setCreating((v) => !v)}
          >
            {s.browserOAuthQuickCreate}
          </StudioButton>
        )}
      </div>

      {creating && (
        <QuickCreateInlineRow
          profileBrowsers={profileBrowsers}
          onCreated={(id) => {
            onTargetChange({ mode: 'managed_profile', profile_id: id });
            if (!reauthAccountId) onAutoBindChange(true);
            setCreating(false);
          }}
        />
      )}

      {reauthAccountId && email && (
        <BrowserLoginWarningBanner
          snapshot={snapshot}
          target={target}
          accountEmail={email}
          hasExplicitBinding={Boolean(snapshot?.account_bindings[reauthAccountId])}
        />
      )}
      {!reauthAccountId && target.mode !== 'system_default' && (
        <label className="flex cursor-pointer items-center gap-2 text-[11px] text-[var(--studio-text-secondary)]">
          <StudioCheckbox checked={autoBind} disabled={disabled || bindingLocked} onChange={onAutoBindChange} />
          <span>{s.browserOAuthAutoBind}</span>
        </label>
      )}
    </div>
  );
};
