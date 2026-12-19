import React, { useState } from 'react';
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
} from 'lucide-react';
import { COPY_FEEDBACK_MS, useCopyFeedback } from '../../../hooks/useCopyFeedback';
import { StudioApi } from '../../../ipc/bindings';
import {
  StudioDropdownMenu,
  StudioDropdownMenuItem,
  StudioMenuDivider,
  StudioMenuSectionLabel,
} from '../../../components/ui/StudioMenu';
import type { HostDetailedStatus } from '../../../types';
import type { HostKey } from '../../../domain/topology/types';
import { getCliLaunchCommand, type getHostMeta } from '../../../domain/topology/hostMeta';
import type { I18nDictionary } from '../../../i18n/types';

export interface HostChannelActionHandlers {
  onToggleProxy: (hostKey: HostKey, currentActive: boolean) => void;
  onControlHost: (hostKey: HostKey, action: string) => void;
  onRefreshHost: (hostKey: HostKey) => void;
  onConfigurePath?: (hostKey: HostKey) => void;
}

export interface HostChannelActionProps extends HostChannelActionHandlers {
  hostKey: HostKey;
  host?: HostDetailedStatus;
  actualPort: number;
  isLoading?: boolean;
  actionsDisabled: boolean;
  isRefreshing: boolean;
}

interface HostActionStatus {
  s: I18nDictionary;
  meta: ReturnType<typeof getHostMeta>;
  isInstalled: boolean;
  isRunning: boolean;
  isConnected: boolean;
  restartRequired: boolean;
}

function useActionView({ actualPort, host }: HostChannelActionProps, status: HostActionStatus) {
  const { copiedKey, triggerCopy } = useCopyFeedback<'cli'>(COPY_FEEDBACK_MS.extended);
  const copied = copiedKey === 'cli';
  const [showMenu, setShowMenu] = useState(false);

  const { s } = status;
  const needsUpdate = host?.configuration_state === 'NEEDS_UPDATE';
  const handleCopyCliLaunch = (e: React.MouseEvent) => {
    e.stopPropagation();
    void triggerCopy('cli', getCliLaunchCommand(actualPort), s.hostCliLaunchCommandCopied);
  };
  return { ...status, needsUpdate, showMenu, setShowMenu, copied, handleCopyCliLaunch };
}

type ActionView = ReturnType<typeof useActionView>;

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

function bayInstallActions({ host, hostKey, onConfigurePath }: HostChannelActionProps, { s, meta }: ActionView) {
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

function bayProxyAction({ actionsDisabled, hostKey, onToggleProxy, isLoading }: HostChannelActionProps, { s, needsUpdate, isConnected }: ActionView) {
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
            ? BAY_BTN_DANGER_HOVER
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

function bayProcessActions({ hostKey, actionsDisabled, onControlHost }: HostChannelActionProps, { s, handleCopyCliLaunch, copied, isRunning, restartRequired }: ActionView) {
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

function baySettingsMenu({ hostKey, isRefreshing, actionsDisabled, onRefreshHost, onConfigurePath }: HostChannelActionProps, { s, setShowMenu, showMenu, meta }: ActionView) {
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

export function HostChannelActions({ controls, status }: {
  controls: HostChannelActionProps;
  status: HostActionStatus;
}) {
  const view = useActionView(controls, status);
  const { isInstalled } = status;
  return (
    <div
      className="mt-1.5 pt-1.5 border-t border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_50%,transparent)] flex items-center justify-between gap-1"
      onClick={(e) => e.stopPropagation()}
    >
      {!isInstalled ? (
        <div className="flex items-center gap-1 min-w-0">
          {bayInstallActions(controls, view)}
        </div>
      ) : (
        <>
          <div className="flex items-center gap-1 min-w-0">
            {bayProxyAction(controls, view)}
            {bayProcessActions(controls, view)}
          </div>
          {baySettingsMenu(controls, view)}
        </>
      )}
    </div>
  );
}
