import React, { useState, useCallback, useMemo } from 'react';
import { FolderPlus } from 'lucide-react';
import { PageHeader } from '../../components/layout/PageHeader';
import { StudioButton } from '../../components/ui/StudioButton';
import { AnimatedCount } from '../../components/motion/AnimatedCount';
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
import { useConfigStore } from '../../stores/useConfigStore';
import { useSessionPageState } from './hooks/useSessionPageState';
import { useSessionSelection } from './hooks/useSessionSelection';
import { useSessionMutations } from './hooks/useSessionMutations';

/**
 * Antigravity Studio 桌面端会话管理主屏 (SessionScreen)。
 */
export const SessionScreen: React.FC = () => {
  const developerMode = useConfigStore((state) => Boolean(state.config?.developer_mode));
  const [renameTargetSession, setRenameTargetSession] = useState<SessionSummary | null>(null);
  const [moveTargetSessions, setMoveTargetSessions] = useState<SessionSummary[] | null>(null);
  const [showCleanupRuleDialog, setShowCleanupRuleDialog] = useState(false);
  const [showWorkspaceImportDialog, setShowWorkspaceImportDialog] = useState(false);
  const [handoffTargetSession, setHandoffTargetSession] = useState<SessionSummary | null>(null);
  const workspaceImportDialogOpen = developerMode && showWorkspaceImportDialog;

  const {
    setUiState, uncategorizedLabel, uiState, loadSessionsAfterMutation, t,
    sourceDetectionIncomplete, sessionsError, isRefreshing, loadSessions,
    handleAutoRefreshIntervalChange
  } = useSessionPageState({
    renameTargetSession, moveTargetSessions, showCleanupRuleDialog,
    showWorkspaceImportDialog: workspaceImportDialogOpen, handoffTargetSession,
  });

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

  const countBadge = useMemo(() => {
    const total = uiState.sessions.length;
    const filtered = uiState.filteredSessions.length;
    return filtered !== total ? `${filtered} / ${total}` : `${total}`;
  }, [uiState.sessions.length, uiState.filteredSessions.length]);

  const workspaceSessionCounts = useMemo(() => {
    const map: Record<string, number> = {};
    for (const s of uiState.sessions) {
      const clean = sanitizeWorkspacePath(s.workspacePath);
      map[clean] = (map[clean] || 0) + 1;
    }
    return map;
  }, [uiState.sessions]);

  return (
    <div className="flex h-full w-full flex-col gap-3 overflow-hidden px-4 sm:px-5 pb-2">
      <SessionPageHeader
        title={t('sessionsTitle')}
        countBadge={countBadge}
        importLabel={t('sessionsImportWorkspaceAction')}
        onOpenImport={developerMode ? () => setShowWorkspaceImportDialog(true) : undefined}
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
        renameTargetSession={renameTargetSession}
        setRenameTargetSession={setRenameTargetSession}
        handleConfirmRename={handleConfirmRename}
        moveTargetSessions={moveTargetSessions}
        uiState={uiState}
        workspaceSessionCounts={workspaceSessionCounts}
        setMoveTargetSessions={setMoveTargetSessions}
        handleConfirmMove={handleConfirmMove}
        showCleanupRuleDialog={showCleanupRuleDialog}
        setShowCleanupRuleDialog={setShowCleanupRuleDialog}
        showWorkspaceImportDialog={workspaceImportDialogOpen}
        setShowWorkspaceImportDialog={setShowWorkspaceImportDialog}
        handoffTargetSession={handoffTargetSession}
        setHandoffTargetSession={setHandoffTargetSession}
        loadSessionsAfterMutation={loadSessionsAfterMutation}
        handleFilterChange={handleFilterChange}
        setUiState={setUiState}
        uncategorizedLabel={uncategorizedLabel}
      />
    </div>
  );
};

function SessionPageHeader({
  title,
  countBadge,
  importLabel,
  onOpenImport,
}: {
  title: string;
  countBadge: string;
  importLabel: string;
  onOpenImport?: () => void;
}) {
  return (
    <PageHeader
      title={title}
      className="-mx-4 px-4 pt-4 pb-0 sm:-mx-5 sm:px-5"
      badge={
        <AnimatedCount
          value={countBadge}
          className="rounded-full bg-[color-mix(in_srgb,var(--md-sys-color-primary)_10%,transparent)] px-2.5 py-0.5 text-sm font-semibold tabular-nums text-[var(--studio-text-accent)]"
        />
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
