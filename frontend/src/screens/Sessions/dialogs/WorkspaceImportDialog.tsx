import React, { useState, useEffect, useCallback, useMemo } from 'react';
import { FolderPlus, FolderOpen, FileCode2, RefreshCw } from 'lucide-react';
import { StudioDialogScaffold } from '../../../components/ui/StudioDialogScaffold';
import { StudioButton } from '../../../components/ui/StudioButton';
import { StudioCheckbox } from '../../../components/ui/StudioCheckbox';
import { StudioInlineAlert } from '../../../components/ui/StudioInlineAlert';
import { StudioApi } from '../../../ipc/bindings';
import { notify } from '../../../stores/useNotificationStore';
import { useTranslation } from '../../../i18n';
import { readErrorMessage } from '../../../utils/errorMessage';
import type {
  WorkspaceImportCandidate,
  WorkspaceImportItemRequest,
  WorkspaceImportScanResult,
} from '../../../types/ipc';
import { WorkspaceImportRow, type WorkspaceRowSelection } from './WorkspaceImportRow';

const LAST_SOURCE_STORAGE_KEY = 'agy_studio_last_workspace_import_source';

interface WorkspaceImportDialogProps {
  onDismiss: () => void;
  onImported: () => Promise<void>;
}

function buildInitialSelections(items: WorkspaceImportCandidate[]): Record<string, WorkspaceRowSelection> {
  const next: Record<string, WorkspaceRowSelection> = {};
  for (const item of items) {
    const targetKey =
      item.recommended_action === 'update' || item.recommended_action === 'up_to_date'
        ? item.recommended_project_id || 'create'
        : 'create';
    const checked = item.recommended_action === 'update' || item.recommended_action === 'create';
    next[item.workspace_file] = { checked, targetKey, customName: item.display_name };
  }
  return next;
}

function isRowSyncable(item: WorkspaceImportCandidate, sel?: WorkspaceRowSelection): boolean {
  if (item.recommended_action === 'invalid') return false;
  const key = sel?.targetKey ?? 'create';
  if (key === 'create') return true;
  return !item.candidates.find((c) => c.project_id === key)?.exact_match;
}

function sortWorkspaceItems(items: WorkspaceImportCandidate[]): WorkspaceImportCandidate[] {
  const rank = (action: string) =>
    action === 'update' || action === 'create' ? 0 : action === 'invalid' ? 1 : 2;
  return [...items].sort((a, b) => rank(a.recommended_action) - rank(b.recommended_action));
}

function buildApplyRequests(
  items: WorkspaceImportCandidate[],
  selections: Record<string, WorkspaceRowSelection>,
): WorkspaceImportItemRequest[] {
  const requests: WorkspaceImportItemRequest[] = [];
  for (const item of items) {
    const sel = selections[item.workspace_file];
    if (!sel?.checked || !isRowSyncable(item, sel)) continue;
    if (sel.targetKey === 'create') {
      requests.push({
        workspace_file: item.workspace_file,
        action: 'create',
        project_name: (sel.customName || item.display_name).trim() || item.display_name,
      });
    } else {
      requests.push({
        workspace_file: item.workspace_file,
        action: 'update',
        target_project_id: sel.targetKey,
      });
    }
  }
  return requests;
}

function findTargetConflicts(
  items: WorkspaceImportCandidate[],
  selections: Record<string, WorkspaceRowSelection>,
): { conflictFiles: Set<string>; conflictProjectNames: string[] } {
  const byProject = new Map<string, { name: string; files: string[] }>();
  for (const item of items) {
    const sel = selections[item.workspace_file];
    if (!sel?.checked || sel.targetKey === 'create' || !isRowSyncable(item, sel)) continue;
    const cand = item.candidates.find((c) => c.project_id === sel.targetKey);
    const entry = byProject.get(sel.targetKey) ?? { name: cand?.project_name || sel.targetKey, files: [] };
    entry.files.push(item.workspace_file);
    byProject.set(sel.targetKey, entry);
  }
  const conflictFiles = new Set<string>();
  const conflictProjectNames: string[] = [];
  for (const { name, files } of byProject.values()) {
    if (files.length > 1) {
      conflictProjectNames.push(name);
      files.forEach((f) => conflictFiles.add(f));
    }
  }
  return { conflictFiles, conflictProjectNames };
}

function useWorkspaceImportState(onImported: () => Promise<void>) {
  const { t } = useTranslation();
  const [scanResult, setScanResult] = useState<WorkspaceImportScanResult | null>(null);
  const [selections, setSelections] = useState<Record<string, WorkspaceRowSelection>>({});
  const [expandedFiles, setExpandedFiles] = useState<Set<string>>(new Set());
  const [isScanning, setIsScanning] = useState(false);
  const [isApplying, setIsApplying] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  const runScan = useCallback(async (sourcePath: string) => {
    setIsScanning(true);
    setErrorMsg(null);
    try {
      const result = await StudioApi.scanWorkspaceImportSource(sourcePath);
      const sorted = sortWorkspaceItems(result.items);
      setScanResult({ ...result, items: sorted });
      setSelections(buildInitialSelections(sorted));
      setExpandedFiles(new Set());
      try {
        window.localStorage.setItem(LAST_SOURCE_STORAGE_KEY, result.source_path);
      } catch {
        // 忽略本地存储不可用场景
      }
    } catch (err: unknown) {
      setErrorMsg(readErrorMessage(err) || t('sessionsImportWorkspaceScanFailed'));
    } finally {
      setIsScanning(false);
    }
  }, [t]);

  useEffect(() => {
    try {
      const saved = window.localStorage.getItem(LAST_SOURCE_STORAGE_KEY)?.trim();
      if (saved) void runScan(saved);
    } catch {
      // 忽略本地存储不可用场景
    }
  }, [runScan]);

  const pickSource = async (mode: 'dir' | 'file') => {
    try {
      const picked =
        mode === 'dir'
          ? await StudioApi.pickWorkspaceImportDirectory(t('sessionsImportWorkspacePickDirInitial'))
          : await StudioApi.pickWorkspaceImportFile(t('sessionsImportWorkspacePickFileInitial'));
      if (picked) await runScan(picked);
    } catch (err: unknown) {
      setErrorMsg(readErrorMessage(err) || t('sessionsImportWorkspaceScanFailed'));
    }
  };

  const items = scanResult?.items ?? [];
  const selectedRequests = useMemo(() => buildApplyRequests(items, selections), [items, selections]);

  const applySelected = async () => {
    if (selectedRequests.length === 0 || isApplying) return;
    setIsApplying(true);
    setErrorMsg(null);
    try {
      const res = await StudioApi.applyWorkspaceImport(selectedRequests);
      if (res.failed === 0 && res.succeeded > 0) {
        notify.success(t('sessionsImportWorkspaceSuccess', { count: res.succeeded }));
      } else if (res.succeeded > 0 && res.failed > 0) {
        const detail = res.applied.find((a) => a.error)?.error ?? '';
        notify.warning(t('sessionsImportWorkspacePartial', { ok: res.succeeded, fail: res.failed, detail }));
      } else {
        setErrorMsg(res.applied.find((a) => a.error)?.error || t('sessionsImportWorkspaceApplyFailed'));
      }
      if (res.succeeded > 0) {
        await onImported();
        if (scanResult?.source_path) await runScan(scanResult.source_path);
      }
    } catch (err: unknown) {
      setErrorMsg(readErrorMessage(err) || t('sessionsImportWorkspaceApplyFailed'));
    } finally {
      setIsApplying(false);
    }
  };

  return {
    scanResult,
    items,
    selections,
    setSelections,
    expandedFiles,
    setExpandedFiles,
    isScanning,
    isApplying,
    errorMsg,
    selectedRequests,
    runScan,
    pickSource,
    applySelected,
  };
}

function useWorkspaceImportSelectionActions(
  items: WorkspaceImportCandidate[],
  setSelections: React.Dispatch<React.SetStateAction<Record<string, WorkspaceRowSelection>>>,
  setExpandedFiles: React.Dispatch<React.SetStateAction<Set<string>>>,
) {
  const toggleAll = (checked: boolean) => {
    setSelections((prev) => {
      const next = { ...prev };
      for (const item of items) {
        const cur = next[item.workspace_file] ?? { checked: false, targetKey: 'create' };
        next[item.workspace_file] = { ...cur, checked: isRowSyncable(item, cur) ? checked : false };
      }
      return next;
    });
  };
  const toggleRow = (wsFile: string) => {
    setSelections((prev) => {
      const cur = prev[wsFile] ?? { checked: false, targetKey: 'create' };
      return { ...prev, [wsFile]: { ...cur, checked: !cur.checked } };
    });
  };
  const changeTarget = (item: WorkspaceImportCandidate, targetKey: string) => {
    const target = item.candidates.find((c) => c.project_id === targetKey);
    const checked = targetKey === 'create' || !target?.exact_match;
    setSelections((prev) => ({
      ...prev,
      [item.workspace_file]: {
        customName: prev[item.workspace_file]?.customName ?? item.display_name,
        targetKey,
        checked,
      },
    }));
  };
  const changeCustomName = (wsFile: string, customName: string) => {
    setSelections((prev) => ({
      ...prev,
      [wsFile]: { ...(prev[wsFile] ?? { checked: true, targetKey: 'create' }), customName },
    }));
  };
  const toggleExpanded = (wsFile: string) => {
    setExpandedFiles((prev) => {
      const next = new Set(prev);
      if (next.has(wsFile)) next.delete(wsFile);
      else next.add(wsFile);
      return next;
    });
  };
  return { toggleAll, toggleRow, changeTarget, changeCustomName, toggleExpanded };
}

export const WorkspaceImportDialog: React.FC<WorkspaceImportDialogProps> = ({
  onDismiss,
  onImported,
}) => {
  const { s, t } = useTranslation();
  const state = useWorkspaceImportState(onImported);
  const { scanResult, items, selections, setSelections, expandedFiles, setExpandedFiles } = state;
  const actions = useWorkspaceImportSelectionActions(items, setSelections, setExpandedFiles);

  const syncableItems = useMemo(
    () => items.filter((item) => isRowSyncable(item, selections[item.workspace_file])),
    [items, selections],
  );
  const conflicts = useMemo(() => findTargetConflicts(items, selections), [items, selections]);
  const allSyncableChecked = syncableItems.length > 0 && state.selectedRequests.length === syncableItems.length;
  const submitDisabled =
    state.selectedRequests.length === 0 || state.isScanning || conflicts.conflictProjectNames.length > 0;

  return (
    <StudioDialogScaffold
      title={t('sessionsImportWorkspaceTitle')}
      subtitle={t('sessionsImportWorkspaceSubtitle')}
      icon={<FolderPlus size={20} />}
      maxWidth={860}
      onDismiss={onDismiss}
      actionsClassName="justify-between"
      actions={
        <>
          <span className="text-xs text-[var(--studio-text-tertiary)]">
            {state.selectedRequests.length > 0
              ? t('sessionsImportWorkspaceFooterHint', { count: state.selectedRequests.length })
              : t('sessionsImportWorkspaceFooterNone')}
          </span>
          <div className="flex items-center gap-2 shrink-0">
            <StudioButton variant="outlined" onClick={onDismiss} disabled={state.isApplying}>
              {t('commonCancel')}
            </StudioButton>
            <StudioButton onClick={state.applySelected} disabled={submitDisabled} loading={state.isApplying}>
              {state.isApplying
                ? t('sessionsImportWorkspaceSubmitting')
                : state.selectedRequests.length > 0
                  ? t('sessionsImportWorkspaceSubmitCount', { count: state.selectedRequests.length })
                  : t('sessionsImportWorkspaceSubmit')}
            </StudioButton>
          </div>
        </>
      }
    >
      <div className="flex flex-col gap-3 py-1">
        <WorkspaceSourceBar
          sourcePath={scanResult?.source_path ?? ''}
          isBusy={state.isScanning || state.isApplying}
          onPickDirectory={() => void state.pickSource('dir')}
          onPickFile={() => void state.pickSource('file')}
          onRescan={() => scanResult?.source_path && void state.runScan(scanResult.source_path)}
        />

        {state.errorMsg && <StudioInlineAlert variant="error" compact>{state.errorMsg}</StudioInlineAlert>}
        {conflicts.conflictProjectNames.length > 0 && (
          <StudioInlineAlert variant="warning" compact>
            {t('sessionsImportWorkspaceConflictNotice', { names: conflicts.conflictProjectNames.join(s.usageListSeparator) })}
          </StudioInlineAlert>
        )}

        {state.isScanning ? (
          <div className="py-12 text-center text-xs text-[var(--studio-text-tertiary)]">
            {t('sessionsImportWorkspaceScanning')}
          </div>
        ) : !scanResult ? (
          <WorkspaceImportEmptyState
            onPickDirectory={() => void state.pickSource('dir')}
            onPickFile={() => void state.pickSource('file')}
          />
        ) : items.length === 0 ? (
          <div className="py-10 text-center text-xs text-[var(--studio-text-tertiary)]">
            {t('sessionsImportWorkspaceNoFiles')}
          </div>
        ) : (
          <WorkspaceImportList
            items={items}
            selections={selections}
            expandedFiles={expandedFiles}
            conflictFiles={conflicts.conflictFiles}
            pendingCount={syncableItems.length}
            syncedCount={items.length - syncableItems.length}
            allSyncableChecked={allSyncableChecked}
            isApplying={state.isApplying}
            onToggleAll={actions.toggleAll}
            onToggleRow={actions.toggleRow}
            onChangeTarget={actions.changeTarget}
            onChangeCustomName={actions.changeCustomName}
            onToggleExpanded={actions.toggleExpanded}
          />
        )}
      </div>
    </StudioDialogScaffold>
  );
};

interface WorkspaceImportListProps {
  items: WorkspaceImportCandidate[];
  selections: Record<string, WorkspaceRowSelection>;
  expandedFiles: Set<string>;
  conflictFiles: Set<string>;
  pendingCount: number;
  syncedCount: number;
  allSyncableChecked: boolean;
  isApplying: boolean;
  onToggleAll: (checked: boolean) => void;
  onToggleRow: (wsFile: string) => void;
  onChangeTarget: (item: WorkspaceImportCandidate, targetKey: string) => void;
  onChangeCustomName: (wsFile: string, name: string) => void;
  onToggleExpanded: (wsFile: string) => void;
}

const WorkspaceImportList: React.FC<WorkspaceImportListProps> = ({
  items,
  selections,
  expandedFiles,
  conflictFiles,
  pendingCount,
  syncedCount,
  allSyncableChecked,
  isApplying,
  onToggleAll,
  onToggleRow,
  onChangeTarget,
  onChangeCustomName,
  onToggleExpanded,
}) => {
  const { t } = useTranslation();
  return (
    <div
      className="overflow-hidden rounded-2xl border"
      style={{
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 85%, transparent)',
        backgroundColor: 'var(--md-sys-color-surface)',
      }}
    >
      <div
        className="grid grid-cols-[24px_minmax(170px,1fr)_minmax(275px,340px)_92px_20px] items-center gap-3 border-b px-4 py-2 text-[11px] font-medium text-[var(--studio-text-tertiary)]"
        style={{
          borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 75%, transparent)',
          backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-container) 70%, transparent)',
        }}
      >
        <div className="flex items-center justify-center">
          <StudioCheckbox
            checked={allSyncableChecked}
            disabled={pendingCount === 0 || isApplying}
            onCheckedChange={onToggleAll}
            aria-label={t('sessionsImportWorkspaceSelectAll')}
          />
        </div>
        <div className="flex items-center gap-2 min-w-0">
          <span>{t('sessionsImportWorkspaceColFile')}</span>
          <span className="truncate font-normal tabular-nums text-[var(--studio-text-muted)]">
            {pendingCount > 0 ? t('sessionsImportWorkspaceSummaryPending', { count: pendingCount }) : ''}
            {pendingCount > 0 && syncedCount > 0 ? ' · ' : ''}
            {syncedCount > 0 ? t('sessionsImportWorkspaceSummarySynced', { count: syncedCount }) : ''}
          </span>
        </div>
        <div>{t('sessionsImportWorkspaceColTarget')}</div>
        <div className="text-right">{t('sessionsImportWorkspaceColChange')}</div>
        <div />
      </div>

      <div>
        {items.map((item) => (
          <WorkspaceImportRow
            key={item.workspace_file}
            item={item}
            selection={selections[item.workspace_file] ?? { checked: false, targetKey: 'create' }}
            expanded={expandedFiles.has(item.workspace_file)}
            hasConflict={conflictFiles.has(item.workspace_file)}
            disabled={isApplying}
            onToggleChecked={() => onToggleRow(item.workspace_file)}
            onChangeTarget={(key) => onChangeTarget(item, key)}
            onChangeCustomName={(name) => onChangeCustomName(item.workspace_file, name)}
            onToggleExpanded={() => onToggleExpanded(item.workspace_file)}
          />
        ))}
      </div>
    </div>
  );
};

interface WorkspaceSourceBarProps {
  sourcePath: string;
  isBusy: boolean;
  onPickDirectory: () => void;
  onPickFile: () => void;
  onRescan: () => void;
}

const WorkspaceSourceBar: React.FC<WorkspaceSourceBarProps> = ({
  sourcePath,
  isBusy,
  onPickDirectory,
  onPickFile,
  onRescan,
}) => {
  const { t } = useTranslation();
  return (
    <div
      className="flex items-center justify-between gap-3 rounded-xl px-3 py-2"
      style={{ backgroundColor: 'var(--md-sys-color-surface-container)' }}
    >
      <div className="flex min-w-0 flex-1 items-center gap-2">
        <FolderOpen size={14} className="shrink-0 text-[var(--studio-text-muted)]" />
        <span
          className="min-w-0 truncate font-mono text-xs text-[var(--studio-text-secondary)]"
          title={sourcePath}
        >
          {sourcePath || t('sessionsImportWorkspaceEmptyTitle')}
        </span>
        {sourcePath && (
          <button
            type="button"
            disabled={isBusy}
            onClick={onRescan}
            title={t('sessionsImportWorkspaceRescan')}
            aria-label={t('sessionsImportWorkspaceRescan')}
            className="flex h-6 w-6 shrink-0 items-center justify-center rounded-md text-[var(--studio-text-tertiary)] transition-[background-color,color] duration-150 hover:bg-black/5 hover:text-[var(--studio-text-primary)] dark:hover:bg-white/10 cursor-pointer disabled:opacity-40"
          >
            <RefreshCw size={12} className={isBusy ? 'animate-spin' : ''} />
          </button>
        )}
      </div>
      <div className="flex items-center gap-1.5 shrink-0">
        <StudioButton variant="outlined" size="xs" icon={<FolderOpen size={12} />} disabled={isBusy} onClick={onPickDirectory}>
          {t('sessionsImportWorkspacePickDir')}
        </StudioButton>
        <StudioButton variant="outlined" size="xs" icon={<FileCode2 size={12} />} disabled={isBusy} onClick={onPickFile}>
          {t('sessionsImportWorkspacePickFile')}
        </StudioButton>
      </div>
    </div>
  );
};

interface WorkspaceImportEmptyStateProps {
  onPickDirectory: () => void;
  onPickFile: () => void;
}

const WorkspaceImportEmptyState: React.FC<WorkspaceImportEmptyStateProps> = ({
  onPickDirectory,
  onPickFile,
}) => {
  const { t } = useTranslation();
  return (
    <div
      className="flex flex-col items-center justify-center gap-3 rounded-2xl border border-dashed px-6 py-12 text-center"
      style={{ borderColor: 'var(--md-sys-color-outline-variant)' }}
    >
      <div className="text-sm font-semibold text-[var(--studio-text-primary)]">
        {t('sessionsImportWorkspaceEmptyTitle')}
      </div>
      <p className="max-w-md text-xs text-[var(--studio-text-tertiary)]">
        {t('sessionsImportWorkspaceEmptyHint')}
      </p>
      <div className="mt-1 flex items-center gap-2">
        <StudioButton variant="tonal" size="sm" icon={<FolderOpen size={14} />} onClick={onPickDirectory}>
          {t('sessionsImportWorkspacePickDirInitial')}
        </StudioButton>
        <StudioButton variant="outlined" size="sm" icon={<FileCode2 size={14} />} onClick={onPickFile}>
          {t('sessionsImportWorkspacePickFileInitial')}
        </StudioButton>
      </div>
    </div>
  );
};
