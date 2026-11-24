import { surfaceControlBg, surfaceControlBorder } from './sessionHeaderStyles';
import React, { useState, useMemo } from 'react';
import {
  Search,
  X,
  Folder,
  ArrowDownUp,
  List,
  ListTree,
  ChevronDown,
  CheckSquare,
  Filter,
} from 'lucide-react';
import { StudioTooltip } from '../../../components/StudioTooltip';
import { StudioButton } from '../../../components/StudioButton';
import { StudioDropdownMenu, StudioDropdownMenuItem } from '../../../components/StudioMenu';
import { useTranslation } from '../../../i18n';
import { type SessionFilter, type SessionSortOrder, type SessionUiState } from '../types';
import { sanitizeWorkspacePath, workspaceFileName } from '../filterAndSorter';
import { StudioSegmented } from '../../../components/StudioSegmented';

/** 排序选项。 */
const SORT_OPTIONS: SessionSortOrder[] = ['RECENT', 'INTERACTIONS', 'CONTEXT', 'SIZE', 'TITLE'];

const SORT_LABEL_KEYS: Record<SessionSortOrder, string> = {
  RECENT: 'sessionsSortRecent',
  INTERACTIONS: 'sessionsSortInteractions',
  CONTEXT: 'sessionsSortContext',
  SIZE: 'sessionsSortSize',
  TITLE: 'sessionsSortTitle',
};

interface WorkspaceFilterSearchProps {
  workspaceSearch: string;
  setWorkspaceSearch: React.Dispatch<React.SetStateAction<string>>;
}

function WorkspaceFilterSearch({
  workspaceSearch,
  setWorkspaceSearch,
}: WorkspaceFilterSearchProps) {
  const { t } = useTranslation();

  return (
    <div className="border-b px-2.5 pb-2 pt-1 border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_45%,transparent)]">
      <div className="flex h-7 items-center gap-1.5 rounded-md border px-2 border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_70%,transparent)] bg-[var(--md-sys-color-surface)]">
        <Search size={12} className="text-[var(--studio-icon-muted)]" />
        <input
          type="text"
          value={workspaceSearch}
          onChange={(e) => setWorkspaceSearch(e.target.value)}
          placeholder={t('sessionsSearchWorkspacePlaceholder' as never) || '搜索工程名称或路径...'}
          className="flex-1 bg-transparent text-[11px] outline-none text-[var(--studio-text-primary)] placeholder:text-[var(--studio-text-muted)]"
        />
        {workspaceSearch && (
          <button
            type="button"
            onClick={() => setWorkspaceSearch('')}
            aria-label={t('commonClear' as never) || '清空'}
            className="rounded p-0.5 text-[var(--studio-icon-muted)] hover:text-[var(--studio-text-primary)] cursor-pointer"
          >
            <X size={11} />
          </button>
        )}
      </div>
    </div>
  );
}

interface SessionWorkspaceFilterProps {
  state: SessionUiState;
  workspaceSessionCounts: Record<string, number>;
  open: boolean;
  onToggle: () => void;
  onClose: () => void;
  onFilterChange: (filter: SessionFilter) => void;
}

export function SessionWorkspaceFilter({
  state,
  workspaceSessionCounts,
  open,
  onToggle,
  onClose,
  onFilterChange,
}: SessionWorkspaceFilterProps) {
  const { t } = useTranslation();
  const [workspaceSearch, setWorkspaceSearch] = useState('');

  // 规范工程当前选中状态（未选时统一文案「全部工程」，避免工程个数与会话条数量纲混淆）
  const selectedWs = state.currentFilter.selectedWorkspace;
  const selectedWsName = selectedWs ? workspaceFileName(selectedWs) || selectedWs : null;
  const selectedWsCount = selectedWs ? workspaceSessionCounts[sanitizeWorkspacePath(selectedWs)] || 0 : 0;
  const wsLabel = selectedWs
    ? `${selectedWsName} (${selectedWsCount})`
    : t('sessionsAllProjects' as never) || '全部工程';

  // 过滤工作区列表
  const filteredWorkspaces = useMemo(() => {
    if (!workspaceSearch.trim()) return state.availableWorkspaces;
    const q = workspaceSearch.toLowerCase();
    return state.availableWorkspaces.filter(
      (ws) => ws.toLowerCase().includes(q) || (workspaceFileName(ws) || '').toLowerCase().includes(q)
    );
  }, [state.availableWorkspaces, workspaceSearch]);

  return (
    <div className="relative">
      <button
        type="button"
        onClick={() => {
          onToggle();
        }}
        className={`flex h-8 items-center gap-1.5 rounded-lg border px-2.5 text-xs font-medium transition-colors cursor-pointer ${
          selectedWs
            ? 'border-[color-mix(in_srgb,var(--md-sys-color-primary)_50%,transparent)] bg-[color-mix(in_srgb,var(--md-sys-color-primary-container)_55%,var(--md-sys-color-surface-container-high))] text-[var(--studio-text-accent)]'
            : `${surfaceControlBg} ${surfaceControlBorder} text-[var(--studio-text-secondary)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface)_5%,var(--md-sys-color-surface-container-high))]`
        }`}
      >
        <Folder size={13.5} className="shrink-0" />
        <span className="max-w-[180px] truncate">{wsLabel}</span>
        <ChevronDown size={12.5} className="shrink-0 opacity-70" />
      </button>

      <StudioDropdownMenu
        open={open}
        onClose={() => {
          onClose();
          setWorkspaceSearch('');
        }}
        align="left"
        minWidth={280}
        maxHeight={360}
      >
        {/* 搜索过滤框 */}
        <WorkspaceFilterSearch workspaceSearch={workspaceSearch} setWorkspaceSearch={setWorkspaceSearch} />

        {/* 全部工程选项 */}
        <StudioDropdownMenuItem
          text={t('sessionsAllProjects' as never) || '全部工程'}
          isSelected={!selectedWs}
          showCheckSlot
          trailingText={String(state.sessions.length)}
          onClick={() => {
            onFilterChange({ ...state.currentFilter, selectedWorkspace: null });
            onClose();
          }}
        />

        {/* 列表项 */}
        {filteredWorkspaces.map((ws) => {
          const clean = sanitizeWorkspacePath(ws);
          const count = workspaceSessionCounts[clean] || 0;
          const name = workspaceFileName(clean) || clean;
          const isSelected = selectedWs === ws;
          return (
            <StudioDropdownMenuItem
              key={ws}
              isSelected={isSelected}
              showCheckSlot
              trailingText={count > 0 ? String(count) : undefined}
              onClick={() => {
                onFilterChange({ ...state.currentFilter, selectedWorkspace: ws });
                onClose();
              }}
              text={
                <div className="min-w-0">
                  <div className="truncate text-xs font-medium">{name}</div>
                  <div className="truncate text-[10px] font-mono text-[var(--studio-text-muted)]">
                    {ws}
                  </div>
                </div>
              }
            />
          );
        })}
      </StudioDropdownMenu>
    </div>
  );
}

interface SessionCleanupFilterButtonProps {
  state: SessionUiState;
  onOpenCleanupRuleDialog?: () => void;
  onResetCleanupRule?: () => void;
}

export function SessionCleanupFilterButton({
  state,
  onOpenCleanupRuleDialog,
  onResetCleanupRule,
}: SessionCleanupFilterButtonProps) {
  const { t } = useTranslation();
  if (!onOpenCleanupRuleDialog) return null;

  const isActive = state.currentFilter.cleanupRule.isCustomActive;
  const label = t('sessionsQuickFilter' as never) || '快速筛选';

  return (
    <div className="inline-flex items-center shrink-0">
      <StudioTooltip text={t('sessionsQuickFilterTooltip' as never) || '按未活动天数、模型调用深度、空壳或损坏状态筛选会话'}>
        <button
          type="button"
          onClick={onOpenCleanupRuleDialog}
          className={`flex h-8 items-center gap-1.5 border px-2.5 text-xs font-medium transition-colors cursor-pointer ${
            isActive && onResetCleanupRule ? 'rounded-l-lg border-r-0 pr-2' : 'rounded-lg'
          } ${
            isActive
              ? 'border-[color-mix(in_srgb,var(--md-sys-color-primary)_50%,transparent)] bg-[color-mix(in_srgb,var(--md-sys-color-primary-container)_55%,var(--md-sys-color-surface-container-high))] text-[var(--studio-text-accent)] font-semibold'
              : `${surfaceControlBg} ${surfaceControlBorder} text-[var(--studio-text-secondary)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface)_5%,var(--md-sys-color-surface-container-high))]`
          }`}
        >
          <Filter size={12.5} className="shrink-0" />
          <span className="hidden @[860px]:inline">{label}</span>
        </button>
      </StudioTooltip>
      {isActive && onResetCleanupRule && (
        <StudioTooltip text={t('sessionsClearFilter' as never) || '清除筛选'}>
          <button
            type="button"
            aria-label={t('sessionsClearFilter' as never) || '清除筛选'}
            onClick={onResetCleanupRule}
            className="flex h-8 w-6 items-center justify-center rounded-r-lg border border-l-[color-mix(in_srgb,var(--md-sys-color-primary)_25%,transparent)] border-[color-mix(in_srgb,var(--md-sys-color-primary)_50%,transparent)] bg-[color-mix(in_srgb,var(--md-sys-color-primary-container)_55%,var(--md-sys-color-surface-container-high))] text-[var(--studio-text-accent)] transition-colors hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_18%,transparent)] cursor-pointer"
          >
            <X size={12} />
          </button>
        </StudioTooltip>
      )}
    </div>
  );
}

interface SessionSortFilterProps {
  state: SessionUiState;
  open: boolean;
  onToggle: () => void;
  onClose: () => void;
  onFilterChange: (filter: SessionFilter) => void;
}

export function SessionSortFilter({
  state,
  open,
  onToggle,
  onClose,
  onFilterChange,
}: SessionSortFilterProps) {
  const { t } = useTranslation();
  // 排序文案
  const currentSortKey = SORT_LABEL_KEYS[state.currentFilter.sortOrder] || 'sessionsSortRecent';
  const sortLabel = t(currentSortKey as never) || '最近更新';

  return (
    <div className="relative">
      <StudioTooltip text={t('sessionsSortTooltip' as never, { sort: sortLabel }) || `排序：${sortLabel}`}>
        <button
          type="button"
          onClick={() => {
            onToggle();
          }}
          className={`flex h-8 items-center gap-1.5 rounded-lg border px-2.5 text-xs font-medium transition-colors cursor-pointer ${
            state.currentFilter.sortOrder !== 'RECENT'
              ? 'border-[color-mix(in_srgb,var(--md-sys-color-primary)_50%,transparent)] bg-[color-mix(in_srgb,var(--md-sys-color-primary-container)_55%,var(--md-sys-color-surface-container-high))] text-[var(--studio-text-accent)]'
              : `${surfaceControlBg} ${surfaceControlBorder} text-[var(--studio-text-secondary)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface)_5%,var(--md-sys-color-surface-container-high))]`
          }`}
        >
          <ArrowDownUp size={13} />
          <span>{sortLabel}</span>
          <ChevronDown size={12} className="opacity-70" />
        </button>
      </StudioTooltip>

      <StudioDropdownMenu
        open={open}
        onClose={() => onClose()}
        align="right"
        minWidth={160}
      >
        {SORT_OPTIONS.map((opt) => (
          <StudioDropdownMenuItem
            key={opt}
            text={t(SORT_LABEL_KEYS[opt] as never) || opt}
            isSelected={state.currentFilter.sortOrder === opt}
            showCheckSlot
            onClick={() => {
              onFilterChange({ ...state.currentFilter, sortOrder: opt });
              onClose();
            }}
          />
        ))}
      </StudioDropdownMenu>
    </div>
  );
}

interface SessionViewControlsProps {
  isGrouped: boolean;
  onFilterChange: (filter: SessionFilter) => void;
  state: SessionUiState;
  onToggleBatchMode: (() => void) | undefined;
}

export function SessionViewControls({
  isGrouped,
  onFilterChange,
  state,
  onToggleBatchMode,
}: SessionViewControlsProps) {
  const { t } = useTranslation();

  return (
    <>
      {/* 2. 视图组织区：平铺列表 vs 目录分组（宽度恒定，切换不横跳） */}
      <StudioSegmented<'flat' | 'grouped'>
        size="sm"
        value={isGrouped ? 'grouped' : 'flat'}
        onChange={(next) => {
          onFilterChange({ ...state.currentFilter, groupByPath: next === 'grouped' });
        }}
        options={[
          {
            value: 'flat',
            label: t('sessionsViewFlat' as never) || '平铺列表',
            icon: <List size={13} />,
            title: t('sessionsViewFlatTooltip' as never) || '当前平铺展示，点击按工程目录分组',
          },
          {
            value: 'grouped',
            label: t('sessionsViewGrouped' as never) || '目录分组',
            icon: <ListTree size={13} />,
            title: t('sessionsViewGroupedTooltip' as never) || '当前按工程目录分组，点击切换平铺列表',
          },
        ]}
      />

      {/* 3. 批量管理主操作按钮 */}
      {state.isSelectionMode ? (
        <StudioButton
          variant="tonal"
          size="sm"
          icon={<X size={13.5} />}
          onClick={onToggleBatchMode}
          className="border border-[color-mix(in_srgb,var(--md-sys-color-primary)_40%,transparent)] px-2.5"
        >
          {t('sessionsBatchModeExit' as never) || '退出批量'}
          {state.selectedSessionIds.size > 0 && ` (${state.selectedSessionIds.size})`}
        </StudioButton>
      ) : (
        <StudioTooltip text={t('sessionsBatchMode' as never) || '批量管理'}>
          <button
            type="button"
            aria-label={t('sessionsBatchMode' as never) || '批量管理'}
            onClick={onToggleBatchMode}
            className={`flex h-8 items-center gap-1.5 rounded-lg border px-2.5 text-xs font-medium transition-colors cursor-pointer ${surfaceControlBg} ${surfaceControlBorder} text-[var(--studio-text-secondary)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface)_5%,var(--md-sys-color-surface-container-high))]`}
          >
            <CheckSquare size={13} />
            <span>{t('sessionsBatchMode' as never) || '批量管理'}</span>
          </button>
        </StudioTooltip>
      )}
    </>
  );
}
