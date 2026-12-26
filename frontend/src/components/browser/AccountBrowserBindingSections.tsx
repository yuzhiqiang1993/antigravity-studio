import { usePrivacyStore } from '../../stores/usePrivacyStore';
import { displayMaskedEmail, maskTextEmails } from '../../utils/privacy';
import { FolderOpen, Globe, Mail, Plus, Sparkles } from 'lucide-react';
import type {
  BrowserEnvironmentSnapshot,
  BrowserLaunchTarget,
  ManagedBrowserProfileView,
  SystemBrowserProfile,
} from '../../types/ipc';
import { useTranslation } from '../../i18n';
import { StudioButton } from '../ui/StudioButton';
import { findManagedProfileById } from '../../domain/browser/targetDisplay';
import { BrowserTargetPicker } from './BrowserTargetPicker';
import { BrowserLoginWarningBanner } from './BrowserCustomProxyFields';
import { ManagedProfileSpecCard } from './ManagedProfileSpecCard';

function EmailMatchBanner({
  matchedSys,
  onBind,
}: {
  matchedSys: SystemBrowserProfile;
  onBind: () => void;
}) {
  const { s } = useTranslation();
  return (
    <div
      className="flex items-center justify-between gap-2 rounded-xl px-3 py-2 text-[11.5px]"
      style={{ backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary) 8%, transparent)' }}
    >
      <span className="flex min-w-0 items-center gap-1.5 text-[var(--studio-text-secondary)]">
        <Sparkles size={13} className="shrink-0 text-[var(--studio-text-accent)]" />
        <span className="truncate">
          {s.browserEmailMatchBadge}: {matchedSys.browser_name} · {matchedSys.display_name}
        </span>
      </span>
      <StudioButton type="button" size="xs" variant="tonal" onClick={onBind}>
        {s.browserActionBindAccount}
      </StudioButton>
    </div>
  );
}

function SystemProfileSpecSummary({
  snapshot,
  target,
}: {
  snapshot: BrowserEnvironmentSnapshot | null;
  target: BrowserLaunchTarget;
}) {
  const { s } = useTranslation();
  const privacy = usePrivacyStore((st) => st.isPrivacyMode);
  const dir = (target.profile_directory ?? '').trim();
  const matched = dir ? snapshot?.system_profiles.find(
    (p) => p.browser_id === target.browser_id && p.profile_directory === dir,
  ) : undefined;
  return (
    <div
      className="flex flex-col overflow-hidden rounded-2xl border"
      style={{
        backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 34%, transparent)',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 48%, transparent)',
      }}
    >
      <div className="flex items-center gap-3 px-3.5 py-2.5">
        <span className="flex w-[86px] shrink-0 items-center gap-1.5 text-[11.5px] font-medium text-[var(--studio-text-muted)]">
          <FolderOpen size={13} />
          <span>{s.browserAccountSpecSystemDir}</span>
        </span>
        <span className="truncate font-mono text-[12px] font-semibold text-[var(--studio-text-primary)]">
          {maskTextEmails(matched?.display_name || dir || s.browserTargetDefaultProfileHint, privacy)}
        </span>
      </div>
      <div
        className="flex items-center gap-3 border-t px-3.5 py-2.5"
        style={{ borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 38%, transparent)' }}
      >
        <span className="flex w-[86px] shrink-0 items-center gap-1.5 text-[11.5px] font-medium text-[var(--studio-text-muted)]">
          <Mail size={13} />
          <span>{s.browserAccountSpecDetectedLogin}</span>
        </span>
        <span className="truncate font-mono text-[12px] font-semibold text-[var(--studio-text-primary)]">
          {displayMaskedEmail(matched?.detected_email, privacy, s.browserAccountSpecNotLogged)}
        </span>
      </div>
      <div
        className="border-t px-3.5 py-2 text-[11px] leading-snug text-[var(--studio-text-muted)]"
        style={{ borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 38%, transparent)' }}
      >
        {s.browserSystemReadOnlyHint}
      </div>
    </div>
  );
}

function FollowGlobalCard({ globalLabel }: { globalLabel: string }) {
  const { s, t } = useTranslation();
  return (
    <div
      className="flex items-center gap-3 rounded-2xl border px-4 py-3.5"
      style={{
        backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 34%, transparent)',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 48%, transparent)',
      }}
    >
      <span
        className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl"
        style={{ backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary) 10%, transparent)' }}
      >
        <Globe size={17} style={{ color: 'var(--md-sys-color-primary)' }} />
      </span>
      <div className="min-w-0">
        <div className="text-[13px] font-semibold text-[var(--studio-text-primary)]">{s.browserFollowGlobal}</div>
        <div className="truncate text-[11.5px] text-[var(--studio-text-secondary)]">
          {t('browserFollowGlobalDesc', { target: globalLabel })}
        </div>
      </div>
    </div>
  );
}

/** 单账号浏览器查看区：顶部一行选择目标 + 新建入口，下方展示统一分组检查器。 */
export function AccountBrowserViewSection({
  snapshot,
  email,
  globalLabel,
  selectedTarget,
  matchedSys,
  onSelect,
  onCreateNew,
  onEditManaged,
}: {
  snapshot: BrowserEnvironmentSnapshot | null;
  email: string;
  globalLabel: string;
  selectedTarget: BrowserLaunchTarget;
  matchedSys: SystemBrowserProfile | null;
  onSelect: (target: BrowserLaunchTarget) => void;
  onCreateNew: () => void;
  onEditManaged: (profile: ManagedBrowserProfileView) => void;
}) {
  const { s, t } = useTranslation();
  const isFollowingGlobal = selectedTarget.mode === 'system_default';
  const effectiveTarget = isFollowingGlobal
    ? (snapshot?.default_target ?? selectedTarget)
    : selectedTarget;
  const managedProfile =
    effectiveTarget.mode === 'managed_profile'
      ? findManagedProfileById(snapshot, effectiveTarget.profile_id)
      : null;

  return (
    <div className="flex flex-col gap-3">
      <div className="flex items-center gap-2">
        <BrowserTargetPicker
          snapshot={snapshot}
          value={selectedTarget}
          onChange={onSelect}
          matchEmail={email}
          includeSystemDefault
          systemDefaultLabel={t('browserAccountSpecFollowGlobalOption', { target: globalLabel })}
          className="min-w-0 flex-1"
        />
        <StudioButton type="button" size="sm" variant="outlined" icon={<Plus size={13} />} onClick={onCreateNew}>
          {s.browserFormNewShort}
        </StudioButton>
      </div>

      {managedProfile ? (
        <ManagedProfileSpecCard profile={managedProfile} onEdit={() => onEditManaged(managedProfile)} />
      ) : effectiveTarget.mode === 'system_profile' || effectiveTarget.mode === 'custom_browser' ? (
        <SystemProfileSpecSummary snapshot={snapshot} target={effectiveTarget} />
      ) : (
        <FollowGlobalCard globalLabel={globalLabel} />
      )}

      <BrowserLoginWarningBanner
        snapshot={snapshot}
        target={effectiveTarget}
        accountEmail={email}
        hasExplicitBinding={!isFollowingGlobal}
      />

      {matchedSys && effectiveTarget.mode !== 'managed_profile' && (
        <EmailMatchBanner
          matchedSys={matchedSys}
          onBind={() =>
            onSelect({
              mode: 'system_profile',
              browser_id: matchedSys.browser_id,
              profile_directory: matchedSys.profile_directory,
            })
          }
        />
      )}
    </div>
  );
}
