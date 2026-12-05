import React, { useState, useCallback, useMemo } from 'react';
import { PageHeader } from '../../components/layout/PageHeader';
import { AnimatedCount } from '../../components/motion/AnimatedCount';
import { SessionMasterList } from './components/SessionMasterList';
import { RenameDialog } from './dialogs/RenameDialog';
import { MoveWorkspaceDialog } from './dialogs/MoveWorkspaceDialog';
import { SessionCleanupRuleDialog } from './dialogs/SessionCleanupRuleDialog';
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

/**
 * Antigravity Studio 桌面端会话管理主屏 (SessionScreen)。
 */
export const SessionScreen: React.FC = () => {
  // 弹窗状态
  const [renameTargetSession, setRenameTargetSession] = useState<SessionSummary | null>(null);
  const [moveTargetSessions, setMoveTargetSessions] = useState<SessionSummary[] | null>(null);
  const [showCleanupRuleDialog, setShowCleanupRuleDialog] = useState(false);

  const {
    setUiState, uncategorizedLabel, uiState, loadSessionsAfterMutation, t,
    sourceDetectionIncomplete, sessionsError, isRefreshing, loadSessions,
    handleAutoRefreshIntervalChange
  } = useSessionPageState({ renameTargetSession, moveTargetSessions, showCleanupRuleDialog });

  const {
    handleFilterChange, handleSourceTabChange, handleToggleBatchMode,
    handleToggleAllGroups, handleToggleGroupExpanded,
    handleToggleSelectGroup, handleToggleSelectSession,
    handleSelectAllVisible, handleClearSelection, handleResetCleanupRule,
    handleApplyCleanupAndSelectAll
  } = useSessionSelection({ setUiState, uncategorizedLabel, uiState });
  // 打开重命名 / 迁移弹窗：保持引用稳定，避免整列表重渲染
  const handleOpenRename = useCallback((session: SessionSummary) => {
    setRenameTargetSession(session);
  }, []);

  const handleOpenMove = useCallback((session: SessionSummary) => {
    setMoveTargetSessions([session]);
  }, []);

  const {
    handleReveal, handleDeleteSession, handleBatchDelete, handleTogglePin,
    handleConfirmRename, handleConfirmMove
  } = useSessionMutations({
    loadSessionsAfterMutation,
    renameTargetSession,
    moveTargetSessions,
    sessions: uiState.sessions,
  });
  // 标题总数 Badge
  const countBadge = useMemo(() => {
    const total = uiState.sessions.length;
    const filtered = uiState.filteredSessions.length;
    return filtered !== total ? `${filtered} / ${total}` : `${total}`;
  }, [uiState.sessions.length, uiState.filteredSessions.length]);

  // 各工作区会话数统计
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
      {/* 1. 顶部大标题与 Badge 计数 */}
      <PageHeader
        title={t('sessionsTitle') || '会话管理'}
        className="-mx-4 px-4 pt-4 pb-0 sm:-mx-5 sm:px-5"
        badge={
          <AnimatedCount
            value={countBadge}
            className="rounded-full bg-[color-mix(in_srgb,var(--md-sys-color-primary,#0284C7)_10%,transparent)] px-2.5 py-0.5 text-sm font-semibold tabular-nums text-[var(--studio-text-accent)]"
          />
        }
      />

      {/* 2. 会话管理主列表 */}
      <div className="flex-1 overflow-hidden">
        <SessionMasterList
          state={uiState}
          sourceDetectionIncomplete={sourceDetectionIncomplete}
          sessionsError={sessionsError}
          countBadge={countBadge}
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
        handleFilterChange={handleFilterChange}
        setUiState={setUiState}
        uncategorizedLabel={uncategorizedLabel}
      />
    </div>
  );
};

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
    </>
  );
}
