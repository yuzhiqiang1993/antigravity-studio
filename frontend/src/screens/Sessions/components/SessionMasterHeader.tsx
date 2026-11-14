import React, { useState, useMemo, useRef, useEffect, useCallback } from 'react';
import refresh from 'react-useanimations/lib/refresh';
import clock from 'react-useanimations/lib/clock';
import { StudioAnimatedIcon } from '../../../components/StudioAnimatedIcon';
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
  Laptop,
} from 'lucide-react';
import { StudioGlassSurface } from '../../../components/StudioGlassSurface';
import { StudioTooltip } from '../../../components/StudioTooltip';
import { StudioButton } from '../../../components/StudioButton';
import { StudioDropdownMenu, StudioDropdownMenuItem } from '../../../components/StudioMenu';
import { useTranslation } from '../../../i18n';
import {
  getSourceDisplayName,
  type SessionFilter,
  type SessionSortOrder,
  type SessionSourceType,
  type SessionUiState,
} from '../types';
import { sanitizeWorkspacePath, workspaceFileName } from '../filterAndSorter';
import { StudioSegmented } from '../../../components/StudioSegmented';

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
  sourceDetectionIncomplete: boolean;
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
 * 会话管理主列表顶栏控制台：
 * 1. 上行：全局检索控制台（搜索框 + 工程下拉 + 排序下拉 + 平铺/分组切换 + 批量管理 + 刷新与自动刷新）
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
  isRefreshing,
}) => {
  const { t } = useTranslation();
  const [showSortMenu, setShowSortMenu] = useState(false);
  const [showWorkspaceMenu, setShowWorkspaceMenu] = useState(false);
  const [showAutoRefreshMenu, setShowAutoRefreshMenu] = useState(false);
  const [workspaceSearch, setWorkspaceSearch] = useState('');

  // 检测来源分面横向溢出，仅在真正需要滚动时加右侧渐变提示遮罩
  const sourceScrollRef = useRef<HTMLDivElement | null>(null);
  const [sourceOverflow, setSourceOverflow] = useState<{ left: boolean; right: boolean }>({
    left: false,
    right: false,
  });

  const updateSourceOverflow = useCallback(() => {
    const el = sourceScrollRef.current;
    if (!el) return;
    const left = el.scrollLeft > 2;
    const right = el.scrollLeft + el.clientWidth < el.scrollWidth - 2;
    setSourceOverflow((prev) =>
      prev.left === left && prev.right === right ? prev : { left, right }
    );
  }, []);

  useEffect(() => {
    const el = sourceScrollRef.current;
    if (!el || typeof ResizeObserver === 'undefined') return;
    updateSourceOverflow();
    const ro = new ResizeObserver(updateSourceOverflow);
    ro.observe(el);
    return () => ro.disconnect();
  }, [updateSourceOverflow, state.sessions.length, state.activeSourceTab]);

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
      SOURCE_TABS.filter(
        (source) => source === null || source === state.activeSourceTab || sourceCountOf(source) > 0
      ).map((source) => ({
        source,
        count: sourceCountOf(source),
      })),
    [sourceCountOf, state.activeSourceTab]
  );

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

  const sourceMaskImage = sourceOverflow.left && sourceOverflow.right
    ? 'linear-gradient(to right, transparent, black 18px, black calc(100% - 22px), transparent)'
    : sourceOverflow.right
      ? 'linear-gradient(to right, black calc(100% - 22px), transparent)'
      : sourceOverflow.left
        ? 'linear-gradient(to right, transparent, black 18px)'
        : undefined;

  const surfaceControlBg = 'bg-[var(--md-sys-color-surface-container-high)]';
  const surfaceControlBorder = 'border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_75%,transparent)]';

  return (
    <StudioGlassSurface variant="card" className="@container flex flex-col overflow-visible select-none">
      {/* 1. 第一行：检索、工作区、排序、视图组织、批量、刷新组合控件（统一 32px，宽度恒定不跳动） */}
      <div className="flex flex-wrap items-center justify-between gap-2.5 px-4 py-2.5">
        {/* 左侧控制组：搜索框 + 规范工程选择器 */}
        <div className="flex flex-1 items-center gap-2 min-w-[260px]">
          {/* 搜索框 */}
          <div
            className={`flex h-8 flex-1 max-w-[280px] items-center gap-2 rounded-lg border px-2.5 transition-colors focus-within:border-[var(--md-sys-color-primary)] ${surfaceControlBg} ${surfaceControlBorder}`}
          >
            <Search size={13.5} className="shrink-0 text-[var(--studio-icon-muted)]" />
            <input
              type="text"
              value={state.currentFilter.query}
              onChange={(e) => onFilterChange({ ...state.currentFilter, query: e.target.value })}
              placeholder={t('sessionsSearchPlaceholder' as never) || '搜索标题、ID 或项目...'}
              className="flex-1 bg-transparent text-xs outline-none text-[var(--studio-text-primary)] placeholder:text-[var(--studio-text-muted)]"
            />
            {state.currentFilter.query !== '' && (
              <button
                type="button"
                onClick={() => onFilterChange({ ...state.currentFilter, query: '' })}
                className="rounded p-0.5 opacity-60 transition-opacity hover:opacity-100 cursor-pointer"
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

              {/* 全部工程选项 */}
              <StudioDropdownMenuItem
                text={t('sessionsFilterAllWorkspaces' as never) || '全部工程'}
                isSelected={!selectedWs}
                showCheckSlot
                trailingText={String(state.sessions.length)}
                onClick={() => {
                  onFilterChange({ ...state.currentFilter, selectedWorkspace: null });
                  setShowWorkspaceMenu(false);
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
                      setShowWorkspaceMenu(false);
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
        </div>

        {/* 右侧控制组：统一 h-8 (32px) 规格 */}
        <div className="flex items-center gap-2 shrink-0">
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
              open={showSortMenu}
              onClose={() => setShowSortMenu(false)}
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
                    setShowSortMenu(false);
                  }}
                />
              ))}
            </StudioDropdownMenu>
          </div>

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

          {/* 4. 一体化刷新组合控件 (即时刷新 + 自动刷新周期下拉) */}
          <div className={`flex h-8 items-center rounded-lg border ${surfaceControlBg} ${surfaceControlBorder}`}>
            <StudioAnimatedIcon
              animation={refresh}
              fallback={
                <RefreshCw
                  size={13.5}
                  className={isRefreshing ? 'animate-spin text-[var(--studio-text-accent)]' : undefined}
                />
              }
              size={15}
              disabled={isRefreshing}
              playing={isRefreshing}
              strokeColor={
                isRefreshing
                  ? 'var(--studio-text-accent)'
                  : 'var(--studio-text-secondary)'
              }
              render={(events, animatedIcon) => (
                <StudioTooltip text={t('sessionsRefresh' as never) || '刷新会话'}>
                  <button
                    type="button"
                    disabled={isRefreshing}
                    aria-label={t('sessionsRefresh' as never) || '刷新会话'}
                    {...events}
                    onClick={(e) => {
                      events.onClick?.(e);
                      if (!isRefreshing) onRefresh();
                    }}
                    className="flex h-8 w-8 items-center justify-center rounded-l-lg text-[var(--studio-text-secondary)] transition-colors hover:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface)_5%,transparent)] disabled:opacity-50 cursor-pointer"
                  >
                    {animatedIcon}
                  </button>
                </StudioTooltip>
              )}
            />

            <div className="h-4 w-px bg-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_60%,transparent)]" />

            <div className="relative">
              <StudioAnimatedIcon
                animation={clock}
                fallback={<Timer size={13} />}
                size={13}
                strokeColor={
                  isAutoActive
                    ? 'var(--studio-text-accent)'
                    : 'var(--studio-icon-muted)'
                }
                render={(events, animatedIcon) => (
                  <StudioTooltip
                    text={
                      isAutoActive
                        ? t('sessionsAutoRefreshActive' as never, { seconds: autoInterval }) || `自动刷新：每${autoInterval}秒（点击修改）`
                        : t('sessionsAutoRefreshInactive' as never) || '自动刷新：已关闭（点击设置）'
                    }
                  >
                    <button
                      type="button"
                      {...events}
                      onClick={(e) => {
                        events.onClick?.(e);
                        setShowAutoRefreshMenu((v) => !v);
                        setShowSortMenu(false);
                        setShowWorkspaceMenu(false);
                      }}
                      className={`flex h-8 items-center gap-1 rounded-r-lg px-2 text-xs font-medium transition-colors hover:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface)_5%,transparent)] cursor-pointer ${
                        isAutoActive ? 'text-[var(--studio-text-accent)] font-semibold' : 'text-[var(--studio-text-muted)]'
                      }`}
                    >
                      {animatedIcon}
                      {isAutoActive && <span className="font-mono tabular-nums">{autoInterval}s</span>}
                      <ChevronDown size={11} className="opacity-70" />
                    </button>
                  </StudioTooltip>
                )}
              />

              <StudioDropdownMenu
                open={showAutoRefreshMenu}
                onClose={() => setShowAutoRefreshMenu(false)}
                align="right"
                minWidth={140}
              >
                {AUTO_REFRESH_INTERVALS.map((sec) => (
                  <StudioDropdownMenuItem
                    key={sec}
                    text={
                      sec === 0
                        ? t('sessionsAutoRefreshOff' as never) || '关闭自动刷新'
                        : t('sessionsAutoRefreshSeconds' as never, { seconds: sec }) || `${sec}秒`
                    }
                    isSelected={autoInterval === sec}
                    showCheckSlot
                    onClick={() => {
                      onAutoRefreshIntervalChange?.(sec);
                      setShowAutoRefreshMenu(false);
                    }}
                  />
                ))}
              </StudioDropdownMenu>
            </div>
          </div>
        </div>
      </div>

      {/* 极细中隔水平分割线 */}
      <div className="h-px w-full bg-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_42%,transparent)]" />

      {/* 2. 第二行：宿主工作台分面过滤栏 + 分组态展开/折叠全部 */}
      <div className="flex items-center justify-between gap-2.5 px-4 py-2 min-w-0">
        <div className="flex items-center gap-2.5 min-w-0 flex-1">
          {/* 左侧来源维度轻量标识：窄窗下收起释放空间避免选项卡截断 */}
          <span className="hidden @[640px]:inline-flex items-center gap-1.5 px-0.5 text-[11.5px] font-semibold text-[var(--studio-text-muted)] shrink-0">
            <Laptop size={13} className="text-[var(--studio-icon-muted)]" />
            <span>{t('sessionsDimensionSource' as never) || '来源'}</span>
          </span>

          {/* 来源分面：溢出时动态显示边缘渐隐，不生硬硬切 */}
          <div
            ref={sourceScrollRef}
            onScroll={updateSourceOverflow}
            style={
              sourceMaskImage
                ? { maskImage: sourceMaskImage, WebkitMaskImage: sourceMaskImage }
                : undefined
            }
            className="min-w-0 flex-1 overflow-x-auto"
          >
            <StudioSegmented<string>
              size="sm"
              value={state.activeSourceTab ?? 'ALL'}
              onChange={(tabKey) => {
                onSourceTabChange(tabKey === 'ALL' ? null : (tabKey as SessionSourceType));
              }}
              options={visibleSourceTabs.map(({ source, count }) => ({
                value: source ?? 'ALL',
                label: getSourceDisplayName(source),
                count,
              }))}
            />
          </div>
        </div>

        {/* 展开/折叠全部：仅在目录分组模式呈现于第二行右侧，避免上行切换时 36px 横向跳动 */}
        {isGrouped && state.groups.length > 0 && (
          <button
            type="button"
            onClick={onToggleAllGroups}
            aria-label={
              allExpanded
                ? t('sessionsCollapseAll' as never) || '全部折叠'
                : t('sessionsExpandAll' as never) || '全部展开'
            }
            className={`flex h-7 shrink-0 items-center gap-1 rounded-lg border px-2 text-[11.5px] font-medium transition-colors cursor-pointer ${surfaceControlBg} ${surfaceControlBorder} text-[var(--studio-text-secondary)] hover:text-[var(--studio-text-accent)] hover:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface)_5%,var(--md-sys-color-surface-container-high))]`}
          >
            {allExpanded ? <ChevronUp size={13} /> : <ChevronDown size={13} />}
            <span className="hidden @[600px]:inline">
              {allExpanded
                ? t('sessionsCollapseAll' as never) || '全部折叠'
                : t('sessionsExpandAll' as never) || '全部展开'}
            </span>
          </button>
        )}
      </div>

      {(sourceDetectionIncomplete || state.sessions.some((session) => session.sourceDetectionIncomplete)) && (
        <div role="status" className="px-4 pb-2 text-xs text-[var(--md-sys-color-on-surface-variant)]">
          {t('sessionsSourceIncompleteNotice' as never)}
        </div>
      )}
    </StudioGlassSurface>
  );
};
