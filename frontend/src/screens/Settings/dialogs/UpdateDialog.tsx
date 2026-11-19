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
import type { UpdateCheckResult, UpdateDownloadState } from '../../../mygo';
import { StudioApi } from '../../../ipc/bindings';
import { useTranslation } from '../../../i18n';
import { notify } from '../../../stores/useNotificationStore';
import { useUpdateStore } from '../../../stores/useUpdateStore';
import { useStableInFlightGuard } from '../../../hooks/useStableInFlightGuard';
import { StudioDialogScaffold } from '../../../components/StudioDialogScaffold';
import { StudioSegmented } from '../../../components/StudioSegmented';
import { formatBytes } from '../../../utils/format';
import {
  buildUpdateMetaParts,
  formatUpdateSpeed,
  getDownloadProgressInfo,
  getUpdateAssetPresentation,
  parseBilingualChangelog,
  parseInlineMarkdown,
  parseMarkdownBlocks,
} from '../../../utils/updatePresentation';

export { getUpdateAssetPresentation };

export interface UpdateDialogProps {
  result: UpdateCheckResult;
  downloadState: UpdateDownloadState;
  onDismiss: () => void;
  onIgnore: () => void;
}

function renderInlineNodes(text: string): React.ReactNode {
  return parseInlineMarkdown(text).map((seg, idx) => {
    if (seg.type === 'bold') {
      return (
        <strong key={idx} className="font-semibold text-[var(--studio-text-primary)]">
          {seg.text}
        </strong>
      );
    }
    if (seg.type === 'code') {
      return (
        <code
          key={idx}
          className="rounded px-1.5 py-0.5 font-mono text-[11px] text-[var(--studio-text-accent)]"
          style={{
            backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary) 12%, transparent)',
          }}
        >
          {seg.text}
        </code>
      );
    }
    return <React.Fragment key={idx}>{seg.text}</React.Fragment>;
  });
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
  const { s, language } = useTranslation();
  const [launched, setLaunched] = useState(false);
  const installing = useUpdateStore((st) => st.installing);
  const setInstalling = useUpdateStore((st) => st.setInstalling);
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

  const guide =
    asset.format === 'dmg' && asset.canLaunch
      ? s.updateDialogMacDmgGuide
      : asset.format === 'exe' && asset.canLaunch
        ? s.updateDialogWindowsGuide
        : asset.format === 'deb'
          ? s.updateDialogDebGuide
          : asset.format === 'tar.gz'
            ? s.updateDialogArchiveGuide
            : s.updateDialogManualGuide;

  useEffect(() => {
    setLaunched(false);
  }, [result.latest_version, asset.name, downloadState.file_path]);

  const changelog = useMemo(
    () => parseBilingualChangelog(result.release_notes || ''),
    [result.release_notes],
  );
  const [lang, setLang] = useState<'zh' | 'en'>(() => {
    if (language === 'en-US') return 'en';
    if (language === 'zh-CN') return 'zh';
    return typeof navigator !== 'undefined' && navigator.language.toLowerCase().startsWith('zh')
      ? 'zh'
      : 'en';
  });
  useEffect(() => {
    if (language === 'en-US') setLang('en');
    else if (language === 'zh-CN') setLang('zh');
  }, [language]);
  const displayChangelog = changelog.hasBilingual
    ? (lang === 'zh' ? changelog.zh : changelog.en) || changelog.raw
    : changelog.raw;
  const changelogBlocks = useMemo(
    () => parseMarkdownBlocks(displayChangelog),
    [displayChangelog],
  );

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

  const progressInfo = getDownloadProgressInfo(downloadState);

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

          <div className="flex items-center gap-2">
            {downloading ? (
              <>
                <button
                  type="button"
                  onClick={() => void StudioApi.cancelUpdateDownload()}
                  className="rounded-lg border px-3 py-1.5 text-xs font-medium transition-colors hover:bg-[var(--md-sys-color-surface-container)] cursor-pointer"
                  style={{ borderColor: 'var(--md-sys-color-outline-variant)' }}
                >
                  {s.updateDialogCancelDownload}
                </button>
                <button
                  type="button"
                  onClick={handleBackgroundDownload}
                  className="rounded-lg bg-[var(--md-sys-color-primary)] px-4 py-1.5 text-xs font-semibold text-[var(--md-sys-color-on-primary)] transition-[filter] hover:brightness-105 cursor-pointer"
                >
                  {s.updateDialogBackgroundDownload}
                </button>
              </>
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
                  className="rounded-lg border px-3 py-1.5 text-xs font-medium transition-colors hover:bg-[var(--md-sys-color-surface-container)] cursor-pointer"
                  style={{ borderColor: 'var(--md-sys-color-outline-variant)' }}
                  disabled={installing}
                >
                  {s.updateDialogLater}
                </button>
                {canAutoInstall ? (
                  <button
                    type="button"
                    onClick={handleAutoInstallClick}
                    disabled={installing}
                    className={`flex items-center gap-1.5 rounded-lg px-4 py-1.5 text-xs font-semibold transition-[filter,colors] cursor-pointer disabled:opacity-60 ${
                      hasActiveInFlight
                        ? 'studio-badge-warning border hover:brightness-95 dark:hover:brightness-110'
                        : 'bg-[var(--md-sys-color-primary)] text-[var(--md-sys-color-on-primary)] hover:brightness-105'
                    }`}
                  >
                    {installing ? (
                      <RefreshCw size={14} className="animate-spin" />
                    ) : (
                      <RotateCw size={14} />
                    )}
                    {installing
                      ? s.updateDialogInstalling
                      : hasActiveInFlight
                        ? s.updateDialogForceAutoInstall
                        : s.updateDialogAutoInstall}
                  </button>
                ) : canInstall ? (
                  <button
                    type="button"
                    onClick={() => void (launched ? quitAfterUpdate() : install())}
                    className="flex items-center gap-1.5 rounded-lg bg-[var(--md-sys-color-primary)] px-4 py-1.5 text-xs font-semibold text-[var(--md-sys-color-on-primary)] transition-[filter] hover:brightness-105 cursor-pointer"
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
                  className="rounded-lg border px-3 py-1.5 text-xs font-medium transition-colors hover:bg-[var(--md-sys-color-surface-container)] cursor-pointer"
                  style={{ borderColor: 'var(--md-sys-color-outline-variant)' }}
                >
                  {s.updateDialogLater}
                </button>
                <button
                  type="button"
                  onClick={() => void startDownload()}
                  className="flex items-center gap-1.5 rounded-lg bg-[var(--md-sys-color-primary)] px-4 py-1.5 text-xs font-semibold text-[var(--md-sys-color-on-primary)] transition-[filter] hover:brightness-105 cursor-pointer"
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
                  className="rounded-lg border px-3 py-1.5 text-xs font-medium transition-colors hover:bg-[var(--md-sys-color-surface-container)] cursor-pointer"
                  style={{ borderColor: 'var(--md-sys-color-outline-variant)' }}
                >
                  {s.updateDialogLater}
                </button>
                <button
                  type="button"
                  onClick={() => void startDownload()}
                  className="flex items-center gap-1.5 rounded-lg bg-[var(--md-sys-color-primary)] px-4 py-1.5 text-xs font-semibold text-[var(--md-sys-color-on-primary)] transition-[filter] hover:brightness-105 cursor-pointer"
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
      {/* 版本对照与元信息卡片 */}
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

      {/* 更新内容区：结构化双语 Markdown 渲染 */}
      <div className="mt-4 flex items-center justify-between gap-2">
        <span className="text-sm font-semibold">{s.updateDialogChangelogTitle}</span>
        {changelog.hasBilingual && (
          <StudioSegmented<'zh' | 'en'>
            size="xs"
            value={lang}
            onChange={setLang}
            options={[
              { value: 'zh', label: s.updateDialogTabZh },
              { value: 'en', label: s.updateDialogTabEn },
            ]}
          />
        )}
      </div>

      <div
        className="mt-2 min-h-[120px] max-h-[230px] flex-1 overflow-y-auto rounded-xl border p-3.5 text-[13px] leading-relaxed"
        style={{
          borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 50%, transparent)',
          backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 35%, transparent)',
          color: 'var(--studio-text-secondary)',
        }}
      >
        {changelogBlocks.length === 0 ? (
          <p className="text-xs text-[var(--studio-text-muted)]">{s.updateDialogNoChangelog}</p>
        ) : (
          <div className="space-y-2">
            {changelogBlocks.map((block, idx) => {
              if (block.type === 'heading') {
                return (
                  <h4
                    key={idx}
                    className={`font-bold text-[var(--studio-text-primary)] ${
                      idx === 0 ? '' : 'pt-1.5'
                    } ${block.level <= 2 ? 'text-[13px]' : 'text-xs'}`}
                  >
                    {block.text}
                  </h4>
                );
              }
              if (block.type === 'list') {
                return (
                  <ul key={idx} className="list-disc space-y-1 pl-4 text-xs leading-relaxed">
                    {block.items.map((item, itemIdx) => (
                      <li key={itemIdx}>{renderInlineNodes(item)}</li>
                    ))}
                  </ul>
                );
              }
              return (
                <p key={idx} className="text-xs leading-relaxed">
                  {renderInlineNodes(block.text)}
                </p>
              );
            })}
          </div>
        )}
      </div>

      {!canDownload && !downloading && (
        <p className="mt-3 text-xs leading-relaxed text-[var(--md-sys-color-on-surface-variant)]">
          {result.asset_name ? s.updateDialogMissingSignature : s.updateDialogNoCompatibleAsset}
        </p>
      )}

      {/* 状态面板：后台下载进度 / 在途护航 / 就绪提示 / 失败详情 */}
      {(downloading || failed || completed) && (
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
                    : guide}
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
      )}
    </StudioDialogScaffold>
  );
};
