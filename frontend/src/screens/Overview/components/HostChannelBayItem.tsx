import React, { useLayoutEffect, useRef } from 'react';
import { Loader2, RotateCw } from 'lucide-react';
import { useTranslation } from '../../../i18n';
import { bindElementResizeReport } from './bindElementResizeReport';
import { HostChannelActions, type HostChannelActionProps } from './HostChannelActions';
import { HOST_ICON_SRC, type HostKey } from '../../../domain/topology/types';
import { HostUpdateBadge } from './HostUpdateBadge';
import { HostLocalApiKeyNotice } from './HostLocalApiKeyNotice';
import { TopologyPin } from './TopologyPin';
import { getHostMeta } from '../../../domain/topology/hostMeta';

interface HostChannelBayItemProps extends HostChannelActionProps {
  missingHostStatus: string;
  onClearLocalApiKey?: (hostKey: HostKey) => void;
  onAnchorPositioned: (hostKey: HostKey, element: HTMLElement) => void;
  activeRequests: string[];
  anchorOffsets?: Map<string, number>;
  sessionColors?: Map<string, string>;
  sessionAlphas?: Map<string, number>;
  onRequestHover?: (requestId: string | null) => void;
}

function useBayView({ hostKey, onAnchorPositioned, host }: HostChannelBayItemProps) {
  const { s, t } = useTranslation();
  const bayRef = useRef<HTMLDivElement | null>(null);

  // 物理端点几何位置回传：挂载与尺寸变化时回传自身 DOM 元素
  useLayoutEffect(
    () => bindElementResizeReport(bayRef.current, (element) => onAnchorPositioned(hostKey, element)),
    [hostKey, onAnchorPositioned],
  );

  const isInstalled = host?.is_installed ?? false;
  const isRunning = host?.is_running ?? false;
  const isConnected = isInstalled && host?.integration_state === 'MANAGED';
  const restartRequired = isConnected && isRunning && Boolean(host?.restart_required);
  const localApiKeyConflict = isConnected && Boolean(host?.local_gemini_api_key_active);
  const version = host?.version || '';
  const hasUpdate = host?.has_update ?? false;
  const latestVersion = host?.latest_version || '';
  const meta = getHostMeta(hostKey, s);
  const updateUrl = host?.version_update_url || meta.officialUrl;

  return {
    s, t, bayRef, isInstalled, isRunning, isConnected, restartRequired, localApiKeyConflict,
    version, hasUpdate, latestVersion, meta, updateUrl,
  };
}

type BayView = ReturnType<typeof useBayView>;

function bayIdentity(props: HostChannelBayItemProps, view: BayView) {
  const { hostKey, host, missingHostStatus } = props;
  const { s, meta, version, isInstalled, isRunning, isConnected, hasUpdate, latestVersion, updateUrl } = view;
  return (
    <div
      className="flex items-start gap-2 min-w-0"
      title={`${meta.title} (${version ? (version.startsWith('v') ? version : `v${version}`) : s.hostReadyLabel}) · ${isRunning ? s.hostStatusRunning : s.hostStatusStopped} · ${hostKey === 'ide' ? s.hostIdeIndependentCred : s.hostAppCliSharedCred}`}
    >
      <div
        className={`w-7 h-7 mt-0.5 rounded-lg border flex items-center justify-center shrink-0 transition-colors ${
          !isInstalled
            ? 'opacity-60 grayscale border-dashed border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface-variant)]/60'
            : isConnected
              ? 'border-[var(--studio-badge-active-border)] bg-[var(--studio-badge-active-bg)]'
              : 'border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface-variant)]/75'
        }`}
      >
        <img src={HOST_ICON_SRC[hostKey]} alt="" className="w-4 h-4 object-contain" />
      </div>

      <div className="min-w-0 flex-1">
        {/* 第一行：宿主名称 + 版本  <--->  右上角运行状态胶囊 */}
        <div className="flex items-center justify-between gap-2 min-w-0">
          <div className="flex items-center gap-1.5 min-w-0 flex-1 overflow-hidden">
            <span className="min-w-0 truncate text-[12px] xl:text-[12.5px] font-bold text-[var(--studio-text-primary)] leading-tight">
              {meta.title}
            </span>
            {version && (
              <span className="font-mono text-[9.5px] text-[var(--studio-text-secondary)] shrink-0 whitespace-nowrap">
                {version.startsWith('v') ? version : `v${version}`}
              </span>
            )}
          </div>

          <div className="shrink-0 flex items-center whitespace-nowrap">
            {!isInstalled ? (
              <span className="inline-flex items-center gap-1 px-1.5 py-0.5 rounded-full text-[9px] font-medium studio-badge-neutral border">
                {!host && missingHostStatus === s.hostStatusChecking ? (
                  <>
                    <Loader2 size={8} className="animate-spin text-[var(--studio-text-info)]" />
                    <span>{s.hostStatusChecking}</span>
                  </>
                ) : (
                  host ? s.hostStatusNotInstalled : missingHostStatus
                )}
              </span>
            ) : hostKey === 'cli' ? (
              <span className="inline-flex items-center gap-1 px-1.5 py-0.5 rounded-full text-[9.5px] font-medium studio-badge-neutral border">
                <span className="w-1.5 h-1.5 rounded-full bg-[var(--studio-badge-neutral-dot)]" />
                <span>{s.hostReadyLabel}</span>
              </span>
            ) : isRunning ? (
              <span className="inline-flex items-center gap-1 px-1.5 py-0.5 rounded-full text-[9.5px] font-semibold studio-badge-active border shadow-2xs">
                <span className="w-1.5 h-1.5 rounded-full bg-[var(--studio-badge-active-dot)]" />
                <span>{s.hostStatusRunning}</span>
              </span>
            ) : (
              <span className="inline-flex items-center gap-1 px-1.5 py-0.5 rounded-full text-[9.5px] font-medium studio-badge-neutral border">
                <span className="w-1.5 h-1.5 rounded-full bg-[var(--studio-badge-neutral-dot)]" />
                <span>{s.hostStatusStopped}</span>
              </span>
            )}
          </div>
        </div>

        {/* 第二行：描述 (+ 更新徽标)  <--->  连接状态 */}
        <div className="mt-1 flex items-center justify-between gap-2 min-w-0">
          {!isInstalled ? (
            bayConnectionStatus(props, view)
          ) : (
            <>
              <div className="flex items-center gap-1.5 min-w-0 flex-1 overflow-hidden">
                <span className="hidden xl:block min-w-0 truncate text-[9.5px] text-[var(--studio-text-muted)]">
                  {meta.desc}
                </span>
                {hasUpdate && latestVersion && (
                  <HostUpdateBadge hostKey={hostKey} latestVersion={latestVersion} updateUrl={updateUrl} />
                )}
              </div>
              <div className="shrink-0 flex items-center">
                {bayConnectionStatus(props, view)}
              </div>
            </>
          )}
        </div>
      </div>
    </div>
  );
}

function bayConnectionStatus({ host, missingHostStatus, isLoading, activeRequests }: HostChannelBayItemProps, { s, t, isInstalled, isConnected, restartRequired, localApiKeyConflict, meta }: BayView) {
  return (
    <div className={`flex items-center gap-1.5 min-w-0 overflow-hidden ${isInstalled ? 'shrink-0' : 'flex-1'}`}>
      {!isInstalled ? (
        <span className="text-[var(--studio-text-muted)] truncate text-[10px]">
          {!host && missingHostStatus === s.hostStatusChecking ? (
            <span className="inline-flex items-center gap-1 text-[10px] text-[var(--studio-text-info)] font-medium">
              <Loader2 size={8} className="animate-spin shrink-0 text-[var(--studio-text-info)]" />
              <span>{s.hostStatusChecking}</span>
            </span>
          ) : (
            host ? meta.onboardingDesc : missingHostStatus
          )}
        </span>
      ) : restartRequired ? (
        <div
          className="flex items-center gap-1.5 whitespace-nowrap overflow-hidden text-ellipsis font-medium text-[10.5px]"
          title={s.hostRestartRequiredTooltip}
        >
          {isLoading ? (
            <RotateCw size={10} className="animate-spin text-[var(--studio-badge-warning-fg)] shrink-0" />
          ) : (
            <span className="w-1.5 h-1.5 rounded-full bg-[var(--studio-badge-warning-dot,var(--studio-status-warning))] shrink-0" />
          )}
          <span className="text-[var(--studio-badge-warning-fg)] font-bold truncate">
            {s.hostRestartRequiredLabel}
          </span>
        </div>
      ) : isConnected ? (
        <div className="flex items-center gap-1.5 whitespace-nowrap overflow-hidden text-ellipsis font-medium text-[10.5px]">
          {isLoading ? (
            <RotateCw size={10} className="animate-spin text-[var(--studio-text-accent)] shrink-0" />
          ) : (
            <span
              className="w-1.5 h-1.5 rounded-full shrink-0"
              style={{
                backgroundColor: localApiKeyConflict
                  ? 'var(--studio-badge-warning-dot, var(--studio-status-warning))'
                  : 'var(--studio-text-accent)',
              }}
            />
          )}
          <span
            className="font-bold shrink-0"
            style={{
              color: localApiKeyConflict
                ? 'var(--studio-badge-warning-fg)'
                : 'var(--studio-text-accent)',
            }}
          >
            {s.hostConnectedLabel}
          </span>
          {localApiKeyConflict ? (
            <span className="text-[10px] font-medium truncate" style={{ color: 'var(--studio-badge-warning-fg)' }}>
              {s.hostLocalApiKeyInline}
            </span>
          ) : activeRequests.length > 0 ? (
            <span className="font-mono text-[var(--studio-text-secondary)] text-[10px] shrink-0">
              {t('hostActiveSessionsLabel', { count: activeRequests.length })}
            </span>
          ) : (
            <span className="text-[var(--studio-text-muted)] text-[10px] shrink-0">
              {isLoading ? s.hostProcessingInline : s.hostStandbyInline}
            </span>
          )}
        </div>
      ) : (
        <div className="flex items-center gap-1.5 text-[var(--studio-text-tertiary)] text-[10.5px] whitespace-nowrap overflow-hidden text-ellipsis">
          {isLoading ? (
            <RotateCw size={10} className="animate-spin text-[var(--studio-text-tertiary)] shrink-0" />
          ) : (
            <span className="w-1.5 h-1.5 rounded-full bg-[var(--studio-badge-neutral-dot)] shrink-0" />
          )}
          <span className="font-medium text-[var(--studio-text-secondary)] shrink-0">
            {isLoading ? s.hostConfiguringLabel : s.hostDirectLabel}
          </span>
        </div>
      )}
    </div>
  );
}

export const HostChannelBayItem: React.FC<HostChannelBayItemProps> = (props) => {
  const { hostKey, onClearLocalApiKey, actionsDisabled, isLoading, activeRequests, anchorOffsets, sessionColors, sessionAlphas, onRequestHover } = props;
  const view = useBayView(props);
  const { bayRef, isInstalled, isConnected, restartRequired, localApiKeyConflict } = view;
  const hasWarningState = restartRequired || localApiKeyConflict;
  return (
    <div
      ref={bayRef}
      data-topo-host={hostKey}
      className={`group relative w-full min-w-0 rounded-xl border px-2.5 py-2 select-none shadow-[0_2px_8px_-2px_rgba(15,23,42,0.06)] hover:shadow-md transition-all duration-200 ${
        !isInstalled
          ? 'border-dashed border-[var(--md-sys-color-outline-variant)] bg-[color-mix(in_srgb,var(--md-sys-color-surface-container-low)_72%,transparent)]'
          : hasWarningState
            ? 'border-[var(--studio-badge-warning-border)] bg-[var(--md-sys-color-surface-container-low)] dark:bg-[color-mix(in_srgb,var(--md-sys-color-surface-container-high)_84%,transparent)] hover:border-[var(--studio-badge-warning-fg)]'
            : isConnected
              ? 'border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_85%,transparent)] bg-[var(--md-sys-color-surface-container-low)] dark:bg-[color-mix(in_srgb,var(--md-sys-color-surface-container-high)_84%,transparent)] hover:border-[var(--md-sys-color-primary)]'
              : 'border-[var(--md-sys-color-outline-variant)] bg-[color-mix(in_srgb,var(--md-sys-color-surface-container-low)_92%,transparent)] dark:bg-[color-mix(in_srgb,var(--md-sys-color-surface-container)_80%,transparent)] hover:border-[var(--md-sys-color-outline)]'
      }`}
    >
      {/* 物理接驳端口端子 (Jack Pin - 严格跟随连线，无连线时不展示无头半圆) */}
      {isConnected && (
        activeRequests.length > 0 ? (
          activeRequests.map((requestId) => {
            const offset = anchorOffsets?.get(requestId) ?? 0;
            const color = sessionColors?.get(requestId) ?? 'var(--md-sys-color-primary)';
            return (
              <TopologyPin
                key={requestId}
                side="right"
                top={`calc(50% + ${offset}px)`}
                ringColor={`color-mix(in srgb, ${color} 90%, transparent)`}
                dotColor={color}
                requestId={requestId}
                onHover={onRequestHover}
                isActive={true}
                opacity={sessionAlphas?.get(requestId)}
              />
            );
          })
        ) : (
          <TopologyPin
            side="right"
            top="50%"
            ringColor={hasWarningState
              ? 'color-mix(in srgb, var(--studio-status-warning) 70%, transparent)'
              : 'color-mix(in srgb, var(--md-sys-color-primary) 70%, transparent)'}
            dotColor={hasWarningState ? 'var(--studio-status-warning)' : 'var(--md-sys-color-primary)'}
            isActive={false}
          />
        )
      )}

      {/* 1. 头部：图标 + 标题/运行状态 + 描述/连接状态 */}
      {bayIdentity(props, view)}

      {localApiKeyConflict && (
        <HostLocalApiKeyNotice
          disabled={actionsDisabled || isLoading}
          onClear={onClearLocalApiKey ? () => onClearLocalApiKey(hostKey) : undefined}
        />
      )}

      <HostChannelActions controls={props} status={view} />
    </div>
  );
};
