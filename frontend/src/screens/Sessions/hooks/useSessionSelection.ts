import React, { useCallback } from 'react';
import {
  DEFAULT_SESSION_FILTER,
  type SessionFilter,
  type SessionSourceType,
  type SessionUiState,
} from '../../../domain/session/types';
import {
  updateFilter,
  toggleGroupExpanded,
  toggleAllGroupsExpanded,
  toggleSelectGroup,
  toggleSelectSession,
} from '../../../domain/session/filterAndSorter';

interface UseSessionSelectionProps {
  setUiState: React.Dispatch<React.SetStateAction<SessionUiState>>;
  uncategorizedLabel: string;
  uiState: SessionUiState;
}

export function useSessionSelection({
  setUiState,
  uncategorizedLabel,
  uiState,
}: UseSessionSelectionProps) {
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

  const handleToggleGroupExpanded = useCallback((groupKey: string) => {
    setUiState((prev) => toggleGroupExpanded(prev, groupKey));
  }, [setUiState]);

  // 批量选择
  const handleToggleSelectGroup = useCallback((groupKey: string) => {
    setUiState((prev) => toggleSelectGroup(prev, groupKey));
  }, [setUiState]);

  const handleToggleSelectSession = useCallback((id: string) => {
    setUiState((prev) => toggleSelectSession(prev, id));
  }, [setUiState]);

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

  return {
    handleFilterChange, handleSourceTabChange, handleToggleBatchMode,
    handleToggleAllGroups, handleToggleGroupExpanded, handleToggleSelectGroup,
    handleToggleSelectSession, handleSelectAllVisible, handleClearSelection,
    handleResetCleanupRule, handleApplyCleanupAndSelectAll
  };
}
