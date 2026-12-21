import { surfaceControlBg, surfaceControlBorder } from './sessionHeaderStyles';
import React, { useMemo, useState } from 'react';
import { Search, X } from 'lucide-react';
import { StudioGlassSurface } from '../../../components/ui/StudioGlassSurface';
import { useTranslation } from '../../../i18n';
import { type SessionFilter, type SessionSourceType, type SessionUiState } from '../../../domain/session/types';
import { SessionSourceFacets } from './SessionSourceFacets';
import {
  SessionWorkspaceFilter,
  SessionCleanupFilterButton,
  SessionSortFilter,
  SessionViewControls,
} from './SessionHeaderFilters';
import { SessionRefreshControls } from './SessionRefreshControls';

interface SessionMasterHeaderProps {
  state: SessionUiState;
  sourceDetectionIncomplete: boolean;
  workspaceSessionCounts?: Record<string, number>;
  onFilterChange: (filter: SessionFilter) => void;
  onSourceTabChange: (source: SessionSourceType | null) => void;
  onRefresh: () => void;
  onAutoRefreshIntervalChange?: (seconds: number) => void;
  onToggleBatchMode?: () => void;
  onToggleAllGroups: () => void;
  onOpenCleanupRuleDialog?: () => void;
  onResetCleanupRule?: () => void;
  isRefreshing: boolean;
  isDeleting?: boolean;
}

/**
 * 会话管理主列表顶栏控制台：
 * 1. 上行：全局检索控制台（搜索框 + 工程下拉 + 快速筛选 + 排序下拉 + 平铺/分组切换 + 批量管理 + 刷新与自动刷新）
 * 2. 下行：极细隔线 + 来源分面滑动胶囊 +（目录分组模式下右侧稳态呈现「全部折叠/展开」按钮，消除上行横跳）
 */
export const SessionMasterHeader: React.FC<SessionMasterHeaderProps> = ({
  state,
  sourceDetectionIncomplete,
  workspaceSessionCounts = {},
  onFilterChange,
  onSourceTabChange,
  onRefresh,
  onAutoRefreshIntervalChange,
  onToggleBatchMode,
  onToggleAllGroups,
  onOpenCleanupRuleDialog,
  onResetCleanupRule,
  isRefreshing,
  isDeleting = false,
}) => {
  const { t } = useTranslation();
  const [menu, setMenu] = useState<'workspace' | 'sort' | 'refresh' | null>(null);
  const menuControl = (id: NonNullable<typeof menu>) => ({
    open: menu === id,
    onToggle: () => setMenu((current) => current === id ? null : id),
    onClose: () => setMenu((current) => current === id ? null : current),
  });

  const isGrouped = state.currentFilter.groupByPath;
  const sourceIncomplete = useMemo(
    () => sourceDetectionIncomplete || state.sessions.some((session) => session.sourceDetectionIncomplete),
    [sourceDetectionIncomplete, state.sessions],
  );

  return (
    <StudioGlassSurface className="@container flex flex-col overflow-visible select-none">
      <div className="flex flex-wrap items-center justify-between gap-2.5 px-4 py-2.5">
        <div className="flex flex-1 items-center gap-2 min-w-[260px]">
          <SessionSearch filter={state.currentFilter} onFilterChange={onFilterChange} />
          <SessionWorkspaceFilter state={state} workspaceSessionCounts={workspaceSessionCounts} {...menuControl('workspace')} onFilterChange={onFilterChange} />
          <SessionCleanupFilterButton state={state} onOpenCleanupRuleDialog={onOpenCleanupRuleDialog} onResetCleanupRule={onResetCleanupRule} />
        </div>

        <div className="flex items-center gap-2 shrink-0">
          <SessionSortFilter state={state} {...menuControl('sort')} onFilterChange={onFilterChange} />
          <SessionViewControls isGrouped={isGrouped} onFilterChange={onFilterChange} state={state} onToggleBatchMode={onToggleBatchMode} isDeleting={isDeleting} />
          <SessionRefreshControls
            state={state}
            isRefreshing={isRefreshing}
            isDeleting={isDeleting}
            onRefresh={onRefresh}
            {...menuControl('refresh')}
            onAutoRefreshIntervalChange={onAutoRefreshIntervalChange}
          />
        </div>
      </div>

      <div className="h-px w-full bg-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_42%,transparent)]" />

      <SessionSourceFacets state={state} onSourceTabChange={onSourceTabChange} isGrouped={isGrouped} onToggleAllGroups={onToggleAllGroups} />

      {sourceIncomplete && (
        <div role="status" className="px-4 pb-2 text-xs text-[var(--md-sys-color-on-surface-variant)]">
          {t('sessionsSourceIncompleteNotice')}
        </div>
      )}
    </StudioGlassSurface>
  );
};

function SessionSearch({ filter, onFilterChange }: {
  filter: SessionFilter;
  onFilterChange: SessionMasterHeaderProps['onFilterChange'];
}) {
  const { t } = useTranslation();
  return (
    <div
      className={`flex h-8 flex-1 max-w-[280px] items-center gap-2 rounded-lg border px-2.5 transition-colors focus-within:border-[var(--md-sys-color-primary)] ${surfaceControlBg} ${surfaceControlBorder}`}
    >
      <Search size={13.5} className="shrink-0 text-[var(--studio-icon-muted)]" />
      <input
        type="text"
        value={filter.query}
        onChange={(e) => onFilterChange({ ...filter, query: e.target.value })}
        placeholder={t('sessionsSearchPlaceholder')}
        className="flex-1 bg-transparent text-xs outline-none text-[var(--studio-text-primary)] placeholder:text-[var(--studio-text-muted)]"
      />
      {filter.query !== '' && (
        <button
          type="button"
          onClick={() => onFilterChange({ ...filter, query: '' })}
          className="rounded p-0.5 opacity-60 transition-opacity hover:opacity-100 cursor-pointer"
          aria-label={t('commonClear')}
        >
          <X size={13} />
        </button>
      )}
    </div>
  );
}
