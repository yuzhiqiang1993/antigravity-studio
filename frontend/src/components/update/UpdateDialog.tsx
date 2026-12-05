import React, { useMemo } from 'react';
import {
  AlertTriangle,
  ArrowUpCircle,
  CheckCircle2,
  CircleAlert,
  Download,
  FolderOpen,
  RefreshCw,
  RotateCw,
} from 'lucide-react';
import type { UpdateCheckResult, UpdateDownloadState } from '../../types/ipc';
import { StudioApi } from '../../ipc/bindings';
import { useTranslation } from '../../i18n';
import { notify } from '../../stores/useNotificationStore';
import { useUpdateStore } from '../../stores/useUpdateStore';
import { useStableInFlightGuard } from '../../hooks/useStableInFlightGuard';
import { StudioDialogScaffold } from '../ui/StudioDialogScaffold';
import { StudioButton } from '../ui/StudioButton';
import { UpdateChangelog } from './UpdateChangelog';
import { formatBytes } from '../../utils/format';
import {
  buildUpdateMetaParts,
  formatUpdateSpeed,
  getDownloadProgressInfo,
  getUpdateAssetPresentation,
  isDownloadConnecting,
} from '../../domain/update/updatePresentation';

export { getUpdateAssetPresentation };

export interface UpdateDialogProps {
  result: UpdateCheckResult;
  downloadState: UpdateDownloadState;
  onDismiss: () => void;
  onIgnore: () => void;
}

/**
 * 版本更新详情弹窗：
 * - 零锁屏后台下载：下载中可随时点遮罩、按 Esc 或点「后台下载」关闭回到工作区；
 * - 结构化双语 Markdown 变更日志；
 * - 耦合本地网关在途会话状态，有活跃请求时展示琥珀护航提示并走二次确认防误断流。
 */
export const UpdateDialog: React.FC<UpdateDialogProps> = ({
  result,
  downloadState,
  onDismiss,
  onIgnore,
}) => {
  const { s } = useTranslation();
  const { liveCount, isIdleStable } = useStableInFlightGuard();

  const status = downloadState.status;
  const downloading = status === 'downloading';
  const asset = getUpdateAssetPresentation(result, downloadState);
  const completed = status === 'completed' && asset.matchesDownload;
  const failed = status === 'failed';
  const canDownload = result.has_update && Boolean(result.download_url) && Boolean(asset.name);
  const canInstall = completed && canDownload && asset.canLaunch;
  const canAutoInstall = completed && canDownload && Boolean(result.can_auto_install);
  const hasActiveInFlight = completed && canAutoInstall && !isIdleStable;

  const startingDownload = useUpdateStore((st) => st.startingDownload);
  const cancelingDownload = useUpdateStore((st) => st.cancelingDownload);
  const startStoreDownload = useUpdateStore((st) => st.startDownload);
  const cancelStoreDownload = useUpdateStore((st) => st.cancelDownload);
  const installation = useUpdateInstallation(hasActiveInFlight, liveCount);

  const handleStartDownload = async () => {
    if (!canDownload || downloading || completed) return;
    await startStoreDownload();
  };

  const handleBackgroundDownload = () => {
    onDismiss();
    notify.info(s.updateDialogBackgroundToast);
  };

  const openReleases = async () => {
    try {
      const url = result.release_url || (await StudioApi.getAppInfo()).releases_url;
      if (url) await StudioApi.openExternalURL(url);
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : '';
      notify.error(msg || s.commonUnknownError);
    }
  };

  return (
    <StudioDialogScaffold
      title={s.updateDialogTitle}
      icon={<ArrowUpCircle size={18} />}
      maxWidth={560}
      maxHeight="86vh"
      onDismiss={installation.installing ? () => {} : onDismiss}
      disableBackdropClose={installation.installing}
      disableEscapeKey={installation.installing}
      actionsClassName="justify-between border-t border-[var(--md-sys-color-outline-variant)]"
      actions={
        <>
          <UpdateSecondaryAction
            completed={completed}
            downloading={downloading}
            installing={installation.installing}
            assetName={asset.name}
            onIgnore={onIgnore}
          />
          <UpdatePrimaryActions
            {...installation}
            downloading={downloading}
            startingDownload={startingDownload}
            cancelingDownload={cancelingDownload}
            failed={failed}
            completed={completed}
            canDownload={canDownload}
            canInstall={canInstall}
            canAutoInstall={canAutoInstall}
            hasActiveInFlight={hasActiveInFlight}
            handleBackgroundDownload={handleBackgroundDownload}
            openReleases={openReleases}
            onDismiss={onDismiss}
            startDownload={handleStartDownload}
            cancelDownload={cancelStoreDownload}
          />
        </>
      }
    >
      <UpdateVersionInfo result={result} canDownload={canDownload} asset={asset} completed={completed} />
      <UpdateChangelog notes={result.release_notes || ''} />
      {!canDownload && !downloading && (
        <p className="mt-3 text-xs leading-relaxed text-[var(--md-sys-color-on-surface-variant)]">
          {result.asset_name ? s.updateDialogMissingSignature : s.updateDialogNoCompatibleAsset}
        </p>
      )}
      {(downloading || failed || completed) && (
        <UpdateStatusPanel
          hasActiveInFlight={hasActiveInFlight}
          completed={completed}
          failed={failed}
          downloading={downloading}
          installing={installation.installing}
          autoInstallError={installation.autoInstallError}
          downloadState={downloadState}
          liveCount={liveCount}
          canAutoInstall={canAutoInstall}
          asset={asset}
          launched={installation.launched}
          openReleases={openReleases}
        />
      )}
    </StudioDialogScaffold>
  );
};

function UpdateSecondaryAction({ completed, downloading, installing, assetName, onIgnore }: {
  completed: boolean; downloading: boolean; installing: boolean; assetName: string; onIgnore: () => void;
}) {
  const { s } = useTranslation();
  return (
    <div>
      {completed ? (
        <button
          type="button"
          disabled={installing}
          title={assetName || undefined}
          onClick={() => {
            void StudioApi.showUpdateInFolder().catch((err: unknown) => {
              const msg = err instanceof Error ? err.message : '';
              notify.error(msg || s.commonUnknownError);
            });
          }}
          className="flex items-center gap-1.5 text-xs font-medium text-[var(--studio-text-accent)] hover:underline disabled:opacity-40 disabled:cursor-not-allowed cursor-pointer"
        >
          <FolderOpen size={14} />
          {s.updateDialogShowInFolder}
        </button>
      ) : !downloading && (
        <button
          type="button"
          onClick={onIgnore}
          className="text-xs text-[var(--md-sys-color-on-surface-variant)] hover:text-[var(--studio-text-primary)] hover:underline cursor-pointer"
        >
          {s.updateDialogIgnoreVersion}
        </button>
      )}
    </div>
  );
}

function UpdateVersionInfo({ result, canDownload, asset, completed }: {
  result: UpdateCheckResult;
  canDownload: boolean;
  asset: ReturnType<typeof getUpdateAssetPresentation>;
  completed: boolean;
}) {
  const { s } = useTranslation();
  const signatureLabel = !canDownload
    ? null
    : completed
      ? s.updateDialogSignatureVerified
      : s.updateDialogSignatureSupported;
  const metaParts = useMemo(
    () =>
      buildUpdateMetaParts({
        publishedAt: result.published_at,
        assetSize: result.asset_size,
        signatureLabel,
      }),
    [result.published_at, result.asset_size, signatureLabel],
  );
  return (
    <div
      className="mt-1 rounded-xl border p-3.5"
      style={{
        borderColor: 'var(--md-sys-color-outline-variant)',
        backgroundColor: 'var(--md-sys-color-surface-container)',
      }}
    >
      <div className="flex items-center justify-between gap-4">
        <div>
          <div className="text-[11px] text-[var(--md-sys-color-on-surface-variant)]">
            {s.updateDialogCurrentVersion}
          </div>
          <div className="mt-0.5 font-mono text-base font-bold tabular-nums">
            v{result.current_version}
          </div>
        </div>
        <div className="font-bold text-[var(--studio-text-accent)]">→</div>
        <div className="text-right">
          <div className="text-[11px] font-semibold text-[var(--studio-text-accent)]">
            {s.updateDialogLatestVersion}
          </div>
          <div className="mt-0.5 font-mono text-base font-bold tabular-nums text-[var(--studio-text-accent)]">
            v{result.latest_version}
          </div>
        </div>
      </div>

      {metaParts.length > 0 && (
        <div
          title={asset.name || undefined}
          className="mt-2.5 flex flex-wrap items-center gap-x-2 gap-y-1 border-t pt-2.5 font-mono text-[11px] tabular-nums text-[var(--studio-text-tertiary)]"
          style={{
            borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 55%, transparent)',
          }}
        >
          {metaParts.map((part, idx) => (
            <React.Fragment key={`${part}-${idx}`}>
              {idx > 0 && <span aria-hidden="true">·</span>}
              <span
                className={
                  completed && part === s.updateDialogSignatureVerified
                    ? 'font-semibold text-[var(--studio-text-success)]'
                    : undefined
                }
              >
                {part}
              </span>
            </React.Fragment>
          ))}
        </div>
      )}
    </div>
  );
}


function UpdateDownloadingStatus({ downloadState }: { downloadState: UpdateDownloadState }) {
  const { s } = useTranslation();
  const progressInfo = getDownloadProgressInfo(downloadState);
  const connecting = isDownloadConnecting(downloadState);
  return (
    <div className="space-y-2">
      <div className="flex items-center justify-between gap-2 text-xs">
        <span className="flex items-center gap-1.5 font-semibold text-[var(--studio-text-accent)]">
          <RefreshCw size={13} className="animate-spin" />
          {connecting ? s.updateDialogConnecting : s.updateDialogDownloading}
        </span>
        {!connecting && (
          <span className="font-mono text-[11px] tabular-nums text-[var(--md-sys-color-on-surface-variant)]">
            {progressInfo.hasTotal
              ? `${formatBytes(downloadState.bytes_downloaded)} / ${formatBytes(downloadState.total_bytes)} (${progressInfo.percent}%)`
              : formatBytes(downloadState.bytes_downloaded)}
            {' · '}
            {formatUpdateSpeed(downloadState.speed_bytes_per_sec)}
          </span>
        )}
      </div>
      <div className="h-1.5 overflow-hidden rounded-full bg-[var(--md-sys-color-surface-variant)]">
        {progressInfo.hasTotal ? (
          <div
            className="h-full rounded-full bg-[var(--md-sys-color-primary)] transition-[width] duration-200"
            style={{ width: `${progressInfo.percent ?? 0}%` }}
          />
        ) : (
          <div className="studio-progress-indeterminate h-full w-2/5 rounded-full bg-[var(--md-sys-color-primary)]" />
        )}
      </div>
      <p className="text-[11px] text-[var(--studio-text-muted)]">{s.updateDialogBackgroundHint}</p>
    </div>
  );
}

interface UpdateStatusPanelProps {
  hasActiveInFlight: boolean;
  completed: boolean;
  failed: boolean;
  downloading: boolean;
  installing: boolean;
  autoInstallError: string | null;
  downloadState: UpdateDownloadState;
  liveCount: number;
  canAutoInstall: boolean;
  asset: ReturnType<typeof getUpdateAssetPresentation>;
  launched: boolean;
  openReleases: () => Promise<void>;
}

function UpdateStatusPanel(props: UpdateStatusPanelProps) {
  const { hasActiveInFlight, completed, failed, downloading, installing, autoInstallError, downloadState, liveCount, canAutoInstall, asset, launched, openReleases } = props;
  const { s } = useTranslation();
  const showAutoInstallFallback = completed && canAutoInstall && Boolean(autoInstallError) && !installing;
  const toneClass = installing
    ? 'studio-badge-active'
    : showAutoInstallFallback || failed
      ? 'studio-badge-error'
      : hasActiveInFlight
        ? 'studio-badge-warning'
        : completed
          ? 'studio-badge-success'
          : '';

  return (
    <div
      className={`mt-3 rounded-xl border p-3 text-xs leading-relaxed ${toneClass}`}
      style={
        downloading
          ? { borderColor: 'var(--md-sys-color-outline-variant)', backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 35%, transparent)' }
          : undefined
      }
    >
      {downloading && <UpdateDownloadingStatus downloadState={downloadState} />}
      {completed && installing && (
        <div className="flex items-center gap-2 font-semibold">
          <RefreshCw size={14} className="shrink-0 animate-spin" />
          <span>{s.updateDialogInstallingHint}</span>
        </div>
      )}
      {showAutoInstallFallback && (
        <div className="flex items-start gap-2 font-medium">
          <CircleAlert size={15} className="mt-0.5 shrink-0" />
          <span>{s.updateDialogAutoInstallFallbackHint.replace('$error', autoInstallError || '')}</span>
        </div>
      )}
      {!installing && !showAutoInstallFallback && hasActiveInFlight && (
        <div className="flex items-start gap-2 font-semibold">
          <AlertTriangle size={15} className="mt-0.5 shrink-0" />
          <span>{s.updateDialogInFlightWarning.replace('$count', String(Math.max(1, liveCount)))}</span>
        </div>
      )}
      {completed && !installing && !showAutoInstallFallback && !hasActiveInFlight && (
        <div className="flex items-start gap-2 font-medium">
          <CheckCircle2 size={15} className="mt-0.5 shrink-0" />
          <span>
            {canAutoInstall && !launched
              ? s.updateDialogAutoInstallReady
              : asset.canLaunch && !launched
                ? s.updateDialogPackageReady
                : installGuide(asset, s)}
          </span>
        </div>
      )}
      {failed && (
        <div className="flex items-center justify-between gap-3 font-medium">
          <div className="flex min-w-0 items-center gap-2">
            <CircleAlert size={15} className="shrink-0" />
            <span className="truncate">{s.updateDialogDownloadFailed.replace('$error', downloadState.error || '')}</span>
          </div>
          <button type="button" onClick={() => void openReleases()} className="shrink-0 underline cursor-pointer">
            {s.updateDialogRestrictedOpenReleases}
          </button>
        </div>
      )}
    </div>
  );
}

function useUpdateInstallation(hasActiveInFlight: boolean, liveCount: number) {
  const { s } = useTranslation();
  const installing = useUpdateStore((st) => st.installing);
  const launchingInstaller = useUpdateStore((st) => st.launchingInstaller);
  const quittingForUpdate = useUpdateStore((st) => st.quittingForUpdate);
  const launched = useUpdateStore((st) => st.installerLaunched);
  const autoInstallError = useUpdateStore((st) => st.autoInstallError);
  const autoInstall = useUpdateStore((st) => st.autoInstall);
  const launchInstaller = useUpdateStore((st) => st.launchInstaller);
  const quitAfterUpdate = useUpdateStore((st) => st.quitAfterUpdate);

  const handleAutoInstallClick = () => {
    if (installing) return;
    if (hasActiveInFlight) {
      const displayCount = Math.max(1, liveCount);
      notify.confirm({
        title: s.updateDialogForceRestartTitle,
        message: s.updateDialogForceRestartMessage.replace('$count', String(displayCount)),
        confirmLabel: s.updateDialogForceRestartConfirm,
        cancelLabel: s.updateDialogForceRestartCancel,
        isDestructive: true,
        onConfirm: () => {
          void autoInstall();
        },
      });
      return;
    }
    void autoInstall();
  };

  return {
    installing,
    launchingInstaller,
    quittingForUpdate,
    launched,
    autoInstallError,
    install: launchInstaller,
    quitAfterUpdate,
    handleAutoInstallClick,
  };
}

type UpdatePrimaryActionsProps = ReturnType<typeof useUpdateInstallation> & {
  downloading: boolean;
  startingDownload: boolean;
  cancelingDownload: boolean;
  canDownload: boolean;
  completed: boolean;
  failed: boolean;
  canAutoInstall: boolean;
  canInstall: boolean;
  hasActiveInFlight: boolean;
  handleBackgroundDownload: () => void;
  openReleases: () => Promise<void>;
  onDismiss: () => void;
  startDownload: () => Promise<void>;
  cancelDownload: () => Promise<void>;
};

function UpdateCompletedActions(props: Pick<UpdatePrimaryActionsProps,
  'canAutoInstall' | 'canInstall' | 'autoInstallError' | 'installing' | 'launchingInstaller' | 'quittingForUpdate' | 'launched' | 'hasActiveInFlight' | 'install' | 'quitAfterUpdate' | 'handleAutoInstallClick'
>) {
  const { s } = useTranslation();
  const { canAutoInstall, canInstall, autoInstallError, installing, launchingInstaller, quittingForUpdate, launched, hasActiveInFlight, install, quitAfterUpdate, handleAutoInstallClick } = props;
  if (canAutoInstall) {
    const showManualFallback = canInstall && Boolean(autoInstallError) && !installing;
    return (
      <>
        {showManualFallback && (
          <StudioButton variant="tonal" size="sm" loading={launchingInstaller} icon={<Download size={14} />} onClick={() => void install()}>
            {s.updateDialogInstallNow}
          </StudioButton>
        )}
        {launched ? (
          <StudioButton variant="primary" size="sm" loading={quittingForUpdate} icon={<RotateCw size={14} />} onClick={() => void quitAfterUpdate()}>
            {s.updateDialogQuitAndInstall}
          </StudioButton>
        ) : (
          <StudioButton variant="primary" size="sm" loading={installing} icon={<RotateCw size={14} />}
            className={hasActiveInFlight ? 'studio-badge-warning border' : undefined} onClick={handleAutoInstallClick}>
            {installing ? s.updateDialogInstalling : hasActiveInFlight ? s.updateDialogForceAutoInstall : s.updateDialogAutoInstall}
          </StudioButton>
        )}
      </>
    );
  }
  if (!canInstall) return null;
  return (
    <StudioButton variant="primary" size="sm" loading={launched ? quittingForUpdate : launchingInstaller}
      icon={<Download size={14} />} onClick={() => void (launched ? quitAfterUpdate() : install())}>
      {launched ? s.updateDialogQuitAndInstall : s.updateDialogInstallNow}
    </StudioButton>
  );
}

function UpdatePrimaryActions(props: UpdatePrimaryActionsProps) {
  const { s } = useTranslation();
  const { downloading, startingDownload, cancelingDownload, handleBackgroundDownload, canDownload, openReleases, completed, onDismiss, installing, failed, startDownload, cancelDownload } = props;
  return (
    <div className="flex items-center gap-2">
      {downloading ? (
        <>
          <StudioButton variant="outlined" size="sm" loading={cancelingDownload} onClick={() => void cancelDownload()}>
            {s.updateDialogCancelDownload}
          </StudioButton>
          <StudioButton variant="primary" size="sm" onClick={handleBackgroundDownload}>
            {s.updateDialogBackgroundDownload}
          </StudioButton>
        </>
      ) : !canDownload ? (
        <StudioButton variant="primary" size="sm" onClick={openReleases}>{s.updateDialogRestrictedOpenReleases}</StudioButton>
      ) : (
        <>
          <StudioButton variant="outlined" size="sm" onClick={onDismiss} disabled={completed && installing}>{s.updateDialogLater}</StudioButton>
          {completed ? (
            <UpdateCompletedActions {...props} />
          ) : (
            <StudioButton variant="primary" size="sm" loading={startingDownload} icon={failed ? <RefreshCw size={14} /> : <Download size={14} />} onClick={() => void startDownload()}>
              {failed ? s.updateDialogRetryDownload : s.updateDialogDownloadNow}
            </StudioButton>
          )}
        </>
      )}
    </div>
  );
}

function installGuide(asset: ReturnType<typeof getUpdateAssetPresentation>, s: ReturnType<typeof useTranslation>['s']) {
  if (asset.format === 'dmg' && asset.canLaunch) return s.updateDialogMacDmgGuide;
  if (asset.format === 'exe' && asset.canLaunch) return s.updateDialogWindowsGuide;
  if (asset.format === 'deb') return s.updateDialogDebGuide;
  if (asset.format === 'tar.gz') return s.updateDialogArchiveGuide;
  return s.updateDialogManualGuide;
}
