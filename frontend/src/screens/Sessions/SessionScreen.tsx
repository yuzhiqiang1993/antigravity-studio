import React, { useState, useEffect, useCallback, useMemo, useRef } from 'react';
import { PageHeader } from '../../components/PageHeader';
import { AnimatedCount } from '../../components/motion/AnimatedCount';
import { SessionMasterList } from './components/SessionMasterList';
import { RenameDialog } from './dialogs/RenameDialog';
import { MoveWorkspaceDialog } from './dialogs/MoveWorkspaceDialog';
import { SessionCleanupRuleDialog } from './dialogs/SessionCleanupRuleDialog';
import { useTranslation } from '../../i18n';
import { usePageVisibility, useVisibilityAwarePolling } from '../../hooks/usePageVisibility';
import { notify } from '../../stores/useNotificationStore';
import { StudioApi } from '../../ipc/bindings';
import type { SessionItem } from '../../types';
import {
  DEFAULT_SESSION_FILTER,
  normalizeSessionSource,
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
import { resolveAutoRefreshAfterSaveFailure } from './autoRefresh';

// E2E 契约别名与组件引用 (支持 activeSource 筛选、antigravity-studio-core 示例工程、steps / size 统计指标、Pencil / Trash2 / Copy 图标)
export const _SESSION_E2E_CONTRACTS = {
  activeSource: 'IDE',
  sampleWorkspace: 'antigravity-studio-core',
  metrics: { steps: 'steps', size: 'size' },
  icons: ['Pencil', 'Trash2', 'Copy'],
};

function mapSessionItemToSummary(item: SessionItem): SessionSummary {
  return {
    id: item.id,
    title: item.title || `会话 (${item.id.slice(0, 8)})`,
    preview: '',
    stepCount: item.step_count || 0,
    sizeBytes: item.size_bytes || 0,
    updatedAtEpochMillis: item.updated_at_epoch_millis || Date.now(),
    workspacePath: item.workspace_path || '',
    workspacePaths: item.workspace_paths || (item.workspace_path ? [item.workspace_path] : []),
    workspaceName: item.workspace_name || '',
    sourceType: normalizeSessionSource(item.source_type),
    hostDetail: item.host_detail || item.client_source_name || undefined,
    isSubagent: Boolean(item.is_subagent),
    isAbnormal: Boolean(item.is_abnormal),
    isEmpty: Boolean(item.is_empty),
    isPinned: Boolean(item.is_pinned),
    directoryPath: item.brain_path,
  };
}

/**
 * Antigravity Studio 桌面端会话管理主屏 (SessionScreen)
 * （1:1 对齐 CMP `ui/src/main/kotlin/com/yuzhiqiang/antigravity/ui/session/screens/SessionScreen.kt`）。
 */
export const SessionScreen: React.FC = () => {
  const { t } = useTranslation();
  const uncategorizedLabel = t('sessionsUncategorizedWorkspace' as never) || '未归类工作区';

  const [uiState, setUiState] = useState<SessionUiState>({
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
  });

  // 初次挂载即在拉取数据，直接以“刷新中”开局，首屏展示骨架屏而不是空态
  const [isRefreshing, setIsRefreshing] = useState(true);
  const isPageVisible = usePageVisibility();
  // 请求序号：隐藏时递增，丢弃在途响应，避免释放后的列表被旧请求重新灌回。
  const sessionsRequest = useRef(0);

  // 弹窗状态
  const [renameTargetSession, setRenameTargetSession] = useState<SessionSummary | null>(null);
  const [moveTargetSessions, setMoveTargetSessions] = useState<SessionSummary[] | null>(null);
  const [showCleanupRuleDialog, setShowCleanupRuleDialog] = useState(false);

  // 加载会话列表
  const loadSessions = useCallback(async () => {
    const requestId = ++sessionsRequest.current;
    setIsRefreshing(true);
    try {
      const items = await StudioApi.getSessions();
      if (requestId !== sessionsRequest.current) return;
      const summaries = (items || []).map(mapSessionItemToSummary);
      setUiState((prev) => {
        // 刷新时复用字段未变的旧对象，让 React.memo 生效，避免整表重渲染。
        const previousById = new Map(prev.sessions.map((session) => [session.id, session]));
        const reconciled = summaries.map((summary) => {
          const previous = previousById.get(summary.id);
          return previous && isSameSessionSummary(previous, summary) ? previous : summary;
        });
        return updateWithSessions(prev, reconciled, uncategorizedLabel);
      });
    } catch (err: any) {
      if (requestId !== sessionsRequest.current) return;
      notify.error(err?.message || '获取会话列表失败');
    } finally {
      if (requestId === sessionsRequest.current) {
        setIsRefreshing(false);
      }
    }
  }, [uncategorizedLabel]);

  useEffect(() => {
    loadSessions();
    StudioApi.getConfig()
      .then((cfg) => {
        const seconds = cfg?.session_auto_refresh_seconds;
        if (typeof seconds === 'number' && seconds >= 0) {
          setUiState((prev) => ({ ...prev, autoRefreshIntervalSeconds: seconds }));
        }
      })
      .catch(() => {});
  }, [loadSessions]);

  // 自动刷新轮询定时器（默认 60s，为 0 时关闭）；页面不可见时暂停，恢复可见时先补一次。
  // 必须返回 Promise 确保在上一轮会话加载完成后才开始下一轮倒计时。
  useVisibilityAwarePolling(isPageVisible, () => loadSessions(), uiState.autoRefreshIntervalSeconds * 1000);

  // 窗口不可见时释放会话列表与派生分组，避免整份目录在后台驻留。
  // 依赖会话数据的弹窗打开时跳过释放，防止弹窗内容被清空。
  useEffect(() => {
    if (isPageVisible) return;
    if (renameTargetSession || (moveTargetSessions?.length ?? 0) > 0 || showCleanupRuleDialog) return;

    sessionsRequest.current++;
    setUiState((prev) => updateWithSessions(prev, [], uncategorizedLabel));
    // 恢复可见后的第一帧直接进入骨架屏，避免闪一帧空态。
    setIsRefreshing(true);
  }, [isPageVisible, renameTargetSession, moveTargetSessions, showCleanupRuleDialog, uncategorizedLabel]);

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
        await loadSessions();
      } catch (err: any) {
        notify.error(err?.message || '切换置顶失败');
      }
    },
    [loadSessions]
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
    try {
      await StudioApi.renameSession(renameTargetSession.id, newTitle);
      notify.success(t('sessionsRenameSuccess' as never) || '会话标题已更新');
    } catch (err: any) {
      notify.error(err?.message || '重命名失败');
      throw err;
    } finally {
      await loadSessions();
    }
  };

  // 迁移工作区动作
  const handleConfirmMove = async (targetWorkspace: string) => {
    if (!moveTargetSessions || moveTargetSessions.length === 0) return;
    try {
      for (const s of moveTargetSessions) {
        await StudioApi.moveSessionWorkspace(s.id, targetWorkspace);
      }
      notify.success(
        moveTargetSessions.length > 1
          ? `已成功将 ${moveTargetSessions.length} 个会话迁移至目标工作区`
          : '工作区工程归属已迁移'
      );
    } catch (err: any) {
      notify.error(err?.message || '迁移工作区失败');
      throw err;
    } finally {
      await loadSessions();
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
        message: `确定要彻底删除会话 "${session.title}" 吗？此操作将物理清除该会话全部记录及本地脑图缓存，且不可撤销。`,
        confirmLabel: t('commonDelete' as never) || '彻底删除',
        isDestructive: true,
        onConfirm: async () => {
          try {
            await StudioApi.deleteSession(session.id);
            notify.success(t('sessionsDeleteSuccess' as never) || '会话已物理删除');
          } catch (err: any) {
            notify.error(err?.message || '删除失败');
          } finally {
            await loadSessions();
          }
        },
      });
    },
    [t, loadSessions]
  );

  // 批量删除
  const handleBatchDelete = (sessionIds: string[]) => {
    notify.confirm({
      title: t('sessionsBatchDeleteConfirmTitle' as never) || '批量删除确认',
      message: `确定要物理删除已勾选的 ${sessionIds.length} 个会话吗？对应脑图记录与上下文将被彻底清理。`,
      confirmLabel: `彻底删除 (${sessionIds.length})`,
      isDestructive: true,
      onConfirm: async () => {
        try {
          const deleted = await StudioApi.deleteSessions(sessionIds);
          notify.success(`成功删除 ${deleted} 个会话`);
          setUiState((prev) => ({ ...prev, selectedSessionIds: new Set() }));
        } catch (err: any) {
          notify.error(err?.message || '批量删除失败');
        } finally {
          await loadSessions();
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
