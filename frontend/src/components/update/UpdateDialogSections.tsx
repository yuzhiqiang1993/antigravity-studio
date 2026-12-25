import React, { useMemo } from 'react';
import {
  AlertTriangle,
  CheckCircle2,
  CircleAlert,
  ExternalLink,
  FolderOpen,
  Power,
  RefreshCw,
} from 'lucide-react';
import type { UpdateCheckResult, UpdateDownloadState } from '../../types/ipc';
import { StudioApi } from '../../ipc/bindings';
import { useTranslation } from '../../i18n';
import { notify } from '../../stores/useNotificationStore';
import { formatBytes } from '../../utils/format';
import {
  buildUpdateMetaParts,
  formatUpdateSpeed,
  getDownloadProgressInfo,
  getUpdateAssetPresentation,
  isDownloadConnecting,
  resolveUpdatePolicyNotice,
  type UpdateEnforcementLevel,
} from '../../domain/update/updatePresentation';

export function UpdatePolicyBanner({
  result,
  enforcement,
}: {
  result: UpdateCheckResult;
  enforcement: UpdateEnforcementLevel;
}) {
  const { s, language } = useTranslation();
  if (enforcement === 'none') return null;

  const isRequired = enforcement === 'required';
  const minVersion = isRequired
    ? result.min_supported_version || result.latest_version
    : result.min_recommended_version || result.latest_version;
  const baseHint = (isRequired ? s.updateDialogRequiredHint : s.updateDialogRecommendedHint).replace(
    '$minVersion',
    minVersion,
  );
  const customNotice = resolveUpdatePolicyNotice(result, language);

  return (
    <div
      className={`mt-1 mb-3 flex items-start gap-2.5 rounded-xl border p-3 text-xs leading-relaxed ${
        isRequired ? 'studio-badge-error' : 'studio-badge-warning'
      }`}
    >
      <AlertTriangle size={15} className="mt-0.5 shrink-0" />
      <div className="min-w-0 space-y-1">
        <div className="font-semibold">{baseHint}</div>
        {customNotice && <p className="opacity-90 whitespace-pre-wrap break-words">{customNotice}</p>}
      </div>
    </div>
  );
}

export function UpdateSecondaryAction({
  completed,
  downloading,
  installing,
  quittingForUpdate,
  assetName,
  enforcement,
  onIgnore,
  openReleases,
  quitAfterUpdate,
}: {
  completed: boolean;
  downloading: boolean;
  installing: boolean;
  quittingForUpdate: boolean;
  assetName: string;
  enforcement: UpdateEnforcementLevel;
  onIgnore: () => void;
  openReleases: () => Promise<void>;
  quitAfterUpdate: () => Promise<void>;
}) {
  const { s } = useTranslation();
  const isRequired = enforcement === 'required';

  return (
    <div className="flex flex-wrap items-center gap-3">
      {completed && (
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
      )}

      {isRequired ? (
        <>
          <button
            type="button"
            disabled={installing}
            onClick={() => void openReleases()}
            className="flex items-center gap-1 text-xs font-medium text-[var(--md-sys-color-on-surface-variant)] hover:text-[var(--studio-text-primary)] hover:underline disabled:opacity-40 cursor-pointer"
          >
            <ExternalLink size={13} />
            {s.updateDialogRestrictedOpenReleases}
          </button>
          <button
            type="button"
            disabled={installing || quittingForUpdate}
            onClick={() => void quitAfterUpdate()}
            className="flex items-center gap-1 text-xs text-[var(--md-sys-color-on-surface-variant)] hover:text-[var(--studio-status-error)] hover:underline disabled:opacity-40 cursor-pointer"
          >
            <Power size={13} />
            {s.updateDialogQuitApp}
          </button>
        </>
      ) : (
        enforcement === 'none' &&
        !completed &&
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
  );
}

export function UpdateVersionInfo({
  result,
  canDownload,
  asset,
  completed,
}: {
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

function UpdateDownloadingStatus({
  downloadState,
  isRequired,
}: {
  downloadState: UpdateDownloadState;
  isRequired: boolean;
}) {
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
      {!isRequired && (
        <p className="text-[11px] text-[var(--studio-text-muted)]">{s.updateDialogBackgroundHint}</p>
      )}
    </div>
  );
}

export interface UpdateStatusPanelProps {
  hasActiveInFlight: boolean;
  completed: boolean;
  failed: boolean;
  downloading: boolean;
  installing: boolean;
  isRequired: boolean;
  autoInstallError: string | null;
  downloadState: UpdateDownloadState;
  liveCount: number;
  canAutoInstall: boolean;
  asset: ReturnType<typeof getUpdateAssetPresentation>;
  launched: boolean;
  openReleases: () => Promise<void>;
}

export function UpdateStatusPanel(props: UpdateStatusPanelProps) {
  const {
    hasActiveInFlight,
    completed,
    failed,
    downloading,
    installing,
    isRequired,
    autoInstallError,
    downloadState,
    liveCount,
    canAutoInstall,
    asset,
    launched,
    openReleases,
  } = props;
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
          ? {
              borderColor: 'var(--md-sys-color-outline-variant)',
              backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 35%, transparent)',
            }
          : undefined
      }
    >
      {downloading && <UpdateDownloadingStatus downloadState={downloadState} isRequired={isRequired} />}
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

function installGuide(
  asset: ReturnType<typeof getUpdateAssetPresentation>,
  s: ReturnType<typeof useTranslation>['s'],
) {
  if (asset.format === 'dmg' && asset.canLaunch) return s.updateDialogMacDmgGuide;
  if (asset.format === 'exe' && asset.canLaunch) return s.updateDialogWindowsGuide;
  if (asset.format === 'deb') return s.updateDialogDebGuide;
  if (asset.format === 'tar.gz') return s.updateDialogArchiveGuide;
  return s.updateDialogManualGuide;
}
