import React from 'react';
import {
  Download,
  FolderSearch,
  RotateCw,
  Power,
  Play,
  Link,
  Loader2,
} from 'lucide-react';
import { useTranslation } from '../../../i18n';
import { useOverviewStore } from '../../../stores/useOverviewStore';
import type { HostDetailedStatus } from '../../../types';
import { HOST_ICON_SRC, type HostKey } from '../../../domain/topology/types';
import { getHostMeta } from '../../../domain/topology/hostMeta';
import type { HostTraffic } from '../../../domain/topology/hostTraffic';
import type { TopologyMotionScheduler } from './TopologyCardMotion';
import { HostChannelBayItem } from './HostChannelBayItem';
import { HostUpdateBadge } from './HostUpdateBadge';
import { IdleHostDrawer } from './IdleHostDrawer';

export interface HostChannelControls {
  operatingHost?: string | null;
  refreshingHost?: string | null;
  selectedHost?: HostKey | null;
  onSelectHost?: (key: HostKey) => void;
  onToggleProxy: (hostKey: HostKey, currentActive: boolean) => void;
  onControlHost: (hostKey: HostKey, action: string) => void;
  onRefreshHost: (hostKey: HostKey) => void;
  onConfigurePath?: (hostKey: HostKey) => void;
  onClearLocalApiKey?: (hostKey: HostKey) => void;
}

export interface HostChannelColumnProps extends HostChannelControls {
  traffic: HostTraffic;
  actualPort: number;
  isDark: boolean;
  onAnchorPositioned: (hostKey: HostKey, element: HTMLElement) => void;
  anchorOffsets?: Map<string, number>;
  sessionColors?: Map<string, string>;
  sessionAlphas?: Map<string, number>;
  onRequestHover?: (requestId: string | null) => void;
  onMotion?: TopologyMotionScheduler;
  className?: string;
}

function HostDetectionButton({ isDetecting, title, onRefresh }: {
  isDetecting: boolean;
  title: string;
  onRefresh: () => void;
}) {
  const { s } = useTranslation();
  return (
    <button
      type="button"
      disabled={isDetecting}
      onClick={(e) => {
        e.stopPropagation();
        onRefresh();
      }}
      className="inline-flex items-center gap-1 px-1.5 py-0.5 rounded text-[10px] text-[var(--studio-text-tertiary)] hover:text-[var(--studio-text-accent)] hover:bg-[var(--md-sys-color-surface-variant)] transition-colors cursor-pointer disabled:opacity-60 disabled:cursor-not-allowed"
      title={title}
    >
      <RotateCw
        size={10}
        className={isDetecting ? 'animate-spin text-[var(--studio-text-accent)]' : ''}
      />
      <span>{isDetecting ? s.hostStatusChecking : s.hostCheckAction}</span>
    </button>
  );
}

function HostDiscoveryPanel({ isDetecting, refreshButton, children }: {
  isDetecting: boolean;
  refreshButton: React.ReactNode;
  children: React.ReactNode;
}) {
  const { s } = useTranslation();
  return (
    <div
      className="rounded-xl border border-dashed border-[var(--md-sys-color-outline-variant)] bg-[color-mix(in_srgb,var(--md-sys-color-surface-container-low)_84%,transparent)] dark:bg-[color-mix(in_srgb,var(--md-sys-color-surface-container)_78%,transparent)] p-2.5 select-none shadow-2xs relative overflow-hidden"
    >
      <div className="flex items-center justify-between pb-2 mb-2 border-b border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_60%,transparent)]">
        <div className="flex items-center gap-1.5">
          <Link size={13} className="text-[var(--studio-text-accent)]" />
          <span className="text-xs font-semibold text-[var(--studio-text-primary)]">
            {s.hostDiscoveryTitle}
          </span>
          {isDetecting && (
            <span className="inline-flex items-center gap-1 px-1.5 py-0.2 rounded-full text-[9px] font-semibold studio-badge-info border">
              <Loader2 size={8} className="animate-spin text-[var(--studio-badge-info-fg)]" />
              <span>{s.hostCheckingBadge}</span>
            </span>
          )}
        </div>
        {refreshButton}
      </div>

      {isDetecting && (
        <div className="relative -mt-2 mb-2 h-0.5 w-full overflow-hidden bg-[color-mix(in_srgb,var(--md-sys-color-primary-container)_55%,transparent)] rounded-full">
          <div className="h-full w-2/5 rounded-full bg-[var(--md-sys-color-primary)] studio-progress-indeterminate" />
        </div>
      )}

      <div className="flex flex-col gap-1.5">
        {children}
      </div>
    </div>
  );
}

export const HostChannelColumn: React.FC<HostChannelColumnProps> = ({
  traffic,
  actualPort,
  isDark,
  operatingHost,
  refreshingHost,
  selectedHost,
  onSelectHost,
  onToggleProxy,
  onControlHost,
  onRefreshHost,
  onConfigurePath,
  onClearLocalApiKey,
  onAnchorPositioned,
  anchorOffsets,
  sessionColors,
  sessionAlphas,
  onRequestHover,
  onMotion,
  className,
}) => {
  const { s, t } = useTranslation();
  const hostsLoaded = useOverviewStore((state) => state.hostsLoaded);
  const hostsError = useOverviewStore((state) => state.hostsError);
  const missingHostStatus = hostsError || hostsLoaded ? s.commonUnknown : s.hostStatusChecking;
  const isBusy = !!operatingHost;
  const isDetecting = !hostsLoaded || Boolean(refreshingHost);

  const { hostMap, activeHostKeys: connectedKeys, idleKeys, activeRequestsByHost } = traffic;

  const refreshButton = (
    <HostDetectionButton
      isDetecting={isDetecting}
      title={connectedKeys.length ? s.hostCheckVersionsHint : s.hostDiscoveryHint}
      onRefresh={() => onRefreshHost(connectedKeys.length ? idleKeys[0] : 'cli')}
    />
  );

  const renderIdleRow = (key: HostKey, compact = false) => (
    <HostIdleRow
      key={key}
      compact={compact}
      hostKey={key}
      host={hostMap[key]}
      missingHostStatus={missingHostStatus}
      isDark={isDark}
      operatingHost={operatingHost}
      isBusy={isBusy}
      onToggleProxy={onToggleProxy}
      onControlHost={onControlHost}
      onConfigurePath={onConfigurePath}
    />
  );

  return (
    <div className={className ?? 'w-[336px] xl:w-[356px] 2xl:w-[380px] shrink-0 transition-all duration-200'}>
      {hostsError && (
        <div role="status" className="mb-2 text-xs text-[var(--md-sys-color-error)] break-words">
          {t('hostStatusCheckFailed', { error: hostsError })}
        </div>
      )}
      {/* 活跃接入通道机架列表 */}
      <div>
        {connectedKeys.length === 0 ? (
          <HostDiscoveryPanel isDetecting={isDetecting} refreshButton={refreshButton}>
            {idleKeys.map((key) => renderIdleRow(key))}
          </HostDiscoveryPanel>
        ) : (
          <div className="grid grid-cols-1 gap-2 w-full">
            {connectedKeys.map((key) => (
              <HostChannelBayItem
                key={key}
                hostKey={key}
                host={hostMap[key]}
                missingHostStatus={missingHostStatus}
                actualPort={actualPort}
                isDark={isDark}
                isSelected={selectedHost === key}
                isLoading={operatingHost === key}
                actionsDisabled={isBusy}
                isRefreshing={refreshingHost === key}
                onSelect={() => onSelectHost?.(key)}
                onToggleProxy={onToggleProxy}
                onControlHost={onControlHost}
                onRefreshHost={onRefreshHost}
                onConfigurePath={onConfigurePath}
                onClearLocalApiKey={onClearLocalApiKey}
                onAnchorPositioned={onAnchorPositioned}
                activeRequests={activeRequestsByHost[key]}
                anchorOffsets={anchorOffsets}
                sessionColors={sessionColors}
                sessionAlphas={sessionAlphas}
                onRequestHover={onRequestHover}
              />
            ))}
          </div>
        )}
      </div>

      {/* 已接入时：底部轻量把手与就地抽屉 (就地折叠展开，杜绝 absolute 浮窗截断) */}
      <IdleHostDrawer
        idleKeys={connectedKeys.length ? idleKeys : []}
        hostMap={hostMap}
        refreshButton={refreshButton}
        onMotion={onMotion}
      >
        {connectedKeys.length > 0 && idleKeys.map((key) => renderIdleRow(key, true))}
      </IdleHostDrawer>
    </div>
  );
};

interface HostIdleRowProps {
  hostKey: HostKey;
  host?: HostDetailedStatus;
  missingHostStatus: string;
  isDark: boolean;
  operatingHost?: string | null;
  isBusy: boolean;
  compact?: boolean;
  onToggleProxy: HostChannelColumnProps['onToggleProxy'];
  onControlHost: HostChannelColumnProps['onControlHost'];
  onConfigurePath?: HostChannelColumnProps['onConfigurePath'];
}

function IdleHostIdentity({ hostKey, host, isDark, compact, meta, statusNode }:
  Pick<HostIdleRowProps, 'hostKey' | 'host' | 'isDark' | 'compact'> & {
    meta: ReturnType<typeof getHostMeta>;
    statusNode: React.ReactNode;
  }
) {
  const version = host?.version;
  const hasUpdate = Boolean(host?.has_update);
  const latestVersion = host?.latest_version;
  const updateUrl = host?.version_update_url || meta.officialUrl;
  const isRunning = Boolean(host?.is_running);
  return (
    <div className="flex items-start gap-2 min-w-0">
      <span
        className={`${compact ? 'w-5 h-5 mt-0.5' : 'w-6 h-6 mt-0.5'} rounded-md border flex items-center justify-center shrink-0 transition-colors ${
          !host?.is_installed && host
            ? 'opacity-70 border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface-variant)]/60'
            : isRunning
              ? 'border-[var(--studio-badge-active-border)] bg-[var(--studio-badge-active-bg)]'
              : 'border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface-variant)]/75'
        }`}
      >
        <img
          src={HOST_ICON_SRC[hostKey]}
          alt=""
          className={compact ? 'w-3 h-3' : 'w-3.5 h-3.5'}
          style={{ filter: isDark && hostKey !== 'extension' ? 'brightness(0) invert(1)' : undefined }}
        />
      </span>
      <div className="min-w-0 flex-1">
        <div className="flex items-center gap-1.5 min-w-0">
          <div className="flex items-center gap-1.5 min-w-0 flex-1">
            <span
              className={`font-semibold text-[var(--studio-text-primary)] leading-tight min-w-0 truncate ${
                compact ? 'text-[11px]' : 'text-[11.5px]'
              }`}
              title={meta.title}
            >
              {meta.title}
            </span>
            {version && (
              <span className="font-mono text-[9.5px] text-[var(--studio-text-tertiary)] shrink-0 whitespace-nowrap font-normal">
                {version.startsWith('v') ? version : `v${version}`}
              </span>
            )}
          </div>
          {hasUpdate && latestVersion && (
            <HostUpdateBadge hostKey={hostKey} latestVersion={latestVersion} updateUrl={updateUrl} />
          )}
        </div>
        <div className="mt-0.5 min-w-0">{statusNode}</div>
      </div>
    </div>
  );
}

function IdleHostStatusLine({
  host,
  missingHostStatus,
  isChecking,
  isInstalled,
  isRunning,
  isPassthrough,
}: {
  host?: HostDetailedStatus;
  missingHostStatus: string;
  isChecking: boolean;
  isInstalled: boolean;
  isRunning: boolean;
  isPassthrough: boolean;
}) {
  const { s } = useTranslation();
  return (
    <div className="text-[10px] text-[var(--studio-text-muted)] flex items-center gap-1.5 min-w-0 flex-1 overflow-hidden">
      {isChecking ? (
        <span className="inline-flex items-center gap-1 text-[var(--studio-text-info)] font-medium whitespace-nowrap">
          <Loader2 size={9} className="animate-spin shrink-0 text-[var(--studio-text-info)]" />
          <span>{s.hostStatusChecking}</span>
        </span>
      ) : (
        <span
          className="inline-flex items-center gap-1.5 min-w-0"
          title={isPassthrough ? s.hostPassthroughTooltip : undefined}
        >
          {host && (
            <span
              className={`w-1.5 h-1.5 rounded-full shrink-0 ${
                !isInstalled
                  ? 'border border-[var(--md-sys-color-outline)]'
                  : isPassthrough
                    ? 'bg-[var(--studio-badge-warning-dot,var(--studio-status-warning,#D97706))]'
                    : isRunning
                      ? 'bg-[var(--studio-badge-active-dot)]'
                      : 'bg-[var(--studio-badge-neutral-dot)]'
              }`}
            />
          )}
          <span className={`truncate ${isPassthrough ? 'text-[var(--studio-badge-warning-fg)] font-medium' : isRunning ? 'text-[var(--studio-text-secondary)] font-medium' : ''}`}>
            {!host
              ? missingHostStatus
              : !isInstalled
                ? s.hostStatusNotInstalled
                : isPassthrough
                  ? s.hostPassthroughRunningStatus
                  : isRunning
                    ? `${s.hostStatusRunning} · ${s.hostDirectLabel}`
                    : s.hostIdleReady}
          </span>
        </span>
      )}
    </div>
  );
}

const HostIdleRow: React.FC<HostIdleRowProps> = ({
  hostKey,
  host,
  missingHostStatus,
  isDark,
  operatingHost,
  isBusy,
  compact = false,
  onToggleProxy,
  onControlHost,
  onConfigurePath,
}) => {
  const { s } = useTranslation();
  const meta = getHostMeta(hostKey, s);
  const isInstalled = host?.is_installed ?? false;
  const isRunning = host?.is_running ?? false;
  const isPassthrough = isInstalled && isRunning && Boolean(host?.passthrough_active) && host?.integration_state !== 'MANAGED';
  const isChecking = !host && missingHostStatus === s.hostStatusChecking;

  return (
    <div
      className={`flex w-full min-w-0 flex-col gap-1.5 rounded-lg border transition-colors ${
        compact
          ? 'px-2 py-1.5 border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_60%,transparent)] bg-[color-mix(in_srgb,var(--md-sys-color-surface-container-low)_84%,transparent)] dark:bg-[color-mix(in_srgb,var(--md-sys-color-surface-container-high)_72%,transparent)] hover:bg-[var(--md-sys-color-surface-container-low)] dark:hover:bg-[var(--md-sys-color-surface-container-high)]'
          : 'px-2.5 py-2 border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_72%,transparent)] bg-[color-mix(in_srgb,var(--md-sys-color-surface-container-low)_90%,transparent)] dark:bg-[color-mix(in_srgb,var(--md-sys-color-surface-container-high)_66%,transparent)] hover:border-[var(--md-sys-color-outline)]'
      }`}
    >
      <IdleHostIdentity
        hostKey={hostKey}
        host={host}
        isDark={isDark}
        compact={compact}
        meta={meta}
        statusNode={
          <IdleHostStatusLine
            host={host}
            missingHostStatus={missingHostStatus}
            isChecking={isChecking}
            isInstalled={isInstalled}
            isRunning={isRunning}
            isPassthrough={isPassthrough}
          />
        }
      />

      {/* 下行：整行带文字操作栏（次级操作靠左，主 CTA 靠最右对齐） */}
      <div className="flex items-center justify-between gap-1.5 min-w-0">
        <div className="flex items-center gap-1 min-w-0">
          <HostCompactControls
            hostKey={hostKey}
            compact={compact}
            isInstalled={isInstalled}
            isRunning={isRunning}
            isPassthrough={isPassthrough}
            isBusy={isBusy}
            onControlHost={onControlHost}
            onConfigurePath={onConfigurePath}
          />
        </div>

        <div className="shrink-0 flex items-center">
          {isInstalled ? (
            <button
              type="button"
              disabled={isBusy}
              onClick={() => onToggleProxy(hostKey, false)}
              className={`inline-flex items-center justify-center gap-1 whitespace-nowrap rounded-md font-semibold transition-colors shadow-xs ${
                compact ? 'h-5 min-w-[46px] px-2 text-[9.5px]' : 'h-6 min-w-[52px] px-2 text-[10px]'
              } ${
                operatingHost === hostKey
                  ? 'bg-[var(--md-sys-color-primary)]/80 text-[var(--md-sys-color-on-primary)] cursor-wait'
                  : 'bg-[var(--md-sys-color-primary)] text-[var(--md-sys-color-on-primary)] hover:brightness-110 active:scale-95 cursor-pointer disabled:opacity-50 disabled:cursor-not-allowed'
              }`}
              title={s.hostConnectTitle}
            >
              {operatingHost === hostKey ? (
                <RotateCw size={compact ? 9 : 10} className="animate-spin shrink-0" />
              ) : (
                <Link size={compact ? 9 : 10} className="shrink-0" />
              )}
              <span>{s.hostConnectBtn}</span>
            </button>
          ) : host && !isChecking ? (
            <a
              href={hostKey === 'cli' ? meta.officialUrl : meta.downloadUrl}
              title={hostKey === 'cli' ? s.hostCliInstallManualHint : undefined}
              target="_blank"
              rel="noreferrer"
              className={`inline-flex items-center justify-center gap-1 whitespace-nowrap rounded-md font-medium bg-[var(--md-sys-color-surface-variant)] text-[var(--studio-text-primary)] hover:bg-[var(--md-sys-color-surface-container-highest)] transition-all cursor-pointer ${
                compact ? 'h-5 px-2 text-[9.5px]' : 'h-6 px-2 text-[10px]'
              }`}
            >
              <Download size={compact ? 9 : 10} className="shrink-0" />
              <span>{hostKey === 'cli' ? s.hostCliInstallManual : s.hostDownloadLink}</span>
            </a>
          ) : isChecking ? (
            <div
              className={`${
                compact ? 'h-5 w-10' : 'h-6 w-11'
              } rounded-md studio-skeleton-shimmer border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_45%,transparent)] flex items-center justify-center`}
            >
              <span className="w-5 h-1.5 rounded-full bg-[var(--md-sys-color-outline-variant)]" />
            </div>
          ) : null}
        </div>
      </div>
    </div>
  );
};

interface HostCompactControlsProps {
  hostKey: HostKey;
  compact?: boolean;
  isInstalled: boolean;
  isRunning: boolean;
  isPassthrough?: boolean;
  isBusy: boolean;
  onControlHost: HostChannelColumnProps['onControlHost'];
  onConfigurePath?: HostChannelColumnProps['onConfigurePath'];
}

const HostCompactControls: React.FC<HostCompactControlsProps> = ({
  hostKey,
  compact = false,
  isInstalled,
  isRunning,
  isPassthrough = false,
  isBusy,
  onControlHost,
  onConfigurePath,
}) => {
  const { s } = useTranslation();
  const sizeClass = compact ? 'h-5 px-1.5 text-[9.5px]' : 'h-6 px-1.5 text-[10px]';
  const iconSize = compact ? 9 : 10;
  const baseClass = `inline-flex items-center justify-center gap-1 whitespace-nowrap rounded-[5px] transition-colors active:scale-95 cursor-pointer disabled:opacity-50 disabled:cursor-not-allowed ${sizeClass}`;
  const outlineClass = 'border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_75%,transparent)] bg-[color-mix(in_srgb,var(--md-sys-color-surface)_70%,transparent)] dark:bg-[color-mix(in_srgb,var(--md-sys-color-surface-container-high)_70%,transparent)]';
  const neutralClass = `${baseClass} font-medium ${outlineClass} text-[var(--studio-text-secondary)] hover:border-[var(--md-sys-color-outline)] hover:text-[var(--studio-text-primary)] hover:bg-[var(--md-sys-color-surface-variant)]`;
  const dangerClass = `${baseClass} font-medium ${outlineClass} text-[var(--studio-text-secondary)] hover:border-[var(--studio-badge-error-border)] hover:bg-[var(--studio-badge-error-bg)] hover:text-[var(--studio-badge-error-fg)]`;
  const restartClass = isRunning && isPassthrough
    ? `${baseClass} font-semibold studio-badge-warning border hover:bg-[var(--studio-badge-warning-hover-bg)]`
    : isRunning
      ? `${baseClass} font-medium ${outlineClass} text-[var(--studio-text-secondary)] hover:border-[var(--md-sys-color-outline)] hover:bg-[var(--md-sys-color-surface-variant)] hover:text-[var(--studio-text-accent)]`
      : `${baseClass} font-medium ${outlineClass} text-[var(--studio-text-primary)] hover:border-[var(--md-sys-color-outline)] hover:bg-[var(--md-sys-color-surface-variant)]`;
  const restartLabel = isRunning
    ? (isPassthrough ? s.hostRestartToRestoreDirectTitle : s.hostRestart)
    : s.hostLaunch;

  return (
    <>
      {onConfigurePath && (
        <button
          type="button"
          onClick={() => onConfigurePath(hostKey)}
          className={neutralClass}
          title={hostKey === 'cli' ? s.hostConfigurePath : s.hostConfigureLaunch}
          aria-label={hostKey === 'cli' ? s.hostConfigurePath : s.hostConfigureLaunch}
        >
          <FolderSearch size={iconSize} className="shrink-0" />
          <span>{s.hostPathShortBtn}</span>
        </button>
      )}
      {isInstalled && hostKey !== 'cli' && (
        <button
          type="button"
          disabled={isBusy}
          onClick={() => onControlHost(hostKey, isRunning ? 'restart' : 'launch')}
          className={restartClass}
          title={restartLabel}
          aria-label={restartLabel}
        >
          {isRunning ? <RotateCw size={iconSize} className="shrink-0" /> : <Play size={iconSize} className="shrink-0" />}
          <span>{isRunning ? s.hostRestart : s.hostLaunchClientBtn}</span>
        </button>
      )}
      {isInstalled && isRunning && hostKey !== 'cli' && (
        <button
          type="button"
          disabled={isBusy}
          onClick={() => onControlHost(hostKey, 'terminate')}
          className={dangerClass}
          title={s.hostQuitTooltip}
          aria-label={s.hostQuitTooltip}
        >
          <Power size={iconSize} className="shrink-0" />
          <span>{s.hostCloseBtn}</span>
        </button>
      )}
    </>
  );
};
