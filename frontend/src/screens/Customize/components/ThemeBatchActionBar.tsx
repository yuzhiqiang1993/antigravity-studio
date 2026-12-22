import React, { useEffect } from 'react';
import { ArrowUpCircle, CheckSquare, Download, Square, Trash2, X } from 'lucide-react';
import { useTranslation } from '../../../i18n';
import { StudioButton } from '../../../components/ui/StudioButton';
import type { ThemeBatchProgress } from '../workbench/hooks/useThemeBatchActions';

interface ThemeBatchActionBarProps {
  mode: 'discover' | 'installed' | 'local';
  totalSelectable: number;
  selectedCount: number;
  allSelected: boolean;
  installableCount?: number;
  updatableSelectedCount?: number;
  uninstallableSelectedCount?: number;
  progress: ThemeBatchProgress | null;
  busy: boolean;
  onToggleSelectAll: () => void;
  onSelectInstallable?: () => void;
  onClearSelection: () => void;
  onExitBatch: () => void;
  onBatchInstall?: () => void;
  onBatchUpdate?: () => void;
  onBatchUninstall?: () => void;
}

function BatchSelectionControls({
  mode,
  totalSelectable,
  selectedCount,
  allSelected,
  installableCount = 0,
  progress,
  busy,
  onToggleSelectAll,
  onSelectInstallable,
  onClearSelection,
}: Pick<
  ThemeBatchActionBarProps,
  | 'mode'
  | 'totalSelectable'
  | 'selectedCount'
  | 'allSelected'
  | 'installableCount'
  | 'progress'
  | 'busy'
  | 'onToggleSelectAll'
  | 'onSelectInstallable'
  | 'onClearSelection'
>) {
  const { s, t } = useTranslation();

  return (
    <div className="flex flex-wrap items-center gap-2">
      <button
        type="button"
        disabled={busy || totalSelectable === 0}
        onClick={onToggleSelectAll}
        className="inline-flex cursor-pointer items-center gap-1.5 rounded-lg border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] px-2.5 py-1 text-[12px] font-medium text-[var(--studio-text-primary)] transition-colors hover:border-[var(--md-sys-color-primary)] disabled:cursor-not-allowed disabled:opacity-50"
      >
        {allSelected ? (
          <CheckSquare size={13} className="text-[var(--studio-text-accent)]" />
        ) : (
          <Square size={13} className="text-[var(--studio-text-muted)]" />
        )}
        <span>{allSelected ? s.hostThemeBatchDeselectPage : s.hostThemeBatchSelectAll}</span>
      </button>

      {mode === 'discover' && installableCount > 0 && onSelectInstallable && (
        <button
          type="button"
          disabled={busy}
          onClick={onSelectInstallable}
          className="inline-flex cursor-pointer items-center gap-1 rounded-lg border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] px-2.5 py-1 text-[12px] font-medium text-[var(--studio-text-secondary)] transition-colors hover:border-[var(--md-sys-color-primary)] hover:text-[var(--studio-text-primary)] disabled:opacity-50"
        >
          <span>{s.hostThemeBatchSelectInstallable}</span>
          <span className="font-mono text-[11px] opacity-75">({installableCount})</span>
        </button>
      )}

      <span className="text-[12px] font-medium text-[var(--studio-text-primary)]">
        {progress
          ? t('hostThemeBatchProgress', { done: String(progress.done), total: String(progress.total) })
          : t('hostThemeBatchSelectedCount', { count: String(selectedCount) })}
      </span>

      {selectedCount > 0 && !busy && (
        <button
          type="button"
          onClick={onClearSelection}
          className="cursor-pointer text-[11.5px] text-[var(--studio-text-muted)] underline-offset-2 hover:text-[var(--studio-text-primary)] hover:underline"
        >
          {s.hostThemeBatchClear}
        </button>
      )}
    </div>
  );
}

function BatchActionButtons({
  mode,
  selectedCount,
  updatableSelectedCount = 0,
  uninstallableSelectedCount = 0,
  progress,
  busy,
  onExitBatch,
  onBatchInstall,
  onBatchUpdate,
  onBatchUninstall,
}: Pick<
  ThemeBatchActionBarProps,
  | 'mode'
  | 'selectedCount'
  | 'updatableSelectedCount'
  | 'uninstallableSelectedCount'
  | 'progress'
  | 'busy'
  | 'onExitBatch'
  | 'onBatchInstall'
  | 'onBatchUpdate'
  | 'onBatchUninstall'
>) {
  const { s, t } = useTranslation();
  const showUninstall = onBatchUninstall && (mode !== 'discover' || uninstallableSelectedCount > 0);
  const uninstallCount = mode === 'discover' ? uninstallableSelectedCount : selectedCount;

  return (
    <div className="flex flex-wrap items-center gap-2">
      {mode === 'discover' && onBatchInstall && (
        <StudioButton
          size="xs"
          variant="primary"
          icon={<Download size={12} />}
          loading={progress?.kind === 'install'}
          disabled={busy || selectedCount === 0}
          onClick={onBatchInstall}
        >
          {t('hostThemeBatchInstallBtn', { count: String(selectedCount) })}
        </StudioButton>
      )}

      {mode === 'installed' && updatableSelectedCount > 0 && onBatchUpdate && (
        <StudioButton
          size="xs"
          variant="primary"
          icon={<ArrowUpCircle size={12} />}
          loading={progress?.kind === 'update'}
          disabled={busy}
          onClick={onBatchUpdate}
        >
          {t('hostThemeBatchUpdateBtn', { count: String(updatableSelectedCount) })}
        </StudioButton>
      )}

      {showUninstall && (
        <StudioButton
          size="xs"
          variant="destructive"
          icon={<Trash2 size={12} />}
          loading={progress?.kind === 'uninstall'}
          disabled={busy || uninstallCount === 0}
          onClick={onBatchUninstall}
        >
          {t('hostThemeBatchUninstallBtn', { count: String(uninstallCount) })}
        </StudioButton>
      )}

      <StudioButton size="xs" variant="outlined" icon={<X size={12} />} disabled={busy} onClick={onExitBatch}>
        {s.hostThemeBatchDoneBtn}
      </StudioButton>
    </div>
  );
}

/**
 * 宿主主题批量管理操作条（原地替换顶部工具栏，零垂直位移，支持 Esc 退出）。
 */
export const ThemeBatchActionBar: React.FC<ThemeBatchActionBarProps> = (props) => {
  const { busy, onExitBatch } = props;

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape' && !busy) {
        e.preventDefault();
        onExitBatch();
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [busy, onExitBatch]);

  return (
    <div className="flex min-h-[38px] flex-wrap items-center justify-between gap-2 rounded-xl border border-[var(--md-sys-color-primary)]/35 bg-[var(--md-sys-color-primary-container)]/30 px-3 py-1">
      <BatchSelectionControls {...props} />
      <BatchActionButtons {...props} />
    </div>
  );
};
