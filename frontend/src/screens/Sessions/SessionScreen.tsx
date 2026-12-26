import React, { useState, useCallback, useMemo } from 'react';
import { FolderPlus, HardDrive } from 'lucide-react';
import { PageHeader } from '../../components/layout/PageHeader';
import { StudioButton } from '../../components/ui/StudioButton';
import { StudioTooltip } from '../../components/ui/StudioTooltip';
import { AnimatedCount } from '../../components/motion/AnimatedCount';
import { formatBytes } from '../../utils/format';
import { SessionMasterList } from './components/SessionMasterList';
import { RenameDialog } from './dialogs/RenameDialog';
import { MoveWorkspaceDialog } from './dialogs/MoveWorkspaceDialog';
import { SessionCleanupRuleDialog } from './dialogs/SessionCleanupRuleDialog';
import { WorkspaceImportDialog } from './dialogs/WorkspaceImportDialog';
import { SessionHandoffDialog } from './dialogs/SessionHandoffDialog';
import {
  DEFAULT_SESSION_FILTER,
  type SessionFilter,
  type SessionSummary,
  type SessionUiState,
} from '../../domain/session/types';
import { updateFilter, sanitizeWorkspacePath } from '../../domain/session/filterAndSorter';
import { useSessionPageState } from './hooks/useSessionPageState';
import { useSessionSelection } from './hooks/useSessionSelection';
import { useSessionMutations } from './hooks/useSessionMutations';

function useSessionDialogs() {
  const [renameTargetSession, setRenameTargetSession] = useState<SessionSummary | null>(null);
  const [moveTargetSessions, setMoveTargetSessions] = useState<SessionSummary[] | null>(null);
  const [showCleanupRuleDialog, setShowCleanupRuleDialog] = useState(false);
  const [showWorkspaceImportDialog, setShowWorkspaceImportDialog] = useState(false);
  const [handoffTargetSession, setHandoffTargetSession] = useState<SessionSummary | null>(null);

  return {
    renameTargetSession, setRenameTargetSession, moveTargetSessions, setMoveTargetSessions,
    showCleanupRuleDialog, setShowCleanupRuleDialog, showWorkspaceImportDialog, setShowWorkspaceImportDialog,
    handoffTargetSession, setHandoffTargetSession,
  };
}

/**
 * Antigravity Studio 桌面端会话管理主屏 (SessionScreen)。
 */
export const SessionScreen: React.FC = () => {
  const dialogs = useSessionDialogs();
  const { renameTargetSession, moveTargetSessions, setShowWorkspaceImportDialog, setShowCleanupRuleDialog,
    setRenameTargetSession, setMoveTargetSessions, setHandoffTargetSession } = dialogs;
  const {
    setUiState, uncategorizedLabel, uiState, loadSessionsAfterMutation, t,
    sourceDetectionIncomplete, sessionsError, isRefreshing, loadSessions,
    handleAutoRefreshIntervalChange
  } = useSessionPageState(dialogs);

  const {
    handleFilterChange, handleSourceTabChange, handleToggleBatchMode,
    handleToggleAllGroups, handleToggleGroupExpanded,
    handleToggleSelectGroup, handleToggleSelectSession,
    handleSelectAllVisible, handleClearSelection, handleResetCleanupRule,
    handleApplyCleanupAndSelectAll
  } = useSessionSelection({ setUiState, uncategorizedLabel, uiState });
  // 打开重命名 / 迁移弹窗：保持引用稳定，避免整列表重渲染
  const handleOpenRename = useCallback((session: SessionSummary) => setRenameTargetSession(session), []);
  const handleOpenMove = useCallback((session: SessionSummary) => setMoveTargetSessions([session]), []);
  const handleOpenHandoff = useCallback((session: SessionSummary) => setHandoffTargetSession(session), []);
  const {
    handleReveal, handleDeleteSession, handleBatchDelete, handleTogglePin,
    handleConfirmRename, handleConfirmMove
  } = useSessionMutations({
    loadSessionsAfterMutation,
    renameTargetSession,
    moveTargetSessions,
    sessions: uiState.sessions,
  });

  const total = uiState.sessions.length;
  const filtered = uiState.filteredSessions.length;
  const countBadge = filtered === total ? String(total) : `${filtered} / ${total}`;
  const sizeSummary = useSessionSizeSummary(uiState.sessions, uiState.filteredSessions, t);

  const workspaceSessionCounts = useWorkspaceSessionCounts(uiState.sessions);

  return (
    <div className="flex h-full w-full flex-col gap-3 overflow-hidden px-4 sm:px-5 pb-2">
      <SessionPageHeader
        title={t('sessionsTitle')}
        countBadge={countBadge}
        sizeBadge={sizeSummary?.badge}
        sizeTooltip={sizeSummary?.tooltip}
        importLabel={t('sessionsImportWorkspaceAction')}
        onOpenImport={() => setShowWorkspaceImportDialog(true)}
      />

      {/* 2. 会话管理主列表 */}
      <div className="flex-1 overflow-hidden">
        <SessionMasterList
          state={uiState}
          sourceDetectionIncomplete={sourceDetectionIncomplete}
          sessionsError={sessionsError}
          workspaceSessionCounts={workspaceSessionCounts}
          isRefreshing={isRefreshing}
          onFilterChange={handleFilterChange}
          onSourceTabChange={handleSourceTabChange}
          onRefresh={loadSessions}
          onAutoRefreshIntervalChange={handleAutoRefreshIntervalChange}
          onToggleBatchMode={handleToggleBatchMode}
          onToggleAllGroups={handleToggleAllGroups}
          onToggleGroupExpanded={handleToggleGroupExpanded}
          onToggleSelectGroup={handleToggleSelectGroup}
          onToggleSelectSession={handleToggleSelectSession}
          onSelectAllVisible={handleSelectAllVisible}
          onClearSelection={handleClearSelection}
          onRename={handleOpenRename}
          onMove={handleOpenMove}
          onHandoff={handleOpenHandoff}
          onBatchMove={(sessions) => setMoveTargetSessions(sessions)}
          onReveal={handleReveal}
          onDelete={handleDeleteSession}
          onBatchDelete={handleBatchDelete}
          onTogglePin={handleTogglePin}
          onOpenCleanupRuleDialog={() => setShowCleanupRuleDialog(true)}
          onResetCleanupRule={handleResetCleanupRule}
          onApplyCleanupAndSelectAll={handleApplyCleanupAndSelectAll}
        />
      </div>

      <SessionPageDialogs
        {...dialogs}
        handleConfirmRename={handleConfirmRename}
        uiState={uiState}
        workspaceSessionCounts={workspaceSessionCounts}
        handleConfirmMove={handleConfirmMove}
        loadSessionsAfterMutation={loadSessionsAfterMutation}
        handleFilterChange={handleFilterChange}
        setUiState={setUiState}
        uncategorizedLabel={uncategorizedLabel}
      />
    </div>
  );
};

function useSessionSizeSummary(
  sessions: SessionSummary[],
  filteredSessions: SessionSummary[],
  t: ReturnType<typeof useSessionPageState>['t'],
) {
  return useMemo(() => {
    let totalBytes = 0;
    for (const s of sessions) totalBytes += s.sizeBytes || 0;
    if (totalBytes <= 0) return null;

    const totalText = formatBytes(totalBytes);
    if (filteredSessions.length === sessions.length) {
      return {
        badge: totalText,
        tooltip: t('sessionsTotalStorageTooltip', { count: sessions.length, size: totalText }),
      };
    }

    let filteredBytes = 0;
    for (const s of filteredSessions) filteredBytes += s.sizeBytes || 0;
    const filteredText = formatBytes(filteredBytes);
    return {
      badge: `${filteredText} / ${totalText}`,
      tooltip: t('sessionsFilteredStorageTooltip', {
        filteredCount: filteredSessions.length,
        filteredSize: filteredText,
        totalCount: sessions.length,
        totalSize: totalText,
      }),
    };
  }, [sessions, filteredSessions, t]);
}

function useWorkspaceSessionCounts(sessions: SessionSummary[]) {
  return useMemo(() => {
    const map: Record<string, number> = {};
    for (const s of sessions) {
      const clean = sanitizeWorkspacePath(s.workspacePath);
      map[clean] = (map[clean] || 0) + 1;
    }
    return map;
  }, [sessions]);
}

function SessionPageHeader({
  title,
  countBadge,
  sizeBadge,
  sizeTooltip,
  importLabel,
  onOpenImport,
}: {
  title: string;
  countBadge: string;
  sizeBadge?: string;
  sizeTooltip?: string;
  importLabel: string;
  onOpenImport?: () => void;
}) {
  return (
    <PageHeader
      title={title}
      className="-mx-4 titlebar-px-4 pt-4 pb-0 sm:-mx-5 sm:titlebar-px-5"
      badge={
        <div className="flex items-center gap-2 shrink-0">
          <AnimatedCount
            value={countBadge}
            className="rounded-full bg-[color-mix(in_srgb,var(--md-sys-color-primary)_10%,transparent)] px-2.5 py-0.5 text-sm font-semibold tabular-nums text-[var(--studio-text-accent)]"
          />
          {sizeBadge && (
            <StudioTooltip position="below" text={sizeTooltip || ''} enabled={Boolean(sizeTooltip)}>
              <span className="inline-flex items-center gap-1.5 rounded-full border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_60%,transparent)] bg-[var(--md-sys-color-surface-container-high)]/75 px-2.5 py-0.5 font-mono text-xs font-medium tabular-nums text-[var(--studio-text-secondary)] whitespace-nowrap cursor-default">
                <HardDrive size={12} className="shrink-0 text-[var(--studio-icon-muted)]" />
                <span>{sizeBadge}</span>
              </span>
            </StudioTooltip>
          )}
        </div>
      }
      actions={
        onOpenImport ? (
          <StudioButton variant="tonal" size="sm" icon={<FolderPlus size={14} />} onClick={onOpenImport}>
            {importLabel}
          </StudioButton>
        ) : undefined
      }
    />
  );
}

interface SessionPageDialogsProps {
  renameTargetSession: SessionSummary | null;
  setRenameTargetSession: React.Dispatch<React.SetStateAction<SessionSummary | null>>;
  handleConfirmRename: (newTitle: string) => Promise<void>;
  moveTargetSessions: SessionSummary[] | null;
  uiState: SessionUiState;
  workspaceSessionCounts: Record<string, number>;
  setMoveTargetSessions: React.Dispatch<React.SetStateAction<SessionSummary[] | null>>;
  handleConfirmMove: (targetWorkspace: string) => Promise<void>;
  showCleanupRuleDialog: boolean;
  setShowCleanupRuleDialog: React.Dispatch<React.SetStateAction<boolean>>;
  showWorkspaceImportDialog: boolean;
  setShowWorkspaceImportDialog: React.Dispatch<React.SetStateAction<boolean>>;
  handoffTargetSession: SessionSummary | null;
  setHandoffTargetSession: React.Dispatch<React.SetStateAction<SessionSummary | null>>;
  loadSessionsAfterMutation: () => Promise<void>;
  handleFilterChange: (newFilter: SessionFilter) => void;
  setUiState: React.Dispatch<React.SetStateAction<SessionUiState>>;
  uncategorizedLabel: string;
}

function SessionPageDialogs({
  renameTargetSession,
  setRenameTargetSession,
  handleConfirmRename,
  moveTargetSessions,
  uiState,
  workspaceSessionCounts,
  setMoveTargetSessions,
  handleConfirmMove,
  showCleanupRuleDialog,
  setShowCleanupRuleDialog,
  showWorkspaceImportDialog,
  setShowWorkspaceImportDialog,
  handoffTargetSession,
  setHandoffTargetSession,
  loadSessionsAfterMutation,
  handleFilterChange,
  setUiState,
  uncategorizedLabel,
}: SessionPageDialogsProps) {
  return (
    <>
      {/* 3. 重命名对话框 */}
      {renameTargetSession && (
        <RenameDialog
          session={renameTargetSession}
          onDismiss={() => setRenameTargetSession(null)}
          onConfirm={handleConfirmRename}
        />
      )}

      {/* 4. 迁移工作区对话框 */}
      {moveTargetSessions && moveTargetSessions.length > 0 && (
        <MoveWorkspaceDialog
          sessions={moveTargetSessions}
          availableWorkspaces={uiState.availableWorkspaces}
          workspaceSessionCounts={workspaceSessionCounts}
          onDismiss={() => setMoveTargetSessions(null)}
          onConfirm={handleConfirmMove}
        />
      )}

      {/* 5. 清理规则对话框 */}
      {showCleanupRuleDialog && (
        <SessionCleanupRuleDialog
          currentRule={uiState.currentFilter.cleanupRule}
          allSessions={uiState.sessions}
          onDismiss={() => setShowCleanupRuleDialog(false)}
          onApplyRule={(rule) => {
            handleFilterChange({ ...uiState.currentFilter, cleanupRule: rule });
          }}
          onApplyAndBatchSelect={(rule, selectedIds) => {
            setUiState((prev) => ({
              ...updateFilter(prev, { ...prev.currentFilter, cleanupRule: rule }, prev.activeSourceTab, false, uncategorizedLabel),
              selectedSessionIds: selectedIds,
            }));
          }}
          onResetRule={() => {
            handleFilterChange({ ...uiState.currentFilter, cleanupRule: DEFAULT_SESSION_FILTER.cleanupRule });
          }}
        />
      )}

      {/* 6. 导入 .code-workspace 工作区对话框 */}
      {showWorkspaceImportDialog && (
        <WorkspaceImportDialog
          onDismiss={() => setShowWorkspaceImportDialog(false)}
          onImported={loadSessionsAfterMutation}
        />
      )}

      {/* 7. 跨端会话接力对话框 */}
      {handoffTargetSession && (
        <SessionHandoffDialog
          session={handoffTargetSession}
          onDismiss={() => setHandoffTargetSession(null)}
          onCompleted={loadSessionsAfterMutation}
        />
      )}
    </>
  );
}
