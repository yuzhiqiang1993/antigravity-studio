import React from 'react';
import {
  RotateCw,
  Link,
  Loader2,
} from 'lucide-react';
import { useTranslation } from '../../../i18n';
import { useOverviewStore } from '../../../stores/useOverviewStore';
import type { HostKey } from '../../../domain/topology/types';
import type { HostTraffic } from '../../../domain/topology/hostTraffic';
import type { TopologyMotionScheduler } from './TopologyCardMotion';
import type { HostChannelActionHandlers } from './HostChannelActions';
import { HostChannelBayItem } from './HostChannelBayItem';
import { HostIdleRow } from './HostIdleRow';
import { IdleHostDrawer } from './IdleHostDrawer';

export interface HostChannelControls extends HostChannelActionHandlers {
  operatingHost?: string | null;
  refreshingHost?: string | null;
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
                isLoading={operatingHost === key}
                actionsDisabled={isBusy}
                isRefreshing={refreshingHost === key}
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
