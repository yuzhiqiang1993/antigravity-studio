import React, { useEffect, useMemo, useState } from 'react';
import {
  CheckCircle2,
  CircleAlert,
  Download,
  FolderOpen,
  RefreshCw,
  X,
} from 'lucide-react';
import type { UpdateCheckResult, UpdateDownloadState } from '../../../mygo';
import { StudioApi } from '../../../ipc/bindings';
import { useTranslation } from '../../../i18n';
import { notify } from '../../../stores/useNotificationStore';
import { StudioModalBackdrop } from '../../../components/StudioModalBackdrop';

export interface UpdateDialogProps {
  result: UpdateCheckResult;
  downloadState: UpdateDownloadState;
  onDismiss: () => void;
  onIgnore: () => void;
}

/** 应用更新弹窗（对齐 CMP UpdateDialog 的下载/失败/安装三态）。 */
export const UpdateDialog: React.FC<UpdateDialogProps> = ({
  result,
  downloadState,
  onDismiss,
  onIgnore,
}) => {
  const { s } = useTranslation();
  const [launched, setLaunched] = useState(false);
  const status = downloadState.status;
  const downloading = status === 'downloading';
  const completed = status === 'completed';
  const failed = status === 'failed';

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
    if (downloadState.status === 'downloading' || downloadState.status === 'completed') return;
    try {
      setLaunched(false);
      await StudioApi.startUpdateDownload(result.latest_version);
    } catch (err: any) {
      notify.error(err?.message || '启动下载失败');
    }
  };

  const install = async () => {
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

  const percent = Math.round(Math.max(0, Math.min(1, downloadState.progress_ratio || 0)) * 100);
  const hasTotal = downloadState.total_bytes > 0;

  return (
    <StudioModalBackdrop onDismiss={() => { if (!downloading) onDismiss(); }}>
      <div
        className="flex max-h-[86vh] w-full flex-col overflow-hidden rounded-[22px] border shadow-2xl"
        style={{
          width: 'min(560px, 94vw)',
          backgroundColor: 'var(--md-sys-color-surface-container-high)',
          borderColor: 'var(--md-sys-color-outline-variant)',
        }}
      >
        <header className="flex items-start justify-between gap-3 px-6 pt-5">
          <div>
            <h2 className="text-lg font-bold text-[var(--md-sys-color-on-surface)]">{s.updateDialogTitle}</h2>
            <p className="mt-1 text-xs text-[var(--md-sys-color-on-surface-variant)]">
              {s.updateDialogSubtitle
                .replace('$current', result.current_version)
                .replace('$latest', result.latest_version)}
            </p>
          </div>
          {!downloading && (
            <button
              type="button"
              onClick={onDismiss}
              className="rounded-full p-1.5 text-[var(--md-sys-color-on-surface-variant)] hover:bg-[var(--md-sys-color-surface-variant)]"
              aria-label={s.commonCancel}
            >
              <X size={17} />
            </button>
          )}
        </header>

        <div className="mx-6 mt-4 rounded-xl border p-3.5" style={{ borderColor: 'var(--md-sys-color-outline-variant)' }}>
          <div className="flex items-center justify-between gap-4">
            <div>
              <div className="text-[11px] text-[var(--md-sys-color-on-surface-variant)]">
                {s.updateDialogCurrentVersion}
              </div>
              <div className="mt-1 font-mono text-base font-bold">v{result.current_version}</div>
            </div>
            <div className="text-[var(--md-sys-color-primary)]">→</div>
            <div className="text-right">
              <div className="text-[11px] font-semibold text-[var(--md-sys-color-primary)]">
                {s.updateDialogLatestVersion}
              </div>
              <div className="mt-1 font-mono text-base font-bold text-[var(--md-sys-color-primary)]">
                v{result.latest_version}
              </div>
            </div>
          </div>
        </div>

        <div className="mt-4 flex items-center justify-between px-6">
          <span className="text-sm font-semibold">{s.updateDialogChangelogTitle}</span>
          {changelog.hasBilingual && (
            <div className="flex rounded-md border p-0.5" style={{ borderColor: 'var(--md-sys-color-outline-variant)' }}>
              {(['zh', 'en'] as const).map((value) => (
                <button
                  key={value}
                  type="button"
                  onClick={() => setLang(value)}
                  className={`rounded px-2 py-0.5 text-[10px] ${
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
          className="mx-6 mt-2 min-h-[120px] flex-1 overflow-y-auto rounded-xl border p-3.5 text-xs leading-relaxed whitespace-pre-wrap"
          style={{
            borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 40%, transparent)',
            backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 35%, transparent)',
            color: 'var(--md-sys-color-on-surface-variant)',
          }}
        >
          {displayChangelog || s.updateDialogNoChangelog}
        </div>

        {(downloading || failed || completed) && (
          <div className="mx-6 mt-3 rounded-xl border p-3">
            {downloading && (
              <div className="space-y-2">
                <div className="flex items-center justify-between text-xs">
                  <span className="flex items-center gap-1.5 font-semibold text-[var(--md-sys-color-primary)]">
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
              <div className="flex items-center gap-2 text-xs text-emerald-700">
                <CheckCircle2 size={15} />
                {launched ? s.updateDialogMacDmgGuide : s.updateDialogPackageReady}
              </div>
            )}
            {failed && (
              <div className="flex items-center justify-between gap-3 text-xs text-[var(--md-sys-color-error)]">
                <div className="flex min-w-0 items-center gap-2">
                  <CircleAlert size={15} className="shrink-0" />
                  <span className="truncate">{s.updateDialogDownloadFailed.replace('$error', downloadState.error || '')}</span>
                </div>
                <button
                  type="button"
                  onClick={() => {
                    if (result.download_url) void StudioApi.openExternalURL(result.download_url);
                  }}
                  className="shrink-0 underline"
                >
                  {s.updateDialogOpenInBrowser}
                </button>
              </div>
            )}
          </div>
        )}

        <footer className="mt-4 flex items-center justify-between gap-3 border-t px-6 py-4" style={{ borderColor: 'var(--md-sys-color-outline-variant)' }}>
          <div>
            {completed ? (
              <button
                type="button"
                onClick={() => void StudioApi.showUpdateInFolder()}
                className="flex items-center gap-1.5 text-xs font-medium text-[var(--md-sys-color-primary)]"
              >
                <FolderOpen size={14} />
                {s.updateDialogShowInFolder}
              </button>
            ) : (
              !downloading && (
                <button
                  type="button"
                  onClick={onIgnore}
                  className="text-xs text-[var(--md-sys-color-on-surface-variant)] hover:underline"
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
                className="rounded-lg border px-3 py-1.5 text-xs"
                style={{ borderColor: 'var(--md-sys-color-outline-variant)' }}
              >
                {s.updateDialogCancelDownload}
              </button>
            ) : completed ? (
              <>
                <button
                  type="button"
                  onClick={onDismiss}
                  className="rounded-lg border px-3 py-1.5 text-xs"
                  style={{ borderColor: 'var(--md-sys-color-outline-variant)' }}
                >
                  {s.updateDialogLater}
                </button>
                <button
                  type="button"
                  onClick={() => void (launched ? quitAfterUpdate() : install())}
                  className="flex items-center gap-1.5 rounded-lg bg-[var(--md-sys-color-primary)] px-4 py-1.5 text-xs font-semibold text-[var(--md-sys-color-on-primary)]"
                >
                  <Download size={14} />
                  {launched ? s.updateDialogQuitAndInstall : s.updateDialogInstallNow}
                </button>
              </>
            ) : failed ? (
              <>
                <button
                  type="button"
                  onClick={onDismiss}
                  className="rounded-lg border px-3 py-1.5 text-xs"
                  style={{ borderColor: 'var(--md-sys-color-outline-variant)' }}
                >
                  {s.updateDialogLater}
                </button>
                <button
                  type="button"
                  onClick={() => void startDownload()}
                  className="flex items-center gap-1.5 rounded-lg bg-[var(--md-sys-color-primary)] px-4 py-1.5 text-xs font-semibold text-[var(--md-sys-color-on-primary)]"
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
                  className="rounded-lg border px-3 py-1.5 text-xs"
                  style={{ borderColor: 'var(--md-sys-color-outline-variant)' }}
                >
                  {s.updateDialogLater}
                </button>
                <button
                  type="button"
                  onClick={() => void startDownload()}
                  className="flex items-center gap-1.5 rounded-lg bg-[var(--md-sys-color-primary)] px-4 py-1.5 text-xs font-semibold text-[var(--md-sys-color-on-primary)]"
                >
                  <Download size={14} />
                  {s.updateDialogDownloadNow}
                </button>
              </>
            )}
          </div>
        </footer>
      </div>
    </StudioModalBackdrop>
  );
};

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
