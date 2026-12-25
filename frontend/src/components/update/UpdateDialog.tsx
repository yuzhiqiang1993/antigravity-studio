import React from 'react';
import {
  AlertTriangle,
  ArrowUpCircle,
  Download,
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
import {
  UpdatePolicyBanner,
  UpdateSecondaryAction,
  UpdateStatusPanel,
  UpdateVersionInfo,
} from './UpdateDialogSections';
import {
  getUpdateEnforcement,
  updateAvailability,
} from '../../domain/update/updatePresentation';

interface UpdateDialogProps {
  result: UpdateCheckResult;
  downloadState: UpdateDownloadState;
  onDismiss: () => void;
  onIgnore: () => void;
}

/** 强制更新遮罩层级：高于普通弹窗与新手引导，低于确认弹窗(9998)与提示条(9999)。 */
const REQUIRED_UPDATE_DIALOG_Z_INDEX = 9995;

/**
 * 版本更新详情弹窗：
 * - 普通/建议更新支持零锁屏后台下载与稍后提醒；
 * - 命中已签名强制更新策略（required）时锁定关闭入口，但保留手动下载、退出与在途护航逃生线；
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

  const enforcement = getUpdateEnforcement(result);
  const isRequired = enforcement === 'required';
  const availability = updateAvailability(result, downloadState);
  const { asset, downloading, completed, failed, canDownload, canAutoInstall } = availability;
  const hasActiveInFlight = canAutoInstall && !isIdleStable;
  const installation = useUpdateInstallation(hasActiveInFlight, liveCount);
  const lockDismiss = isRequired || installation.installing;
  const dialogTitle = isRequired
    ? s.updateDialogRequiredTitle
    : enforcement === 'recommended'
      ? s.updateDialogRecommendedTitle
      : s.updateDialogTitle;
  const openReleases = () => openReleasesPage(result.release_url, s.commonUnknownError);

  return (
    <StudioDialogScaffold
      title={dialogTitle}
      icon={
        isRequired ? (
          <AlertTriangle size={18} className="text-[var(--studio-status-error)]" />
        ) : (
          <ArrowUpCircle size={18} />
        )
      }
      maxWidth={560}
      maxHeight="86vh"
      onDismiss={lockDismiss ? () => {} : onDismiss}
      disableBackdropClose={lockDismiss}
      disableEscapeKey={lockDismiss}
      hideCloseButton={lockDismiss}
      zIndex={isRequired ? REQUIRED_UPDATE_DIALOG_Z_INDEX : undefined}
      actionsClassName="justify-between border-t border-[var(--md-sys-color-outline-variant)]"
      actions={
        <UpdateDialogFooter
          installation={installation}
          availability={availability}
          enforcement={enforcement}
          hasActiveInFlight={hasActiveInFlight}
          openReleases={openReleases}
          onDismiss={onDismiss}
          onIgnore={onIgnore}
        />
      }
    >
      <UpdatePolicyBanner result={result} enforcement={enforcement} />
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
          isRequired={isRequired}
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

function UpdateDialogFooter({
  installation,
  availability,
  enforcement,
  hasActiveInFlight,
  openReleases,
  onDismiss,
  onIgnore,
}: {
  installation: ReturnType<typeof useUpdateInstallation>;
  availability: ReturnType<typeof updateAvailability>;
  enforcement: ReturnType<typeof getUpdateEnforcement>;
  hasActiveInFlight: boolean;
  openReleases: () => Promise<void>;
  onDismiss: () => void;
  onIgnore: () => void;
}) {
  const { s } = useTranslation();
  const startingDownload = useUpdateStore((st) => st.startingDownload);
  const cancelingDownload = useUpdateStore((st) => st.cancelingDownload);
  const startStoreDownload = useUpdateStore((st) => st.startDownload);
  const cancelDownload = useUpdateStore((st) => st.cancelDownload);
  const isRequired = enforcement === 'required';
  const { asset, downloading, completed, failed, canDownload, canInstall, canAutoInstall } = availability;

  const startDownload = async () => {
    if (!canDownload || downloading || completed) return;
    await startStoreDownload();
  };
  const handleBackgroundDownload = () => {
    if (isRequired) return;
    onDismiss();
    notify.info(s.updateDialogBackgroundToast);
  };

  return (
    <>
      <UpdateSecondaryAction
        completed={completed}
        downloading={downloading}
        installing={installation.installing}
        quittingForUpdate={installation.quittingForUpdate}
        assetName={asset.name}
        enforcement={enforcement}
        onIgnore={onIgnore}
        openReleases={openReleases}
        quitAfterUpdate={installation.quitAfterUpdate}
      />
      <UpdatePrimaryActions
        {...installation}
        isRequired={isRequired}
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
        startDownload={startDownload}
        cancelDownload={cancelDownload}
      />
    </>
  );
}

async function openReleasesPage(releaseURL: string | undefined, fallbackError: string) {
  try {
    const url = releaseURL || (await StudioApi.getAppInfo()).releases_url;
    if (url) await StudioApi.openExternalURL(url);
  } catch (err: unknown) {
    const msg = err instanceof Error ? err.message : '';
    notify.error(msg || fallbackError);
  }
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
  isRequired: boolean;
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

function UpdateCompletedActions(
  props: Pick<
    UpdatePrimaryActionsProps,
    | 'canAutoInstall'
    | 'canInstall'
    | 'autoInstallError'
    | 'installing'
    | 'launchingInstaller'
    | 'quittingForUpdate'
    | 'launched'
    | 'hasActiveInFlight'
    | 'install'
    | 'quitAfterUpdate'
    | 'handleAutoInstallClick'
  >,
) {
  const { s } = useTranslation();
  const {
    canAutoInstall,
    canInstall,
    autoInstallError,
    installing,
    launchingInstaller,
    quittingForUpdate,
    launched,
    hasActiveInFlight,
    install,
    quitAfterUpdate,
    handleAutoInstallClick,
  } = props;
  if (canAutoInstall) {
    const showManualFallback = canInstall && Boolean(autoInstallError) && !installing;
    return (
      <>
        {showManualFallback && (
          <StudioButton
            variant="tonal"
            size="sm"
            loading={launchingInstaller}
            icon={<Download size={14} />}
            onClick={() => void install()}
          >
            {s.updateDialogInstallNow}
          </StudioButton>
        )}
        {launched ? (
          <StudioButton
            variant="primary"
            size="sm"
            loading={quittingForUpdate}
            icon={<RotateCw size={14} />}
            onClick={() => void quitAfterUpdate()}
          >
            {s.updateDialogQuitAndInstall}
          </StudioButton>
        ) : (
          <StudioButton
            variant="primary"
            size="sm"
            loading={installing}
            icon={<RotateCw size={14} />}
            className={hasActiveInFlight ? 'studio-badge-warning border' : undefined}
            onClick={handleAutoInstallClick}
          >
            {installing
              ? s.updateDialogInstalling
              : hasActiveInFlight
                ? s.updateDialogForceAutoInstall
                : s.updateDialogAutoInstall}
          </StudioButton>
        )}
      </>
    );
  }
  if (!canInstall) return null;
  return (
    <StudioButton
      variant="primary"
      size="sm"
      loading={launched ? quittingForUpdate : launchingInstaller}
      icon={<Download size={14} />}
      onClick={() => void (launched ? quitAfterUpdate() : install())}
    >
      {launched ? s.updateDialogQuitAndInstall : s.updateDialogInstallNow}
    </StudioButton>
  );
}

function UpdatePrimaryActions(props: UpdatePrimaryActionsProps) {
  const { s } = useTranslation();
  const {
    isRequired,
    downloading,
    startingDownload,
    cancelingDownload,
    handleBackgroundDownload,
    canDownload,
    openReleases,
    completed,
    onDismiss,
    installing,
    failed,
    startDownload,
    cancelDownload,
  } = props;
  return (
    <div className="flex items-center gap-2">
      {downloading ? (
        <>
          <StudioButton variant="outlined" size="sm" loading={cancelingDownload} onClick={() => void cancelDownload()}>
            {s.updateDialogCancelDownload}
          </StudioButton>
          {!isRequired && (
            <StudioButton variant="primary" size="sm" onClick={handleBackgroundDownload}>
              {s.updateDialogBackgroundDownload}
            </StudioButton>
          )}
        </>
      ) : !canDownload ? (
        <StudioButton variant="primary" size="sm" onClick={openReleases}>
          {s.updateDialogRestrictedOpenReleases}
        </StudioButton>
      ) : (
        <>
          {!isRequired && (
            <StudioButton variant="outlined" size="sm" onClick={onDismiss} disabled={completed && installing}>
              {s.updateDialogLater}
            </StudioButton>
          )}
          {completed ? (
            <UpdateCompletedActions {...props} />
          ) : (
            <StudioButton
              variant="primary"
              size="sm"
              loading={startingDownload}
              icon={failed ? <RefreshCw size={14} /> : <Download size={14} />}
              onClick={() => void startDownload()}
            >
              {failed ? s.updateDialogRetryDownload : s.updateDialogDownloadNow}
            </StudioButton>
          )}
        </>
      )}
    </div>
  );
}
