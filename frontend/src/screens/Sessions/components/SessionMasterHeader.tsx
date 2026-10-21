import React, { useState, useMemo } from 'react';
import {
  Search,
  X,
  Folder,
  ArrowDownUp,
  List,
  ListTree,
  ChevronUp,
  ChevronDown,
  CheckSquare,
  RefreshCw,
  Timer,
  Check,
  FolderInput,
  Trash2,
  Pencil,
  Pin,
  ExternalLink,
  Laptop,
} from 'lucide-react';
import { StudioGlassSurface } from '../../../components/StudioGlassSurface';
import { StudioTooltip } from '../../../components/StudioTooltip';
import { StudioDropdownMenu } from '../../../components/StudioMenu';
import { useTranslation } from '../../../i18n';
import {
  getSourceDisplayName,
  type SessionFilter,
  type SessionSortOrder,
  type SessionSourceType,
  type SessionUiState,
} from '../types';
import { sanitizeWorkspacePath, workspaceFileName } from '../filterAndSorter';
import { useFacetPill } from '../motion/useFacetPill';
import { AnimatedCount } from '../../../components/motion/AnimatedCount';

/** 来源 Tab 的完整顺序（1:1 对齐 CMP SessionMasterHeader 的 Tab 序列）。 */
const SOURCE_TABS: Array<SessionSourceType | null> = [
  null,
  'STANDALONE_APP',
  'IDE',
  'CLI',
  'VSCODE',
  'INTELLIJ_IDEA',
  'ANDROID_STUDIO',
  'XCODE',
  'JETBRAINS',
  'ZED',
];

/** 排序选项（1:1 对齐 CMP SessionSortOrder 三个选项）。 */
const SORT_OPTIONS: SessionSortOrder[] = ['RECENT', 'INTERACTIONS', 'TITLE'];

const SORT_LABEL_KEYS: Record<SessionSortOrder, string> = {
  RECENT: 'sessionsSortRecent',
  INTERACTIONS: 'sessionsSortInteractions',
  TITLE: 'sessionsSortTitle',
};

const AUTO_REFRESH_INTERVALS = [0, 10, 30, 60, 300];

interface SessionMasterHeaderProps {
  state: SessionUiState;
  workspaceSessionCounts?: Record<string, number>;
  onFilterChange: (filter: SessionFilter) => void;
  onSourceTabChange: (source: SessionSourceType | null) => void;
  onRefresh: () => void;
  onAutoRefreshIntervalChange?: (seconds: number) => void;
  onToggleBatchMode?: () => void;
  onToggleAllGroups: () => void;
  onOpenCleanupRuleDialog?: () => void;
  isRefreshing: boolean;
}

/**
 * 会话管理主列表顶栏控制台（1:1 对齐 CMP SessionMasterHeader.kt 与截图设计）。
 * 双行一体化磨砂玻璃卡片：
 * 1. 上行：全局检索控制台（搜索框 + 规范工程下拉 + 排序下拉 + 平铺/分组双联切换 + 批量管理 + 刷新与自动刷新组合下拉）
 * 2. 下行：极细中隔线 + 来源维度标牌 + 滑动分面 Tab 栏及实时计数
 */
export const SessionMasterHeader: React.FC<SessionMasterHeaderProps> = ({
  state,
  workspaceSessionCounts = {},
  onFilterChange,
  onSourceTabChange,
  onRefresh,
  onAutoRefreshIntervalChange,
  onToggleBatchMode,
  onToggleAllGroups,
  isRefreshing,
}) => {
  const { t } = useTranslation();
  const [showSortMenu, setShowSortMenu] = useState(false);
  const [showWorkspaceMenu, setShowWorkspaceMenu] = useState(false);
  const [showAutoRefreshMenu, setShowAutoRefreshMenu] = useState(false);
  const [workspaceSearch, setWorkspaceSearch] = useState('');

  const sourceCountOf = useMemo(
    () => (source: SessionSourceType | null): number => {
      switch (source) {
        case null:
          return state.sessions.length;
        case 'STANDALONE_APP':
          return state.appCount;
        case 'IDE':
          return state.ideCount;
        case 'CLI':
          return state.cliCount;
        case 'VSCODE':
          return state.vscodeCount;
        case 'INTELLIJ_IDEA':
          return state.intellijCount;
        case 'ANDROID_STUDIO':
          return state.androidStudioCount;
        case 'XCODE':
          return state.xcodeCount;
        case 'JETBRAINS':
          return state.jetbrainsCount;
        case 'ZED':
          return state.zedCount;
        default:
          return 0;
      }
    },
    [state]
  );

  const isGrouped = state.currentFilter.groupByPath;
  const allExpanded = state.groups.length > 0 && state.groups.every((g) => g.isExpanded);

  // 可见分面集合（计数为 0 的来源不占位），滑动胶囊与按钮共用同一份顺序
  const visibleSourceTabs = useMemo(
    () =>
      SOURCE_TABS.filter((source) => source === null || sourceCountOf(source) > 0).map((source) => ({
        source,
        count: sourceCountOf(source),
      })),
    [sourceCountOf]
  );
  const facetLayoutKey = visibleSourceTabs.map((tab) => `${tab.source ?? 'ALL'}:${tab.count}`).join('|');
  const {
    rowRef: facetRowRef,
    pillRef: facetPillRef,
    buttonRef: facetButtonRef,
  } = useFacetPill(state.activeSourceTab ?? 'ALL', facetLayoutKey);

  // 平铺 / 分组的分段器同样用滑动胶囊；宽度恒定，切换时不挤动右侧控件
  const {
    rowRef: viewToggleRef,
    pillRef: viewPillRef,
    buttonRef: viewButtonRef,
  } = useFacetPill(isGrouped ? 'grouped' : 'flat', 'view-toggle');

  // 规范工程当前选中状态
  const selectedWs = state.currentFilter.selectedWorkspace;
  const selectedWsName = selectedWs ? workspaceFileName(selectedWs) || selectedWs : null;
  const selectedWsCount = selectedWs ? workspaceSessionCounts[sanitizeWorkspacePath(selectedWs)] || 0 : 0;
  const wsLabel = selectedWs
    ? `${selectedWsName} (${selectedWsCount})`
    : `${t('sessionsDimensionWorkspace' as never) || '工程'} (${state.availableWorkspaces.length})`;

  // 排序文案
  const currentSortKey = SORT_LABEL_KEYS[state.currentFilter.sortOrder] || 'sessionsSortRecent';
  const sortLabel = t(currentSortKey as never) || '最近更新';

  // 自动刷新文案与状态
  const autoInterval = state.autoRefreshIntervalSeconds ?? 60;
  const isAutoActive = autoInterval > 0;

  // 过滤工作区列表
  const filteredWorkspaces = useMemo(() => {
    if (!workspaceSearch.trim()) return state.availableWorkspaces;
    const q = workspaceSearch.toLowerCase();
    return state.availableWorkspaces.filter(
      (ws) => ws.toLowerCase().includes(q) || (workspaceFileName(ws) || '').toLowerCase().includes(q)
    );
  }, [state.availableWorkspaces, workspaceSearch]);

  return (
    <StudioGlassSurface variant="card" className="flex flex-col overflow-visible select-none">
      {/* 1. 第一行：检索、工作区、排序、视图组织、批量、刷新组合控件 */}
      <div className="flex flex-wrap items-center justify-between gap-3 px-4 py-2.5">
        {/* 左侧控制组：搜索框 + 规范工程选择器 */}
        <div className="flex flex-1 items-center gap-2.5 min-w-[320px]">
          {/* 搜索框 */}
          <div
            className="flex h-[34px] flex-1 max-w-[280px] items-center gap-2 rounded-lg border px-3 transition-colors focus-within:border-[var(--md-sys-color-primary)]"
            style={{
              borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
              backgroundColor: 'var(--md-sys-color-surface, #FFFFFF)',
            }}
          >
            <Search size={14} className="shrink-0 text-[var(--studio-text-muted,#64748B)]" />
            <input
              type="text"
              value={state.currentFilter.query}
              onChange={(e) => onFilterChange({ ...state.currentFilter, query: e.target.value })}
              placeholder={t('sessionsSearchPlaceholder' as never) || '搜索标题、ID 或项目...'}
              className="flex-1 bg-transparent text-xs outline-none text-[var(--studio-text-primary,#0F172A)] placeholder:text-[var(--studio-text-muted,#94A3B8)]"
            />
            {state.currentFilter.query !== '' && (
              <button
                type="button"
                onClick={() => onFilterChange({ ...state.currentFilter, query: '' })}
                className="rounded p-0.5 opacity-60 transition-opacity hover:opacity-100"
                aria-label={t('commonClear' as never) || '清空'}
              >
                <X size={13} />
              </button>
            )}
          </div>

          {/* 规范工程下拉选择器 */}
          <div className="relative">
            <button
              type="button"
              onClick={() => {
                setShowWorkspaceMenu((v) => !v);
                setShowSortMenu(false);
                setShowAutoRefreshMenu(false);
              }}
              className="flex h-[34px] items-center gap-1.5 rounded-lg border px-3 text-xs font-medium transition-colors hover:bg-black/5 dark:hover:bg-white/5"
              style={{
                borderColor: selectedWs
                  ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 50%, transparent)'
                  : 'var(--md-sys-color-outline-variant, #CBD5E1)',
                backgroundColor: selectedWs
                  ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 8%, var(--md-sys-color-surface,#FFFFFF))'
                  : 'var(--md-sys-color-surface, #FFFFFF)',
                color: selectedWs
                  ? 'var(--md-sys-color-primary, #0284C7)'
                  : 'var(--studio-text-secondary, #334155)',
              }}
            >
              <Folder size={14} className="shrink-0" />
              <span className="max-w-[180px] truncate">{wsLabel}</span>
              <ChevronDown size={13} className="shrink-0 opacity-70" />
            </button>

            <StudioDropdownMenu
              open={showWorkspaceMenu}
              onClose={() => {
                setShowWorkspaceMenu(false);
                setWorkspaceSearch('');
              }}
              align="left"
              minWidth={280}
              maxHeight={360}
            >
              {/* 搜索过滤框 */}
              <div className="border-b px-2.5 pb-2 pt-1 border-[var(--md-sys-color-outline-variant,#CBD5E1)]/40">
                <div className="flex h-7 items-center gap-1.5 rounded-md border px-2 border-[var(--md-sys-color-outline-variant,#CBD5E1)]/60 bg-[var(--md-sys-color-surface,#FFFFFF)]">
                  <Search size={12} className="text-[var(--studio-text-muted,#64748B)]" />
                  <input
                    type="text"
                    value={workspaceSearch}
                    onChange={(e) => setWorkspaceSearch(e.target.value)}
                    placeholder={t('sessionsSearchWorkspacePlaceholder' as never) || '搜索工程名称或路径...'}
                    className="flex-1 bg-transparent text-[11px] outline-none text-[var(--studio-text-primary,#0F172A)] placeholder:text-[var(--studio-text-muted,#94A3B8)]"
                  />
                  {workspaceSearch && (
                    <button type="button" onClick={() => setWorkspaceSearch('')}>
                      <X size={11} className="text-[var(--studio-text-muted,#64748B)]" />
                    </button>
                  )}
                </div>
              </div>

              {/* 全部工程选项 */}
              <button
                type="button"
                onClick={() => {
                  onFilterChange({ ...state.currentFilter, selectedWorkspace: null });
                  setShowWorkspaceMenu(false);
                }}
                className={`flex w-full items-center justify-between px-3 py-2 text-left text-xs transition-colors hover:bg-black/5 dark:hover:bg-white/10 ${
                  !selectedWs ? 'font-semibold text-[var(--md-sys-color-primary,#0284C7)]' : 'text-[var(--studio-text-primary,#0F172A)]'
                }`}
              >
                <span>{t('sessionsFilterAllWorkspaces' as never) || '全部工程'}</span>
                <span className="rounded-full px-1.5 py-0.2 text-[10px] tabular-nums bg-[var(--md-sys-color-surface-container-highest,#E2E8F0)] text-[var(--studio-text-secondary,#475569)]">
                  {state.sessions.length}
                </span>
              </button>

              {/* 列表项 */}
              {filteredWorkspaces.map((ws) => {
                const clean = sanitizeWorkspacePath(ws);
                const count = workspaceSessionCounts[clean] || 0;
                const name = workspaceFileName(clean) || clean;
                const isSelected = selectedWs === ws;
                return (
                  <button
                    key={ws}
                    type="button"
                    onClick={() => {
                      onFilterChange({ ...state.currentFilter, selectedWorkspace: ws });
                      setShowWorkspaceMenu(false);
                    }}
                    className={`flex w-full items-center justify-between px-3 py-2 text-left transition-colors hover:bg-black/5 dark:hover:bg-white/10 ${
                      isSelected ? 'bg-[var(--md-sys-color-primary-container,#E0F2FE)]/40 font-semibold text-[var(--md-sys-color-primary,#0284C7)]' : ''
                    }`}
                  >
                    <div className="min-w-0 flex-1 pr-2">
                      <div className="truncate text-xs font-medium text-[var(--studio-text-primary,#0F172A)]">
                        {name}
                      </div>
                      <div className="truncate text-[10px] text-[var(--studio-text-muted,#64748B)] font-mono">
                        {ws}
                      </div>
                    </div>
                    {count > 0 && (
                      <span className="shrink-0 rounded-full px-1.5 py-0.2 text-[10px] tabular-nums bg-[var(--md-sys-color-surface-container-highest,#E2E8F0)] text-[var(--studio-text-secondary,#475569)]">
                        {count}
                      </span>
                    )}
                  </button>
                );
              })}
            </StudioDropdownMenu>
          </div>
        </div>

        {/* 右侧控制组：统一 34px 规格 */}
        <div className="flex items-center gap-2">
          {/* 1. 排序下拉 */}
          <div className="relative">
            <StudioTooltip text={t('sessionsSortTooltip' as never, { sort: sortLabel }) || `排序：${sortLabel}`}>
              <button
                type="button"
                onClick={() => {
                  setShowSortMenu((v) => !v);
                  setShowWorkspaceMenu(false);
                  setShowAutoRefreshMenu(false);
                }}
                className="flex h-[34px] items-center gap-1.5 rounded-lg border px-2.5 text-xs font-medium transition-colors hover:bg-black/5 dark:hover:bg-white/5"
                style={{
                  borderColor: state.currentFilter.sortOrder !== 'RECENT'
                    ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 50%, transparent)'
                    : 'var(--md-sys-color-outline-variant, #CBD5E1)',
                  backgroundColor: 'var(--md-sys-color-surface, #FFFFFF)',
                  color: 'var(--studio-text-secondary, #334155)',
                }}
              >
                <ArrowDownUp size={13} />
                <span>{sortLabel}</span>
                <ChevronDown size={12} className="opacity-70" />
              </button>
            </StudioTooltip>

            <StudioDropdownMenu
              open={showSortMenu}
              onClose={() => setShowSortMenu(false)}
              align="right"
              minWidth={160}
            >
              {SORT_OPTIONS.map((opt) => {
                const label = t(SORT_LABEL_KEYS[opt] as never) || opt;
                const isSelected = state.currentFilter.sortOrder === opt;
                return (
                  <button
                    key={opt}
                    type="button"
                    onClick={() => {
                      onFilterChange({ ...state.currentFilter, sortOrder: opt });
                      setShowSortMenu(false);
                    }}
                    className={`flex w-full items-center justify-between px-3 py-2 text-left text-xs transition-colors hover:bg-black/5 dark:hover:bg-white/10 ${
                      isSelected ? 'font-semibold text-[var(--md-sys-color-primary,#0284C7)]' : 'text-[var(--studio-text-primary,#0F172A)]'
                    }`}
                  >
                    <span>{label}</span>
                    {isSelected && <Check size={14} className="text-[var(--md-sys-color-primary,#0284C7)]" />}
                  </button>
                );
              })}
            </StudioDropdownMenu>
          </div>

          {/* 2. 视图组织区：平铺列表 vs 目录分组（分段控件，宽度恒定） */}
          <div
            ref={viewToggleRef}
            className="relative flex h-[34px] items-center gap-0.5 rounded-lg border p-0.5"
            style={{
              borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
              backgroundColor: 'var(--md-sys-color-surface, #FFFFFF)',
            }}
          >
            <span
              ref={viewPillRef}
              aria-hidden
              className="pointer-events-none absolute left-0 top-0 rounded-md border opacity-0 shadow-2xs"
              style={{
                backgroundColor: 'var(--md-sys-color-primary-container, #E0F2FE)',
                borderColor: 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 35%, transparent)',
              }}
            />

            <StudioTooltip text={t('sessionsViewFlatTooltip' as never) || '当前平铺展示，点击按工程目录分组'}>
              <button
                ref={viewButtonRef('flat')}
                type="button"
                aria-pressed={!isGrouped}
                onClick={() => {
                  if (isGrouped) onFilterChange({ ...state.currentFilter, groupByPath: false });
                }}
                className={`relative z-10 flex h-[28px] items-center gap-1.5 rounded-md px-2.5 text-xs transition-colors duration-150 ${
                  !isGrouped
                    ? 'text-[var(--md-sys-color-primary,#0284C7)]'
                    : 'text-[var(--studio-text-secondary,#475569)] hover:text-[var(--studio-text-primary,#0F172A)]'
                }`}
              >
                <List size={13} />
                <span>{t('sessionsViewFlat' as never) || '平铺列表'}</span>
              </button>
            </StudioTooltip>

            <StudioTooltip text={t('sessionsViewGroupedTooltip' as never) || '当前按工程目录分组，点击切换平铺列表'}>
              <button
                ref={viewButtonRef('grouped')}
                type="button"
                aria-pressed={isGrouped}
                onClick={() => {
                  if (!isGrouped) onFilterChange({ ...state.currentFilter, groupByPath: true });
                }}
                className={`relative z-10 flex h-[28px] items-center gap-1.5 rounded-md px-2.5 text-xs transition-colors duration-150 ${
                  isGrouped
                    ? 'text-[var(--md-sys-color-primary,#0284C7)]'
                    : 'text-[var(--studio-text-secondary,#475569)] hover:text-[var(--studio-text-primary,#0F172A)]'
                }`}
              >
                <ListTree size={13} />
                <span>{t('sessionsViewGrouped' as never) || '目录分组'}</span>
              </button>
            </StudioTooltip>

            {/* 展开/折叠全部：槽位常驻（平铺态禁用），保证切换时控件宽度不变 */}
            <div className="mx-1 h-3.5 w-px shrink-0 bg-[var(--md-sys-color-outline-variant,#CBD5E1)]/60" />
            <StudioTooltip
              text={
                isGrouped
                  ? allExpanded
                    ? t('sessionsCollapseAll' as never) || '全部折叠'
                    : t('sessionsExpandAll' as never) || '全部展开'
                  : '切换到目录分组后可展开或折叠全部'
              }
            >
              <button
                type="button"
                disabled={!isGrouped}
                onClick={onToggleAllGroups}
                aria-label={allExpanded ? '全部折叠' : '全部展开'}
                className={`flex h-[28px] w-[28px] shrink-0 items-center justify-center rounded-md transition-[opacity,background-color,color] duration-150 ${
                  isGrouped
                    ? 'text-[var(--md-sys-color-primary,#0284C7)] hover:bg-black/5 dark:hover:bg-white/10'
                    : 'cursor-default text-[var(--studio-text-muted,#94A3B8)] opacity-40'
                }`}
              >
                {isGrouped && allExpanded ? <ChevronUp size={14} /> : <ChevronDown size={14} />}
              </button>
            </StudioTooltip>
          </div>

          {/* 3. 批量管理主操作按钮 */}
          {state.isSelectionMode ? (
            <button
              type="button"
              onClick={onToggleBatchMode}
              className="flex h-[34px] items-center gap-1.5 rounded-lg px-3 text-xs font-semibold transition-colors bg-[var(--md-sys-color-primary-container,#E0F2FE)] text-[var(--md-sys-color-on-primary-container,#0369A1)] border border-[var(--md-sys-color-primary,#0284C7)]/40 hover:opacity-90"
            >
              <X size={14} />
              <span>
                {t('sessionsBatchModeExit' as never) || '退出批量'}
                {state.selectedSessionIds.size > 0 && ` (${state.selectedSessionIds.size})`}
              </span>
            </button>
          ) : (
            <StudioTooltip text={t('sessionsBatchMode' as never) || '批量管理'}>
              <button
                type="button"
                onClick={onToggleBatchMode}
                className="flex h-[34px] items-center gap-1.5 rounded-lg border px-3 text-xs font-medium transition-colors hover:bg-black/5 dark:hover:bg-white/5 border-[var(--md-sys-color-outline-variant,#CBD5E1)] bg-[var(--md-sys-color-surface,#FFFFFF)] text-[var(--studio-text-secondary,#334155)]"
              >
                <CheckSquare size={13} />
                <span>{t('sessionsBatchMode' as never) || '批量管理'}</span>
              </button>
            </StudioTooltip>
          )}

          {/* 4. 一体化刷新组合控件 (即时刷新 + 自动刷新周期下拉) */}
          <div
            className="flex h-[34px] items-center rounded-lg border"
            style={{
              borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
              backgroundColor: 'var(--md-sys-color-surface, #FFFFFF)',
            }}
          >
            <StudioTooltip text={t('sessionsRefresh' as never) || '刷新会话'}>
              <button
                type="button"
                onClick={onRefresh}
                disabled={isRefreshing}
                className="flex h-[34px] w-[34px] items-center justify-center rounded-l-lg text-[var(--studio-text-secondary,#334155)] transition-colors hover:bg-black/5 dark:hover:bg-white/5 disabled:opacity-50"
              >
                <RefreshCw size={14} className={isRefreshing ? 'animate-spin text-[var(--md-sys-color-primary,#0284C7)]' : undefined} />
              </button>
            </StudioTooltip>

            <div className="h-4 w-px bg-[var(--md-sys-color-outline-variant,#CBD5E1)]/60" />

            <div className="relative">
              <StudioTooltip
                text={
                  isAutoActive
                    ? t('sessionsAutoRefreshActive' as never, { seconds: autoInterval }) || `自动刷新：每${autoInterval}秒（点击修改）`
                    : t('sessionsAutoRefreshInactive' as never) || '自动刷新：已关闭（点击设置）'
                }
              >
                <button
                  type="button"
                  onClick={() => {
                    setShowAutoRefreshMenu((v) => !v);
                    setShowSortMenu(false);
                    setShowWorkspaceMenu(false);
                  }}
                  className={`flex h-[34px] items-center gap-1 rounded-r-lg px-2 text-xs font-medium transition-colors hover:bg-black/5 dark:hover:bg-white/5 ${
                    isAutoActive ? 'text-[var(--md-sys-color-primary,#0284C7)] font-semibold' : 'text-[var(--studio-text-muted,#64748B)]'
                  }`}
                >
                  <Timer size={13} />
                  {isAutoActive && <span>{autoInterval}s</span>}
                  <ChevronDown size={11} className="opacity-70" />
                </button>
              </StudioTooltip>

              <StudioDropdownMenu
                open={showAutoRefreshMenu}
                onClose={() => setShowAutoRefreshMenu(false)}
                align="right"
                minWidth={140}
              >
                {AUTO_REFRESH_INTERVALS.map((sec) => {
                  const label = sec === 0
                    ? t('sessionsAutoRefreshOff' as never) || '关闭自动刷新'
                    : t('sessionsAutoRefreshSeconds' as never, { seconds: sec }) || `${sec}秒`;
                  const isSelected = autoInterval === sec;
                  return (
                    <button
                      key={sec}
                      type="button"
                      onClick={() => {
                        onAutoRefreshIntervalChange?.(sec);
                        setShowAutoRefreshMenu(false);
                      }}
                      className={`flex w-full items-center justify-between px-3 py-2 text-left text-xs transition-colors hover:bg-black/5 dark:hover:bg-white/10 ${
                        isSelected ? 'font-semibold text-[var(--md-sys-color-primary,#0284C7)]' : 'text-[var(--studio-text-primary,#0F172A)]'
                      }`}
                    >
                      <span>{label}</span>
                      {isSelected && <Check size={14} className="text-[var(--md-sys-color-primary,#0284C7)]" />}
                    </button>
                  );
                })}
              </StudioDropdownMenu>
            </div>
          </div>
        </div>
      </div>

      {/* 极细中隔水平分割线 */}
      <div className="h-px w-full bg-[var(--md-sys-color-outline-variant,#CBD5E1)]/40" />

      {/* 2. 第二行：宿主工作台分面过滤栏 (SessionFacetFilterBar) */}
      <div className="flex flex-wrap items-center gap-2.5 px-4 py-2">
        {/* 左侧来源维度标识微标牌 */}
        <div className="flex h-[30px] items-center gap-1.5 rounded-lg border px-2.5 text-xs font-bold bg-[var(--md-sys-color-primary,#0284C7)]/10 text-[var(--md-sys-color-primary,#0284C7)] border-[var(--md-sys-color-primary,#0284C7)]/25">
          <Laptop size={13} />
          <span>{t('sessionsDimensionSource' as never) || '来源'}</span>
        </div>

        {/* 来源分面：底部分段式容器 + 滑动指示胶囊 */}
        <div
          ref={facetRowRef}
          className="relative flex flex-wrap items-center gap-1 rounded-full border p-0.5 border-[var(--md-sys-color-outline-variant,#CBD5E1)]/55 bg-[var(--md-sys-color-surface-container,#F8FAFC)]"
        >
          <span
            ref={facetPillRef}
            aria-hidden
            className="pointer-events-none absolute left-0 top-0 rounded-full border opacity-0 shadow-[0_1px_3px_rgba(2,132,199,0.18)]"
            style={{
              backgroundColor: 'var(--md-sys-color-primary-container, #E0F2FE)',
              borderColor: 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 35%, transparent)',
            }}
          />

          {visibleSourceTabs.map(({ source, count }) => {
            const active = state.activeSourceTab === source;
            const displayName = getSourceDisplayName(source);
            const tabKey = source ?? 'ALL';

            return (
              <button
                key={tabKey}
                ref={facetButtonRef(tabKey)}
                type="button"
                onClick={() => onSourceTabChange(source)}
                aria-pressed={active}
                className="relative z-10 flex h-[26px] items-center gap-1.5 rounded-full px-3 text-xs font-medium transition-colors duration-150"
                style={{
                  color: active
                    ? 'var(--md-sys-color-on-primary-container, #0369A1)'
                    : 'var(--studio-text-secondary, #334155)',
                }}
              >
                <span>{displayName}</span>
                <AnimatedCount
                  value={count}
                  className={`rounded-full px-1.5 py-0.5 text-[10px] font-semibold tabular-nums transition-colors duration-150 ${
                    active
                      ? 'bg-[color-mix(in_srgb,var(--md-sys-color-primary,#0284C7)_20%,transparent)] text-[var(--md-sys-color-primary,#0284C7)]'
                      : 'bg-[var(--md-sys-color-surface-container-highest,#E2E8F0)] text-[var(--studio-text-secondary,#475569)]'
                  }`}
                />
              </button>
            );
          })}
        </div>
      </div>
    </StudioGlassSurface>
  );
};

export interface SessionRowActionsProps {
  onRename: () => void;
  onMove: () => void;
  onReveal: () => void;
  onDelete: () => void;
  onTogglePin?: () => void;
  isPinned?: boolean;
}

/** 会话卡片行内操作工具栏（导出供其他场景复用） */
export const SessionRowActions: React.FC<SessionRowActionsProps> = ({
  onRename,
  onMove,
  onReveal,
  onDelete,
  onTogglePin,
  isPinned = false,
}) => {
  const { t } = useTranslation();
  return (
    <div className="flex items-center gap-1">
      {onTogglePin && (
        <StudioTooltip text={t('sessionsTogglePin' as never) || '切换置顶'}>
          <button
            type="button"
            onClick={(e) => {
              e.stopPropagation();
              onTogglePin();
            }}
            className={`flex h-7 w-7 items-center justify-center rounded-lg border transition-colors ${
              isPinned
                ? 'border-[var(--md-sys-color-primary,#0284C7)] bg-[var(--md-sys-color-primary-container,#E0F2FE)] text-[var(--md-sys-color-primary,#0284C7)]'
                : 'border-[var(--md-sys-color-outline-variant,#CBD5E1)] text-[var(--studio-text-muted,#64748B)] hover:text-[var(--studio-text-primary,#0F172A)]'
            }`}
          >
            <Pin size={13} />
          </button>
        </StudioTooltip>
      )}

      <StudioTooltip text={t('sessionsMoveWorkspace' as never) || '迁移工作区'}>
        <button
          type="button"
          onClick={(e) => {
            e.stopPropagation();
            onMove();
          }}
          className="flex h-7 w-7 items-center justify-center rounded-lg border border-[var(--md-sys-color-outline-variant,#CBD5E1)] text-[var(--studio-text-muted,#64748B)] transition-colors hover:text-[var(--studio-text-primary,#0F172A)] hover:bg-black/5 dark:hover:bg-white/5"
        >
          <FolderInput size={13} />
        </button>
      </StudioTooltip>

      <StudioTooltip text={t('sessionsRename' as never) || '重命名标题'}>
        <button
          type="button"
          onClick={(e) => {
            e.stopPropagation();
            onRename();
          }}
          className="flex h-7 w-7 items-center justify-center rounded-lg border border-[var(--md-sys-color-outline-variant,#CBD5E1)] text-[var(--studio-text-muted,#64748B)] transition-colors hover:text-[var(--studio-text-primary,#0F172A)] hover:bg-black/5 dark:hover:bg-white/5"
        >
          <Pencil size={13} />
        </button>
      </StudioTooltip>

      <StudioTooltip text={t('sessionsOpenWorkspace' as never) || '打开所属项目目录'}>
        <button
          type="button"
          onClick={(e) => {
            e.stopPropagation();
            onReveal();
          }}
          className="flex h-7 w-7 items-center justify-center rounded-lg border border-[var(--md-sys-color-outline-variant,#CBD5E1)] text-[var(--studio-text-muted,#64748B)] transition-colors hover:text-[var(--studio-text-primary,#0F172A)] hover:bg-black/5 dark:hover:bg-white/5"
        >
          <ExternalLink size={13} />
        </button>
      </StudioTooltip>

      <StudioTooltip text={t('sessionsDelete' as never) || '删除会话'}>
        <button
          type="button"
          onClick={(e) => {
            e.stopPropagation();
            onDelete();
          }}
          className="flex h-7 w-7 items-center justify-center rounded-lg border border-[var(--md-sys-color-outline-variant,#CBD5E1)] text-[var(--studio-text-muted,#64748B)] transition-colors hover:text-[var(--studio-status-error,#EF4444)] hover:border-[var(--studio-status-error,#EF4444)]/40 hover:bg-rose-50 dark:hover:bg-rose-950/20"
        >
          <Trash2 size={13} />
        </button>
      </StudioTooltip>
    </div>
  );
};
