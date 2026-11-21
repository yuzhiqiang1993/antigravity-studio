import React, { useEffect, useMemo, useState } from 'react';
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
import type { UpdateCheckResult, UpdateDownloadState } from '../types/ipc';
import { StudioApi } from '../ipc/bindings';
import { useTranslation } from '../i18n';
import { notify } from '../stores/useNotificationStore';
import { useUpdateStore } from '../stores/useUpdateStore';
import { useStableInFlightGuard } from '../hooks/useStableInFlightGuard';
import { StudioDialogScaffold } from './StudioDialogScaffold';
import { StudioButton } from './StudioButton';
import { UpdateChangelog } from './UpdateChangelog';
import { formatBytes } from '../utils/format';
import {
  buildUpdateMetaParts,
  formatUpdateSpeed,
  getDownloadProgressInfo,
  getUpdateAssetPresentation,

} from '../utils/updatePresentation';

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



  const installation = useUpdateInstallation(result, downloadState, asset.name, canInstall, hasActiveInFlight, liveCount);





  const startDownload = async () => {
    if (!canDownload || downloading || completed) return;
    try {
      installation.setLaunched(false);
      await StudioApi.startUpdateDownload(result.latest_version);
    } catch (err: any) {
      notify.error(err?.message || '启动下载失败');
    }
  };



  const handleBackgroundDownload = () => {
    onDismiss();
    notify.info(s.updateDialogBackgroundToast);
  };

  const openReleases = async () => {
    try {
      const url = result.release_url || (await StudioApi.getAppInfo()).releases_url;
      if (url) await StudioApi.openExternalURL(url);
    } catch (err: any) {
      notify.error(err?.message || s.commonUnknownError);
    }
  };

  return (
    <StudioDialogScaffold
      title={s.updateDialogTitle}
      icon={<ArrowUpCircle size={18} />}
      maxWidth={560}
      maxHeight="86vh"
      onDismiss={onDismiss}
      actionsClassName="justify-between border-t border-[var(--md-sys-color-outline-variant)]"
      actions={
        <>
          <div>
            {completed ? (
              <button
                type="button"
                title={asset.name || undefined}
                onClick={() => void StudioApi.showUpdateInFolder()}
                className="flex items-center gap-1.5 text-xs font-medium text-[var(--studio-text-accent)] hover:underline cursor-pointer"
              >
                <FolderOpen size={14} />
                {s.updateDialogShowInFolder}
              </button>
            ) : (
              !downloading && (
                <button
                  type="button"
                  onClick={onIgnore}
                  className="text-xs text-[var(--md-sys-color-on-surface-variant)] hover:text-[var(--studio-text-primary)] hover:underline cursor-pointer"
                >
                  {s.updateDialogIgnoreVersion}
                </button>
              )
            )}
          </div>

          <UpdatePrimaryActions {...installation} downloading={downloading} failed={failed} completed={completed}
            canDownload={canDownload} canInstall={canInstall} canAutoInstall={canAutoInstall}
            hasActiveInFlight={hasActiveInFlight} handleBackgroundDownload={handleBackgroundDownload}
            openReleases={openReleases} onDismiss={onDismiss} startDownload={startDownload} />
        </>
      }
    >
      {/* 版本对照与元信息卡片 */}
      <UpdateVersionInfo result={result} canDownload={canDownload} asset={asset} completed={completed} />

      {/* 更新内容区：结构化双语 Markdown 渲染 */}
      <UpdateChangelog notes={result.release_notes || ''} />

      {!canDownload && !downloading && (
        <p className="mt-3 text-xs leading-relaxed text-[var(--md-sys-color-on-surface-variant)]">
          {result.asset_name ? s.updateDialogMissingSignature : s.updateDialogNoCompatibleAsset}
        </p>
      )}

      {/* 状态面板：后台下载进度 / 在途护航 / 就绪提示 / 失败详情 */}
      {(downloading || failed || completed) && (
        <UpdateStatusPanel hasActiveInFlight={hasActiveInFlight} completed={completed} failed={failed}
          downloading={downloading} downloadState={downloadState} liveCount={liveCount} canAutoInstall={canAutoInstall}
          asset={asset} launched={installation.launched} openReleases={openReleases} />
      )}
    </StudioDialogScaffold>
  );
};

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


function UpdateStatusPanel({hasActiveInFlight, completed, failed, downloading, downloadState, liveCount, canAutoInstall, asset, launched, openReleases}: {
  hasActiveInFlight: boolean;
  completed: boolean;
  failed: boolean;
  downloading: boolean;

  downloadState: UpdateDownloadState;
  liveCount: number;
  canAutoInstall: boolean;
  asset: ReturnType<typeof getUpdateAssetPresentation>;
  launched: boolean;

  openReleases: () => Promise<void>;
}) {
  const { s } = useTranslation();
  const progressInfo = getDownloadProgressInfo(downloadState);
  return (
    <div
      className={`mt-3 rounded-xl border p-3 text-xs leading-relaxed ${
        hasActiveInFlight
          ? 'studio-badge-warning'
          : completed
            ? 'studio-badge-success'
            : failed
              ? 'studio-badge-error'
              : ''
      }`}
      style={
        downloading
          ? {
              borderColor: 'var(--md-sys-color-outline-variant)',
              backgroundColor:
                'color-mix(in srgb, var(--md-sys-color-surface-variant) 35%, transparent)',
            }
          : undefined
      }
    >
      {downloading && (
        <div className="space-y-2">
          <div className="flex items-center justify-between gap-2 text-xs">
            <span className="flex items-center gap-1.5 font-semibold text-[var(--studio-text-accent)]">
              <RefreshCw size={13} className="animate-spin" />
              {s.updateDialogDownloading}
            </span>
            <span className="font-mono text-[11px] tabular-nums text-[var(--md-sys-color-on-surface-variant)]">
              {progressInfo.hasTotal
                ? `${formatBytes(downloadState.bytes_downloaded)} / ${formatBytes(downloadState.total_bytes)} (${progressInfo.percent}%)`
                : formatBytes(downloadState.bytes_downloaded)}
              {' · '}
              {formatUpdateSpeed(downloadState.speed_bytes_per_sec)}
            </span>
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
          <p className="text-[11px] text-[var(--studio-text-muted)]">
            {s.updateDialogBackgroundHint}
          </p>
        </div>
      )}

      {hasActiveInFlight && (
        <div className="flex items-start gap-2 font-semibold">
          <AlertTriangle size={15} className="mt-0.5 shrink-0" />
          <span>
            {s.updateDialogInFlightWarning.replace('$count', String(Math.max(1, liveCount)))}
          </span>
        </div>
      )}

      {completed && !hasActiveInFlight && (
        <div className="flex items-start gap-2 font-medium">
          <CheckCircle2 size={15} className="mt-0.5 shrink-0" />
          <span>
            {canAutoInstall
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
            <span className="truncate">
              {s.updateDialogDownloadFailed.replace('$error', downloadState.error || '')}
            </span>
          </div>
          <button
            type="button"
            onClick={() => void openReleases()}
            className="shrink-0 underline cursor-pointer"
          >
            {s.updateDialogRestrictedOpenReleases}
          </button>
        </div>
      )}
    </div>
  );
}


function useUpdateInstallation(result: UpdateCheckResult, downloadState: UpdateDownloadState, assetName: string, canInstall: boolean, hasActiveInFlight: boolean, liveCount: number) {
  const { s } = useTranslation();
  const [launched, setLaunched] = useState(false);
  const installing = useUpdateStore((st) => st.installing);
  const setInstalling = useUpdateStore((st) => st.setInstalling);
  useEffect(() => {
    setLaunched(false);
  }, [result.latest_version, assetName, downloadState.file_path]);
  const install = async () => {
    if (!canInstall) return;
    try {
      await StudioApi.installUpdate();
      setLaunched(true);
    } catch (err: any) {
      notify.error(`启动安装失败: ${err?.message || '未知错误'}`);
    }
  };

  const quitAfterUpdate = async () => {
    try {
      await StudioApi.quitAfterUpdate();
    } catch (err: any) {
      notify.error(`退出应用失败: ${err?.message || '未知错误'}`);
    }
  };

  const executeAutoInstall = async () => {
    if (installing) return;
    setInstalling(true);
    try {
      await StudioApi.autoInstallUpdate();
      // 成功后应用会自动退出，脚本完成覆盖安装并重启
    } catch (err: any) {
      setInstalling(false);
      notify.error(`自动安装失败: ${err?.message || '未知错误'}`);
    }
  };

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
          void executeAutoInstall();
        },
      });
      return;
    }
    void executeAutoInstall();
  };
  return { installing, launched, setLaunched, install, quitAfterUpdate, handleAutoInstallClick };
}


function UpdatePrimaryActions({
  downloading, handleBackgroundDownload, canDownload, openReleases, completed, onDismiss,
  installing, canAutoInstall, handleAutoInstallClick, hasActiveInFlight, canInstall,
  launched, quitAfterUpdate, install, failed, startDownload,
}: ReturnType<typeof useUpdateInstallation> & {
  downloading: boolean; canDownload: boolean; completed: boolean; failed: boolean;
  canAutoInstall: boolean; canInstall: boolean; hasActiveInFlight: boolean;
  handleBackgroundDownload: () => void; openReleases: () => Promise<void>;
  onDismiss: () => void; startDownload: () => Promise<void>;
}) {
  const { s } = useTranslation();
  return (
    <div className="flex items-center gap-2">
      {downloading ? (
        <>
          <StudioButton variant="outlined" size="sm" onClick={() => void StudioApi.cancelUpdateDownload()}>{s.updateDialogCancelDownload}</StudioButton>
          <StudioButton variant="primary" size="sm" onClick={handleBackgroundDownload}>{s.updateDialogBackgroundDownload}</StudioButton>
        </>
      ) : !canDownload ? (
        <StudioButton variant="primary" size="sm" onClick={openReleases}>{s.updateDialogRestrictedOpenReleases}</StudioButton>
      ) : (
        <>
          <StudioButton variant="outlined" size="sm" onClick={onDismiss} disabled={completed && installing}>{s.updateDialogLater}</StudioButton>
          {completed ? (
            canAutoInstall ? (
              <StudioButton variant="primary" size="sm" loading={installing} icon={<RotateCw size={14} />}
                className={hasActiveInFlight ? 'studio-badge-warning border' : undefined} onClick={handleAutoInstallClick}>
                {installing ? s.updateDialogInstalling : hasActiveInFlight ? s.updateDialogForceAutoInstall : s.updateDialogAutoInstall}
              </StudioButton>
            ) : canInstall && (
              <StudioButton variant="primary" size="sm" icon={<Download size={14} />} onClick={launched ? quitAfterUpdate : install}>
                {launched ? s.updateDialogQuitAndInstall : s.updateDialogInstallNow}
              </StudioButton>
            )
          ) : (
            <StudioButton variant="primary" size="sm" icon={failed ? <RefreshCw size={14} /> : <Download size={14} />} onClick={startDownload}>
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
