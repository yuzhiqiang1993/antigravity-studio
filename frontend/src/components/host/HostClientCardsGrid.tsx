import React from 'react';
import { AlertCircle, CheckCircle2, ChevronRight, FolderCog, Terminal } from 'lucide-react';
import { clsx } from 'clsx';
import type { AppConfig } from '../../types';
import { useTranslation } from '../../i18n';
import { StatusBadge } from '../ui/StatusBadge';
import { StudioTooltip } from '../ui/StudioTooltip';
import type { HostCdpActionKind } from '../../stores/useHostCdpStore';
import {
  CDP_HOST_ICON_SRC,
  type CdpHostKey,
  type OrderedHostItem,
  supportsArgvDebugEnable,
} from '../../domain/host/cdpLogic';
import { HostEndpointActions, useHostBadgeMapper } from './HostCdpEndpointList';

export type HostPathKey = 'ide' | 'app' | 'extension' | 'cli';

interface HostClientCardsGridProps {
  orderedHosts: OrderedHostItem[];
  pendingActionHost: string | null;
  pendingActionKind?: HostCdpActionKind | null;
  restartNoticeHosts: Record<string, boolean>;
  reducedMotion: boolean;
  appConfig?: AppConfig | null;
  onEnableDebug: (hostKey: CdpHostKey, hostName: string) => void | Promise<void>;
  onInject: (hostType?: string) => void | Promise<void>;
  onStop: (hostType?: string) => void | Promise<void>;
  onConfigureHostPath?: (key: HostPathKey, dialogTitle: string) => void;
}

function resolvePathMeta(config: AppConfig | null | undefined, key: HostPathKey) {
  const paths = (config?.custom_host_paths ?? {}) as Record<string, string | undefined>;
  const args = (config?.custom_host_launch_args ?? {}) as Record<string, string | undefined>;
  const customPath = (paths[key] || '').trim();
  const customArgs =
    key === 'cli'
      ? ''
      : (args[key] || (key === 'extension' ? args.vscode : '') || '').trim();
  return { customPath, customArgs, hasCustom: customPath !== '' || customArgs !== '' };
}

function resolveDialogTitle(key: HostPathKey, s: ReturnType<typeof useTranslation>['s']): string {
  if (key === 'extension') return s.settingsHostPathDialogTitleExtension;
  if (key === 'ide') return s.settingsHostPathDialogTitleIde;
  if (key === 'app') return s.settingsHostPathDialogTitleApp;
  return s.settingsHostPathDialogTitleCli;
}

function resolveCardChrome(state: OrderedHostItem['resolvedState']): { card: string; icon: string } {
  if (state === 'injected') {
    return {
      card: 'border-[var(--studio-badge-active-border)] bg-[color-mix(in_srgb,var(--studio-badge-active-bg)_42%,var(--md-sys-color-surface))] shadow-2xs',
      icon: 'border-[var(--studio-badge-active-border)] bg-[var(--studio-badge-active-bg)]',
    };
  }
  if (state === 'ready') {
    return {
      card: 'border-[var(--studio-badge-info-border)] bg-[var(--md-sys-color-surface)] shadow-2xs',
      icon: 'border-[var(--studio-badge-info-border)] bg-[var(--studio-badge-info-bg)]',
    };
  }
  if (state === 'debug_disabled') {
    return {
      card: 'border-[var(--studio-badge-warning-border)] bg-[var(--md-sys-color-surface)] shadow-2xs',
      icon: 'border-[var(--studio-badge-warning-border)] bg-[var(--studio-badge-warning-bg)]',
    };
  }
  return {
    card: 'border-[var(--md-sys-color-outline-variant)]/85 bg-[var(--md-sys-color-surface)] shadow-2xs hover:border-[var(--md-sys-color-outline)]',
    icon: 'border-[var(--md-sys-color-outline-variant)]/75 bg-[var(--md-sys-color-surface-container-low)] dark:bg-[var(--md-sys-color-surface-container-high)]',
  };
}

function ClientPathTriggerButton({
  hostKey,
  hasCustom,
  tooltipText,
  onClick,
}: {
  hostKey: HostPathKey;
  hasCustom: boolean;
  tooltipText: string;
  onClick: () => void;
}) {
  const { s } = useTranslation();
  const statusText = hasCustom ? s.settingsHostPathStatusCustom : s.settingsHostPathStatusAuto;
  return (
    <StudioTooltip text={tooltipText} position="above" delay={240}>
      <button
        type="button"
        onClick={onClick}
        className={clsx(
          'inline-flex h-[26px] min-w-0 cursor-pointer items-center gap-1 rounded-lg border px-2 text-[11px] font-medium transition-colors duration-150',
          hasCustom
            ? 'border-[var(--md-sys-color-primary)]/40 bg-[var(--md-sys-color-primary-container)]/55 text-[var(--md-sys-color-on-primary-container)] hover:bg-[var(--md-sys-color-primary-container)]/85'
            : 'border-[var(--md-sys-color-outline-variant)]/80 bg-[var(--md-sys-color-surface-container-low)]/75 text-[var(--studio-text-secondary)] hover:border-[var(--md-sys-color-outline)] hover:text-[var(--studio-text-primary)]',
        )}
        aria-label={`${hostKey} ${s.composerHudClientPathBtn}`}
      >
        <FolderCog size={11.5} className="shrink-0 opacity-80" />
        <span className="truncate">{s.composerHudClientPathBtn}</span>
        <span className="opacity-55">·</span>
        <span className="shrink-0">{statusText}</span>
        <ChevronRight size={11} className="shrink-0 opacity-60" />
      </button>
    </StudioTooltip>
  );
}

function ClientCardStatusNote({
  hasPendingRestart,
  showAppHint,
  showHostError,
  lastError,
  pathSummary,
  pathTooltip,
}: {
  hasPendingRestart: boolean;
  showAppHint: boolean;
  showHostError: boolean;
  lastError?: string;
  pathSummary: string;
  pathTooltip: string;
}) {
  const { s } = useTranslation();
  if (hasPendingRestart) {
    return (
      <div className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--studio-badge-success-border)] bg-[var(--studio-badge-success-bg)] px-2 py-1 text-[11px] font-medium text-[var(--studio-badge-success-fg)]">
        <CheckCircle2 size={12} className="shrink-0 text-[var(--studio-badge-success-dot)]" />
        <span className="truncate">{s.composerHudRestartRequiredHint}</span>
      </div>
    );
  }
  if (showAppHint) {
    return <p className="text-[11px] leading-snug text-[var(--studio-text-warning)]">{s.composerHudAppDebugHint}</p>;
  }
  if (showHostError) {
    return (
      <div title={lastError} className="flex items-center gap-1 text-[11px] text-[var(--studio-text-error)]">
        <AlertCircle size={12} className="shrink-0" />
        <span className="truncate">{lastError}</span>
      </div>
    );
  }
  return (
    <p className="truncate text-[11.5px] text-[var(--studio-text-muted)]" title={pathTooltip}>
      {pathSummary}
    </p>
  );
}

function resolveClientCardMeta(
  host: OrderedHostItem,
  restartNoticeHosts: Record<string, boolean>,
  appConfig: AppConfig | null | undefined,
  s: ReturnType<typeof useTranslation>['s'],
) {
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
  const showAppHint = host.hostKey === 'app' && host.resolvedState === 'debug_disabled';
  const showHostError = Boolean(host.last_error) && host.resolvedState !== 'injected';
  const hasAction = showEnableDebugBtn || host.resolvedState === 'ready' || host.resolvedState === 'injected';
  const isMuted = host.resolvedState === 'not_installed' || host.resolvedState === 'not_running';
  const pathMeta = resolvePathMeta(appConfig, host.hostKey);
  const dialogTitle = resolveDialogTitle(host.hostKey, s);
  const argsHint = pathMeta.customArgs ? `${s.settingsHostLaunchArgsTooltipPrefix}: ${pathMeta.customArgs}` : '';
  const pathSummary = pathMeta.customPath || argsHint || s.settingsHostPathPlaceholder;
  const pathTooltip = [pathMeta.customPath, argsHint].filter(Boolean).join(' · ') || s.settingsHostPathPlaceholder;
  return {
    hasPendingRestart,
    showEnableDebugBtn,
    showAppHint,
    showHostError,
    hasAction,
    isMuted,
    pathMeta,
    dialogTitle,
    pathSummary,
    pathTooltip,
  };
}

function CdpClientCard({
  host,
  pendingActionHost,
  pendingActionKind = null,
  restartNoticeHosts,
  reducedMotion,
  appConfig,
  onEnableDebug,
  onInject,
  onStop,
  onConfigureHostPath,
}: Omit<HostClientCardsGridProps, 'orderedHosts'> & { host: OrderedHostItem }) {
  const { s } = useTranslation();
  const badgeMeta = useHostBadgeMapper()(host.resolvedState);
  const chrome = resolveCardChrome(host.resolvedState);
  const isBusy = pendingActionHost !== null;
  const isRowBusy = pendingActionHost === host.hostKey || pendingActionHost === 'all';
  const meta = resolveClientCardMeta(host, restartNoticeHosts, appConfig, s);

  return (
    <article
      data-cdp-host-row={host.hostKey}
      className={clsx(
        'flex flex-col justify-between gap-2.5 rounded-2xl border p-3.5 transition-[border-color,box-shadow,background-color] duration-150',
        chrome.card,
      )}
    >
      <div className="space-y-2">
        <div className="flex items-center justify-between gap-2">
          <div className="flex min-w-0 items-center gap-2.5">
            <span
              className={clsx(
                'flex h-8 w-8 shrink-0 items-center justify-center rounded-xl border transition-colors',
                chrome.icon,
                meta.isMuted && !meta.hasAction && 'opacity-55 grayscale',
              )}
            >
              <img src={CDP_HOST_ICON_SRC[host.hostKey]} alt={host.name} className="h-4 w-4 object-contain opacity-90 dark:invert" />
            </span>
            <h3 className="truncate text-[13px] font-semibold text-[var(--studio-text-primary)]">{host.name}</h3>
          </div>
          <StatusBadge size="sm" variant={badgeMeta.variant} label={badgeMeta.label} ping={Boolean(badgeMeta.ping && !reducedMotion)} />
        </div>
        <ClientCardStatusNote
          hasPendingRestart={meta.hasPendingRestart}
          showAppHint={meta.showAppHint}
          showHostError={meta.showHostError}
          lastError={host.last_error}
          pathSummary={meta.pathSummary}
          pathTooltip={meta.pathTooltip}
        />
      </div>

      {(onConfigureHostPath || meta.hasAction) && (
        <div className="flex items-center justify-between gap-2 border-t border-[var(--md-sys-color-outline-variant)]/45 pt-2.5">
          {onConfigureHostPath ? (
            <ClientPathTriggerButton
              hostKey={host.hostKey}
              hasCustom={meta.pathMeta.hasCustom}
              tooltipText={meta.pathTooltip}
              onClick={() => onConfigureHostPath(host.hostKey, meta.dialogTitle)}
            />
          ) : (
            <span />
          )}
          {meta.hasAction && (
            <HostEndpointActions
              host={host}
              showEnableDebugBtn={meta.showEnableDebugBtn}
              isRowBusy={isRowBusy}
              isBusy={isBusy}
              pendingActionKind={pendingActionKind}
              onEnableDebug={onEnableDebug}
              onInject={onInject}
              onStop={onStop}
            />
          )}
        </div>
      )}
    </article>
  );
}

function CliClientUtilityRow({
  appConfig,
  onConfigureHostPath,
}: {
  appConfig?: AppConfig | null;
  onConfigureHostPath: (key: HostPathKey, dialogTitle: string) => void;
}) {
  const { s } = useTranslation();
  const pathMeta = resolvePathMeta(appConfig, 'cli');
  const dialogTitle = resolveDialogTitle('cli', s);
  const pathSummary = pathMeta.customPath || s.settingsHostPathPlaceholder;

  return (
    <article
      data-cdp-host-row="cli"
      className={clsx(
        'flex flex-wrap items-center justify-between gap-3 rounded-xl border px-3.5 py-2.5 transition-[border-color,background-color] duration-150',
        pathMeta.hasCustom
          ? 'border-[var(--md-sys-color-primary)]/40 bg-[color-mix(in_srgb,var(--md-sys-color-primary)_4%,var(--md-sys-color-surface))]'
          : 'border-[var(--md-sys-color-outline-variant)]/75 bg-[var(--md-sys-color-surface-container-low)]/55 hover:border-[var(--md-sys-color-outline)]',
      )}
    >
      <div className="flex min-w-0 flex-1 items-center gap-2.5">
        <span className="flex h-7 w-7 shrink-0 items-center justify-center rounded-lg border border-[var(--md-sys-color-outline-variant)]/75 bg-[var(--md-sys-color-surface)]">
          <Terminal size={13.5} className="text-[var(--studio-text-secondary)]" />
        </span>
        <div className="flex min-w-0 flex-1 flex-wrap items-center gap-x-2 gap-y-0.5">
          <h3 className="shrink-0 text-[12.5px] font-semibold text-[var(--studio-text-primary)]">
            {dialogTitle}
          </h3>
          <span className="shrink-0 rounded-full border border-[var(--md-sys-color-outline-variant)]/70 bg-[var(--md-sys-color-surface)] px-2 py-0.5 text-[10px] font-medium leading-none text-[var(--studio-text-muted)]">
            {s.composerHudClientCliOnly}
          </span>
          <span
            aria-hidden="true"
            className="hidden h-3 w-px bg-[var(--md-sys-color-outline-variant)]/70 @xl:inline-block"
          />
          <p className="min-w-0 flex-1 truncate text-[11.5px] text-[var(--studio-text-muted)]" title={pathSummary}>
            {pathSummary}
          </p>
        </div>
      </div>

      <div className="shrink-0">
        <ClientPathTriggerButton
          hostKey="cli"
          hasCustom={pathMeta.hasCustom}
          tooltipText={pathSummary}
          onClick={() => onConfigureHostPath('cli', dialogTitle)}
        />
      </div>
    </article>
  );
}

/**
 * 统一客户端状态与启动路径网格：3 个支持 HUD 注入的 GUI 客户端固定三列均分，CLI 降级为下方全宽辅助条，消除 3+1 落单。
 */
export const HostClientCardsGrid: React.FC<HostClientCardsGridProps> = ({
  orderedHosts,
  appConfig,
  onConfigureHostPath,
  ...rest
}) => (
  <div className="flex flex-col gap-2.5">
    <div className="grid grid-cols-1 gap-3 @lg:grid-cols-2 @2xl:grid-cols-3">
      {orderedHosts.map((host) => (
        <CdpClientCard
          key={host.hostKey}
          host={host}
          appConfig={appConfig}
          onConfigureHostPath={onConfigureHostPath}
          {...rest}
        />
      ))}
    </div>
    {onConfigureHostPath && (
      <CliClientUtilityRow appConfig={appConfig} onConfigureHostPath={onConfigureHostPath} />
    )}
  </div>
);
