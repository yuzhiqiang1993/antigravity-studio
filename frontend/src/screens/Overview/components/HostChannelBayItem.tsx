import React, { useState, useLayoutEffect, useRef } from 'react';
import {
  Download,
  FolderSearch,
  Copy,
  Check,
  RotateCw,
  Power,
  Play,
  Link,
  Unlink,
  MoreHorizontal,
  ExternalLink,
  Loader2,
} from 'lucide-react';
import { useTranslation } from '../../../i18n';
import { bindElementResizeReport } from './bindElementResizeReport';
import { useCopyFeedback } from '../../../hooks/useCopyFeedback';
import { StudioApi } from '../../../ipc/bindings';
import { notify } from '../../../stores/useNotificationStore';
import {
  StudioDropdownMenu,
  StudioDropdownMenuItem,
  StudioMenuDivider,
  StudioMenuSectionLabel,
} from '../../../components/ui/StudioMenu';
import type { HostDetailedStatus } from '../../../types';
import type { HostKey } from '../../../domain/topology/types';
import { HOST_ICON_SRC } from '../../../domain/topology/types';
import { HostUpdateBadge } from './HostUpdateBadge';
import { HostLocalApiKeyNotice } from './HostLocalApiKeyNotice';
import { TopologyPin } from './TopologyPin';
import { getHostMeta, getCliLaunchCommand } from '../../../domain/topology/hostMeta';

export interface HostChannelBayItemProps {
  hostKey: HostKey;
  host?: HostDetailedStatus;
  missingHostStatus: string;
  activeCount: number;
  actualPort: number;
  isDark: boolean;
  isSelected: boolean;
  isLoading?: boolean;
  actionsDisabled: boolean;
  isRefreshing: boolean;
  onSelect: () => void;
  onToggleProxy: (hostKey: HostKey, currentActive: boolean) => void;
  onControlHost: (hostKey: HostKey, action: string) => void;
  onRefreshHost: (hostKey: HostKey) => void;
  onConfigurePath?: (hostKey: HostKey) => void;
  onClearLocalApiKey?: (hostKey: HostKey) => void;
  onAnchorPositioned: (hostKey: HostKey, element: HTMLElement) => void;
  activeRequests?: string[];
  anchorOffsets?: Map<string, number>;
  sessionColors?: Map<string, string>;
  sessionAlphas?: Map<string, number>;
  onRequestHover?: (requestId: string | null) => void;
}

function useBayControls({ hostKey, actualPort, onAnchorPositioned, host }: HostChannelBayItemProps) {
  const { s } = useTranslation();
  const bayRef = useRef<HTMLDivElement | null>(null);
  const { copiedKey, triggerCopy } = useCopyFeedback<'cli'>(2000);
  const copied = copiedKey === 'cli';
  const [showMenu, setShowMenu] = useState(false);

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
  const needsUpdate = host?.configuration_state === 'NEEDS_UPDATE';
  const version = host?.version || '';
  const hasUpdate = host?.has_update ?? false;
  const latestVersion = host?.latest_version || '';
  const meta = getHostMeta(hostKey, s);
  const updateUrl = host?.version_update_url || meta.officialUrl;

  const handleCopyCliLaunch = (e: React.MouseEvent) => {
    e.stopPropagation();
    const cmd = getCliLaunchCommand(actualPort);
    void triggerCopy('cli', cmd).then((ok) => {
      if (ok) {
        notify.success(s.hostCliLaunchCommandCopied || '启动命令已复制，在终端直接粘贴运行即可');
      }
    });
  };
  return { s, bayRef, copied, showMenu, setShowMenu, isInstalled, isRunning, isConnected, restartRequired, localApiKeyConflict, needsUpdate,
    version, hasUpdate, latestVersion, meta, updateUrl, handleCopyCliLaunch };
}

type BayView = ReturnType<typeof useBayControls>;

const BAY_BTN_BASE =
  'inline-flex items-center justify-center gap-1 h-6 rounded-[5px] text-[10px] whitespace-nowrap transition-colors active:scale-95 cursor-pointer disabled:opacity-50 disabled:cursor-not-allowed';
const BAY_BTN_OUTLINE =
  'border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_78%,transparent)] bg-[color-mix(in_srgb,var(--md-sys-color-surface)_72%,transparent)] dark:bg-[color-mix(in_srgb,var(--md-sys-color-surface-container-high)_72%,transparent)]';
const BAY_BTN_NEUTRAL =
  `${BAY_BTN_BASE} px-1.5 font-medium ${BAY_BTN_OUTLINE} text-[var(--studio-text-secondary)] hover:border-[var(--md-sys-color-outline)] hover:bg-[var(--md-sys-color-surface-variant)] hover:text-[var(--studio-text-primary)]`;
const BAY_BTN_ACCENT_HOVER =
  `${BAY_BTN_BASE} px-1.5 font-medium ${BAY_BTN_OUTLINE} text-[var(--studio-text-secondary)] hover:border-[var(--md-sys-color-outline)] hover:bg-[var(--md-sys-color-surface-variant)] hover:text-[var(--studio-text-accent)]`;
const BAY_BTN_DANGER_HOVER =
  `${BAY_BTN_BASE} px-1.5 font-medium ${BAY_BTN_OUTLINE} text-[var(--studio-text-secondary)] hover:border-[var(--studio-badge-error-border)] hover:bg-[var(--studio-badge-error-bg)] hover:text-[var(--studio-badge-error-fg)]`;
const BAY_BTN_GHOST =
  `${BAY_BTN_BASE} px-1.5 font-medium border border-transparent bg-transparent text-[var(--studio-text-tertiary)] hover:border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_75%,transparent)] hover:bg-[var(--md-sys-color-surface-variant)] hover:text-[var(--studio-text-primary)]`;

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

function bayConnectionStatus({ host, missingHostStatus, isLoading, activeCount }: HostChannelBayItemProps, { s, isInstalled, isConnected, restartRequired, localApiKeyConflict, meta }: BayView) {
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
            <span className="w-1.5 h-1.5 rounded-full bg-[var(--studio-badge-warning-dot,var(--studio-status-warning,#D97706))] shrink-0" />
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
                  ? 'var(--studio-badge-warning-dot, var(--studio-status-warning, #D97706))'
                  : 'var(--studio-text-accent)',
              }}
            />
          )}
          <span
            className="font-bold shrink-0"
            style={{
              color: localApiKeyConflict
                ? 'var(--studio-badge-warning-fg, #B45309)'
                : 'var(--studio-text-accent)',
            }}
          >
            {s.hostConnectedLabel}
          </span>
          {localApiKeyConflict ? (
            <span className="text-[10px] font-medium truncate" style={{ color: 'var(--studio-badge-warning-fg, #B45309)' }}>
              {s.hostLocalApiKeyInline}
            </span>
          ) : activeCount > 0 ? (
            <span className="font-mono text-[var(--studio-text-secondary)] text-[10px] shrink-0">
              {s.hostActiveSessionsLabel.replace('$count', String(activeCount))}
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

function bayInstallActions({ host, hostKey, onConfigurePath }: HostChannelBayItemProps, { s, meta }: BayView) {
  return (
    <>
      {host && (
        <a
          href={meta.officialUrl}
          title={hostKey === 'cli' ? s.hostCliInstallManualHint : undefined}
          target="_blank"
          rel="noreferrer"
          className="inline-flex items-center gap-1 h-6 px-2 rounded-[5px] text-[10px] font-semibold whitespace-nowrap bg-[var(--md-sys-color-inverse-surface)] text-[var(--md-sys-color-inverse-on-surface)] hover:brightness-110 active:scale-95 transition-all cursor-pointer"
        >
          <Download size={10} className="shrink-0" />
          <span>{hostKey === 'cli' ? s.hostCliInstallManual : s.hostDownloadLink}</span>
        </a>
      )}

      {onConfigurePath && (
        <button
          type="button"
          onClick={() => onConfigurePath(hostKey)}
          className={BAY_BTN_NEUTRAL}
          title={s.hostSpecifyPathTitle}
        >
          <FolderSearch size={10} className="shrink-0" />
          <span>{s.hostSpecifyPathMenu}</span>
        </button>
      )}
    </>
  );
}

function bayProxyAction({ actionsDisabled, hostKey, onToggleProxy, isLoading }: HostChannelBayItemProps, { s, needsUpdate, isConnected }: BayView) {
  return needsUpdate ? (
    <button
      type="button"
      disabled={actionsDisabled}
      onClick={() => {
        if (actionsDisabled) return;
        onToggleProxy(hostKey, false);
      }}
      className={`${BAY_BTN_BASE} px-2 font-semibold studio-badge-warning border hover:bg-[var(--studio-badge-warning-hover-bg)]`}
    >
      <RotateCw size={10} className={`shrink-0 ${isLoading ? 'animate-spin' : ''}`} />
      <span>{s.hostUpdateShortAction}</span>
    </button>
  ) : (
    <button
      type="button"
      disabled={actionsDisabled}
      onClick={() => {
        if (actionsDisabled) return;
        onToggleProxy(hostKey, isConnected);
      }}
      className={
        isLoading
          ? `${BAY_BTN_BASE} px-1.5 font-semibold border border-[var(--studio-badge-active-border)] bg-[var(--studio-badge-active-bg)] text-[var(--studio-badge-active-fg)] cursor-wait opacity-85`
          : isConnected
            ? `${BAY_BTN_BASE} px-1.5 font-medium ${BAY_BTN_OUTLINE} text-[var(--studio-text-secondary)] hover:border-[var(--studio-badge-error-border)] hover:bg-[var(--studio-badge-error-bg)] hover:text-[var(--studio-badge-error-fg)]`
            : `${BAY_BTN_BASE} px-2 font-semibold bg-[var(--md-sys-color-primary)] text-[var(--md-sys-color-on-primary)] hover:brightness-105`
      }
      title={isLoading ? s.hostProxyUpdatingTitle : isConnected ? s.hostDisconnectTitle : s.hostConnectTitle}
    >
      {isLoading ? (
        <RotateCw size={10} className="animate-spin shrink-0" />
      ) : isConnected ? (
        <Unlink size={10} className="shrink-0" />
      ) : (
        <Link size={10} className="shrink-0" />
      )}
      <span>{isConnected ? s.hostDisconnectBtn : s.hostConnectBtn}</span>
    </button>
  );
}

function bayProcessActions({ hostKey, actionsDisabled, onControlHost }: HostChannelBayItemProps, { s, handleCopyCliLaunch, copied, isRunning, restartRequired }: BayView) {
  return hostKey === 'cli' ? (
    <button
      type="button"
      onClick={handleCopyCliLaunch}
      className={`${BAY_BTN_BASE} px-1.5 font-semibold border border-[var(--studio-badge-active-border)] bg-[var(--studio-badge-active-bg)] text-[var(--studio-badge-active-fg)] hover:bg-[var(--studio-badge-active-hover-bg)]`}
      title={s.hostCopyLaunchCmdTitle}
    >
      {copied ? <Check size={10} className="shrink-0" /> : <Copy size={10} className="shrink-0" />}
      <span>{s.hostLaunchCmdBtn}</span>
    </button>
  ) : isRunning ? (
    <>
      <button
        type="button"
        disabled={actionsDisabled}
        onClick={() => onControlHost(hostKey, 'restart')}
        className={
          restartRequired
            ? `${BAY_BTN_BASE} px-1.5 font-semibold studio-badge-warning border hover:bg-[var(--studio-badge-warning-hover-bg)]`
            : BAY_BTN_ACCENT_HOVER
        }
        title={restartRequired ? s.hostRestartToApplyTitle : s.hostRestartProcessTitle}
      >
        <RotateCw size={10} className="shrink-0" />
        <span>{restartRequired ? s.hostRestartToApplyBtn : s.hostRestart}</span>
      </button>
      <button
        type="button"
        disabled={actionsDisabled}
        onClick={() => onControlHost(hostKey, 'terminate')}
        className={BAY_BTN_DANGER_HOVER}
        title={s.hostTerminateProcessTitle}
      >
        <Power size={10} className="shrink-0" />
        <span>{s.hostCloseBtn}</span>
      </button>
    </>
  ) : (
    <button
      type="button"
      disabled={actionsDisabled}
      onClick={() => onControlHost(hostKey, 'launch')}
      className={`${BAY_BTN_BASE} px-2 font-medium ${BAY_BTN_OUTLINE} text-[var(--studio-text-primary)] hover:border-[var(--md-sys-color-outline)] hover:bg-[var(--md-sys-color-surface-variant)]`}
      title={s.hostLaunchClientTitle}
    >
      <Play size={10} className="shrink-0" />
      <span>{s.hostLaunchClientBtn}</span>
    </button>
  );
}

function openOfficialDocs(url: string) {
  void StudioApi.openExternalURL(url).catch(() => {
    window.open(url, '_blank', 'noopener,noreferrer');
  });
}

function baySettingsMenu({ hostKey, isRefreshing, actionsDisabled, onRefreshHost, onConfigurePath }: HostChannelBayItemProps, { s, setShowMenu, showMenu, meta }: BayView) {
  return (
    <div className="relative shrink-0">
      <button
        type="button"
        aria-haspopup="menu"
        aria-expanded={showMenu}
        onClick={() => setShowMenu((prev) => !prev)}
        className={
          showMenu
            ? `${BAY_BTN_BASE} px-1.5 font-medium border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface-variant)] text-[var(--studio-text-primary)]`
            : BAY_BTN_GHOST
        }
        title={s.hostMoreSettingsTitle}
      >
        <MoreHorizontal size={11} className="shrink-0" />
        <span>{s.hostMoreBtn}</span>
      </button>

      <StudioDropdownMenu
        open={showMenu}
        onClose={() => setShowMenu(false)}
        align="right"
        minWidth={172}
      >
        <StudioMenuSectionLabel
          text={hostKey === 'ide' ? s.hostIdeAuthScope : s.hostAppCliAuthScope}
        />
        <StudioMenuDivider />
        <StudioDropdownMenuItem
          disabled={isRefreshing || actionsDisabled}
          leadingIcon={<RotateCw size={13} className={isRefreshing ? 'animate-spin' : ''} />}
          text={s.hostRefreshStatusMenu}
          onClick={() => {
            setShowMenu(false);
            onRefreshHost(hostKey);
          }}
        />
        {onConfigurePath && (
          <StudioDropdownMenuItem
            leadingIcon={<FolderSearch size={13} />}
            text={hostKey === 'cli' ? s.hostSpecifyPathMenu : s.hostConfigureLaunch}
            onClick={() => {
              setShowMenu(false);
              onConfigurePath(hostKey);
            }}
          />
        )}
        <StudioDropdownMenuItem
          leadingIcon={<ExternalLink size={13} />}
          text={s.hostOfficialDocsMenu}
          onClick={() => {
            setShowMenu(false);
            openOfficialDocs(meta.officialUrl);
          }}
        />
      </StudioDropdownMenu>
    </div>
  );
}

export const HostChannelBayItem: React.FC<HostChannelBayItemProps> = (props) => {
  const { hostKey, isSelected, onSelect, onClearLocalApiKey, actionsDisabled, isLoading, activeRequests = [], anchorOffsets, sessionColors, sessionAlphas, onRequestHover } = props;
  const view = useBayControls(props);
  const { bayRef, isInstalled, isConnected, restartRequired, localApiKeyConflict } = view;
  const hasWarningState = restartRequired || localApiKeyConflict;
  return (
    <div
      ref={bayRef}
      data-topo-host={hostKey}
      onClick={onSelect}
      className={`group relative w-full min-w-0 rounded-xl border px-2.5 py-2 select-none shadow-[0_2px_8px_-2px_rgba(15,23,42,0.06)] hover:shadow-md transition-all duration-200 ${
        !isInstalled
          ? 'border-dashed border-[var(--md-sys-color-outline-variant)] bg-[color-mix(in_srgb,var(--md-sys-color-surface-container-low)_72%,transparent)]'
          : hasWarningState
            ? 'border-[var(--studio-badge-warning-border)] bg-[var(--md-sys-color-surface-container-low)] dark:bg-[color-mix(in_srgb,var(--md-sys-color-surface-container-high)_84%,transparent)] hover:border-[var(--studio-badge-warning-fg)]'
            : isSelected
              ? 'border-[var(--md-sys-color-primary)] bg-[var(--md-sys-color-surface-container-low)] dark:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_10%,var(--md-sys-color-surface-container-high))] shadow-xs'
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
              ? 'color-mix(in srgb, var(--studio-status-warning, #D97706) 70%, transparent)'
              : 'color-mix(in srgb, var(--md-sys-color-primary) 70%, transparent)'}
            dotColor={hasWarningState ? 'var(--studio-status-warning, #D97706)' : 'var(--md-sys-color-primary)'}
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

      {/* 2. 下部操作栏：整行展示带文字说明的操作按钮（核心操作在左，更多设置在右） */}
      <div
        className="mt-1.5 pt-1.5 border-t border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_50%,transparent)] flex items-center justify-between gap-1"
        onClick={(e) => e.stopPropagation()}
      >
        {!isInstalled ? (
          <div className="flex items-center gap-1 min-w-0">
            {bayInstallActions(props, view)}
          </div>
        ) : (
          <>
            <div className="flex items-center gap-1 min-w-0">
              {bayProxyAction(props, view)}
              {bayProcessActions(props, view)}
            </div>
            {baySettingsMenu(props, view)}
          </>
        )}
      </div>
    </div>
  );
};
