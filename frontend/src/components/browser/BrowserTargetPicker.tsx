import React, { useMemo, useState } from 'react';
import { ChevronDown, Globe } from 'lucide-react';
import type {
  BrowserEnvironmentSnapshot,
  BrowserLaunchTarget,
  DetectedBrowser,
} from '../../types/ipc';
import { useTranslation } from '../../i18n';
import { usePrivacyStore } from '../../stores/usePrivacyStore';
import { displayMaskedEmail, maskTextEmails } from '../../utils/privacy';
import { StudioButton } from '../ui/StudioButton';
import { StudioTextField } from '../ui/StudioTextField';
import {
  StudioDropdownMenu,
  StudioDropdownMenuItem,
  StudioMenuDivider,
  StudioMenuSectionLabel,
} from '../ui/StudioMenu';
import {
  SYSTEM_DEFAULT_TARGET,
  browserTargetKey,
  resolveTargetDisplay,
  sameBrowserTarget,
  type BrowserTargetDisplay,
} from '../../domain/browser/targetDisplay';
import { BrowserBrandIcon } from './BrowserBrandIcon';

interface BrowserTargetPickerProps {
  snapshot: BrowserEnvironmentSnapshot | null;
  value: BrowserLaunchTarget;
  onChange: (target: BrowserLaunchTarget) => void;
  matchEmail?: string | null;
  includeSystemDefault?: boolean;
  systemDefaultLabel?: string;
  includeDirectBrowsers?: boolean;
  size?: 'sm' | 'md';
  align?: 'left' | 'right';
  disabled?: boolean;
  className?: string;
  triggerLabelOverride?: string;
}

function PickerTriggerButton({
  display,
  label,
  size,
  disabled,
  onClick,
}: {
  display: BrowserTargetDisplay;
  label: string;
  size: 'sm' | 'md';
  disabled: boolean;
  onClick: () => void;
}) {
  const { s } = useTranslation();
  const heightCls = size === 'sm' ? 'h-8 px-2.5 text-[11.5px]' : 'h-9 px-3 text-[12px]';
  return (
    <button
      type="button"
      disabled={disabled}
      onClick={onClick}
      className={`flex w-full items-center justify-between gap-2 rounded-lg border font-medium transition-colors ${heightCls} ${
        disabled ? 'cursor-not-allowed opacity-55' : 'cursor-pointer hover:border-[var(--md-sys-color-outline)]'
      }`}
      style={{
        backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface) 92%, transparent)',
        borderColor: !display.isAvailable
          ? 'color-mix(in srgb, var(--studio-status-warning) 55%, transparent)'
          : 'color-mix(in srgb, var(--md-sys-color-outline-variant) 70%, transparent)',
        color: 'var(--studio-text-primary)',
      }}
    >
      <span className="flex min-w-0 items-center gap-2">
        {display.kind === 'system_default' ? (
          <Globe size={13} className="shrink-0 text-[var(--studio-text-muted)]" />
        ) : (
          <BrowserBrandIcon browserId={display.browserId} size={13} />
        )}
        {display.isRunning && (
          <span
            className="h-1.5 w-1.5 shrink-0 rounded-full"
            style={{ backgroundColor: 'var(--studio-status-success)' }}
          />
        )}
        <span className="truncate">{label}</span>
        {display.kind === 'managed' && (
          <span
            className="shrink-0 rounded px-1 py-0.5 text-[9.5px] font-semibold leading-none"
            style={{
              backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary) 12%, transparent)',
              color: 'var(--studio-text-accent)',
            }}
          >
            {s.browserManagedBadge}
          </span>
        )}
        {!display.isAvailable && (
          <span
            className="shrink-0 rounded px-1 py-0.5 text-[9.5px] font-semibold leading-none"
            style={{
              backgroundColor: 'color-mix(in srgb, var(--studio-status-warning) 14%, transparent)',
              color: 'var(--studio-status-warning)',
            }}
          >
            {s.browserUnavailableBadge}
          </span>
        )}
      </span>
      <ChevronDown size={13} className="shrink-0 text-[var(--studio-text-muted)]" />
    </button>
  );
}

function SystemProfileMenuSection({
  systemProfiles,
  value,
  normalizedEmail,
  showDivider,
  onSelect,
}: {
  systemProfiles: BrowserEnvironmentSnapshot['system_profiles'];
  value: BrowserLaunchTarget;
  normalizedEmail: string;
  showDivider: boolean;
  onSelect: (target: BrowserLaunchTarget) => void;
}) {
  const { s } = useTranslation();
  const privacy = usePrivacyStore((st) => st.isPrivacyMode);
  if (systemProfiles.length === 0) return null;
  return (
    <>
      {showDivider && <StudioMenuDivider />}
      <StudioMenuSectionLabel text={`${s.browserTabSystem} (${systemProfiles.length})`} />
      {systemProfiles.map((sp) => {
        const itemTarget: BrowserLaunchTarget = {
          mode: 'system_profile',
          browser_id: sp.browser_id,
          profile_directory: sp.profile_directory,
        };
        const matched =
          normalizedEmail !== '' && (sp.detected_email ?? '').trim().toLowerCase() === normalizedEmail;
        return (
          <StudioDropdownMenuItem
            key={browserTargetKey(itemTarget)}
            text={maskTextEmails(`${sp.browser_name} · ${sp.display_name}`, privacy)}
            leadingIcon={<BrowserBrandIcon browserId={sp.browser_id} engine={sp.engine} size={14} />}
            trailingText={matched ? s.browserEmailMatchBadge : displayMaskedEmail(sp.detected_email, privacy, sp.profile_directory)}
            isSelected={sameBrowserTarget(value, itemTarget)}
            showCheckSlot
            onClick={() => onSelect(itemTarget)}
          />
        );
      })}
    </>
  );
}

function formatManagedPickerTrailing(
  mp: BrowserEnvironmentSnapshot['managed_profiles'][number],
  s: ReturnType<typeof useTranslation>['s'],
): string {
  if (mp.needs_browser) return s.browserRelinkBadge;
  if (!mp.browser_available) return s.browserUnavailableBadge;
  const parts: string[] = [];
  if (mp.is_running) parts.push(s.browserRunningBadge);
  if (mp.effective_proxy) {
    parts.push(mp.effective_proxy.replace(/^[a-z0-9+.-]+:\/\//i, ''));
  }
  if (mp.fingerprint_id) {
    parts.push(`#${mp.fingerprint_id.slice(0, 6)}`);
  }
  return parts.length > 0 ? parts.join(' · ') : s.browserManagedBadge;
}

function PickerMenuSections({
  snapshot,
  value,
  normalizedEmail,
  includeSystemDefault,
  systemDefaultLabel,
  directBrowsers,
  onSelect,
}: {
  snapshot: BrowserEnvironmentSnapshot | null;
  value: BrowserLaunchTarget;
  normalizedEmail: string;
  includeSystemDefault: boolean;
  systemDefaultLabel?: string;
  directBrowsers: DetectedBrowser[];
  onSelect: (target: BrowserLaunchTarget) => void;
}) {
  const { s } = useTranslation();
  const managed = snapshot?.managed_profiles ?? [];
  const privacy = usePrivacyStore((st) => st.isPrivacyMode);
  const systemProfiles = snapshot?.system_profiles ?? [];

  return (
    <>
      {includeSystemDefault && (
        <StudioDropdownMenuItem
          text={systemDefaultLabel || s.browserSystemDefault}
          leadingIcon={<Globe size={14} />}
          isSelected={sameBrowserTarget(value, SYSTEM_DEFAULT_TARGET)}
          showCheckSlot
          onClick={() => onSelect(SYSTEM_DEFAULT_TARGET)}
        />
      )}
      {managed.length > 0 && (
        <>
          {includeSystemDefault && <StudioMenuDivider />}
          <StudioMenuSectionLabel text={`${s.browserTabManaged} (${managed.length})`} />
          {managed.map((mp) => {
            const itemTarget: BrowserLaunchTarget = { mode: 'managed_profile', profile_id: mp.id };
            return (
              <StudioDropdownMenuItem
                key={mp.id}
                text={maskTextEmails(`${mp.name} · ${mp.browser_name}`, privacy)}
                leadingIcon={<BrowserBrandIcon browserId={mp.browser_id} engine={mp.browser_engine} size={14} />}
                trailingText={formatManagedPickerTrailing(mp, s)}
                isSelected={sameBrowserTarget(value, itemTarget)}
                showCheckSlot
                onClick={() => onSelect(itemTarget)}
              />
            );
          })}
        </>
      )}
      <SystemProfileMenuSection
        systemProfiles={systemProfiles}
        value={value}
        normalizedEmail={normalizedEmail}
        showDivider={includeSystemDefault || managed.length > 0}
        onSelect={onSelect}
      />
      {directBrowsers.length > 0 && (
        <>
          <StudioMenuDivider />
          <StudioMenuSectionLabel text={s.browserTabKernels} />
          {directBrowsers.map((b) => {
            const itemTarget: BrowserLaunchTarget = {
              mode: b.is_custom ? 'custom_browser' : 'system_profile',
              browser_id: b.id,
            };
            return (
              <StudioDropdownMenuItem
                key={browserTargetKey(itemTarget)}
                text={b.name}
                leadingIcon={<BrowserBrandIcon browserId={b.id} engine={b.engine} size={14} />}
                trailingText={b.is_custom ? s.browserCustomBadge : s.browserTargetDefaultProfileHint}
                isSelected={sameBrowserTarget(value, itemTarget)}
                showCheckSlot
                onClick={() => onSelect(itemTarget)}
              />
            );
          })}
        </>
      )}
    </>
  );
}

function ManualProfileField({ value, onSelect }: {
  value: BrowserLaunchTarget;
  onSelect: (target: BrowserLaunchTarget) => void;
}) {
  const { s } = useTranslation();
  const [draft, setDraft] = useState<string | null>(null);
  const apply = () => onSelect({ ...value, profile_directory: draft?.trim() || undefined });
  if (draft === null) {
    return <StudioDropdownMenuItem text={s.browserManualProfileToggle} onClick={() => setDraft(value.profile_directory ?? '')} />;
  }
  return (
    <div className="space-y-1.5 px-2 py-1.5">
      <p className="text-[11px] leading-4 text-[var(--studio-text-secondary)]">{s.browserManualProfilePlaceholder}</p>
      <div className="flex items-center gap-1.5">
        <StudioTextField
          value={draft} onValueChange={setDraft} onEnter={apply} autoFocus
          ariaLabel={s.browserManualProfileToggle} height={30} fontSize={12} className="min-w-0 flex-1"
        />
        <StudioButton type="button" size="xs" onClick={apply}>{s.commonApply}</StudioButton>
      </div>
    </div>
  );
}

/** 统一的浏览器/Profile 分组下拉选择器。 */
export const BrowserTargetPicker: React.FC<BrowserTargetPickerProps> = ({
  snapshot,
  value,
  onChange,
  matchEmail,
  includeSystemDefault = true,
  systemDefaultLabel,
  includeDirectBrowsers = true,
  size = 'md',
  align = 'left',
  disabled = false,
  className = '',
  triggerLabelOverride,
}) => {
  const { s } = useTranslation();
  const [open, setOpen] = useState(false);
  const display = useMemo(
    () => resolveTargetDisplay(snapshot, value, systemDefaultLabel || s.browserSystemDefault),
    [snapshot, value, systemDefaultLabel, s.browserSystemDefault],
  );
  const directBrowsers = useMemo(
    () =>
      includeDirectBrowsers
        ? (snapshot?.browsers ?? []).filter((b) => b.available)
        : [],
    [snapshot, includeDirectBrowsers],
  );

  const privacy = usePrivacyStore((st) => st.isPrivacyMode);
  const supportsManual = (value.mode === 'system_profile' || value.mode === 'custom_browser') &&
    directBrowsers.some((browser) => browser.id === value.browser_id && browser.supports_profiles);
  const selectTarget = (target: BrowserLaunchTarget) => {
    setOpen(false);
    onChange(target);
  };

  return (
    <div className={`relative ${className}`}>
      <PickerTriggerButton
        display={display}
        label={snapshot ? maskTextEmails(triggerLabelOverride ?? display.label, privacy) : s.browserPendingTarget}
        size={size}
        disabled={disabled}
        onClick={() => setOpen((v) => !v)}
      />
      <StudioDropdownMenu open={open} onClose={() => setOpen(false)} align={align} minWidth={300} maxHeight={340}>
        {supportsManual && (
          <>
            <ManualProfileField key={browserTargetKey(value)} value={value} onSelect={selectTarget} />
            <StudioMenuDivider />
          </>
        )}
        <PickerMenuSections
          snapshot={snapshot}
          value={value}
          normalizedEmail={(matchEmail ?? '').trim().toLowerCase()}
          includeSystemDefault={includeSystemDefault}
          systemDefaultLabel={systemDefaultLabel}
          directBrowsers={directBrowsers}
          onSelect={selectTarget}
        />
      </StudioDropdownMenu>
    </div>
  );
};
