import React, { useEffect, useMemo, useState } from 'react';
import {
  CheckCircle2,
  CircleAlert,
  Download,
  FolderOpen,
  RefreshCw,
} from 'lucide-react';
import type { UpdateCheckResult, UpdateDownloadState } from '../../../mygo';
import { StudioApi } from '../../../ipc/bindings';
import { useTranslation } from '../../../i18n';
import { notify } from '../../../stores/useNotificationStore';
import { StudioDialogScaffold } from '../../../components/StudioDialogScaffold';

export interface UpdateDialogProps {
  result: UpdateCheckResult;
  downloadState: UpdateDownloadState;
  onDismiss: () => void;
  onIgnore: () => void;
}

/** 下载完成、安装器启动和升级完成是不同状态。 */
export const UpdateDialog: React.FC<UpdateDialogProps> = ({
  result,
  downloadState,
  onDismiss,
  onIgnore,
}) => {
  const { s } = useTranslation();
  const [launched, setLaunched] = useState(false);
  const [installing, setInstalling] = useState(false);
  const status = downloadState.status;
  const downloading = status === 'downloading';
  const asset = getUpdateAssetPresentation(result, downloadState);
  const completed = status === 'completed' && asset.matchesDownload;
  const failed = status === 'failed';
  const canDownload = result.has_update && Boolean(result.download_url) && Boolean(asset.name);
  const canInstall = completed && canDownload && asset.canLaunch;
  const canAutoInstall = completed && canDownload && Boolean(result.can_auto_install);
  const guide = asset.format === 'dmg' && asset.canLaunch ? s.updateDialogMacDmgGuide
    : asset.format === 'exe' && asset.canLaunch ? s.updateDialogWindowsGuide
    : asset.format === 'deb' ? s.updateDialogDebGuide
    : asset.format === 'tar.gz' ? s.updateDialogArchiveGuide
    : s.updateDialogManualGuide;

  useEffect(() => { setLaunched(false); }, [result.latest_version, asset.name, downloadState.file_path]);

  const changelog = useMemo(() => parseBilingualChangelog(result.release_notes || ''), [result.release_notes]);
  const [lang, setLang] = useState<'zh' | 'en'>(() =>
    navigator.language.toLowerCase().startsWith('zh') ? 'zh' : 'en',
  );
  const displayChangelog = changelog.hasBilingual
    ? (lang === 'zh' ? changelog.zh : changelog.en) || changelog.raw
    : changelog.raw;

  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape' && !downloading) onDismiss();
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [downloading, onDismiss]);

  const startDownload = async () => {
    if (!canDownload || downloading || completed) return;
    try {
      setLaunched(false);
      await StudioApi.startUpdateDownload(result.latest_version);
    } catch (err: any) {
      notify.error(err?.message || '启动下载失败');
    }
  };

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

  const autoInstall = async () => {
    setInstalling(true);
    try {
      await StudioApi.autoInstallUpdate();
      // 成功后应用会自动退出，脚本完成覆盖安装并重启
    } catch (err: any) {
      setInstalling(false);
      notify.error(`自动安装失败: ${err?.message || '未知错误'}`);
    }
  };

  const openReleases = async () => {
    try {
      const url = result.release_url || (await StudioApi.getAppInfo()).releases_url;
      if (url) await StudioApi.openExternalURL(url);
    } catch (err: any) {
      notify.error(err?.message || s.commonUnknownError);
    }
  };

  const percent = Math.round(Math.max(0, Math.min(1, downloadState.progress_ratio || 0)) * 100);
  const hasTotal = downloadState.total_bytes > 0;

  return (
    <StudioDialogScaffold
      title={s.updateDialogTitle}
      subtitle={s.updateDialogSubtitle
        .replace('$current', result.current_version)
        .replace('$latest', result.latest_version)}
      maxWidth={560}
      maxHeight="86vh"
      onDismiss={() => {
        if (!downloading) onDismiss();
      }}
      disableBackdropClose={downloading}
      disableEscapeKey={downloading}
      actionsClassName="justify-between border-t border-[var(--md-sys-color-outline-variant)] px-6 py-4"
      actions={
        <>
          <div>
            {completed ? (
              <button
                type="button"
                onClick={() => void StudioApi.showUpdateInFolder()}
                className="flex items-center gap-1.5 text-xs font-medium text-[var(--studio-text-accent)] cursor-pointer"
              >
                <FolderOpen size={14} />
                {s.updateDialogShowInFolder}
              </button>
            ) : (
              !downloading && (
                <button
                  type="button"
                  onClick={onIgnore}
                  className="text-xs text-[var(--md-sys-color-on-surface-variant)] hover:underline cursor-pointer"
                >
                  {s.updateDialogIgnoreVersion}
                </button>
              )
            )}
          </div>

          <div className="flex items-center gap-2">
            {downloading ? (
              <button
                type="button"
                onClick={() => void StudioApi.cancelUpdateDownload()}
                className="rounded-lg border px-3 py-1.5 text-xs cursor-pointer"
                style={{ borderColor: 'var(--md-sys-color-outline-variant)' }}
              >
                {s.updateDialogCancelDownload}
              </button>
            ) : !canDownload ? (
              <button
                type="button"
                onClick={() => void openReleases()}
                className="rounded-lg bg-[var(--md-sys-color-primary)] px-4 py-1.5 text-xs font-semibold text-[var(--md-sys-color-on-primary)] cursor-pointer"
              >
                {s.updateDialogRestrictedOpenReleases}
              </button>
            ) : completed ? (
              <>
                <button
                  type="button"
                  onClick={onDismiss}
                  className="rounded-lg border px-3 py-1.5 text-xs cursor-pointer"
                  style={{ borderColor: 'var(--md-sys-color-outline-variant)' }}
                  disabled={installing}
                >
                  {s.updateDialogLater}
                </button>
                {canAutoInstall ? (
                  <button
                    type="button"
                    onClick={() => void autoInstall()}
                    disabled={installing}
                    className="flex items-center gap-1.5 rounded-lg bg-[var(--md-sys-color-primary)] px-4 py-1.5 text-xs font-semibold text-[var(--md-sys-color-on-primary)] cursor-pointer disabled:opacity-60"
                  >
                    {installing ? (
                      <RefreshCw size={14} className="animate-spin" />
                    ) : (
                      <Download size={14} />
                    )}
                    {installing ? '正在安装…' : '安装并重启'}
                  </button>
                ) : canInstall ? (
                  <button
                    type="button"
                    onClick={() => void (launched ? quitAfterUpdate() : install())}
                    className="flex items-center gap-1.5 rounded-lg bg-[var(--md-sys-color-primary)] px-4 py-1.5 text-xs font-semibold text-[var(--md-sys-color-on-primary)] cursor-pointer"
                  >
                    <Download size={14} />
                    {launched ? s.updateDialogQuitAndInstall : s.updateDialogInstallNow}
                  </button>
                ) : null}
              </>
            ) : failed ? (
              <>
                <button
                  type="button"
                  onClick={onDismiss}
                  className="rounded-lg border px-3 py-1.5 text-xs cursor-pointer"
                  style={{ borderColor: 'var(--md-sys-color-outline-variant)' }}
                >
                  {s.updateDialogLater}
                </button>
                <button
                  type="button"
                  onClick={() => void startDownload()}
                  className="flex items-center gap-1.5 rounded-lg bg-[var(--md-sys-color-primary)] px-4 py-1.5 text-xs font-semibold text-[var(--md-sys-color-on-primary)] cursor-pointer"
                >
                  <RefreshCw size={14} />
                  {s.updateDialogRetryDownload}
                </button>
              </>
            ) : (
              <>
                <button
                  type="button"
                  onClick={onDismiss}
                  className="rounded-lg border px-3 py-1.5 text-xs cursor-pointer"
                  style={{ borderColor: 'var(--md-sys-color-outline-variant)' }}
                >
                  {s.updateDialogLater}
                </button>
                <button
                  type="button"
                  onClick={() => void startDownload()}
                  className="flex items-center gap-1.5 rounded-lg bg-[var(--md-sys-color-primary)] px-4 py-1.5 text-xs font-semibold text-[var(--md-sys-color-on-primary)] cursor-pointer"
                >
                  <Download size={14} />
                  {s.updateDialogDownloadNow}
                </button>
              </>
            )}
          </div>
        </>
      }
    >
      <div className="mt-1 rounded-xl border p-3.5" style={{ borderColor: 'var(--md-sys-color-outline-variant)' }}>
        <div className="flex items-center justify-between gap-4">
          <div>
            <div className="text-[11px] text-[var(--md-sys-color-on-surface-variant)]">
              {s.updateDialogCurrentVersion}
            </div>
            <div className="mt-1 font-mono text-base font-bold">v{result.current_version}</div>
          </div>
          <div className="text-[var(--studio-text-accent)]">→</div>
          <div className="text-right">
            <div className="text-[11px] font-semibold text-[var(--studio-text-accent)]">
              {s.updateDialogLatestVersion}
            </div>
            <div className="mt-1 font-mono text-base font-bold text-[var(--studio-text-accent)]">
              v{result.latest_version}
            </div>
          </div>
        </div>
      </div>

      <div className="mt-4 flex items-center justify-between">
        <span className="text-sm font-semibold">{s.updateDialogChangelogTitle}</span>
        {changelog.hasBilingual && (
          <div className="flex rounded-md border p-0.5" style={{ borderColor: 'var(--md-sys-color-outline-variant)' }}>
            {(['zh', 'en'] as const).map((value) => (
              <button
                key={value}
                type="button"
                onClick={() => setLang(value)}
                className={`rounded px-2 py-0.5 text-[10px] cursor-pointer ${
                  lang === value
                    ? 'bg-[var(--md-sys-color-primary)] text-[var(--md-sys-color-on-primary)] font-bold'
                    : 'text-[var(--md-sys-color-on-surface-variant)]'
                }`}
              >
                {value === 'zh' ? s.updateDialogTabZh : s.updateDialogTabEn}
              </button>
            ))}
          </div>
        )}
      </div>

      <div
        className="mt-2 min-h-[120px] max-h-[240px] flex-1 overflow-y-auto rounded-xl border p-3.5 text-xs leading-relaxed whitespace-pre-wrap"
        style={{
          borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 40%, transparent)',
          backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 35%, transparent)',
          color: 'var(--md-sys-color-on-surface-variant)',
        }}
      >
        {displayChangelog || s.updateDialogNoChangelog}
      </div>

      {!canDownload && !downloading && (
        <p className="mt-3 text-xs text-[var(--md-sys-color-on-surface-variant)]">
          {result.asset_name ? s.updateDialogMissingSignature : s.updateDialogNoCompatibleAsset}
        </p>
      )}
      {asset.name && <p className="mt-3 break-all text-xs text-[var(--md-sys-color-on-surface-variant)]">{asset.name}</p>}

      {(downloading || failed || completed) && (
        <div
          className="mt-3 rounded-xl border p-3"
          style={{
            borderColor: 'var(--md-sys-color-outline-variant)',
            backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 35%, transparent)',
          }}
        >
          {downloading && (
            <div className="space-y-2">
              <div className="flex items-center justify-between text-xs">
                <span className="flex items-center gap-1.5 font-semibold text-[var(--studio-text-accent)]">
                  <RefreshCw size={13} className="animate-spin" />
                  {s.updateDialogDownloading}
                </span>
                <span className="text-[10px] text-[var(--md-sys-color-on-surface-variant)]">
                  {hasTotal
                    ? `${formatBytes(downloadState.bytes_downloaded)} / ${formatBytes(downloadState.total_bytes)} (${percent}%)`
                    : formatBytes(downloadState.bytes_downloaded)}
                  {' · '}
                  {formatSpeed(downloadState.speed_bytes_per_sec)}
                </span>
              </div>
              <div className="h-1.5 overflow-hidden rounded-full bg-[var(--md-sys-color-surface-variant)]">
                <div
                  className="h-full rounded-full bg-[var(--md-sys-color-primary)] transition-[width] duration-200"
                  style={{ width: hasTotal ? `${percent}%` : '35%' }}
                />
              </div>
            </div>
          )}
          {completed && (
            <div className="flex items-center gap-2 text-xs font-medium text-[var(--studio-text-success)]">
              <CheckCircle2 size={15} />
              {canAutoInstall
                ? '更新包已下载并校验，点击「安装并重启」即可自动完成升级'
                : asset.canLaunch && !launched ? s.updateDialogPackageReady : guide}
            </div>
          )}
          {failed && (
            <div className="flex items-center justify-between gap-3 text-xs font-medium text-[var(--studio-text-error)]">
              <div className="flex min-w-0 items-center gap-2">
                <CircleAlert size={15} className="shrink-0" />
                <span className="truncate">{s.updateDialogDownloadFailed.replace('$error', downloadState.error || '')}</span>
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
      )}
    </StudioDialogScaffold>
  );
};

// Events currently omit asset_name; use only the backend-selected URL as fallback.
// Unknown formats remain manual, never inferred as installers from a bare .exe.
export function getUpdateAssetPresentation(result: UpdateCheckResult, state: UpdateDownloadState) {
  let name = result.asset_name || '';
  if (!name && result.download_url) {
    try { name = decodeURIComponent(new URL(result.download_url).pathname.split('/').pop() || ''); } catch { /* no safe filename */ }
  }
  const format = name.endsWith('.tar.gz') ? 'tar.gz' : name.split('.').pop()?.toLowerCase() || '';
  return {
    name, format,
    // 是否可自动启动安装器由后端根据平台、架构和命名规则统一判断
    canLaunch: Boolean(result.can_launch),
    matchesDownload: Boolean(name) && state.file_path?.split(/[\\/]/).pop() === name,
  };
}

function parseBilingualChangelog(raw: string) {
  let zh = '';
  let en = '';
  let current: 'zh' | 'en' | null = null;
  for (const line of raw.split(/\r?\n/)) {
    const trimmed = line.trim();
    if (trimmed.startsWith('###') && (trimmed.includes('中文') || trimmed.includes('🇨🇳'))) {
      current = 'zh';
      continue;
    }
    if (trimmed.startsWith('###') && (/english/i.test(trimmed) || trimmed.includes('🌐'))) {
      current = 'en';
      continue;
    }
    if (current === 'zh') zh += line + '\n';
    if (current === 'en') en += line + '\n';
  }
  return {
    zh: zh.trim(),
    en: en.trim(),
    raw: raw.trim(),
    hasBilingual: Boolean(zh.trim() && en.trim()),
  };
}

function formatBytes(value: number): string {
  if (!Number.isFinite(value) || value <= 0) return '0 B';
  const units = ['B', 'KB', 'MB', 'GB'];
  let amount = value;
  let unit = 0;
  while (amount >= 1024 && unit < units.length - 1) {
    amount /= 1024;
    unit += 1;
  }
  return `${unit === 0 ? amount.toFixed(0) : amount.toFixed(1)} ${units[unit]}`;
}

function formatSpeed(value: number): string {
  if (!Number.isFinite(value) || value <= 0) return '0 KB/s';
  const mb = value / 1024 / 1024;
  return mb >= 1 ? `${mb.toFixed(1)} MB/s` : `${Math.round(value / 1024)} KB/s`;
}
