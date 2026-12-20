import React from 'react';
import {
  Compass,
  ExternalLink,
  FolderArchive,
  FolderOpen,
  FolderPlus,
  HardDrive,
  ListChecks,
  PackageCheck,
  Plus,
  Radio,
  RefreshCw,
  Search,
  Upload,
  X,
} from 'lucide-react';
import { useTranslation } from '../../../i18n';
import { StudioApi } from '../../../ipc/bindings';
import { StudioButton } from '../../../components/ui/StudioButton';
import { StudioIconButton } from '../../../components/ui/StudioIconButton';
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
  batchMode: boolean;
  appPluginsDir: string;
  repoUrl: string;
  submitUrl: string;
  isDark: boolean;
  controller: ThemeWorkbenchController;
  onViewChange: (next: HostThemeViewId) => void;
  onQueryChange: (next: string) => void;
  onModeFilterChange: (next: ThemeModeFilter) => void;
  onToggleBatchMode: () => void;
  onRefresh: () => void;
}

function HostThemesFilterRow({
  view,
  query,
  modeFilter,
  repoUrl,
  submitUrl,
  onQueryChange,
  onModeFilterChange,
  onOpenExternal,
}: {
  view: HostThemeViewId;
  query: string;
  modeFilter: ThemeModeFilter;
  repoUrl: string;
  submitUrl: string;
  onQueryChange: (next: string) => void;
  onModeFilterChange: (next: ThemeModeFilter) => void;
  onOpenExternal: (url: string) => void;
}) {
  const { s } = useTranslation();
  return (
    <div className="flex flex-wrap items-center justify-between gap-2.5 border-t border-[var(--md-sys-color-outline-variant)]/55 pt-2.5">
      <div className="flex min-w-[220px] flex-1 flex-wrap items-center gap-2">
        <label className="flex h-8 min-w-[180px] flex-1 items-center gap-2 rounded-xl border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface-container-low)]/65 px-3 transition-colors duration-150 focus-within:border-[var(--md-sys-color-primary)]">
          <Search size={13} className="shrink-0 text-[var(--studio-text-muted)]" />
          <input
            type="text"
            value={query}
            onChange={(e) => onQueryChange(e.target.value)}
            placeholder={s.hostThemeSearchPlaceholder}
            className="w-full min-w-0 bg-transparent text-[12.5px] text-[var(--studio-text-primary)] outline-none placeholder:text-[var(--studio-text-muted)]/75"
          />
          {query && (
            <button
              type="button"
              onClick={() => onQueryChange('')}
              className="shrink-0 cursor-pointer rounded-md p-0.5 text-[var(--studio-text-muted)] hover:text-[var(--studio-text-primary)]"
              aria-label={s.hostThemeClearFilterBtn}
            >
              <X size={13} />
            </button>
          )}
        </label>

        <StudioSegmented<ThemeModeFilter>
          size="sm"
          value={modeFilter}
          onChange={onModeFilterChange}
          options={[
            { value: 'all', label: s.hostThemeFilterAll },
            { value: 'light', label: s.hostThemeModeLight },
            { value: 'dark', label: s.hostThemeModeDark },
          ]}
        />
      </div>

      {view === 'discover' ? (
        <div className="flex flex-wrap items-center gap-2">
          <button
            type="button"
            onClick={() => onOpenExternal(repoUrl)}
            className="inline-flex cursor-pointer items-center gap-1 text-[12px] font-medium text-[var(--studio-text-accent)] hover:opacity-80"
          >
            <span>{s.hostThemeCommunityRepoLink}</span>
            <ExternalLink size={11} />
          </button>
          <StudioButton size="xs" variant="outlined" icon={<Upload size={12} />} onClick={() => onOpenExternal(submitUrl)}>
            {s.hostThemeCommunitySubmitBtn}
          </StudioButton>
        </div>
      ) : (
        <p className="text-[11.5px] text-[var(--studio-text-muted)]">{s.hostThemeGuideDesc}</p>
      )}
    </div>
  );
}

/** 宿主主题页顶部命令栏：视角切换、批量管理开关、导入/监听/新建与检索筛选。 */
export const HostThemesCommandBar: React.FC<HostThemesCommandBarProps> = (props) => {
  const { s } = useTranslation();
  const {
    view, installedCount, discoverCount, localCount, query, modeFilter, loading, batchMode,
    appPluginsDir, repoUrl, submitUrl, isDark, controller,
    onViewChange, onQueryChange, onModeFilterChange, onToggleBatchMode, onRefresh,
  } = props;

  const viewOptions: StudioSegmentedOption<HostThemeViewId>[] = [
    { value: 'installed', label: s.hostThemeTabInstalled, icon: <PackageCheck size={13} />, count: installedCount },
    { value: 'discover', label: s.hostThemeTabDiscover, icon: <Compass size={13} />, count: discoverCount },
  ];
  if (localCount > 0) {
    viewOptions.push({ value: 'local', label: s.hostThemeTabLocal, icon: <HardDrive size={13} />, count: localCount });
  }

  return (
    <div className="space-y-3 rounded-2xl border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] p-3.5 shadow-2xs">
      <div className="flex flex-wrap items-center justify-between gap-2.5">
        <div className="max-w-full overflow-x-auto">
          <StudioSegmented<HostThemeViewId> size="sm" value={view} onChange={onViewChange} options={viewOptions} />
        </div>

        <div className="flex flex-wrap items-center gap-1.5">
          <StudioIconButton size="sm" icon={<Radio size={14} />} tooltip={s.themeWorkbenchWatchDirBtn} loading={controller.busyKey === 'watch-dir'} onClick={() => void controller.openWatchDirectory()} />
          <StudioIconButton
            size="sm"
            icon={<FolderPlus size={14} />}
            tooltip={s.hostThemeImportFolder}
            loading={controller.busyKey === 'import-folder'}
            onClick={() => void controller.importHostTheme(() => StudioApi.pickThemeDirectory(s.hostThemeImportFolder), 'import-folder')}
          />
          {appPluginsDir && (
            <StudioIconButton size="sm" icon={<FolderOpen size={14} />} tooltip={s.hostThemeOpenPluginsDir} onClick={() => controller.revealDirectory(appPluginsDir)} />
          )}
          <StudioIconButton size="sm" icon={<RefreshCw size={14} className={loading ? 'animate-spin' : ''} />} tooltip={s.commonRefresh} onClick={onRefresh} />
          <StudioButton
            size="sm"
            variant={batchMode ? 'tonal' : 'outlined'}
            icon={<ListChecks size={14} />}
            disabled={Boolean(controller.batchProgress)}
            onClick={onToggleBatchMode}
          >
            {batchMode ? s.hostThemeBatchDoneBtn : s.hostThemeBatchBtn}
          </StudioButton>
          <StudioButton
            size="sm"
            variant="outlined"
            icon={<FolderArchive size={14} />}
            loading={controller.busyKey === 'import-archive'}
            onClick={() => void controller.importHostTheme(() => StudioApi.pickThemeArchiveFile(s.hostThemeImportArchive), 'import-archive')}
          >
            {s.hostThemeImportArchive}
          </StudioButton>
          <StudioButton size="sm" variant="primary" icon={<Plus size={14} />} onClick={() => controller.openBlankTheme(isDark ? 'dark' : 'light')}>
            {s.hostThemeCreateBtn}
          </StudioButton>
        </div>
      </div>

      <HostThemesFilterRow
        view={view}
        query={query}
        modeFilter={modeFilter}
        repoUrl={repoUrl}
        submitUrl={submitUrl}
        onQueryChange={onQueryChange}
        onModeFilterChange={onModeFilterChange}
        onOpenExternal={controller.openExternalUrl}
      />
    </div>
  );
};
