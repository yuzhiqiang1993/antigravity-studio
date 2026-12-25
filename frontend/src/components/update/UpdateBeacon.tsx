import React, { useEffect, useMemo, useRef, useState } from 'react';
import {
  AlertTriangle,
  ArrowUpCircle,
  CheckCircle2,
  ChevronDown,
  ChevronRight,
  CircleAlert,
  Clock,
  Download,
  RotateCw,
} from 'lucide-react';
import { useTranslation } from '../../i18n';
import { useUpdateStore } from '../../stores/useUpdateStore';
import { installReadyUpdateWhenIdle, useStableInFlightGuard } from '../../hooks/useStableInFlightGuard';
import { StudioTooltip } from '../ui/StudioTooltip';
import { noDragStyle } from '../../utils/windowControls';
import { formatBytes } from '../../utils/format';
import {
  formatCompactTransferPair,
  formatUpdateSpeed,
  getDownloadProgressInfo,
  getUpdateEnforcement,
  updateAvailability,
  isDownloadConnecting,
  type UpdateEnforcementLevel,
} from '../../domain/update/updatePresentation';
import type { UpdateCheckResult, UpdateDownloadState } from '../../types/ipc';

const RELEASE_PULSE_MS = 650;

interface UpdateBeaconProps {
  isCollapsed: boolean;
}

/**
 * 侧栏底部常驻「升级信标槽」：
 * - 展开态（204px 外宽 / 180px 净宽）：严格单列单主动作，中英文零溢出；
 * - 折叠态（56px 净宽）：居中 40×40 纯图标按钮 + 右侧 Tooltip，点击一律进详情弹窗防误重启。
 */
export const UpdateBeacon: React.FC<UpdateBeaconProps> = ({ isCollapsed }) => {
  const activeRelease = useUpdateStore((st) => st.activeRelease);
  if (!activeRelease?.has_update) return null;
  return <ActiveUpdateBeacon activeRelease={activeRelease} isCollapsed={isCollapsed} />;
};

const ActiveUpdateBeacon: React.FC<{
  activeRelease: UpdateCheckResult;
  isCollapsed: boolean;
}> = ({ activeRelease, isCollapsed }) => {
  const downloadState = useUpdateStore((st) => st.downloadState);
  const startingDownload = useUpdateStore((st) => st.startingDownload);
  const installing = useUpdateStore((st) => st.installing);
  const beaconMinimized = useUpdateStore((st) => st.beaconMinimized);
  const setBeaconMinimized = useUpdateStore((st) => st.setBeaconMinimized);
  const openUpdateDialog = useUpdateStore((st) => st.openUpdateDialog);
  const startDownload = useUpdateStore((st) => st.startDownload);
  const autoInstall = useUpdateStore((st) => st.autoInstall);

  const { liveCount, isSettling, isIdleStable } = useStableInFlightGuard();

  const { downloading, failed, completed, canDownload, canAutoInstall, canInstall } = useMemo(
    () => updateAvailability(activeRelease, downloadState),
    [activeRelease, downloadState],
  );
  const enforcement = getUpdateEnforcement(activeRelease);
  const isWaitingInFlight = canAutoInstall && !isIdleStable;
  const pulsing = useReleasePulse(isWaitingInFlight, downloadState.status === 'completed');
  const version = activeRelease.latest_version;
  const progressInfo = getDownloadProgressInfo(downloadState);

  const handleReadyPrimaryClick = async () => {
    if (installing) return;
    if (canAutoInstall) {
      await installReadyUpdateWhenIdle(openUpdateDialog, autoInstall);
      return;
    }
    openUpdateDialog();
  };

  // ── 折叠态：56px 净宽居中 40×40 纯图标 + 右侧 Tooltip ──
  if (isCollapsed) {
    return <CollapsedUpdateBeacon version={version} enforcement={enforcement} downloading={downloading} progressInfo={progressInfo} downloadState={downloadState} isWaitingInFlight={isWaitingInFlight} liveCount={liveCount} completed={completed} failed={failed} openUpdateDialog={openUpdateDialog} pulsing={pulsing} />;
  }

  // ── 展开态 [1b]：发现态单次收起为 34px 低调单行胶囊（强更不可收起） ──
  if (!downloading && !completed && !failed && beaconMinimized && enforcement !== 'required') {
    return <MinimizedUpdateBeacon openUpdateDialog={openUpdateDialog} version={version} />;
  }

  // ── 展开态 [2]：后台下载中（纯只读观测卡，零破坏性按钮，点击重开弹窗） ──
  if (downloading) {
    return <DownloadingBeacon progressInfo={progressInfo} downloadState={downloadState} openUpdateDialog={openUpdateDialog} version={version} />;
  }

  // ── 展开态 [3b]：下载就绪 · 在途会话护航（柔和琥珀卡，整卡点击进弹窗） ──
  if (isWaitingInFlight) {
    return <WaitingBeacon isSettling={isSettling} liveCount={liveCount} openUpdateDialog={openUpdateDialog} version={version} />;
  }

  // ── 展开态 [3a]：下载就绪 · 稳定空闲可升级 ──
  if (completed) {
    return <ReadyBeacon installing={installing} canAutoInstall={canAutoInstall} canInstall={canInstall} pulsing={pulsing} openUpdateDialog={openUpdateDialog} version={version} handleReadyPrimaryClick={handleReadyPrimaryClick} />;
  }

  // ── 展开态 [4]：下载失败 ──
  if (failed) {
    return (
      <FailedBeacon
        openUpdateDialog={openUpdateDialog}
        canDownload={canDownload}
        startingDownload={startingDownload}
        startDownload={startDownload}
      />
    );
  }

  // ── 展开态 [1]：发现新版本 ──
  return <AvailableBeacon activeRelease={activeRelease} enforcement={enforcement} version={version} setBeaconMinimized={setBeaconMinimized} openUpdateDialog={openUpdateDialog} />;
};

function useReleasePulse(isWaitingForRelease: boolean, completed: boolean) {
  const [pulsing, setPulsing] = useState(false);
  const prevWaitingRef = useRef(isWaitingForRelease);

  useEffect(() => {
    const releasedFromWait =
      prevWaitingRef.current &&
      !isWaitingForRelease &&
      completed;
    prevWaitingRef.current = isWaitingForRelease;
    if (!releasedFromWait) return;
    setPulsing(true);
    const timer = window.setTimeout(() => setPulsing(false), RELEASE_PULSE_MS);
    return () => window.clearTimeout(timer);
  }, [isWaitingForRelease, completed]);
  return pulsing;
}

function DownloadProgressRing({ progressInfo }: { progressInfo: ReturnType<typeof getDownloadProgressInfo> }) {
  const radius = 14;
  const circumference = 2 * Math.PI * radius;
  const ratio = progressInfo.ratio ?? 0.28;
  const offset = circumference * (1 - Math.max(0.08, ratio));
  return (
    <>
      <svg
        width="34"
        height="34"
        viewBox="0 0 34 34"
        className={`absolute pointer-events-none ${progressInfo.hasTotal ? '' : 'studio-spin'}`}
        aria-hidden="true"
      >
        <circle
          cx="17"
          cy="17"
          r={radius}
          fill="none"
          stroke="var(--md-sys-color-outline-variant)"
          strokeWidth="2.2"
          opacity="0.45"
        />
        <circle
          cx="17"
          cy="17"
          r={radius}
          fill="none"
          stroke="var(--md-sys-color-primary)"
          strokeWidth="2.2"
          strokeDasharray={circumference}
          strokeDashoffset={offset}
          strokeLinecap="round"
          transform="rotate(-90 17 17)"
          style={{ transition: 'stroke-dashoffset 220ms ease-out' }}
        />
      </svg>
      <Download size={14} strokeWidth={2.2} />
    </>
  );
}

function CollapsedUpdateBeacon({version, enforcement, downloading, progressInfo, downloadState, isWaitingInFlight, liveCount, completed, failed, openUpdateDialog, pulsing}: {
  version: string;
  enforcement: UpdateEnforcementLevel;
  downloading: boolean;
  progressInfo: ReturnType<typeof getDownloadProgressInfo>;
  downloadState: UpdateDownloadState;
  isWaitingInFlight: boolean;
  liveCount: number;
  completed: boolean;
  failed: boolean;
  openUpdateDialog: () => void;
  pulsing: boolean;
}) {
  const { s } = useTranslation();
  let toneClass =
    enforcement === 'required'
      ? 'studio-badge-error hover:border-[var(--studio-status-error)]'
      : enforcement === 'recommended'
        ? 'studio-badge-warning hover:border-[var(--studio-status-warning)]'
        : 'studio-badge-active hover:border-[var(--md-sys-color-primary)]';
  let tooltipText = s.updateBeaconCollapsedDiscovered.replace('$version', version);
  let iconNode: React.ReactNode =
    enforcement === 'required' ? <AlertTriangle size={18} strokeWidth={2} /> : <ArrowUpCircle size={18} strokeWidth={2} />;

  if (downloading) {
    const connecting = isDownloadConnecting(downloadState);
    const progressLabel = connecting
      ? s.updateBeaconConnecting
      : progressInfo.percent !== null
        ? `${progressInfo.percent}% · ${formatUpdateSpeed(downloadState.speed_bytes_per_sec)}`
        : `${formatBytes(downloadState.bytes_downloaded)} · ${formatUpdateSpeed(downloadState.speed_bytes_per_sec)}`;
    tooltipText = s.updateBeaconCollapsedDownloading
      .replace('$version', version)
      .replace('$progress', progressLabel);
    iconNode = <DownloadProgressRing progressInfo={progressInfo} />;
  } else if (isWaitingInFlight) {
    toneClass = 'studio-badge-warning hover:border-[var(--studio-status-warning)]';
    tooltipText = s.updateBeaconCollapsedWaiting
      .replace('$version', version)
      .replace('$count', String(Math.max(1, liveCount)));
    iconNode = <Clock size={18} strokeWidth={2} />;
  } else if (completed) {
    toneClass =
      'bg-[var(--md-sys-color-primary)] text-[var(--md-sys-color-on-primary)] border-[var(--md-sys-color-primary)] hover:brightness-105';
    tooltipText = s.updateBeaconCollapsedReady.replace('$version', version);
    iconNode = <RotateCw size={17} strokeWidth={2.1} />;
  } else if (failed) {
    toneClass = 'studio-badge-error hover:border-[var(--studio-status-error)]';
    tooltipText = s.updateBeaconCollapsedFailed.replace('$version', version);
    iconNode = <CircleAlert size={18} strokeWidth={2} />;
  }

  return (
    <div className="w-full flex justify-center mb-2" data-app-region="no-drag" style={noDragStyle}>
      <StudioTooltip text={tooltipText} position="right" className="w-full">
        <button
          type="button"
          onClick={openUpdateDialog}
          aria-label={tooltipText}
          className={`relative flex h-[46px] w-full items-center justify-center rounded-[10px] border transition-all duration-150 cursor-pointer active:scale-95 ${toneClass} ${
            pulsing ? 'studio-beacon-ready-pulse' : ''
          }`}
        >
          {iconNode}
        </button>
      </StudioTooltip>
    </div>
  );
}


function MinimizedUpdateBeacon({openUpdateDialog, version}: {
  openUpdateDialog: () => void;
  version: string;
}) {
  const { s } = useTranslation();
  return (
    <div className="w-full mb-2 studio-beacon-enter" data-app-region="no-drag" style={noDragStyle}>
      <button
        type="button"
        onClick={openUpdateDialog}
        className="studio-badge-active flex h-[34px] w-full items-center justify-between gap-1.5 rounded-[10px] border px-2.5 text-xs font-semibold transition-colors duration-150 hover:border-[var(--md-sys-color-primary)] cursor-pointer active:scale-[0.99]"
      >
        <span className="flex min-w-0 items-center gap-1.5">
          <ArrowUpCircle size={14} strokeWidth={2.1} className="shrink-0" />
          <span className="truncate font-mono tabular-nums">
            {s.updateBeaconAvailableMini.replace('$version', version)}
          </span>
        </span>
        <ChevronRight size={14} className="shrink-0 opacity-75" />
      </button>
    </div>
  );
}


function DownloadingBeacon({progressInfo, downloadState, openUpdateDialog, version}: {
  progressInfo: ReturnType<typeof getDownloadProgressInfo>;
  downloadState: UpdateDownloadState;
  openUpdateDialog: () => void;
  version: string;
}) {
  const { s } = useTranslation();
  const connecting = isDownloadConnecting(downloadState);
  const metaText = connecting
    ? s.updateBeaconConnecting
    : progressInfo.hasTotal
      ? `${formatUpdateSpeed(downloadState.speed_bytes_per_sec)} · ${formatCompactTransferPair(downloadState.bytes_downloaded, downloadState.total_bytes)}`
      : `${formatUpdateSpeed(downloadState.speed_bytes_per_sec)} · ${formatBytes(downloadState.bytes_downloaded)}`;

  return (
    <div className="w-full mb-2 studio-beacon-enter" data-app-region="no-drag" style={noDragStyle}>
      <button
        type="button"
        onClick={openUpdateDialog}
        className="studio-badge-active flex w-full flex-col gap-2 rounded-xl border px-2.5 py-2.5 text-left transition-colors duration-150 hover:border-[var(--md-sys-color-primary)] cursor-pointer active:scale-[0.99]"
      >
        <div className="flex items-center justify-between gap-1.5 min-w-0">
          <span className="flex min-w-0 items-center gap-1.5 text-xs font-bold leading-tight">
            <Download size={14} strokeWidth={2.1} className="shrink-0" />
            <span className="truncate">
              {s.updateBeaconDownloading.replace('$version', version)}
            </span>
          </span>
          {progressInfo.percent !== null && (
            <span className="shrink-0 font-mono text-[11px] font-bold tabular-nums">
              {progressInfo.percent}%
            </span>
          )}
        </div>
        <div
          className="h-1.5 w-full overflow-hidden rounded-full"
          style={{ backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary) 18%, transparent)' }}
        >
          {progressInfo.hasTotal ? (
            <div
              className="h-full rounded-full bg-[var(--md-sys-color-primary)] transition-[width] duration-200 ease-out"
              style={{ width: `${progressInfo.percent ?? 0}%` }}
            />
          ) : (
            <div className="studio-progress-indeterminate h-full w-2/5 rounded-full bg-[var(--md-sys-color-primary)]" />
          )}
        </div>
        <div className="truncate font-mono text-[11px] tabular-nums text-[var(--studio-text-secondary)]">
          {metaText}
        </div>
      </button>
    </div>
  );
}


function WaitingBeacon({isSettling, liveCount, openUpdateDialog, version}: {
  isSettling: boolean;
  liveCount: number;
  openUpdateDialog: () => void;
  version: string;
}) {
  const { s } = useTranslation();
  const waitingText = isSettling
    ? s.updateBeaconSettling
    : s.updateBeaconWaitingIdle.replace('$count', String(Math.max(1, liveCount)));

  return (
    <div className="w-full mb-2 studio-beacon-enter" data-app-region="no-drag" style={noDragStyle}>
      <button
        type="button"
        onClick={openUpdateDialog}
        className="studio-badge-warning flex w-full flex-col gap-1.5 rounded-xl border px-2.5 py-2.5 text-left transition-colors duration-150 hover:border-[var(--studio-status-warning)] cursor-pointer active:scale-[0.99]"
      >
        <div className="flex items-center gap-1.5 min-w-0 text-xs font-bold leading-tight">
          <Clock size={14} strokeWidth={2.1} className="shrink-0" />
          <span className="truncate font-mono tabular-nums">
            {s.updateBeaconReady.replace('$version', version)}
          </span>
        </div>
        <div className="flex items-center justify-between gap-1 text-[11px] font-medium">
          <span className="truncate">{waitingText}</span>
          <ChevronRight size={13} className="shrink-0 opacity-80" />
        </div>
      </button>
    </div>
  );
}


function ReadyBeacon({installing, canAutoInstall, canInstall, pulsing, openUpdateDialog, version, handleReadyPrimaryClick}: {
  installing: boolean;
  canAutoInstall: boolean;
  canInstall: boolean;
  pulsing: boolean;
  openUpdateDialog: () => void;
  version: string;
  handleReadyPrimaryClick: () => Promise<void>;
}) {
  const { s } = useTranslation();
  const actionLabel = installing
    ? s.updateDialogInstalling
    : canAutoInstall
      ? s.updateDialogAutoInstall
      : canInstall
        ? s.updateDialogInstallNow
        : s.updateBeaconReview;

  return (
    <div className="w-full mb-2 studio-beacon-enter" data-app-region="no-drag" style={noDragStyle}>
      <div
        className={`flex w-full flex-col gap-2 rounded-xl border px-2.5 py-2.5 transition-all duration-200 ${
          pulsing ? 'studio-beacon-ready-pulse' : ''
        }`}
        style={{
          backgroundColor: 'var(--md-sys-color-surface-container-high)',
          borderColor: 'color-mix(in srgb, var(--md-sys-color-primary) 45%, transparent)',
        }}
      >
        <button
          type="button"
          onClick={openUpdateDialog}
          className="flex min-w-0 items-center justify-between gap-1 text-left cursor-pointer group"
        >
          <span className="flex min-w-0 items-center gap-1.5 text-xs font-bold text-[var(--studio-text-primary)] leading-tight">
            <CheckCircle2
              size={14}
              strokeWidth={2.2}
              className="shrink-0 text-[var(--studio-status-success)]"
            />
            <span className="truncate font-mono tabular-nums">
              {s.updateBeaconReady.replace('$version', version)}
            </span>
          </span>
          <ChevronRight
            size={13}
            className="shrink-0 text-[var(--studio-text-muted)] group-hover:text-[var(--studio-text-accent)]"
          />
        </button>

        <button
          type="button"
          disabled={installing}
          onClick={() => void handleReadyPrimaryClick()}
          className="flex h-[30px] w-full items-center justify-center gap-1.5 rounded-lg bg-[var(--md-sys-color-primary)] px-2 text-xs font-semibold text-[var(--md-sys-color-on-primary)] transition-[filter,transform] duration-150 hover:brightness-105 active:scale-[0.98] disabled:cursor-not-allowed disabled:opacity-60 cursor-pointer"
        >
          <RotateCw size={13} strokeWidth={2.2} className={installing ? 'animate-spin shrink-0' : 'shrink-0'} />
          <span className="truncate">{actionLabel}</span>
        </button>
      </div>
    </div>
  );
}


function FailedBeacon({openUpdateDialog, canDownload, startingDownload, startDownload}: {
  openUpdateDialog: () => void;
  canDownload: boolean;
  startingDownload: boolean;
  startDownload: () => Promise<void>;
}) {
  const { s } = useTranslation();
  return (
    <div className="w-full mb-2 studio-beacon-enter" data-app-region="no-drag" style={noDragStyle}>
      <div className="studio-badge-error flex w-full flex-col gap-2 rounded-xl border px-2.5 py-2.5">
        <button
          type="button"
          onClick={openUpdateDialog}
          className="flex min-w-0 items-center justify-between gap-1 text-left cursor-pointer"
        >
          <span className="flex min-w-0 items-center gap-1.5 text-xs font-bold leading-tight">
            <CircleAlert size={14} strokeWidth={2.1} className="shrink-0" />
            <span className="truncate">{s.updateBeaconFailed}</span>
          </span>
          <ChevronRight size={13} className="shrink-0 opacity-80" />
        </button>

        <button
          type="button"
          disabled={canDownload && startingDownload}
          onClick={() => (canDownload ? void startDownload() : openUpdateDialog())}
          className="flex h-[30px] w-full items-center justify-center rounded-lg border border-[var(--studio-badge-error-border)] bg-[var(--md-sys-color-surface-container-high)] px-2 text-xs font-semibold text-[var(--studio-badge-error-fg)] transition-colors duration-150 hover:bg-[var(--studio-status-error-container)] active:scale-[0.98] disabled:cursor-not-allowed disabled:opacity-60 cursor-pointer"
        >
          <span className="truncate">
            {canDownload ? s.updateDialogRetryDownload : s.updateBeaconReview}
          </span>
        </button>
      </div>
    </div>
  );
}


function AvailableBeacon({activeRelease, enforcement, version, setBeaconMinimized, openUpdateDialog}: {
  activeRelease: UpdateCheckResult;
  enforcement: UpdateEnforcementLevel;
  version: string;
  setBeaconMinimized: (minimized: boolean) => void;
  openUpdateDialog: () => void;
}) {
  const { s } = useTranslation();
  const isRequired = enforcement === 'required';
  const isRecommended = enforcement === 'recommended';
  const cardTone = isRequired
    ? 'studio-badge-error'
    : isRecommended
      ? 'studio-badge-warning'
      : 'studio-badge-active';
  const titleText = isRequired
    ? s.updateBeaconRequiredTitle
    : isRecommended
      ? s.updateBeaconRecommendedTitle
      : s.updateBeaconTitle;
  const metaLine =
    typeof activeRelease.asset_size === 'number' && activeRelease.asset_size > 0
      ? `v${version} · ${formatBytes(activeRelease.asset_size)}`
      : `v${version}`;

  return (
    <div className="w-full mb-2 studio-beacon-enter" data-app-region="no-drag" style={noDragStyle}>
      <div className={`${cardTone} flex w-full flex-col gap-2 rounded-xl border px-2.5 py-2.5`}>
        <div className="flex items-center justify-between gap-1 min-w-0">
          <span className="flex min-w-0 items-center gap-1.5 text-xs font-bold leading-tight">
            {isRequired ? <AlertTriangle size={14} strokeWidth={2.1} className="shrink-0" /> : <ArrowUpCircle size={14} strokeWidth={2.1} className="shrink-0" />}
            <span className="truncate">{titleText}</span>
          </span>
          {!isRequired && (
            <StudioTooltip text={s.updateBeaconCollapseTooltip} position="above">
              <button
                type="button"
                onClick={() => setBeaconMinimized(true)}
                aria-label={s.updateBeaconCollapseTooltip}
                className="flex h-[22px] w-[22px] shrink-0 items-center justify-center rounded-md opacity-70 transition-opacity hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_14%,transparent)] hover:opacity-100 cursor-pointer"
              >
                <ChevronDown size={14} />
              </button>
            </StudioTooltip>
          )}
        </div>

        <div className="truncate font-mono text-[11px] tabular-nums text-[var(--studio-text-secondary)]">
          {metaLine}
        </div>

        <button
          type="button"
          onClick={openUpdateDialog}
          className="flex h-[30px] w-full items-center justify-center rounded-lg border border-current/25 bg-[var(--md-sys-color-surface-container-high)] px-2 text-xs font-semibold transition-colors duration-150 hover:border-current active:scale-[0.98] cursor-pointer"
        >
          <span className="truncate">{s.updateBeaconReview}</span>
        </button>
      </div>
    </div>
  );
}
