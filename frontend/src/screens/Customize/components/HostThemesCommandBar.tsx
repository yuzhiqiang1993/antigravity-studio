import React, { useState } from 'react';
import {
  ArrowUpCircle,
  Compass,
  ExternalLink,
  FolderArchive,
  FolderOpen,
  FolderPlus,
  HardDrive,
  ListChecks,
  Loader2,
  MoreHorizontal,
  PackageCheck,
  Plus,
  RefreshCw,
  Search,
  Upload,
  X,
} from 'lucide-react';
import { useTranslation } from '../../../i18n';
import { StudioApi } from '../../../ipc/bindings';
import { StudioButton } from '../../../components/ui/StudioButton';
import { StudioIconButton } from '../../../components/ui/StudioIconButton';
import {
  StudioDropdownMenu,
  StudioDropdownMenuItem,
  StudioMenuDivider,
  StudioMenuSectionLabel,
} from '../../../components/ui/StudioMenu';
import { StudioSegmented, type StudioSegmentedOption } from '../../../components/ui/StudioSegmented';
import type { ThemeWorkbenchController } from '../workbench/hooks/useThemeWorkbench';

export type HostThemeViewId = 'installed' | 'discover' | 'local';
export type ThemeModeFilter = 'all' | 'light' | 'dark';

export interface HostThemesCommandBarProps {
  view: HostThemeViewId;
  installedCount: number;
  discoverCount: number;
  localCount: number;
  query: string;
  modeFilter: ThemeModeFilter;
  loading: boolean;
  updatableCount: number;
  appPluginsDir: string;
  repoUrl: string;
  submitUrl: string;
  isDark: boolean;
  controller: ThemeWorkbenchController;
  onViewChange: (next: HostThemeViewId) => void;
  onQueryChange: (next: string) => void;
  onModeFilterChange: (next: ThemeModeFilter) => void;
  onToggleBatchMode: () => void;
  onUpdateAll: () => void;
  onRefresh: () => void;
}

function HostThemesMoreMenu({
  appPluginsDir,
  repoUrl,
  submitUrl,
  controller,
}: {
  appPluginsDir: string;
  repoUrl: string;
  submitUrl: string;
  controller: ThemeWorkbenchController;
}) {
  const { s } = useTranslation();
  const [open, setOpen] = useState(false);
  const busy = controller.busyKey === 'import-archive' || controller.busyKey === 'import-folder';

  const runAndClose = (fn: () => void) => {
    setOpen(false);
    fn();
  };

  return (
    <div className="relative inline-flex">
      <StudioIconButton
        size="sm"
        variant={open ? 'tonal' : 'text'}
        icon={<MoreHorizontal size={15} />}
        tooltip={s.hostThemeMoreActions}
        loading={busy}
        aria-expanded={open}
        onClick={() => setOpen((prev) => !prev)}
      />
      <StudioDropdownMenu open={open} onClose={() => setOpen(false)} align="right" minWidth={236}>
        <StudioMenuSectionLabel text={s.hostThemeMoreToolsGroup} />
        <StudioDropdownMenuItem
          text={s.hostThemeImportArchive}
          leadingIcon={<FolderArchive size={13} />}
          disabled={Boolean(controller.busyKey)}
          onClick={() =>
            runAndClose(() =>
              void controller.importHostTheme(() => StudioApi.pickThemeArchiveFile(s.hostThemeImportArchive), 'import-archive'),
            )
          }
        />
        <StudioDropdownMenuItem
          text={s.hostThemeImportFolder}
          leadingIcon={<FolderPlus size={13} />}
          disabled={Boolean(controller.busyKey)}
          onClick={() =>
            runAndClose(() =>
              void controller.importHostTheme(() => StudioApi.pickThemeDirectory(s.hostThemeImportFolder), 'import-folder'),
            )
          }
        />
        {appPluginsDir && (
          <>
            <StudioMenuDivider />
            <StudioDropdownMenuItem
              text={s.hostThemeOpenPluginsDir}
              leadingIcon={<FolderOpen size={13} />}
              onClick={() => runAndClose(() => controller.revealDirectory(appPluginsDir))}
            />
          </>
        )}
        <StudioMenuDivider />
        <StudioMenuSectionLabel text={s.hostThemeMoreCommunityGroup} />
        <StudioDropdownMenuItem
          text={s.hostThemeCommunityRepoLink}
          leadingIcon={<ExternalLink size={13} />}
          onClick={() => runAndClose(() => controller.openExternalUrl(repoUrl))}
        />
        <StudioDropdownMenuItem
          text={s.hostThemeCommunitySubmitBtn}
          leadingIcon={<Upload size={13} />}
          onClick={() => runAndClose(() => controller.openExternalUrl(submitUrl))}
        />
        <StudioMenuDivider />
        <p className="max-w-[236px] px-3 py-1 text-[11px] leading-relaxed text-[var(--studio-text-muted)]">
          {s.hostThemeGuideDesc}
        </p>
      </StudioDropdownMenu>
    </div>
  );
}

function HostThemesSearchFilter({
  query,
  modeFilter,
  onQueryChange,
  onModeFilterChange,
}: {
  query: string;
  modeFilter: ThemeModeFilter;
  onQueryChange: (next: string) => void;
  onModeFilterChange: (next: ThemeModeFilter) => void;
}) {
  const { s } = useTranslation();
  return (
    <div className="order-3 flex w-full min-w-0 items-center gap-1.5 @4xl:order-2 @4xl:ml-auto @4xl:w-auto">
      <label className="flex h-8 min-w-0 flex-1 items-center gap-1.5 rounded-xl border border-[var(--md-sys-color-outline-variant)]/85 bg-[var(--md-sys-color-surface)] px-2.5 transition-[width,border-color] duration-200 focus-within:border-[var(--md-sys-color-primary)] @4xl:w-[180px] @4xl:flex-initial @4xl:focus-within:w-[228px]">
        <Search size={13} className="shrink-0 text-[var(--studio-text-muted)]" />
        <input
          type="text"
          value={query}
          onChange={(e) => onQueryChange(e.target.value)}
          placeholder={s.hostThemeSearchPlaceholder}
          className="w-full min-w-0 bg-transparent text-[12px] text-[var(--studio-text-primary)] outline-none placeholder:text-[var(--studio-text-muted)]/75"
        />
        {query && (
          <button
            type="button"
            onClick={() => onQueryChange('')}
            className="shrink-0 cursor-pointer rounded-md p-0.5 text-[var(--studio-text-muted)] hover:text-[var(--studio-text-primary)]"
            aria-label={s.hostThemeClearFilterBtn}
          >
            <X size={12} />
          </button>
        )}
      </label>

      <StudioSegmented<ThemeModeFilter>
        size="xs"
        value={modeFilter}
        onChange={onModeFilterChange}
        className="shrink-0"
        options={[
          { value: 'all', label: s.hostThemeFilterAll },
          { value: 'light', label: s.hostThemeModeLight },
          { value: 'dark', label: s.hostThemeModeDark },
        ]}
      />
    </div>
  );
}

/** 宿主主题页单行无框命令栏：视角切换、紧凑检索与明暗筛选、批量模式入口、更多工具收纳菜单与新建主按钮。 */
export const HostThemesCommandBar: React.FC<HostThemesCommandBarProps> = (props) => {
  const { s, t } = useTranslation();
  const {
    view, installedCount, discoverCount, localCount, query, modeFilter, loading, updatableCount,
    appPluginsDir, repoUrl, submitUrl, isDark, controller,
    onViewChange, onQueryChange, onModeFilterChange, onToggleBatchMode, onUpdateAll, onRefresh,
  } = props;
  const updatingProgress = controller.batchProgress?.kind === 'update' ? controller.batchProgress : null;
  const showUpdateAll = updatableCount > 0 || Boolean(updatingProgress);

  const viewOptions: StudioSegmentedOption<HostThemeViewId>[] = [
    { value: 'installed', label: s.hostThemeTabInstalled, icon: <PackageCheck size={13} />, count: installedCount },
    { value: 'discover', label: s.hostThemeTabDiscover, icon: <Compass size={13} />, count: discoverCount },
  ];
  if (localCount > 0) {
    viewOptions.push({ value: 'local', label: s.hostThemeTabLocal, icon: <HardDrive size={13} />, count: localCount });
  }

  return (
    <div className="flex min-h-[38px] flex-wrap items-center gap-2">
      <div className="order-1 max-w-full shrink-0 overflow-x-auto">
        <StudioSegmented<HostThemeViewId> size="sm" value={view} onChange={onViewChange} options={viewOptions} />
      </div>

      <HostThemesSearchFilter
        query={query}
        modeFilter={modeFilter}
        onQueryChange={onQueryChange}
        onModeFilterChange={onModeFilterChange}
      />

      <span
        aria-hidden="true"
        className="order-2 mx-0.5 hidden h-4 w-px shrink-0 bg-[var(--md-sys-color-outline-variant)]/75 @4xl:block"
      />

      <div className="order-2 ml-auto flex shrink-0 items-center gap-1.5 @4xl:order-3 @4xl:ml-0">
        {showUpdateAll && (
          <button
            type="button"
            disabled={Boolean(controller.busyKey) || Boolean(controller.batchProgress)}
            onClick={onUpdateAll}
            className="inline-flex h-8 shrink-0 cursor-pointer items-center gap-1.5 rounded-lg border border-amber-500/45 bg-amber-500/12 px-2.5 text-xs font-semibold text-amber-700 transition-colors hover:bg-amber-500/20 disabled:pointer-events-none disabled:opacity-55 dark:border-amber-400/40 dark:bg-amber-400/15 dark:text-amber-300 dark:hover:bg-amber-400/25"
          >
            {updatingProgress ? (
              <Loader2 size={13} className="shrink-0 animate-spin" />
            ) : (
              <ArrowUpCircle size={13} className="shrink-0" />
            )}
            <span>
              {updatingProgress
                ? t('hostThemeUpdatingProgress', {
                    done: String(updatingProgress.done),
                    total: String(updatingProgress.total),
                  })
                : t('hostThemeUpdateAllBtn', { count: String(updatableCount) })}
            </span>
          </button>
        )}

        <StudioButton
          size="sm"
          variant="outlined"
          icon={<ListChecks size={13} />}
          disabled={Boolean(controller.batchProgress)}
          onClick={onToggleBatchMode}
        >
          {s.hostThemeBatchBtn}
        </StudioButton>

        <StudioIconButton
          size="sm"
          icon={<RefreshCw size={14} className={loading ? 'animate-spin' : ''} />}
          tooltip={loading ? s.hostThemeRefreshingNotice : s.hostThemeRefreshTooltip}
          aria-busy={loading}
          onClick={onRefresh}
        />

        <HostThemesMoreMenu
          appPluginsDir={appPluginsDir}
          repoUrl={repoUrl}
          submitUrl={submitUrl}
          controller={controller}
        />

        <StudioButton
          size="sm"
          variant="primary"
          icon={<Plus size={14} />}
          onClick={() => controller.openBlankTheme(isDark ? 'dark' : 'light')}
        >
          {s.hostThemeCreateBtn}
        </StudioButton>
      </div>
    </div>
  );
};
