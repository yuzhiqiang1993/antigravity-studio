import { StudioApi } from '../../../ipc/bindings';
import { notify } from '../../../stores/useNotificationStore';
import type { SessionItem } from '../../../types/ipc';
import React, { useState, useEffect, useMemo, useRef } from 'react';
import { useTranslation } from '../../../i18n';
import { readErrorMessage } from '../../../utils/errorMessage';
import { usePageVisibility } from '../../../hooks/usePageVisibility';
import { useSessionStore } from '../../../stores/useSessionStore';
import { useConfigStore } from '../../../stores/useConfigStore';
import { DEFAULT_SESSION_FILTER, type SessionSummary, type SessionUiState } from '../../../domain/session/types';
import { emptySourceCounts, updateWithSessions, updateFilter, isSameSessionSummary } from '../../../domain/session/filterAndSorter';
import { getSessionRefreshDelay, resolveAutoRefreshAfterSaveFailure } from '../../../domain/session/autoRefresh';
import { mapSessionItems } from '../../../domain/session/sessionMapping';

interface UseSessionStoreSyncProps {
  pendingSearchQuery: string;
  setUiState: React.Dispatch<React.SetStateAction<SessionUiState>>;
  uncategorizedLabel: string;
  sessionAutoRefreshSeconds: number | undefined;
  isPageVisible: boolean;
  renameTargetSession: SessionSummary | null;
  moveTargetSessions: SessionSummary[] | null;
  showCleanupRuleDialog: boolean;
  showWorkspaceImportDialog: boolean;
  handoffTargetSession: SessionSummary | null;
  sessions: SessionItem[];
  loading: boolean;
  lastFinishedAt: number | null;
  sessionsError: string | null;
  sourceDetectionIncomplete: boolean;
  configLoaded: boolean;
  uiState: SessionUiState;
  loadSessions: () => Promise<void>;
}

function useSessionStoreSync({
  pendingSearchQuery,
  setUiState,
  uncategorizedLabel,
  sessionAutoRefreshSeconds,
  isPageVisible,
  renameTargetSession,
  moveTargetSessions,
  showCleanupRuleDialog,
  showWorkspaceImportDialog,
  handoffTargetSession,
  sessions,
  loading,
  lastFinishedAt,
  sessionsError,
  sourceDetectionIncomplete,
  configLoaded,
  uiState,
  loadSessions,
}: UseSessionStoreSyncProps) {
  // 消费从账号页 / 用量页跳转带来的检索关键字，同步清除工作区与来源筛选防止挡住精准定位
  useEffect(() => {
    if (pendingSearchQuery && pendingSearchQuery.trim()) {
      setUiState((prev) =>
        updateFilter(
          prev,
          { ...DEFAULT_SESSION_FILTER, query: pendingSearchQuery.trim() },
          null,
          false,
          uncategorizedLabel
        )
      );
      useSessionStore.getState().setSearchQuery('');
    }
  }, [pendingSearchQuery, uncategorizedLabel]);

  // 同步全局 store 中的自动刷新周期
  useEffect(() => {
    if (typeof sessionAutoRefreshSeconds === 'number' && sessionAutoRefreshSeconds >= 0) {
      setUiState((prev) =>
        prev.autoRefreshIntervalSeconds === sessionAutoRefreshSeconds
          ? prev
          : { ...prev, autoRefreshIntervalSeconds: sessionAutoRefreshSeconds }
      );
    }
  }, [sessionAutoRefreshSeconds]);

  // 只跟踪已应用的原始列表引用。旧记录缺时间戳时，映射仍需按当前时间补齐。
  const snapshot = useMemo(() => (
    isPageVisible && sessions.every((item) => item.updated_at_epoch_millis)
      ? { sessions, uncategorizedLabel }
      : null
  ), [sessions, uncategorizedLabel, isPageVisible]);
  const applied = useRef(snapshot);
  // 原始列表留在 store 跨切页复用；隐藏时仅释放页面派生数据，恢复不触发请求。
  useEffect(() => {
    if (!isPageVisible) {
      applied.current = null;
      if (!renameTargetSession && !moveTargetSessions?.length && !showCleanupRuleDialog && !showWorkspaceImportDialog && !handoffTargetSession) {
        setUiState((prev) => updateWithSessions(prev, [], uncategorizedLabel));
      }
      return;
    }
    const summaries = snapshot && snapshot === applied.current ? null : mapSessionItems(sessions);
    applied.current = snapshot;

    setUiState((prev) => {
      let updated = prev;
      if (summaries) {
        // 刷新时复用字段未变的旧对象，让 React.memo 跳过未变的卡片。
        const previousById = new Map(prev.sessions.map((session) => [session.id, session]));
        const reconciled = summaries.map((summary) => {
          const previous = previousById.get(summary.id);
          return previous && isSameSessionSummary(previous, summary) ? previous : summary;
        });
        updated = updateWithSessions(prev, reconciled, uncategorizedLabel);
      } else if (prev.currentFilter.cleanupRule.isCustomActive && prev.currentFilter.cleanupRule.inactiveDaysEnabled) {
        updated = updateFilter(prev, prev.currentFilter, prev.activeSourceTab, false, uncategorizedLabel);
      }
      if (!prev.selectedSessionIds.size || loading || lastFinishedAt === null || sessionsError || sourceDetectionIncomplete) {
        return updated;
      }
      const existingIds = new Set(sessions.map((session) => session.id));
      const selectedSessionIds = new Set([...prev.selectedSessionIds].filter((id) => existingIds.has(id)));
      return selectedSessionIds.size === prev.selectedSessionIds.size ? updated : { ...updated, selectedSessionIds };
    });
  }, [snapshot, sessions, isPageVisible, renameTargetSession, moveTargetSessions, showCleanupRuleDialog, showWorkspaceImportDialog, handoffTargetSession, uncategorizedLabel, loading, lastFinishedAt, sessionsError, sourceDetectionIncomplete]);

  // 等配置就绪后再调度，避免切页时默认周期覆盖“关闭”或更长的已保存周期。
  // 手动刷新也更新完成时间并重排定时器；在途期间不计时，成功/失败结束后再等待一周期。
  useEffect(() => {
    if (!isPageVisible || !configLoaded || loading) return;
    const delay = getSessionRefreshDelay(lastFinishedAt, uiState.autoRefreshIntervalSeconds, Date.now());
    if (delay === null) return;
    const timer = window.setTimeout(() => { void loadSessions(); }, delay);
    return () => window.clearTimeout(timer);
  }, [isPageVisible, configLoaded, loading, lastFinishedAt, uiState.autoRefreshIntervalSeconds, loadSessions]);
}

interface UseSessionPageStateProps {
  renameTargetSession: SessionSummary | null;
  moveTargetSessions: SessionSummary[] | null;
  showCleanupRuleDialog: boolean;
  showWorkspaceImportDialog: boolean;
  handoffTargetSession: SessionSummary | null;
}

export function useSessionPageState({
  renameTargetSession,
  moveTargetSessions,
  showCleanupRuleDialog,
  showWorkspaceImportDialog,
  handoffTargetSession,
}: UseSessionPageStateProps) {
  const { t } = useTranslation();
  const uncategorizedLabel = t('sessionsUncategorizedWorkspace');

  const sessions = useSessionStore((state) => state.sessions);
  const sourceDetectionIncomplete = useSessionStore((state) => state.sourceDetectionIncomplete);
  const sessionsError = useSessionStore((state) => state.sessionsError);
  const loading = useSessionStore((state) => state.loading);
  const lastFinishedAt = useSessionStore((state) => state.lastFinishedAt);
  const loadSessions = useSessionStore((state) => state.fetchSessions);
  const loadSessionsAfterMutation = useSessionStore((state) => state.fetchSessionsAfterMutation);
  const pendingSearchQuery = useSessionStore((state) => state.searchQuery);
  const isPageVisible = usePageVisibility();
  const sessionAutoRefreshSeconds = useConfigStore((state) => state.config?.session_auto_refresh_seconds);
  const configLoaded = useConfigStore((state) => Boolean(state.config));

  const [uiState, setUiState] = useState<SessionUiState>(() => updateWithSessions({
    sessions: [],
    filteredSessions: [],
    groups: [],
    activeSourceTab: null,
    currentFilter: DEFAULT_SESSION_FILTER,
    selectedSessionIds: new Set(),
    collapsedGroupKeys: new Set(),
    ...emptySourceCounts(),
    availableWorkspaces: [],
    isSelectionMode: false,
    autoRefreshIntervalSeconds: typeof sessionAutoRefreshSeconds === 'number' && sessionAutoRefreshSeconds >= 0 ? sessionAutoRefreshSeconds : 60,
  }, isPageVisible ? mapSessionItems(sessions) : [], uncategorizedLabel));

  const isRefreshing = loading || lastFinishedAt === null;

  useSessionStoreSync({
    pendingSearchQuery, setUiState, uncategorizedLabel, sessionAutoRefreshSeconds,
    isPageVisible, renameTargetSession, moveTargetSessions, showCleanupRuleDialog,
    showWorkspaceImportDialog,
    handoffTargetSession,
    sessions, loading, lastFinishedAt, sessionsError, sourceDetectionIncomplete,
    configLoaded, uiState, loadSessions
  });

  const latestSave = useRef(0);
  const confirmedInterval = useRef(uiState.autoRefreshIntervalSeconds);
  const handleAutoRefreshIntervalChange = async (seconds: number) => {
    const request = ++latestSave.current;
    setUiState((prev) => ({ ...prev, autoRefreshIntervalSeconds: seconds }));
    let saveSucceeded = false;
    try {
      await StudioApi.updateSessionAutoRefresh(seconds);
      saveSucceeded = true;
    } catch (err: unknown) {
      notify.error(readErrorMessage(err) || t('sessionsAutoRefreshSaveFailed'));
    }

    // 失败只能退回已提交的配置，不能用上一次点击时仍在保存的乐观值。
    const saved = useConfigStore.getState().config?.session_auto_refresh_seconds;
    const previous = typeof saved === 'number' && saved >= 0 ? saved : confirmedInterval.current;
    const confirmed = resolveAutoRefreshAfterSaveFailure(previous, seconds, saveSucceeded);
    confirmedInterval.current = confirmed;
    if (!saveSucceeded && request === latestSave.current) {
      setUiState((prev) => prev.autoRefreshIntervalSeconds === seconds
        ? { ...prev, autoRefreshIntervalSeconds: confirmed }
        : prev);
    }
  };

  return {
    setUiState, uncategorizedLabel, uiState, loadSessionsAfterMutation, t,
    sourceDetectionIncomplete, sessionsError, isRefreshing, loadSessions, handleAutoRefreshIntervalChange
  };
}
