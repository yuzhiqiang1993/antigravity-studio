import { FolderOpen, Plus, Power, RefreshCw, RotateCcw, Sparkles } from 'lucide-react';
import type { BrowserEnvironmentSnapshot } from '../../types/ipc';
import { StudioApi } from '../../ipc/bindings';
import { useTranslation } from '../../i18n';
import { useBrowserProfileStore } from '../../stores/useBrowserProfileStore';
import { shortenLocalPath } from '../../domain/browser/targetDisplay';
import { copyTextToClipboard } from '../../utils/clipboard';
import { notify } from '../../stores/useNotificationStore';
import { StudioButton } from '../ui/StudioButton';
import { StudioTooltip } from '../ui/StudioTooltip';

function fallbackBrowserAiPrompt(isEnglish: boolean): string {
  if (isEnglish) {
    return 'Start read-only with `studioctl status --json`, `studioctl browser list --json`, and `studioctl account list --json` (or equivalent Studio MCP tools) to check installed browsers, reachable proxy ports (local_proxy_hints), and unbound accounts. Propose a per-account setup plan (proxy, region timezone/locale, fingerprint, and startup URLs; mount existing folders without copying if I have them). Wait for my approval before applying, then verify.';
  }
  return '先只读运行 `studioctl status --json`、`studioctl browser list --json` 和 `studioctl account list --json`（也可以用对应的 Studio MCP 工具），看看本机有哪些浏览器、可用代理端口（local_proxy_hints）和还没绑定的账号，再按代理地区给我一套配置方案（独立浏览器、代理、区域时区/语言、指纹和启动网址；我有现成目录就挂载不复制）。我确认后再动手配，配完核对一遍。';
}

/** 复制面向「多账号独立浏览器与防关联代理」的专属 AI 提示词（自动对齐本机 studioctl 路径）。 */
export async function copyBrowserAiSetupPrompt(isEnglish: boolean, copiedMessage: string): Promise<void> {
  let prompt = fallbackBrowserAiPrompt(isEnglish);
  try {
    const info = await StudioApi.getLocalControlInfo();
    const matched = info?.prompt_templates?.find((item) => item.id === 'browser')?.prompt;
    if (matched) prompt = matched;
  } catch {
    // 浏览器预览模式或控制面不可读时静默回退到内置提示词。
  }
  await copyTextToClipboard(prompt, copiedMessage);
}

export function BrowserDialogHeaderTools({
  loading,
  runningCount,
  closingAll,
  onCloseAll,
  onRefresh,
  onCreate,
}: {
  loading: boolean;
  runningCount: number;
  closingAll: boolean;
  onCloseAll: () => void;
  onRefresh: () => void;
  onCreate: () => void;
}) {
  const { s, t, language } = useTranslation();
  return (
    <div className="flex items-center gap-1.5">
      {runningCount > 0 && (
        <StudioButton
          type="button"
          size="sm"
          variant="destructive-outline"
          loading={closingAll}
          icon={<Power size={13} />}
          onClick={onCloseAll}
        >
          {t('browserActionCloseAllRunning', { count: runningCount })}
        </StudioButton>
      )}
      <StudioTooltip text={s.browserAiAssistTooltip}>
        <StudioButton
          type="button"
          size="sm"
          variant="tonal"
          icon={<Sparkles size={13} />}
          onClick={() => void copyBrowserAiSetupPrompt(language === 'en-US', s.browserAiAssistCopied)}
        >
          {s.browserAiAssistBtn}
        </StudioButton>
      </StudioTooltip>
      <StudioTooltip text={s.browserRefreshScan}>
        <button
          type="button"
          disabled={loading}
          onClick={onRefresh}
          className="flex h-8 w-8 cursor-pointer items-center justify-center rounded-lg border text-[var(--studio-text-secondary)] transition-colors hover:bg-black/5 disabled:opacity-50 dark:hover:bg-white/10"
          style={{ borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 65%, transparent)' }}
          aria-label={s.browserRefreshScan}
        >
          <RefreshCw size={14} className={loading ? 'animate-spin' : undefined} />
        </button>
      </StudioTooltip>
      <StudioButton type="button" size="sm" variant="primary" icon={<Plus size={14} />} onClick={onCreate}>
        {s.browserCreateManagedBtn}
      </StudioButton>
    </div>
  );
}

export function SharedStorageFooter({
  snapshot,
  onClose,
  onFail,
}: {
  snapshot: BrowserEnvironmentSnapshot | null;
  onClose: () => void;
  onFail: (err: unknown) => void;
}) {
  const { s } = useTranslation();
  const rootDir = snapshot?.profiles_root_dir || '';
  const defaultRootDir = snapshot?.default_profiles_root_dir || '';
  const isCustom = Boolean(rootDir && defaultRootDir && rootDir !== defaultRootDir);

  const handleOpenRoot = () => {
    if (!rootDir) return;
    void StudioApi.revealInFileManager(rootDir).catch(onFail);
  };
  const handleChangeRoot = async () => {
    try {
      const picked = await StudioApi.pickBrowserProfilesDirectory(s.browserStorageRootLabel);
      if (!picked) return;
      await useBrowserProfileStore.getState().setProfilesRootDir(picked);
      notify.success(s.browserToastRootUpdated);
    } catch (err: unknown) {
      onFail(err);
    }
  };
  const handleResetRoot = () => {
    void useBrowserProfileStore
      .getState()
      .setProfilesRootDir('')
      .then(() => notify.success(s.browserToastRootReset))
      .catch(onFail);
  };

  return (
    <div className="flex w-full flex-wrap items-center justify-between gap-2">
      <div className="flex min-w-0 flex-1 items-center gap-1.5 text-[11px] text-[var(--studio-text-muted)]">
        <FolderOpen size={13} className="shrink-0" />
        <span className="shrink-0">{s.browserStorageRootLabel}:</span>
        <span className="truncate font-mono text-[10.5px] text-[var(--studio-text-secondary)]" title={rootDir}>
          {shortenLocalPath(rootDir)}
        </span>
        {isCustom && (
          <span className="shrink-0 rounded bg-black/5 px-1.5 py-0.5 text-[9.5px] font-semibold text-[var(--studio-text-accent)] dark:bg-white/10">
            {s.browserStorageRootCustomBadge}
          </span>
        )}
      </div>
      <div className="flex shrink-0 items-center gap-1.5">
        {rootDir && (
          <StudioButton type="button" variant="text" size="xs" onClick={handleOpenRoot}>
            {s.browserStorageRootOpen}
          </StudioButton>
        )}
        <StudioButton type="button" variant="text" size="xs" onClick={() => void handleChangeRoot()}>
          {s.browserStorageRootChange}
        </StudioButton>
        {isCustom && (
          <StudioButton type="button" variant="text" size="xs" icon={<RotateCcw size={11} />} onClick={handleResetRoot}>
            {s.browserStorageRootReset}
          </StudioButton>
        )}
        <StudioButton type="button" variant="outlined" size="sm" onClick={onClose}>
          {s.commonClose}
        </StudioButton>
      </div>
    </div>
  );
}
