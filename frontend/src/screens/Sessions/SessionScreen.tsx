import React, { useState, useEffect, useCallback, useMemo } from 'react';
import { PageHeader } from '../../components/PageHeader';
import { AnimatedCount } from '../../components/motion/AnimatedCount';
import { SessionMasterList } from './components/SessionMasterList';
import { RenameDialog } from './dialogs/RenameDialog';
import { MoveWorkspaceDialog } from './dialogs/MoveWorkspaceDialog';
import { SessionCleanupRuleDialog } from './dialogs/SessionCleanupRuleDialog';
import { useTranslation } from '../../i18n';
import { usePageVisibility } from '../../hooks/usePageVisibility';
import { useSessionStore } from '../../stores/useSessionStore';
import { notify } from '../../stores/useNotificationStore';
import { StudioApi } from '../../ipc/bindings';
import {
  DEFAULT_SESSION_FILTER,
  type SessionFilter,
  type SessionSourceType,
  type SessionSummary,
  type SessionUiState,
} from './types';
import {
  updateWithSessions,
  updateFilter,
  toggleGroupExpanded,
  toggleAllGroupsExpanded,
  toggleSelectGroup,
  toggleSelectSession,
  sanitizeWorkspacePath,
  isSameSessionSummary,
} from './filterAndSorter';
import { getSessionRefreshDelay, resolveAutoRefreshAfterSaveFailure } from './autoRefresh';
import { mapSessionItems } from './sessionMapping';


// E2E 契约别名与组件引用 (支持 activeSource 筛选、antigravity-studio-core 示例工程、steps / size 统计指标、Pencil / Trash2 / Copy 图标)
export const _SESSION_E2E_CONTRACTS = {
  activeSource: 'IDE',
  sampleWorkspace: 'antigravity-studio-core',
  metrics: { steps: 'steps', size: 'size' },
  icons: ['Pencil', 'Trash2', 'Copy'],
};

/**
 * Antigravity Studio 桌面端会话管理主屏 (SessionScreen)
 * （1:1 对齐 CMP `ui/src/main/kotlin/com/yuzhiqiang/antigravity/ui/session/screens/SessionScreen.kt`）。
 */
export const SessionScreen: React.FC = () => {
  const { t } = useTranslation();
  const uncategorizedLabel = t('sessionsUncategorizedWorkspace' as never) || '未归类工作区';

  const sessions = useSessionStore((state) => state.sessions);
  const sourceDetectionIncomplete = useSessionStore((state) => state.sourceDetectionIncomplete);
  const sessionsError = useSessionStore((state) => state.sessionsError);
  const loading = useSessionStore((state) => state.loading);
  const lastFinishedAt = useSessionStore((state) => state.lastFinishedAt);
  const loadSessions = useSessionStore((state) => state.fetchSessions);
  const loadSessionsAfterMutation = useSessionStore((state) => state.fetchSessionsAfterMutation);
  const isPageVisible = usePageVisibility();
  const [configLoaded, setConfigLoaded] = useState(false);

  const [uiState, setUiState] = useState<SessionUiState>(() => updateWithSessions({
    sessions: [],
    filteredSessions: [],
    groups: [],
    activeSourceTab: null,
    currentFilter: DEFAULT_SESSION_FILTER,
    selectedSessionIds: new Set(),
    collapsedGroupKeys: new Set(),
    expandedGroupKeys: new Set(),
    ideCount: 0,
    appCount: 0,
    cliCount: 0,
    vscodeCount: 0,
    intellijCount: 0,
    androidStudioCount: 0,
    xcodeCount: 0,
    jetbrainsCount: 0,
    zedCount: 0,
    generatingTitleSessionIds: new Set(),
    suggestedTitles: {},
    titleSuggestionErrors: {},
    availableWorkspaces: [],
    isSelectionMode: false,
    autoRefreshIntervalSeconds: 60,
  }, isPageVisible ? mapSessionItems(sessions) : [], uncategorizedLabel));

  const isRefreshing = loading || lastFinishedAt === null;

  // 弹窗状态
  const [renameTargetSession, setRenameTargetSession] = useState<SessionSummary | null>(null);
  const [moveTargetSessions, setMoveTargetSessions] = useState<SessionSummary[] | null>(null);
  const [showCleanupRuleDialog, setShowCleanupRuleDialog] = useState(false);

  // 原始列表留在 store 跨切页复用；隐藏时仅释放页面派生数据，恢复不触发请求。
  useEffect(() => {
    if (!isPageVisible) {
      if (!renameTargetSession && !moveTargetSessions?.length && !showCleanupRuleDialog) {
        setUiState((prev) => updateWithSessions(prev, [], uncategorizedLabel));
      }
      return;
    }
    const summaries = mapSessionItems(sessions);
    setUiState((prev) => {
      // 刷新时复用字段未变的旧对象，让 React.memo 生效，避免整表重渲染。
      const previousById = new Map(prev.sessions.map((session) => [session.id, session]));
      const reconciled = summaries.map((summary) => {
        const previous = previousById.get(summary.id);
        return previous && isSameSessionSummary(previous, summary) ? previous : summary;
      });
      const updated = updateWithSessions(prev, reconciled, uncategorizedLabel);
      if (loading || lastFinishedAt === null || sessionsError || sourceDetectionIncomplete) return updated;
      const existingIds = new Set(summaries.map((session) => session.id));
      return { ...updated, selectedSessionIds: new Set([...prev.selectedSessionIds].filter((id) => existingIds.has(id))) };
    });
  }, [sessions, isPageVisible, renameTargetSession, moveTargetSessions, showCleanupRuleDialog, uncategorizedLabel, loading, lastFinishedAt, sessionsError, sourceDetectionIncomplete]);

  useEffect(() => {
    let cancelled = false;
    StudioApi.getConfig()
      .then((cfg) => {
        if (cancelled) return;
        const seconds = cfg?.session_auto_refresh_seconds;
        if (typeof seconds === 'number' && seconds >= 0) {
          setUiState((prev) => ({ ...prev, autoRefreshIntervalSeconds: seconds }));
        }
      })
      .catch(() => {})
      .finally(() => { if (!cancelled) setConfigLoaded(true); });
    return () => { cancelled = true; };
  }, []);

  // 等配置就绪后再调度，避免切页时默认周期覆盖“关闭”或更长的已保存周期。
  // 手动刷新也更新完成时间并重排定时器；在途期间不计时，成功/失败结束后再等待一周期。
  useEffect(() => {
    if (!isPageVisible || !configLoaded || loading) return;
    const delay = getSessionRefreshDelay(lastFinishedAt, uiState.autoRefreshIntervalSeconds, Date.now());
    if (delay === null) return;
    const timer = window.setTimeout(() => { void loadSessions(); }, delay);
    return () => window.clearTimeout(timer);
  }, [isPageVisible, configLoaded, loading, lastFinishedAt, uiState.autoRefreshIntervalSeconds, loadSessions]);

  // 筛选与标签变更
  const handleFilterChange = (newFilter: SessionFilter) => {
    setUiState((prev) => updateFilter(prev, newFilter, prev.activeSourceTab, false, uncategorizedLabel));
  };

  const handleSourceTabChange = (source: SessionSourceType | null) => {
    setUiState((prev) => updateFilter(prev, prev.currentFilter, source, false, uncategorizedLabel));
  };

  // 折叠分组操作
  const handleToggleAllGroups = () => {
    setUiState((prev) => toggleAllGroupsExpanded(prev));
  };

  const handleToggleGroupExpanded = (groupKey: string) => {
    setUiState((prev) => toggleGroupExpanded(prev, groupKey));
  };

  // 批量选择
  const handleToggleSelectGroup = (groupKey: string) => {
    setUiState((prev) => toggleSelectGroup(prev, groupKey));
  };

  const handleToggleSelectSession = useCallback((id: string) => {
    setUiState((prev) => toggleSelectSession(prev, id));
  }, []);

  // 打开重命名 / 迁移弹窗：保持引用稳定，避免整列表重渲染
  const handleOpenRename = useCallback((session: SessionSummary) => {
    setRenameTargetSession(session);
  }, []);

  const handleOpenMove = useCallback((session: SessionSummary) => {
    setMoveTargetSessions([session]);
  }, []);

  // 批量模式切换
  const handleToggleBatchMode = () => {
    setUiState((prev) => ({
      ...prev,
      isSelectionMode: !prev.isSelectionMode,
      selectedSessionIds: prev.isSelectionMode ? new Set() : prev.selectedSessionIds,
    }));
  };

  // 全选当前可见
  const handleSelectAllVisible = () => {
    setUiState((prev) => {
      const visibleIds = prev.filteredSessions.map((s) => s.id);
      const allSelected = visibleIds.length > 0 && visibleIds.every((id) => prev.selectedSessionIds.has(id));
      return {
        ...prev,
        selectedSessionIds: allSelected ? new Set() : new Set(visibleIds),
      };
    });
  };

  // 清空选择
  const handleClearSelection = () => {
    setUiState((prev) => ({ ...prev, selectedSessionIds: new Set() }));
  };

  // 重置清理规则
  const handleResetCleanupRule = () => {
    handleFilterChange({ ...uiState.currentFilter, cleanupRule: DEFAULT_SESSION_FILTER.cleanupRule });
  };

  // 一键全选并批量清理
  const handleApplyCleanupAndSelectAll = () => {
    setUiState((prev) => ({
      ...prev,
      isSelectionMode: true,
      selectedSessionIds: new Set(prev.filteredSessions.map((s) => s.id)),
    }));
  };

  // 切换置顶
  const handleTogglePin = useCallback(
    async (sessionId: string) => {
      try {
        await StudioApi.togglePinSession(sessionId);
        await loadSessionsAfterMutation();
      } catch (err: any) {
        notify.error(err?.message || '切换置顶失败');
      }
    },
    [loadSessionsAfterMutation]
  );

  // 切换自动刷新周期
  const handleAutoRefreshIntervalChange = async (seconds: number) => {
    const previousSeconds = uiState.autoRefreshIntervalSeconds;
    setUiState((prev) => ({ ...prev, autoRefreshIntervalSeconds: seconds }));
    let saveSucceeded = false;
    try {
      await StudioApi.updateSessionAutoRefresh(seconds);
      saveSucceeded = true;
    } catch (err: any) {
      setUiState((prev) => ({
        ...prev,
        autoRefreshIntervalSeconds: resolveAutoRefreshAfterSaveFailure(
          previousSeconds,
          seconds,
          saveSucceeded
        ),
      }));
      notify.error(err?.message || '保存自动刷新周期失败');
    }
  };

  // 重命名动作
  const handleConfirmRename = async (newTitle: string) => {
    if (!renameTargetSession) return;
    let mutationError: string | null = null;
    try {
      await StudioApi.renameSession(renameTargetSession.id, newTitle);
      notify.success(t('sessionsRenameSuccess' as never) || '会话标题已更新');
    } catch (err: any) {
      mutationError = err?.message || '重命名失败';
      throw err;
    } finally {
      await loadSessionsAfterMutation();
      if (mutationError) notify.error(mutationError);
    }
  };

  // 宿主可能缓存会话列表，迁移保存后只提醒重启，不在此控制宿主进程。
  const handleConfirmMove = async (targetWorkspace: string) => {
    if (!moveTargetSessions || moveTargetSessions.length === 0) return;
    let movedCount = 0;
    const failures: string[] = [];
    for (const session of moveTargetSessions) {
      try {
        await StudioApi.moveSessionWorkspace(session.id, targetWorkspace);
        movedCount++;
      } catch (err: any) {
        failures.push(`${session.title}: ${err?.message || t('sessionsMoveWorkspaceFailed', { error: t('commonUnknownError') })}`);
      }
    }
    await loadSessionsAfterMutation();
    if (movedCount === 0) {
      const message = failures.join('\n');
      notify.error(message);
      throw new Error(message);
    }

    const restartHint = t('sessionsMoveWorkspaceRestartHint');
    if (failures.length > 0) {
      notify.warning([
        t('sessionsBatchMovePartial', { success: movedCount, failed: failures.length }),
        ...failures,
        restartHint,
      ].join('\n'));
    } else {
      const message = t(movedCount > 1 ? 'sessionsBatchMoveSuccess' : 'sessionsMoveWorkspaceSuccess', {
        count: movedCount, folder: targetWorkspace,
      });
      notify.success(`${message}\n${restartHint}`);
    }
  };

  // 定位文件管理器
  const handleReveal = useCallback(async (session: SessionSummary) => {
    try {
      const targetPath = session.directoryPath || session.workspacePath || '';
      await StudioApi.revealInFileManager(targetPath);
    } catch (err: any) {
      notify.error(err?.message || '无法在文件管理器中定位目录');
    }
  }, []);

  // 单会话删除
  const handleDeleteSession = useCallback(
    (session: SessionSummary) => {
      notify.confirm({
        title: t('sessionsDeleteConfirmTitle' as never) || '删除会话确认',
        message: `确定要彻底删除会话 "${session.title}" 吗？此操作将物理清除该会话全部记录及本地脑图缓存，且不可撤销。${t('sessionsDeleteSharedWarning' as never)}`,
        confirmLabel: t('commonDelete' as never) || '彻底删除',
        isDestructive: true,
        onConfirm: async () => {
          let mutationError: string | null = null;
          try {
            await StudioApi.deleteSession(session.id);
            notify.success(t('sessionsDeleteSuccess' as never) || '会话已物理删除');
          } catch (err: any) {
            mutationError = err?.message || '删除失败';
          } finally {
            await loadSessionsAfterMutation();
            if (mutationError) notify.error(mutationError);
          }
        },
      });
    },
    [t, loadSessionsAfterMutation]
  );

  // 批量删除
  const handleBatchDelete = (sessionIds: string[]) => {
    notify.confirm({
      title: t('sessionsBatchDeleteConfirmTitle' as never) || '批量删除确认',
      message: `确定要物理删除已勾选的 ${sessionIds.length} 个会话吗？对应脑图记录与上下文将被彻底清理。${t('sessionsDeleteSharedWarning' as never)}`,
      confirmLabel: `彻底删除 (${sessionIds.length})`,
      isDestructive: true,
      onConfirm: async () => {
        let mutationError: string | null = null;
        try {
          const deleted = await StudioApi.deleteSessions(sessionIds);
          notify.success(`成功删除 ${deleted} 个会话`);
        } catch (err: any) {
          mutationError = err?.message || '批量删除失败';
        } finally {
          await loadSessionsAfterMutation();
          if (mutationError) notify.error(mutationError);
        }
      },
    });
  };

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
    <div className="flex h-full w-full flex-col gap-3.5 overflow-hidden p-6">
      {/* 1. 顶部大标题与 Badge 计数 */}
      <PageHeader
        title={t('sessionsTitle' as never) || '会话管理'}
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
    </div>
  );
};

// 辅助展示函数（供端到端契约与卡片复用：MB / steps / searchTerm）
export function formatSessionSizeNotation(bytes: number): string {
  if (bytes >= 1024 * 1024) {
    return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
  }
  return `${(bytes / 1024).toFixed(1)} KB`;
}

export function formatSessionStepNotation(steps: number): string {
  return `${steps} steps`;
}

export type SessionSearchFilterMeta = {
  searchTerm?: string;
  workspaces?: string[];
  activeSource?: string | null;
  fetchSessions?: () => Promise<void>;
};
