import React, { useCallback } from 'react';
import { AlertCircle, CheckCircle2, Play, Square, Wrench } from 'lucide-react';
import { clsx } from 'clsx';
import { useTranslation } from '../../i18n';
import type { HostCDPStatus } from '../../types/ipc';
import { StatusBadge, type StatusBadgeVariant } from '../ui/StatusBadge';
import { StudioButton } from '../ui/StudioButton';
import { StudioTooltip } from '../ui/StudioTooltip';
import type { HostCdpActionKind } from '../../stores/useHostCdpStore';
import {
  CDP_HOST_ICON_SRC,
  type CdpHostKey,
  type CdpHostState,
  supportsArgvDebugEnable,
} from '../../domain/host/cdpLogic';

export type OrderedHostItem = HostCDPStatus & { hostKey: CdpHostKey; resolvedState: CdpHostState };

function useHostBadgeMapper() {
  const { s } = useTranslation();

  return useCallback(
    (state: CdpHostState): { variant: StatusBadgeVariant; label: string; ping?: boolean } => {
      switch (state) {
        case 'injected':
          return { variant: 'active', label: s.composerHudStateInjected, ping: false };
        case 'ready':
          return { variant: 'info', label: s.composerHudStateReady };
        case 'debug_disabled':
          return { variant: 'warning', label: s.composerHudStateDebugDisabled };
        case 'not_installed':
          return { variant: 'neutral', label: s.composerHudStateNotInstalled };
        case 'not_running':
        default:
          return { variant: 'neutral', label: s.composerHudStateNotRunning };
      }
    },
    [
      s.composerHudStateInjected,
      s.composerHudStateReady,
      s.composerHudStateDebugDisabled,
      s.composerHudStateNotInstalled,
      s.composerHudStateNotRunning,
    ],
  );
}

export interface HostCdpEndpointListProps {
  orderedHosts: OrderedHostItem[];
  pendingActionHost: string | null;
  pendingActionKind?: HostCdpActionKind | null;
  restartNoticeHosts: Record<string, boolean>;
  reducedMotion: boolean;
  surfaceClassName?: string;
  /** 可选顶部总控条，将总览与宿主轨整合进单一精密控制台容器 */
  headerBar?: React.ReactNode;
  onEnableDebug: (hostKey: CdpHostKey, hostName: string) => void | Promise<void>;
  onInject: (hostType?: string) => void | Promise<void>;
  onStop: (hostType?: string) => void | Promise<void>;
}

export const HostCdpEndpointList: React.FC<HostCdpEndpointListProps> = ({
  orderedHosts,
  surfaceClassName,
  headerBar,
  ...endpointProps
}) => (
  <div
    className={clsx(
      'overflow-hidden rounded-2xl border border-[var(--md-sys-color-outline-variant)] shadow-2xs',
      surfaceClassName ??
        'bg-[var(--md-sys-color-surface)] dark:bg-[var(--md-sys-color-surface-container)]',
    )}
  >
    {headerBar && (
      <div className="border-b border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_65%,transparent)] bg-[color-mix(in_srgb,var(--md-sys-color-surface-container-low)_90%,transparent)] px-4 py-3 dark:bg-[color-mix(in_srgb,var(--md-sys-color-surface-container-highest)_42%,transparent)]">
        {headerBar}
      </div>
    )}
    <div className="divide-y divide-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_60%,transparent)]">
      {orderedHosts.map((host) => (
        <HostEndpoint key={host.hostKey} host={host} {...endpointProps} />
      ))}
    </div>
  </div>
);

function HostEndpointIdentity({
  iconContainerClass,
  host,
  isInactiveMuted,
  badgeMeta,
  reducedMotion,
  hasPendingRestart,
  showAppHint,
  showHostError,
}: {
  iconContainerClass: string;
  host: OrderedHostItem;
  isInactiveMuted: boolean;
  badgeMeta: ReturnType<ReturnType<typeof useHostBadgeMapper>>;
  reducedMotion: boolean;
  hasPendingRestart: boolean;
  showAppHint: boolean;
  showHostError: boolean;
}) {
  const { s } = useTranslation();
  return (
    <div className="flex min-w-0 flex-1 items-center gap-3">
      <span
        className={clsx(
          'flex h-8 w-8 shrink-0 items-center justify-center rounded-lg border transition-colors duration-200',
          iconContainerClass,
          (host.resolvedState === 'not_installed' || isInactiveMuted) && 'opacity-50 grayscale',
        )}
      >
        <img
          src={CDP_HOST_ICON_SRC[host.hostKey]}
          alt={host.name}
          className="h-4 w-4 object-contain opacity-90 dark:invert"
        />
      </span>
      <div className="min-w-0 flex-1">
        <div className="flex flex-wrap items-center gap-2">
          <span
            className={clsx(
              'truncate text-[13px] font-semibold',
              isInactiveMuted
                ? 'text-[var(--studio-text-secondary)]'
                : 'text-[var(--md-sys-color-on-surface)]',
            )}
          >
            {host.name}
          </span>
          <StatusBadge
            size="sm"
            variant={badgeMeta.variant}
            label={badgeMeta.label}
            ping={Boolean(badgeMeta.ping && !reducedMotion)}
          />
        </div>

        {hasPendingRestart && (
          <div className="mt-1.5 inline-flex items-center gap-1.5 rounded-lg border border-[var(--studio-badge-success-border)] bg-[var(--studio-badge-success-bg)] px-2.5 py-1 text-[11px] font-medium text-[var(--studio-badge-success-fg)]">
            <CheckCircle2 size={12} className="shrink-0 text-[var(--studio-badge-success-dot)]" />
            <span>{s.composerHudRestartRequiredHint}</span>
          </div>
        )}

        {showAppHint && (
          <p className="mt-1 text-[11px] leading-snug text-[var(--studio-text-warning)]">
            {s.composerHudAppDebugHint}
          </p>
        )}

        {showHostError && (
          <div
            title={host.last_error}
            className="mt-1 flex items-center gap-1 text-[11px] text-[var(--studio-text-error)]"
          >
            <AlertCircle size={12} className="shrink-0" />
            <span className="truncate">{host.last_error}</span>
          </div>
        )}
      </div>
    </div>
  );
}

type EndpointProps = Omit<HostCdpEndpointListProps, 'orderedHosts' | 'headerBar' | 'surfaceClassName'> & {
  host: OrderedHostItem;
};

function HostEndpoint({
  host,
  pendingActionHost,
  pendingActionKind = null,
  restartNoticeHosts,
  reducedMotion,
  onEnableDebug,
  onInject,
  onStop,
}: EndpointProps) {
  const getHostBadgeMeta = useHostBadgeMapper();
  const isBusy = pendingActionHost !== null;
  const badgeMeta = getHostBadgeMeta(host.resolvedState);
  const hasPendingRestart =
    supportsArgvDebugEnable(host.hostKey) &&
    !host.debug_enabled &&
    !host.is_injected &&
    Boolean(host.needs_restart || restartNoticeHosts[host.hostKey]);
  const showEnableDebugBtn =
    supportsArgvDebugEnable(host.hostKey) &&
    !hasPendingRestart &&
    (host.resolvedState === 'debug_disabled' ||
      (host.resolvedState === 'not_running' && host.is_installed && !host.argv_configured));
  const isRowBusy = pendingActionHost === host.hostKey || pendingActionHost === 'all';
  const showAppHint = host.hostKey === 'app' && host.resolvedState === 'debug_disabled';
  const showHostError = Boolean(host.last_error) && host.resolvedState !== 'injected';
  const hasAction =
    showEnableDebugBtn || host.resolvedState === 'ready' || host.resolvedState === 'injected';
  const hasSupportingDetails = hasPendingRestart || showAppHint || showHostError;
  const isInactiveMuted =
    (host.resolvedState === 'not_running' || host.resolvedState === 'not_installed') &&
    !hasAction &&
    !hasSupportingDetails;

  const iconContainerClass =
    host.resolvedState === 'injected'
      ? 'border-[var(--studio-badge-active-border)] bg-[var(--studio-badge-active-bg)]'
      : host.resolvedState === 'ready'
        ? 'border-[var(--studio-badge-info-border)] bg-[var(--studio-badge-info-bg)]'
        : host.resolvedState === 'debug_disabled'
          ? 'border-[var(--studio-badge-warning-border)] bg-[var(--studio-badge-warning-bg)]'
          : 'border-[var(--md-sys-color-outline-variant)]/75 bg-[var(--md-sys-color-surface-container-low)] dark:bg-[var(--md-sys-color-surface-container-high)]';

  return (
    <div
      key={host.hostKey}
      data-cdp-host-row={host.hostKey}
      className={clsx(
        'relative flex flex-wrap items-center justify-between gap-3 px-4 transition-colors duration-150 sm:flex-nowrap',
        isInactiveMuted
          ? 'py-2.5 bg-[color-mix(in_srgb,var(--md-sys-color-surface-container-low)_32%,transparent)]'
          : 'py-3 hover:bg-[color-mix(in_srgb,var(--md-sys-color-surface-container-low)_55%,transparent)]',
      )}
    >
      {host.resolvedState === 'injected' && (
        <span
          aria-hidden="true"
          className="absolute inset-y-2.5 left-0 w-[3px] rounded-r-full bg-[var(--studio-badge-active-dot)]"
        />
      )}

      <HostEndpointIdentity
        iconContainerClass={iconContainerClass}
        host={host}
        isInactiveMuted={isInactiveMuted}
        badgeMeta={badgeMeta}
        reducedMotion={reducedMotion}
        hasPendingRestart={hasPendingRestart}
        showAppHint={showAppHint}
        showHostError={showHostError}
      />

      {hasAction && (
        <HostEndpointActions
          host={host}
          showEnableDebugBtn={showEnableDebugBtn}
          isRowBusy={isRowBusy}
          isBusy={isBusy}
          pendingActionKind={pendingActionKind}
          onEnableDebug={onEnableDebug}
          onInject={onInject}
          onStop={onStop}
        />
      )}
    </div>
  );
}

function HostEndpointActions({
  host,
  showEnableDebugBtn,
  isRowBusy,
  isBusy,
  pendingActionKind,
  onEnableDebug,
  onInject,
  onStop,
}: {
  host: OrderedHostItem;
  showEnableDebugBtn: boolean;
  isRowBusy: boolean;
  isBusy: boolean;
  pendingActionKind: HostCdpActionKind | null;
  onEnableDebug: (hostKey: CdpHostKey, hostName: string) => void | Promise<void>;
  onInject: (hostType?: string) => void | Promise<void>;
  onStop: (hostType?: string) => void | Promise<void>;
}) {
  const { s } = useTranslation();
  const isEnableDebugLoading = isRowBusy && (pendingActionKind === null || pendingActionKind === 'enable_debug');
  const isInjectLoading = isRowBusy && (pendingActionKind === null || pendingActionKind === 'inject');
  const isStopLoading = isRowBusy && (pendingActionKind === null || pendingActionKind === 'stop');

  return (
    <div className="flex shrink-0 items-center justify-end gap-2">
      {showEnableDebugBtn && (
        <StudioTooltip text={s.composerHudEnableDebugTooltip} position="above">
          <StudioButton
            variant={host.resolvedState === 'debug_disabled' ? 'tonal' : 'outlined'}
            size="xs"
            icon={<Wrench size={12} />}
            loading={isEnableDebugLoading}
            disabled={isBusy}
            className={isEnableDebugLoading ? 'disabled:opacity-80' : undefined}
            onClick={() => void onEnableDebug(host.hostKey, host.name)}
          >
            {s.composerHudEnableDebugBtn}
          </StudioButton>
        </StudioTooltip>
      )}

      {host.resolvedState === 'ready' && (
        <StudioButton
          variant="primary"
          size="xs"
          icon={<Play size={11} />}
          loading={isInjectLoading}
          disabled={isBusy}
          className={isInjectLoading ? 'disabled:opacity-80' : undefined}
          onClick={() => void onInject(host.hostKey)}
        >
          {isInjectLoading ? s.composerHudInjectingBtn : s.composerHudInjectHostBtn}
        </StudioButton>
      )}

      {host.resolvedState === 'injected' && (
        <StudioButton
          variant="destructive-outline"
          size="xs"
          icon={<Square size={11} />}
          loading={isStopLoading}
          disabled={isBusy}
          className={isStopLoading ? 'disabled:opacity-80' : undefined}
          onClick={() => void onStop(host.hostKey)}
        >
          {isStopLoading ? s.composerHudStoppingBtn : s.composerHudStopHostBtn}
        </StudioButton>
      )}
    </div>
  );
}
