import React, { useMemo, useState } from 'react';
import { Check, ExternalLink, Info, Link2, Star } from 'lucide-react';
import type {
  AccountInfo,
  BrowserLaunchTarget,
  SystemBrowserProfile,
} from '../../types/ipc';
import { useTranslation } from '../../i18n';
import { StudioButton } from '../ui/StudioButton';
import { StudioDropdownMenu, StudioDropdownMenuItem } from '../ui/StudioMenu';
import { browserTargetKey, sameBrowserTarget } from '../../domain/browser/targetDisplay';
import { BrowserBrandIcon } from './BrowserBrandIcon';

interface BrowserSystemTabProps {
  profiles: SystemBrowserProfile[];
  defaultTarget: BrowserLaunchTarget;
  accountBindings: Record<string, BrowserLaunchTarget>;
  accounts: AccountInfo[];
  hasQuery: boolean;
  onOpen: (profile: SystemBrowserProfile) => void;
  onSetDefault: (profile: SystemBrowserProfile) => void;
  onBindAccount: (accountId: string, profile: SystemBrowserProfile) => void;
}

function SystemProfileRowActions({
  target,
  isDefault,
  accountBindings,
  accounts,
  matchedAcc,
  matchedAlreadyBound,
  menuOpen,
  onToggleMenu,
  onCloseMenu,
  onOpen,
  onSetDefault,
  onBindAccount,
}: {
  target: BrowserLaunchTarget;
  isDefault: boolean;
  accountBindings: Record<string, BrowserLaunchTarget>;
  accounts: AccountInfo[];
  matchedAcc: AccountInfo | null;
  matchedAlreadyBound: boolean;
  menuOpen: boolean;
  onToggleMenu: () => void;
  onCloseMenu: () => void;
  onOpen: () => void;
  onSetDefault: () => void;
  onBindAccount: (accountId: string) => void;
}) {
  const { s, t } = useTranslation();
  return (
    <div className="flex shrink-0 items-center gap-1.5">
      {matchedAcc && !matchedAlreadyBound && (
        <StudioButton type="button" size="xs" variant="tonal" icon={<Link2 size={11} />} onClick={() => onBindAccount(matchedAcc.id)}>
          <span className="max-w-[140px] truncate">
            {t('browserActionQuickBindAccount', { email: matchedAcc.profile?.email || matchedAcc.id })}
          </span>
        </StudioButton>
      )}
      <StudioButton type="button" size="xs" variant="neutral" icon={<ExternalLink size={12} />} onClick={onOpen}>
        {s.browserActionOpen}
      </StudioButton>
      {accounts.length > 0 && (
        <div className="relative">
          <StudioButton type="button" size="xs" variant="outlined" onClick={onToggleMenu}>
            {s.browserActionBindAccount}
          </StudioButton>
          <StudioDropdownMenu open={menuOpen} onClose={onCloseMenu} align="right" minWidth={240} maxHeight={260}>
            {accounts.map((acc) => (
              <StudioDropdownMenuItem
                key={acc.id}
                text={acc.profile?.email || acc.id}
                isSelected={sameBrowserTarget(accountBindings[acc.id], target)}
                showCheckSlot
                onClick={() => { onCloseMenu(); onBindAccount(acc.id); }}
              />
            ))}
          </StudioDropdownMenu>
        </div>
      )}
      {!isDefault && (
        <button
          type="button"
          onClick={onSetDefault}
          title={s.browserActionSetDefault}
          className="flex h-[26px] w-[26px] cursor-pointer items-center justify-center rounded-lg text-[var(--studio-text-muted)] transition-colors hover:bg-black/5 hover:text-[var(--studio-text-accent)] dark:hover:bg-white/10"
        >
          <Star size={13} />
        </button>
      )}
    </div>
  );
}

interface SystemProfileRowProps {
  profile: SystemBrowserProfile;
  defaultTarget: BrowserLaunchTarget;
  accountBindings: Record<string, BrowserLaunchTarget>;
  accounts: AccountInfo[];
  matchedAcc: AccountInfo | null;
  menuOpen: boolean;
  onToggleMenu: () => void;
  onCloseMenu: () => void;
  onOpen: () => void;
  onSetDefault: () => void;
  onBindAccount: (accountId: string) => void;
}

function SystemProfileRow(p: SystemProfileRowProps) {
  const { s, t } = useTranslation();
  const target: BrowserLaunchTarget = {
    mode: 'system_profile',
    browser_id: p.profile.browser_id,
    profile_directory: p.profile.profile_directory,
  };
  const isDefault = sameBrowserTarget(p.defaultTarget, target);
  const matchedAlreadyBound = p.matchedAcc != null && sameBrowserTarget(p.accountBindings[p.matchedAcc.id], target);
  const boundCount = Object.values(p.accountBindings).filter((b) => sameBrowserTarget(b, target)).length;

  return (
    <div
      className="flex items-center justify-between gap-3 rounded-xl px-3.5 py-2.5"
      style={{ backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 40%, var(--md-sys-color-surface))' }}
    >
      <div className="min-w-0 flex-1">
        <div className="flex flex-wrap items-center gap-1.5">
          <span className="truncate text-[13px] font-semibold text-[var(--studio-text-primary)]">{p.profile.display_name}</span>
          <span className="rounded bg-black/5 px-1.5 py-0.5 font-mono text-[10px] text-[var(--studio-text-muted)] dark:bg-white/8">
            {p.profile.profile_directory}
          </span>
          {isDefault && (
            <span
              className="inline-flex items-center gap-0.5 rounded px-1.5 py-0.5 text-[10px] font-semibold leading-none"
              style={{ backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary) 13%, transparent)', color: 'var(--studio-text-accent)' }}
            >
              <Check size={10} />
              {s.browserActionIsDefault}
            </span>
          )}
          {boundCount > 0 && (
            <span
              className="rounded px-1.5 py-0.5 text-[10px] font-medium leading-none"
              style={{ backgroundColor: 'color-mix(in srgb, var(--studio-status-success) 13%, transparent)', color: 'var(--studio-status-success)' }}
            >
              {t('browserBoundCount', { count: boundCount })}
            </span>
          )}
        </div>
        {p.profile.detected_email && (
          <div className="mt-0.5 truncate font-mono text-[10.5px] text-[var(--studio-text-muted)]">{p.profile.detected_email}</div>
        )}
      </div>

      <SystemProfileRowActions
        target={target}
        isDefault={isDefault}
        accountBindings={p.accountBindings}
        accounts={p.accounts}
        matchedAcc={p.matchedAcc}
        matchedAlreadyBound={matchedAlreadyBound}
        menuOpen={p.menuOpen}
        onToggleMenu={p.onToggleMenu}
        onCloseMenu={p.onCloseMenu}
        onOpen={p.onOpen}
        onSetDefault={p.onSetDefault}
        onBindAccount={p.onBindAccount}
      />
    </div>
  );
}

export const BrowserSystemTab: React.FC<BrowserSystemTabProps> = ({
  profiles,
  defaultTarget,
  accountBindings,
  accounts,
  hasQuery,
  onOpen,
  onSetDefault,
  onBindAccount,
}) => {
  const { s } = useTranslation();
  const [bindMenuKey, setBindMenuKey] = useState<string | null>(null);

  const accountByEmail = useMemo(() => {
    const map = new Map<string, AccountInfo>();
    for (const acc of accounts) {
      const email = (acc.profile?.email ?? '').trim().toLowerCase();
      if (email) map.set(email, acc);
    }
    return map;
  }, [accounts]);

  const grouped = useMemo(() => {
    const groups = new Map<string, { browserName: string; engine: string; items: SystemBrowserProfile[] }>();
    for (const p of profiles) {
      const existing = groups.get(p.browser_id);
      if (existing) existing.items.push(p);
      else groups.set(p.browser_id, { browserName: p.browser_name, engine: p.engine, items: [p] });
    }
    return Array.from(groups.entries());
  }, [profiles]);

  if (profiles.length === 0) {
    return (
      <div
        className="rounded-2xl px-6 py-10 text-center text-[12px] text-[var(--studio-text-muted)]"
        style={{ backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 34%, transparent)' }}
      >
        {hasQuery ? s.browserEmptySearch : s.browserEmptySystem}
      </div>
    );
  }

  return (
    <div className="flex flex-col gap-3.5">
      <div
        className="flex items-center gap-2 rounded-xl px-3 py-2 text-[11.5px] text-[var(--studio-text-secondary)]"
        style={{ backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary) 7%, transparent)' }}
      >
        <Info size={13} className="shrink-0 text-[var(--studio-text-accent)]" />
        <span>{s.browserSystemReadOnlyHint}</span>
      </div>

      {grouped.map(([browserId, group]) => (
        <section key={browserId} className="flex flex-col gap-1.5">
          <div className="flex items-center gap-2 px-1">
            <BrowserBrandIcon browserId={browserId} engine={group.engine} size={13} />
            <span className="text-[11.5px] font-semibold text-[var(--studio-text-secondary)]">{group.browserName}</span>
            <span className="font-mono text-[10.5px] text-[var(--studio-text-muted)]">({group.items.length})</span>
          </div>
          <div className="flex flex-col gap-1.5">
            {group.items.map((profile) => {
              const key = browserTargetKey({
                mode: 'system_profile',
                browser_id: profile.browser_id,
                profile_directory: profile.profile_directory,
              });
              const matched = profile.detected_email
                ? accountByEmail.get(profile.detected_email.trim().toLowerCase()) ?? null
                : null;
              return (
                <SystemProfileRow
                  key={key}
                  profile={profile}
                  defaultTarget={defaultTarget}
                  accountBindings={accountBindings}
                  accounts={accounts}
                  matchedAcc={matched}
                  menuOpen={bindMenuKey === key}
                  onToggleMenu={() => setBindMenuKey(bindMenuKey === key ? null : key)}
                  onCloseMenu={() => setBindMenuKey(null)}
                  onOpen={() => onOpen(profile)}
                  onSetDefault={() => onSetDefault(profile)}
                  onBindAccount={(accId) => onBindAccount(accId, profile)}
                />
              );
            })}
          </div>
        </section>
      ))}
    </div>
  );
};
