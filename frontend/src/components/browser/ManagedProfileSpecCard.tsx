import React from 'react';
import {
  AlertTriangle,
  ExternalLink,
  Fingerprint,
  FolderOpen,
  Globe,
  Network,
  Pencil,
} from 'lucide-react';
import type { ManagedBrowserProfileView } from '../../types/ipc';
import { StudioApi } from '../../ipc/bindings';
import { useTranslation } from '../../i18n';
import {
  formatCustomProxyLabel,
  formatProfileBytes,
  shortenLocalPath,
} from '../../domain/browser/targetDisplay';
import { StudioButton } from '../ui/StudioButton';
import { StudioTooltip } from '../ui/StudioTooltip';

function InspectorRow({
  icon,
  label,
  primary,
  secondary,
  trailing,
  tone = 'default',
  tooltip,
  isFirst = false,
}: {
  icon: React.ReactNode;
  label: string;
  primary: string;
  secondary?: string;
  trailing?: React.ReactNode;
  tone?: 'default' | 'ok' | 'warn';
  tooltip?: string;
  isFirst?: boolean;
}) {
  const primaryColor =
    tone === 'ok'
      ? 'var(--studio-status-success)'
      : tone === 'warn'
        ? 'var(--studio-status-warning)'
        : 'var(--studio-text-primary)';
  const valueBlock = (
    <div className="flex min-w-0 flex-1 flex-col gap-0.5">
      <span className="truncate font-mono text-[12px] font-semibold leading-snug" style={{ color: primaryColor }}>
        {primary}
      </span>
      {secondary && (
        <span className="truncate text-[11px] leading-snug text-[var(--studio-text-secondary)]">
          {secondary}
        </span>
      )}
    </div>
  );

  return (
    <div
      className={`flex items-center gap-3 px-3.5 py-2.5 ${isFirst ? '' : 'border-t'}`}
      style={
        isFirst
          ? undefined
          : { borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 38%, transparent)' }
      }
    >
      <div className="flex w-[86px] shrink-0 items-center gap-1.5 text-[11.5px] font-medium text-[var(--studio-text-muted)]">
        <span className="shrink-0 opacity-85">{icon}</span>
        <span className="truncate">{label}</span>
      </div>
      {tooltip ? (
        <StudioTooltip text={tooltip} maxWidth={380} className="w-full min-w-0 flex-1">
          {valueBlock}
        </StudioTooltip>
      ) : (
        valueBlock
      )}
      {trailing && <div className="shrink-0">{trailing}</div>}
    </div>
  );
}

function QuietPill({ text, tone = 'neutral' }: { text: string; tone?: 'neutral' | 'accent' | 'warn' }) {
  const style =
    tone === 'warn'
      ? { backgroundColor: 'color-mix(in srgb, var(--studio-status-warning) 14%, transparent)', color: 'var(--studio-status-warning)' }
      : tone === 'accent'
        ? { backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary) 12%, transparent)', color: 'var(--studio-text-accent)' }
        : { backgroundColor: 'color-mix(in srgb, var(--md-sys-color-on-surface) 6%, transparent)', color: 'var(--studio-text-secondary)' };
  return (
    <span className="inline-flex shrink-0 items-center rounded-md px-1.5 py-0.5 text-[10.5px] font-medium leading-none" style={style}>
      {text}
    </span>
  );
}

function resolveManagedSpecFields(
  profile: ManagedBrowserProfileView,
  s: ReturnType<typeof useTranslation>['s'],
) {
  const proxyIssue =
    Boolean(profile.effective_proxy_status) &&
    profile.effective_proxy_status !== 'ok' &&
    profile.effective_proxy_status !== 'system';
  const proxyPrimary =
    profile.effective_proxy ||
    (profile.proxy_mode === 'custom'
      ? formatCustomProxyLabel(profile.custom_proxy) || s.browserProxyModeCustom
      : s.browserProxyModeSystem);
  const proxyTag = proxyIssue
    ? s.browserProxyStatusWarningBadge
    : profile.proxy_mode === 'custom'
      ? s.browserProxyModeCustom
      : profile.proxy_mode === 'account'
        ? s.browserProxyModeAccount
        : profile.proxy_mode === 'global'
          ? s.browserProxyModeGlobal
          : s.browserProxyModeSystem;

  const isFPIsolated = profile.fingerprint_mode !== 'off' && profile.browser_engine !== 'gecko';
  const efp = profile.effective_fingerprint;
  const fpPrimary = isFPIsolated
    ? efp
      ? `FP #${efp.fingerprint_id.slice(0, 6)} · ${efp.webgl_short_name}`
      : profile.fingerprint_summary || s.browserFingerprintModeIsolated
    : s.browserFingerprintModeOff;
  const fpSecondary = isFPIsolated && efp
    ? `${efp.hardware_concurrency}C / ${efp.device_memory}G · ${efp.window_width}×${efp.window_height}`
    : undefined;
  const fpTag = isFPIsolated
    ? efp?.is_customized
      ? s.browserFormFingerprintCustomizedBadge
      : s.browserFormFingerprintAutoBadge
    : undefined;

  const localePrimary = [
    profile.effective_timezone || s.browserTimezoneModeSystem,
    profile.language?.trim() || '',
  ]
    .filter(Boolean)
    .join(' · ');
  const localeTag =
    profile.timezone_mode === 'custom'
      ? s.browserTimezoneModeCustom
      : profile.timezone_mode === 'system'
        ? s.browserTimezoneModeSystem
        : s.browserTimezoneModeAuto;

  return { proxyIssue, proxyPrimary, proxyTag, isFPIsolated, fpPrimary, fpSecondary, fpTag, localePrimary, localeTag };
}

/** macOS 分组检查器风格的托管环境只读总览表：单层柔和底面 + 1px 细分割线，彻底告别漂浮小白框。 */
export const ManagedProfileSpecCard: React.FC<{
  profile: ManagedBrowserProfileView;
  onEdit: () => void;
}> = ({ profile, onEdit }) => {
  const { s } = useTranslation();
  const f = resolveManagedSpecFields(profile, s);

  return (
    <div
      className="flex flex-col overflow-hidden rounded-2xl border"
      style={{
        backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 34%, transparent)',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 48%, transparent)',
      }}
    >
      <div
        className="flex items-center justify-between gap-2 border-b px-3.5 py-2"
        style={{
          backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 28%, transparent)',
          borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 42%, transparent)',
        }}
      >
        <div className="flex min-w-0 items-center gap-2 text-[11.5px]">
          <span
            className="h-2 w-2 shrink-0 rounded-full"
            style={{
              backgroundColor: profile.is_running
                ? 'var(--studio-status-success)'
                : 'color-mix(in srgb, var(--studio-text-muted) 45%, transparent)',
            }}
          />
          <span className="font-medium text-[var(--studio-text-secondary)]">
            {profile.needs_browser ? s.browserRelinkBadge : profile.is_running ? s.browserRunningBadge : s.browserAccountIdleBadge}
          </span>
          {profile.is_external_dir && <QuietPill text={s.browserExternalDirBadge} />}
        </div>
        <StudioButton type="button" size="xs" variant="tonal" icon={<Pencil size={11} />} onClick={onEdit}>
          {s.browserAccountSpecEdit}
        </StudioButton>
      </div>

      <InspectorRow
        isFirst
        icon={f.proxyIssue ? <AlertTriangle size={13} /> : <Network size={13} />}
        label={s.browserAccountSpecProxy}
        primary={f.proxyPrimary}
        secondary={f.proxyIssue ? profile.effective_proxy_note : undefined}
        tone={f.proxyIssue ? 'warn' : profile.effective_proxy ? 'ok' : 'default'}
        tooltip={f.proxyIssue ? profile.effective_proxy_note : profile.effective_proxy || f.proxyPrimary}
        trailing={<QuietPill text={f.proxyTag} tone={f.proxyIssue ? 'warn' : 'neutral'} />}
      />

      <InspectorRow
        icon={<Fingerprint size={13} />}
        label={s.browserAccountSpecFingerprint}
        primary={f.fpPrimary}
        secondary={f.fpSecondary}
        tone={f.isFPIsolated ? 'default' : 'default'}
        tooltip={profile.effective_fingerprint?.webgl_renderer || profile.fingerprint_summary || f.fpPrimary}
        trailing={f.fpTag ? <QuietPill text={f.fpTag} tone={profile.effective_fingerprint?.is_customized ? 'accent' : 'neutral'} /> : undefined}
      />

      <InspectorRow
        icon={<Globe size={13} />}
        label={s.browserAccountSpecLocale}
        primary={f.localePrimary}
        trailing={<QuietPill text={f.localeTag} />}
      />

      <InspectorRow
        icon={<FolderOpen size={13} />}
        label={s.browserAccountSpecDirectory}
        primary={shortenLocalPath(profile.directory_path)}
        secondary={formatProfileBytes(profile.disk_bytes)}
        tooltip={profile.directory_path}
        trailing={
          profile.directory_path ? (
            <button
              type="button"
              onClick={() => void StudioApi.revealInFileManager(profile.directory_path)}
              className="inline-flex cursor-pointer items-center gap-1 rounded-md px-2 py-1 text-[11px] font-medium text-[var(--studio-text-accent)] transition-colors hover:bg-black/5 dark:hover:bg-white/8"
            >
              <span>{s.browserFormRevealFolder}</span>
              <ExternalLink size={10.5} />
            </button>
          ) : undefined
        }
      />
    </div>
  );
};
